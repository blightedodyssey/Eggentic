package workspace

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/cmdexec"
)

// Runner abstracts external command execution for deterministic unit tests.
type Runner = cmdexec.Runner

// ExecRunner invokes local binaries directly without shell interpolation.
type ExecRunner = cmdexec.ExecRunner

// LiveAdapter implements workspace.Adapter against Hyprland 0.57+ and Omarchy's
// workspace mode helpers. It exposes zero methods to close windows or run apps.
type LiveAdapter struct {
	runner  Runner
	timeout time.Duration
}

// NewLiveAdapter constructs an opt-in live Hyprland + Omarchy workspace adapter.
func NewLiveAdapter(runner Runner) *LiveAdapter {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &LiveAdapter{
		runner:  runner,
		timeout: 5 * time.Second,
	}
}

type hyprMonitorWire struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	X        int     `json:"x"`
	Y        int     `json:"y"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Scale    float64 `json:"scale"`
	Focused  bool    `json:"focused"`
	Reserved [4]int  `json:"reserved"` // left, top, right, bottom
	// Odd values are turned by 90 or 270 degrees.
	Transform         int      `json:"transform"`
	SolitaryBlockedBy []string `json:"solitaryBlockedBy"`
	ActiveWorkspace   struct {
		ID int `json:"id"`
	} `json:"activeWorkspace"`
	SpecialWorkspace struct {
		Name string `json:"name"` // Empty when none is open.
	} `json:"specialWorkspace"`
}

type hyprClientWire struct {
	Address      string `json:"address"`
	Class        string `json:"class"`
	InitialClass string `json:"initialClass"`
	Floating     bool   `json:"floating"`
	Monitor      int    `json:"monitor"`
	At           [2]int `json:"at"`
	Size         [2]int `json:"size"`
	Workspace    struct {
		ID int `json:"id"`
	} `json:"workspace"`
	Title          string   `json:"title"`
	PID            int      `json:"pid"`
	Pinned         bool     `json:"pinned"`
	Fullscreen     int      `json:"fullscreen"`
	Grouped        []string `json:"grouped"`
	Hidden         bool     `json:"hidden"`
	StableID       string   `json:"stableId"`
	FocusHistoryID *int     `json:"focusHistoryID"`
}

func (l *LiveAdapter) rawMonitors() ([]hyprMonitorWire, error) {
	out, err := l.run("hyprctl", "monitors", "-j")
	if err != nil {
		return nil, err
	}
	var raw []hyprMonitorWire
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse hyprctl monitors: %w", err)
	}
	return raw, nil
}

func (l *LiveAdapter) Monitors() ([]Monitor, error) {
	raw, err := l.rawMonitors()
	if err != nil {
		return nil, err
	}
	monitors := make([]Monitor, 0, len(raw))
	for i, m := range raw {
		scale := m.Scale
		if scale <= 0 {
			scale = 1.0
		}
		logicalW := int(math.Round(float64(m.Width) / scale))
		logicalH := int(math.Round(float64(m.Height) / scale))
		if m.Transform%2 == 1 {
			logicalW, logicalH = logicalH, logicalW
		}
		workW := logicalW - m.Reserved[0] - m.Reserved[2]
		workH := logicalH - m.Reserved[1] - m.Reserved[3]
		if workW < 1 {
			workW = logicalW
		}
		if workH < 1 {
			workH = logicalH
		}
		primary := strings.HasPrefix(strings.ToLower(m.Name), "edp") || (i == 0 && m.Focused)
		monitors = append(monitors, Monitor{
			ID:   m.Name,
			Name: m.Name,
			WorkArea: PixelRect{
				X: m.X + m.Reserved[0],
				Y: m.Y + m.Reserved[1],
				W: workW,
				H: workH,
			},
			Primary: primary,
			Scale:   scale,
		})
	}
	return monitors, nil
}

func (l *LiveAdapter) Windows() ([]OpenWindow, error) {
	rawMons, _ := l.rawMonitors()
	monNameByID := make(map[int]string, len(rawMons))
	for _, m := range rawMons {
		monNameByID[m.ID] = m.Name
	}

	out, err := l.run("hyprctl", "clients", "-j")
	if err != nil {
		return nil, err
	}
	var raw []hyprClientWire
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse hyprctl clients: %w", err)
	}
	windows := make([]OpenWindow, 0, len(raw))
	for _, c := range raw {
		addr := strings.TrimSpace(c.Address)
		if addr == "" {
			continue
		}
		appID := strings.TrimSpace(c.Class)
		if appID == "" {
			appID = strings.TrimSpace(c.InitialClass)
		}
		monID := monNameByID[c.Monitor]
		if monID == "" {
			monID = strconv.Itoa(c.Monitor)
		}
		windows = append(windows, OpenWindow{
			WindowID:    addr,
			AppID:       appID,
			WorkspaceID: c.Workspace.ID,
			MonitorID:   monID,
			Floating:    c.Floating,
			Rect: PixelRect{
				X: c.At[0],
				Y: c.At[1],
				W: c.Size[0],
				H: c.Size[1],
			},
			StableID:   c.StableID,
			PID:        c.PID,
			Title:      c.Title,
			Pinned:     c.Pinned,
			Fullscreen: c.Fullscreen != 0,
			Grouped:    len(c.Grouped) > 1,
			Hidden:     c.Hidden,
			Focused:    c.FocusHistoryID != nil && *c.FocusHistoryID == 0,
		})
	}
	sort.Slice(windows, func(i, j int) bool {
		return windows[i].WindowID < windows[j].WindowID
	})
	return windows, nil
}

func (l *LiveAdapter) WorkspaceMode(workspaceID int) (Mode, error) {
	if workspaceID < 1 {
		return "", fmt.Errorf("invalid workspace id %d", workspaceID)
	}
	out, err := l.run("omarchy-hyprland-workspace-layout-current", strconv.Itoa(workspaceID))
	if err != nil {
		return ModeTiling, err
	}
	return ParseMode(string(out))
}

func (l *LiveAdapter) SetWorkspaceMode(workspaceID int, mode Mode) error {
	if workspaceID < 1 {
		return fmt.Errorf("invalid workspace id %d (must be >= 1)", workspaceID)
	}
	layout := mode.OmarchyLayout()
	if layout == "" {
		return fmt.Errorf("unsupported workspace mode %q", mode)
	}
	// Version-matched Omarchy 4.0 Lua workspace helper (identical to
	// omarchy-hyprland-workspace-layout-toggle).
	expr := fmt.Sprintf(`o.workspace_mode({ workspace = "%d", mode = "%s" })`, workspaceID, layout)
	if _, err := l.run("hyprctl", "eval", expr); err != nil {
		return err
	}
	// Best-effort Omarchy shell bar/dock refresh (matches omarchy-hyprland-workspace-layout-toggle).
	_, _ = l.run("omarchy-shell", "-q", "omarchy.workspaces", "refresh")
	_, _ = l.run("omarchy-shell", "-q", "omarchy.dock", "refresh")
	return nil
}

func (l *LiveAdapter) MoveWindowToWorkspace(windowID string, workspaceID int) error {
	if !cmdexec.IsHyprAddress(windowID) {
		return fmt.Errorf("invalid compositor window address %q", windowID)
	}
	if workspaceID < 1 {
		return fmt.Errorf("invalid workspace id %d", workspaceID)
	}
	// Verified Hyprland 0.57+ Lua dispatcher (used by Omarchy dock/monitor-workspaces).
	lua := fmt.Sprintf(`hl.dsp.window.move({ workspace = "%d", follow = false, window = "address:%s" })`, workspaceID, windowID)
	if _, err := l.run("hyprctl", "dispatch", lua); err == nil {
		return nil
	}
	_, err := l.run("hyprctl", "dispatch", "movetoworkspacesilent", fmt.Sprintf("%d,address:%s", workspaceID, windowID))
	return err
}

func (l *LiveAdapter) PlaceFloating(windowID string, _ string, rect PixelRect) error {
	if !cmdexec.IsHyprAddress(windowID) {
		return fmt.Errorf("invalid compositor window address %q", windowID)
	}
	if rect.W < 1 || rect.H < 1 {
		return fmt.Errorf("invalid floating rect %+v", rect)
	}
	floatLua := fmt.Sprintf(`hl.dsp.window.float({ action = "on", window = "address:%s" })`, windowID)
	if _, err := l.run("hyprctl", "dispatch", floatLua); err != nil {
		if _, legErr := l.run("hyprctl", "dispatch", "setfloating", "address:"+windowID); legErr != nil {
			return fmt.Errorf("float window: %w", err)
		}
	}
	resizeLua := fmt.Sprintf(`hl.dsp.window.resize({ x = %d, y = %d, relative = false, window = "address:%s" })`, rect.W, rect.H, windowID)
	if _, err := l.run("hyprctl", "dispatch", resizeLua); err != nil {
		if _, legErr := l.run("hyprctl", "dispatch", "resizewindowpixel", fmt.Sprintf("exact %d %d,address:%s", rect.W, rect.H, windowID)); legErr != nil {
			return fmt.Errorf("resize floating window: %w", err)
		}
	}
	moveLua := fmt.Sprintf(`hl.dsp.window.move({ x = %d, y = %d, relative = false, window = "address:%s" })`, rect.X, rect.Y, windowID)
	if _, err := l.run("hyprctl", "dispatch", moveLua); err != nil {
		if _, legErr := l.run("hyprctl", "dispatch", "movewindowpixel", fmt.Sprintf("exact %d %d,address:%s", rect.X, rect.Y, windowID)); legErr != nil {
			return fmt.Errorf("move floating window: %w", err)
		}
	}
	return nil
}

func (l *LiveAdapter) SetTileRatio(windowID string, ratio float64) error {
	if !cmdexec.IsHyprAddress(windowID) {
		return fmt.Errorf("invalid compositor window address %q", windowID)
	}
	clamped := clampFloat(ratio, 0.15, 0.85)
	// Focus target window first so splitratio applies to windowID rather than an arbitrary active window.
	focusLua := fmt.Sprintf(`hl.dsp.focus({ window = "address:%s" })`, windowID)
	if _, err := l.run("hyprctl", "dispatch", focusLua); err != nil {
		if _, legErr := l.run("hyprctl", "dispatch", "focuswindow", "address:"+windowID); legErr != nil {
			return fmt.Errorf("focus window for tile ratio: %w", err)
		}
	}
	// Hyprland 0.57+ Lua layout dispatcher with legacy splitratio fallback.
	ratioLua := fmt.Sprintf(`hl.dsp.layout("splitratio exact %.2f")`, clamped)
	if _, err := l.run("hyprctl", "dispatch", ratioLua); err == nil {
		return nil
	}
	_, err := l.run("hyprctl", "dispatch", "splitratio", fmt.Sprintf("exact %.2f", clamped))
	return err
}

func (l *LiveAdapter) SetScrollOrder(_ int, orderedWindowIDs []string) error {
	for _, id := range orderedWindowIDs {
		if !cmdexec.IsHyprAddress(id) {
			return fmt.Errorf("invalid compositor window address %q", id)
		}
	}
	// Scrolling layout order is best-effort via deterministic focus pass;
	// zero windows are closed or relaunched.
	for _, id := range orderedWindowIDs {
		lua := fmt.Sprintf(`hl.dsp.focus({ window = "address:%s" })`, id)
		if _, err := l.run("hyprctl", "dispatch", lua); err != nil {
			_, _ = l.run("hyprctl", "dispatch", "focuswindow", "address:"+id)
		}
	}
	return nil
}

func (l *LiveAdapter) run(name string, args ...string) ([]byte, error) {
	return cmdexec.RunWithTimeout(l.runner, l.timeout, name, args...)
}
