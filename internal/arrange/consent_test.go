package arrange

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/hyprtest"
)

// Everything here is about when the service must not act.

func TestTwoWindowsWithTheSameName(t *testing.T) {
	b := newBench(t)
	first := b.d.Open("terminal", "same", 1)
	second := b.d.Open("terminal", "same", 1)
	b.d.Open("editor", "main.go", 1)
	p, scene := b.open(0)
	if a, z := scene.window(t, first).Name, scene.window(t, second).Name; a != "Terminal (1)" || z != "Terminal (2)" {
		t.Fatalf("names %q and %q", a, z)
	}
	p.do(request{Change: "pin", Window: second.Address})
	if b.get(first).Pinned || !b.get(second).Pinned {
		t.Fatal("the other window of that name was pinned")
	}
	p.send(request{Kind: kindLook})
	scene = p.wait(kindScene)
	if got := scene.window(t, second).Name; got != "Terminal (2)" {
		t.Fatalf("it is called %q after it moved", got)
	}
}

func TestWindowThatClosedOrWasReplaced(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		change       func(b *bench, w *hyprtest.Window)
	}{
		{"closed", reasonClosed, func(b *bench, w *hyprtest.Window) { b.d.Close(w.Address) }},
		{"replaced", reasonReplaced, func(b *bench, w *hyprtest.Window) { b.d.Replace(w.Address, "bank", "Pay") }},
		{"same app again", reasonReplaced, func(b *bench, w *hyprtest.Window) { b.d.Replace(w.Address, "notes", "Plan") }},
	} {
		t.Run(tc.name+" before the preview", func(t *testing.T) {
			b := newBench(t)
			w := b.d.Open("notes", "Plan", 1)
			b.d.Open("editor", "main.go", 1)
			p, _ := b.open(0)
			// Not even an event tells the panel, so it still shows the old one.
			b.d.Edit(func() { b.d.Focused = "" })
			seen := map[string]string{w.Address: b.ref(w)}
			tc.change(b, w)
			_ = p
			s := b.service()
			_, err := s.propose(request{Change: "pin", Window: w.Address}, seen)
			if r, ok := err.(refusal); !ok || r.reason != tc.reason {
				t.Fatalf("got %v, want %s", err, tc.reason)
			}
		})
		t.Run(tc.name+" after the preview", func(t *testing.T) {
			b := newBench(t)
			w := b.d.Open("notes", "Plan", 1)
			b.d.Open("editor", "main.go", 1)
			s := b.service()
			pre, err := s.propose(request{Change: "pin", Window: w.Address}, map[string]string{w.Address: b.ref(w)})
			if err != nil {
				t.Fatal(err)
			}
			tc.change(b, w)
			_, err = s.apply(pre, os.Getpid(), nil)
			if r, ok := err.(refusal); !ok || r.reason != tc.reason {
				t.Fatalf("got %v, want %s", err, tc.reason)
			}
			if c := b.d.Changes(); len(c) != 0 {
				t.Fatalf("it still ran %v", c)
			}
		})
		t.Run(tc.name+" between two steps", func(t *testing.T) {
			b := newBench(t)
			w := b.d.Open("notes", "Plan", 1)
			b.d.Open("editor", "main.go", 1)
			p, _ := b.open(0)
			pre := p.propose(request{Change: "pin", Window: w.Address})
			steps := 0
			b.d.Before = func(string) {
				if steps++; steps == 1 {
					tc.change(b, w)
				}
			}
			res := p.apply(pre.Proposal)
			if res.Outcome == outcomeDone {
				t.Fatalf("%+v", res)
			}
			// Between the check and the command there are some milliseconds, so
			// one command is the most that can come too late.
			if steps > 1 {
				t.Fatalf("%d commands ran", steps)
			}
			if got, open := b.d.Get(w.Address); open && got.Pinned {
				t.Fatal("the window that took its address was pinned")
			}
		})
	}
}

func TestThePanelHearsAboutAWindowThatClosed(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	b.d.Open("editor", "main.go", 1)
	p, _ := b.open(0)
	pre := p.propose(request{Change: "pin", Window: w.Address})
	b.d.Close(w.Address)
	wantRefused(t, p.wait(kindResult), reasonClosed)
	if scene := p.wait(kindScene); len(scene.Windows) != 1 {
		t.Fatalf("still shows %+v", scene.Windows)
	}
	wantRefused(t, p.apply(pre.Proposal), reasonUnknown)
}

func TestAnOldMessageSentAgain(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	b.d.Open("editor", "main.go", 1)
	p, _ := b.open(0)
	pre := p.propose(request{Change: "pin", Window: w.Address})
	if res := p.apply(pre.Proposal); res.Outcome != outcomeDone {
		t.Fatalf("%+v", res)
	}
	b.d.Edit(func() { w.Pinned = false })
	n := len(b.d.Changes())
	wantRefused(t, p.apply(pre.Proposal), reasonUsed)

	other, _ := b.open(0) // From another connection it is unknown.
	wantRefused(t, other.apply(pre.Proposal), reasonUnknown)
	wantRefused(t, other.apply(""), reasonUnknown)
	if len(b.d.Changes()) != n || b.get(w).Pinned {
		t.Fatal("it was done again")
	}
	// A preview that was dropped, or replaced by a newer one, is over as well.
	old := p.propose(request{Change: "pin", Window: w.Address})
	p.send(request{Kind: kindDrop})
	wantRefused(t, p.apply(old.Proposal), reasonUnknown)
	old = p.propose(request{Change: "pin", Window: w.Address})
	p.propose(request{Change: "tile", Window: w.Address})
	wantRefused(t, p.apply(old.Proposal), reasonUnknown)
	if len(b.d.Changes()) != n {
		t.Fatal("a dropped preview was applied")
	}
}

func TestAPreviewIsGoodForAMinute(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	p, _ := b.open(0)
	pre := p.propose(request{Change: "pin", Window: w.Address})
	b.later.Store(int64(61 * time.Second))
	wantRefused(t, p.apply(pre.Proposal), reasonExpired)
	if c := b.d.Changes(); len(c) != 0 {
		t.Fatalf("it ran %v", c)
	}
}

func TestLockedSessionAndClosedPanel(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	p, _ := b.open(0)
	pin := request{Change: "pin", Window: w.Address}

	b.d.Edit(func() { b.d.Locked = true })
	wantRefused(t, p.propose(pin), reasonLocked)
	b.d.Edit(func() { b.d.Locked = false })
	pre := p.propose(pin)
	b.d.Edit(func() { b.d.Locked = true })
	wantRefused(t, p.apply(pre.Proposal), reasonLocked)
	p.send(request{Kind: kindSave, Space: 1})
	wantRefused(t, p.wait(kindResult), reasonLocked)
	b.d.Edit(func() { b.d.Locked = false })

	// The consent has to come from the panel on the screen: another program of
	// the same person is told no, even while the panel is open.
	panels := b.d.Layers
	for _, layers := range [][]hyprtest.Layer{
		nil,
		{{Namespace: "omarchy-bar", PID: os.Getpid()}},
		{{Namespace: "omarchy-keyboard-panel-dismiss", PID: os.Getpid()}},
		{{Namespace: "omarchy-keyboard-panel", PID: os.Getpid() + 1}},
	} {
		b.d.Edit(func() { b.d.Layers = panels })
		pre = p.propose(pin)
		b.d.Edit(func() { b.d.Layers = layers })
		wantRefused(t, p.apply(pre.Proposal), reasonNoPanel)
		p.send(request{Kind: kindSave, Space: 1})
		wantRefused(t, p.wait(kindResult), reasonNoPanel)
	}
	if c := b.d.Changes(); len(c) != 0 {
		t.Fatalf("it ran %v", c)
	}

	// A lock in the middle stops the rest, and the panel is told that it began.
	b.d.Edit(func() { b.d.Layers = panels })
	pre = p.propose(pin)
	b.d.Before = func(string) { b.d.Edit(func() { b.d.Locked = true }) }
	if res := p.apply(pre.Proposal); res.Outcome != outcomeFailed || res.Reason != reasonLocked {
		t.Fatalf("%+v", res)
	}
	if n := len(b.d.Changes()); n != 1 || b.get(w).Pinned {
		t.Fatalf("%d commands ran, want the one that was under way", n)
	}
}

func TestSomethingElseChangedInBetween(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	b.d.Open("editor", "main.go", 1)
	p, _ := b.open(0)
	pre := p.propose(request{Change: "pin", Window: w.Address})
	b.d.Edit(func() { w.Workspace = 3 })
	wantRefused(t, p.apply(pre.Proposal), reasonChanged)
	if c := b.d.Changes(); len(c) != 0 {
		t.Fatalf("it ran %v", c)
	}
}

func TestWindowsThatCantBeMoved(t *testing.T) {
	b := newBench(t)
	w, o := b.d.Open("notes", "Plan", 1), b.d.Open("editor", "main.go", 1)
	far := b.d.Open("mail", "Inbox", 2)
	secret := b.d.Open("vault", "Keys", -98)
	p, scene := b.open(1)
	for _, s := range scene.Windows {
		if s.ID == secret.Address || s.ID == far.Address {
			t.Fatalf("space 1 shows %+v", s)
		}
	}
	// A window that the panel didn't show can't be named by a message either.
	wantRefused(t, p.propose(request{Change: "pin", Window: far.Address}), reasonUnknown)
	wantRefused(t, p.propose(request{Change: "pin", Window: secret.Address}), reasonUnknown)
	wantRefused(t, p.propose(request{Change: "swap", Window: w.Address, Other: far.Address}), reasonUnknown)
	wantRefused(t, p.propose(request{Change: "close", Window: w.Address}), reasonUnknown)
	wantRefused(t, p.propose(request{Change: "unpin", Window: w.Address}), reasonAlready)
	wantRefused(t, p.propose(request{Change: "tile", Window: w.Address}), reasonAlready)
	wantRefused(t, p.propose(request{Change: "space", Window: w.Address, Space: 1}), reasonAlready)
	wantRefused(t, p.propose(request{Change: "space", Window: w.Address, Space: 500}), reasonUnknown)
	wantRefused(t, p.propose(request{Change: "swap", Window: w.Address, Other: w.Address}), reasonNotTiled)
	b.d.Edit(func() { w.Fullscreen, o.Grouped = true, true })
	wantRefused(t, p.propose(request{Change: "pin", Window: w.Address}), reasonFullscreen)
	wantRefused(t, p.propose(request{Change: "pin", Window: o.Address}), reasonGrouped)
	b.d.Edit(func() { w.Fullscreen, w.Floating, w.Pinned = false, true, true })
	wantRefused(t, p.propose(request{Change: "space", Window: w.Address, Space: 2}), reasonPinned)
	if c := b.d.Changes(); len(c) != 0 {
		t.Fatalf("it ran %v", c)
	}
}

func TestMessagesThatAreNotOnes(t *testing.T) {
	b := newBench(t)
	b.d.Open("notes", "Plan", 1)
	for _, line := range []string{
		`{"protocol":"borderline.arrange.v1","kind":"look"}`, // Before hello.
		`{"protocol":"borderline.ipc.v1","kind":"hello"}`,
		`nonsense`,
		`[]`,
	} {
		p := b.dial()
		p.raw(line)
		if a := p.next(); a.Kind != kindError {
			t.Fatalf("%s: %+v", line, a)
		}
		if _, err := p.r.ReadByte(); err == nil {
			t.Fatalf("%s: the connection stays open", line)
		}
	}
	hello := `{"protocol":"borderline.arrange.v1","kind":`
	for _, line := range []string{
		hello + `"run","command":"rm"}`,
		hello + `"propose","change":"pin","window":"0x1","approved":true}`,
		hello + `"exec"}`,
		hello + `"drop"} {}`,
		strings.Repeat("x", 70*1024),
	} {
		p, _ := b.open(0)
		_, _ = p.conn.Write([]byte(line + "\n"))
		if a := p.wait(kindError); a.Kind != kindError {
			t.Fatalf("%.80s: %+v", line, a)
		}
	}
	// None of that hurts the next one.
	if _, scene := b.open(0); len(scene.Windows) != 1 {
		t.Fatalf("%+v", scene)
	}
	// A window can't write anything into a command.
	s := b.service()
	evil := `0x1" }) hl.dsp.exec_cmd("x`
	if _, err := s.propose(request{Change: "pin", Window: evil}, map[string]string{evil: "a"}); err == nil {
		t.Fatal("accepted")
	}
	if c := b.d.Changes(); len(c) != 0 {
		t.Fatalf("it ran %v", c)
	}
}

func TestThePanelLosesItsService(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	p, _ := b.open(0)
	pre := p.propose(request{Change: "pin", Window: w.Address})
	b.halt()
	if _, err := p.r.ReadByte(); err == nil {
		t.Fatal("the panel does not notice")
	}
	if _, err := os.Stat(b.path); err == nil {
		t.Fatal("the socket is still there")
	}
	// As after a crash: a socket file nobody listens on is in the way.
	stale(t, b.path)
	b.start()
	p, scene := b.open(0)
	if len(scene.Windows) != 1 {
		t.Fatalf("%+v", scene)
	}
	wantRefused(t, p.apply(pre.Proposal), reasonUnknown)
	if c := b.d.Changes(); len(c) != 0 {
		t.Fatalf("it ran %v", c)
	}
	p.do(request{Change: "pin", Window: w.Address})
}

func TestHyprlandIsGone(t *testing.T) {
	b := newBench(t)
	w := b.d.Open("notes", "Plan", 1)
	p, _ := b.open(0)
	pre := p.propose(request{Change: "pin", Window: w.Address})
	b.d.Edit(func() { b.d.Down = true })
	wantRefused(t, p.apply(pre.Proposal), reasonNoDesktop)
	wantRefused(t, p.propose(request{Change: "pin", Window: w.Address}), reasonNoDesktop)
	b.d.Edit(func() { b.d.Down = false })
	p.do(request{Change: "pin", Window: w.Address})
	if !slices.ContainsFunc(b.d.Changes(), func(c string) bool { return strings.Contains(c, "window.pin") }) {
		t.Fatal("not pinned")
	}
}
