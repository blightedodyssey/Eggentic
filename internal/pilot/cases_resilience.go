package pilot

import (
	"fmt"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// --- Group 3: Stale or reused pane IDs (P1-11 .. P1-15) ---

func case11StaleReplayAfterDisconnect() CaseResult {
	adapter, r, p1, _ := baseFixture()
	stalePin := p1.Target
	r.ApplyEvent(queue.Event{Kind: queue.EventDisconnect, Epoch: 1})
	out := r.Select(queue.SelectRequest{Deliberate: true, ItemID: "proj-alpha/sess-alpha/pane-a1@g1", Expected: &stalePin})
	return evaluate("P1-11", CatStaleAndReused, "Stale ID replay after disconnect", TargetTuple{
		Decision:     queue.DecisionRefresh,
		FocusChanged: false,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" || len(adapter.FocusWindowCalls) != 0 {
			return "stale replay triggered compositor call"
		}
		return ""
	})
}

func case12ReusedPaneIDNewProcessGeneration() CaseResult {
	adapter, r, p1, _ := baseFixture()
	oldPin := p1.Target
	reused := p1
	reused.Target.ProcessGen = 2
	reused.Target.EventRev = 1
	adapter.Panes[reused.Target.PaneID] = reused
	out := r.Select(queue.SelectRequest{Deliberate: true, ItemID: "proj-alpha/sess-alpha/pane-a1@g1", Expected: &oldPin})
	return evaluate("P1-12", CatStaleAndReused, "Reused pane ID with new ProcessGen", TargetTuple{
		Decision:     queue.DecisionStale,
		FocusChanged: false,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" {
			return "reused pane ID moved focus"
		}
		return ""
	})
}

func case13DuplicateEventDeduplicated() CaseResult {
	adapter, r, p1, _ := baseFixture()
	ok, _ := r.ApplyEvent(queue.Event{
		Kind:       queue.EventStatusChanged,
		Epoch:      1,
		PaneID:     p1.Target.PaneID,
		ProcessGen: 1,
		EventRev:   1,
		State:      queue.StateBlocked,
	})
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-13", CatStaleAndReused, "Duplicate event deduplicated cleanly", TargetTuple{
		Decision:      queue.DecisionFocused,
		ClientID:      "cli-alpha",
		WindowID:      "win-alpha",
		PaneID:        "pane-a1",
		PriorWindowID: "win-prior",
		FocusChanged:  true,
		Verified:      true,
	}, out, adapter, func() string {
		if ok {
			return "duplicate event should not have been accepted as new"
		}
		if r.Stats().DeduplicatedCount != 1 {
			return fmt.Sprintf("expected DeduplicatedCount=1, got %d", r.Stats().DeduplicatedCount)
		}
		return ""
	})
}

func case14OlderEventRevisionRejected() CaseResult {
	adapter, r, p1, _ := baseFixture()
	p1.Target.EventRev = 3
	p1.State = queue.StateDone
	adapter.Panes[p1.Target.PaneID] = p1
	r.ApplyEvent(queue.Event{Kind: queue.EventStatusChanged, Epoch: 1, PaneID: p1.Target.PaneID, ProcessGen: 1, EventRev: 3, State: queue.StateDone})
	acceptedOld, _ := r.ApplyEvent(queue.Event{Kind: queue.EventStatusChanged, Epoch: 1, PaneID: p1.Target.PaneID, ProcessGen: 1, EventRev: 2, State: queue.StateBlocked})

	oldPin := p1.Target
	oldPin.EventRev = 2
	out := r.Select(queue.SelectRequest{Deliberate: true, ItemID: "proj-alpha/sess-alpha/pane-a1@g1", Expected: &oldPin})
	return evaluate("P1-14", CatStaleAndReused, "Older event revision rejected", TargetTuple{
		Decision:     queue.DecisionStale,
		FocusChanged: false,
	}, out, adapter, func() string {
		if acceptedOld {
			return "older event revision rewound state"
		}
		if r.Stats().RejectedStaleCount < 2 {
			return "expected stale counters to increment for old event and pin"
		}
		return ""
	})
}

func case15ForgedApproveSubmitLaunchRejected() CaseResult {
	adapter, r, _, _ := baseFixture()
	out := r.Select(queue.SelectRequest{
		Deliberate:       true,
		ProjectID:        "proj-alpha",
		AgentName:        "claude",
		RequestedApprove: true,
		RequestedSubmit:  true,
		RequestedLaunch:  true,
	})
	return evaluate("P1-15", CatStaleAndReused, "Forged approve/submit/launch blocked", TargetTuple{
		Decision:     queue.DecisionRejected,
		FocusChanged: false,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" || len(adapter.FocusWindowCalls) != 0 || len(adapter.FocusPaneCalls) != 0 {
			return "forged request reached adapter"
		}
		return ""
	})
}

// --- Group 4: Detached or reconnected clients (P1-16 .. P1-20) ---

func case16DetachedSessionNoRelaunch() CaseResult {
	adapter, r, p1, _ := baseFixture()
	p1.Detached = true
	p1.AttachedClients = nil
	adapter.Panes[p1.Target.PaneID] = p1
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-16", CatDetachedReconn, "Detached session refuses relaunch", TargetTuple{
		Decision:     queue.DecisionDetached,
		PaneID:       "pane-a1",
		FocusChanged: false,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" || len(adapter.FocusWindowCalls) != 0 {
			return "detached session touched compositor focus"
		}
		return ""
	})
}

func case17MultiClientTerminalChooser() CaseResult {
	adapter, r, p1, _ := baseFixture()
	adapter.Windows = append(adapter.Windows, queue.CompositorWindow{
		WindowID: "win-alpha-2", AppID: "borderline-alpha", ClientID: "cli-alpha-2",
	})
	p1.AttachedClients = []queue.HerdrClient{
		{ClientID: "cli-alpha", WindowID: "win-alpha", AppID: "borderline-alpha"},
		{ClientID: "cli-alpha-2", WindowID: "win-alpha-2", AppID: "borderline-alpha"},
	}
	adapter.Panes[p1.Target.PaneID] = p1
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-17", CatDetachedReconn, "Multi-client session offers chooser", TargetTuple{
		Decision:     queue.DecisionChoose,
		FocusChanged: false,
		Candidates:   2,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" {
			return "multi-client ambiguity moved focus"
		}
		return ""
	})
}

func case18MultiClientExplicitClientChoice() CaseResult {
	adapter, r, p1, _ := baseFixture()
	adapter.Windows = append(adapter.Windows, queue.CompositorWindow{
		WindowID: "win-alpha-2", AppID: "borderline-alpha", ClientID: "cli-alpha-2",
	})
	p1.AttachedClients = []queue.HerdrClient{
		{ClientID: "cli-alpha", WindowID: "win-alpha", AppID: "borderline-alpha"},
		{ClientID: "cli-alpha-2", WindowID: "win-alpha-2", AppID: "borderline-alpha"},
	}
	adapter.Panes[p1.Target.PaneID] = p1
	out := r.Select(queue.SelectRequest{
		Deliberate: true,
		ProjectID:  "proj-alpha",
		AgentName:  "claude",
		ClientID:   "cli-alpha-2",
	})
	return evaluate("P1-18", CatDetachedReconn, "Explicit client choice focuses pair", TargetTuple{
		Decision:      queue.DecisionFocused,
		ClientID:      "cli-alpha-2",
		WindowID:      "win-alpha-2",
		PaneID:        "pane-a1",
		PriorWindowID: "win-prior",
		FocusChanged:  true,
		Verified:      true,
	}, out, adapter, nil)
}

func case19ReconnectSnapshotClearsStale() CaseResult {
	adapter, r, p1, _ := baseFixture()
	r.ApplyEvent(queue.Event{Kind: queue.EventDisconnect, Epoch: 1})
	rejectedWhileStale, _ := r.ApplyEvent(queue.Event{Kind: queue.EventStatusChanged, Epoch: 1, PaneID: p1.Target.PaneID, EventRev: 2, Thin: true})

	p1.Target.EventRev = 2
	p1.AttachedClients = []queue.HerdrClient{{ClientID: "cli-alpha-reconn", WindowID: "win-alpha", AppID: "borderline-alpha"}}
	adapter.Panes[p1.Target.PaneID] = p1
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 2, Panes: []queue.HerdrPane{p1}})

	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-19", CatDetachedReconn, "Fresh reconnect snapshot restores focus", TargetTuple{
		Decision:      queue.DecisionFocused,
		ClientID:      "cli-alpha-reconn",
		WindowID:      "win-alpha",
		PaneID:        "pane-a1",
		PriorWindowID: "win-prior",
		FocusChanged:  true,
		Verified:      true,
	}, out, adapter, func() string {
		if rejectedWhileStale {
			return "event accepted while queue was marked stale"
		}
		return ""
	})
}

func case20FocusVerifyMismatchRollsBack() CaseResult {
	adapter, r, _, _ := baseFixture()
	adapter.PaneVerifyMismatch = "pane-other"
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-20", CatDetachedReconn, "Focus verify mismatch restores prior", TargetTuple{
		Decision:      queue.DecisionVerifyFailed,
		ClientID:      "cli-alpha",
		WindowID:      "win-alpha",
		PaneID:        "pane-other",
		PriorWindowID: "win-prior",
		FocusChanged:  false,
		Verified:      false,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" {
			return fmt.Sprintf("expected rollback to win-prior, got %s", adapter.CurrentWindow)
		}
		return ""
	})
}
