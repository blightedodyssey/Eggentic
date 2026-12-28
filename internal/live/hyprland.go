package live

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/cmdexec"
	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// Hyprland is the half of a queue.FocusAdapter that finds and focuses windows.
// What runs inside them is the other half: Herdr panes in Adapter, tiles in
// package tiles.
type Hyprland struct {
	runner  Runner
	timeout time.Duration
}

// NewHyprland returns the live compositor. Without a runner it runs hyprctl.
func NewHyprland(runner Runner, timeout time.Duration) *Hyprland {
	if runner == nil {
		runner = ExecRunner{}
	}
	if timeout <= 0 {
		timeout = defaultCommandTimeout
	}
	return &Hyprland{runner: runner, timeout: timeout}
}

func (h *Hyprland) run(name string, args ...string) ([]byte, error) {
	return cmdexec.RunWithTimeout(h.runner, h.timeout, name, args...)
}

type hyprClient struct {
	Address      string `json:"address"`
	Class        string `json:"class"`
	InitialClass string `json:"initialClass"`
	Title        string `json:"title"`
	Workspace    struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"workspace"`
	StableID json.RawMessage `json:"stableId"` // text or a number, and older versions have none
}

func (h *Hyprland) ListWindows() ([]queue.CompositorWindow, error) {
	out, err := h.run("hyprctl", "clients", "-j")
	if err != nil {
		return nil, err
	}
	var clients []hyprClient
	if err := json.Unmarshal(out, &clients); err != nil {
		return nil, fmt.Errorf("parse hyprctl clients: %w", err)
	}
	windows := make([]queue.CompositorWindow, 0, len(clients))
	for _, c := range clients {
		addr := strings.TrimSpace(c.Address)
		if addr == "" {
			continue
		}
		appID := strings.TrimSpace(c.Class)
		if appID == "" {
			appID = strings.TrimSpace(c.InitialClass)
		}
		ws := strings.TrimSpace(c.Workspace.Name)
		if ws == "" && c.Workspace.ID != 0 {
			ws = strconv.Itoa(c.Workspace.ID)
		}
		windows = append(windows, queue.CompositorWindow{
			WindowID:  addr,
			AppID:     appID,
			Title:     c.Title,
			Workspace: ws,
			StableID:  strings.Trim(string(c.StableID), `"`),
		})
	}
	sort.Slice(windows, func(i, j int) bool {
		return windows[i].WindowID < windows[j].WindowID
	})
	return windows, nil
}

func (h *Hyprland) ActiveWindow() (string, error) {
	out, err := h.run("hyprctl", "activewindow", "-j")
	if err != nil {
		return "", err
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("{}")) {
		return "", nil
	}
	var active hyprClient
	if err := json.Unmarshal(trimmed, &active); err != nil {
		return "", fmt.Errorf("parse hyprctl activewindow: %w", err)
	}
	return strings.TrimSpace(active.Address), nil
}

func (h *Hyprland) FocusWindow(windowID string) error {
	windowID = strings.TrimSpace(windowID)
	if !cmdexec.IsHyprAddress(windowID) {
		return fmt.Errorf("refusing invalid compositor window address %q", windowID)
	}
	// Hyprland 0.57+ uses Lua dispatchers (`hl.dsp.focus`); fall back to legacy
	// `focuswindow` syntax for older Hyprland builds. Strict hex validation above
	// prevents any Lua or dispatcher injection.
	luaExpr := fmt.Sprintf(`hl.dsp.focus({ window = "address:%s" })`, windowID)
	out, err := h.run("hyprctl", "dispatch", luaExpr)
	if err == nil && isHyprOK(out) {
		return nil
	}
	legacyOut, legacyErr := h.run("hyprctl", "dispatch", "focuswindow", "address:"+windowID)
	if legacyErr == nil && isHyprOK(legacyOut) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("hyprctl focus failed (lua: %w; legacy: %v)", err, legacyErr)
	}
	return fmt.Errorf("hyprctl focus rejected target: %s", strings.TrimSpace(string(out)))
}

func isHyprOK(out []byte) bool {
	resp := strings.TrimSpace(string(out))
	return resp == "" || strings.EqualFold(resp, "ok")
}
