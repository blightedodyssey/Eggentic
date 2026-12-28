package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/cmdexec"
)

// Space is one numbered workspace as the compositor has it now.
type Space struct {
	ID        int
	MonitorID string
	Shown     bool // On its monitor right now.
	Focused   bool // And that monitor has the focus.
}

// LiveDesk is LiveAdapter plus arranging by hand, for Hyprland 0.57 with a Lua
// config, as Omarchy 4 has it. Dispatchers are checked against the source of
// Hyprland v0.57.2.
type LiveDesk struct {
	*LiveAdapter
	omarchyState string // Omarchy's own state folder. Empty: keep no mode there.
}

// NewLiveDesk builds the desk of the running session. omarchyState is the
// folder that Omarchy keeps its state in, see DefaultOmarchyState.
func NewLiveDesk(runner Runner, omarchyState string) *LiveDesk {
	return &LiveDesk{LiveAdapter: NewLiveAdapter(runner), omarchyState: omarchyState}
}

// DefaultOmarchyState returns $XDG_STATE_HOME/omarchy, or "" where there is none.
func DefaultOmarchyState() string {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "omarchy")
}

// Locked reports whether the session is locked. Not knowing is an error, and
// callers have to treat it like a locked session.
func (l *LiveDesk) Locked() (bool, error) {
	out, err := l.run("hyprctl", "-j", "locked")
	if err != nil {
		return true, err
	}
	var state struct {
		Locked *bool `json:"locked"`
	}
	if err := json.Unmarshal(out, &state); err != nil || state.Locked == nil {
		return true, errors.New("hyprctl does not say whether the session is locked")
	}
	if *state.Locked {
		return true, nil
	}
	// Omarchy goes by this one, which outlives a lock screen that crashed.
	monitors, err := l.rawMonitors()
	if err != nil {
		return true, err
	}
	for _, m := range monitors {
		if slices.Contains(m.SolitaryBlockedBy, "LOCK") {
			return true, nil
		}
	}
	return false, nil
}

// PanelOpen reports whether process pid has an open Omarchy panel on screen.
func (l *LiveDesk) PanelOpen(pid int) (bool, error) {
	out, err := l.run("hyprctl", "-j", "layers")
	if err != nil {
		return false, err
	}
	var monitors map[string]struct {
		Levels map[string][]struct {
			Namespace string  `json:"namespace"`
			PID       int     `json:"pid"`
			Alpha     float64 `json:"alpha"`
		} `json:"levels"`
	}
	if err := json.Unmarshal(out, &monitors); err != nil {
		return false, fmt.Errorf("parse hyprctl layers: %w", err)
	}
	for _, m := range monitors {
		for _, level := range m.Levels {
			for _, s := range level {
				if s.PID == pid && s.Namespace == "omarchy-keyboard-panel" && s.Alpha > 0 {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// Spaces lists the numbered workspaces that exist, in order.
func (l *LiveDesk) Spaces() ([]Space, error) {
	out, err := l.run("hyprctl", "-j", "workspaces")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID      int    `json:"id"`
		Monitor string `json:"monitor"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse hyprctl workspaces: %w", err)
	}
	monitors, err := l.rawMonitors()
	if err != nil {
		return nil, err
	}
	var spaces []Space
	for _, w := range raw {
		if w.ID < 1 {
			continue // The scratchpad, minimized windows, and named ones.
		}
		s := Space{ID: w.ID, MonitorID: w.Monitor}
		for _, m := range monitors {
			if m.ActiveWorkspace.ID == w.ID {
				s.Shown, s.Focused = true, m.Focused
			}
		}
		spaces = append(spaces, s)
	}
	slices.SortFunc(spaces, func(a, b Space) int { return a.ID - b.ID })
	return spaces, nil
}

// errAnswer is a command that Hyprland understood and didn't carry out.
var errAnswer = errors.New("hyprctl dispatch said no")

// dispatch runs one Lua dispatcher. Hyprland answers "ok", or a line that can
// start with "warning:" and still ends with success, so only "ok" counts.
func (l *LiveDesk) dispatch(format string, args ...any) error {
	lua := fmt.Sprintf(format, args...)
	out, err := l.run("hyprctl", "dispatch", lua)
	if err != nil {
		return err
	}
	if answer := strings.TrimSpace(string(out)); answer != "ok" {
		return fmt.Errorf("%w to %s: %s", errAnswer, lua, answer)
	}
	return nil
}

func checkAddress(ids ...string) error {
	for _, id := range ids {
		if !cmdexec.IsHyprAddress(id) {
			return fmt.Errorf("invalid compositor window address %q", id)
		}
	}
	return nil
}

func (l *LiveDesk) TileWindow(windowID string) error {
	if err := checkAddress(windowID); err != nil {
		return err
	}
	return l.dispatch(`hl.dsp.window.float({ action = "off", window = "address:%s" })`, windowID)
}

func (l *LiveDesk) FloatTile(windowID string) error {
	if err := checkAddress(windowID); err != nil {
		return err
	}
	return l.dispatch(`hl.dsp.window.float({ action = "on", window = "address:%s" })`, windowID)
}

// CanSplit: Hyprland sends a layout message to the workspace that has the
// focus, and focusing a window elsewhere would switch the screen to it. An open
// scratchpad would get the message instead.
func (l *LiveDesk) CanSplit(workspaceID int) (bool, error) {
	monitors, err := l.rawMonitors()
	if err != nil {
		return false, err
	}
	for _, m := range monitors {
		if m.SpecialWorkspace.Name != "" {
			return false, nil
		}
	}
	if here, err := l.OnScreen(workspaceID); err != nil || !here {
		return false, err
	}
	mode, err := l.WorkspaceMode(workspaceID)
	return mode == ModeTiling, err
}

func (l *LiveDesk) OnScreen(workspaceID int) (bool, error) {
	spaces, err := l.Spaces()
	return slices.ContainsFunc(spaces, func(s Space) bool { return s.ID == workspaceID && s.Focused }), err
}

// Preselect goes by dwindle:use_active_for_splits, which is on by default: a
// new tile gets its place from the tile that has the focus.
func (l *LiveDesk) Preselect(down bool) error {
	where := "r"
	if down {
		where = "d"
	}
	return l.dispatch(`hl.dsp.layout("preselect %s")`, where)
}

func (l *LiveDesk) SizeFloating(windowID string, rect PixelRect) error {
	if err := checkAddress(windowID); err != nil {
		return err
	}
	return l.dispatch(`hl.dsp.window.resize({ x = %d, y = %d, relative = false, window = "address:%s" })`, rect.W, rect.H, windowID)
}

func (l *LiveDesk) PutFloating(windowID string, rect PixelRect) error {
	if err := checkAddress(windowID); err != nil {
		return err
	}
	return l.dispatch(`hl.dsp.window.move({ x = %d, y = %d, relative = false, window = "address:%s" })`, rect.X, rect.Y, windowID)
}

// PlaceFloating, MoveWindowToWorkspace and SetScrollOrder are those of
// LiveAdapter without the older commands, which Hyprland 0.57 doesn't know.
func (l *LiveDesk) PlaceFloating(windowID, _ string, rect PixelRect) error {
	return placeFloating(l, windowID, rect)
}

func (l *LiveDesk) MoveWindowToWorkspace(windowID string, workspaceID int) error {
	if err := checkAddress(windowID); err != nil {
		return err
	}
	if workspaceID < 1 {
		return fmt.Errorf("invalid workspace id %d", workspaceID)
	}
	return l.dispatch(`hl.dsp.window.move({ workspace = "%d", follow = false, window = "address:%s" })`, workspaceID, windowID)
}

func (l *LiveDesk) SetScrollOrder(workspaceID int, orderedWindowIDs []string) error {
	return focusInOrder(l, workspaceID, orderedWindowIDs)
}

// focusInOrder is all the order a scrolling workspace gets, as before. It
// leaves one alone that isn't on the screen, or the screen would go there.
func focusInOrder(d Desk, workspaceID int, ids []string) error {
	if here, err := d.OnScreen(workspaceID); err != nil || !here {
		return err
	}
	if err := checkAddress(ids...); err != nil {
		return err
	}
	for _, id := range ids {
		if err := d.Focus(id); err != nil && !errors.Is(err, errAnswer) {
			return err
		}
	}
	return nil
}

func (l *LiveDesk) Focus(windowID string) error {
	if err := checkAddress(windowID); err != nil {
		return err
	}
	return l.dispatch(`hl.dsp.focus({ window = "address:%s" })`, windowID)
}

func (l *LiveDesk) SwapTiles(windowID, otherID string) error {
	if err := checkAddress(windowID, otherID); err != nil {
		return err
	}
	return l.dispatch(`hl.dsp.window.swap({ target = "address:%s", window = "address:%s" })`, otherID, windowID)
}

func (l *LiveDesk) ResizeTile(windowID string, dx, dy int) error {
	if err := checkAddress(windowID); err != nil {
		return err
	}
	return l.dispatch(`hl.dsp.window.resize({ x = %d, y = %d, relative = true, window = "address:%s" })`, dx, dy, windowID)
}

func (l *LiveDesk) SetPinned(windowID string, pinned bool) error {
	if err := checkAddress(windowID); err != nil {
		return err
	}
	action := "off"
	if pinned {
		action = "on"
	}
	return l.dispatch(`hl.dsp.window.pin({ action = "%s", window = "address:%s" })`, action, windowID)
}

// SetTileRatio gives a tile its share of the work area, along the way it is
// split. It doesn't focus the window, unlike the dispatcher for split ratios.
func (l *LiveDesk) SetTileRatio(windowID string, ratio float64) error {
	return setTileRatio(l, windowID, ratio)
}

func setTileRatio(d Desk, windowID string, ratio float64) error {
	monitors, err := d.Monitors()
	if err != nil {
		return err
	}
	windows, err := d.Windows()
	if err != nil {
		return err
	}
	w, ok := findWindow(windows, windowID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrWindowNotFound, windowID)
	}
	area := monitorOf(w, monitors).WorkArea
	ratio = clampFloat(ratio, 0.15, 0.85)
	want := w.Rect
	if size := int(ratio * float64(area.W)); w.Rect.W < area.W*9/10 {
		if w.Rect.X-area.X > area.W/10 { // Not at the left, so its right edge stays.
			want.X = w.Rect.X + w.Rect.W - size
		}
		want.W = size
	} else if size := int(ratio * float64(area.H)); w.Rect.H < area.H*9/10 {
		if w.Rect.Y-area.Y > area.H/10 {
			want.Y = w.Rect.Y + w.Rect.H - size
		}
		want.H = size
	}
	_, err = nudge(d, TileSlot{WindowID: windowID, Rect: want})
	return err
}

// SetWorkspaceMode sets the layout and has Omarchy remember it, in the way of
// omarchy-hyprland-workspace-layout-toggle. Without that, Omarchy goes on
// reporting the old layout and brings it back when Hyprland reads its
// config again, for example when a screen is plugged in.
func (l *LiveDesk) SetWorkspaceMode(workspaceID int, mode Mode) error {
	if err := l.LiveAdapter.SetWorkspaceMode(workspaceID, mode); err != nil {
		return err
	}
	if l.omarchyState == "" {
		return nil
	}
	if _, err := os.Stat(l.omarchyState); err != nil {
		return nil // No Omarchy here.
	}
	return l.rememberMode(workspaceID, mode.OmarchyLayout())
}

func (l *LiveDesk) rememberMode(workspaceID int, layout string) error {
	dir := filepath.Join(l.omarchyState, "workspace-layouts")
	name := strconv.Itoa(workspaceID) + ".lua"
	// A theme with a layout of its own gives the person's layouts back from here.
	own := filepath.Join(l.omarchyState, "theme-layout", "own")
	if usual, err := l.run("omarchy-hyprland-workspace-layout-default"); err == nil && strings.TrimSpace(string(usual)) == layout {
		// Back to following the default, so that a later change of it counts.
		for _, d := range []string{dir, own} {
			if err := os.Remove(filepath.Join(d, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remember the layout: %w", err)
			}
		}
		return nil
	}
	line := fmt.Sprintf("o.workspace_mode({ workspace = \"%d\", mode = \"%s\" })\n", workspaceID, layout)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("remember the layout: %w", err)
	}
	if err := replaceFile(filepath.Join(dir, name), []byte(line), 0o644); err != nil {
		return fmt.Errorf("remember the layout: %w", err)
	}
	if _, err := os.Stat(own); err == nil {
		_ = replaceFile(filepath.Join(own, name), []byte(line), 0o644)
	}
	return nil
}

// replaceFile swaps in the new content at once, so nobody reads half of it.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".borderline-*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Chmod(mode), tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
