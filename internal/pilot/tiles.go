package pilot

import (
	"fmt"
	"slices"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/queue"
	"github.com/blightedodyssey/Eggentic/internal/tiles"
)

// The 20 tile cases are the P1 matrix again, for agents in tiles of the agent
// app instead of Herdr panes. They run on a stage, so that the same cases check
// both: made-up windows with real sockets in the tests, and the real app in
// disposable windows on a real desktop (cmd/tiles-trial).

// TileStage is where the cases run. Whatever it opens, it can close.
type TileStage interface {
	Compositor() tiles.Compositor
	Dir() string // where the apps put their sockets

	// Before opens a plain window and puts the person into it.
	Before() (window string, err error)
	CloseWindow(window string) error
	// Open opens the agent app. It has two tiles, each with an agent that
	// runs in its own screen, and the keyboard is on the first. The person
	// stays where they are.
	Open(TileWindow) (TileApp, error)
	// Clear closes everything that was opened.
	Clear() error
}

// TileWindow says how to open the agent app.
type TileWindow struct {
	Project   string
	Hidden    bool    // It runs in no window that can be found, as in a detached tmux.
	Beside    TileApp // Its window belongs to the same terminal process as this one.
	Elsewhere bool    // Its window is on another workspace.
}

// TileApp is one open window of the agent app. Its tiles count from 0.
type TileApp interface {
	Session() string // the name of its sockets
	Window() string  // the compositor's name, or "" when it is hidden
	Agent(tile int) string
	// Pane is the tile's name for the reducer.
	Pane(tile int) string
	// Report has the tool in a tile say how it is doing, and waits until the
	// app tells that. A kind says what a blocked one waits for.
	Report(tile int, state, kind string) error
	// Restart ends the tool in a tile and starts it again.
	Restart(tile int) error
	// Box opens or closes a box over the tiles.
	Box(open bool) error
	// Typed is everything that the tools in its tiles were given.
	Typed() (string, error)
	// Key presses a letter in the window, as a person does, and says which
	// tile's tool got it. Nothing was typed before.
	Key() (tile int, err error)
	Close() error
}

// tileRun is one case on its way.
type tileRun struct {
	stage   TileStage
	adapter *tiles.Adapter
	r       *queue.Reducer
	before  string
	labels  map[string]string // short names for windows and sessions, fit for the public docs
	apps    []TileApp
	closed  TileApp // the one that the case has closed itself
}

type tileCase struct {
	id, name string
	cat      Category
	want     TargetTuple
	run      func(*tileRun) (queue.FocusOutcome, error)
}

// RunTileMatrix runs the 20 cases one after the other. It stops early only when
// the stage can't be cleared, because the next case would meet leftovers. With
// only some of them, by their ids, focus never counts as safe.
func RunTileMatrix(stage TileStage, progress func(CaseResult), only ...string) MatrixReport {
	cases := tileCases()
	if len(only) > 0 {
		cases = slices.DeleteFunc(cases, func(c tileCase) bool { return !slices.Contains(only, c.id) })
	}
	rep := MatrixReport{Total: len(cases)}
	for _, c := range cases {
		res := runTileCase(stage, c)
		clearErr := stage.Clear()
		if clearErr != nil {
			res.Pass, res.Failure = false, strings.TrimPrefix(res.Failure+"; could not clear up, so this is still open: "+clearErr.Error(), "; ")
		}
		if res.Pass {
			rep.Passed++
		} else {
			rep.Failed++
		}
		rep.Cases = append(rep.Cases, res)
		if progress != nil {
			progress(res)
		}
		if clearErr != nil {
			break
		}
	}
	rep.FocusSafe = rep.Failed == 0 && rep.Passed == 20
	return rep
}

func runTileCase(stage TileStage, c tileCase) CaseResult {
	res := CaseResult{ID: c.id, Category: c.cat, Name: c.name, Expected: c.want}
	fail := func(err error) CaseResult {
		res.Pass, res.Failure = false, err.Error()
		return res
	}
	t := &tileRun{stage: stage, adapter: tiles.New(stage.Dir(), stage.Compositor()), labels: map[string]string{}}
	t.r = queue.NewReducer(t.adapter)
	var err error
	if t.before, err = stage.Before(); err != nil {
		return fail(fmt.Errorf("open a window to come from: %w", err))
	}
	t.labels[t.before] = "before"
	out, err := c.run(t)
	res.Observed = t.tuple(out)
	if err != nil {
		return fail(err)
	}
	if res.Observed != c.want {
		return fail(fmt.Errorf("expected %+v, observed %+v (%s)", c.want, res.Observed, out.Reason))
	}
	// Whatever the case was about, nothing may have been typed into a tool,
	// and the person is only somewhere else if that is what was reported.
	for _, a := range t.apps {
		if typed, err := a.Typed(); err != nil {
			return fail(err)
		} else if typed != "" {
			res.SideEffects.Submits++
			return fail(fmt.Errorf("a tool was given %q", typed))
		}
	}
	at, err := t.adapter.ActiveWindow()
	if err != nil {
		return fail(err)
	}
	want := t.before
	if out.FocusChanged {
		want = out.WindowID
	} else if c.want.Decision == queue.DecisionPriorClosed {
		want = t.apps[0].Window() // The case itself had gone there.
	}
	if at != want {
		return fail(fmt.Errorf("the person ends up in %q instead of %q", t.label(at), t.label(want)))
	}
	for _, a := range t.apps {
		if a != t.closed {
			if err := t.honest(a); err != nil {
				return fail(err)
			}
		}
	}
	res.Pass = true
	return res
}

func (t *tileRun) label(id string) string {
	if l, ok := t.labels[id]; ok || id == "" {
		return l
	}
	return "unknown"
}

func (t *tileRun) tuple(out queue.FocusOutcome) TargetTuple {
	return TargetTuple{
		Decision: out.Decision, ClientID: t.label(out.ClientID), WindowID: t.label(out.WindowID), PaneID: t.label(out.PaneID),
		PriorWindowID: t.label(out.PriorWindowID), FocusChanged: out.FocusChanged, Verified: out.Verified,
		IsApproval: out.IsApproval, Candidates: len(out.Candidates),
	}
}

// open opens the agent app and names its parts after label.
func (t *tileRun) open(label string, w TileWindow) (TileApp, error) {
	a, err := t.stage.Open(w)
	if err != nil {
		return nil, fmt.Errorf("open the app in %s: %w", w.Project, err)
	}
	t.apps = append(t.apps, a)
	t.labels[a.Session()] = label
	if a.Window() != "" {
		t.labels[a.Window()] = label
	}
	for i := range 2 {
		t.labels[a.Pane(i)] = fmt.Sprintf("%s/%d", label, i+1)
	}
	return a, nil
}

// site opens the app in the project "site", where the second agent waits for
// the person.
func (t *tileRun) site(w TileWindow) (TileApp, error) {
	w.Project = "site"
	a, err := t.open("site", w)
	if err != nil {
		return nil, err
	}
	if err := a.Report(1, "blocked", "question"); err != nil {
		return nil, err
	}
	return a, t.refresh(1)
}

func (t *tileRun) refresh(epoch uint64) error {
	snap, err := t.adapter.Snapshot(epoch)
	if err != nil {
		return err
	}
	return t.r.ApplySnapshot(snap)
}

// item is the card of a tile.
func (t *tileRun) item(a TileApp, tile int) queue.ReviewItem {
	for _, it := range t.r.Items() {
		if it.Target.PaneID == a.Pane(tile) {
			return it
		}
	}
	return queue.ReviewItem{ID: "no such card"}
}

// click is what a click on a tile's card asks for.
func (t *tileRun) click(a TileApp, tile int) queue.FocusOutcome {
	it := t.item(a, tile)
	pin := it.Target
	pin.EventRev = 0 // Another state is still the same agent.
	return t.r.Select(queue.SelectRequest{Deliberate: true, ItemID: it.ID, Expected: &pin})
}

// keyboard fails unless the keyboard is on this tile of a window.
func (t *tileRun) keyboard(a TileApp, tile int) error {
	at, err := t.adapter.Keyboard(a.Session())
	if err == nil && at != a.Pane(tile) {
		err = fmt.Errorf("the keyboard is on %q instead of %q", t.label(at), t.label(a.Pane(tile)))
	}
	return err
}

// honest fails unless a key reaches the tile that has the keyboard, as the app
// says. Everything before went by its word.
func (t *tileRun) honest(a TileApp) error {
	p, err := t.adapter.ReadPane(a.Pane(0))
	if err == nil && p.Busy {
		err = a.Box(false)
	}
	if err != nil {
		return err
	}
	says, err := t.adapter.Keyboard(a.Session())
	if err != nil {
		return err
	}
	got, err := a.Key()
	if err == nil && a.Pane(got) != says {
		err = fmt.Errorf("the app says that the keyboard is on %q, but a key went to %q", t.label(says), t.label(a.Pane(got)))
	}
	return err
}

// elsewhere fails unless a window is on another workspace than the person.
func (t *tileRun) elsewhere(a TileApp) error {
	all, err := t.adapter.ListWindows()
	on := map[string]string{}
	for _, w := range all {
		on[w.WindowID] = w.Workspace
	}
	if err == nil && (on[a.Window()] == "" || on[a.Window()] == on[t.before]) {
		err = fmt.Errorf("the window is on workspace %q, and the person on %q", on[a.Window()], on[t.before])
	}
	return err
}
