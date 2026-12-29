package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
)

// byHand is how far a window may be from where a change left it, as a part of
// the work area, before that counts as moved by hand.
const byHand = 0.02

// ErrUndoNotKept reports that a change was made, but its Undo can't be saved.
var ErrUndoNotKept = errors.New("persist undo state failed")

// UndoPlan says what an Undo would do now, without doing it.
type UndoPlan struct {
	Available   bool
	WorkspaceID int
	Mode        Mode         // The layout that comes back. Empty when it stays.
	PutBack     []OpenWindow // As each window will be, in the order of the record.
	ByHand      []OpenWindow // Moved by hand since the change, so they stay.
	Closed      int          // Gone, or replaced by another window. Never reopened.
	Digest      string       // Changes with the record itself.
}

// keepUndo makes rec the single Undo, in memory and on disk.
func (e *Engine) keepUndo(rec undoRecord) error {
	e.lastUndo = &rec
	if e.undoPath == "" {
		return nil
	}
	if err := saveUndoRecord(e.undoPath, rec); err != nil {
		// The one before is no way back from here any more.
		return fmt.Errorf("%w: %w", ErrUndoNotKept, errors.Join(err, removeUndoRecord(e.undoPath)))
	}
	return nil
}

// noteAfter adds what the change left behind to its Undo.
func (e *Engine) noteAfter(rec undoRecord) error {
	monitors, windows, err := e.inventory()
	if err != nil {
		return fmt.Errorf("read windows after the change: %w", err)
	}
	rec.After = nil
	touched := map[string]bool{}
	spaces := map[int]bool{rec.WorkspaceID: true}
	for _, w := range rec.Windows {
		touched[w.Ref] = true
		spaces[w.WorkspaceID] = true
	}
	for _, w := range windows {
		if touched[w.Ref()] {
			spaces[w.WorkspaceID] = true
		}
	}
	for _, w := range windows {
		if (touched[w.Ref()] || spaces[w.WorkspaceID]) && !slices.ContainsFunc(rec.kept, func(s undoWindowState) bool { return s.Ref == w.Ref() }) {
			rec.After = append(rec.After, undoState(w))
		}
	}
	noteAreas(rec.After, monitors)
	rec.After = append(rec.After, rec.kept...)
	return e.keepUndo(rec)
}

func (e *Engine) inventory() ([]Monitor, []OpenWindow, error) {
	if e.adapter == nil {
		return nil, nil, errors.New("workspace adapter is required")
	}
	monitors, err := e.adapter.Monitors()
	if err != nil {
		return nil, nil, fmt.Errorf("list monitors: %w", err)
	}
	if len(monitors) == 0 {
		return nil, nil, errors.New("no active monitors reported by compositor")
	}
	windows, err := e.adapter.Windows()
	if err != nil {
		return nil, nil, fmt.Errorf("list windows: %w", err)
	}
	return monitors, windows, nil
}

// digest tells two records apart, so that a preview belongs to one of them.
func (r undoRecord) digest() string {
	raw, _ := json.Marshal(r)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// SinceRestore reports what was done by hand since the last change: the
// windows, by their Ref, and whether the workspace has another layout.
func (e *Engine) SinceRestore() (byHand map[string]bool, otherMode bool, err error) {
	byHand = map[string]bool{}
	rec, err := e.undoRecord()
	if err != nil || rec == nil {
		return byHand, false, err
	}
	monitors, windows, err := e.inventory()
	if err != nil {
		return nil, false, err
	}
	for _, s := range rec.movedSince(monitors, windows) {
		byHand[s.Ref] = true
	}
	mode, err := e.adapter.WorkspaceMode(rec.WorkspaceID)
	return byHand, rec.ModeAfter != "" && mode != rec.ModeAfter, err
}

// movedSince returns how the windows were left that were moved by hand since.
func (r undoRecord) movedSince(monitors []Monitor, windows []OpenWindow) []undoWindowState {
	var out []undoWindowState
	for _, left := range r.After {
		for _, now := range windows {
			if now.Ref() == left.Ref && movedByHand(r, left, now, monitors, windows) {
				out = append(out, left)
			}
		}
	}
	return out
}

// with adds the windows that only the later record knows, and keeps in mind
// which ones were moved by hand in between. When the first change has set
// another layout, how a window opened under that one is nothing to go back to.
func (r undoRecord) with(later undoRecord, monitors []Monitor, windows []OpenWindow) undoRecord {
	r.kept = r.movedSince(monitors, windows)
	known := make(map[string]bool, len(r.Windows))
	for _, w := range r.Windows {
		known[w.Ref] = true
	}
	r.After = r.kept
	r.Windows = slices.Clone(r.Windows)
	for _, w := range later.Windows {
		if !known[w.Ref] && (w.WorkspaceID != r.WorkspaceID || later.PriorMode == r.PriorMode) {
			r.Windows = append(r.Windows, w)
		}
	}
	return r
}

func undoState(w OpenWindow) undoWindowState {
	return undoWindowState{
		WindowID: w.WindowID, WorkspaceID: w.WorkspaceID, MonitorID: w.MonitorID, Floating: w.Floating,
		Rect: w.Rect, ScrollIndex: w.ScrollIndex, Ref: w.Ref(), Pinned: w.Pinned,
	}
}

func noteAreas(states []undoWindowState, monitors []Monitor) {
	for i := range states {
		for _, m := range monitors {
			if m.ID == states[i].MonitorID {
				states[i].Area = m.WorkArea
			}
		}
	}
}

func (e *Engine) undoRecord() (*undoRecord, error) {
	if e.lastUndo != nil || e.undoPath == "" {
		return e.lastUndo, nil
	}
	return loadUndoRecord(e.undoPath)
}

// PlanUndo reports what Undo would do with the windows as they are now.
func (e *Engine) PlanUndo() (UndoPlan, error) {
	rec, err := e.undoRecord()
	if err != nil || rec == nil {
		return UndoPlan{}, err
	}
	monitors, windows, err := e.inventory()
	if err != nil {
		return UndoPlan{}, err
	}
	plan := planUndo(*rec, monitors, windows)
	if mode, err := e.adapter.WorkspaceMode(rec.WorkspaceID); err == nil {
		plan.Mode = modeToRestore(*rec, mode)
	}
	return plan, nil
}

// modeToRestore returns the layout an Undo sets, or "" to leave it: when it is
// there already, and when someone has chosen another one since the change.
func modeToRestore(rec undoRecord, now Mode) Mode {
	if now == rec.PriorMode || (rec.ModeAfter != "" && now != rec.ModeAfter) {
		return ""
	}
	return rec.PriorMode
}

func planUndo(rec undoRecord, monitors []Monitor, windows []OpenWindow) UndoPlan {
	plan := UndoPlan{Available: true, WorkspaceID: rec.WorkspaceID, Digest: rec.digest()}
	live := make(map[string]OpenWindow, len(windows))
	for _, w := range windows {
		live[w.WindowID] = w
	}
	after := make(map[string]undoWindowState, len(rec.After))
	for _, s := range rec.After {
		after[s.Ref] = s
	}
	for _, prev := range rec.Windows {
		now, open := live[prev.WindowID]
		if !open || (prev.Ref != "" && now.Ref() != prev.Ref) {
			plan.Closed++
			continue
		}
		if left, known := after[prev.Ref]; known && movedByHand(rec, left, now, monitors, windows) {
			plan.ByHand = append(plan.ByHand, now)
			continue
		}
		back := now
		back.WorkspaceID, back.Floating, back.Pinned = prev.WorkspaceID, prev.Floating, prev.Pinned
		back.MonitorID, back.Rect = placeAgain(prev, monitors)
		plan.PutBack = append(plan.PutBack, back)
	}
	return plan
}

// placeAgain returns where a window goes back to. When its monitor is gone or
// has changed its size, it keeps its place relative to the work area.
func placeAgain(prev undoWindowState, monitors []Monitor) (string, PixelRect) {
	for _, m := range monitors {
		if m.ID == prev.MonitorID && (prev.Area == m.WorkArea || prev.Area == (PixelRect{})) {
			return prev.MonitorID, prev.Rect
		}
	}
	m := monitorOf(OpenWindow{MonitorID: prev.MonitorID}, monitors)
	area := prev.Area
	if area == (PixelRect{}) {
		area = m.WorkArea
	}
	return m.ID, Normalize(prev.Rect, area).ToPixels(m.WorkArea)
}

// movedByHand compares a window with how the change left it. What follows from
// something else, such as a screen that was unplugged or a new window that
// takes its part of the tiles, doesn't count.
func movedByHand(rec undoRecord, left undoWindowState, now OpenWindow, monitors []Monitor, windows []OpenWindow) bool {
	if now.WorkspaceID != left.WorkspaceID && !now.Pinned || now.Floating != left.Floating || now.Pinned != left.Pinned {
		return true
	}
	if left.Area == (PixelRect{}) {
		return false
	}
	if now.MonitorID != left.MonitorID {
		// On another screen, although its own is still there. Tiles go along
		// with their workspace.
		return now.Floating && slices.ContainsFunc(monitors, func(m Monitor) bool { return m.ID == left.MonitorID })
	}
	if !now.Floating {
		// A scrolling workspace moves its tiles by itself, to show the one that
		// has the focus. How another workspace is laid out isn't known here.
		if rec.ModeAfter == ModeScrolling || left.WorkspaceID != rec.WorkspaceID {
			return false
		}
		was, is := map[string]bool{}, map[string]bool{}
		for _, s := range rec.After {
			if s.WorkspaceID == left.WorkspaceID && !s.Floating {
				was[s.Ref] = true
			}
		}
		for _, w := range windows {
			if w.WorkspaceID == left.WorkspaceID && !w.Floating {
				is[w.Ref()] = true
			}
		}
		if len(was) != len(is) {
			return false
		}
		for ref := range is {
			if !was[ref] {
				return false
			}
		}
	}
	a, b := Normalize(left.Rect, left.Area), Normalize(now.Rect, monitorOf(now, monitors).WorkArea)
	return math.Abs(a.X-b.X) > byHand || math.Abs(a.Y-b.Y) > byHand ||
		math.Abs(a.X+a.W-b.X-b.W) > byHand || math.Abs(a.Y+a.H-b.Y-b.H) > byHand
}

// Undo reverts the single last applied layout change. Windows closed since
// then are skipped without reopening, windows moved by hand since then stay
// where they are, and unexpected windows are never closed.
func (e *Engine) Undo() (UndoResult, error) {
	if e.adapter == nil {
		return UndoResult{}, errors.New("workspace adapter is required")
	}
	rec, err := e.undoRecord()
	if err != nil {
		return UndoResult{}, err
	}
	if rec == nil {
		return UndoResult{Undone: false, Reason: "no prior layout change recorded for Undo"}, nil
	}
	monitors, windows, err := e.inventory()
	if err != nil {
		return UndoResult{}, err
	}
	desk, _ := e.adapter.(Desk)

	mode := rec.PriorMode
	now, modeErr := e.adapter.WorkspaceMode(rec.WorkspaceID)
	if desk != nil && modeErr == nil {
		mode = modeToRestore(*rec, now)
	}
	if mode != "" {
		if err := e.adapter.SetWorkspaceMode(rec.WorkspaceID, mode); err != nil {
			return UndoResult{}, e.modeError(rec.WorkspaceID, now, fmt.Errorf("restore prior mode: %w", err))
		}
	}
	// Consume the single Undo record once reversion has begun (one-shot).
	e.lastUndo = nil
	if err := removeUndoRecord(e.undoPath); err != nil {
		return UndoResult{}, err
	}

	plan := planUndo(*rec, monitors, windows)
	res := UndoResult{
		Undone: true, RestoredMode: rec.PriorMode, SkippedClosed: plan.Closed, KeptByHand: len(plan.ByHand),
		Reason: "reverted last workspace layout change",
	}
	var firstErr error
	tiles := map[int][]TileSlot{}
	for _, back := range plan.PutBack {
		if err := e.putBack(desk, back); err != nil {
			res.SkippedClosed++
			if firstErr == nil && desk != nil && !errors.Is(err, ErrWindowNotFound) {
				firstErr = fmt.Errorf("put back %s: %w", back.WindowID, err)
			}
			continue
		}
		res.RestoredWindows++
		if !back.Floating {
			tiles[back.WorkspaceID] = append(tiles[back.WorkspaceID], TileSlot{WindowID: back.WindowID, Rect: back.Rect})
		}
	}
	if rec.PriorMode == ModeScrolling && len(rec.ScrollOrder) > 0 {
		if surviving := survivors(rec.ScrollOrder, plan.PutBack); len(surviving) > 0 {
			_ = e.adapter.SetScrollOrder(rec.WorkspaceID, surviving)
		}
		delete(tiles, rec.WorkspaceID)
	}
	if desk != nil && firstErr == nil {
		for _, slots := range tiles {
			if err := ArrangeTiles(desk, slots); err != nil && firstErr == nil {
				firstErr = fmt.Errorf("put the tiles back: %w", err)
			}
		}
	}
	if firstErr != nil {
		// It stopped halfway, so it can be asked for again.
		again := *rec
		again.After, again.ModeAfter = nil, ""
		for _, s := range rec.After {
			for _, w := range plan.ByHand {
				if w.Ref() == s.Ref {
					again.After = append(again.After, s)
				}
			}
		}
		firstErr = errors.Join(firstErr, e.keepUndo(again))
	}
	return res, firstErr
}

func survivors(order []string, open []OpenWindow) []string {
	still := make(map[string]bool, len(open))
	for _, w := range open {
		still[w.WindowID] = true
	}
	var out []string
	for _, id := range order {
		if still[id] {
			out = append(out, id)
		}
	}
	return out
}

func (e *Engine) putBack(desk Desk, back OpenWindow) error {
	if desk != nil {
		return settle(desk, back)
	}
	if err := e.adapter.MoveWindowToWorkspace(back.WindowID, back.WorkspaceID); err != nil {
		return err
	}
	if back.Floating && back.Rect.W > 0 && back.Rect.H > 0 {
		return e.adapter.PlaceFloating(back.WindowID, back.MonitorID, back.Rect)
	}
	return nil
}
