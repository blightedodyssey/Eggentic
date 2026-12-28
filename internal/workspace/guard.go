package workspace

import "fmt"

// Guard checks right before every single command that it may still run and
// that each window is still the one that was meant. A step on a window that
// has closed, or whose address belongs to another window by now, is refused
// with ErrWindowNotFound.
type Guard struct {
	Desk
	allowed func() error
	refs    map[string]string // Window ID to OpenWindow.Ref.
	passed  int
	quiet   bool
}

// KeepFocus leaves the keyboard where it is from now on, for steps that come
// while the person may be typing elsewhere. Tiles then can't be cut anew, and a
// scrolling workspace gets no order.
func (g *Guard) KeepFocus() { g.quiet = true }

// CanSplit is false without the focus, because Preselect goes by it.
func (g *Guard) CanSplit(workspaceID int) (bool, error) {
	if g.quiet {
		return false, nil
	}
	return g.Desk.CanSplit(workspaceID)
}

// Mean adds a window that was chosen later. It can have the address of one
// that has closed since.
func (g *Guard) Mean(w OpenWindow) { g.refs[w.WindowID] = w.Ref() }

// Started reports whether any command was let through.
func (g *Guard) Started() bool { return g.passed > 0 }

// NewGuard wraps d. meant are the windows a person has seen and chosen. A
// window that turns up later is remembered from the first step that uses it.
func NewGuard(d Desk, allowed func() error, meant []OpenWindow) *Guard {
	g := &Guard{Desk: d, allowed: allowed, refs: make(map[string]string, len(meant))}
	for _, w := range meant {
		g.refs[w.WindowID] = w.Ref()
	}
	return g
}

func (g *Guard) sure(ids ...string) error {
	if err := g.allowed(); err != nil {
		return err
	}
	if len(ids) == 0 {
		g.passed++
		return nil
	}
	windows, err := g.Desk.Windows()
	if err != nil {
		return err
	}
	for _, id := range ids {
		w, ok := findWindow(windows, id)
		if !ok {
			return fmt.Errorf("%w: %s", ErrWindowNotFound, id)
		}
		if meant, known := g.refs[id]; !known {
			g.refs[id] = w.Ref()
		} else if meant != w.Ref() {
			return fmt.Errorf("%w: another window has taken the place of %s", ErrWindowNotFound, id)
		}
	}
	g.passed++
	return nil
}

func (g *Guard) SetWorkspaceMode(workspaceID int, mode Mode) error {
	if err := g.sure(); err != nil {
		return err
	}
	return g.Desk.SetWorkspaceMode(workspaceID, mode)
}

func (g *Guard) MoveWindowToWorkspace(windowID string, workspaceID int) error {
	if err := g.sure(windowID); err != nil {
		return err
	}
	return g.Desk.MoveWindowToWorkspace(windowID, workspaceID)
}

func (g *Guard) PlaceFloating(windowID, _ string, rect PixelRect) error {
	return placeFloating(g, windowID, rect)
}

func (g *Guard) SetTileRatio(windowID string, ratio float64) error {
	return setTileRatio(g, windowID, ratio)
}

func (g *Guard) SetScrollOrder(workspaceID int, orderedWindowIDs []string) error {
	if g.quiet {
		return nil
	}
	return focusInOrder(g, workspaceID, orderedWindowIDs)
}

func (g *Guard) TileWindow(windowID string) error {
	if err := g.sure(windowID); err != nil {
		return err
	}
	return g.Desk.TileWindow(windowID)
}

func (g *Guard) SwapTiles(windowID, otherID string) error {
	if err := g.sure(windowID, otherID); err != nil {
		return err
	}
	return g.Desk.SwapTiles(windowID, otherID)
}

func (g *Guard) ResizeTile(windowID string, dx, dy int) error {
	if err := g.sure(windowID); err != nil {
		return err
	}
	return g.Desk.ResizeTile(windowID, dx, dy)
}

func (g *Guard) FloatTile(windowID string) error {
	if err := g.sure(windowID); err != nil {
		return err
	}
	return g.Desk.FloatTile(windowID)
}

func (g *Guard) SizeFloating(windowID string, rect PixelRect) error {
	if err := g.sure(windowID); err != nil {
		return err
	}
	return g.Desk.SizeFloating(windowID, rect)
}

func (g *Guard) PutFloating(windowID string, rect PixelRect) error {
	if err := g.sure(windowID); err != nil {
		return err
	}
	return g.Desk.PutFloating(windowID, rect)
}

func (g *Guard) Preselect(down bool) error {
	if err := g.sure(); err != nil {
		return err
	}
	return g.Desk.Preselect(down)
}

func (g *Guard) Focus(windowID string) error {
	if g.quiet {
		return errNoFocus
	}
	if err := g.sure(windowID); err != nil {
		return err
	}
	return g.Desk.Focus(windowID)
}

func (g *Guard) SetPinned(windowID string, pinned bool) error {
	if err := g.sure(windowID); err != nil {
		return err
	}
	return g.Desk.SetPinned(windowID, pinned)
}
