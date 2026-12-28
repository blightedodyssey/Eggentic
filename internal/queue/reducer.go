package queue

import (
	"fmt"
	"sort"
)

// Reducer owns the review queue state, event reconciliation, deduplication,
// stale-after-disconnect protection, focus pairing, and independent Back state.
type Reducer struct {
	adapter FocusAdapter
	items   map[string]ReviewItem
	order   []string
	// highWater tracks the newest (ProcessGen, EventRev) accepted per pane ID
	// so replayed stale events and reused pane IDs cannot rewind state.
	highWater map[string]paneWater

	epoch              uint64
	stale              bool
	prior              PriorFocus
	deduplicatedCount  int
	rejectedStaleCount int
}

type paneWater struct {
	ProcessGen uint64
	EventRev   uint64
}

// Stats exposes diagnostic counters for `doctor` and pilot evidence reports.
type Stats struct {
	Epoch              uint64 `json:"epoch"`
	Stale              bool   `json:"stale"`
	ItemCount          int    `json:"item_count"`
	DeduplicatedCount  int    `json:"deduplicated_count"`
	RejectedStaleCount int    `json:"rejected_stale_count"`
}

// NewReducer creates a coordinator reducer bound to the given FocusAdapter.
func NewReducer(adapter FocusAdapter) *Reducer {
	return &Reducer{
		adapter:   adapter,
		items:     make(map[string]ReviewItem),
		highWater: make(map[string]paneWater),
	}
}

// Stats returns current queue health and dedup/rejection counters.
func (r *Reducer) Stats() Stats {
	return Stats{
		Epoch:              r.epoch,
		Stale:              r.stale,
		ItemCount:          len(r.items),
		DeduplicatedCount:  r.deduplicatedCount,
		RejectedStaleCount: r.rejectedStaleCount,
	}
}

// Items returns the review queue in deterministic insertion/ID order.
func (r *Reducer) Items() []ReviewItem {
	out := make([]ReviewItem, 0, len(r.order))
	for _, id := range r.order {
		if item, ok := r.items[id]; ok {
			out = append(out, item)
		}
	}
	return out
}

// Prior returns the independently tracked prior window for Back.
func (r *Reducer) Prior() PriorFocus {
	return r.prior
}

// Remember sets the window for Back, as Prior returned it earlier. A command
// that ends after each click has to keep it somewhere else meanwhile.
func (r *Reducer) Remember(p PriorFocus) {
	r.prior = p
}

// ApplySnapshot reconciles a fresh Herdr inventory (used at startup and after
// reconnect). Existing stale items are replaced with live observed targets.
func (r *Reducer) ApplySnapshot(snap Snapshot) error {
	if snap.Epoch < r.epoch {
		r.rejectedStaleCount++
		return fmt.Errorf("stale snapshot epoch %d < current %d", snap.Epoch, r.epoch)
	}
	r.epoch = snap.Epoch
	r.stale = false
	r.items = make(map[string]ReviewItem, len(snap.Panes))
	r.order = r.order[:0]

	for _, pane := range snap.Panes {
		id := makeItemID(pane.Target)
		item := ReviewItem{
			ID:                        id,
			Target:                    pane.Target,
			State:                     normalizeState(pane.State),
			Summary:                   pane.Summary,
			Source:                    nonEmpty(pane.Source, "herdr.snapshot"),
			TrustedStructuredApproval: pane.TrustedStructuredApproval,
			Stale:                     false,
			Epoch:                     snap.Epoch,
		}
		r.items[id] = item
		r.order = append(r.order, id)
		r.recordWater(pane.Target)
	}
	sort.Strings(r.order)
	return nil
}

// ApplyEvent processes one inbound Herdr event. It never moves compositor focus.
func (r *Reducer) ApplyEvent(ev Event) (accepted bool, reason string) {
	if ev.Kind == EventDisconnect {
		r.stale = true
		for id, item := range r.items {
			item.Stale = true
			r.items[id] = item
		}
		return true, "connection lost: queue marked stale until fresh snapshot"
	}

	if r.stale {
		r.rejectedStaleCount++
		return false, "queue is stale after disconnect: refresh snapshot before accepting events"
	}
	if ev.Epoch != 0 && ev.Epoch < r.epoch {
		r.rejectedStaleCount++
		return false, "stale event epoch rejected"
	}
	if ev.PaneID == "" {
		r.rejectedStaleCount++
		return false, "missing pane ID"
	}

	// Re-read thin events (pane ID only) from Herdr before labelling the item.
	var pane HerdrPane
	if ev.Thin || ev.State == "" {
		live, err := r.adapter.ReadPane(ev.PaneID)
		if err != nil {
			r.rejectedStaleCount++
			return false, "thin event target could not be re-read"
		}
		pane = live
		if ev.EventRev > pane.Target.EventRev {
			pane.Target.EventRev = ev.EventRev
		}
	} else {
		live, err := r.adapter.ReadPane(ev.PaneID)
		if err != nil {
			r.rejectedStaleCount++
			return false, "event target does not exist in live inventory"
		}
		// Reject stale process generations when a pane ID has been reused.
		if ev.ProcessGen != 0 && ev.ProcessGen != live.Target.ProcessGen {
			r.rejectedStaleCount++
			return false, "process generation mismatch for reused pane ID"
		}
		pane = live
		pane.State = normalizeState(ev.State)
		if ev.Summary != "" {
			pane.Summary = ev.Summary
		}
		if ev.Source != "" {
			pane.Source = ev.Source
		}
		pane.TrustedStructuredApproval = ev.TrustedStructuredApproval
		pane.Target.EventRev = ev.EventRev
	}

	// Enforce per-pane high-water mark for dedup and stale replay rejection.
	if w, seen := r.highWater[pane.Target.PaneID]; seen {
		if pane.Target.ProcessGen < w.ProcessGen {
			r.rejectedStaleCount++
			return false, "stale process generation rejected"
		}
		if pane.Target.ProcessGen == w.ProcessGen {
			if pane.Target.EventRev == w.EventRev {
				r.deduplicatedCount++
				return false, "duplicate event deduplicated"
			}
			if pane.Target.EventRev < w.EventRev {
				r.rejectedStaleCount++
				return false, "older event revision rejected"
			}
		}
	}

	// Remove any older item bound to the same PaneID with a previous ProcessGen.
	for id, existing := range r.items {
		if existing.Target.PaneID == pane.Target.PaneID && existing.Target.ProcessGen != pane.Target.ProcessGen {
			delete(r.items, id)
		}
	}

	id := makeItemID(pane.Target)
	r.items[id] = ReviewItem{
		ID:                        id,
		Target:                    pane.Target,
		State:                     normalizeState(pane.State),
		Summary:                   pane.Summary,
		Source:                    nonEmpty(pane.Source, "herdr.event"),
		TrustedStructuredApproval: pane.TrustedStructuredApproval,
		Stale:                     false,
		Epoch:                     r.epoch,
	}
	r.rebuildOrder()
	r.recordWater(pane.Target)
	return true, "event reconciled"
}

func (r *Reducer) recordWater(t TargetIdentity) {
	w, ok := r.highWater[t.PaneID]
	if !ok || t.ProcessGen > w.ProcessGen || (t.ProcessGen == w.ProcessGen && t.EventRev > w.EventRev) {
		r.highWater[t.PaneID] = paneWater{ProcessGen: t.ProcessGen, EventRev: t.EventRev}
	}
}

func (r *Reducer) rebuildOrder() {
	r.order = r.order[:0]
	for id := range r.items {
		r.order = append(r.order, id)
	}
	sort.Strings(r.order)
}

func makeItemID(t TargetIdentity) string {
	return fmt.Sprintf("%s/%s/%s@g%d", t.ProjectID, t.SessionID, t.PaneID, t.ProcessGen)
}

func normalizeState(s AgentState) AgentState {
	switch s {
	case StateIdle, StateWorking, StateBlocked, StateDone, StateUnknown:
		return s
	default:
		return StateUnknown
	}
}

func nonEmpty(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}
