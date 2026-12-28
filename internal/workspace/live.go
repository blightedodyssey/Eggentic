package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var hyprHexPattern = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)

// Runner abstracts external command execution for deterministic unit tests.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// ExecRunner invokes local binaries directly without shell interpolation.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return stdout.Bytes(), fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, msg)
		}
		return stdout.Bytes(), fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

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
}

func (l *LiveAdapter) Monitors() ([]Monitor, error) {
	out, err := l.run("hyprctl", "monitors", "-j")
	if err != nil {
		return nil, err
	}
	var raw []hyprMonitorWire
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse hyprctl monitors: %w", err)
	}
	monitors := make([]Monitor, 0, len(raw))
	for i, m := range raw {
		scale := m.Scale
		if scale <= 0 {
			scale = 1.0
		}
		logicalW := int(math.Round(float64(m.Width) / scale))
		logicalH := int(math.Round(float64(m.Height) / scale))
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
	monitors, _ := l.Monitors()
	monNameByIdx := make(map[int]string, len(monitors))
	for i, m := range monitors {
		monNameByIdx[i] = m.ID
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
		monID := monNameByIdx[c.Monitor]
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
	_, err := l.run("hyprctl", "eval", expr)
	return err
}

func (l *LiveAdapter) MoveWindowToWorkspace(windowID string, workspaceID int) error {
	if !hyprHexPattern.MatchString(windowID) {
		return fmt.Errorf("invalid compositor window address %q", windowID)
	}
	if workspaceID < 1 {
		return fmt.Errorf("invalid workspace id %d", workspaceID)
	}
	lua := fmt.Sprintf(`hl.dsp.window.move_to_workspace_silent({ workspace = "%d", window = "address:%s" })`, workspaceID, windowID)
	if _, err := l.run("hyprctl", "dispatch", lua); err == nil {
		return nil
	}
	_, err := l.run("hyprctl", "dispatch", "movetoworkspacesilent", fmt.Sprintf("%d,address:%s", workspaceID, windowID))
	return err
}

func (l *LiveAdapter) PlaceFloating(windowID string, _ string, rect PixelRect) error {
	if !hyprHexPattern.MatchString(windowID) {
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
	if !hyprHexPattern.MatchString(windowID) {
		return fmt.Errorf("invalid compositor window address %q", windowID)
	}
	clamped := clampFloat(ratio, 0.15, 0.85)
	// Best-effort split ratio; never fails the whole restore if compositor ignores it.
	_, err := l.run("hyprctl", "dispatch", "splitratio", fmt.Sprintf("exact %.2f", clamped))
	return err
}

func (l *LiveAdapter) SetScrollOrder(_ int, orderedWindowIDs []string) error {
	for _, id := range orderedWindowIDs {
		if !hyprHexPattern.MatchString(id) {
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
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()
	return l.runner.Run(ctx, name, args...)
}
