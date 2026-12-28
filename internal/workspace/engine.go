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
}

type undoWindowState struct {
	WindowID    string    `json:"window_id"`
	WorkspaceID int       `json:"workspace_id"`
	MonitorID   string    `json:"monitor_id"`
	Floating    bool      `json:"floating"`
	Rect        PixelRect `json:"rect"`
	ScrollIndex int       `json:"scroll_index,omitempty"`
}

type undoRecord struct {
	SchemaVersion int               `json:"schema_version"`
	WorkspaceID   int               `json:"workspace_id"`
	PriorMode     Mode              `json:"prior_mode"`
	Windows       []undoWindowState `json:"windows"`
	ScrollOrder   []string          `json:"scroll_order,omitempty"`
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

	windows, timedOutRoles, err := e.waitForExpectedWindows(snap, opts)
	if err != nil {
		return RestoreResult{}, err
	}

	priorMode, err := e.adapter.WorkspaceMode(snap.WorkspaceID)
	if err != nil {
		priorMode = ModeTiling
	}

	plan := buildPlan(snap, monitors, windows, timedOutRoles)

	// Record single Undo snapshot BEFORE mutating any workspace state,
	// scoped strictly to windows on snap.WorkspaceID or touched by plan.Actions.
	rec := captureUndoRecord(snap.WorkspaceID, priorMode, windows, plan.Actions)

	if err := e.adapter.SetWorkspaceMode(snap.WorkspaceID, snap.Mode); err != nil {
		return RestoreResult{Plan: plan}, fmt.Errorf("set workspace mode: %w", err)
	}

	var warnings []string
	for _, act := range plan.Actions {
		switch act.Kind {
		case ActionReuse:
			if act.WindowID != "" {
				if err := e.adapter.MoveWindowToWorkspace(act.WindowID, snap.WorkspaceID); err != nil {
					return RestoreResult{Plan: plan, Warnings: warnings}, fmt.Errorf("move window %s: %w", act.WindowID, err)
				}
			}
		case ActionPlaceFloat:
			if act.WindowID != "" && act.TargetRect != nil {
				if err := e.adapter.PlaceFloating(act.WindowID, act.MonitorID, *act.TargetRect); err != nil {
					return RestoreResult{Plan: plan, Warnings: warnings}, fmt.Errorf("place floating %s: %w", act.WindowID, err)
				}
			}
		case ActionResizeTile:
			if act.WindowID != "" && act.TileRatio > 0 {
				if err := e.adapter.SetTileRatio(act.WindowID, act.TileRatio); err != nil {
					// Tiling split ratios are best-effort; record warning instead of failing restore.
					warnings = append(warnings, fmt.Sprintf("best-effort tile ratio skipped for %s: %v", act.WindowID, err))
				}
			}
		case ActionOrderScroll:
			if len(act.ScrollOrder) > 0 {
				if err := e.adapter.SetScrollOrder(snap.WorkspaceID, act.ScrollOrder); err != nil {
					return RestoreResult{Plan: plan, Warnings: warnings}, fmt.Errorf("set scroll order: %w", err)
				}
			}
		}
	}

	// Store single Undo record (replaces any prior Undo per Restore Rules).
	e.lastUndo = &rec
	undoAvailable := true
	if e.undoPath != "" {
		if err := saveUndoRecord(e.undoPath, rec); err != nil {
			warnings = append(warnings, fmt.Sprintf("persist undo state failed: %v", err))
			undoAvailable = false
		}
	}

	return RestoreResult{
		DryRun:        false,
		Applied:       true,
		UndoAvailable: undoAvailable,
		Plan:          plan,
		Warnings:      warnings,
		SideEffects:   SideEffectCounts{},
	}, nil
}

// Undo reverts the single last applied layout change. Windows closed since
// Apply are skipped without reopening; unexpected windows are never closed.
func (e *Engine) Undo() (UndoResult, error) {
	if e.adapter == nil {
		return UndoResult{}, errors.New("workspace adapter is required")
	}
	rec := e.lastUndo
	if rec == nil && e.undoPath != "" {
		loaded, err := loadUndoRecord(e.undoPath)
		if err != nil {
			return UndoResult{}, err
		}
		rec = loaded
	}
	if rec == nil {
		return UndoResult{
			Undone: false,
			Reason: "no prior layout change recorded for Undo",
		}, nil
	}

	liveWindows, err := e.adapter.Windows()
	if err != nil {
		return UndoResult{}, fmt.Errorf("list windows for undo: %w", err)
	}
	liveSet := make(map[string]bool, len(liveWindows))
	for _, w := range liveWindows {
		liveSet[w.WindowID] = true
	}

	if err := e.adapter.SetWorkspaceMode(rec.WorkspaceID, rec.PriorMode); err != nil {
		return UndoResult{}, fmt.Errorf("restore prior mode: %w", err)
	}

	// Consume the single Undo record once reversion has begun (one-shot).
	e.lastUndo = nil
	if err := removeUndoRecord(e.undoPath); err != nil {
		return UndoResult{}, err
	}

	restored := 0
	skipped := 0
	for _, prev := range rec.Windows {
		if !liveSet[prev.WindowID] {
			skipped++
			continue
		}
		if err := e.adapter.MoveWindowToWorkspace(prev.WindowID, prev.WorkspaceID); err != nil {
			skipped++
			continue
		}
		if prev.Floating && prev.Rect.W > 0 && prev.Rect.H > 0 {
			if err := e.adapter.PlaceFloating(prev.WindowID, prev.MonitorID, prev.Rect); err != nil {
				skipped++
				continue
			}
		}
		restored++
	}
	if rec.PriorMode == ModeScrolling && len(rec.ScrollOrder) > 0 {
		var surviving []string
		for _, id := range rec.ScrollOrder {
			if liveSet[id] {
				surviving = append(surviving, id)
			}
		}
		if len(surviving) > 0 {
			_ = e.adapter.SetScrollOrder(rec.WorkspaceID, surviving)
		}
	}

	return UndoResult{
		Undone:          true,
		RestoredMode:    rec.PriorMode,
		RestoredWindows: restored,
		SkippedClosed:   skipped,
		Reason:          "reverted last workspace layout change",
		SideEffects:     SideEffectCounts{},
	}, nil
}

func (e *Engine) waitForExpectedWindows(snap LayoutSnapshot, opts ApplyOptions) ([]OpenWindow, map[string]bool, error) {
	windows, err := e.adapter.Windows()
	if err != nil {
		return nil, nil, fmt.Errorf("list windows: %w", err)
	}
	if !opts.WaitForDelayed || allRolesMatched(snap.Roles, windows) {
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
		if allRolesMatched(snap.Roles, windows) {
			return windows, nil, nil
		}
	}

	matched := matchRoles(snap.Roles, windows)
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
		rec.Windows = append(rec.Windows, undoWindowState{
			WindowID:    w.WindowID,
			WorkspaceID: w.WorkspaceID,
			MonitorID:   w.MonitorID,
			Floating:    w.Floating,
			Rect:        w.Rect,
			ScrollIndex: w.ScrollIndex,
		})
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
