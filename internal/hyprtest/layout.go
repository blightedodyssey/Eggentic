package hyprtest

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// node is a place in the dwindle tree: a window, or a split of two nodes.
type node struct {
	parent *node
	kids   [2]*node
	window *Window
	down   bool    // One above the other.
	ratio  float64 // Of the first half, where 1 is even.
	box    [4]float64
}

func (n *node) leaves() []*node {
	if n == nil {
		return nil
	}
	if n.window != nil {
		return []*node{n}
	}
	return append(n.kids[0].leaves(), n.kids[1].leaves()...)
}

func (d *Desktop) leafOf(w *Window) *node {
	for _, t := range d.trees {
		for _, l := range t.leaves() {
			if l.window == w {
				return l
			}
		}
	}
	return nil
}

// insert splits the focused tile of the workspace for w.
func (d *Desktop) insert(w *Window) {
	d.layout()
	n := &node{window: w}
	all := d.trees[w.Workspace].leaves()
	if len(all) == 0 {
		d.trees[w.Workspace] = n
		return
	}
	at := all[len(all)-1]
	for _, l := range all {
		if l.window.Address == d.Focused {
			at = l
		}
	}
	split := &node{parent: at.parent, ratio: 1, down: at.box[3] > at.box[2], kids: [2]*node{at, n}}
	if d.preset != "" {
		split.down, d.preset = d.preset == "d", ""
	}
	d.swapNode(w.Workspace, at, split)
	at.parent, n.parent = split, split
}

func (d *Desktop) swapNode(workspace int, old, by *node) {
	switch p := old.parent; {
	case p == nil:
		d.trees[workspace] = by
	case p.kids[0] == old:
		p.kids[0] = by
	default:
		p.kids[1] = by
	}
}

// take removes w from the tiles, and its neighbour gets the room.
func (d *Desktop) take(w *Window) {
	n := d.leafOf(w)
	if n == nil {
		return
	}
	if n.parent == nil {
		delete(d.trees, w.Workspace)
		return
	}
	left := n.parent.kids[0]
	if left == n {
		left = n.parent.kids[1]
	}
	d.swapNode(w.Workspace, n.parent, left)
	left.parent = n.parent.parent
}

func (d *Desktop) layout() {
	for id, t := range d.trees {
		a := d.monitorOf(id).area()
		place(t, [4]float64{float64(a.X + gap), float64(a.Y + gap), float64(a.W - 2*gap), float64(a.H - 2*gap)})
	}
}

func place(n *node, box [4]float64) {
	n.box = box
	if n.window != nil {
		n.window.Rect = Rect{int(box[0]) + gap, int(box[1]) + gap, int(box[2]) - 2*gap, int(box[3]) - 2*gap}
		return
	}
	a, b := box, box
	if n.down {
		a[3] = box[3] * n.ratio / 2
		b[1], b[3] = box[1]+a[3], box[3]-a[3]
	} else {
		a[2] = box[2] * n.ratio / 2
		b[0], b[2] = box[0]+a[2], box[2]-a[2]
	}
	place(n.kids[0], a)
	place(n.kids[1], b)
}

// resize moves the nearest divider each way, like dwindle does it for a
// dispatcher: also when that makes the window itself smaller.
func (d *Desktop) resize(w *Window, dx, dy int) {
	var across, down bool
	for n := d.leafOf(w); n != nil && n.parent != nil; n = n.parent {
		p := n.parent
		if p.down && !down {
			p.ratio, down = clamp(p.ratio+float64(dy)*2/p.box[3], 0.1, 1.9), true
		}
		if !p.down && !across {
			p.ratio, across = clamp(p.ratio+float64(dx)*2/p.box[2], 0.1, 1.9), true
		}
	}
}

func (d *Desktop) setFloating(w *Window, on bool) {
	if w.Floating == on {
		return
	}
	if on {
		r := w.Rect
		d.take(w)
		w.Floating, w.Rect = true, r
		return
	}
	w.Floating, w.Pinned, w.modeFloat = false, false, false
	d.insert(w)
}

func (d *Desktop) setMode(workspace int, mode string) {
	d.Modes[workspace] = mode
	for _, w := range slices.Clone(d.Windows) {
		if w.Workspace != workspace {
			continue
		}
		if mode == "floating" && !w.Floating {
			d.setFloating(w, true)
			w.modeFloat = true
			w.Rect = Rect{w.Rect.X + 10, w.Rect.Y + 40, w.Rect.W - 20, w.Rect.H - 50}
		} else if mode != "floating" && w.modeFloat && !w.Pinned {
			d.setFloating(w, false)
		}
	}
	d.layout()
}

func (d *Desktop) screen(id int) *Monitor {
	for _, m := range d.Monitors {
		if m.ID == id {
			return m
		}
	}
	return d.Monitors[0]
}

func (d *Desktop) moveTo(w *Window, workspace int) {
	if w.Workspace == workspace {
		return
	}
	d.take(w)
	if w.Floating {
		// It keeps its place on the screen, also on another one.
		from, to := d.screen(w.Monitor), d.monitorOf(workspace)
		w.Rect.X, w.Rect.Y = w.Rect.X-from.Rect.X+to.Rect.X, w.Rect.Y-from.Rect.Y+to.Rect.Y
	}
	w.Monitor, w.Workspace = d.monitorOf(workspace).ID, workspace
	if d.mode(workspace) == "floating" && !w.Floating {
		w.Floating, w.modeFloat = true, true
	} else if d.mode(workspace) != "floating" && w.modeFloat {
		w.Floating, w.modeFloat = false, false
	}
	if !w.Floating {
		d.insert(w)
	}
}

var (
	call  = regexp.MustCompile(`^hl\.dsp\.window\.(\w+)\(\{ (.*) \}\)$`)
	field = regexp.MustCompile(`(\w+) = ("[^"]*"|-?\d+|true|false)`)
)

// dispatch runs one Lua dispatcher. Like Hyprland it says "ok" for a window
// that isn't there, and "warning" for one that can't do it.
func (d *Desktop) dispatch(lua string) ([]byte, error) {
	ok, warning := []byte("ok\n"), func(text string) ([]byte, error) { return []byte("warning: " + text + "\n"), nil }
	if address, found := strings.CutPrefix(lua, `hl.dsp.focus({ window = "address:`); found {
		w := d.find(strings.TrimSuffix(address, `" })`))
		if w == nil {
			return warning("hl.focus: window not found")
		}
		if w.Address != d.NoFocus {
			d.Focused = w.Address
		}
		if w.Workspace > 0 {
			d.monitorOf(w.Workspace).Workspace = w.Workspace
		}
		return ok, nil
	}
	switch lua {
	case `hl.dsp.layout("preselect r")`, `hl.dsp.layout("preselect d")`:
		d.preset = lua[len(lua)-3 : len(lua)-2]
		return ok, nil
	}
	m := call.FindStringSubmatch(lua)
	if m == nil {
		return nil, fmt.Errorf("hyprctl dispatch: exit status 7 (error: %s)", lua)
	}
	f := map[string]string{}
	for _, kv := range field.FindAllStringSubmatch(m[2], -1) {
		f[kv[1]] = strings.Trim(kv[2], `"`)
	}
	num := func(key string) int { n, _ := strconv.Atoi(f[key]); return n }
	w := d.find(strings.TrimPrefix(f["window"], "address:"))
	if w == nil {
		return ok, nil
	}
	defer d.layout()
	defer d.tell(m[1] + ">>" + w.Address[2:])
	switch m[1] {
	case "float":
		d.setFloating(w, f["action"] == "on")
	case "swap":
		other := d.find(strings.TrimPrefix(f["target"], "address:"))
		if other == nil {
			return warning("hl.window.swap: target window not found")
		}
		if w.Fullscreen || other.Fullscreen {
			return warning("Can't swap fullscreen window")
		}
		a, b := d.leafOf(w), d.leafOf(other)
		if a == nil || b == nil {
			return warning("not tiled")
		}
		a.window, b.window = other, w
	case "resize":
		x, y := num("x"), num("y")
		switch {
		case w.Fullscreen:
			return warning("Window is fullscreen")
		case w.Floating && f["relative"] == "true":
			w.Rect.W, w.Rect.H = w.Rect.W+x, w.Rect.H+y
		case w.Floating:
			w.Rect.W, w.Rect.H = x, y
		case f["relative"] == "true":
			d.resize(w, x, y)
		default:
			d.resize(w, x-w.Rect.W, y-w.Rect.H)
		}
	case "move":
		if f["workspace"] != "" {
			d.moveTo(w, num("workspace"))
		} else if w.Floating {
			w.Rect.X, w.Rect.Y = num("x"), num("y")
		}
	case "pin":
		if !w.Floating || w.Fullscreen {
			return warning("Window does not qualify to be pinned")
		}
		w.Pinned = f["action"] == "on"
		for _, mon := range d.Monitors {
			if mon.ID == w.Monitor {
				w.Workspace = mon.Workspace
			}
		}
	default:
		return nil, fmt.Errorf("the stand-in doesn't know %q", lua)
	}
	return ok, nil
}
