package pilot

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
	"github.com/blightedodyssey/Eggentic/internal/live"
	"github.com/blightedodyssey/Eggentic/internal/queue"
	"github.com/blightedodyssey/Eggentic/internal/tiles"
)

func TestTwentyTileCases(t *testing.T) {
	dir, err := os.MkdirTemp("", "tiles") // The path to a socket has to be short.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	rep := RunTileMatrix(&madeUp{T: t, dir: dir}, nil)
	each := map[Category]int{}
	for _, c := range rep.Cases {
		each[c.Category]++
		if !c.Pass {
			t.Errorf("%s (%s): %s", c.ID, c.Name, c.Failure)
		}
	}
	for _, c := range []Category{CatNormalAndBack, CatDuplicateNames, CatStaleAndReused, CatDetachedReconn} {
		if each[c] != 5 {
			t.Errorf("there are %d cases about %s, not 5", each[c], c)
		}
	}
	if rep.Total != 20 || !rep.FocusSafe {
		t.Errorf("%d of %d passed", rep.Passed, rep.Total)
	}
}

// madeUp is a stage without a desktop. It plays hyprctl for the real
// live.Hyprland, and the agent app behind real sockets.
type madeUp struct {
	*testing.T
	dir string

	mu     sync.Mutex
	active string
	all    []string // the windows, by address
	count  int
	apps   []*madeUpApp
}

func (m *madeUp) Compositor() tiles.Compositor { return live.NewHyprland(m, 0) }
func (m *madeUp) Dir() string                  { return m.dir }

var goTo = regexp.MustCompile(`^hl\.dsp\.focus\(\{ window = "address:(0x[0-9a-f]+)" \}\)$`)

func (m *madeUp) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	line := name + " " + strings.Join(args, " ")
	switch {
	case line == "hyprctl clients -j":
		var out []map[string]any
		for _, w := range m.all {
			out = append(out, map[string]any{"address": w, "class": "terminal"})
		}
		return json.Marshal(out)
	case line == "hyprctl activewindow -j":
		return json.Marshal(map[string]any{"address": m.active})
	case len(args) == 2 && goTo.MatchString(args[1]):
		w := goTo.FindStringSubmatch(args[1])[1]
		if !slices.Contains(m.all, w) {
			return []byte("window not found"), nil
		}
		m.active = w
		return []byte("ok"), nil
	}
	return nil, errors.New("nobody should run " + line)
}

func (m *madeUp) window() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.count++
	w := fmt.Sprintf("0x%x", 0xa0+m.count)
	m.all = append(m.all, w)
	return w
}

func (m *madeUp) Before() (string, error) {
	w := m.window()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active = w
	return w, nil
}

func (m *madeUp) CloseWindow(w string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.all = slices.DeleteFunc(m.all, func(x string) bool { return x == w })
	return nil
}

func (m *madeUp) Clear() error {
	for _, a := range m.apps {
		_ = a.Close()
	}
	m.apps, m.all, m.active = nil, nil, ""
	return nil
}

func (m *madeUp) Open(w TileWindow) (TileApp, error) {
	a := &madeUpApp{stage: m, changed: make(chan struct{}), known: true}
	if !w.Hidden {
		a.window = m.window()
	}
	if w.Beside != nil { // From then on the app can't tell the two apart.
		w.Beside.(*madeUpApp).known, a.known = false, false
	}
	a.session = fmt.Sprintf("borderline-made-up-%d", m.count)
	for i, agent := range []string{"Claude", "Antigravity"} {
		a.items = append(a.items, ipc.SnapshotItem{ID: fmt.Sprintf("%d.agent.1", i+1), ProjectID: w.Project, AgentName: agent, State: "idle"})
	}
	a.epoch = 1
	ctx, stop := context.WithCancel(context.Background())
	source, err := ipc.NewServer(ipc.ServerConfig{SocketPath: filepath.Join(m.dir, "sources", a.session+".sock"), Provider: a.now, Changed: a.change})
	if err != nil {
		stop()
		return nil, err
	}
	doors := filepath.Join(m.dir, "doors")
	if err := os.MkdirAll(doors, 0o700); err != nil {
		stop()
		return nil, err
	}
	door, err := net.Listen("unix", filepath.Join(doors, a.session+".sock"))
	if err != nil {
		stop()
		return nil, err
	}
	var done sync.WaitGroup
	done.Add(2)
	go func() { defer done.Done(); _ = source.Serve(ctx) }()
	go func() { defer done.Done(); a.serveDoor(door) }()
	a.stop = sync.OnceFunc(func() { stop(); _ = door.Close(); done.Wait() })
	m.apps = append(m.apps, a)
	return a, nil
}

// madeUpApp speaks as the agent app does. Its rules are written down in the
// app's own docs/architecture.md, and cmd/tiles-trial runs the same cases
// against the real one.
type madeUpApp struct {
	stage           *madeUp
	session, window string
	known           bool // it can tell which window it runs in
	stop            func()

	mu      sync.Mutex
	items   []ipc.SnapshotItem
	epoch   uint64
	changed chan struct{}
	tile    int
	box     bool
}

func (a *madeUpApp) Session() string        { return a.session }
func (a *madeUpApp) Window() string         { return a.window }
func (a *madeUpApp) Agent(i int) string     { return a.items[i].AgentName }
func (a *madeUpApp) Pane(i int) string      { return fmt.Sprintf("%s/%d.agent", a.session, i+1) }
func (a *madeUpApp) Typed() (string, error) { return "", nil }
func (a *madeUpApp) Close() error           { a.stop(); return a.stage.CloseWindow(a.window) }

func (a *madeUpApp) now() ipc.QueueSnapshotFrame {
	a.mu.Lock()
	defer a.mu.Unlock()
	return ipc.QueueSnapshotFrame{Protocol: ipc.ProtocolVersion, Kind: ipc.KindQueueSnapshot, Epoch: a.epoch, Items: slices.Clone(a.items)}
}

func (a *madeUpApp) change() <-chan struct{} { a.mu.Lock(); defer a.mu.Unlock(); return a.changed }

func (a *madeUpApp) set(tile int, f func(*ipc.SnapshotItem)) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	f(&a.items[tile])
	a.epoch++
	close(a.changed)
	a.changed = make(chan struct{})
	return nil
}

func (a *madeUpApp) Report(tile int, state, kind string) error {
	return a.set(tile, func(it *ipc.SnapshotItem) { it.State, it.Summary = state, kind })
}

func (a *madeUpApp) Restart(tile int) error {
	return a.set(tile, func(it *ipc.SnapshotItem) {
		var pos, gen int
		_, _ = fmt.Sscanf(it.ID, "%d.agent.%d", &pos, &gen)
		it.ID, it.State = fmt.Sprintf("%d.agent.%d", pos, gen+2), "idle"
	})
}

func (a *madeUpApp) Box(open bool) error { a.mu.Lock(); defer a.mu.Unlock(); a.box = open; return nil }

func (a *madeUpApp) serveDoor(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			line, err := bufio.NewReader(c).ReadString('\n')
			if err == nil {
				_ = json.NewEncoder(c).Encode(a.answer(line))
			}
		}()
	}
}

func (a *madeUpApp) answer(line string) map[string]any {
	var q struct{ Protocol, Kind, Tile string }
	d := json.NewDecoder(strings.NewReader(line))
	d.DisallowUnknownFields()
	say := func(kind string, more map[string]any) map[string]any {
		more["protocol"], more["kind"] = tiles.DoorProtocol, kind
		return more
	}
	no := func(why string) map[string]any { return say("no", map[string]any{"why": why}) }
	if d.Decode(&q) != nil || q.Protocol != tiles.DoorProtocol || q.Kind != "look" && q.Kind != "show" {
		return no("that is not a request")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if q.Kind == "show" {
		to := slices.IndexFunc(a.items, func(it ipc.SnapshotItem) bool { return it.ID == q.Tile })
		if to < 0 {
			return no("gone")
		}
		if a.box {
			return no("busy")
		}
		a.tile = to
	}
	here := map[string]any{"tile": a.items[a.tile].ID}
	if a.known && a.window != "" {
		here["window"] = a.window
	}
	if a.box {
		here["busy"] = true
	}
	return say("here", here)
}

var _ queue.FocusAdapter = (*tiles.Adapter)(nil)
