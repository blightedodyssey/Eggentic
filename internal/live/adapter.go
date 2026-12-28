package live

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/cmdexec"
	"github.com/blightedodyssey/Eggentic/internal/queue"
)

const defaultCommandTimeout = cmdexec.DefaultTimeout

var (
	paneIDPattern  = regexp.MustCompile(`^w[0-9]+:p[0-9]+$`)
	sessionPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// Runner abstracts external command execution for deterministic unit tests.
type Runner = cmdexec.Runner

// ExecRunner executes real local binaries with no shell interpolation.
type ExecRunner = cmdexec.ExecRunner

// Config configures the opt-in live Hyprland + Herdr FocusAdapter.
type Config struct {
	Session   string
	AppID     string
	MachineID string
	Timeout   time.Duration
	Runner    Runner
}

// Adapter implements queue.FocusAdapter against live Hyprland (hyprctl) and
// Herdr (herdr CLI) sessions. It intentionally contains zero code paths to
// launch processes, approve prompts, or submit terminal input.
type Adapter struct {
	cfg Config
}

// NewAdapter validates configuration and returns a live FocusAdapter.
// A deterministic non-empty AppID is required so terminal pairing never falls
// back to window titles alone.
func NewAdapter(cfg Config) (*Adapter, error) {
	cfg.AppID = strings.TrimSpace(cfg.AppID)
	if cfg.AppID == "" {
		return nil, errors.New("live focus adapter requires a deterministic non-empty --app-id")
	}
	cfg.Session = strings.TrimSpace(cfg.Session)
	if cfg.Session != "" && !sessionPattern.MatchString(cfg.Session) {
		return nil, fmt.Errorf("invalid herdr session name %q", cfg.Session)
	}
	if strings.TrimSpace(cfg.MachineID) == "" {
		cfg.MachineID = "local-host"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultCommandTimeout
	}
	if cfg.Runner == nil {
		cfg.Runner = ExecRunner{}
	}
	return &Adapter{cfg: cfg}, nil
}

// SideEffects proves the live adapter never triggered launches, approvals, or submits.
func (a *Adapter) SideEffects() queue.SideEffectCounts {
	return queue.SideEffectCounts{}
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
}

func (a *Adapter) ListWindows() ([]queue.CompositorWindow, error) {
	out, err := a.run("hyprctl", "clients", "-j")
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
		})
	}
	sort.Slice(windows, func(i, j int) bool {
		return windows[i].WindowID < windows[j].WindowID
	})
	return windows, nil
}

func (a *Adapter) ActiveWindow() (string, error) {
	out, err := a.run("hyprctl", "activewindow", "-j")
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

func (a *Adapter) FocusWindow(windowID string) error {
	windowID = strings.TrimSpace(windowID)
	if !cmdexec.IsHyprAddress(windowID) {
		return fmt.Errorf("refusing invalid compositor window address %q", windowID)
	}
	// Hyprland 0.57+ uses Lua dispatchers (`hl.dsp.focus`); fall back to legacy
	// `focuswindow` syntax for older Hyprland builds. Strict hex validation above
	// prevents any Lua or dispatcher injection.
	luaExpr := fmt.Sprintf(`hl.dsp.focus({ window = "address:%s" })`, windowID)
	out, err := a.run("hyprctl", "dispatch", luaExpr)
	if err == nil && isHyprOK(out) {
		return nil
	}
	legacyOut, legacyErr := a.run("hyprctl", "dispatch", "focuswindow", "address:"+windowID)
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

type herdrError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type herdrSnapshotEnvelope struct {
	Error  *herdrError `json:"error,omitempty"`
	Result *struct {
		Snapshot herdrSessionSnapshot `json:"snapshot"`
	} `json:"result,omitempty"`
}

type herdrSessionSnapshot struct {
	Version            string           `json:"version"`
	Protocol           uint32           `json:"protocol"`
	FocusedPaneID      string           `json:"focused_pane_id"`
	FocusedTabID       string           `json:"focused_tab_id"`
	FocusedWorkspaceID string           `json:"focused_workspace_id"`
	Workspaces         []herdrWorkspace `json:"workspaces"`
	Panes              []herdrPaneWire  `json:"panes"`
	Agents             []herdrAgentWire `json:"agents"`
}

type herdrWorkspace struct {
	WorkspaceID string `json:"workspace_id"`
	Label       string `json:"label"`
	Focused     bool   `json:"focused"`
}

type herdrPaneWire struct {
	PaneID        string            `json:"pane_id"`
	WorkspaceID   string            `json:"workspace_id"`
	TabID         string            `json:"tab_id"`
	TerminalID    string            `json:"terminal_id"`
	Agent         string            `json:"agent"`
	DisplayAgent  string            `json:"display_agent"`
	AgentStatus   string            `json:"agent_status"`
	Focused       bool              `json:"focused"`
	Revision      uint64            `json:"revision"`
	Label         string            `json:"label"`
	StateLabels   map[string]string `json:"state_labels"`
}

type herdrAgentWire struct {
	PaneID         string            `json:"pane_id"`
	WorkspaceID    string            `json:"workspace_id"`
	TabID          string            `json:"tab_id"`
	TerminalID     string            `json:"terminal_id"`
	Name           string            `json:"name"`
	Agent          string            `json:"agent"`
	DisplayAgent   string            `json:"display_agent"`
	AgentStatus    string            `json:"agent_status"`
	Focused        bool              `json:"focused"`
	Revision       uint64            `json:"revision"`
	StateChangeSeq uint64            `json:"state_change_seq"`
	StateLabels    map[string]string `json:"state_labels"`
}

type herdrProcessEnvelope struct {
	Error  *herdrError `json:"error,omitempty"`
	Result *struct {
		ProcessInfo struct {
			PaneID   string `json:"pane_id"`
			ShellPID uint32 `json:"shell_pid"`
		} `json:"process_info"`
	} `json:"result,omitempty"`
}

type herdrFocusEnvelope struct {
	Error *herdrError `json:"error,omitempty"`
}

// Snapshot queries live Herdr session state and pairs attached compositor
// windows strictly by deterministic AppID (never by window title).
func (a *Adapter) Snapshot(epoch uint64) (queue.Snapshot, error) {
	wireSnap, err := a.fetchHerdrSnapshot()
	if err != nil {
		return queue.Snapshot{}, err
	}
	windows, err := a.ListWindows()
	if err != nil {
		return queue.Snapshot{}, err
	}
	attached := matchAttachedClients(windows, a.cfg.AppID)
	wsLabels := indexWorkspaceLabels(wireSnap.Workspaces)
	agentByPane := make(map[string]herdrAgentWire, len(wireSnap.Agents))
	for _, ag := range wireSnap.Agents {
		agentByPane[ag.PaneID] = ag
	}
	sessionID := a.sessionName()

	panes := make([]queue.HerdrPane, 0, len(wireSnap.Panes))
	for _, p := range wireSnap.Panes {
		panes = append(panes, a.buildHerdrPane(p, wsLabels, agentByPane, attached, sessionID))
	}

	return queue.Snapshot{
		Epoch: epoch,
		Panes: panes,
	}, nil
}

// ReadPane reads a single target pane and queries `herdr pane process-info`
// only for paneID rather than fanning out across every pane in the session.
func (a *Adapter) ReadPane(paneID string) (queue.HerdrPane, error) {
	wireSnap, err := a.fetchHerdrSnapshot()
	if err != nil {
		return queue.HerdrPane{}, err
	}
	var target *herdrPaneWire
	for i := range wireSnap.Panes {
		if wireSnap.Panes[i].PaneID == paneID {
			target = &wireSnap.Panes[i]
			break
		}
	}
	if target == nil {
		return queue.HerdrPane{}, queue.ErrNotFound
	}
	windows, err := a.ListWindows()
	if err != nil {
		return queue.HerdrPane{}, err
	}
	agentByPane := make(map[string]herdrAgentWire, 1)
	for _, ag := range wireSnap.Agents {
		if ag.PaneID == paneID {
			agentByPane[ag.PaneID] = ag
			break
		}
	}
	return a.buildHerdrPane(*target, indexWorkspaceLabels(wireSnap.Workspaces), agentByPane, matchAttachedClients(windows, a.cfg.AppID), a.sessionName()), nil
}

func (a *Adapter) sessionName() string {
	if a.cfg.Session != "" {
		return a.cfg.Session
	}
	return "default"
}

func indexWorkspaceLabels(workspaces []herdrWorkspace) map[string]string {
	labels := make(map[string]string, len(workspaces))
	for _, ws := range workspaces {
		labels[ws.WorkspaceID] = firstNonEmpty(ws.Label, ws.WorkspaceID)
	}
	return labels
}

func (a *Adapter) buildHerdrPane(p herdrPaneWire, wsLabels map[string]string, agentByPane map[string]herdrAgentWire, attached []queue.HerdrClient, sessionID string) queue.HerdrPane {
	ag, hasAgent := agentByPane[p.PaneID]
	statusStr := p.AgentStatus
	if hasAgent && ag.AgentStatus != "" {
		statusStr = ag.AgentStatus
	}
	agentName := firstNonEmpty(ag.Name, ag.DisplayAgent, ag.Agent, p.DisplayAgent, p.Agent, p.Label, p.PaneID)
	projectID := firstNonEmpty(wsLabels[p.WorkspaceID], p.WorkspaceID)
	shellPID := a.readShellPID(p.PaneID)
	procGen := deriveProcessGen(p.TerminalID, shellPID)

	eventRev := p.Revision
	if hasAgent && ag.StateChangeSeq > eventRev {
		eventRev = ag.StateChangeSeq
	}
	if eventRev == 0 {
		eventRev = 1
	}

	state := mapAgentState(statusStr)
	summary := fmt.Sprintf("Observed %s state in %s (%s)", state, projectID, p.PaneID)
	if state == queue.StateBlocked {
		summary = fmt.Sprintf("Observed blocked state (not approval) in %s (%s)", projectID, p.PaneID)
	}

	return queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID:  a.cfg.MachineID,
			ProjectID:  projectID,
			SessionID:  sessionID,
			PaneID:     p.PaneID,
			ProcessGen: procGen,
			EventRev:   eventRev,
			AgentName:  agentName,
			AppID:      a.cfg.AppID,
		},
		State:                     state,
		Summary:                   summary,
		Source:                    "herdr.api.snapshot",
		TrustedStructuredApproval: false, // blocked never implies approval
		Detached:                  len(attached) == 0,
		AttachedClients:           cloneClients(attached),
	}
}

func (a *Adapter) ActivePane() (string, error) {
	snap, err := a.fetchHerdrSnapshot()
	if err != nil {
		return "", err
	}
	if snap.FocusedPaneID != "" {
		return snap.FocusedPaneID, nil
	}
	for _, p := range snap.Panes {
		if p.Focused {
			return p.PaneID, nil
		}
	}
	return "", nil
}

func (a *Adapter) FocusPane(_ string, paneID string) error {
	paneID = strings.TrimSpace(paneID)
	if !paneIDPattern.MatchString(paneID) {
		return fmt.Errorf("refusing invalid herdr pane id %q", paneID)
	}
	out, err := a.runHerdr("agent", "focus", paneID)
	if err != nil {
		return err
	}
	var env herdrFocusEnvelope
	if len(bytes.TrimSpace(out)) > 0 && json.Unmarshal(out, &env) == nil && env.Error != nil {
		return fmt.Errorf("herdr agent focus: %s (%s)", env.Error.Code, env.Error.Message)
	}
	return nil
}

func (a *Adapter) fetchHerdrSnapshot() (herdrSessionSnapshot, error) {
	out, err := a.runHerdr("api", "snapshot")
	if err != nil {
		return herdrSessionSnapshot{}, err
	}
	var env herdrSnapshotEnvelope
	if err := json.Unmarshal(out, &env); err != nil {
		return herdrSessionSnapshot{}, fmt.Errorf("parse herdr api snapshot: %w", err)
	}
	if env.Error != nil {
		return herdrSessionSnapshot{}, fmt.Errorf("herdr api snapshot: %s (%s)", env.Error.Code, env.Error.Message)
	}
	if env.Result == nil {
		return herdrSessionSnapshot{}, errors.New("herdr api snapshot returned empty result")
	}
	return env.Result.Snapshot, nil
}

func (a *Adapter) readShellPID(paneID string) uint32 {
	out, err := a.runHerdr("pane", "process-info", "--pane", paneID)
	if err != nil {
		return 0
	}
	var env herdrProcessEnvelope
	if err := json.Unmarshal(out, &env); err != nil || env.Error != nil || env.Result == nil {
		return 0
	}
	return env.Result.ProcessInfo.ShellPID
}

func (a *Adapter) runHerdr(subArgs ...string) ([]byte, error) {
	args := make([]string, 0, len(subArgs)+2)
	if a.cfg.Session != "" {
		args = append(args, "--session", a.cfg.Session)
	}
	args = append(args, subArgs...)
	return a.run("herdr", args...)
}

func (a *Adapter) run(name string, args ...string) ([]byte, error) {
	return cmdexec.RunWithTimeout(a.cfg.Runner, a.cfg.Timeout, name, args...)
}

func matchAttachedClients(windows []queue.CompositorWindow, appID string) []queue.HerdrClient {
	if appID == "" {
		return nil
	}
	var clients []queue.HerdrClient
	for _, w := range windows {
		// Deterministic --app-id match only; never match by window title.
		if w.AppID == appID {
			clients = append(clients, queue.HerdrClient{
				ClientID: "hypr:" + w.WindowID,
				WindowID: w.WindowID,
				AppID:    w.AppID,
			})
		}
	}
	return clients
}

func deriveProcessGen(terminalID string, shellPID uint32) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(terminalID))
	_, _ = h.Write([]byte(":"))
	_, _ = h.Write([]byte(strconv.FormatUint(uint64(shellPID), 10)))
	gen := h.Sum64()
	if gen == 0 {
		return 1
	}
	return gen
}

func mapAgentState(raw string) queue.AgentState {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "idle":
		return queue.StateIdle
	case "working":
		return queue.StateWorking
	case "blocked":
		return queue.StateBlocked
	case "done":
		return queue.StateDone
	default:
		return queue.StateUnknown
	}
}

func cloneClients(in []queue.HerdrClient) []queue.HerdrClient {
	if len(in) == 0 {
		return nil
	}
	out := make([]queue.HerdrClient, len(in))
	copy(out, in)
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
