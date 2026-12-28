package queue

import (
	"errors"
	"fmt"
	"sort"
)

// Select resolves a deliberate focus request, pairs compositor window + Herdr
// client + pane at runtime, focuses only on unambiguous verified matches, and
// records the prior window for Back.
func (r *Reducer) Select(req SelectRequest) FocusOutcome {
	// Hard safety boundary: focus selection can never launch, approve, or submit.
	if req.RequestedLaunch || req.RequestedApprove || req.RequestedSubmit {
		r.rejectedStaleCount++
		return FocusOutcome{
			Decision: DecisionRejected,
			Reason:   "focus action cannot launch, approve, or submit work",
		}
	}
	if !req.Deliberate {
		return FocusOutcome{
			Decision: DecisionRejected,
			Reason:   "background or non-deliberate event cannot pull focus",
		}
	}
	if r.stale {
		r.rejectedStaleCount++
		return FocusOutcome{
			Decision: DecisionRefresh,
			Reason:   "queue is stale after reconnect: refresh snapshot before focusing",
		}
	}

	matches := r.findMatches(req)
	if len(matches) == 0 {
		r.rejectedStaleCount++
		return FocusOutcome{
			Decision: DecisionStale,
			Reason:   "requested review target is no longer in the active queue",
		}
	}
	if len(matches) > 1 {
		cands := make([]Candidate, 0, len(matches))
		for _, m := range matches {
			cands = append(cands, Candidate{
				ItemID:    m.ID,
				ProjectID: m.Target.ProjectID,
				AgentName: m.Target.AgentName,
				SessionID: m.Target.SessionID,
				PaneID:    m.Target.PaneID,
			})
		}
		return FocusOutcome{
			Decision:   DecisionChoose,
			Reason:     "multiple matching agents found: choose exact target",
			Candidates: cands,
		}
	}

	item := matches[0]
	if item.Stale {
		r.rejectedStaleCount++
		return FocusOutcome{
			Decision: DecisionRefresh,
			Reason:   "review item is marked stale: refresh before focusing",
		}
	}

	// Verify caller-supplied target pin (catches replayed stale selections).
	if req.Expected != nil && !targetsMatch(*req.Expected, item.Target) {
		r.rejectedStaleCount++
		return FocusOutcome{
			Decision: DecisionStale,
			Reason:   "replayed target identity no longer matches current pane/generation/revision",
		}
	}

	// Re-read live pane from Herdr before mutating focus.
	livePane, err := r.adapter.ReadPane(item.Target.PaneID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return FocusOutcome{
			Decision: DecisionUnavailable,
			Reason:   "the pane can't be read: " + err.Error(),
		}
	}
	if err != nil {
		r.rejectedStaleCount++
		return FocusOutcome{
			Decision: DecisionStale,
			Reason:   "pane disappeared before focus",
		}
	}
	if livePane.Target.ProcessGen != item.Target.ProcessGen || livePane.Target.SessionID != item.Target.SessionID || livePane.Target.ProjectID != item.Target.ProjectID {
		r.rejectedStaleCount++
		return FocusOutcome{
			Decision: DecisionStale,
			Reason:   "live pane identity changed (reused pane ID or new process generation)",
		}
	}
	if livePane.Detached || len(livePane.AttachedClients) == 0 {
		return FocusOutcome{
			Decision:      DecisionDetached,
			Reason:        "session is detached: offer chooser or manual attach without relaunching",
			PaneID:        livePane.Target.PaneID,
			ProcessGen:    livePane.Target.ProcessGen,
			ObservedState: item.State,
			IsApproval:    item.TrustedStructuredApproval,
		}
	}

	if livePane.Busy {
		return FocusOutcome{
			Decision:      DecisionUnavailable,
			Reason:        "its window is busy: somebody types there, or it has a question open",
			PaneID:        livePane.Target.PaneID,
			ProcessGen:    livePane.Target.ProcessGen,
			ObservedState: item.State,
			IsApproval:    item.TrustedStructuredApproval,
		}
	}

	windows, err := r.adapter.ListWindows()
	if err != nil {
		return FocusOutcome{
			Decision: DecisionUnavailable,
			Reason:   "compositor window inventory unavailable",
		}
	}

	pairs := pairClientsWithWindows(livePane, windows, req.ClientID)
	if len(pairs) == 0 {
		return FocusOutcome{
			Decision:      DecisionUnavailable,
			Reason:        "no matching compositor window for attached Herdr client",
			PaneID:        livePane.Target.PaneID,
			ProcessGen:    livePane.Target.ProcessGen,
			ObservedState: item.State,
			IsApproval:    item.TrustedStructuredApproval,
		}
	}
	if len(pairs) > 1 {
		cands := make([]Candidate, 0, len(pairs))
		for _, p := range pairs {
			cands = append(cands, Candidate{
				ItemID:    item.ID,
				ProjectID: item.Target.ProjectID,
				AgentName: item.Target.AgentName,
				SessionID: item.Target.SessionID,
				ClientID:  p.client.ClientID,
				WindowID:  p.window.WindowID,
				PaneID:    livePane.Target.PaneID,
			})
		}
		return FocusOutcome{
			Decision:      DecisionChoose,
			Reason:        "multiple attached clients/windows match this pane: choose one",
			Candidates:    cands,
			ObservedState: item.State,
			IsApproval:    item.TrustedStructuredApproval,
		}
	}

	chosen := pairs[0]
	prevWinID, _ := r.adapter.ActiveWindow()
	prev, _ := findWindow(windows, prevWinID)

	if err := r.adapter.FocusWindow(chosen.window.WindowID); err != nil {
		return FocusOutcome{
			Decision: DecisionVerifyFailed,
			Reason:   "compositor refused window focus",
		}
	}
	if err := r.adapter.FocusPane(chosen.client.ClientID, livePane.Target.PaneID); err != nil {
		r.restorePreviousBestEffort(prevWinID, chosen.window.WindowID)
		return FocusOutcome{
			Decision:      DecisionVerifyFailed,
			Reason:        "the agent in that window could not be shown",
			PriorWindowID: prevWinID,
		}
	}

	gotWin, _ := r.adapter.ActiveWindow()
	gotPane, _ := r.adapter.ActivePane()
	if gotWin != chosen.window.WindowID || gotPane != livePane.Target.PaneID {
		r.restorePreviousBestEffort(prevWinID, chosen.window.WindowID)
		return FocusOutcome{
			Decision:      DecisionVerifyFailed,
			Reason:        fmt.Sprintf("focus verification mismatch (got window=%q pane=%q)", gotWin, gotPane),
			ClientID:      chosen.client.ClientID,
			WindowID:      gotWin,
			PaneID:        gotPane,
			PriorWindowID: prevWinID,
		}
	}

	if prevWinID == "" {
		r.prior = PriorFocus{} // From an empty workspace. An older window is not the one that was left.
	} else if prevWinID != chosen.window.WindowID {
		r.prior = PriorFocus{
			WindowID: prevWinID,
			AppID:    prev.AppID,
			StableID: prev.StableID,
			Valid:    true,
		}
	}

	return FocusOutcome{
		Decision:      DecisionFocused,
		Reason:        "verified compositor window, attached client, and Herdr pane",
		ClientID:      chosen.client.ClientID,
		WindowID:      chosen.window.WindowID,
		PaneID:        livePane.Target.PaneID,
		ProcessGen:    livePane.Target.ProcessGen,
		PriorWindowID: r.prior.WindowID,
		FocusChanged:  true,
		Verified:      true,
		ObservedState: item.State,
		IsApproval:    item.TrustedStructuredApproval,
	}
}

// Back returns focus to the independently recorded prior window if it still
// exists. It never reopens a closed window.
func (r *Reducer) Back() FocusOutcome {
	if !r.prior.Valid || r.prior.WindowID == "" {
		return FocusOutcome{
			Decision: DecisionNoPrior,
			Reason:   "no prior window recorded",
		}
	}
	windows, err := r.adapter.ListWindows()
	if err != nil {
		return FocusOutcome{
			Decision: DecisionUnavailable,
			Reason:   "compositor window inventory unavailable",
		}
	}
	if w, ok := findWindow(windows, r.prior.WindowID); !ok || !r.prior.is(w) {
		closedID := r.prior.WindowID
		r.prior = PriorFocus{}
		return FocusOutcome{
			Decision:      DecisionPriorClosed,
			Reason:        "prior window was closed: refusing to reopen",
			PriorWindowID: closedID,
		}
	}
	targetID := r.prior.WindowID
	if err := r.adapter.FocusWindow(targetID); err != nil {
		return FocusOutcome{
			Decision:      DecisionVerifyFailed,
			Reason:        "compositor refused return to prior window",
			PriorWindowID: targetID,
		}
	}
	gotWin, _ := r.adapter.ActiveWindow()
	if gotWin != targetID {
		return FocusOutcome{
			Decision:      DecisionVerifyFailed,
			Reason:        fmt.Sprintf("Back verification mismatch (got window=%q)", gotWin),
			WindowID:      gotWin,
			PriorWindowID: targetID,
		}
	}
	r.prior = PriorFocus{}
	return FocusOutcome{
		Decision:      DecisionReturned,
		Reason:        "returned to verified prior window",
		WindowID:      targetID,
		PriorWindowID: targetID,
		FocusChanged:  true,
		Verified:      true,
	}
}

type clientWindowPair struct {
	client HerdrClient
	window CompositorWindow
}

func pairClientsWithWindows(pane HerdrPane, windows []CompositorWindow, preferredClientID string) []clientWindowPair {
	var pairs []clientWindowPair
	for _, client := range pane.AttachedClients {
		if preferredClientID != "" && client.ClientID != preferredClientID {
			continue
		}
		for _, w := range windows {
			if clientMatchesWindow(client, pane.Target.AppID, w) {
				pairs = append(pairs, clientWindowPair{client: client, window: w})
			}
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].client.ClientID != pairs[j].client.ClientID {
			return pairs[i].client.ClientID < pairs[j].client.ClientID
		}
		return pairs[i].window.WindowID < pairs[j].window.WindowID
	})
	return pairs
}

func clientMatchesWindow(client HerdrClient, paneAppID string, w CompositorWindow) bool {
	if client.WindowID != "" {
		if w.WindowID != client.WindowID {
			return false
		}
		// If both carry an app ID, they must agree so a recycled window ID cannot spoof a project.
		if client.AppID != "" && w.AppID != "" && client.AppID != w.AppID {
			return false
		}
		return true
	}
	if w.ClientID != "" && w.ClientID == client.ClientID {
		return true
	}
	appID := nonEmpty(client.AppID, paneAppID)
	return appID != "" && w.AppID == appID
}

func (r *Reducer) findMatches(req SelectRequest) []ReviewItem {
	if req.ItemID != "" {
		if item, ok := r.items[req.ItemID]; ok {
			return []ReviewItem{item}
		}
		return nil
	}
	var out []ReviewItem
	for _, id := range r.order {
		item := r.items[id]
		if req.ProjectID != "" && item.Target.ProjectID != req.ProjectID {
			continue
		}
		if req.AgentName != "" && item.Target.AgentName != req.AgentName {
			continue
		}
		out = append(out, item)
	}
	return out
}

// restorePreviousBestEffort undoes a click that went wrong on the way. Whoever
// has gone to a third window meanwhile stays there.
func (r *Reducer) restorePreviousBestEffort(prevWinID, targetWinID string) {
	if at, err := r.adapter.ActiveWindow(); prevWinID == "" || err != nil || at != targetWinID {
		return
	}
	windows, err := r.adapter.ListWindows()
	if _, ok := findWindow(windows, prevWinID); err == nil && ok {
		_ = r.adapter.FocusWindow(prevWinID)
	}
}

// is reports whether this is still the window from before. The compositor may
// give a new window the number of a closed one.
func (p PriorFocus) is(w CompositorWindow) bool {
	return p.AppID == w.AppID && p.StableID == w.StableID
}

func targetsMatch(expected, actual TargetIdentity) bool {
	if expected.MachineID != "" && expected.MachineID != actual.MachineID {
		return false
	}
	if expected.ProjectID != "" && expected.ProjectID != actual.ProjectID {
		return false
	}
	if expected.SessionID != "" && expected.SessionID != actual.SessionID {
		return false
	}
	if expected.PaneID != "" && expected.PaneID != actual.PaneID {
		return false
	}
	if expected.ProcessGen != 0 && expected.ProcessGen != actual.ProcessGen {
		return false
	}
	if expected.EventRev != 0 && expected.EventRev != actual.EventRev {
		return false
	}
	return true
}

func findWindow(windows []CompositorWindow, id string) (CompositorWindow, bool) {
	for _, w := range windows {
		if w.WindowID == id {
			return w, true
		}
	}
	return CompositorWindow{}, false
}
