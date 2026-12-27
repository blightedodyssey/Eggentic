package queue

import "errors"

// ErrNotFound indicates a pane or window no longer exists in the live adapter.
var ErrNotFound = errors.New("target not found")

// FocusAdapter abstracts Hyprland window control and Herdr pane control so the
// real reducer can be exercised deterministically against synthetic fixtures
// before touching any live compositor session.
type FocusAdapter interface {
	ListWindows() ([]CompositorWindow, error)
	ActiveWindow() (string, error)
	FocusWindow(windowID string) error

	ReadPane(paneID string) (HerdrPane, error)
	ActivePane() (string, error)
	FocusPane(clientID, paneID string) error
}

// SideEffectCounts proves the focus coordinator never triggered launches,
// approvals, or prompt submissions.
type SideEffectCounts struct {
	Launches  int `json:"launches"`
	Approvals int `json:"approvals"`
	Submits   int `json:"submits"`
}

// FakeAdapter is an in-memory compositor + Herdr fixture used by replay and the
// 20-case P1 test matrix.
type FakeAdapter struct {
	Windows       []CompositorWindow
	Panes         map[string]HerdrPane
	CurrentWindow string
	CurrentPane   string

	// Fault injection hooks for failure-mode tests.
	FailFocusWindow     bool
	FailFocusPane       bool
	WindowVerifyMismatch string // if non-empty, ActiveWindow returns this after FocusWindow
	PaneVerifyMismatch   string // if non-empty, ActivePane returns this after FocusPane

	FocusWindowCalls []string
	FocusPaneCalls   []string
	SideEffects      SideEffectCounts
}

// NewFakeAdapter constructs an empty deterministic adapter fixture.
func NewFakeAdapter(initialWindow string) *FakeAdapter {
	return &FakeAdapter{
		Panes:         make(map[string]HerdrPane),
		CurrentWindow: initialWindow,
	}
}

func (f *FakeAdapter) ListWindows() ([]CompositorWindow, error) {
	out := make([]CompositorWindow, len(f.Windows))
	copy(out, f.Windows)
	return out, nil
}

func (f *FakeAdapter) ActiveWindow() (string, error) {
	return f.CurrentWindow, nil
}

func (f *FakeAdapter) FocusWindow(windowID string) error {
	f.FocusWindowCalls = append(f.FocusWindowCalls, windowID)
	if f.FailFocusWindow {
		return errors.New("compositor refused window focus")
	}
	found := false
	for _, w := range f.Windows {
		if w.WindowID == windowID {
			found = true
			break
		}
	}
	if !found {
		return ErrNotFound
	}
	if f.WindowVerifyMismatch != "" {
		f.CurrentWindow = f.WindowVerifyMismatch
		return nil
	}
	f.CurrentWindow = windowID
	return nil
}

func (f *FakeAdapter) ReadPane(paneID string) (HerdrPane, error) {
	p, ok := f.Panes[paneID]
	if !ok {
		return HerdrPane{}, ErrNotFound
	}
	return p, nil
}

func (f *FakeAdapter) ActivePane() (string, error) {
	return f.CurrentPane, nil
}

func (f *FakeAdapter) FocusPane(clientID, paneID string) error {
	f.FocusPaneCalls = append(f.FocusPaneCalls, clientID+":"+paneID)
	if f.FailFocusPane {
		return errors.New("herdr refused agent.focus")
	}
	p, ok := f.Panes[paneID]
	if !ok {
		return ErrNotFound
	}
	if p.Detached {
		return errors.New("pane session is detached")
	}
	if f.PaneVerifyMismatch != "" {
		f.CurrentPane = f.PaneVerifyMismatch
		return nil
	}
	f.CurrentPane = paneID
	return nil
}

// CloseWindow removes a window from the simulated compositor to test Back
// behavior when the user's prior window no longer exists.
func (f *FakeAdapter) CloseWindow(windowID string) {
	next := f.Windows[:0]
	for _, w := range f.Windows {
		if w.WindowID != windowID {
			next = append(next, w)
		}
	}
	f.Windows = next
	if f.CurrentWindow == windowID {
		f.CurrentWindow = ""
	}
}
