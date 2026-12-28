package workspace

import "fmt"

// TileSlot is the place a tile should have, in screen pixels.
type TileSlot struct {
	WindowID string    `json:"window_id"`
	Rect     PixelRect `json:"rect"`
}

const (
	tileSlack  = 3 // Pixels. Less is rounding.
	tileRounds = 3 // Moving one divider shifts the tiles behind it.
)

// ArrangeTiles gives tiles their places back: first it swaps them into the
// nearest places there are, then it moves the dividers. When Hyprland cuts the
// workspace in another way by now, it is cut anew, if it is the one on the
// screen. Elsewhere the sizes then stay as they are.
// Windows that have closed or float by now are left out, and the others share
// their room. With a tile there that has no slot, or slots that don't fit
// together, the order is all that is brought back, and no size changes.
func ArrangeTiles(d Desk, slots []TileSlot) error {
	now, err := tilesOf(d, slots)
	if err != nil || len(now) < 2 {
		return err
	}
	places := make([]PixelRect, len(now))
	for i, t := range now {
		places[i] = t.at
	}
	// The room can be another one by now, for example on another screen.
	wants, ats := []TileSlot{}, []TileSlot{}
	for _, t := range now {
		wants, ats = append(wants, TileSlot{Rect: t.want}), append(ats, TileSlot{Rect: t.at})
	}
	from, to := around(wants), around(ats)
	for i := range now {
		w := &now[i].want
		w.X, w.W = to.X+(w.X-from.X)*to.W/max(1, from.W), w.W*to.W/max(1, from.W)
		w.Y, w.H = to.Y+(w.Y-from.Y)*to.H/max(1, from.H), w.H*to.H/max(1, from.H)
	}
	goal := assign(now, places)
	// at[i] is the tile that is in place i.
	at := make([]int, len(now))
	for i := range at {
		at[i] = i
	}
	for tile, place := range goal {
		if at[place] == tile {
			continue
		}
		if err := d.SwapTiles(now[tile].id, now[at[place]].id); err != nil {
			return err
		}
		for from := range at {
			if at[from] == tile {
				at[from], at[place] = at[place], tile
				break
			}
		}
	}
	slots, before, err := fit(d, slots)
	if err != nil {
		return err
	}
	if slots == nil {
		return loosen(d, now[0].id)
	}
	tree := cutsOf(slots)
	if tree.sameAs(cutsOf(before)) {
		if err := resizeTiles(d, slots); err != nil {
			return err
		}
	}
	return rebuild(d, slots, before)
}

type tile struct {
	id       string
	at, want PixelRect
}

func tilesOf(d Desk, slots []TileSlot) ([]tile, error) {
	windows, err := d.Windows()
	if err != nil {
		return nil, err
	}
	var out []tile
	space := 0
	for _, s := range slots {
		w, ok := findWindow(windows, s.WindowID)
		if !ok || w.Floating || w.Fullscreen || w.Grouped || (space != 0 && w.WorkspaceID != space) {
			continue
		}
		space = w.WorkspaceID
		out = append(out, tile{id: w.WindowID, at: w.Rect, want: s.Rect})
	}
	return out, nil
}

// assign returns the place for each tile so that together they are as close to
// where they should be as swapping can bring them.
func assign(tiles []tile, places []PixelRect) []int {
	cost := func(t, p int) int {
		a, b := tiles[t].want, places[p]
		return abs(2*a.X+a.W-2*b.X-b.W) + abs(2*a.Y+a.H-2*b.Y-b.H)
	}
	goal := make([]int, len(tiles))
	for i := range goal {
		goal[i] = i
	}
	for better := true; better; {
		better = false
		for i := range goal {
			for j := i + 1; j < len(goal); j++ {
				if cost(i, goal[j])+cost(j, goal[i]) < cost(i, goal[i])+cost(j, goal[j]) {
					goal[i], goal[j] = goal[j], goal[i]
					better = true
				}
			}
		}
	}
	return goal
}

func resizeTiles(d Desk, slots []TileSlot) error {
	for range tileRounds {
		moved := false
		for _, s := range slots {
			did, err := nudge(d, s)
			if err != nil {
				return fmt.Errorf("resize tile %s: %w", s.WindowID, err)
			}
			moved = moved || did
		}
		if !moved {
			return nil
		}
	}
	return nil
}

// nudge moves the dividers beside one tile toward its slot. From outside
// nobody can tell whether the nearest divider is at its left or its right
// edge, so it looks at which edge moved, and corrects once.
func nudge(d Desk, s TileSlot) (bool, error) {
	read := func() (PixelRect, bool, error) {
		now, err := tilesOf(d, []TileSlot{s})
		if err != nil || len(now) == 0 {
			return PixelRect{}, false, err
		}
		return now[0].at, true, nil
	}
	before, ok, err := read()
	if err != nil || !ok {
		return false, err
	}
	dx := edgeStep(before.X, before.W, s.Rect.X, s.Rect.W)
	dy := edgeStep(before.Y, before.H, s.Rect.Y, s.Rect.H)
	if dx == 0 && dy == 0 {
		return false, nil
	}
	if err := d.ResizeTile(s.WindowID, dx, dy); err != nil {
		return false, err
	}
	after, ok, err := read()
	if err != nil || !ok {
		return false, err
	}
	fixX := correction(before.X, before.W, after.X, after.W, s.Rect.X, s.Rect.W)
	fixY := correction(before.Y, before.H, after.Y, after.H, s.Rect.Y, s.Rect.H)
	if fixX != 0 || fixY != 0 {
		if err := d.ResizeTile(s.WindowID, fixX, fixY); err != nil {
			return false, err
		}
	}
	return after != before, nil
}

// edgeStep is how far the edge that is off by more has to move.
func edgeStep(pos, size, wantPos, wantSize int) int {
	near, far := wantPos-pos, wantPos+wantSize-pos-size
	step := far
	if abs(near) > abs(far) {
		step = near
	}
	if abs(step) <= tileSlack {
		return 0
	}
	return step
}

// correction is what is left to do when the other edge moved than was meant:
// that edge has to go to its own place instead.
func correction(pos, size, nowPos, nowSize, wantPos, wantSize int) int {
	nearMoved, farMoved := nowPos != pos, nowPos+nowSize != pos+size
	var left int
	switch {
	case nearMoved && !farMoved:
		left = wantPos - nowPos
	case farMoved && !nearMoved:
		left = wantPos + wantSize - nowPos - nowSize
	}
	if abs(left) <= tileSlack {
		return 0
	}
	return left
}
