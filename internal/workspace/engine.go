package workspace

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

const (
	defaultWaitDeadline = 500 * time.Millisecond
	defaultPollInterval = 10 * time.Millisecond
)

// ApplyOptions controls whether Restore executes a dry-run plan only or applies
// approved workspace continuity changes.
type ApplyOptions struct {
	DryRun         bool
	WaitForDelayed bool
	WaitDeadline   time.Duration
	PollInterval   time.Duration
	// Continue goes on with the restore before it, for windows that came late.
	// One Undo then takes back both.
	Continue bool
}

type undoWindowState struct {
	WindowID    string    `json:"window_id"`
	WorkspaceID int       `json:"workspace_id"`
	MonitorID   string    `json:"monitor_id"`
	Floating    bool      `json:"floating"`
	Rect        PixelRect `json:"rect"`
	ScrollIndex int       `json:"scroll_index,omitempty"`
	Ref         string    `json:"ref,omitempty"` // OpenWindow.Ref. Older records have none.
	Pinned      bool      `json:"pinned,omitempty"`
	Area        PixelRect `json:"area,omitzero"` // Work area of its monitor.
}

type undoRecord struct {
	SchemaVersion int               `json:"schema_version"`
	WorkspaceID   int               `json:"workspace_id"`
	PriorMode     Mode              `json:"prior_mode"`
	Windows       []undoWindowState `json:"windows"`
	ScrollOrder   []string          `json:"scroll_order,omitempty"`
	// What the change left behind. Whatever is different by the time of the
	// Undo was done by hand, and stays. Older records don't have it.
	After     []undoWindowState `json:"after,omitempty"`
	ModeAfter Mode              `json:"mode_after,omitempty"`
	// Entries of After that stay, although the windows are elsewhere by now.
	kept []undoWindowState
}

// Engine plans, applies, and single-step-undoes workspace continuity restores
// without ever closing unexpected apps or resubmitting agent work.
type Engine struct {
	adapter  Adapter
	lastUndo *undoRecord
	undoPath string
}

// NewEngine constructs a workspace restore engine over adapter.
func NewEngine(adapter Adapter) *Engine {
	return &Engine{adapter: adapter}
}

// SetUndoPath enables atomic persistence of the single Undo record at path
// so `borderline-panel restore --undo` works across separate CLI invocations.
func (e *Engine) SetUndoPath(path string) {
	e.undoPath = path
}

// HasUndo reports whether a single Undo record is currently available in
// memory or in the configured persisted undo store.
func (e *Engine) HasUndo() bool {
	if e.lastUndo != nil {
		return true
	}
	if e.undoPath == "" {
		return false
	}
	rec, err := loadUndoRecord(e.undoPath)
	return err == nil && rec != nil
}

// Plan produces a zero-mutation dry-run restore plan against the current
// monitor and window inventory.
func (e *Engine) Plan(snap LayoutSnapshot) (RestorePlan, error) {
	if e.adapter == nil {
		return RestorePlan{}, errors.New("workspace adapter is required")
	}
	if err := snap.Validate(); err != nil {
		return RestorePlan{}, err
	}
	monitors, err := e.adapter.Monitors()
	if err != nil {
		return RestorePlan{}, fmt.Errorf("list monitors: %w", err)
	}
	if len(monitors) == 0 {
		return RestorePlan{}, errors.New("no active monitors reported by compositor")
	}
	windows, err := e.adapter.Windows()
	if err != nil {
		return RestorePlan{}, fmt.Errorf("list windows: %w", err)
	}
	return buildPlan(snap, monitors, windows, nil), nil
}

// Apply runs Plan and, unless opts.DryRun is true, applies approved mode,
// geometry, tile ratios, and scroll order while recording a single Undo state.
func (e *Engine) Apply(snap LayoutSnapshot, opts ApplyOptions) (RestoreResult, error) {
	if e.adapter == nil {
		return RestoreResult{}, errors.New("workspace adapter is required")
	}
	if err := snap.Validate(); err != nil {
		return RestoreResult{}, err
	}
	if opts.DryRun {
		plan, err := e.Plan(snap)
		if err != nil {
			return RestoreResult{}, err
		}
		return RestoreResult{
			DryRun:        true,
			Applied:       false,
			UndoAvailable: e.HasUndo(),
			Plan:          plan,
		}, nil
	}

	monitors, err := e.adapter.Monitors()
	if err != nil {
		return RestoreResult{}, fmt.Errorf("list monitors: %w", err)
	}
	if len(monitors) == 0 {
		return RestoreResult{}, errors.New("no active monitors reported by compositor")
	}

	windows, timedOutRoles, err := e.waitForExpectedWindows(snap, monitors, opts)
	if err != nil {
		return RestoreResult{}, err
	}

	priorMode, modeErr := e.adapter.WorkspaceMode(snap.WorkspaceID)
	if modeErr != nil {
		priorMode = ModeTiling
	}
	desk, _ := e.adapter.(Desk)

	plan := buildPlan(snap, monitors, windows, timedOutRoles)

	// Record single Undo snapshot BEFORE mutating any workspace state,
	// scoped strictly to windows on snap.WorkspaceID or touched by plan.Actions.
	rec := captureUndoRecord(snap.WorkspaceID, priorMode, windows, plan.Actions)
	rec.ModeAfter = snap.Mode
	noteAreas(rec.Windows, monitors)
	if opts.Continue && e.lastUndo != nil {
		rec = e.lastUndo.with(rec, monitors, windows)
	}

	// The Undo comes first, so that even a restore that fails halfway has one.
	// The record replaces any prior Undo per Restore Rules.
	before, _ := e.undoRecord()
	var warnings []string
	undoAvailable := true
	if err := e.keepUndo(rec); err != nil {
		warnings = append(warnings, err.Error())
		undoAvailable = false
	}
	// A Desk remembers the mode, so it is only set when it changes.
	if desk == nil || modeErr != nil || priorMode != snap.Mode {
		if err := e.adapter.SetWorkspaceMode(snap.WorkspaceID, snap.Mode); err != nil {
			err = e.modeError(snap.WorkspaceID, priorMode, fmt.Errorf("set workspace mode: %w", err))
			if errors.Is(err, ErrModeRefused) { // So only the Undo from before counts, if any.
				if before != nil {
					err = errors.Join(err, e.keepUndo(*before))
				} else {
					e.lastUndo = nil
					err = errors.Join(err, removeUndoRecord(e.undoPath))
				}
				undoAvailable = e.HasUndo()
			}
			return RestoreResult{Plan: plan, Warnings: warnings, UndoAvailable: undoAvailable}, err
		}
	}
	for _, act := range plan.Actions {
		err := e.run(act, snap.WorkspaceID, windows)
		if err == nil {
			continue
		}
		// Tiling split ratios are best-effort, and a window that closed just
		// now is no reason to leave the others halfway.
		if act.Kind == ActionResizeTile || (desk != nil && errors.Is(err, ErrWindowNotFound)) {
			warnings = append(warnings, err.Error())
			continue
		}
		return RestoreResult{Plan: plan, Warnings: warnings, UndoAvailable: undoAvailable}, err
	}

	if desk != nil {
		if err := e.noteAfter(rec); err != nil {
			warnings = append(warnings, err.Error())
		}
	}

	return RestoreResult{
		Applied:       true,
		UndoAvailable: undoAvailable,
		Plan:          plan,
		Warnings:      warnings,
		SideEffects:   SideEffectCounts{},
	}, nil
}

// ErrModeRefused reports that a workspace kept its layout, and that nothing
// else was changed either.
var ErrModeRefused = errors.New("the workspace keeps its layout")

func (e *Engine) modeError(workspaceID int, was Mode, err error) error {
	if now, readErr := e.adapter.WorkspaceMode(workspaceID); readErr == nil && now == was {
		return fmt.Errorf("%w: %w", ErrModeRefused, err)
	}
	return err
}

// run does one step of a restore.
func (e *Engine) run(act PlannedAction, workspaceID int, windows []OpenWindow) error {
	desk, _ := e.adapter.(Desk)
	switch act.Kind {
	case ActionReuse:
		if desk != nil {
			w, _ := findWindow(windows, act.WindowID)
			return bringTo(desk, w, workspaceID)
		}
		if act.WindowID != "" {
			if err := e.adapter.MoveWindowToWorkspace(act.WindowID, workspaceID); err != nil {
				return fmt.Errorf("move window %s: %w", act.WindowID, err)
			}
		}
	case ActionPlaceFloat:
		if act.WindowID != "" && act.TargetRect != nil {
			if err := e.adapter.PlaceFloating(act.WindowID, act.MonitorID, *act.TargetRect); err != nil {
				return fmt.Errorf("place floating %s: %w", act.WindowID, err)
			}
		}
	case ActionResizeTile:
		if act.WindowID != "" && act.TileRatio > 0 {
			if err := e.adapter.SetTileRatio(act.WindowID, act.TileRatio); err != nil {
				return fmt.Errorf("best-effort tile ratio skipped for %s: %w", act.WindowID, err)
			}
		}
	case ActionOrderScroll:
		if len(act.ScrollOrder) > 0 {
			if err := e.adapter.SetScrollOrder(workspaceID, act.ScrollOrder); err != nil {
				return fmt.Errorf("set scroll order: %w", err)
			}
		}
	case ActionTile, ActionPin, ActionArrangeTiles:
		if desk == nil {
			return fmt.Errorf("%s: this adapter can't arrange windows", act.Detail)
		}
		if err := applyToDesk(desk, act); err != nil {
			return fmt.Errorf("%s: %w", act.Detail, err)
		}
	}
	return nil
}

func (e *Engine) waitForExpectedWindows(snap LayoutSnapshot, monitors []Monitor, opts ApplyOptions) ([]OpenWindow, map[string]bool, error) {
	windows, err := e.adapter.Windows()
	if err != nil {
		return nil, nil, fmt.Errorf("list windows: %w", err)
	}
	if !opts.WaitForDelayed || allRolesMatched(snap, monitors, windows) {
		return windows, nil, nil
	}

	deadline := opts.WaitDeadline
	if deadline <= 0 {
		deadline = defaultWaitDeadline
	}
	interval := opts.PollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}

	end := time.Now().Add(deadline)
	for time.Now().Before(end) {
		time.Sleep(interval)
		windows, err = e.adapter.Windows()
		if err != nil {
			return nil, nil, fmt.Errorf("poll delayed windows: %w", err)
		}
		if allRolesMatched(snap, monitors, windows) {
			return windows, nil, nil
		}
	}

	matched := matchSnapshot(snap, monitors, windows)
	timedOut := make(map[string]bool)
	for _, r := range snap.Roles {
		if _, ok := matched[r.RoleID]; !ok {
			timedOut[r.RoleID] = true
		}
	}
	return windows, timedOut, nil
}

func captureUndoRecord(workspaceID int, priorMode Mode, windows []OpenWindow, actions []PlannedAction) undoRecord {
	touched := make(map[string]bool, len(actions))
	for _, act := range actions {
		if act.WindowID != "" {
			touched[act.WindowID] = true
		}
	}
	rec := undoRecord{
		SchemaVersion: undoSchemaVersion,
		WorkspaceID:   workspaceID,
		PriorMode:     priorMode,
	}
	type scrollEntry struct {
		idx int
		id  string
	}
	var scrolls []scrollEntry
	for _, w := range windows {
		if w.WorkspaceID != workspaceID && !touched[w.WindowID] {
			continue
		}
		rec.Windows = append(rec.Windows, undoState(w))
		if w.WorkspaceID == workspaceID {
			scrolls = append(scrolls, scrollEntry{idx: w.ScrollIndex, id: w.WindowID})
		}
	}
	sort.SliceStable(scrolls, func(i, j int) bool {
		if scrolls[i].idx != scrolls[j].idx {
			return scrolls[i].idx < scrolls[j].idx
		}
		return scrolls[i].id < scrolls[j].id
	})
	for _, s := range scrolls {
		rec.ScrollOrder = append(rec.ScrollOrder, s.id)
	}
	return rec
}
