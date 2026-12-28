package arrange

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/hyprtest"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

// Cases that a second reader of this package found.

// two screens, the first of which has the focus.
func two(b *bench) {
	b.d.Edit(func() {
		b.d.Monitors = []*hyprtest.Monitor{
			{ID: 1, Name: "DP-1", Rect: hyprtest.Rect{X: 0, Y: 0, W: 2560, H: 1440}, Top: 30, Workspace: 1},
			{ID: 0, Name: "eDP-1", Rect: hyprtest.Rect{X: 2560, Y: 0, W: 1920, H: 1080}, Top: 30, Workspace: 2},
		}
	})
}

func TestUndoLeavesWhatWasMovedDuringTheWait(t *testing.T) {
	b, p, all, _ := work(t)
	b.d.Close(all[1].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	hand := hyprtest.Rect{X: 100, Y: 100, W: 500, H: 400}
	b.d.Edit(func() { all[3].Rect = hand })
	b.d.Open("terminal", "again", 1)
	if r := p.wait(kindResult); r.Outcome != outcomeLate {
		t.Fatalf("%+v", r)
	}
	pre := p.propose(request{Change: "undo"})
	p.apply(pre.Proposal)
	if got := b.get(all[3]).Rect; got != hand {
		t.Errorf("notes was moved by hand to %+v, undo put it to %+v", hand, got)
	}
}

func TestTheLateStepLeavesWhatWasMovedByHand(t *testing.T) {
	b, p, all, _ := work(t)
	b.d.Close(all[1].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	b.d.Run(nil, "hyprctl", "dispatch", `hl.dsp.window.move({ workspace = "3", follow = false, window = "address:`+all[0].Address+`" })`)
	if b.get(all[0]).Workspace != 3 {
		t.Fatal("setup")
	}
	b.d.Open("terminal", "again", 1)
	p.wait(kindResult)
	if got := b.get(all[0]).Workspace; got != 3 {
		t.Errorf("editor was sent to space 3 by hand, the late step brought it back to %d", got)
	}
}

func TestALateWindowWithTheAddressOfAClosedOne(t *testing.T) {
	b, p, all, places := work(t)
	b.d.Close(all[3].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	b.d.Edit(func() { b.d.Focused = "" })
	w := b.d.Replace(all[1].Address, "org.example.notes", "new")
	b.d.Edit(func() {})
	r := p.wait(kindResult)
	got := b.get(w)
	if r.Outcome != outcomeLate || !near(got.Rect, places[3]) {
		t.Errorf("told %q for %s, but it is at %+v floating=%v, want %+v", r.Outcome, r.Window, got.Rect, got.Floating, places[3])
	}
}

func TestAFloatingWindowGoesToASpaceOnAnotherScreen(t *testing.T) {
	b := newBench(t)
	two(b)
	b.d.Open("mail", "", 2)
	w := b.d.Open("notes", "Plan", 1)
	p, _ := b.open(1)
	p.do(request{Change: "place", Window: w.Address, Place: &place{0.1, 0.1, 0.3, 0.4}})
	p.do(request{Change: "space", Window: w.Address, Space: 2})
	got := b.get(w)
	if got.Rect.X < 2560 {
		t.Errorf("notes is on space %d, screen x 2560.., but at %+v", got.Workspace, got.Rect)
	}
}

func TestRestoreASpaceThatIsNotThere(t *testing.T) {
	b := newBench(t)
	two(b)
	var all []*hyprtest.Window
	for _, c := range []string{"a", "bb", "cc"} {
		all = append(all, b.d.Open(c, "", 1))
	}
	f := b.d.Open("dd", "", 1)
	p, _ := b.open(1)
	p.do(request{Change: "place", Window: f.Address, Place: &place{0.6, 0.1, 0.3, 0.4}})
	p.save(1)
	raw, _ := os.ReadFile(b.dir + "/layouts/space-1.json")
	_ = os.WriteFile(b.dir+"/layouts/space-7.json", []byte(strings.Replace(string(raw), `"workspace_id": 1`, `"workspace_id": 7`, 1)), 0o600)
	want := b.get(f).Rect
	p.do(request{Change: "restore", Layout: "space-7"})
	if got := b.get(f); got.Monitor != 1 || !near(got.Rect, want) {
		t.Errorf("space 7 is on DP-1 (x 0..2560), dd at %+v mon %d, want %+v", got.Rect, got.Monitor, want)
	}
	for _, w := range all {
		if got := b.get(w); got.Workspace != 7 || got.Floating {
			t.Errorf("%s: %+v", w.Class, got)
		}
	}
}

func TestNoOlderCommandsWhenOneFails(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	p, _ := b.open(1)
	pre := p.propose(request{Change: "space", Window: w.Address, Space: 2})
	b.d.Before = func(string) { b.d.Edit(func() { b.d.Down = true }) }
	if res := p.apply(pre.Proposal); res.Outcome == outcomeDone {
		t.Errorf("%+v", res)
	}
	b.onlyAllowedCommands()
}

func TestUndoLeavesAWindowDraggedToAnotherScreen(t *testing.T) {
	b := newBench(t)
	two(b)
	w := b.d.Open("notes", "Plan", 1)
	b.d.Open("editor", "", 1)
	p, _ := b.open(1)
	p.do(request{Change: "pin", Window: w.Address})
	hand := hyprtest.Rect{X: 2700, Y: 200, W: 600, H: 400}
	b.d.Edit(func() { w.Monitor, w.Workspace, w.Rect = 0, 2, hand })
	pre := p.propose(request{Change: "undo"})
	if pre.Kind == kindPreview {
		p.apply(pre.Proposal)
	}
	if got := b.get(w); got.Rect != hand {
		t.Errorf("by_hand=%v; dragged to %+v by hand, undo made it %+v pinned=%v", pre.ByHand, hand, got.Rect, got.Pinned)
	}
}

func TestAScreenLeftOfTheFirst(t *testing.T) {
	b := newBench(t)
	b.d.Edit(func() {
		b.d.Monitors = []*hyprtest.Monitor{{ID: 0, Name: "HDMI-1", Rect: hyprtest.Rect{X: -1080, Y: -400, W: 1080, H: 1920}, Top: 30, Workspace: 1, Turned: false},
			{ID: 1, Name: "DP-1", Rect: hyprtest.Rect{X: 0, Y: 0, W: 1920, H: 1080}, Top: 30, Workspace: 2}}
	})
	var all []*hyprtest.Window
	for _, c := range []string{"a", "bb", "cc", "dd"} {
		all = append(all, b.d.Open(c, "", 1))
	}
	b.d.ByHand(all[0], 0, 200)
	p, _ := b.open(1)
	p.save(1)
	was := map[string]hyprtest.Rect{}
	for _, w := range all {
		was[w.Class] = b.get(w).Rect
	}
	p.do(request{Change: "swap", Window: all[0].Address, Other: all[3].Address})
	p.do(request{Change: "pin", Window: all[1].Address})
	p.do(request{Change: "restore", Layout: "space-1"})
	for _, w := range all {
		if got := b.get(w); !near(got.Rect, was[w.Class]) {
			t.Errorf("%s %+v want %+v", w.Class, got.Rect, was[w.Class])
		}
	}
}

// scrolled shifts tiles of space 1, as the scrolling layout does when another column gets the focus.
type scrolled struct {
	d  *hyprtest.Desktop
	by *int
}

func (f scrolled) Run(c context.Context, n string, a ...string) ([]byte, error) {
	out, err := f.d.Run(c, n, a...)
	if err == nil && n == "hyprctl" && slices.Contains(a, "clients") {
		var l []map[string]any
		if json.Unmarshal(out, &l) == nil {
			for _, w := range l {
				if w["workspace"].(map[string]any)["id"] == 1.0 && w["floating"] == false {
					w["at"].([]any)[0] = w["at"].([]any)[0].(float64) + float64(*f.by)
				}
			}
			out, _ = json.Marshal(l)
		}
	}
	return out, err
}

func TestUndoOnAScrollingSpaceThatMovedItsView(t *testing.T) {
	for _, by := range []int{0, -940} {
		d := hyprtest.New()
		d.Modes[1] = "scrolling"
		d.Open("a", "", 1)
		d.Open("bb", "", 1)
		c := d.Open("cc", "", 2)
		shift := 0
		eng := workspace.NewEngine(workspace.NewLiveDesk(scrolled{d, &shift}, ""))
		eng.SetUndoPath(filepath.Join(t.TempDir(), "u.json"))
		_, err := eng.Apply(workspace.LayoutSnapshot{SchemaVersion: 1, Name: "s", WorkspaceID: 1, Mode: workspace.ModeScrolling, Roles: []workspace.RoleSpec{
			{RoleID: "1", AppID: "a", ScrollOrder: 1}, {RoleID: "2", AppID: "bb", ScrollOrder: 2}, {RoleID: "3", AppID: "cc", ScrollOrder: 3}}}, workspace.ApplyOptions{})
		if err != nil {
			t.Fatal(err)
		}
		shift = by // The person focuses the first column.
		_, err = eng.Undo()
		if err != nil {
			t.Fatal(err)
		}
		got, _ := d.Get(c.Address)
		if got.Workspace != 2 {
			t.Errorf("undo left cc on space %d", got.Workspace)
		}
	}
}

func TestATileGoesToASpaceOfFloatingWindows(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	b.d.Edit(func() { b.d.Modes[2] = "floating" })
	p, _ := b.open(1)
	p.do(request{Change: "space", Window: w.Address, Space: 2})
	if got := b.get(w); got.Workspace != 2 || !got.Floating {
		t.Fatalf("%+v", got)
	}
	p.do(request{Change: "undo"})
	if got := b.get(w); got.Workspace != 1 || got.Floating {
		t.Fatalf("%+v", got)
	}
}
