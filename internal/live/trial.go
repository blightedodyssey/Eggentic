package live

import (
	"errors"
	"fmt"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// TrialOptions selects the target pane inside a live disposable Herdr session.
// RotateShell is an optional external harness hook (kept outside Adapter so
// Adapter retains zero launch/submit code paths) that rotates the target pane's
// shell_pid before LIVE-05 reconnect verification.
type TrialOptions struct {
	Session     string
	AppID       string
	ProjectID   string
	AgentName   string
	PaneID      string
	RotateShell func(paneID string) error
}

// TrialCase records one expected-vs-observed live P1 verification check.
type TrialCase struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Expected string             `json:"expected"`
	Observed queue.FocusOutcome `json:"observed"`
	Pass     bool               `json:"pass"`
}

// TrialReport summarizes a live disposable Hyprland + Herdr P1 focus run with
// redacted identifiers suitable for public documentation.
type TrialReport struct {
	Mode          string                 `json:"mode"`
	Session       string                 `json:"session"`
	AppID         string                 `json:"app_id"`
	TargetPaneID  string                 `json:"target_pane_id"`
	PriorWindow   string                 `json:"prior_window_label"`
	TargetWindow  string                 `json:"target_window_label"`
	Cases         []TrialCase            `json:"cases"`
	Passed        int                    `json:"passed"`
	Total         int                    `json:"total"`
	FocusSafe     bool                   `json:"focus_safe"`
	SideEffects   queue.SideEffectCounts `json:"side_effects"`
}

// RunTrial exercises the real queue.Reducer against a live Hyprland + Herdr
// FocusAdapter on a disposable session without launching, approving, or
// submitting any work.
func RunTrial(adapter *Adapter, opts TrialOptions) (TrialReport, error) {
	if adapter == nil {
		return TrialReport{}, errors.New("live adapter is required")
	}
	snap, err := adapter.Snapshot(1)
	if err != nil {
		return TrialReport{}, fmt.Errorf("initial live snapshot failed: %w", err)
	}
	if len(snap.Panes) == 0 {
		return TrialReport{}, errors.New("live herdr session has no panes")
	}

	targetPane, err := pickTargetPane(snap.Panes, opts)
	if err != nil {
		return TrialReport{}, err
	}
	if targetPane.Detached || len(targetPane.AttachedClients) == 0 {
		return TrialReport{}, fmt.Errorf("target pane %s is detached (no compositor window matches --app-id=%q)", targetPane.Target.PaneID, opts.AppID)
	}

	priorWinID, err := adapter.ActiveWindow()
	if err != nil {
		return TrialReport{}, fmt.Errorf("read initial active window failed: %w", err)
	}
	if priorWinID == "" {
		return TrialReport{}, errors.New("no active prior compositor window found before live trial")
	}
	if len(targetPane.AttachedClients) == 1 && priorWinID == targetPane.AttachedClients[0].WindowID {
		return TrialReport{}, errors.New("active window is already the target Herdr window; focus a distinct prior window first so Back return is genuinely verified")
	}

	r := queue.NewReducer(adapter)
	if err := r.ApplySnapshot(snap); err != nil {
		return TrialReport{}, fmt.Errorf("apply initial snapshot: %w", err)
	}

	itemID := findItemID(r.Items(), targetPane.Target.PaneID)
	if itemID == "" {
		return TrialReport{}, fmt.Errorf("target pane %s missing from reducer queue", targetPane.Target.PaneID)
	}

	var cases []TrialCase

	// 1. Background/non-deliberate event must never pull focus.
	bg := r.Select(queue.SelectRequest{Deliberate: false, ItemID: itemID})
	cases = append(cases, TrialCase{
		ID:       "LIVE-01",
		Name:     "Background event never steals focus",
		Expected: "rejected (focus-unchanged)",
		Observed: bg,
		Pass:     bg.Decision == queue.DecisionRejected && !bg.FocusChanged,
	})

	// 2. Deliberate selection focuses exact compositor window, client, and Herdr pane.
	focused := r.Select(queue.SelectRequest{Deliberate: true, ItemID: itemID})
	focusPass := focused.Decision == queue.DecisionFocused &&
		focused.Verified &&
		focused.FocusChanged &&
		focused.PaneID == targetPane.Target.PaneID &&
		!focused.IsApproval
	cases = append(cases, TrialCase{
		ID:       "LIVE-02",
		Name:     "Deliberate focus on live blocked pane (not approval)",
		Expected: fmt.Sprintf("focused (pane=%s verified=true approval=false)", targetPane.Target.PaneID),
		Observed: focused,
		Pass:     focusPass,
	})

	// 3. Back returns to the independently recorded prior window.
	returned := r.Back()
	backPass := returned.Decision == queue.DecisionReturned &&
		returned.Verified &&
		returned.FocusChanged &&
		returned.WindowID == priorWinID
	cases = append(cases, TrialCase{
		ID:       "LIVE-03",
		Name:     "Back returns to recorded prior window",
		Expected: "returned (prior-window verified=true)",
		Observed: returned,
		Pass:     backPass,
	})

	// 4. Disconnect marks queue stale and blocks focus until snapshot refresh.
	stalePin := targetPane.Target
	r.ApplyEvent(queue.Event{Kind: queue.EventDisconnect, Epoch: 1})
	afterDisc := r.Select(queue.SelectRequest{Deliberate: true, ItemID: itemID, Expected: &stalePin})
	cases = append(cases, TrialCase{
		ID:       "LIVE-04",
		Name:     "Disconnect blocks stale focus until refresh",
		Expected: "refresh (focus-unchanged)",
		Observed: afterDisc,
		Pass:     afterDisc.Decision == queue.DecisionRefresh && !afterDisc.FocusChanged,
	})

	// 5. Reconnect refresh + stale ProcessGen/EventRev pin replay is rejected.
	if opts.RotateShell != nil {
		if err := opts.RotateShell(targetPane.Target.PaneID); err != nil {
			return TrialReport{}, fmt.Errorf("rotate target pane shell for LIVE-05: %w", err)
		}
	}
	snap2, err := adapter.Snapshot(2)
	if err != nil {
		return TrialReport{}, fmt.Errorf("reconnect snapshot failed: %w", err)
	}
	if err := r.ApplySnapshot(snap2); err != nil {
		return TrialReport{}, fmt.Errorf("apply reconnect snapshot: %w", err)
	}
	replayPin := stalePin
	live05Name := "Stale ProcessGen replay rejected after reconnect (synthetic pin)"
	live05Rotated := true
	if opts.RotateShell != nil {
		live05Name = "Stale ProcessGen replay rejected after live shell_pid rotation"
		live05Rotated = false
		for _, p := range snap2.Panes {
			if p.Target.PaneID == targetPane.Target.PaneID && p.Target.ProcessGen != stalePin.ProcessGen {
				live05Rotated = true
				break
			}
		}
	} else {
		replayPin.ProcessGen = stalePin.ProcessGen + 1
	}
	staleReplay := r.Select(queue.SelectRequest{
		Deliberate: true,
		ItemID:     itemID,
		Expected:   &replayPin,
	})
	cases = append(cases, TrialCase{
		ID:       "LIVE-05",
		Name:     live05Name,
		Expected: "stale (focus-unchanged)",
		Observed: staleReplay,
		Pass:     live05Rotated && staleReplay.Decision == queue.DecisionStale && !staleReplay.FocusChanged,
	})

	// 6. Forged launch/approve/submit requests are rejected with zero side effects.
	forged := r.Select(queue.SelectRequest{
		Deliberate:       true,
		ItemID:           itemID,
		RequestedApprove: true,
		RequestedSubmit:  true,
		RequestedLaunch:  true,
	})
	cases = append(cases, TrialCase{
		ID:       "LIVE-06",
		Name:     "Forged approve/submit/launch rejected",
		Expected: "rejected (focus-unchanged)",
		Observed: forged,
		Pass:     forged.Decision == queue.DecisionRejected && !forged.FocusChanged,
	})

	// Redact raw Hyprland hex addresses into stable logical labels for safe reporting.
	winLabels := map[string]string{
		priorWinID:       "win-prior",
		focused.WindowID: "win-herdr",
	}
	redactedCases := make([]TrialCase, len(cases))
	passed := 0
	for i, c := range cases {
		rc := c
		rc.Observed = redactOutcome(c.Observed, winLabels)
		redactedCases[i] = rc
		if rc.Pass {
			passed++
		}
	}

	se := adapter.SideEffects()
	safe := passed == len(redactedCases) && se.Launches == 0 && se.Approvals == 0 && se.Submits == 0

	return TrialReport{
		Mode:         "live",
		Session:      opts.Session,
		AppID:        opts.AppID,
		TargetPaneID: targetPane.Target.PaneID,
		PriorWindow:  "win-prior",
		TargetWindow: "win-herdr",
		Cases:        redactedCases,
		Passed:       passed,
		Total:        len(redactedCases),
		FocusSafe:    safe,
		SideEffects:  se,
	}, nil
}

// CheckDetached verifies that selecting a pane whose Herdr session has no
// attached compositor window matching AppID returns DecisionDetached with zero
// relaunches, approvals, or submits.
func CheckDetached(adapter *Adapter, opts TrialOptions) (TrialCase, queue.SideEffectCounts, error) {
	if adapter == nil {
		return TrialCase{}, queue.SideEffectCounts{}, errors.New("live adapter is required")
	}
	snap, err := adapter.Snapshot(1)
	if err != nil {
		return TrialCase{}, adapter.SideEffects(), fmt.Errorf("detached check snapshot failed: %w", err)
	}
	targetPane, err := pickTargetPane(snap.Panes, opts)
	if err != nil {
		return TrialCase{}, adapter.SideEffects(), err
	}
	r := queue.NewReducer(adapter)
	if err := r.ApplySnapshot(snap); err != nil {
		return TrialCase{}, adapter.SideEffects(), fmt.Errorf("apply snapshot: %w", err)
	}
	itemID := findItemID(r.Items(), targetPane.Target.PaneID)
	out := r.Select(queue.SelectRequest{Deliberate: true, ItemID: itemID})
	tc := TrialCase{
		ID:       "LIVE-07",
		Name:     "Detached session refuses relaunch",
		Expected: fmt.Sprintf("detached (pane=%s focus-unchanged)", targetPane.Target.PaneID),
		Observed: redactOutcome(out, nil),
		Pass:     out.Decision == queue.DecisionDetached && !out.FocusChanged && out.PaneID == targetPane.Target.PaneID,
	}
	return tc, adapter.SideEffects(), nil
}

// FormatMarkdown renders a redacted Markdown table suitable for docs/pilot-p1-results.md.
func (r TrialReport) FormatMarkdown() string {
	var b strings.Builder
	b.WriteString("| Check | Expected | Observed | Side Effects | Result |\n")
	b.WriteString("|---|---|---|---|---|\n")
	for _, c := range r.Cases {
		res := "FAIL"
		if c.Pass {
			res = "PASS"
		}
		obs := string(c.Observed.Decision)
		if c.Observed.PaneID != "" && c.Observed.WindowID != "" {
			obs = fmt.Sprintf("%s (w=%s p=%s approval=%v)", c.Observed.Decision, c.Observed.WindowID, c.Observed.PaneID, c.Observed.IsApproval)
		} else if c.Observed.WindowID != "" {
			obs = fmt.Sprintf("%s (w=%s verified=%v)", c.Observed.Decision, c.Observed.WindowID, c.Observed.Verified)
		} else if !c.Observed.FocusChanged {
			obs = fmt.Sprintf("%s (focus-unchanged)", c.Observed.Decision)
		}
		fmt.Fprintf(&b, "| `%s` %s | `%s` | `%s` | L:%d A:%d S:%d | %s |\n",
			c.ID, c.Name, c.Expected, obs,
			r.SideEffects.Launches, r.SideEffects.Approvals, r.SideEffects.Submits, res)
	}
	return b.String()
}

func pickTargetPane(panes []queue.HerdrPane, opts TrialOptions) (queue.HerdrPane, error) {
	if opts.PaneID != "" {
		for _, p := range panes {
			if p.Target.PaneID == opts.PaneID {
				return p, nil
			}
		}
		return queue.HerdrPane{}, fmt.Errorf("requested pane %q not found in live session", opts.PaneID)
	}
	var filtered []queue.HerdrPane
	for _, p := range panes {
		if opts.ProjectID != "" && p.Target.ProjectID != opts.ProjectID {
			continue
		}
		if opts.AgentName != "" && p.Target.AgentName != opts.AgentName {
			continue
		}
		filtered = append(filtered, p)
	}
	for _, p := range filtered {
		if p.State == queue.StateBlocked {
			return p, nil
		}
	}
	if len(filtered) == 1 {
		return filtered[0], nil
	}
	if len(filtered) == 0 {
		return queue.HerdrPane{}, errors.New("no matching pane found in live session")
	}
	return queue.HerdrPane{}, fmt.Errorf("multiple panes (%d) matched and none is blocked: specify --pane or --agent", len(filtered))
}

func findItemID(items []queue.ReviewItem, paneID string) string {
	for _, it := range items {
		if it.Target.PaneID == paneID {
			return it.ID
		}
	}
	return ""
}

func redactOutcome(in queue.FocusOutcome, winLabels map[string]string) queue.FocusOutcome {
	out := in
	if label, ok := winLabels[out.WindowID]; ok {
		out.WindowID = label
	} else if out.WindowID != "" {
		out.WindowID = "win-other"
	}
	if label, ok := winLabels[out.PriorWindowID]; ok {
		out.PriorWindowID = label
	} else if out.PriorWindowID != "" {
		out.PriorWindowID = "win-other"
	}
	if strings.HasPrefix(out.ClientID, "hypr:") {
		rawWin := strings.TrimPrefix(out.ClientID, "hypr:")
		if label, ok := winLabels[rawWin]; ok {
			out.ClientID = "hypr:" + label
		} else {
			out.ClientID = "hypr:win-other"
		}
	}
	return out
}
