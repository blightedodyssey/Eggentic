package workspace

import (
	"errors"
	"fmt"
	"time"
)

// Desk adds to Adapter what arranging by hand needs. Like Adapter it has no
// way to close a window, start a program, type or approve anything.
type Desk interface {
	Adapter
	// TileWindow puts a floating window back into the tiles.
	TileWindow(windowID string) error
	// SwapTiles lets two tiles trade places.
	SwapTiles(windowID, otherID string) error
	// ResizeTile moves the nearest divider beside a tile by dx pixels and the
	// nearest one above or below it by dy.
	ResizeTile(windowID string, dx, dy int) error
	// FloatTile takes a tile out of the tiles, at any place.
	FloatTile(windowID string) error
	// SizeFloating and PutFloating give a floating window its size, and then
	// its place. PlaceFloating is FloatTile and these two.
	SizeFloating(windowID string, rect PixelRect) error
	PutFloating(windowID string, rect PixelRect) error
	// OnScreen reports whether a workspace is the one that has the focus.
	OnScreen(workspaceID int) (bool, error)
	// CanSplit reports whether Preselect works on a workspace right now.
	CanSplit(workspaceID int) (bool, error)
	// Preselect lets the next tile take the right or the lower half of the one
	// that has the focus.
	Preselect(down bool) error
	// Focus gives a window the focus.
	Focus(windowID string) error
	// SetPinned keeps a floating window on every workspace, or ends that.
	SetPinned(windowID string, pinned bool) error
}

// ChangeKind names one change to one window.
type ChangeKind string

const (
	ChangeSwap  ChangeKind = "swap"  // Trade places with another tile.
	ChangePlace ChangeKind = "place" // Float at a place.
	ChangeTile  ChangeKind = "tile"  // Back into the tiles.
	ChangeSpace ChangeKind = "space" // To another workspace.
	ChangePin   ChangeKind = "pin"   // Float on every workspace.
	ChangeUnpin ChangeKind = "unpin"
)

// Change is one change to one window, with the exact target.
type Change struct {
	Kind        ChangeKind
	WindowID    string
	OtherID     string // Swap.
	WorkspaceID int    // Space.
	MonitorID   string // Place and pin.
	Rect        PixelRect
}

// ErrNotApplied reports that the compositor accepted a change, but the windows
// don't show it. Hyprland says "ok" for a window that is already gone.
var ErrNotApplied = errors.New("the windows did not change as asked")

// placeFloating is PlaceFloating in single commands, so that a Guard can check
// before each of them.
func placeFloating(d Desk, windowID string, rect PixelRect) error {
	if rect.W < 1 || rect.H < 1 {
		return fmt.Errorf("invalid floating rect %+v", rect)
	}
	if err := d.FloatTile(windowID); err != nil {
		return err
	}
	if err := d.SizeFloating(windowID, rect); err != nil {
		return err
	}
	return d.PutFloating(windowID, rect)
}

// Verification waits this long for the compositor, which finishes some moves
// just after it has answered.
const (
	settleTries = 5
	settlePause = 40 * time.Millisecond
)

// Change applies one change, checks that it took effect, and keeps it as the
// single Undo.
func (e *Engine) Change(c Change) error {
	desk, ok := e.adapter.(Desk)
	if !ok {
		return errors.New("this adapter can't arrange windows")
	}
	monitors, windows, err := e.inventory()
	if err != nil {
		return err
	}
	w, ok := findWindow(windows, c.WindowID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, c.WindowID)
	}
	other, hasOther := findWindow(windows, c.OtherID)
	if c.Kind == ChangeSwap && !hasOther {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, c.OtherID)
	}
	mode, err := e.adapter.WorkspaceMode(w.WorkspaceID)
	if err != nil {
		return fmt.Errorf("read the workspace's layout: %w", err)
	}
	// All windows of the workspace, because the other tiles move along.
	rec := captureUndoRecord(w.WorkspaceID, mode, windows, []PlannedAction{{WindowID: w.WindowID}})
	rec.ModeAfter = mode
	noteAreas(rec.Windows, monitors)

	want := w
	single := false
	switch c.Kind {
	case ChangeSwap:
		single, err = true, desk.SwapTiles(c.WindowID, c.OtherID)
	case ChangePlace:
		want.Floating, want.Rect, want.MonitorID = true, c.Rect, c.MonitorID
	case ChangeTile:
		want.Floating, want.Pinned = false, false
	case ChangeSpace:
		// The compositor itself keeps a floating window at its place on the
		// screen, also when the workspace is on another one.
		want.WorkspaceID = c.WorkspaceID
		single, err = true, desk.MoveWindowToWorkspace(c.WindowID, c.WorkspaceID)
	case ChangePin:
		want.Floating, want.Pinned = true, true
		if !w.Floating {
			want.Rect, want.MonitorID = c.Rect, c.MonitorID
		}
	case ChangeUnpin:
		want.Pinned = false
	default:
		return fmt.Errorf("unknown change %q", c.Kind)
	}
	if err != nil {
		return err
	}
	if !single {
		if err := settle(desk, want); err != nil {
			// It may be halfway, and then the Undo helps.
			return errors.Join(err, e.keepUndo(rec))
		}
	}
	applied := verify(desk, func(now []OpenWindow) bool {
		n, ok := findWindow(now, c.WindowID)
		if !ok || n.Ref() != w.Ref() {
			return false
		}
		if c.Kind == ChangeSwap {
			o, ok := findWindow(now, c.OtherID)
			return ok && !n.Floating && !o.Floating && n.Rect != w.Rect && o.Rect != other.Rect
		}
		// The space it goes to can be one of floating windows.
		return (n.Floating == want.Floating || c.Kind == ChangeSpace) && n.Pinned == want.Pinned &&
			(want.Pinned || c.Kind == ChangeUnpin || n.WorkspaceID == want.WorkspaceID) &&
			(c.Kind != ChangePlace || near(n.Rect, want.Rect))
	})
	return errors.Join(applied, e.noteAfter(rec))
}

// verify reads the windows until ok accepts them, or gives up.
func verify(a Adapter, ok func([]OpenWindow) bool) error {
	for try := 1; ; try++ {
		now, err := a.Windows()
		if err != nil {
			return fmt.Errorf("read the windows back: %w", err)
		}
		if ok(now) {
			return nil
		}
		if try == settleTries {
			return ErrNotApplied
		}
		time.Sleep(settlePause)
	}
}

// near compares places. An app can refuse to be smaller than it likes.
func near(a, b PixelRect) bool {
	const slack = 40
	return abs(a.X-b.X) <= slack && abs(a.Y-b.Y) <= slack
}

// settle brings one window into the wanted state with as few steps as it
// takes. Tiles get their place afterwards, all together, from ArrangeTiles.
func settle(d Desk, want OpenWindow) error {
	windows, err := d.Windows()
	if err != nil {
		return err
	}
	now, ok := findWindow(windows, want.WindowID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, want.WindowID)
	}
	if now.Pinned && !want.Pinned {
		if err := d.SetPinned(now.WindowID, false); err != nil {
			return err
		}
	}
	if now.WorkspaceID != want.WorkspaceID && !want.Pinned {
		if err := d.MoveWindowToWorkspace(now.WindowID, want.WorkspaceID); err != nil {
			return err
		}
	}
	switch {
	case !want.Floating && now.Floating:
		if err := d.TileWindow(now.WindowID); err != nil {
			return err
		}
	case want.Floating && (!now.Floating || now.Rect != want.Rect || now.WorkspaceID != want.WorkspaceID):
		if err := d.PlaceFloating(now.WindowID, want.MonitorID, want.Rect); err != nil {
			return err
		}
	}
	if want.Pinned && !now.Pinned {
		return d.SetPinned(now.WindowID, true)
	}
	return nil
}

// bringTo gets a window onto a workspace. A pinned one has to be let go first.
func bringTo(d Desk, w OpenWindow, workspaceID int) error {
	if w.Pinned {
		if err := d.SetPinned(w.WindowID, false); err != nil {
			return fmt.Errorf("unpin window %s: %w", w.WindowID, err)
		}
	}
	if w.WorkspaceID == workspaceID && !w.Pinned {
		return nil
	}
	if err := d.MoveWindowToWorkspace(w.WindowID, workspaceID); err != nil {
		return fmt.Errorf("move window %s: %w", w.WindowID, err)
	}
	return nil
}

// applyToDesk does the restore steps that only a Desk knows.
func applyToDesk(d Desk, act PlannedAction) error {
	switch act.Kind {
	case ActionTile:
		windows, err := d.Windows()
		if err != nil {
			return err
		}
		if w, ok := findWindow(windows, act.WindowID); !ok {
			return fmt.Errorf("%w: %s", ErrWindowNotFound, act.WindowID)
		} else if !w.Floating {
			return nil
		}
		return d.TileWindow(act.WindowID)
	case ActionPin:
		return d.SetPinned(act.WindowID, true)
	case ActionArrangeTiles:
		return ArrangeTiles(d, act.Tiles)
	}
	return nil
}

func findWindow(windows []OpenWindow, id string) (OpenWindow, bool) {
	for _, w := range windows {
		if id != "" && w.WindowID == id {
			return w, true
		}
	}
	return OpenWindow{}, false
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
