package workspace_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/hyprtest"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

// three opens Editor on the left, Notes top right and Terminal bottom right.
func three(d *hyprtest.Desktop) (editor, notes, terminal *hyprtest.Window) {
	return d.Open("editor", "main.go", 1), d.Open("notes", "Plan", 1), d.Open("terminal", "~", 1)
}

func engineOn(t *testing.T, d *hyprtest.Desktop) (*workspace.Engine, *workspace.LiveDesk) {
	t.Helper()
	desk := workspace.NewLiveDesk(d, "")
	e := workspace.NewEngine(desk)
	e.SetUndoPath(filepath.Join(t.TempDir(), "last-undo.json"))
	return e, desk
}

func rectOf(t *testing.T, d *hyprtest.Desktop, w *hyprtest.Window) hyprtest.Rect {
	t.Helper()
	got, ok := d.Get(w.Address)
	if !ok {
		t.Fatalf("%s is gone", w.Class)
	}
	return got.Rect
}

func TestSwapAndUndo(t *testing.T) {
	d := hyprtest.New()
	editor, _, terminal := three(d)
	left, corner := rectOf(t, d, editor), rectOf(t, d, terminal)
	e, _ := engineOn(t, d)
	if err := e.Change(workspace.Change{Kind: workspace.ChangeSwap, WindowID: editor.Address, OtherID: terminal.Address}); err != nil {
		t.Fatal(err)
	}
	if rectOf(t, d, editor) != corner || rectOf(t, d, terminal) != left {
		t.Fatal("the two tiles did not trade places")
	}
	res, err := e.Undo()
	if err != nil || !res.Undone {
		t.Fatalf("undo: %+v, %v", res, err)
	}
	if rectOf(t, d, editor) != left || rectOf(t, d, terminal) != corner {
		t.Fatal("undo did not bring the places back")
	}
	if again, _ := e.Undo(); again.Undone {
		t.Fatal("an undo works only once")
	}
}

func TestPinATileAndUndoPutsItBackIntoItsPlace(t *testing.T) {
	d := hyprtest.New()
	editor, notes, terminal := three(d)
	d.ByHand(editor, 200, 0)
	d.ByHand(notes, 0, -120)
	before := []hyprtest.Rect{rectOf(t, d, editor), rectOf(t, d, notes), rectOf(t, d, terminal)}
	e, _ := engineOn(t, d)
	at := workspace.PixelRect{X: 1200, Y: 600, W: 600, H: 400}
	if err := e.Change(workspace.Change{Kind: workspace.ChangePin, WindowID: editor.Address, MonitorID: "eDP-1", Rect: at}); err != nil {
		t.Fatal(err)
	}
	if w, _ := d.Get(editor.Address); !w.Pinned || !w.Floating || w.Rect != (hyprtest.Rect{X: 1200, Y: 600, W: 600, H: 400}) {
		t.Fatalf("not pinned at its place: %+v", w)
	}
	if _, err := e.Undo(); err != nil {
		t.Fatal(err)
	}
	for i, w := range []*hyprtest.Window{editor, notes, terminal} {
		got, _ := d.Get(w.Address)
		if got.Floating || got.Pinned || !close(got.Rect, before[i]) {
			t.Errorf("%s: got %+v, want a tile at %+v", w.Class, got.Rect, before[i])
		}
	}
}

func close(a, b hyprtest.Rect) bool {
	near := func(x, y int) bool { return x-y < 5 && y-x < 5 }
	return near(a.X, b.X) && near(a.Y, b.Y) && near(a.W, b.W) && near(a.H, b.H)
}

func TestArrangeTilesFromAnyOrder(t *testing.T) {
	d := hyprtest.New()
	windows := []*hyprtest.Window{}
	for _, name := range []string{"a", "b", "c", "d"} {
		windows = append(windows, d.Open(name, name, 1))
	}
	d.ByHand(windows[0], -250, 0)
	d.ByHand(windows[1], 0, 130)
	want := []workspace.TileSlot{}
	for _, w := range windows {
		r := rectOf(t, d, w)
		want = append(want, workspace.TileSlot{WindowID: w.Address, Rect: workspace.PixelRect(r)})
	}
	desk := workspace.NewLiveDesk(d, "")
	// Turn everything around, then ask for the old picture.
	for _, pair := range [][2]int{{0, 3}, {1, 2}, {0, 1}} {
		if err := desk.SwapTiles(windows[pair[0]].Address, windows[pair[1]].Address); err != nil {
			t.Fatal(err)
		}
	}
	d.ByHand(windows[2], 300, 200)
	if err := workspace.ArrangeTiles(desk, want); err != nil {
		t.Fatal(err)
	}
	for i, w := range windows {
		if got := rectOf(t, d, w); !close(got, hyprtest.Rect(want[i].Rect)) {
			t.Errorf("%s: got %+v, want %+v", w.Class, got, want[i].Rect)
		}
	}
}

// Hyprland answers "ok" for a window that is gone already.
func TestChangeOnAWindowThatClosesInBetween(t *testing.T) {
	d := hyprtest.New()
	editor, _, _ := three(d)
	d.Before = func(string) { d.Close(editor.Address) }
	e, _ := engineOn(t, d)
	err := e.Change(workspace.Change{Kind: workspace.ChangeSpace, WindowID: editor.Address, WorkspaceID: 2})
	if !errors.Is(err, workspace.ErrNotApplied) {
		t.Fatalf("got %v, want ErrNotApplied", err)
	}
}

func TestGuardRefusesAReplacedWindowAndALock(t *testing.T) {
	d := hyprtest.New()
	editor, notes, _ := three(d)
	desk := workspace.NewLiveDesk(d, "")
	windows, err := desk.Windows()
	if err != nil {
		t.Fatal(err)
	}
	locked := errors.New("locked")
	var lock error
	g := workspace.NewGuard(desk, func() error { return lock }, windows)
	d.Replace(editor.Address, "bank", "Transfer")
	if err := g.MoveWindowToWorkspace(editor.Address, 2); !errors.Is(err, workspace.ErrWindowNotFound) {
		t.Errorf("replaced window: got %v", err)
	}
	if err := g.SwapTiles(notes.Address, editor.Address); !errors.Is(err, workspace.ErrWindowNotFound) {
		t.Errorf("swap with a replaced window: got %v", err)
	}
	lock = locked
	for name, step := range map[string]func() error{
		"mode":   func() error { return g.SetWorkspaceMode(1, workspace.ModeFreeform) },
		"move":   func() error { return g.MoveWindowToWorkspace(notes.Address, 2) },
		"place":  func() error { return g.PlaceFloating(notes.Address, "eDP-1", workspace.PixelRect{W: 9, H: 9}) },
		"ratio":  func() error { return g.SetTileRatio(notes.Address, 0.5) },
		"scroll": func() error { return g.SetScrollOrder(1, []string{notes.Address}) },
		"tile":   func() error { return g.TileWindow(notes.Address) },
		"swap":   func() error { return g.SwapTiles(notes.Address, notes.Address) },
		"resize": func() error { return g.ResizeTile(notes.Address, 5, 5) },
		"pin":    func() error { return g.SetPinned(notes.Address, true) },
	} {
		if err := step(); !errors.Is(err, locked) {
			t.Errorf("%s while locked: got %v", name, err)
		}
	}
	if got := d.Changes(); len(got) != 0 {
		t.Errorf("nothing may reach the compositor, got %q", got)
	}
}

func TestUndoAfterAChangeByHand(t *testing.T) {
	d := hyprtest.New()
	d.Modes[1] = "floating"
	a, b := d.Open("a", "a", 1), d.Open("b", "b", 1)
	priorA, e := rectOf(t, d, a), (*workspace.Engine)(nil)
	e, _ = engineOn(t, d)
	snap := workspace.LayoutSnapshot{SchemaVersion: 1, Name: "x", WorkspaceID: 1, Mode: workspace.ModeFreeform, Roles: []workspace.RoleSpec{
		{RoleID: "a", AppID: "a", NormRect: &workspace.NormRect{X: 0, Y: 0, W: 0.5, H: 1}},
		{RoleID: "b", AppID: "b", NormRect: &workspace.NormRect{X: 0.5, Y: 0, W: 0.5, H: 1}},
	}}
	if _, err := e.Apply(snap, workspace.ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	mine := hyprtest.Rect{X: 700, Y: 300, W: 500, H: 500}
	d.Edit(func() { b.Rect = mine })
	plan, err := e.PlanUndo()
	if err != nil || len(plan.PutBack) != 1 || len(plan.ByHand) != 1 || plan.ByHand[0].AppID != "b" {
		t.Fatalf("plan %+v, %v", plan, err)
	}
	res, err := e.Undo()
	if err != nil || res.KeptByHand != 1 || res.RestoredWindows != 1 {
		t.Fatalf("undo %+v, %v", res, err)
	}
	if rectOf(t, d, a) != priorA || rectOf(t, d, b) != mine {
		t.Fatalf("a %+v, b %+v", rectOf(t, d, a), rectOf(t, d, b))
	}
}

func TestUndoAfterTheScreenIsUnplugged(t *testing.T) {
	d := hyprtest.New()
	d.Edit(func() {
		d.Monitors = append(d.Monitors, &hyprtest.Monitor{ID: 1, Name: "DP-1", Rect: hyprtest.Rect{X: 1920, W: 2560, H: 1440}, Workspace: 5})
	})
	d.Modes[5] = "floating"
	w := d.Open("a", "a", 5)
	d.Edit(func() { w.Rect = hyprtest.Rect{X: 1920 + 1280, Y: 720, W: 1280, H: 720} })
	e, _ := engineOn(t, d)
	err := e.Change(workspace.Change{Kind: workspace.ChangePlace, WindowID: w.Address, MonitorID: "DP-1", Rect: workspace.PixelRect{X: 1920, Y: 0, W: 1280, H: 1440}})
	if err != nil {
		t.Fatal(err)
	}
	d.Unplug("DP-1")
	if _, err := e.Undo(); err != nil {
		t.Fatal(err)
	}
	if got, want := rectOf(t, d, w), (hyprtest.Rect{X: 960, Y: 555, W: 960, H: 525}); got != want {
		t.Fatalf("got %+v, want the lower right of the laptop %+v", got, want)
	}
}

func TestRestoreIsUndoneAsAWholeWhenItFailsHalfway(t *testing.T) {
	d := hyprtest.New()
	a, b := d.Open("a", "a", 2), d.Open("b", "b", 3)
	e, _ := engineOn(t, d)
	snap := workspace.LayoutSnapshot{SchemaVersion: 1, Name: "x", WorkspaceID: 1, Mode: workspace.ModeTiling, Roles: []workspace.RoleSpec{
		{RoleID: "a", AppID: "a"}, {RoleID: "b", AppID: "b"},
	}}
	d.Before = func(command string) {
		if strings.Contains(command, b.Address) {
			d.Edit(func() { d.Down = true })
		}
	}
	if _, err := e.Apply(snap, workspace.ApplyOptions{}); err == nil {
		t.Fatal("expected an error")
	}
	d.Before = nil
	d.Edit(func() { d.Down = false })
	if _, err := e.Undo(); err != nil {
		t.Fatal(err)
	}
	for w, want := range map[*hyprtest.Window]int{a: 2, b: 3} {
		if got, _ := d.Get(w.Address); got.Workspace != want {
			t.Errorf("%s is on %d, want %d", w.Class, got.Workspace, want)
		}
	}
}

// Without the file, Omarchy reports the old layout and brings it back when
// Hyprland reads its config again.
func TestLayoutIsRememberedTheWayOmarchyDoesIt(t *testing.T) {
	state := t.TempDir()
	d := hyprtest.New()
	desk := workspace.NewLiveDesk(d, state)
	file := filepath.Join(state, "workspace-layouts", "3.lua")
	// A theme with a layout of its own gives the person's layouts back from here.
	own := filepath.Join(state, "theme-layout", "own", "3.lua")
	if err := os.MkdirAll(filepath.Dir(own), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := desk.SetWorkspaceMode(3, workspace.ModeFreeform); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, own} {
		got, err := os.ReadFile(path)
		if want := "o.workspace_mode({ workspace = \"3\", mode = \"floating\" })\n"; err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v, want %q", path, got, err, want)
		}
	}
	if err := desk.SetWorkspaceMode(3, workspace.ModeTiling); err != nil { // The default.
		t.Fatal(err)
	}
	for _, path := range []string{file, own} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("a workspace back on the default follows it, but %s is there: %v", path, err)
		}
	}
}

func TestTileRatioOfAnOlderSnapshot(t *testing.T) {
	d := hyprtest.New()
	d.Open("term", "~", 1)
	d.Open("code", "main.go", 1)
	e, _ := engineOn(t, d)
	snap := workspace.LayoutSnapshot{SchemaVersion: 1, Name: "x", WorkspaceID: 1, Mode: workspace.ModeTiling, Roles: []workspace.RoleSpec{
		{RoleID: "term", AppID: "term", TileRatio: 0.3}, {RoleID: "code", AppID: "code", TileRatio: 0.7},
	}}
	if res, err := e.Apply(snap, workspace.ApplyOptions{}); err != nil || len(res.Warnings) > 0 {
		t.Fatalf("%v, %q", err, res.Warnings)
	}
	if got := rectOf(t, d, d.Windows[0]).W; got < 540 || got > 580 {
		t.Fatalf("30%% of 1920 is 576 with the gaps, got %d", got)
	}
	for _, c := range d.Changes() {
		if strings.Contains(c, "focus") {
			t.Errorf("a restore should not take the focus: %s", c)
		}
	}
}

func TestLiveDeskReadsTheSession(t *testing.T) {
	d := hyprtest.New()
	d.Open("a", "a", 1)
	d.Open("hidden", "x", -98)
	d.Open("b", "b", 4)
	d.Layers = []hyprtest.Layer{{Namespace: "omarchy-bar", PID: 7}, {Namespace: "omarchy-keyboard-panel", PID: 8}}
	desk := workspace.NewLiveDesk(d, "")
	if spaces, err := desk.Spaces(); err != nil || len(spaces) != 2 || !spaces[0].Focused || spaces[1].ID != 4 || spaces[1].Shown {
		t.Errorf("spaces %+v, %v", spaces, err)
	}
	for pid, want := range map[int]bool{7: false, 8: true, 9: false} {
		if open, err := desk.PanelOpen(pid); err != nil || open != want {
			t.Errorf("panel of %d: %v, %v", pid, open, err)
		}
	}
	if locked, err := desk.Locked(); err != nil || locked {
		t.Errorf("locked %v, %v", locked, err)
	}
	d.Edit(func() { d.Locked = true })
	if locked, _ := desk.Locked(); !locked {
		t.Error("the lock was not seen")
	}
	d.Edit(func() { d.Locked, d.Down = false, true })
	if locked, err := desk.Locked(); err == nil || !locked {
		t.Error("not knowing has to count as locked")
	}
}

func TestTurnedScreenHasItsSidesSwapped(t *testing.T) {
	d := hyprtest.New()
	d.Edit(func() { d.Monitors[0].Turned = true })
	mons, err := workspace.NewLiveDesk(d, "").Monitors()
	if err != nil || mons[0].WorkArea != (workspace.PixelRect{X: 0, Y: 30, W: 1080, H: 1890}) {
		t.Fatalf("got %+v, %v", mons, err)
	}
}

// A window that refuses the focus, or an open scratchpad, would get a tile into
// the wrong place. All of them have to be tiles of a good size afterwards.
func TestCuttingAnewWithoutTheFocus(t *testing.T) {
	for _, scratchpad := range []string{"", "special:scratchpad"} {
		d := hyprtest.New()
		editor, notes, terminal := three(d)
		e, _ := engineOn(t, d)
		at := workspace.PixelRect{X: 1200, Y: 600, W: 600, H: 400}
		if err := e.Change(workspace.Change{Kind: workspace.ChangePin, WindowID: editor.Address, MonitorID: "eDP-1", Rect: at}); err != nil {
			t.Fatal(err)
		}
		d.Edit(func() { d.NoFocus, d.Special, d.Focused = editor.Address, scratchpad, terminal.Address })
		if _, err := e.Undo(); err != nil {
			t.Fatal(err)
		}
		for _, w := range []*hyprtest.Window{editor, notes, terminal} {
			if got, _ := d.Get(w.Address); got.Floating || got.Rect.W < 400 || got.Rect.H < 300 {
				t.Errorf("%q: %s is %+v", scratchpad, w.Class, got)
			}
		}
	}
}

// asOmarchy reports a layout like Omarchy's own script: the note comes first,
// and Hyprland itself never says "floating".
type asOmarchy struct {
	*hyprtest.Desktop
	state string
}

func (o asOmarchy) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := o.Desktop.Run(ctx, name, args...)
	if name != "omarchy-hyprland-workspace-layout-current" || err != nil {
		return out, err
	}
	if note, err := os.ReadFile(filepath.Join(o.state, "workspace-layouts", args[0]+".lua")); err == nil {
		_, mode, _ := strings.Cut(string(note), `mode = "`)
		mode, _, _ = strings.Cut(mode, `"`)
		return []byte(mode), nil
	}
	return bytes.ReplaceAll(out, []byte("floating"), []byte("dwindle")), nil
}

// Omarchy can't remember the layout, so nothing changes, and the way back from
// the last change still counts.
func TestALayoutThatCantBeRememberedChangesNothing(t *testing.T) {
	d := hyprtest.New()
	a, b := d.Open("a", "", 1), d.Open("b", "", 1)
	left := rectOf(t, d, a)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "workspace-layouts"), nil, 0o600); err != nil { // Where a folder belongs.
		t.Fatal(err)
	}
	e := workspace.NewEngine(workspace.NewLiveDesk(asOmarchy{d, dir}, dir))
	e.SetUndoPath(filepath.Join(dir, "undo", "last-undo.json"))
	if err := e.Change(workspace.Change{Kind: workspace.ChangeSwap, WindowID: a.Address, OtherID: b.Address}); err != nil {
		t.Fatal(err)
	}
	before := len(d.Changes())
	if res, err := e.Apply(floatA, workspace.ApplyOptions{}); err == nil || !res.UndoAvailable || len(d.Changes()) != before {
		t.Fatalf("%+v, %v, %q", res, err, d.Changes()[before:])
	}
	if res, err := e.Undo(); err != nil || !res.Undone || rectOf(t, d, a) != left {
		t.Fatalf("%+v, %v, a at %+v", res, err, rectOf(t, d, a))
	}
}

var floatA = workspace.LayoutSnapshot{SchemaVersion: 1, Name: "x", WorkspaceID: 1, Mode: workspace.ModeFreeform, Roles: []workspace.RoleSpec{
	{RoleID: "a", AppID: "a", NormRect: &workspace.NormRect{X: 0.1, Y: 0.1, W: 0.3, H: 0.3}},
}}

func TestARefusedLayoutLeavesNothingBehind(t *testing.T) {
	d := hyprtest.New()
	d.Open("a", "", 1)
	dir := t.TempDir()
	notes := filepath.Join(dir, "workspace-layouts")
	desk := workspace.NewLiveDesk(asOmarchy{d, dir}, dir)
	if err := desk.SetWorkspaceMode(1, workspace.ModeScrolling); err != nil {
		t.Fatal(err)
	}
	was, err := os.ReadFile(filepath.Join(notes, "1.lua"))
	if err != nil {
		t.Fatal(err)
	}
	d.NoMode = true
	e := workspace.NewEngine(desk)
	e.SetUndoPath(filepath.Join(dir, "undo", "last-undo.json"))
	for _, mode := range []workspace.Mode{workspace.ModeFreeform, workspace.ModeTiling} { // Tiling is the default, so its note goes away.
		snap := floatA
		snap.Mode = mode
		if res, err := e.Apply(snap, workspace.ApplyOptions{}); err == nil || res.UndoAvailable || e.HasUndo() {
			t.Fatalf("%s: %+v, %v: an Undo of nothing would move windows that the person has moved since", mode, res, err)
		}
		if now, err := os.ReadFile(filepath.Join(notes, "1.lua")); err != nil || string(now) != string(was) {
			t.Fatalf("%s: Omarchy remembers %q, %v", mode, now, err)
		}
		if left, err := os.ReadDir(notes); err != nil || len(left) != 1 {
			t.Fatalf("%s: %v, %v", mode, left, err)
		}
	}
}

// Nothing has changed, so the way back from the last change still counts.
func TestALayoutThatIsRefusedKeepsTheUndoFromBefore(t *testing.T) {
	d := hyprtest.New()
	editor, _, terminal := three(d)
	left := rectOf(t, d, editor)
	e, _ := engineOn(t, d)
	if err := e.Change(workspace.Change{Kind: workspace.ChangeSwap, WindowID: editor.Address, OtherID: terminal.Address}); err != nil {
		t.Fatal(err)
	}
	d.NoMode = true
	snap := workspace.LayoutSnapshot{SchemaVersion: 1, Name: "x", WorkspaceID: 1, Mode: workspace.ModeFreeform, Roles: []workspace.RoleSpec{{RoleID: "e", AppID: "editor"}}}
	if _, err := e.Apply(snap, workspace.ApplyOptions{}); err == nil {
		t.Fatal("the stand-in should have refused the layout")
	}
	if res, err := e.Undo(); err != nil || !res.Undone || rectOf(t, d, editor) != left {
		t.Fatalf("%+v, %v, editor at %+v", res, err, rectOf(t, d, editor))
	}
}
