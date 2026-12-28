package workspace

import (
	"errors"
	"slices"
)

// Dwindle cuts a workspace in two again and again, and swapping or resizing
// never changes how it is cut. When that no longer fits, for example because
// a window left the tiles and came back, rebuild takes the tiles out and puts
// them back one by one, each beside the one it was cut from.
//
// It needs the workspace on the screen, and it is only used when swapping and
// resizing did not bring the places back.

// settled is how far a tile may be off, in pixels, before it is worth cutting
// the workspace anew.
const settled = 24

// cut is a tree of tiles: one tile, or two halves.
type cut struct {
	slot  TileSlot // The tile, or the room both halves have together.
	down  bool     // The halves are one above the other.
	first *cut
	then  *cut
}

// leaf returns the tile that is there before the halves are cut.
func (c *cut) leaf() string {
	for c.first != nil {
		c = c.first
	}
	return c.slot.WindowID
}

// cutsOf finds out how the workspace was cut, or nil when it can't have been.
func cutsOf(slots []TileSlot) *cut {
	if len(slots) == 1 {
		return &cut{slot: slots[0]}
	}
	for _, down := range []bool{false, true} {
		start := func(s TileSlot) int {
			if down {
				return s.Rect.Y
			}
			return s.Rect.X
		}
		size := func(s TileSlot) int {
			if down {
				return s.Rect.H
			}
			return s.Rect.W
		}
		sorted := slices.Clone(slots)
		slices.SortFunc(sorted, func(a, b TileSlot) int { return start(a) - start(b) })
		end := 0
		for i := range len(sorted) - 1 {
			if e := start(sorted[i]) + size(sorted[i]); i == 0 || e > end {
				end = e
			}
			if end > start(sorted[i+1]) {
				continue
			}
			first, then := cutsOf(sorted[:i+1]), cutsOf(sorted[i+1:])
			if first == nil || then == nil {
				return nil
			}
			return &cut{slot: TileSlot{Rect: around(slots)}, down: down, first: first, then: then}
		}
	}
	return nil
}

func around(slots []TileSlot) PixelRect {
	r := slots[0].Rect
	x1, y1, x2, y2 := r.X, r.Y, r.X+r.W, r.Y+r.H
	for _, s := range slots[1:] {
		x1, y1 = min(x1, s.Rect.X), min(y1, s.Rect.Y)
		x2, y2 = max(x2, s.Rect.X+s.Rect.W), max(y2, s.Rect.Y+s.Rect.H)
	}
	return PixelRect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

// widestGap is the most room between two tiles that can be a gap, in pixels.
// More of it was left by a window that is not there.
const (
	widestGap = 60
	tileGap   = 10 // Omarchy's.
)

// fit stretches the slots over the room that the tiles have, so that moving a
// divider never has to squeeze a tile. It returns nil when that can't be done:
// when the workspace has another tile too, or the slots lie over each other.
// The second list is where the tiles are now.
func fit(d Desk, slots []TileSlot) (fitted, now []TileSlot, err error) {
	windows, err := d.Windows()
	if err != nil {
		return nil, nil, err
	}
	var here []TileSlot
	space := 0
	for _, s := range slots {
		if w, ok := findWindow(windows, s.WindowID); ok && !w.Floating {
			here = append(here, s)
			space = w.WorkspaceID
		}
	}
	for _, w := range windows {
		if w.WorkspaceID != space || w.Floating {
			continue
		}
		if w.Fullscreen || w.Grouped {
			return nil, nil, nil
		}
		now = append(now, TileSlot{WindowID: w.WindowID, Rect: w.Rect})
	}
	if len(here) == 0 || len(here) != len(now) {
		return nil, nil, nil
	}
	tree := cutsOf(here)
	if tree == nil {
		return nil, nil, nil
	}
	return tree.spread(around(now), nil), now, nil
}

// sameAs reports whether two workspaces are cut alike, so that one becomes the
// other when only the dividers move.
func (c *cut) sameAs(o *cut) bool {
	switch {
	case c == nil || o == nil:
		return false
	case c.first == nil || o.first == nil:
		return c.first == o.first && c.slot.WindowID == o.slot.WindowID
	}
	return c.down == o.down && c.first.sameAs(o.first) && c.then.sameAs(o.then)
}

// spread adds the tiles of c to out, laid out over room.
func (c *cut) spread(room PixelRect, out []TileSlot) []TileSlot {
	if c.first == nil {
		return append(out, TileSlot{WindowID: c.slot.WindowID, Rect: room})
	}
	a, b := c.first.slot.Rect, c.then.slot.Rect
	first, then := room, room
	if c.down {
		gap := min(b.Y-a.Y-a.H, widestGap)
		first.H = (room.H - gap) * a.H / max(1, a.H+b.H)
		then.Y, then.H = room.Y+first.H+gap, room.H-first.H-gap
	} else {
		gap := min(b.X-a.X-a.W, widestGap)
		first.W = (room.W - gap) * a.W / max(1, a.W+b.W)
		then.X, then.W = room.X+first.W+gap, room.W-first.W-gap
	}
	return c.then.spread(then, c.first.spread(first, out))
}

// loosen evens out a workspace on which a tile is only a strip. That can happen
// when others come back beside a tile that has no slot.
func loosen(d Desk, windowID string) error {
	windows, err := d.Windows()
	if err != nil {
		return err
	}
	w, ok := findWindow(windows, windowID)
	if !ok {
		return nil
	}
	var now []TileSlot
	for _, o := range windows {
		if o.WorkspaceID == w.WorkspaceID && !o.Floating {
			now = append(now, TileSlot{WindowID: o.WindowID, Rect: o.Rect})
		}
	}
	if len(now) < 2 {
		return nil
	}
	room := around(now)
	strip := slices.ContainsFunc(now, func(s TileSlot) bool { return s.Rect.W < room.W/8 || s.Rect.H < room.H/8 })
	tree := cutsOf(now)
	if !strip || tree == nil {
		return nil
	}
	tree.even()
	return resizeTiles(d, tree.spread(room, nil))
}

// even gives each tile of a row or a column the same share.
func (c *cut) even() (across, down int) {
	if c.first == nil {
		return 1, 1
	}
	ax, ay := c.first.even()
	bx, by := c.then.even()
	a, b := &c.first.slot.Rect, &c.then.slot.Rect
	if c.down {
		a.H, b.H = ay*1000, by*1000
		b.Y = a.Y + a.H + tileGap
		return max(ax, bx), ay + by
	}
	a.W, b.W = ax*1000, bx*1000
	b.X = a.X + a.W + tileGap
	return ax + bx, max(ay, by)
}

// rebuild cuts the workspace anew when the tiles are not where they belong. When
// it isn't the one on the screen that can't be done, and they get the sizes
// back that they had before.
func rebuild(d Desk, slots, before []TileSlot) error {
	windows, err := d.Windows()
	if err != nil {
		return err
	}
	off, space := false, 0
	var focused string
	for _, s := range slots {
		w, ok := findWindow(windows, s.WindowID)
		if !ok || w.Floating || w.Fullscreen || w.Grouped || (space != 0 && w.WorkspaceID != space) {
			return nil
		}
		space = w.WorkspaceID
		off = off || abs(w.Rect.X-s.Rect.X) > settled || abs(w.Rect.Y-s.Rect.Y) > settled ||
			abs(w.Rect.W-s.Rect.W) > settled || abs(w.Rect.H-s.Rect.H) > settled
	}
	for _, w := range windows {
		if w.Focused {
			focused = w.WindowID
		}
	}
	tree := cutsOf(slots)
	if !off || tree == nil {
		return nil
	}
	if can, err := d.CanSplit(space); err != nil {
		return err
	} else if !can {
		return resizeTiles(d, before)
	}

	base := tree.leaf()
	for _, s := range slots {
		if s.WindowID != base {
			err = errors.Join(err, d.FloatTile(s.WindowID))
		}
	}
	if err == nil {
		// Without the focus the tiles land in some order, and that is all.
		if err = build(d, tree); errors.Is(err, errNoFocus) {
			err = nil
		}
	}
	// Whatever happened, nobody is left floating.
	windows, readErr := d.Windows()
	err = errors.Join(err, readErr)
	for _, s := range slots {
		if w, ok := findWindow(windows, s.WindowID); ok && w.Floating {
			err = errors.Join(err, d.TileWindow(s.WindowID))
		}
	}
	// Focusing a window on another workspace would go there.
	if w, open := findWindow(windows, focused); open && w.WorkspaceID == space {
		err = errors.Join(err, d.Focus(focused))
	}
	return err
}

var errNoFocus = errors.New("the window does not take the focus")

// build cuts the room of c, which its first tile has to itself so far.
func build(d Desk, c *cut) error {
	if c.first == nil {
		return nil
	}
	if err := d.Focus(c.leaf()); err != nil {
		return err
	}
	// Hyprland says "ok" also when a window doesn't take the focus.
	windows, err := d.Windows()
	if err != nil {
		return err
	}
	if w, _ := findWindow(windows, c.leaf()); !w.Focused {
		return errNoFocus
	}
	if err := d.Preselect(c.down); err != nil {
		return err
	}
	if err := d.TileWindow(c.then.leaf()); err != nil {
		return err
	}
	// Now this divider is the nearest one, which later it may not be.
	if _, err := nudge(d, TileSlot{WindowID: c.leaf(), Rect: c.first.slot.Rect}); err != nil {
		return err
	}
	if err := build(d, c.first); err != nil {
		return err
	}
	return build(d, c.then)
}
