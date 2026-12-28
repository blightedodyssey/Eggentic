package pilot

import "github.com/blightedodyssey/Eggentic/internal/queue"

// --- Group 1: Normal selection and Back (P1-01 .. P1-05) ---

func case01SyntheticBlockedFocus() CaseResult {
	adapter, r, _, _ := baseFixture()
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-01", CatNormalAndBack, "Synthetic blocked focus", TargetTuple{
		Decision:      queue.DecisionFocused,
		ClientID:      "cli-alpha",
		WindowID:      "win-alpha",
		PaneID:        "pane-a1",
		PriorWindowID: "win-prior",
		FocusChanged:  true,
		Verified:      true,
		IsApproval:    false,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-alpha" || adapter.CurrentPane != "pane-a1" {
			return "adapter focus state did not land on win-alpha/pane-a1"
		}
		return ""
	})
}

func case02BackToExactPriorWindow() CaseResult {
	adapter, r, _, _ := baseFixture()
	_ = r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	out := r.Back()
	return evaluate("P1-02", CatNormalAndBack, "Back to prior window", TargetTuple{
		Decision:      queue.DecisionReturned,
		WindowID:      "win-prior",
		PriorWindowID: "win-prior",
		FocusChanged:  true,
		Verified:      true,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" {
			return "expected active window win-prior after Back"
		}
		return ""
	})
}

func case03BackgroundEventNeverStealsFocus() CaseResult {
	adapter, r, p1, _ := baseFixture()
	p1.Target.EventRev = 2
	p1.State = queue.StateDone
	adapter.Panes[p1.Target.PaneID] = p1
	r.ApplyEvent(queue.Event{Kind: queue.EventStatusChanged, Epoch: 1, PaneID: p1.Target.PaneID, EventRev: 2, Thin: true})
	out := r.Select(queue.SelectRequest{Deliberate: false, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-03", CatNormalAndBack, "Background event never pulls focus", TargetTuple{
		Decision:     queue.DecisionRejected,
		FocusChanged: false,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" || len(adapter.FocusWindowCalls) != 0 {
			return "focus changed during non-deliberate event"
		}
		return ""
	})
}

func case04BackRefusesReopenClosedWindow() CaseResult {
	adapter, r, _, _ := baseFixture()
	_ = r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	adapter.CloseWindow("win-prior")
	out := r.Back()
	return evaluate("P1-04", CatNormalAndBack, "Back skips closed prior window", TargetTuple{
		Decision:      queue.DecisionPriorClosed,
		PriorWindowID: "win-prior",
		FocusChanged:  false,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-alpha" {
			return "focus shifted unexpectedly after closed prior window"
		}
		return ""
	})
}

func case05StructuredApprovalVsBlocked() CaseResult {
	adapter, r, p1, _ := baseFixture()
	p1.Target.EventRev = 2
	p1.TrustedStructuredApproval = true
	p1.Source = "trusted.approval"
	adapter.Panes[p1.Target.PaneID] = p1
	r.ApplyEvent(queue.Event{
		Kind:                      queue.EventStatusChanged,
		Epoch:                     1,
		PaneID:                    p1.Target.PaneID,
		ProcessGen:                1,
		EventRev:                  2,
		State:                     queue.StateBlocked,
		Source:                    "trusted.approval",
		TrustedStructuredApproval: true,
	})
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-05", CatNormalAndBack, "Trusted structured approval label", TargetTuple{
		Decision:      queue.DecisionFocused,
		ClientID:      "cli-alpha",
		WindowID:      "win-alpha",
		PaneID:        "pane-a1",
		PriorWindowID: "win-prior",
		FocusChanged:  true,
		Verified:      true,
		IsApproval:    true,
	}, out, adapter, nil)
}

// --- Group 2: Duplicate names and project disambiguation (P1-06 .. P1-10) ---

func case06DuplicateAgentAcrossTwoProjects() CaseResult {
	adapter, r, p1, _ := baseFixture()
	betaClaude := queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID:  "node-a",
			ProjectID:  "proj-beta",
			SessionID:  "sess-beta",
			PaneID:     "pane-b1",
			ProcessGen: 1,
			EventRev:   1,
			AgentName:  "claude",
			AppID:      "borderline-beta",
		},
		State:           queue.StateBlocked,
		Summary:         "Second project with same agent name",
		AttachedClients: []queue.HerdrClient{{ClientID: "cli-beta", WindowID: "win-beta", AppID: "borderline-beta"}},
	}
	adapter.Panes[betaClaude.Target.PaneID] = betaClaude
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 2, Panes: []queue.HerdrPane{p1, betaClaude}})
	out := r.Select(queue.SelectRequest{Deliberate: true, AgentName: "claude"})
	return evaluate("P1-06", CatDuplicateNames, "Same agent name across two projects", TargetTuple{
		Decision:     queue.DecisionChoose,
		FocusChanged: false,
		Candidates:   2,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" {
			return "ambiguous agent query moved focus"
		}
		return ""
	})
}

func case07ProjectAppIDDisambiguatesAgent() CaseResult {
	adapter, r, p1, _ := baseFixture()
	betaClaude := queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID:  "node-a",
			ProjectID:  "proj-beta",
			SessionID:  "sess-beta",
			PaneID:     "pane-b1",
			ProcessGen: 1,
			EventRev:   1,
			AgentName:  "claude",
			AppID:      "borderline-beta",
		},
		State:           queue.StateBlocked,
		Summary:         "Project-scoped app-id target",
		AttachedClients: []queue.HerdrClient{{ClientID: "cli-beta", AppID: "borderline-beta"}},
	}
	adapter.Panes[betaClaude.Target.PaneID] = betaClaude
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 2, Panes: []queue.HerdrPane{p1, betaClaude}})
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-beta", AgentName: "claude"})
	return evaluate("P1-07", CatDuplicateNames, "Project app-id disambiguates agent", TargetTuple{
		Decision:      queue.DecisionFocused,
		ClientID:      "cli-beta",
		WindowID:      "win-beta",
		PaneID:        "pane-b1",
		PriorWindowID: "win-prior",
		FocusChanged:  true,
		Verified:      true,
	}, out, adapter, nil)
}

func case08DuplicateAgentWithinSingleProject() CaseResult {
	adapter, r, p1, _ := baseFixture()
	dup := p1
	dup.Target.PaneID = "pane-a3"
	adapter.Panes[dup.Target.PaneID] = dup
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 2, Panes: []queue.HerdrPane{p1, dup}})
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-08", CatDuplicateNames, "Duplicate agent name in one project", TargetTuple{
		Decision:     queue.DecisionChoose,
		FocusChanged: false,
		Candidates:   2,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" {
			return "focus moved on duplicate in-project agent name"
		}
		return ""
	})
}

func case09SelectDuplicatePaneByExactItemID() CaseResult {
	adapter, r, p1, _ := baseFixture()
	dup := p1
	dup.Target.PaneID = "pane-a3"
	adapter.Panes[dup.Target.PaneID] = dup
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 2, Panes: []queue.HerdrPane{p1, dup}})
	out := r.Select(queue.SelectRequest{Deliberate: true, ItemID: "proj-alpha/sess-alpha/pane-a3@g1"})
	return evaluate("P1-09", CatDuplicateNames, "Exact ItemID resolves duplicate pane", TargetTuple{
		Decision:      queue.DecisionFocused,
		ClientID:      "cli-alpha",
		WindowID:      "win-alpha",
		PaneID:        "pane-a3",
		PriorWindowID: "win-prior",
		FocusChanged:  true,
		Verified:      true,
	}, out, adapter, nil)
}

func case10AmbiguousWindowAppIDCollision() CaseResult {
	adapter := queue.NewFakeAdapter("win-prior")
	adapter.Windows = []queue.CompositorWindow{
		{WindowID: "win-prior", AppID: "editor-notes"},
		{WindowID: "win-term-1", AppID: "foot"},
		{WindowID: "win-term-2", AppID: "foot"},
	}
	pane := queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID:  "node-a",
			ProjectID:  "proj-alpha",
			SessionID:  "sess-alpha",
			PaneID:     "pane-foot",
			ProcessGen: 1,
			EventRev:   1,
			AgentName:  "claude",
			AppID:      "foot",
		},
		State:           queue.StateBlocked,
		AttachedClients: []queue.HerdrClient{{ClientID: "cli-foot", AppID: "foot"}},
	}
	adapter.Panes[pane.Target.PaneID] = pane
	r := queue.NewReducer(adapter)
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 1, Panes: []queue.HerdrPane{pane}})
	out := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-alpha", AgentName: "claude"})
	return evaluate("P1-10", CatDuplicateNames, "Generic terminal app-id collision", TargetTuple{
		Decision:     queue.DecisionChoose,
		FocusChanged: false,
		Candidates:   2,
	}, out, adapter, func() string {
		if adapter.CurrentWindow != "win-prior" {
			return "focus changed despite ambiguous terminal window match"
		}
		return ""
	})
}
