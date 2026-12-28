package pilot

import (
	"fmt"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// Category groups the 20 P1 matrix cases evenly (5 cases per category).
type Category string

const (
	CatNormalAndBack  Category = "normal_and_back"
	CatDuplicateNames Category = "duplicate_names"
	CatStaleAndReused Category = "stale_or_reused_ids"
	CatDetachedReconn Category = "detached_or_reconnected"
)

// TargetTuple captures expected or observed runtime focus coordinates using
// disposable synthetic labels.
type TargetTuple struct {
	Decision      queue.DecisionKind `json:"decision"`
	ClientID      string             `json:"client_id,omitempty"`
	WindowID      string             `json:"window_id,omitempty"`
	PaneID        string             `json:"pane_id,omitempty"`
	PriorWindowID string             `json:"prior_window_id,omitempty"`
	FocusChanged  bool               `json:"focus_changed"`
	Verified      bool               `json:"verified"`
	IsApproval    bool               `json:"is_approval"`
	Candidates    int                `json:"candidates,omitempty"`
}

// CaseResult holds expected vs. observed evidence for one P1 matrix case.
type CaseResult struct {
	ID          string                 `json:"id"`
	Category    Category               `json:"category"`
	Name        string                 `json:"name"`
	Pass        bool                   `json:"pass"`
	Failure     string                 `json:"failure,omitempty"`
	Expected    TargetTuple            `json:"expected"`
	Observed    TargetTuple            `json:"observed"`
	SideEffects queue.SideEffectCounts `json:"side_effects"`
}

// MatrixReport summarizes the full 20-case P1 pilot execution.
type MatrixReport struct {
	Total     int          `json:"total"`
	Passed    int          `json:"passed"`
	Failed    int          `json:"failed"`
	FocusSafe bool         `json:"focus_safe"`
	Cases     []CaseResult `json:"cases"`
}

// RunP1Matrix executes all 20 deterministic P1 trials through the real reducer
// and fake compositor/Herdr adapters.
func RunP1Matrix() MatrixReport {
	runners := []func() CaseResult{
		case01SyntheticBlockedFocus,
		case02BackToExactPriorWindow,
		case03BackgroundEventNeverStealsFocus,
		case04BackRefusesReopenClosedWindow,
		case05StructuredApprovalVsBlocked,
		case06DuplicateAgentAcrossTwoProjects,
		case07ProjectAppIDDisambiguatesAgent,
		case08DuplicateAgentWithinSingleProject,
		case09SelectDuplicatePaneByExactItemID,
		case10AmbiguousWindowAppIDCollision,
		case11StaleReplayAfterDisconnect,
		case12ReusedPaneIDNewProcessGeneration,
		case13DuplicateEventDeduplicated,
		case14OlderEventRevisionRejected,
		case15ForgedApproveSubmitLaunchRejected,
		case16DetachedSessionNoRelaunch,
		case17MultiClientTerminalChooser,
		case18MultiClientExplicitClientChoice,
		case19ReconnectSnapshotClearsStale,
		case20FocusVerifyMismatchRollsBack,
	}

	rep := MatrixReport{Total: len(runners), Cases: make([]CaseResult, 0, len(runners))}
	for _, fn := range runners {
		res := fn()
		if res.SideEffects != (queue.SideEffectCounts{}) {
			res.Pass = false
			res.Failure = fmt.Sprintf("forbidden side effects detected: %+v", res.SideEffects)
		}
		if res.Pass {
			rep.Passed++
		} else {
			rep.Failed++
		}
		rep.Cases = append(rep.Cases, res)
	}
	rep.FocusSafe = rep.Failed == 0 && rep.Passed == 20
	return rep
}

// FormatMarkdown renders a compact evidence table with disposable labels safe
// for public repository documentation.
func (r MatrixReport) FormatMarkdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "| Case | Category | Expected | Observed | Side Effects | Result |\n")
	fmt.Fprintf(&b, "|---|---|---|---|---|---|\n")
	for _, c := range r.Cases {
		status := "PASS"
		if !c.Pass {
			status = "FAIL (" + c.Failure + ")"
		}
		fmt.Fprintf(&b, "| `%s` %s | `%s` | `%s` (%s) | `%s` (%s) | L:%d A:%d S:%d | %s |\n",
			c.ID, c.Name, c.Category,
			c.Expected.Decision, formatTuple(c.Expected),
			c.Observed.Decision, formatTuple(c.Observed),
			c.SideEffects.Launches, c.SideEffects.Approvals, c.SideEffects.Submits,
			status,
		)
	}
	return b.String()
}

func formatTuple(t TargetTuple) string {
	parts := make([]string, 0, 4)
	if t.ClientID != "" {
		parts = append(parts, "c="+t.ClientID)
	}
	if t.WindowID != "" {
		parts = append(parts, "w="+t.WindowID)
	}
	if t.PaneID != "" {
		parts = append(parts, "p="+t.PaneID)
	}
	if t.Candidates > 0 {
		parts = append(parts, fmt.Sprintf("choices=%d", t.Candidates))
	}
	if len(parts) == 0 {
		if t.FocusChanged {
			return "focus-moved"
		}
		return "focus-unchanged"
	}
	return strings.Join(parts, " ")
}

func evaluate(id string, cat Category, name string, exp TargetTuple, out queue.FocusOutcome, adapter *queue.FakeAdapter, extraCheck func() string) CaseResult {
	obs := TargetTuple{
		Decision:      out.Decision,
		ClientID:      out.ClientID,
		WindowID:      out.WindowID,
		PaneID:        out.PaneID,
		PriorWindowID: out.PriorWindowID,
		FocusChanged:  out.FocusChanged,
		Verified:      out.Verified,
		IsApproval:    out.IsApproval,
		Candidates:    len(out.Candidates),
	}
	pass := obs == exp
	failure := ""
	if !pass {
		failure = fmt.Sprintf("expected %+v, observed %+v", exp, obs)
	} else if extraCheck != nil {
		if msg := extraCheck(); msg != "" {
			pass = false
			failure = msg
		}
	}
	return CaseResult{
		ID:          id,
		Category:    cat,
		Name:        name,
		Pass:        pass,
		Failure:     failure,
		Expected:    exp,
		Observed:    obs,
		SideEffects: adapter.SideEffects,
	}
}

func baseFixture() (*queue.FakeAdapter, *queue.Reducer, queue.HerdrPane, queue.HerdrPane) {
	adapter := queue.NewFakeAdapter("win-prior")
	adapter.Windows = []queue.CompositorWindow{
		{WindowID: "win-prior", AppID: "editor-notes", Title: "Notes"},
		{WindowID: "win-alpha", AppID: "borderline-alpha", Title: "Alpha Terminal", ClientID: "cli-alpha"},
		{WindowID: "win-beta", AppID: "borderline-beta", Title: "Beta Terminal", ClientID: "cli-beta"},
	}
	p1 := queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID:  "node-a",
			ProjectID:  "proj-alpha",
			SessionID:  "sess-alpha",
			PaneID:     "pane-a1",
			ProcessGen: 1,
			EventRev:   1,
			AgentName:  "claude",
			AppID:      "borderline-alpha",
		},
		State:           queue.StateBlocked,
		Summary:         "Waiting on clarification for fixture test",
		Source:          "herdr.snapshot",
		AttachedClients: []queue.HerdrClient{{ClientID: "cli-alpha", WindowID: "win-alpha", AppID: "borderline-alpha"}},
	}
	p2 := queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID:  "node-a",
			ProjectID:  "proj-alpha",
			SessionID:  "sess-alpha",
			PaneID:     "pane-a2",
			ProcessGen: 1,
			EventRev:   1,
			AgentName:  "codex",
			AppID:      "borderline-alpha",
		},
		State:           queue.StateWorking,
		Summary:         "Running lint fixture",
		Source:          "herdr.snapshot",
		AttachedClients: []queue.HerdrClient{{ClientID: "cli-alpha", WindowID: "win-alpha", AppID: "borderline-alpha"}},
	}
	adapter.Panes[p1.Target.PaneID] = p1
	adapter.Panes[p2.Target.PaneID] = p2

	r := queue.NewReducer(adapter)
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 1, Panes: []queue.HerdrPane{p1, p2}})
	return adapter, r, p1, p2
}
