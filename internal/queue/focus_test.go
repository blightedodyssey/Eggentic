package queue

import (
	"errors"
	"testing"
)

// away has the person go to a third window while a click is on its way.
type away struct{ *FakeAdapter }

func (a away) FocusPane(string, string) error {
	a.CurrentWindow = "third"
	return ErrNotFound
}

// elsewhere says that the focus is on its way, and it never gets there.
type elsewhere struct{ *FakeAdapter }

func (elsewhere) FocusWindow(string) error { return nil }

// hangs has an app that is there, and can't be read.
type hangs struct{ *FakeAdapter }

func (hangs) ReadPane(string) (HerdrPane, error) { return HerdrPane{}, errors.New("it hangs") }

func clickable() (*FakeAdapter, HerdrPane) {
	a := NewFakeAdapter("notes")
	a.Windows = []CompositorWindow{
		{WindowID: "notes", AppID: "notes", StableID: "1"},
		{WindowID: "agents", AppID: "agents", StableID: "2"},
		{WindowID: "third", AppID: "third", StableID: "3"},
	}
	p := HerdrPane{
		Target:          TargetIdentity{ProjectID: "site", SessionID: "s", PaneID: "s/1", ProcessGen: 1, AgentName: "Claude"},
		State:           StateBlocked,
		AttachedClients: []HerdrClient{{ClientID: "s", WindowID: "agents"}},
	}
	a.Panes[p.Target.PaneID] = p
	return a, p
}

func TestFailedClickLeavesWhoeverWentElsewhere(t *testing.T) {
	for _, moved := range []bool{false, true} {
		a, p := clickable()
		a.FailFocusPane = true
		var adapter FocusAdapter = a
		want := "notes"
		if moved {
			adapter, want = away{a}, "third"
		}
		r := NewReducer(adapter)
		if err := r.ApplySnapshot(Snapshot{Epoch: 1, Panes: []HerdrPane{p}}); err != nil {
			t.Fatal(err)
		}
		out := r.Select(SelectRequest{Deliberate: true, ItemID: r.Items()[0].ID})
		if out.Decision != DecisionVerifyFailed || a.CurrentWindow != want {
			t.Errorf("moved %t: %s, and the person is in %q instead of %q", moved, out.Decision, a.CurrentWindow, want)
		}
	}
}

func TestBackKnowsAWindowWithAReusedNumber(t *testing.T) {
	for name, now := range map[string]CompositorWindow{
		"another program":              {WindowID: "notes", AppID: "browser", StableID: "4"},
		"another of the same":          {WindowID: "notes", AppID: "notes", StableID: "4"},
		"another, without a stable ID": {WindowID: "notes", AppID: "browser"},
		"":                             {WindowID: "notes", AppID: "notes", StableID: "1", Title: "Another title"},
	} {
		a, p := clickable()
		r := NewReducer(a)
		if err := r.ApplySnapshot(Snapshot{Epoch: 1, Panes: []HerdrPane{p}}); err != nil {
			t.Fatal(err)
		}
		if out := r.Select(SelectRequest{Deliberate: true, ItemID: r.Items()[0].ID}); !out.Verified {
			t.Fatal(out.Reason)
		}
		a.Windows[0] = now
		want, at := DecisionPriorClosed, "agents"
		if name == "" {
			want, at = DecisionReturned, "notes"
		}
		if out := r.Back(); out.Decision != want || a.CurrentWindow != at {
			t.Errorf("%q: %s, and the person is in %q", name, out.Decision, a.CurrentWindow)
		}
	}
}

// It counts only when the compositor says that the window has the keyboard.
func TestClickThatGetsNowhere(t *testing.T) {
	a, p := clickable()
	for want, adapter := range map[DecisionKind]FocusAdapter{DecisionVerifyFailed: elsewhere{a}, DecisionUnavailable: hangs{a}} {
		r := NewReducer(adapter)
		if err := r.ApplySnapshot(Snapshot{Epoch: 1, Panes: []HerdrPane{p}}); err != nil {
			t.Fatal(err)
		}
		if out := r.Select(SelectRequest{Deliberate: true, ItemID: r.Items()[0].ID}); out.Decision != want || out.Verified || r.Prior().Valid {
			t.Errorf("%s instead of %s: %+v", out.Decision, want, out)
		}
	}
}

// Who comes from an empty workspace has no window to go back to, and an older
// one would be wrong.
func TestNoWayBackToAnEmptyWorkspace(t *testing.T) {
	a, p := clickable()
	r := NewReducer(a)
	if err := r.ApplySnapshot(Snapshot{Epoch: 1, Panes: []HerdrPane{p}}); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"notes", ""} {
		a.CurrentWindow = from
		if out := r.Select(SelectRequest{Deliberate: true, ItemID: r.Items()[0].ID}); !out.Verified || r.Prior().WindowID != from || r.Prior().Valid != (from != "") {
			t.Errorf("from %q: %+v, and back to %+v", from, out, r.Prior())
		}
	}
}
