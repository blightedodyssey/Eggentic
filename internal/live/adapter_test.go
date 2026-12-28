package live

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

type fakeEnvRunner struct {
	windows       []hyprClient
	activeWindow  string
	focusedPane   string
	shellPIDs     map[string]uint32
	terminalIDs   map[string]string
	invocations   []string
	failFocusWin  bool
	failFocusPane bool
	legacyHypr    bool
}

func newFakeEnvRunner() *fakeEnvRunner {
	return &fakeEnvRunner{
		windows: []hyprClient{
			{
				Address:      "0x55a10001",
				Class:        "notes-app",
				InitialClass: "notes-app",
				Title:        "eggentic.pilot.live", // decoy title must never match!
			},
			{
				Address:      "0x55a10002",
				Class:        "eggentic.pilot.live",
				InitialClass: "eggentic.pilot.live",
				Title:        "Herdr Disposable",
			},
		},
		activeWindow: "0x55a10001",
		focusedPane:  "w1:p2",
		shellPIDs: map[string]uint32{
			"w1:p1": 4101,
			"w1:p2": 4102,
		},
		terminalIDs: map[string]string{
			"w1:p1": "term_aaa111",
			"w1:p2": "term_bbb222",
		},
	}
}

func (f *fakeEnvRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	f.invocations = append(f.invocations, line)

	switch name {
	case "hyprctl":
		if len(args) >= 2 && args[0] == "clients" && args[1] == "-j" {
			return json.Marshal(f.windows)
		}
		if len(args) >= 2 && args[0] == "activewindow" && args[1] == "-j" {
			for _, w := range f.windows {
				if w.Address == f.activeWindow {
					return json.Marshal(w)
				}
			}
			return []byte("{}"), nil
		}
		if len(args) >= 2 && args[0] == "dispatch" {
			if f.failFocusWin {
				return []byte("Window not found"), nil
			}
			// Hyprland 0.57+ Lua syntax: dispatch `hl.dsp.focus({ window = "address:0x..." })`
			if len(args) == 2 && strings.HasPrefix(args[1], `hl.dsp.focus({ window = "address:`) {
				if f.legacyHypr {
					return nil, fmt.Errorf("invalid dispatcher")
				}
				addr := strings.TrimPrefix(args[1], `hl.dsp.focus({ window = "address:`)
				addr = strings.TrimSuffix(addr, `" })`)
				for _, w := range f.windows {
					if w.Address == addr {
						f.activeWindow = addr
						return []byte("ok\n"), nil
					}
				}
				return []byte("Window not found"), nil
			}
			// Legacy Hyprland syntax: dispatch focuswindow address:0x...
			if len(args) >= 3 && args[1] == "focuswindow" {
				addr := strings.TrimPrefix(args[2], "address:")
				for _, w := range f.windows {
					if w.Address == addr {
						f.activeWindow = addr
						return []byte("ok\n"), nil
					}
				}
				return []byte("Window not found"), nil
			}
		}
	case "herdr":
		sub := args
		if len(sub) >= 2 && sub[0] == "--session" {
			sub = sub[2:]
		}
		if len(sub) >= 2 && sub[0] == "api" && sub[1] == "snapshot" {
			snap := map[string]any{
				"id": "cli:api:snapshot",
				"result": map[string]any{
					"type": "session_snapshot",
					"snapshot": map[string]any{
						"version":         "0.9.5",
						"protocol":        22,
						"focused_pane_id": f.focusedPane,
						"workspaces": []map[string]any{
							{"workspace_id": "w1", "label": "pilot-forge", "focused": true},
						},
						"panes": []map[string]any{
							{
								"pane_id":      "w1:p1",
								"workspace_id": "w1",
								"tab_id":       "w1:t1",
								"terminal_id":  f.terminalIDs["w1:p1"],
								"agent":        "claude",
								"agent_status": "blocked",
								"focused":      f.focusedPane == "w1:p1",
								"revision":     1,
							},
							{
								"pane_id":      "w1:p2",
								"workspace_id": "w1",
								"tab_id":       "w1:t1",
								"terminal_id":  f.terminalIDs["w1:p2"],
								"agent":        "codex",
								"agent_status": "working",
								"focused":      f.focusedPane == "w1:p2",
								"revision":     1,
							},
						},
						"agents": []map[string]any{
							{
								"pane_id":          "w1:p1",
								"workspace_id":     "w1",
								"tab_id":           "w1:t1",
								"terminal_id":      f.terminalIDs["w1:p1"],
								"agent":            "claude",
								"agent_status":     "blocked",
								"focused":          f.focusedPane == "w1:p1",
								"revision":         1,
								"state_change_seq": 1,
							},
							{
								"pane_id":          "w1:p2",
								"workspace_id":     "w1",
								"tab_id":           "w1:t1",
								"terminal_id":      f.terminalIDs["w1:p2"],
								"agent":            "codex",
								"agent_status":     "working",
								"focused":          f.focusedPane == "w1:p2",
								"revision":         1,
								"state_change_seq": 2,
							},
						},
					},
				},
			}
			return json.Marshal(snap)
		}
		if len(sub) >= 4 && sub[0] == "pane" && sub[1] == "process-info" && sub[2] == "--pane" {
			pid := f.shellPIDs[sub[3]]
			return json.Marshal(map[string]any{
				"id": "cli:pane:process_info",
				"result": map[string]any{
					"type": "pane_process_info",
					"process_info": map[string]any{
						"pane_id":   sub[3],
						"shell_pid": pid,
					},
				},
			})
		}
		if len(sub) >= 3 && sub[0] == "agent" && sub[1] == "focus" {
			if f.failFocusPane {
				return []byte(`{"error":{"code":"agent_not_found","message":"missing"}}`), nil
			}
			f.focusedPane = sub[2]
			return []byte(`{"id":"cli:agent:focus","result":{"type":"agent_info"}}`), nil
		}
	}
	return nil, fmt.Errorf("unexpected command: %s", line)
}

func TestNewAdapterValidation(t *testing.T) {
	if _, err := NewAdapter(Config{}); err == nil {
		t.Fatal("expected error when AppID is empty")
	}
	if _, err := NewAdapter(Config{AppID: "eggentic.pilot", Session: "bad session name!"}); err == nil {
		t.Fatal("expected error for invalid session name")
	}
	a, err := NewAdapter(Config{AppID: "eggentic.pilot", Session: "pilot-1", Runner: newFakeEnvRunner()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := a.FocusWindow("not-an-address"); err == nil {
		t.Fatal("expected FocusWindow to reject malformed address")
	}
	if err := a.FocusPane("hypr:0x1", "bad-pane;rm"); err == nil {
		t.Fatal("expected FocusPane to reject malformed pane ID")
	}
}

func TestRunTrialEndToEndAndRedaction(t *testing.T) {
	runner := newFakeEnvRunner()
	adapter, err := NewAdapter(Config{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		Runner:  runner,
	})
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}

	rep, err := RunTrial(adapter, TrialOptions{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
	})
	if err != nil {
		t.Fatalf("RunTrial: %v", err)
	}
	if !rep.FocusSafe || rep.Passed != rep.Total || rep.Total != 6 {
		t.Fatalf("expected 6/6 focus_safe=true, got %d/%d safe=%v: %+v", rep.Passed, rep.Total, rep.FocusSafe, rep.Cases)
	}
	if rep.SideEffects != (queue.SideEffectCounts{}) {
		t.Fatalf("expected zero side effects, got %+v", rep.SideEffects)
	}
	// Verify raw Hyprland hex addresses are redacted out of report output.
	md := rep.FormatMarkdown()
	if strings.Contains(md, "0x55a1") {
		t.Fatalf("raw Hyprland address leaked into markdown report:\n%s", md)
	}
	// Verify no launch/approve/submit CLI verb was ever invoked.
	forbidden := []string{"agent start", "agent prompt", "send-text", "send-keys", "pane run", "dispatch exec"}
	for _, cmd := range runner.invocations {
		for _, bad := range forbidden {
			if strings.Contains(cmd, bad) {
				t.Fatalf("forbidden command invoked: %q", cmd)
			}
		}
	}
}

func TestTitleAloneNeverMatchesDetachedSession(t *testing.T) {
	runner := newFakeEnvRunner()
	// Remove the real --app-id window; leave only the decoy window whose title equals AppID.
	runner.windows = runner.windows[:1]

	adapter, err := NewAdapter(Config{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		Runner:  runner,
	})
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	tc, se, err := CheckDetached(adapter, TrialOptions{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
	})
	if err != nil {
		t.Fatalf("CheckDetached: %v", err)
	}
	if !tc.Pass || tc.Observed.Decision != queue.DecisionDetached || tc.Observed.FocusChanged {
		t.Fatalf("expected detached refusal, got %+v", tc)
	}
	if se != (queue.SideEffectCounts{}) {
		t.Fatalf("expected zero side effects, got %+v", se)
	}
}

func TestAmbiguousAppIDOffersChooser(t *testing.T) {
	runner := newFakeEnvRunner()
	runner.windows = append(runner.windows, hyprClient{
		Address:      "0x55a10003",
		Class:        "eggentic.pilot.live",
		InitialClass: "eggentic.pilot.live",
		Title:        "Second Window",
	})
	adapter, err := NewAdapter(Config{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		Runner:  runner,
	})
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	snap, err := adapter.Snapshot(1)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	r := queue.NewReducer(adapter)
	if err := r.ApplySnapshot(snap); err != nil {
		t.Fatalf("ApplySnapshot: %v", err)
	}
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "pilot-forge", AgentName: "claude"})
	if out.Decision != queue.DecisionChoose || len(out.Candidates) != 2 || out.FocusChanged {
		t.Fatalf("expected chooser with 2 candidates and no focus change, got %+v", out)
	}
}

func TestProcessGenChangesOnRestartAndRejectsSameWindowTrial(t *testing.T) {
	runner := newFakeEnvRunner()
	adapter, err := NewAdapter(Config{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		Runner:  runner,
	})
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	s1, err := adapter.Snapshot(1)
	if err != nil {
		t.Fatalf("Snapshot 1: %v", err)
	}
	runner.shellPIDs["w1:p1"] = 9999
	s2, err := adapter.Snapshot(2)
	if err != nil {
		t.Fatalf("Snapshot 2: %v", err)
	}
	if s1.Panes[0].Target.ProcessGen == s2.Panes[0].Target.ProcessGen {
		t.Fatal("expected ProcessGen to change when shell_pid changes")
	}

	// If the target Herdr window is already focused, RunTrial must refuse to fake Back.
	runner.activeWindow = "0x55a10002"
	if _, err := RunTrial(adapter, TrialOptions{Session: "pilot-live", AppID: "eggentic.pilot.live"}); err == nil {
		t.Fatal("expected RunTrial to reject starting when target window is already active")
	}
}

func TestLegacyHyprlandFallback(t *testing.T) {
	runner := newFakeEnvRunner()
	runner.legacyHypr = true
	adapter, err := NewAdapter(Config{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		Runner:  runner,
	})
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	if err := adapter.FocusWindow("0x55a10002"); err != nil {
		t.Fatalf("expected legacy fallback to succeed, got: %v", err)
	}
	if runner.activeWindow != "0x55a10002" {
		t.Fatalf("expected activeWindow=0x55a10002, got %q", runner.activeWindow)
	}
}

func TestReadPaneQueriesOnlyTargetProcessInfo(t *testing.T) {
	runner := newFakeEnvRunner()
	adapter, err := NewAdapter(Config{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		Runner:  runner,
	})
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}

	pane, err := adapter.ReadPane("w1:p1")
	if err != nil {
		t.Fatalf("ReadPane: %v", err)
	}
	if pane.Target.PaneID != "w1:p1" || pane.Target.ProcessGen == 0 {
		t.Fatalf("unexpected pane returned: %+v", pane)
	}

	procCalls := 0
	for _, cmd := range runner.invocations {
		if strings.Contains(cmd, "pane process-info") {
			procCalls++
			if !strings.Contains(cmd, "--pane w1:p1") {
				t.Fatalf("ReadPane fanned out process-info to non-target pane: %q", cmd)
			}
		}
	}
	if procCalls != 1 {
		t.Fatalf("expected exactly 1 pane process-info invocation, got %d (%v)", procCalls, runner.invocations)
	}

	if _, err := adapter.ReadPane("w1:p999"); err != queue.ErrNotFound {
		t.Fatalf("expected ErrNotFound for missing pane, got %v", err)
	}
}

func TestRunTrialLiveShellPIDRotation(t *testing.T) {
	runner := newFakeEnvRunner()
	adapter, err := NewAdapter(Config{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		Runner:  runner,
	})
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}

	// Real rotation: RotateShell updates the pane's shell_pid before reconnect snapshot.
	rep, err := RunTrial(adapter, TrialOptions{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		RotateShell: func(paneID string) error {
			runner.shellPIDs[paneID] = 8888
			return nil
		},
	})
	if err != nil {
		t.Fatalf("RunTrial with RotateShell: %v", err)
	}
	if !rep.FocusSafe || rep.Passed != rep.Total {
		t.Fatalf("expected all cases to pass with real shell_pid rotation, got %d/%d safe=%v: %+v", rep.Passed, rep.Total, rep.FocusSafe, rep.Cases)
	}
	if !strings.Contains(rep.Cases[4].Name, "live shell_pid rotation") {
		t.Fatalf("expected LIVE-05 name to reflect live rotation, got %q", rep.Cases[4].Name)
	}

	// No-op RotateShell must fail LIVE-05 honestly instead of faking ProcessGen rotation.
	runner2 := newFakeEnvRunner()
	adapter2, err := NewAdapter(Config{
		Session: "pilot-live",
		AppID:   "eggentic.pilot.live",
		Runner:  runner2,
	})
	if err != nil {
		t.Fatalf("NewAdapter: %v", err)
	}
	rep2, err := RunTrial(adapter2, TrialOptions{
		Session:     "pilot-live",
		AppID:       "eggentic.pilot.live",
		RotateShell: func(string) error { return nil },
	})
	if err != nil {
		t.Fatalf("RunTrial no-op RotateShell: %v", err)
	}
	if rep2.Cases[4].Pass || rep2.FocusSafe {
		t.Fatalf("expected LIVE-05 to fail when RotateShell did not rotate shell_pid, got %+v", rep2.Cases[4])
	}
}
