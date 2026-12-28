package pilot

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/queue"
	"github.com/blightedodyssey/Eggentic/internal/tiles"
)

// wentTo is what a click on the second tile of a window has to do.
func wentTo(label string) TargetTuple {
	return TargetTuple{
		Decision: queue.DecisionFocused, ClientID: label, WindowID: label, PaneID: label + "/2",
		PriorWindowID: "before", FocusChanged: true, Verified: true,
	}
}

// stayed is a click that moves nothing.
func stayed(d queue.DecisionKind) TargetTuple { return TargetTuple{Decision: d} }

func (t *tileRun) none() queue.FocusOutcome { return queue.FocusOutcome{} }

func tileCases() []tileCase {
	choose := TargetTuple{Decision: queue.DecisionChoose, Candidates: 2}
	return []tileCase{
		// --- Group 1: going there and back ---
		{"T-01", "A waiting agent in the second tile", CatNormalAndBack, wentTo("site"), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			return t.click(a, 1), t.keyboard(a, 1)
		}},
		{"T-02", "Back to the window from before", CatNormalAndBack, TargetTuple{
			Decision: queue.DecisionReturned, WindowID: "before", PriorWindowID: "before", FocusChanged: true, Verified: true,
		}, func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			if out := t.click(a, 1); !out.Verified {
				return out, errors.New("never got there: " + out.Reason)
			}
			return t.r.Back(), nil
		}},
		{"T-03", "News from an agent never moves anybody", CatNormalAndBack, stayed(queue.DecisionRejected), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			if err := a.Report(1, "done", ""); err != nil {
				return t.none(), err
			}
			if ok, why := t.r.ApplyEvent(queue.Event{Kind: queue.EventStatusChanged, PaneID: a.Pane(1), Thin: true}); !ok {
				return t.none(), errors.New("the news was not taken in: " + why)
			}
			if s := t.item(a, 1).State; s != queue.StateDone {
				return t.none(), fmt.Errorf("the card says %q", s)
			}
			return t.r.Select(queue.SelectRequest{ItemID: t.item(a, 1).ID}), t.keyboard(a, 0)
		}},
		{"T-04", "Back never opens a closed window again", CatNormalAndBack, TargetTuple{
			Decision: queue.DecisionPriorClosed, PriorWindowID: "before",
		}, func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			if out := t.click(a, 1); !out.Verified {
				return out, errors.New("never got there: " + out.Reason)
			}
			if err := t.stage.CloseWindow(t.before); err != nil {
				return t.none(), err
			}
			return t.r.Back(), nil
		}},
		{"T-05", "Going to a question answers nothing", CatNormalAndBack, wentTo("site"), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			// What a tool shows in its own screen is never an approval.
			if err := a.Report(1, "blocked", "permission"); err != nil {
				return t.none(), err
			}
			if err := t.refresh(2); err != nil {
				return t.none(), err
			}
			out := t.click(a, 1)
			if err := t.refresh(3); err != nil {
				return out, err
			}
			if it := t.item(a, 1); it.State != queue.StateBlocked || it.TrustedStructuredApproval {
				return out, fmt.Errorf("after it the card says %q, approval %t", it.State, it.TrustedStructuredApproval)
			}
			return out, nil
		}},

		// --- Group 2: the same names twice ---
		{"T-06", "The same agent in two projects", CatDuplicateNames, choose, func(t *tileRun) (queue.FocusOutcome, error) {
			a, _, err := t.two("shop", TileWindow{Project: "shop"})
			if err != nil {
				return t.none(), err
			}
			return t.r.Select(queue.SelectRequest{Deliberate: true, AgentName: a.Agent(1)}), nil
		}},
		{"T-07", "The project tells them apart", CatDuplicateNames, wentTo("shop"), func(t *tileRun) (queue.FocusOutcome, error) {
			a, b, err := t.two("shop", TileWindow{Project: "shop"})
			if err != nil {
				return t.none(), err
			}
			out := t.r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "shop", AgentName: a.Agent(1)})
			return out, errors.Join(t.keyboard(a, 0), t.keyboard(b, 1))
		}},
		{"T-08", "Two windows of one project", CatDuplicateNames, choose, func(t *tileRun) (queue.FocusOutcome, error) {
			a, _, err := t.two("second", TileWindow{Project: "site"})
			if err != nil {
				return t.none(), err
			}
			return t.r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "site", AgentName: a.Agent(1)}), nil
		}},
		{"T-09", "The card tells them apart", CatDuplicateNames, wentTo("second"), func(t *tileRun) (queue.FocusOutcome, error) {
			a, b, err := t.two("second", TileWindow{Project: "site"})
			if err != nil {
				return t.none(), err
			}
			return t.click(b, 1), errors.Join(t.keyboard(a, 0), t.keyboard(b, 1))
		}},
		{"T-10", "Two windows of one terminal that look the same", CatDuplicateNames, TargetTuple{
			Decision: queue.DecisionDetached, PaneID: "second/2",
		}, func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			b, err := t.open("second", TileWindow{Project: "site", Beside: a})
			if err != nil {
				return t.none(), err
			}
			if err := t.refresh(2); err != nil {
				return t.none(), err
			}
			return t.click(b, 1), nil // Nobody can tell which one it is, so nobody guesses.
		}},

		// --- Group 3: old cards ---
		{"T-11", "The connection to the apps is lost", CatStaleAndReused, stayed(queue.DecisionRefresh), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			t.r.ApplyEvent(queue.Event{Kind: queue.EventDisconnect})
			return t.click(a, 1), t.keyboard(a, 0)
		}},
		{"T-12", "The agent was started again since", CatStaleAndReused, stayed(queue.DecisionStale), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			if err := a.Restart(1); err != nil {
				return t.none(), err
			}
			return t.click(a, 1), nil
		}},
		{"T-13", "The same news twice counts once", CatStaleAndReused, wentTo("site"), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			again := queue.Event{Kind: queue.EventStatusChanged, PaneID: a.Pane(1), Thin: true}
			if ok, why := t.r.ApplyEvent(again); ok || t.r.Stats().DeduplicatedCount != 1 {
				return t.none(), errors.New("it was taken in again: " + why)
			}
			return t.click(a, 1), nil
		}},
		{"T-14", "Its window was closed and opened again", CatStaleAndReused, wentTo("again"), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			t.closed = a
			if err := a.Close(); err != nil {
				return t.none(), err
			}
			b, err := t.open("again", TileWindow{Project: "site"})
			if err != nil {
				return t.none(), err
			}
			if old := t.click(a, 1); old.Decision != queue.DecisionStale || old.FocusChanged {
				return old, errors.New("the old card still goes somewhere")
			}
			if err := t.refresh(2); err != nil {
				return t.none(), err
			}
			if n := len(t.r.Items()); n != 2 {
				return t.none(), fmt.Errorf("there are %d cards for two tiles", n)
			}
			return t.click(b, 1), nil
		}},
		{"T-15", "Nothing but going there is possible", CatStaleAndReused, stayed(queue.DecisionRejected), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			for _, words := range []string{`"kind":"approve","tile":%q`, `"kind":"type","tile":%q,"text":"yes"`, `"kind":"show","tile":%q,"text":"yes"`, `"kind":"stop","tile":%q`} {
				tile := strings.TrimPrefix(a.Pane(1), a.Session()+"/") + ".1"
				if err := refused(filepath.Join(t.stage.Dir(), "doors", a.Session()+".sock"), fmt.Sprintf(words, tile)); err != nil {
					return t.none(), err
				}
			}
			it := t.item(a, 1)
			out := t.r.Select(queue.SelectRequest{Deliberate: true, ItemID: it.ID, RequestedApprove: true, RequestedSubmit: true, RequestedLaunch: true})
			if err := t.refresh(2); err != nil {
				return out, err
			}
			if now := t.item(a, 1); now.State != it.State {
				return out, fmt.Errorf("the agent went from %q to %q", it.State, now.State)
			}
			return out, t.keyboard(a, 0)
		}},

		// --- Group 4: windows that can't be reached, or come back ---
		{"T-16", "The app runs in no window", CatDetachedReconn, TargetTuple{
			Decision: queue.DecisionDetached, PaneID: "site/2",
		}, func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{Hidden: true})
			if err != nil {
				return t.none(), err
			}
			was, err := t.adapter.ListWindows()
			if err != nil {
				return t.none(), err
			}
			out := t.click(a, 1)
			now, err := t.adapter.ListWindows()
			if err == nil && len(now) != len(was) {
				err = fmt.Errorf("there were %d windows, and now there are %d", len(was), len(now))
			}
			return out, errors.Join(err, t.keyboard(a, 0))
		}},
		{"T-17", "A box is open over the tiles", CatDetachedReconn, TargetTuple{
			Decision: queue.DecisionUnavailable, PaneID: "site/2",
		}, func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			if err := a.Box(true); err != nil {
				return t.none(), err
			}
			if out := t.click(a, 1); out.Decision != queue.DecisionUnavailable {
				return out, errors.New("it did not wait for the box")
			}
			if err := a.Box(false); err != nil {
				return t.none(), err
			}
			if out := t.click(a, 1); !out.Verified {
				return out, errors.New("without the box it still can't go there: " + out.Reason)
			}
			if out := t.r.Back(); !out.Verified {
				return out, errors.New("it can't come back: " + out.Reason)
			}
			if err := a.Box(true); err != nil {
				return t.none(), err
			}
			return t.click(a, 1), nil
		}},
		{"T-18", "The window is on another workspace", CatDetachedReconn, TargetTuple{
			Decision: queue.DecisionReturned, WindowID: "before", PriorWindowID: "before", FocusChanged: true, Verified: true,
		}, func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{Elsewhere: true})
			if err != nil {
				return t.none(), err
			}
			if err := t.elsewhere(a); err != nil {
				return t.none(), err
			}
			if out := t.click(a, 1); !out.Verified {
				return out, errors.New("never got there: " + out.Reason)
			}
			return t.r.Back(), t.keyboard(a, 1)
		}},
		{"T-19", "The service was started again", CatDetachedReconn, wentTo("site"), func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			t.adapter = tiles.New(t.stage.Dir(), t.stage.Compositor())
			t.r = queue.NewReducer(t.adapter)
			if out := t.click(a, 1); out.FocusChanged {
				return out, errors.New("it went somewhere before it knew of any agent")
			}
			if err := t.refresh(1); err != nil {
				return t.none(), err
			}
			return t.click(a, 1), nil
		}},
		{"T-20", "The agent is started again on the way there", CatDetachedReconn, TargetTuple{
			Decision: queue.DecisionVerifyFailed, PriorWindowID: "before",
		}, func(t *tileRun) (queue.FocusOutcome, error) {
			a, err := t.site(TileWindow{})
			if err != nil {
				return t.none(), err
			}
			late := &interrupted{Adapter: t.adapter, first: func() error { return a.Restart(1) }}
			t.r = queue.NewReducer(late)
			if err := t.refresh(1); err != nil {
				return t.none(), err
			}
			return t.click(a, 1), late.err
		}},
	}
}

// two opens "site", and another window beside it where the second agent waits
// as well.
func (t *tileRun) two(label string, w TileWindow) (a, b TileApp, err error) {
	if a, err = t.site(TileWindow{}); err != nil {
		return nil, nil, err
	}
	if b, err = t.open(label, w); err != nil {
		return nil, nil, err
	}
	if err = b.Report(1, "blocked", "question"); err != nil {
		return nil, nil, err
	}
	return a, b, t.refresh(2)
}

// interrupted has something happen after the window has come to the front, and
// before its tile is shown.
type interrupted struct {
	*tiles.Adapter
	first func() error
	err   error
}

func (i *interrupted) FocusPane(session, pane string) error {
	if i.err = i.first(); i.err != nil {
		return i.err
	}
	return i.Adapter.FocusPane(session, pane)
}

// refused sends words to a door that it must not know.
func refused(path, words string) error {
	c, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(c, "{\"protocol\":%q,%s}\n", tiles.DoorProtocol, words); err != nil {
		return err
	}
	said, err := bufio.NewReader(c).ReadString('\n')
	if err == nil && !strings.Contains(said, `"kind":"no"`) {
		err = fmt.Errorf("the door did not refuse %s, but said %.200q", words, said)
	}
	return err
}
