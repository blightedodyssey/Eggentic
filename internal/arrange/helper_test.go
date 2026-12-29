package arrange

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/hyprtest"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

// bench is the real service on a real socket, over the stand-in desktop.
type bench struct {
	t     *testing.T
	d     *hyprtest.Desktop
	path  string
	dir   string
	later atomic.Int64 // Nanoseconds that the service's clock is ahead.
	stop  context.CancelFunc
	done  chan error
	tune  func(*Service) // Before it starts.
}

func newBench(t *testing.T) *bench {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b := &bench{t: t, d: hyprtest.New(), dir: dir, path: filepath.Join(dir, "s.sock"), done: make(chan error, 1), tune: func(*Service) {}}
	b.d.Layers = []hyprtest.Layer{{Namespace: "omarchy-bar", PID: os.Getpid()}, {Namespace: "omarchy-keyboard-panel", PID: os.Getpid()}}
	b.start()
	t.Cleanup(func() {
		b.halt()
		b.onlyAllowedCommands()
	})
	return b
}

func (b *bench) start() {
	ctx, cancel := context.WithCancel(context.Background())
	b.stop = cancel
	s := NewService(Config{
		Session:  workspace.NewLiveDesk(b.d, ""),
		Layouts:  Layouts{Dir: filepath.Join(b.dir, "layouts")},
		UndoPath: filepath.Join(b.dir, "last-undo.json"),
		Changed: func(ctx context.Context) <-chan struct{} {
			events, out := b.d.Events(), make(chan struct{}, 1)
			go func() {
				defer close(out)
				for {
					select {
					case <-ctx.Done():
						return
					case <-events:
						select {
						case out <- struct{}{}:
						default:
						}
					}
				}
			}()
			return out
		},
		Log: b.t.Logf,
		Now: func() time.Time { return time.Now().Add(time.Duration(b.later.Load())) },
	})
	b.tune(s)
	b.done = make(chan error, 1)
	go func() { b.done <- s.Serve(ctx, b.path) }()
	for range 200 {
		if conn, err := net.Dial("unix", b.path); err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	b.t.Fatal("the service did not start")
}

func (b *bench) halt() {
	b.stop()
	select {
	case err := <-b.done:
		b.done <- err
	case <-time.After(5 * time.Second):
		b.t.Error("the service did not stop")
	}
}

var allowed = []*regexp.Regexp{
	regexp.MustCompile(`^hyprctl (-j (locked|monitors|clients|workspaces|layers)|(monitors|clients) -j)$`),
	regexp.MustCompile(`^omarchy-shell -q omarchy\.(workspaces|dock) refresh$`), // The bar shows the layout.
	regexp.MustCompile(`^omarchy-hyprland-workspace-layout-(current \d+|default)$`),
	regexp.MustCompile(`^hyprctl eval o\.workspace_mode\(\{ workspace = "\d+", mode = "(dwindle|scrolling|floating)" \}\)$`),
	regexp.MustCompile(`^hyprctl dispatch hl\.dsp\.window\.(swap|float|pin|resize|move)\(\{ [^()]* \}\)$`),
	regexp.MustCompile(`^hyprctl dispatch hl\.dsp\.focus\(\{ window = "address:0x[0-9a-f]+" \}\)$`),
	regexp.MustCompile(`^hyprctl dispatch hl\.dsp\.layout\("preselect [rd]"\)$`),
}

// onlyAllowedCommands holds for every test here: nothing is ever closed,
// started, typed or approved.
func (b *bench) onlyAllowedCommands() {
next:
	for _, c := range b.d.Log() {
		for _, re := range allowed {
			if re.MatchString(c) {
				continue next
			}
		}
		b.t.Errorf("the service ran %q", c)
	}
}

// panel is what is on the other end of the socket.
type panel struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

type answer struct {
	Kind, Outcome, Reason, Change, Window, Other, Layout, Proposal, Error string

	Space, Shown, Closed int
	WaitFor              int  `json:"wait_for"`
	ScreenGone           bool `json:"screen_gone"`
	Undo                 bool
	Windows              []sceneWindow
	Saved                []savedLayout
	Spaces               []int
	After                []afterWindow
	Brings               []fetched
	ByHand               []string `json:"by_hand"`

	Missing, Several, Stays, Twins, Leaving []string
}

func (a answer) window(t *testing.T, w *hyprtest.Window) sceneWindow {
	t.Helper()
	for _, s := range a.Windows {
		if s.ID == w.Address {
			return s
		}
	}
	t.Fatalf("%s %q is not in the scene", w.Class, w.Title)
	return sceneWindow{}
}

func (b *bench) dial() *panel {
	b.t.Helper()
	conn, err := net.Dial("unix", b.path)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { _ = conn.Close() })
	return &panel{b.t, conn, bufio.NewReader(conn)}
}

// open connects, says hello and looks at space.
func (b *bench) open(space int) (*panel, answer) {
	b.t.Helper()
	p := b.dial()
	p.send(request{Kind: kindHello})
	p.wait(kindHelloAck)
	p.send(request{Kind: kindLook, Space: space})
	return p, p.wait(kindScene)
}

func (p *panel) send(r request) {
	p.t.Helper()
	r.Protocol = ProtocolVersion
	raw, _ := json.Marshal(r)
	p.raw(string(raw))
}

func (p *panel) raw(line string) {
	p.t.Helper()
	if _, err := p.conn.Write([]byte(line + "\n")); err != nil {
		p.t.Fatal(err)
	}
}

func (p *panel) next() answer {
	p.t.Helper()
	_ = p.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := p.r.ReadBytes('\n')
	if err != nil {
		p.t.Fatalf("no answer: %v", err)
	}
	var a answer
	if err := json.Unmarshal(line, &a); err != nil {
		p.t.Fatalf("%v in %s", err, line)
	}
	return a
}

// wait skips scenes that come in between, and that there is none to show.
func (p *panel) wait(kinds ...string) answer {
	p.t.Helper()
	for {
		a := p.next()
		if a.Change == changeLook {
			continue
		}
		if strings.Contains(strings.Join(kinds, " "), a.Kind) {
			return a
		}
		if a.Kind != kindScene {
			p.t.Fatalf("got %+v, want %v", a, kinds)
		}
	}
}

func (p *panel) propose(r request) answer {
	p.t.Helper()
	r.Kind = kindPropose
	p.send(r)
	return p.wait(kindPreview, kindResult)
}

func (p *panel) apply(proposal string) answer {
	p.t.Helper()
	p.send(request{Kind: kindApply, Proposal: proposal})
	return p.wait(kindResult)
}

// do proposes and applies, which has to work.
func (p *panel) do(r request) answer {
	p.t.Helper()
	pre := p.propose(r)
	if pre.Kind != kindPreview {
		p.t.Fatalf("%s: no preview: %+v", r.Change, pre)
	}
	res := p.apply(pre.Proposal)
	if res.Outcome != outcomeDone {
		p.t.Fatalf("%s: %+v", r.Change, res)
	}
	return res
}

func (p *panel) save(space int) {
	p.t.Helper()
	p.send(request{Kind: kindSave, Space: space})
	if res := p.wait(kindResult); res.Outcome != outcomeDone {
		p.t.Fatalf("save: %+v", res)
	}
}

func wantRefused(t *testing.T, a answer, reason string) {
	t.Helper()
	if a.Kind != kindResult || a.Outcome != outcomeRefused || a.Reason != reason {
		t.Fatalf("got %+v, want refused because of %q", a, reason)
	}
}

func (b *bench) get(w *hyprtest.Window) hyprtest.Window {
	b.t.Helper()
	got, ok := b.d.Get(w.Address)
	if !ok {
		b.t.Fatalf("%s is gone", w.Class)
	}
	return got
}

func near(a, b hyprtest.Rect) bool {
	d := func(x, y int) bool { return x-y < 25 && y-x < 25 }
	return d(a.X, b.X) && d(a.Y, b.Y) && d(a.W, b.W) && d(a.H, b.H)
}
