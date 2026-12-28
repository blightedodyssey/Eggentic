package tiles

import (
	"bufio"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// The 20 cases in package pilot check the whole way there and back. These are
// about what an app says that it should not.

// app plays an app's two sockets. Each line it is sent gets the next answer,
// and the last one repeats.
type app struct {
	*testing.T
	*Adapter
}

func newApp(t *testing.T) app {
	t.Helper()
	dir, err := os.MkdirTemp("", "tiles") // The path to a socket has to be short.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return app{t, New(dir, nil)}
}

func (a app) says(path string, answers ...string) {
	a.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		a.Fatal(err)
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		a.Fatal(err)
	}
	a.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			in := bufio.NewScanner(c)
			for i := 0; in.Scan(); i++ {
				_, _ = c.Write([]byte(answers[min(i, len(answers)-1)] + "\n"))
			}
			_ = c.Close()
		}
	}()
}

const ack = `{"protocol":"borderline.ipc.v1","kind":"hello_ack","read_only":true}`

func items(list string) string {
	return `{"protocol":"borderline.ipc.v1","kind":"queue_snapshot","epoch":7,"stale":false,"items":[` + list + `]}`
}

func TestReadPane(t *testing.T) {
	a := newApp(t)
	a.says(a.source("w"), ack, items(`{"id":"1.claude.3","project_id":"site","agent_name":"Claude","state":"blocked","summary":"It asks for permission","trusted_structured_approval":true},`+
		`{"id":"2.agy.1","project_id":"site","agent_name":"Antigravity","state":"idle","summary":"","trusted_structured_approval":true},`+
		`{"id":"plain","project_id":"site","agent_name":"Other","state":"idle","summary":"","trusted_structured_approval":false}`))
	want := queue.TargetIdentity{ProjectID: "site", SessionID: "w", PaneID: "w/1.claude", ProcessGen: 3, EventRev: 7, AgentName: "Claude"}

	// Without a door nothing can go there, but the card still counts.
	p, err := a.ReadPane("w/1.claude")
	if err != nil || p.Target != want || !p.Detached || p.State != queue.StateBlocked || !p.TrustedStructuredApproval {
		t.Fatalf("%+v %v", p, err)
	}
	a.says(a.door("w"), `{"protocol":"borderline.door.v1","kind":"here","tile":"2.agy.1","window":"0xab","busy":true}`)
	p, err = a.ReadPane("w/1.claude")
	if err != nil || p.Detached || !p.Busy || len(p.AttachedClients) != 1 || p.AttachedClients[0] != (queue.HerdrClient{ClientID: "w", WindowID: "0xab"}) {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err = a.ReadPane("w/2.agy"); err != nil || p.TrustedStructuredApproval {
		t.Fatalf("an agent that is not blocked asks for approval: %+v %v", p, err)
	}
	if p, err = a.ReadPane("w/plain"); err != nil || p.Target.ProcessGen != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	a.says(a.source("v"), ack, items(`{"id":"1.claude.3","project_id":"","agent_name":"","state":"idle","summary":"","trusted_structured_approval":false}`))
	a.says(a.door("v"), "nonsense")
	if _, err := a.ReadPane("v/1.claude"); err == nil || errors.Is(err, queue.ErrNotFound) {
		t.Fatal("nobody hears that the door is broken:", err)
	}
	for _, id := range []string{"w/1.claude.3", "w/3.claude", "w", "", "x/1.claude", "../sources/w/1.claude", "/1.claude"} {
		if p, err := a.ReadPane(id); !errors.Is(err, queue.ErrNotFound) {
			t.Errorf("%q is %+v, %v", id, p, err)
		}
	}
}

// The app is asked for the very tile that was read, and believed only if it
// says that it went there.
func TestFocusPane(t *testing.T) {
	for name, x := range map[string]struct{ answer, want string }{
		"there":            {`{"protocol":"borderline.door.v1","kind":"here","tile":"1.claude.3"}`, ""},
		"another tile":     {`{"protocol":"borderline.door.v1","kind":"here","tile":"2.agy.1"}`, "instead"},
		"no":               {`{"protocol":"borderline.door.v1","kind":"no","why":"busy"}`, `"busy"`},
		"another language": {`{"protocol":"borderline.door.v2","kind":"here","tile":"1.claude.3"}`, "speaks"},
		"nonsense":         {`here`, "unreadable"},
		"too much":         {`{"why":"` + strings.Repeat("x", 100<<10) + `"}`, "limit"},
	} {
		t.Run(name, func(t *testing.T) {
			a := newApp(t)
			a.says(a.source("w"), ack, items(`{"id":"1.claude.3","project_id":"","agent_name":"","state":"idle","summary":"","trusted_structured_approval":false}`))
			a.says(a.door("w"), x.answer)
			if err := a.FocusPane("w", "w/1.claude"); !errors.Is(err, queue.ErrNotFound) {
				t.Fatal("it went to a tile that was never read:", err)
			}
			if _, err := a.Snapshot(1); err != nil {
				t.Fatal(err)
			}
			if err := a.FocusPane("v", "w/1.claude"); !errors.Is(err, queue.ErrNotFound) {
				t.Fatal("it went through the door of another window:", err)
			}
			err := a.FocusPane("w", "w/1.claude")
			if (err == nil) != (x.want == "") || err != nil && !strings.Contains(err.Error(), x.want) {
				t.Fatalf("it says %v, not %q", err, x.want)
			}
			pane, _ := a.ActivePane()
			if (pane == "w/1.claude") != (x.want == "") || pane != "" && pane != "w/1.claude" {
				t.Fatalf("the keyboard is on %q", pane)
			}
		})
	}
}

// A window that closed takes its tiles with it. One that can't be read is an
// error, because its cards would be missing without a word.
func TestSnapshot(t *testing.T) {
	a := newApp(t)
	if s, err := a.Snapshot(1); err != nil || len(s.Panes) != 0 {
		t.Fatalf("%+v %v", s, err)
	}
	one := items(`{"id":"1.claude.1","project_id":"","agent_name":"","state":"idle","summary":"","trusted_structured_approval":false}`)
	a.says(a.source("w"), ack, one)
	dead, err := net.ListenUnix("unix", &net.UnixAddr{Name: a.source("dead"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	dead.SetUnlinkOnClose(false)
	_ = dead.Close()
	if s, err := a.Snapshot(2); err != nil || len(s.Panes) != 1 || s.Epoch != 2 {
		t.Fatalf("%+v %v", s, err)
	}
	a.says(a.source("old"), ack, strings.Replace(one, `"stale":false`, `"stale":true`, 1))
	if s, err := a.Snapshot(3); err == nil {
		t.Fatalf("what is out of date counts: %+v", s)
	}
}
