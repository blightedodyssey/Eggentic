package queue

import "testing"

func TestBlockedEventDoesNotImplyApprovalAndNeverStealsFocus(t *testing.T) {
	adapter := NewFakeAdapter("win-notes")
	adapter.Windows = []CompositorWindow{
		{WindowID: "win-notes", AppID: "notes-app", Title: "Notes"},
		{WindowID: "win-forge", AppID: "borderline-forge", Title: "Forge Terminal", ClientID: "cli-1"},
	}
	pane := HerdrPane{
		Target: TargetIdentity{
			MachineID:  "node-fixture",
			ProjectID:  "proj-forge",
			SessionID:  "sess-1",
			PaneID:     "pane-1",
			ProcessGen: 1,
			EventRev:   1,
			AgentName:  "claude",
			AppID:      "borderline-forge",
		},
		State:           StateWorking,
		Summary:         "Running unit checks",
		Source:          "herdr.snapshot",
		AttachedClients: []HerdrClient{{ClientID: "cli-1", WindowID: "win-forge", AppID: "borderline-forge"}},
	}
	adapter.Panes["pane-1"] = pane

	r := NewReducer(adapter)
	if err := r.ApplySnapshot(Snapshot{Epoch: 1, Panes: []HerdrPane{pane}}); err != nil {
		t.Fatalf("ApplySnapshot failed: %v", err)
	}

	// Simulate a thin blocked event (pane ID only); update live pane first.
	pane.State = StateBlocked
	pane.Summary = "Clarifying question about test target"
	pane.Target.EventRev = 2
	adapter.Panes["pane-1"] = pane

	ok, reason := r.ApplyEvent(Event{
		Kind:     EventStatusChanged,
		Epoch:    1,
		PaneID:   "pane-1",
		EventRev: 2,
		Thin:     true,
	})
	if !ok {
		t.Fatalf("expected thin event reconciliation to succeed, got: %s", reason)
	}
	if adapter.CurrentWindow != "win-notes" {
		t.Fatalf("inbound event stole focus: active window=%s", adapter.CurrentWindow)
	}

	items := r.Items()
	if len(items) != 1 {
		t.Fatalf("expected 1 queue item, got %d", len(items))
	}
	if items[0].State != StateBlocked {
		t.Fatalf("expected blocked state, got %s", items[0].State)
	}
	if items[0].TrustedStructuredApproval {
		t.Fatalf("blocked state must never imply approval without trusted structured source")
	}

	// Deliberate selection focuses exact window + pane and records prior window.
	out := r.Select(SelectRequest{Deliberate: true, ItemID: items[0].ID})
	if out.Decision != DecisionFocused || !out.Verified {
		t.Fatalf("expected verified focus, got %+v", out)
	}
	if out.IsApproval {
		t.Fatalf("focus outcome falsely reported approval")
	}
	if out.WindowID != "win-forge" || out.PaneID != "pane-1" || out.ClientID != "cli-1" {
		t.Fatalf("unexpected focus target: %+v", out)
	}

	back := r.Back()
	if back.Decision != DecisionReturned || !back.Verified || back.WindowID != "win-notes" {
		t.Fatalf("expected verified return to win-notes, got %+v", back)
	}
	if adapter.SideEffects != (SideEffectCounts{}) {
		t.Fatalf("unexpected side effects: %+v", adapter.SideEffects)
	}
}
