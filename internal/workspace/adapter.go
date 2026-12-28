package workspace

import (
	"errors"
	"fmt"
	"sort"
)

// ErrWindowNotFound indicates a window disappeared before placement or Undo.
var ErrWindowNotFound = errors.New("window not found")

// Adapter abstracts compositor + Omarchy workspace layout operations.
// By design it exposes ZERO methods to close unexpected apps, launch arbitrary
// processes, or submit work to agents.
type Adapter interface {
	Monitors() ([]Monitor, error)
	Windows() ([]OpenWindow, error)
	WorkspaceMode(workspaceID int) (Mode, error)
	SetWorkspaceMode(workspaceID int, mode Mode) error
	MoveWindowToWorkspace(windowID string, workspaceID int) error
	PlaceFloating(windowID string, monitorID string, rect PixelRect) error
	SetTileRatio(windowID string, ratio float64) error
	SetScrollOrder(workspaceID int, orderedWindowIDs []string) error
}

// DelayedWindow schedules a window to appear after AppearAtPoll calls to Windows().
type DelayedWindow struct {
	AppearAtPoll int
	Window       OpenWindow
}

// FakeAdapter is a deterministic compositor + Omarchy fixture for Stage 2
// unit tests and the 10-case acceptance matrix.
type FakeAdapter struct {
	MonitorList   []Monitor
	WindowList    []OpenWindow
	Modes         map[int]Mode
	TileRatios    map[string]float64
	ScrollOrders  map[int][]string
	Delayed       []DelayedWindow
	PollCount     int
	SideEffects   SideEffectCounts
	FailSetMode   bool
	FailPlace     bool
	ModeHistory   []Mode
}

// NewFakeAdapter builds a fixture with a default laptop primary monitor.
func NewFakeAdapter() *FakeAdapter {
	return &FakeAdapter{
		MonitorList: []Monitor{
			{
				ID:       "eDP-1",
				Name:     "laptop-primary",
				WorkArea: PixelRect{X: 0, Y: 30, W: 1920, H: 1050},
				Primary:  true,
				Scale:    2.0,
			},
		},
		Modes:        map[int]Mode{1: ModeTiling},
		TileRatios:   make(map[string]float64),
		ScrollOrders: make(map[int][]string),
	}
}

func (f *FakeAdapter) Monitors() ([]Monitor, error) {
	out := make([]Monitor, len(f.MonitorList))
	copy(out, f.MonitorList)
	return out, nil
}

func (f *FakeAdapter) Windows() ([]OpenWindow, error) {
	f.PollCount++
	if len(f.Delayed) > 0 {
		remaining := f.Delayed[:0]
		for _, d := range f.Delayed {
			if f.PollCount >= d.AppearAtPoll {
				f.WindowList = append(f.WindowList, d.Window)
			} else {
				remaining = append(remaining, d)
			}
		}
		f.Delayed = remaining
	}
	out := make([]OpenWindow, len(f.WindowList))
	copy(out, f.WindowList)
	sort.Slice(out, func(i, j int) bool {
		return out[i].WindowID < out[j].WindowID
	})
	return out, nil
}

func (f *FakeAdapter) WorkspaceMode(workspaceID int) (Mode, error) {
	if m, ok := f.Modes[workspaceID]; ok {
		return m, nil
	}
	return ModeTiling, nil
}

func (f *FakeAdapter) SetWorkspaceMode(workspaceID int, mode Mode) error {
	if f.FailSetMode {
		return errors.New("omarchy workspace helper refused mode change")
	}
	if _, err := ParseMode(string(mode)); err != nil {
		return err
	}
	if f.Modes == nil {
		f.Modes = make(map[int]Mode)
	}
	f.Modes[workspaceID] = mode
	f.ModeHistory = append(f.ModeHistory, mode)
	for i := range f.WindowList {
		if f.WindowList[i].WorkspaceID == workspaceID {
			f.WindowList[i].Floating = (mode == ModeFreeform)
		}
	}
	return nil
}

func (f *FakeAdapter) MoveWindowToWorkspace(windowID string, workspaceID int) error {
	for i := range f.WindowList {
		if f.WindowList[i].WindowID == windowID {
			f.WindowList[i].WorkspaceID = workspaceID
			return nil
		}
	}
	return ErrWindowNotFound
}

func (f *FakeAdapter) PlaceFloating(windowID string, monitorID string, rect PixelRect) error {
	if f.FailPlace {
		return errors.New("compositor refused floating placement")
	}
	for i := range f.WindowList {
		if f.WindowList[i].WindowID == windowID {
			f.WindowList[i].Floating = true
			f.WindowList[i].MonitorID = monitorID
			f.WindowList[i].Rect = rect
			return nil
		}
	}
	return ErrWindowNotFound
}

func (f *FakeAdapter) SetTileRatio(windowID string, ratio float64) error {
	for _, w := range f.WindowList {
		if w.WindowID == windowID {
			if f.TileRatios == nil {
				f.TileRatios = make(map[string]float64)
			}
			f.TileRatios[windowID] = ratio
			return nil
		}
	}
	return ErrWindowNotFound
}

func (f *FakeAdapter) SetScrollOrder(workspaceID int, orderedWindowIDs []string) error {
	if f.ScrollOrders == nil {
		f.ScrollOrders = make(map[int][]string)
	}
	indexByID := make(map[string]int, len(orderedWindowIDs))
	for i, id := range orderedWindowIDs {
		indexByID[id] = i
	}
	for i := range f.WindowList {
		if idx, ok := indexByID[f.WindowList[i].WindowID]; ok {
			f.WindowList[i].WorkspaceID = workspaceID
			f.WindowList[i].ScrollIndex = idx
		}
	}
	cp := make([]string, len(orderedWindowIDs))
	copy(cp, orderedWindowIDs)
	f.ScrollOrders[workspaceID] = cp
	return nil
}

// FindWindow returns a copy of the window matching windowID for test assertions.
func (f *FakeAdapter) FindWindow(windowID string) (OpenWindow, error) {
	for _, w := range f.WindowList {
		if w.WindowID == windowID {
			return w, nil
		}
	}
	return OpenWindow{}, fmt.Errorf("%w: %s", ErrWindowNotFound, windowID)
}

// UnplugMonitor removes a monitor by ID to simulate hot-unplug fallback.
func (f *FakeAdapter) UnplugMonitor(monitorID string) {
	next := f.MonitorList[:0]
	for _, m := range f.MonitorList {
		if m.ID != monitorID {
			next = append(next, m)
		}
	}
	f.MonitorList = next
}
