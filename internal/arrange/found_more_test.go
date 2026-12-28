package arrange

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/hyprtest"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

func (b *bench) layout(id string, s workspace.LayoutSnapshot) {
	b.t.Helper()
	s.SchemaVersion, s.Name = 1, id
	if err := workspace.SaveSnapshot(filepath.Join(b.dir, "layouts", id+".json"), s); err != nil {
		b.t.Fatal(err)
	}
}

func rect(x, y, w, h float64) *workspace.NormRect { return &workspace.NormRect{X: x, Y: y, W: w, H: h} }

func TestRestoreMovesTheWindowThePreviewNamed(t *testing.T) {
	b := newBench(t)
	pad := b.d.Open("terminal", "scratch", 5)
	b.d.Run(nil, "hyprctl", "dispatch", `hl.dsp.window.float({ action = "on", window = "address:`+pad.Address+`" })`)
	b.d.Edit(func() { pad.Workspace = -98 })
	w := b.d.Open("terminal", "shown", 2)
	b.d.Open("editor", "", 1)
	b.layout("old", workspace.LayoutSnapshot{WorkspaceID: 1, Mode: workspace.ModeTiling, Roles: []workspace.RoleSpec{
		{RoleID: "t", AppID: "terminal", NormRect: rect(0, 0, 0.5, 1), Floating: true}}})
	p, _ := b.open(1)
	pre := p.propose(request{Change: "restore", Layout: "old"})
	if len(pre.After) != 1 || pre.After[0].ID != w.Address {
		t.Fatalf("%+v", pre)
	}
	p.apply(pre.Proposal)
	if got := b.get(w); got.Workspace != 1 {
		t.Errorf("the previewed window is still on space %d", got.Workspace)
	}
	if got := b.get(pad); got.Workspace != -98 {
		t.Errorf("the scratchpad window, never in the preview, was moved to space %d", got.Workspace)
	}
}

// two windows of one app, addresses not in order of age.
func TestRestoreTakesTheSameOneOfTwoAsThePreview(t *testing.T) {
	b := newBench(t)
	older := b.d.Open("terminal", "older", 2)
	b.d.Edit(func() { older.Address = "0x55d0ffffff00" })
	newer := b.d.Open("terminal", "newer", 3)
	b.d.Open("editor", "", 1)
	b.layout("old", workspace.LayoutSnapshot{WorkspaceID: 1, Mode: workspace.ModeTiling, Roles: []workspace.RoleSpec{
		{RoleID: "t", AppID: "terminal", NormRect: rect(0, 0, 0.5, 1), Floating: true}}})
	p, _ := b.open(1)
	pre := p.propose(request{Change: "restore", Layout: "old"})
	p.apply(pre.Proposal)
	if b.get(older).Workspace != 1 || b.get(newer).Workspace != 3 {
		t.Errorf("older on %d want 1, newer on %d want 3", b.get(older).Workspace, b.get(newer).Workspace)
	}
}

func TestALateStepTakesNoOtherWindow(t *testing.T) {
	b, p, all, _ := work(t)
	b.d.Close(all[3].Address) // notes: missing
	p.do(request{Change: "restore", Layout: "space-1"})
	other := b.d.Open("editor", "another project", 5) // opened by the person, elsewhere
	b.d.Close(all[0].Address)                         // the editor of the layout closes
	b.d.Open("org.example.notes", "Another", 1)
	p.wait(kindResult)
	if got := b.get(other).Workspace; got != 5 {
		t.Errorf("an editor on space 5 that was no part of it was moved to space %d", got)
	}
}

func TestSeveralIsNotLate(t *testing.T) {
	b := newBench(t)
	x := b.d.Open("terminal", "x", 1)
	n := b.d.Open("notes", "", 1)
	b.d.Open("editor", "", 1)
	p, _ := b.open(1)
	p.save(1)
	b.d.Close(x.Address)
	b.d.Close(n.Address)
	t2, t3 := b.d.Open("terminal", "two", 2), b.d.Open("terminal", "three", 3)
	pre := p.propose(request{Change: "restore", Layout: "space-1"})
	p.apply(pre.Proposal)
	b.d.Close(t3.Address)
	time.Sleep(1500 * time.Millisecond)
	if got := b.get(t2).Workspace; got != 2 {
		t.Errorf("terminal two was open on space 2 all along, and is on %d now", got)
	}
}

func TestASwapByHandDuringTheWait(t *testing.T) {
	b := newBench(t)
	a, c, e := b.d.Open("a", "", 1), b.d.Open("cc", "", 1), b.d.Open("ee", "", 1)
	p, _ := b.open(1)
	p.save(1)
	b.d.Close(e.Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	b.d.Run(nil, "hyprctl", "dispatch", `hl.dsp.window.swap({ target = "address:`+a.Address+`", window = "address:`+c.Address+`" })`)
	if b.get(a).Rect.X < b.get(c).Rect.X {
		t.Fatal("setup")
	}
	time.Sleep(1300 * time.Millisecond) // The service looks at least once.
	b.d.Open("ee", "again", 1)
	p.wait(kindResult)
	if b.get(a).Rect.X < b.get(c).Rect.X {
		t.Errorf("a and cc were swapped by hand, the late step swapped them back: a %+v cc %+v", b.get(a).Rect, b.get(c).Rect)
	}
}

func TestARefusedUndoIsNotUsedUp(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "", 1)
	b.d.Open("editor", "", 1)
	p, _ := b.open(1)
	p.do(request{Change: "pin", Window: w.Address})
	pre := p.propose(request{Change: "undo"})
	// As the first command goes out.
	b.d.Edit(func() { b.d.Before = func(string) { b.d.Edit(func() { b.d.Locked = true }) } })
	p.apply(pre.Proposal)
	b.d.Edit(func() { b.d.Before, b.d.Locked = nil, false })
	if pre = p.propose(request{Change: "undo"}); pre.Kind != kindPreview {
		t.Errorf("notes is still floating=%v, and the undo is gone: %s", b.get(w).Floating, pre.Reason)
	}
}

func TestUndoWhenOneClosesOnTheWay(t *testing.T) {
	b := newBench(t)
	a, c, e := b.d.Open("a", "", 1), b.d.Open("cc", "", 1), b.d.Open("ee", "", 1)
	n := b.d.Open("notes", "", 1)
	b.d.Edit(func() { b.d.Modes[2] = "dwindle" })
	p, _ := b.open(1)
	p.do(request{Change: "place", Window: n.Address, Place: &place{0.1, 0.1, 0.3, 0.3}})
	p.save(1)
	p.do(request{Change: "swap", Window: a.Address, Other: e.Address})
	was := map[string]hyprtest.Rect{"a": b.get(a).Rect, "cc": b.get(c).Rect, "ee": b.get(e).Rect}
	b.d.Edit(func() { n.Rect = hyprtest.Rect{X: 900, Y: 500, W: 400, H: 300} })
	p.do(request{Change: "restore", Layout: "space-1"})
	pre := p.propose(request{Change: "undo"})
	once := false
	b.d.Edit(func() {
		b.d.Before = func(string) {
			if !once {
				once = true
				b.d.Close(n.Address)
			}
		}
	})
	p.apply(pre.Proposal)
	for _, w := range []*hyprtest.Window{a, c, e} {
		if !near(b.get(w).Rect, was[w.Class]) {
			t.Errorf("%s at %+v, was %+v", w.Class, b.get(w).Rect, was[w.Class])
		}
	}
}

func TestUndoOfAModeChangeWithALateWindow(t *testing.T) {
	for _, c := range []struct{ before, layout string }{{"dwindle", "floating"}, {"floating", "dwindle"}} {
		t.Run(c.before, func(t *testing.T) {
			b := newBench(t)
			b.d.Edit(func() { b.d.Modes[1] = c.layout })
			b.d.Open("editor", "", 1)
			n := b.d.Open("notes", "", 1)
			p, _ := b.open(1)
			p.save(1)
			b.d.Close(n.Address)
			b.d.Run(nil, "hyprctl", "eval", `o.workspace_mode({ workspace = "1", mode = "`+c.before+`" })`)
			p.do(request{Change: "restore", Layout: "space-1"})
			b.d.Open("notes", "again", 1)
			if r := p.wait(kindResult); r.Outcome != outcomeLate {
				t.Fatalf("%+v", r)
			}
			p.do(request{Change: "undo"})
			for _, w := range b.d.Windows {
				if got := b.get(w); got.Floating != (c.before == "floating") {
					t.Errorf("space 1 is %s again, but %s floats=%v at %+v", b.d.Modes[1], w.Class, got.Floating, got.Rect)
				}
			}
		})
	}
}

func TestUndoAfterTheSpaceWentToAnotherScreen(t *testing.T) {
	b := newBench(t)
	two(b)
	a, c := b.d.Open("a", "", 1), b.d.Open("cc", "", 1)
	p, _ := b.open(1)
	p.do(request{Change: "swap", Window: a.Address, Other: c.Address})
	b.d.Edit(func() { // The person sends space 1 to the other screen, and looks at space 3 here.
		b.d.Monitors[0].Workspace, b.d.Monitors[1].Workspace = 3, 1
		a.Monitor, c.Monitor = 0, 0
	})
	if b.get(a).Rect.X < b.get(c).Rect.X {
		t.Fatal("setup")
	}
	pre := p.propose(request{Change: "undo"})
	res := p.apply(pre.Proposal)
	if b.get(a).Rect.X > b.get(c).Rect.X {
		t.Errorf("undo said %q, but a %+v and cc %+v are still swapped", res.Outcome, b.get(a).Rect, b.get(c).Rect)
	}
}

func TestUndoOnAScrollingSpaceElsewhereKeepsTheScreen(t *testing.T) {
	b := newBench(t)
	b.d.Edit(func() { b.d.Modes[3] = "scrolling" })
	w := b.d.Open("notes", "", 3)
	b.d.Open("mail", "", 3)
	b.d.Open("editor", "", 1)
	p, _ := b.open(3)
	p.do(request{Change: "space", Window: w.Address, Space: 4})
	p.do(request{Change: "undo"})
	if got := b.d.Monitors[0].Workspace; got != 1 {
		t.Errorf("the person was on space 1, the undo switched the screen to space %d", got)
	}
}

func TestUndoFromAScrollingSpaceBringsTilesElsewhereBack(t *testing.T) {
	b := newBench(t)
	a, c := b.d.Open("a", "", 1), b.d.Open("cc", "", 1)
	p, _ := b.open(1)
	p.save(1)
	b.d.Run(nil, "hyprctl", "dispatch", `hl.dsp.window.move({ workspace = "2", follow = false, window = "address:`+c.Address+`" })`)
	b.d.Run(nil, "hyprctl", "dispatch", `hl.dsp.window.move({ workspace = "2", follow = false, window = "address:`+a.Address+`" })`)
	b.d.ByHand(c, 300, 0)
	b.d.Edit(func() { b.d.Modes[1] = "scrolling" })
	b.d.Open("mail", "", 1)
	wa, wc := b.get(a).Rect, b.get(c).Rect
	p.do(request{Change: "restore", Layout: "space-1"})
	p.do(request{Change: "undo"})
	if !near(b.get(a).Rect, wa) || !near(b.get(c).Rect, wc) || b.get(a).Workspace != 2 {
		t.Errorf("a %+v want %+v; cc %+v want %+v", b.get(a), wa, b.get(c), wc)
	}
}

func TestAGoodChangeWhenTheUndoCantBeWritten(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "", 1)
	b.d.Open("editor", "", 1)
	p, _ := b.open(1)
	if err := os.MkdirAll(filepath.Join(b.dir, "last-undo.json", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	pre := p.propose(request{Change: "space", Window: w.Address, Space: 2})
	res := p.apply(pre.Proposal)
	if res.Outcome != outcomeDone {
		t.Errorf("notes is on space %d as asked, but the answer is %q", b.get(w).Workspace, res.Outcome)
	}
}

// the late window opens in fullscreen, so its step fails.
func TestAFailedLateStepRemembersWhatWasMovedByHand(t *testing.T) {
	b, p, all, _ := work(t)
	n2 := b.d.Open("mail", "", 1)
	p.send(request{Kind: kindLook, Space: 1}) // Only what the panel has seen can be moved.
	for !slices.ContainsFunc(p.wait(kindScene).Windows, func(w sceneWindow) bool { return w.ID == n2.Address }) {
	}
	p.do(request{Change: "place", Window: n2.Address, Place: &place{0.1, 0.1, 0.3, 0.3}})
	p.save(1)
	b.d.Close(all[3].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	hand := hyprtest.Rect{X: 100, Y: 100, W: 500, H: 400}
	b.d.Edit(func() { n2.Rect = hand })
	b.d.Edit(func() {})
	late := b.d.Open("org.example.notes", "again", 5)
	b.d.Edit(func() { late.Fullscreen = true })
	time.Sleep(1500 * time.Millisecond)
	b.d.Edit(func() { late.Fullscreen = false })
	pre := p.propose(request{Change: "undo"})
	p.apply(pre.Proposal)
	if got := b.get(n2).Rect; got != hand {
		t.Errorf("mail was moved by hand to %+v, undo put it to %+v", hand, got)
	}
}

func TestRestoreAndAGroup(t *testing.T) {
	b, p, all, _ := work(t)
	p.do(request{Change: "tile", Window: all[3].Address})
	b.d.Edit(func() { all[3].Grouped, all[2].Grouped = true, true })
	pre := p.propose(request{Change: "restore", Layout: "space-1"})
	if pre.Kind == kindPreview {
		res := p.apply(pre.Proposal)
		t.Errorf("restore of grouped windows: %s", res.Outcome)
	}
}

func TestARefusedChangeKeepsTheWait(t *testing.T) {
	b, p, all, places := work(t)
	b.d.Close(all[3].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	pre := p.propose(request{Change: "pin", Window: all[0].Address})
	b.later.Store(int64(2 * time.Minute))
	p.apply(pre.Proposal)
	late := b.d.Open("org.example.notes", "again", 1)
	time.Sleep(1500 * time.Millisecond)
	if got := b.get(late); !near(got.Rect, places[3]) {
		t.Errorf("late notes never got its place: %+v", got.Rect)
	}
}
