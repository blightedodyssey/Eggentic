// Package hyprtest is a stand-in for a running Hyprland with Omarchy, for
// tests only. It answers the commands that the coordinator runs, records every
// one of them, and lays windows out like Hyprland's dwindle layout. What it
// answers follows the source of Hyprland v0.57.2 and Omarchy 4.0.
package hyprtest

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
)

// Rect is a place in screen pixels.
type Rect struct{ X, Y, W, H int }

// Monitor is one screen. W and H are logical pixels, Top is what the bar takes.
type Monitor struct {
	ID        int
	Name      string
	Rect      Rect
	Top       int
	Workspace int
	Turned    bool // By 90 degrees. Only the answer about monitors shows it.
}

// Window is one open window.
type Window struct {
	Address    string
	Class      string
	Title      string
	StableID   int
	PID        int
	Workspace  int // Negative: a special one.
	Monitor    int
	Floating   bool
	Pinned     bool
	Fullscreen bool
	Grouped    bool
	Rect       Rect
	modeFloat  bool // The workspace's floating mode did it.
}

// Layer is a surface of a shell, such as an open panel.
type Layer struct {
	Namespace string
	PID       int
	Unseen    bool // Fully transparent.
}

// Desktop is the stand-in. Its fields may be changed inside Edit.
type Desktop struct {
	mu       sync.Mutex
	Monitors []*Monitor
	Windows  []*Window
	Modes    map[int]string // Omarchy layout names. Without one: dwindle.
	Locked   bool
	LockMark bool // Only the screens still say that they are locked.
	LockMute bool // The answer about the lock says nothing.
	Layers   []Layer
	Focused  string
	NoMode   bool   // Refuses to change a layout.
	NoFocus  string // The window that refuses the focus, in silence.
	Special  string // The scratchpad that is open.
	Down     bool   // Nothing answers any more.
	// Before runs ahead of each command that changes something, so that a test
	// can get in between a check and the change it was for.
	Before func(command string)

	trees   map[int]*node
	preset  string // Where the next tile goes, from a "preselect".
	log     []string
	stable  int
	changed []chan string
}

const gap = 5

// New returns a desktop with one laptop screen, on workspace 1.
func New() *Desktop {
	return &Desktop{
		Monitors: []*Monitor{{ID: 0, Name: "eDP-1", Rect: Rect{0, 0, 1920, 1080}, Top: 30, Workspace: 1}},
		Modes:    map[int]string{},
		trees:    map[int]*node{},
		stable:   0x18000000,
	}
}

// Edit changes the desktop as a person or an app would.
func (d *Desktop) Edit(f func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f()
	d.layout()
}

// Open opens a window on a workspace and focuses it.
func (d *Desktop) Open(class, title string, workspace int) *Window {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.open(class, title, workspace)
}

func (d *Desktop) open(class, title string, workspace int) *Window {
	d.stable++
	w := &Window{
		Address: fmt.Sprintf("0x55d0%08x", d.stable*0x40), Class: class, Title: title,
		StableID: d.stable, PID: 4000 + d.stable%1000, Workspace: workspace, Monitor: d.monitorOf(workspace).ID,
	}
	d.Windows = append(d.Windows, w)
	if d.mode(workspace) == "floating" {
		w.Floating, w.modeFloat = true, true
		area := d.monitorOf(workspace).area()
		w.Rect = Rect{area.X + area.W/5, area.Y + area.H/6, area.W * 64 / 100, area.H * 68 / 100}
	} else {
		d.insert(w)
	}
	d.Focused = w.Address
	d.layout()
	d.tell("openwindow>>" + w.Address[2:])
	return w
}

// Close closes a window, as its owner would.
func (d *Desktop) Close(address string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if w := d.find(address); w != nil {
		d.take(w)
		d.Windows = slices.DeleteFunc(d.Windows, func(o *Window) bool { return o == w })
		d.layout()
		d.tell("closewindow>>" + address[2:])
	}
}

// Replace closes a window, and its address goes to a new window of class.
func (d *Desktop) Replace(address, class, title string) *Window {
	d.mu.Lock()
	defer d.mu.Unlock()
	w := d.find(address)
	d.stable++
	n := *w
	n.Class, n.Title, n.StableID, n.PID = class, title, d.stable, w.PID+500
	*w = n
	return w
}

// Unplug takes a screen away. Its workspaces go to the first one that is left.
func (d *Desktop) Unplug(name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	gone := -1
	d.Monitors = slices.DeleteFunc(d.Monitors, func(m *Monitor) bool {
		if m.Name == name {
			gone = m.ID
		}
		return m.Name == name
	})
	to := d.Monitors[0]
	for _, w := range d.Windows {
		if w.Monitor == gone {
			w.Monitor = to.ID
			if w.Floating {
				w.Rect.X, w.Rect.Y = to.Rect.X+50, to.Rect.Y+80
			}
		}
	}
	d.layout()
	d.tell("monitorremoved>>" + name)
}

// ByHand moves the dividers beside a tile, like dragging them with the mouse.
func (d *Desktop) ByHand(w *Window, dx, dy int) {
	d.Edit(func() { d.resize(w, dx, dy) })
}

// Get returns a copy of a window.
func (d *Desktop) Get(address string) (Window, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if w := d.find(address); w != nil {
		return *w, true
	}
	return Window{}, false
}

// Changes returns the recorded commands that change something.
func (d *Desktop) Changes() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, c := range d.log {
		if strings.HasPrefix(c, "hyprctl dispatch") || strings.HasPrefix(c, "hyprctl eval") {
			out = append(out, c)
		}
	}
	return out
}

// Log returns every recorded command.
func (d *Desktop) Log() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.log)
}

// Events returns a channel with the lines of Hyprland's event socket.
func (d *Desktop) Events() <-chan string {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := make(chan string, 256)
	d.changed = append(d.changed, c)
	return c
}

func (d *Desktop) tell(event string) {
	for _, c := range d.changed {
		select {
		case c <- event:
		default:
		}
	}
}

func (d *Desktop) find(address string) *Window {
	for _, w := range d.Windows {
		if w.Address == address {
			return w
		}
	}
	return nil
}

func (d *Desktop) mode(workspace int) string {
	if m := d.Modes[workspace]; m != "" {
		return m
	}
	return "dwindle"
}

// monitorOf returns the screen that has a workspace, or the first one.
func (d *Desktop) monitorOf(workspace int) *Monitor {
	for _, m := range d.Monitors {
		if m.Workspace == workspace {
			return m
		}
	}
	for _, w := range d.Windows {
		for _, m := range d.Monitors {
			if w.Workspace == workspace && w.Monitor == m.ID {
				return m
			}
		}
	}
	return d.Monitors[0]
}

func (m *Monitor) area() Rect {
	return Rect{m.Rect.X, m.Rect.Y + m.Top, m.Rect.W, m.Rect.H - m.Top}
}

// Run answers one command, as cmdexec.Runner.
func (d *Desktop) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	command := name + " " + strings.Join(args, " ")
	d.mu.Lock()
	before, changes := d.Before, name == "hyprctl" && len(args) > 1 && (args[0] == "dispatch" || args[0] == "eval")
	d.mu.Unlock()
	if changes && before != nil {
		before(command)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.log = append(d.log, command)
	if d.Down {
		return nil, fmt.Errorf("%s: exit status 4 (Couldn't connect)", name)
	}
	switch name {
	case "hyprctl":
		return d.hyprctl(args)
	case "omarchy-hyprland-workspace-layout-default":
		return []byte("dwindle\n"), nil
	case "omarchy-hyprland-workspace-layout-current":
		var id int
		_, _ = fmt.Sscan(args[0], &id)
		return []byte(d.mode(id) + "\n"), nil
	case "omarchy-shell":
		return nil, nil
	}
	return nil, fmt.Errorf("the stand-in doesn't know %q", command)
}

func (d *Desktop) hyprctl(args []string) ([]byte, error) {
	switch args[0] {
	case "dispatch":
		return d.dispatch(args[1])
	case "eval":
		var id int
		var mode string
		if _, err := fmt.Sscanf(args[1], `o.workspace_mode({ workspace = %q, mode = %q })`, &mode, new(string)); err != nil {
			return nil, fmt.Errorf("hyprctl eval: exit status 7 (error: %s)", args[1])
		}
		if d.NoMode {
			return nil, fmt.Errorf("hyprctl eval: exit status 7")
		}
		_, _ = fmt.Sscan(mode, &id)
		_, mode, _ = strings.Cut(args[1], `mode = "`)
		d.setMode(id, strings.TrimSuffix(mode, `" })`))
		return []byte("ok\n"), nil
	}
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "-j" })
	var answer any
	switch args[0] {
	case "instances":
		answer = []any{map[string]any{"instance": "standin_1_1", "time": 1, "pid": 1, "wl_socket": "wayland-1"}}
	case "locked":
		answer = map[string]any{"locked": d.Locked}
		if d.LockMute {
			answer = map[string]any{}
		}
	case "monitors":
		answer = d.monitorsJSON()
	case "clients":
		answer = d.clientsJSON()
	case "workspaces":
		answer = d.workspacesJSON()
	case "layers":
		answer = d.layersJSON()
	default:
		return []byte("unknown request\n"), nil
	}
	return json.Marshal(answer)
}

func (d *Desktop) monitorsJSON() []any {
	out := []any{}
	for i, m := range d.Monitors {
		blocked, turned := []string{"WINDOWED", "CANDIDATE"}, 0
		if m.Turned {
			turned = 1
		}
		if d.Locked || d.LockMark {
			blocked = append(blocked, "LOCK")
		}
		out = append(out, map[string]any{
			"id": m.ID, "name": m.Name, "x": m.Rect.X, "y": m.Rect.Y, "width": m.Rect.W * 2, "height": m.Rect.H * 2,
			"scale": 2.0, "transform": turned, "focused": i == 0, "reserved": []int{0, m.Top, 0, 0},
			"activeWorkspace": map[string]any{"id": m.Workspace, "name": fmt.Sprint(m.Workspace)}, "solitaryBlockedBy": blocked,
			"specialWorkspace": map[string]any{"id": 0, "name": d.Special},
		})
	}
	return out
}

func (d *Desktop) clientsJSON() []any {
	out := []any{}
	for _, w := range d.Windows {
		space := map[string]any{"id": w.Workspace, "name": fmt.Sprint(w.Workspace)}
		if w.Workspace < 1 {
			space = map[string]any{"name": "special:scratchpad"} // Has no id.
		}
		grouped, fullscreen, history := []string{}, 0, 1
		if w.Grouped {
			grouped = []string{w.Address, "0x1"}
		}
		if w.Fullscreen {
			fullscreen = 2
		}
		if w.Address == d.Focused {
			history = 0
		}
		out = append(out, map[string]any{
			"address": w.Address, "class": w.Class, "initialClass": w.Class, "title": w.Title, "pid": w.PID,
			"stableId": fmt.Sprintf("%x", w.StableID), "at": []int{w.Rect.X, w.Rect.Y}, "size": []int{w.Rect.W, w.Rect.H},
			"workspace": space, "monitor": w.Monitor, "floating": w.Floating, "pinned": w.Pinned,
			"fullscreen": fullscreen, "grouped": grouped, "focusHistoryID": history, "mapped": true,
		})
	}
	return out
}

func (d *Desktop) workspacesJSON() []any {
	seen := map[int]bool{}
	out := []any{}
	add := func(id int, monitor string) {
		if !seen[id] {
			seen[id] = true
			out = append(out, map[string]any{"id": id, "monitor": monitor, "tiledLayout": "dwindle"})
		}
	}
	for _, m := range d.Monitors {
		add(m.Workspace, m.Name)
	}
	for _, w := range d.Windows {
		if w.Workspace > 0 {
			add(w.Workspace, d.monitorOf(w.Workspace).Name)
		}
	}
	return out
}

func (d *Desktop) layersJSON() any {
	list := []any{}
	for _, l := range d.Layers {
		alpha := 1.0
		if l.Unseen {
			alpha = 0
		}
		list = append(list, map[string]any{"namespace": l.Namespace, "pid": l.PID, "alpha": alpha})
	}
	return map[string]any{"eDP-1": map[string]any{"levels": map[string]any{"0": []any{}, "3": list}}}
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
