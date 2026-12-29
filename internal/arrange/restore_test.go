package arrange

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/hyprtest"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

// service is a second one over the same desktop, for asking it directly.
func (b *bench) service() *Service {
	return NewService(Config{
		Session: workspace.NewLiveDesk(b.d, ""), Layouts: Layouts{Dir: filepath.Join(b.dir, "layouts")},
		UndoPath: filepath.Join(b.dir, "last-undo.json"), Log: b.t.Logf,
	})
}

func (b *bench) ref(w *hyprtest.Window) string {
	b.t.Helper()
	open, err := workspace.NewLiveDesk(b.d, "").Windows()
	if err != nil {
		b.t.Fatal(err)
	}
	for _, o := range open {
		if o.WindowID == w.Address {
			return o.Ref()
		}
	}
	b.t.Fatalf("%s is not open", w.Class)
	return ""
}

func stale(t *testing.T, path string) {
	t.Helper()
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ln.SetUnlinkOnClose(false)
	_ = ln.Close()
}

// work is a space with four windows, two of the same app, each at a place of
// its own, saved.
func work(t *testing.T) (*bench, *panel, []*hyprtest.Window, []hyprtest.Rect) {
	b := newBench(t)
	all := []*hyprtest.Window{
		b.d.Open("editor", "main.go", 1), b.d.Open("terminal", "tests", 1),
		b.d.Open("terminal", "server", 1), b.d.Open("org.example.notes", "Plan", 1),
	}
	b.d.ByHand(all[0], 240, 0)
	b.d.ByHand(all[1], 0, -150)
	b.d.Edit(func() {})
	p, _ := b.open(1)
	p.do(request{Change: "place", Window: all[3].Address, Place: &place{0.6, 0.1, 0.3, 0.4}})
	var places []hyprtest.Rect
	for _, w := range all {
		places = append(places, b.get(w).Rect)
	}
	p.save(1)
	return b, p, all, places
}

func (b *bench) wantPlaces(all []*hyprtest.Window, places []hyprtest.Rect) {
	b.t.Helper()
	for i, w := range all {
		if got := b.get(w); !near(got.Rect, places[i]) || got.Workspace != 1 {
			b.t.Errorf("%s %q is at %+v on space %d, want %+v", w.Class, w.Title, got.Rect, got.Workspace, places[i])
		}
	}
}

// usable: every tile of a space has a good part of it, and none covers another.
func (b *bench) usable(space int) {
	b.t.Helper()
	for _, fault := range b.squeezed(space) {
		b.t.Error(fault)
	}
}

func (b *bench) squeezed(space int) (faults []string) {
	b.t.Helper()
	var tiles []hyprtest.Window
	for _, w := range b.d.Windows {
		if got := b.get(w); got.Workspace == space && !got.Floating {
			tiles = append(tiles, got)
		}
	}
	for i, w := range tiles {
		if w.Rect.W < 200 || w.Rect.H < 150 {
			faults = append(faults, fmt.Sprintf("%s %q is squeezed to %+v", w.Class, w.Title, w.Rect))
		}
		for _, o := range tiles[:i] {
			if w.Rect.X < o.Rect.X+o.Rect.W && o.Rect.X < w.Rect.X+w.Rect.W && w.Rect.Y < o.Rect.Y+o.Rect.H && o.Rect.Y < w.Rect.Y+w.Rect.H {
				faults = append(faults, fmt.Sprintf("%s and %s lie over each other", w.Class, o.Class))
			}
		}
	}
	return faults
}

func TestRestoreAfterEverythingWasMoved(t *testing.T) {
	b, p, all, places := work(t)
	p.do(request{Change: "swap", Window: all[0].Address, Other: all[2].Address})
	p.do(request{Change: "tile", Window: all[3].Address})
	p.do(request{Change: "space", Window: all[1].Address, Space: 4})
	p.do(request{Change: "place", Window: all[0].Address, Place: &place{0, 0, 0.5, 0.5}})
	stranger := b.d.Open("mail", "Inbox", 1)

	pre := p.propose(request{Change: "restore", Layout: "space-1"})
	if len(pre.Brings) != 1 || pre.Brings[0] != (fetched{"Terminal", 4}) || !slices.Equal(pre.Stays, []string{"Mail"}) || len(pre.Missing) != 0 {
		t.Fatalf("the preview says %+v", pre)
	}
	if res := p.apply(pre.Proposal); res.Outcome != outcomeDone {
		t.Fatalf("%+v", res)
	}
	// The mail that opened since keeps a tile, so the others share the rest.
	for _, w := range append(all[:3:3], stranger) {
		if got := b.get(w); got.Floating || got.Workspace != 1 {
			t.Errorf("%s: %+v", w.Class, got)
		}
	}
	if got := b.get(all[3]); !got.Floating || !near(got.Rect, places[3]) {
		t.Errorf("notes: %+v", got)
	}
	b.usable(1)
	b.d.Close(stranger.Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	b.wantPlaces(all, places)
}

func TestRestoreNamesWhatIsMissingAndOpensNothing(t *testing.T) {
	b, p, all, _ := work(t)
	b.d.Close(all[1].Address)
	b.d.Close(all[3].Address)
	pre := p.propose(request{Change: "restore", Layout: "space-1"})
	if !slices.Equal(pre.Missing, []string{"Terminal", "Notes"}) || pre.WaitFor != 10 {
		t.Fatalf("%+v", pre)
	}
	if res := p.apply(pre.Proposal); res.Outcome != outcomeDone || !slices.Equal(res.Missing, []string{"Terminal", "Notes"}) {
		t.Fatalf("%+v", res)
	}
	if n := len(b.d.Windows); n != 2 {
		t.Fatalf("%d windows, want 2", n)
	}
	b.usable(1)
}

func TestAWindowThatAppearsLateAndOneUndo(t *testing.T) {
	b, p, all, places := work(t)
	b.d.Close(all[3].Address)
	p.do(request{Change: "swap", Window: all[0].Address, Other: all[1].Address})
	pre := p.propose(request{Change: "restore", Layout: "space-1"})
	if res := p.apply(pre.Proposal); !slices.Equal(res.Missing, []string{"Notes"}) {
		t.Fatalf("%+v", res)
	}
	b.wantPlaces(all[:3], places[:3])
	b.d.Open("calculator", "", 1) // Not part of it, so it stays as it is.
	late := b.d.Open("org.example.notes", "Another", 1)
	res := p.wait(kindResult)
	if res.Outcome != outcomeLate || res.Window != "Notes" {
		t.Fatalf("%+v", res)
	}
	if got := b.get(late); !got.Floating || !near(got.Rect, places[3]) {
		t.Fatalf("the late window is at %+v", got)
	}
	b.d.Close(b.d.Windows[len(b.d.Windows)-2].Address)
	// One undo takes back both.
	p.do(request{Change: "undo"})
	if got := b.get(late); got.Floating {
		t.Fatalf("the late window is still at %+v", got)
	}
	// The late window is a tile again, and none of them is only a strip.
	b.usable(1)
	editor, tests, server := b.get(all[0]).Rect, b.get(all[1]).Rect, b.get(all[2]).Rect
	if tests.X >= editor.X || editor.Y >= server.Y {
		t.Fatalf("the swap is not back: %+v %+v %+v", editor, tests, server)
	}
}

func TestTheWaitEndsWithTheNextChange(t *testing.T) {
	b, p, all, _ := work(t)
	b.d.Close(all[3].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	p.do(request{Change: "pin", Window: all[0].Address})
	late := b.d.Open("org.example.notes", "Another", 1)
	p.send(request{Kind: kindLook, Space: 1})
	for range 3 {
		if a := p.wait(kindScene, kindResult); a.Kind == kindResult {
			t.Fatalf("%+v", a)
		}
		p.send(request{Kind: kindLook, Space: 1})
	}
	if b.get(late).Floating {
		t.Fatal("it moved a window after another change was asked for")
	}
}

func TestRestoreOnAnUnpluggedScreen(t *testing.T) {
	b := newBench(t)
	b.d.Monitors = append(b.d.Monitors, &hyprtest.Monitor{ID: 1, Name: "DP-1", Rect: hyprtest.Rect{X: 1920, Y: 0, W: 2560, H: 1440}, Workspace: 5})
	a, c := b.d.Open("editor", "main.go", 5), b.d.Open("notes", "Plan", 5)
	b.d.Edit(func() { a.Monitor, c.Monitor = 1, 1 })
	p, _ := b.open(5)
	p.do(request{Change: "place", Window: c.Address, Place: &place{0.5, 0.5, 0.4, 0.4}})
	p.save(5)
	pre := p.propose(request{Change: "place", Window: c.Address, Place: &place{0, 0, 0.4, 0.4}})
	b.d.Unplug("DP-1")
	wantRefused(t, p.wait(kindResult), reasonChanged)
	wantRefused(t, p.apply(pre.Proposal), reasonUnknown)
	pre = p.propose(request{Change: "restore", Layout: "space-5"})
	if !pre.ScreenGone {
		t.Fatalf("%+v", pre)
	}
	if res := p.apply(pre.Proposal); res.Outcome != outcomeDone {
		t.Fatalf("%+v", res)
	}
	got := b.get(c).Rect
	if want := (hyprtest.Rect{X: 960, Y: 555, W: 768, H: 420}); !near(got, want) {
		t.Fatalf("notes at %+v, want %+v on the screen that is left", got, want)
	}
}

func TestUndoAfterAChangeByHand(t *testing.T) {
	b, p, all, places := work(t)
	p.do(request{Change: "swap", Window: all[0].Address, Other: all[2].Address})
	p.do(request{Change: "restore", Layout: "space-1"})
	b.d.Edit(func() { all[3].Rect = hyprtest.Rect{X: 5, Y: 40, W: 400, H: 300} })
	pre := p.propose(request{Change: "undo"})
	if !slices.Equal(pre.ByHand, []string{"Notes"}) {
		t.Fatalf("%+v", pre)
	}
	if res := p.apply(pre.Proposal); res.Outcome != outcomeDone {
		t.Fatalf("%+v", res)
	}
	if got := b.get(all[3]).Rect; got != (hyprtest.Rect{X: 5, Y: 40, W: 400, H: 300}) {
		t.Fatalf("undo took back what was done by hand: %+v", got)
	}
	if near(b.get(all[0]).Rect, places[0]) {
		t.Fatal("nothing was undone")
	}
	p.send(request{Kind: kindLook, Space: 1})
	if p.wait(kindScene).Undo {
		t.Fatal("an undo is offered twice")
	}
	wantRefused(t, p.propose(request{Change: "undo"}), reasonNoUndo)
}

func TestSavingKeepsTheOneBefore(t *testing.T) {
	b, p, all, places := work(t)
	p.do(request{Change: "swap", Window: all[0].Address, Other: all[2].Address})
	p.save(1)
	p.send(request{Kind: kindLook, Space: 1})
	saved := p.wait(kindScene).Saved
	if len(saved) != 2 {
		t.Fatalf("%+v", saved)
	}
	p.do(request{Change: "restore", Layout: "space-1-before"})
	b.wantPlaces(all, places)
	raw, err := os.ReadFile(filepath.Join(b.dir, "layouts", "space-1.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"main.go", "server", "Plan"} {
		if slices.Contains(b.words(raw), title) {
			t.Fatalf("the title %q was saved", title)
		}
	}
	for _, id := range []string{"../last-undo", "space-9", "", ".hidden"} {
		wantRefused(t, p.propose(request{Change: "restore", Layout: id}), reasonNoLayout)
	}
	empty, _ := b.open(7)
	empty.send(request{Kind: kindSave, Space: 7})
	wantRefused(t, empty.wait(kindResult), reasonEmpty)
}

func (b *bench) words(raw []byte) []string {
	return slices.Collect(func(yield func(string) bool) {
		start := -1
		for i, c := range raw {
			if c == '"' {
				if start >= 0 && !yield(string(raw[start:i])) {
					return
				}
				start = i + 1
			}
		}
	})
}

func TestALayoutThatIsChangedAfterThePreview(t *testing.T) {
	b, p, all, _ := work(t)
	pre := p.propose(request{Change: "restore", Layout: "space-1"})
	file := filepath.Join(b.dir, "layouts", "space-1.json")
	snap, err := workspace.LoadSnapshot(file)
	if err != nil {
		t.Fatal(err)
	}
	snap.WorkspaceID = 8
	if err := workspace.SaveSnapshot(file, snap); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, p.apply(pre.Proposal), reasonChanged)
	if b.get(all[0]).Workspace != 1 {
		t.Fatal("it moved")
	}
}

func TestScrollingSpaces(t *testing.T) {
	b := newBench(t)
	first, second := b.d.Open("editor", "main.go", 1), b.d.Open("notes", "Plan", 1)
	b.d.Edit(func() { b.d.Modes[1] = "scrolling" })
	p, scene := b.open(1)
	if scene.Layout != "scrolling" {
		t.Fatalf("%+v", scene)
	}
	wantRefused(t, p.propose(request{Change: "swap", Window: first.Address, Other: second.Address}), reasonScrolling)
	p.send(request{Kind: kindSave, Space: 1})
	wantRefused(t, p.wait(kindResult), reasonScrolling)

	// One that was saved long ago still works.
	b.d.Edit(func() { b.d.Modes[1] = "dwindle" })
	old := workspace.LayoutSnapshot{SchemaVersion: 1, Name: "Writing", WorkspaceID: 1, Mode: workspace.ModeScrolling,
		Roles: []workspace.RoleSpec{{RoleID: "a", AppID: "notes", ScrollOrder: 1}, {RoleID: "b", AppID: "editor", ScrollOrder: 2}}}
	if err := workspace.SaveSnapshot(filepath.Join(b.dir, "layouts", "writing.json"), old); err != nil {
		t.Fatal(err)
	}
	p.send(request{Kind: kindLook, Space: 1})
	if s := p.wait(kindScene).Saved; len(s) != 1 || s[0].Name != "Writing" {
		t.Fatalf("%+v", s)
	}
	if res := p.do(request{Change: "restore", Layout: "writing"}); res.Outcome != outcomeDone {
		t.Fatalf("%+v", res)
	}
	if b.d.Modes[1] != "scrolling" {
		t.Fatalf("space 1 is %s", b.d.Modes[1])
	}
	p.do(request{Change: "undo"})
	if m := b.d.Modes[1]; m != "dwindle" {
		t.Fatalf("after undo space 1 is %q", m)
	}
}
