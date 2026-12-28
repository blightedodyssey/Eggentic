package tiles

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// Result is how a click ended, for the panel. It can only show the cards again
// and say why, so it gets one word instead of the reasons in the outcome.
type Result struct {
	Went bool `json:"went"`
	// Why not: gone, busy, nowhere or failed.
	Why string `json:"why,omitempty"`
	// Back is whether there is a window to go back to now.
	Back bool `json:"back"`

	Outcome queue.FocusOutcome `json:"outcome"`
}

// Show goes to the agent on a card, by the ID that the card has. The ID also
// says which run of the agent it was, so an old card leads nowhere.
func Show(dir string, c Compositor, card string) Result {
	a := New(dir, c)
	r := queue.NewReducer(a)
	r.Remember(remembered(dir))

	session, tile, _ := strings.Cut(card, "/")
	panes, err := a.read(session)
	if err != nil && !errors.Is(err, queue.ErrNotFound) {
		return result(r, queue.FocusOutcome{Decision: queue.DecisionUnavailable, Reason: err.Error()})
	}
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 1, Panes: panes})

	req := queue.SelectRequest{Deliberate: true, ItemID: "none"}
	pane, gen := split(session, tile)
	for _, it := range r.Items() {
		if it.Target.PaneID == pane && it.Target.ProcessGen == gen {
			req.ItemID, req.Expected = it.ID, &it.Target
		}
	}
	out := r.Select(req)
	if out.Decision == queue.DecisionFocused {
		remember(dir, r.Prior())
	}
	return result(r, out)
}

// Back goes to the window that the last click left.
func Back(dir string, c Compositor) Result {
	r := queue.NewReducer(New(dir, c))
	r.Remember(remembered(dir))
	out := r.Back()
	remember(dir, r.Prior())
	return result(r, out)
}

func result(r *queue.Reducer, out queue.FocusOutcome) Result {
	res := Result{Back: r.Prior().Valid, Outcome: out}
	switch out.Decision {
	case queue.DecisionFocused, queue.DecisionReturned:
		res.Went = true
	case queue.DecisionStale, queue.DecisionPriorClosed, queue.DecisionNoPrior:
		res.Why = "gone"
	case queue.DecisionBusy:
		res.Why = "busy"
	case queue.DecisionDetached:
		res.Why = "nowhere"
	default:
		res.Why = "failed"
	}
	return res
}

// backFile holds the window for Back between two clicks. It is in the runtime
// folder, so it goes with the session, like the windows.
func backFile(dir string) string { return filepath.Join(dir, "back.json") }

func remembered(dir string) queue.PriorFocus {
	var p queue.PriorFocus
	raw, err := os.ReadFile(backFile(dir))
	if err != nil || json.Unmarshal(raw, &p) != nil {
		return queue.PriorFocus{}
	}
	return p
}

// remember is best effort: without the file there is only no way back.
func remember(dir string, p queue.PriorFocus) {
	if !p.Valid {
		_ = os.Remove(backFile(dir))
		return
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return
	}
	next := backFile(dir) + ".new"
	if err := os.WriteFile(next, raw, 0o600); err == nil {
		_ = os.Rename(next, backFile(dir))
	}
}
