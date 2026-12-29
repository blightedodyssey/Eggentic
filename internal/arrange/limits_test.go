package arrange

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/hyprtest"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

// What a third reader found: limits that no test held on to, and faults.

func TestSavingTheSameTwiceKeepsTheOneBefore(t *testing.T) {
	b, p, all, places := work(t)
	p.do(request{Change: "swap", Window: all[0].Address, Other: all[2].Address})
	p.save(1)
	p.save(1)
	p.do(request{Change: "restore", Layout: "space-1-before"})
	b.wantPlaces(all, places)
}

// watched calls hit at the given read of the windows.
type watched struct {
	*workspace.LiveDesk
	left int
	hit  func()
}

func (w *watched) Windows() ([]workspace.OpenWindow, error) {
	if w.left--; w.left == 0 {
		w.hit()
	}
	return w.LiveDesk.Windows()
}

func TestAWindowThatClosesRightBeforeTheRestore(t *testing.T) {
	for at := 1; at < 14; at++ {
		d := hyprtest.New()
		d.Layers = []hyprtest.Layer{{Namespace: "omarchy-keyboard-panel", PID: os.Getpid()}}
		dir := t.TempDir()
		named := d.Open("terminal", "", 1)
		d.Open("editor", "", 1)
		desk := &watched{LiveDesk: workspace.NewLiveDesk(d, "")}
		s := NewService(Config{Session: desk, Layouts: Layouts{Dir: dir}, UndoPath: filepath.Join(dir, "undo.json")})
		if err := s.save(1, os.Getpid()); err != nil {
			t.Fatal(err)
		}
		other := d.Open("terminal", "", 5)
		p, err := s.propose(request{Change: "restore", Layout: "space-1"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		desk.left, desk.hit = at, func() { d.Close(named.Address) }
		res, err := s.apply(p, os.Getpid(), func(string) {})
		if got, _ := d.Get(other.Address); got.Workspace != 5 {
			t.Errorf("closed at read %d: a window that the preview didn't name went to space %d", at, got.Workspace)
		}
		if _, open := d.Get(named.Address); !open && err == nil && !slices.Equal(res.Missing, []string{"Terminal"}) {
			t.Errorf("closed at read %d: it doesn't say that the window is missing: %+v", at, res)
		}
	}
}

// A window can open late while the person types into another one.
func TestALateStepLeavesTheKeyboardAlone(t *testing.T) {
	b, p, all, _ := work(t)
	p.do(request{Change: "tile", Window: all[3].Address})
	p.save(1)
	b.d.Close(all[1].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	n := len(b.d.Changes())
	b.d.Open(all[1].Class, "again", 1)
	if res := p.wait(kindResult); res.Outcome != outcomeLate {
		t.Fatalf("%+v", res)
	}
	late := b.d.Changes()[n:]
	if len(late) == 0 {
		t.Fatal("the late window was left alone too")
	}
	for _, c := range late {
		if strings.Contains(c, "focus") || strings.Contains(c, "preselect") {
			t.Errorf("it ran %q", c)
		}
	}
	b.usable(1)
}

func TestALockDuringTheWait(t *testing.T) {
	b, p, all, _ := work(t)
	b.d.Close(all[3].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	b.d.Edit(func() { b.d.Locked = true })
	n := len(b.d.Changes())
	late := b.d.Open(all[3].Class, "again", 1)
	b.halt() // Waits for the step, if there is one.
	if c := b.d.Changes()[n:]; len(c) != 0 || b.get(late).Floating {
		t.Fatalf("it went on behind the lock screen: %v", c)
	}
}

func TestTheEndWaitsForALateStep(t *testing.T) {
	b, p, all, _ := work(t)
	b.d.Close(all[3].Address)
	p.do(request{Change: "restore", Layout: "space-1"})
	started, ended := make(chan struct{}), make(chan struct{})
	b.d.Edit(func() {
		b.d.Before = func(string) {
			select {
			case <-started:
			default:
				close(started)
				b.stop()
				select {
				case err := <-b.done:
					b.done <- err
					t.Error("the service ended in the middle of a step")
				case <-time.After(100 * time.Millisecond): // It would have been there by now.
				}
				close(ended)
			}
		}
	})
	late := b.d.Open(all[3].Class, "again", 1)
	<-ended
	b.halt()
	if got := b.get(late); !got.Floating {
		t.Fatalf("the step was not finished: %+v", got)
	}
}

func TestSignsOfALock(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	p, _ := b.open(0)
	pin := request{Change: "pin", Window: w.Address}
	for name, set := range map[string]func(bool){
		"the mark on the screens":       func(on bool) { b.d.LockMark = on },
		"an answer that doesn't say so": func(on bool) { b.d.LockMute = on },
	} {
		pre := p.propose(pin)
		b.d.Edit(func() { set(true) })
		if res := p.apply(pre.Proposal); res.Outcome != outcomeRefused || (res.Reason != reasonLocked && res.Reason != reasonNoDesktop) {
			t.Errorf("%s: %+v", name, res)
		}
		if res := p.propose(pin); res.Outcome != outcomeRefused {
			t.Errorf("%s: %+v", name, res)
		}
		b.d.Edit(func() { set(false) })
	}
	pre := p.propose(pin)
	b.d.Edit(func() { b.d.Layers[1].Unseen = true })
	wantRefused(t, p.apply(pre.Proposal), reasonNoPanel)
	if c := b.d.Changes(); len(c) != 0 {
		t.Fatalf("it ran %v", c)
	}
}

func restarted(t *testing.T, tune func(*Service)) *bench {
	t.Helper()
	b := newBench(t)
	b.halt()
	b.tune = tune
	b.start()
	return b
}

func TestOnlyTheSamePerson(t *testing.T) {
	b := restarted(t, func(s *Service) { s.uid++ })
	p := b.dial()
	p.send(request{Kind: kindHello})
	if a := p.next(); a.Kind != kindError {
		t.Fatalf("somebody else got %+v", a)
	}
	if fi, err := os.Stat(b.path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the socket is open to others: %v %v", fi.Mode(), err)
	}
}

func TestOneThatSaysNothing(t *testing.T) {
	b := restarted(t, func(s *Service) { s.patience = 20 * time.Millisecond })
	if a := b.dial().next(); a.Kind != kindError {
		t.Fatalf("got %+v", a)
	}
}

func TestNoMoreThanEight(t *testing.T) {
	b := newBench(t)
	first, _ := b.open(1)
	for range maxPeers - 1 {
		b.open(1)
	}
	ninth := b.dial()
	_ = ninth.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, err := ninth.conn.Read(make([]byte, 1)); err == nil {
		t.Fatalf("the ninth got %d bytes", n)
	}
	_ = first.conn.Close()
	for { // The place gets free a moment later.
		p := b.dial()
		_, _ = p.conn.Write([]byte(`{"protocol":"` + ProtocolVersion + `","kind":"hello"}` + "\n"))
		if _, err := p.r.ReadBytes('\n'); err == nil {
			return
		}
	}
}

func TestOneThatNeverReads(t *testing.T) {
	b := restarted(t, func(s *Service) { s.patience = 20 * time.Millisecond })
	for range 30 {
		b.d.Open("app", strings.Repeat("title ", 20), 1)
	}
	mute, _ := b.open(1)
	small := mute.conn.(*net.UnixConn)
	_ = small.SetReadBuffer(1)
	look := []byte(`{"protocol":"` + ProtocolVersion + `","kind":"look","space":1}` + "\n")
	for { // Until the service hangs up on it.
		_ = small.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := small.Write(look); err != nil {
			if os.IsTimeout(err) {
				t.Fatal("the service still waits for it")
			}
			return
		}
	}
}

func TestTheOrderOfRolesIsStable(t *testing.T) {
	b, p, _, _ := work(t)
	read := func() []byte {
		p.save(1)
		raw, err := os.ReadFile(filepath.Join(b.dir, "layouts", "space-1.json"))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	first := read()
	b.d.Edit(func() { b.d.Focused = b.d.Windows[0].Address })
	if !slices.Equal(first, read()) {
		t.Fatal("another window has the focus, and the saved layout differs")
	}
}

// A scrolling space gets its order by giving each window the focus in turn.
func TestALateWindowOnAScrollingSpace(t *testing.T) {
	b := newBench(t)
	b.d.Open("a", "", 1)
	b.d.Open("bb", "", 1)
	b.layout("old", workspace.LayoutSnapshot{WorkspaceID: 1, Mode: workspace.ModeScrolling, Roles: []workspace.RoleSpec{
		{RoleID: "1", AppID: "a", ScrollOrder: 1}, {RoleID: "2", AppID: "bb", ScrollOrder: 2}, {RoleID: "3", AppID: "cc", ScrollOrder: 3}}})
	p, _ := b.open(1)
	if res := p.do(request{Change: "restore", Layout: "old"}); res.Outcome != outcomeDone {
		t.Fatalf("%+v", res)
	}
	n := len(b.d.Changes())
	if n == 0 {
		t.Fatal("setup: the restore gave no order")
	}
	late := b.d.Open("cc", "", 2)
	if res := p.wait(kindResult); res.Outcome != outcomeLate || b.get(late).Workspace != 1 {
		t.Fatalf("%+v, on space %d", res, b.get(late).Workspace)
	}
	for _, c := range b.d.Changes()[n:] {
		if strings.Contains(c, "focus") {
			t.Errorf("it ran %q", c)
		}
	}
}

// The way there is one with two reads of the windows, and one can close between.
func TestAWindowThatClosesDuringALateStep(t *testing.T) {
	for at := 1; at < 14; at++ {
		d := hyprtest.New()
		d.Layers = []hyprtest.Layer{{Namespace: "omarchy-keyboard-panel", PID: os.Getpid()}}
		dir := t.TempDir()
		named, notes := d.Open("terminal", "", 1), d.Open("notes", "", 1)
		d.Open("editor", "", 1)
		desk := &watched{LiveDesk: workspace.NewLiveDesk(d, "")}
		opened, came := make(chan struct{}), make(chan struct{})
		s := NewService(Config{Session: desk, Layouts: Layouts{Dir: dir}, UndoPath: filepath.Join(dir, "undo.json"), Log: t.Logf,
			Changed: func(context.Context) <-chan struct{} { return opened }})
		if err := s.save(1, os.Getpid()); err != nil {
			t.Fatal(err)
		}
		d.Close(notes.Address)
		other := d.Open("terminal", "", 5)
		p, err := s.propose(request{Change: "restore", Layout: "space-1"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.apply(p, os.Getpid(), func(string) { close(came) }); err != nil {
			t.Fatal(err)
		}
		d.Open("notes", "again", 1)
		desk.left, desk.hit = at, func() { d.Close(named.Address) }
		opened <- struct{}{}
		<-came
		s.finish()
		if got, _ := d.Get(other.Address); got.Workspace != 5 {
			t.Errorf("closed at read %d: a window that was never part of it went to space %d", at, got.Workspace)
		}
	}
}

func TestARefusedLayoutSaysSo(t *testing.T) {
	b := newBench(t)
	a := b.d.Open("a", "", 1)
	b.d.Open("b", "", 1)
	b.layout("old", workspace.LayoutSnapshot{WorkspaceID: 1, Mode: workspace.ModeFreeform, Roles: []workspace.RoleSpec{
		{RoleID: "a", AppID: "a", NormRect: rect(.1, .1, .3, .3)}}})
	p, _ := b.open(1)
	b.d.Edit(func() { b.d.NoMode = true })
	wantRefused(t, p.apply(p.propose(request{Change: "restore", Layout: "old"}).Proposal), reasonLayout)
	if s := p.wait(kindScene); s.Undo {
		t.Error("nothing was changed, but there is an Undo")
	}
	b.d.ByHand(a, 300, 0)
	wantRefused(t, p.propose(request{Change: "undo"}), reasonNoUndo)

	// And one that can't go back stays one that can.
	b.d.Edit(func() { b.d.NoMode = false })
	p.do(request{Change: "restore", Layout: "old"})
	b.d.Edit(func() { b.d.NoMode = true })
	wantRefused(t, p.apply(p.propose(request{Change: "undo"}).Proposal), reasonLayout)
	b.d.Edit(func() { b.d.NoMode = false })
	if res := p.do(request{Change: "undo"}); res.Outcome != outcomeDone || b.get(a).Floating {
		t.Fatalf("%+v, floating: %v", res, b.get(a).Floating)
	}
}
