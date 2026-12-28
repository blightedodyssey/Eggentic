package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreMatrixTenCases(t *testing.T) {
	rep := RunRestoreMatrix(t.TempDir())
	if rep.Total != 10 {
		t.Fatalf("expected 10 Stage 2 restore cases, got %d", rep.Total)
	}
	for _, c := range rep.Cases {
		if !c.Pass {
			t.Errorf("%s (%s) FAILED: expected=%q observed=%q", c.ID, c.Name, c.Expected, c.Observed)
		}
	}
	if !rep.RestoreSafe || rep.Passed != 10 {
		t.Fatalf("expected 10/10 restore_safe=true, got %d/%d safe=%v", rep.Passed, rep.Total, rep.RestoreSafe)
	}
}

func TestSnapshotValidationRejectsUnsafeInputs(t *testing.T) {
	cases := []LayoutSnapshot{
		{SchemaVersion: 2, WorkspaceID: 1, Mode: ModeTiling},
		{SchemaVersion: 1, WorkspaceID: 0, Mode: ModeTiling},
		{SchemaVersion: 1, WorkspaceID: -99, Mode: ModeTiling}, // negative named workspace ID guard
		{SchemaVersion: 1, WorkspaceID: 1, Mode: "invalid"},
		{SchemaVersion: 1, WorkspaceID: 1, Mode: ModeTiling, Roles: []RoleSpec{{RoleID: "term"}}},
		{SchemaVersion: 1, WorkspaceID: 1, Mode: ModeTiling, Roles: []RoleSpec{
			{RoleID: "term", ProjectID: "p1", AppID: "a1"},
			{RoleID: "term", ProjectID: "p1", AppID: "a2"},
		}},
	}
	for i, s := range cases {
		if err := s.Validate(); err == nil {
			t.Errorf("case %d: expected validation error for %+v", i, s)
		}
	}
}

func TestUndoSkipsClosedWindowWithoutReopening(t *testing.T) {
	ad := NewFakeAdapter()
	ad.WindowList = []OpenWindow{
		{WindowID: "win-1", AppID: "borderline-term", ProjectID: "proj-a", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1"},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "undo-closed", ProjectID: "proj-a", WorkspaceID: 1, Mode: ModeFreeform,
		Roles: []RoleSpec{{RoleID: "terminal", ProjectID: "proj-a", AppID: "borderline-term"}},
	}
	eng := NewEngine(ad)
	if _, err := eng.Apply(snap, ApplyOptions{DryRun: false}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	// Simulate user closing win-1 before Undo.
	ad.WindowList = nil
	res, err := eng.Undo()
	if err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if !res.Undone || res.SkippedClosed != 1 || res.RestoredWindows != 0 || len(ad.WindowList) != 0 {
		t.Fatalf("expected closed window skipped without reopen, got %+v (windows=%d)", res, len(ad.WindowList))
	}
}

type fakeWorkspaceRunner struct {
	invocations []string
	legacyHypr  bool
	monitors    []hyprMonitorWire
	clients     []hyprClientWire
}

func (f *fakeWorkspaceRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	cmd := name + " " + strings.Join(args, " ")
	f.invocations = append(f.invocations, cmd)
	switch name {
	case "hyprctl":
		if len(args) >= 2 && args[0] == "monitors" && args[1] == "-j" {
			mons := f.monitors
			if len(mons) == 0 {
				mons = []hyprMonitorWire{
					{ID: 0, Name: "eDP-1", X: 0, Y: 0, Width: 3840, Height: 2160, Scale: 2.0, Focused: true, Reserved: [4]int{0, 30, 0, 0}},
				}
			}
			return json.Marshal(mons)
		}
		if len(args) >= 2 && args[0] == "clients" && args[1] == "-j" {
			clients := f.clients
			if len(clients) == 0 {
				clients = []hyprClientWire{
					{Address: "0x55a001", Class: "borderline-term", Floating: false, Monitor: 0, At: [2]int{0, 30}, Size: [2]int{960, 1050}, Workspace: struct{ ID int `json:"id"` }{ID: 1}},
				}
			}
			return json.Marshal(clients)
		}
		if len(args) >= 2 && args[0] == "eval" {
			return []byte("ok\n"), nil
		}
		if len(args) >= 2 && args[0] == "dispatch" {
			if f.legacyHypr && strings.HasPrefix(args[1], "hl.dsp.") {
				return nil, fmt.Errorf("legacy hyprland")
			}
			return []byte("ok\n"), nil
		}
	case "omarchy-hyprland-workspace-layout-current":
		return []byte("dwindle\n"), nil
	case "omarchy-shell":
		return []byte("ok\n"), nil
	}
	return nil, fmt.Errorf("unexpected command: %s", cmd)
}

func TestLiveAdapterReadAndLuaDispatch(t *testing.T) {
	runner := &fakeWorkspaceRunner{}
	ad := NewLiveAdapter(runner)

	mons, err := ad.Monitors()
	if err != nil || len(mons) != 1 {
		t.Fatalf("Monitors: %v (%+v)", err, mons)
	}
	// 3840x2160 at 2.0 scale with top reserved 30 => 1920x1050 work area at (0,30).
	wantWA := PixelRect{X: 0, Y: 30, W: 1920, H: 1050}
	if mons[0].WorkArea != wantWA || !mons[0].Primary {
		t.Fatalf("expected workArea=%+v primary=true, got %+v", wantWA, mons[0])
	}

	mode, err := ad.WorkspaceMode(1)
	if err != nil || mode != ModeTiling {
		t.Fatalf("expected ModeTiling from dwindle, got %q (%v)", mode, err)
	}
	if err := ad.SetWorkspaceMode(1, ModeFreeform); err != nil {
		t.Fatalf("SetWorkspaceMode: %v", err)
	}
	if err := ad.PlaceFloating("0x55a001", "eDP-1", PixelRect{X: 100, Y: 60, W: 800, H: 700}); err != nil {
		t.Fatalf("PlaceFloating: %v", err)
	}
	if err := ad.PlaceFloating("bad-addr", "eDP-1", PixelRect{X: 0, Y: 0, W: 100, H: 100}); err == nil {
		t.Fatal("expected invalid window address rejection")
	}

	// Verify zero close/exec commands were ever issued.
	for _, c := range runner.invocations {
		if strings.Contains(c, "close") || strings.Contains(c, "exec") {
			t.Fatalf("forbidden command invoked by live workspace adapter: %q", c)
		}
	}

	// Verify legacy Hyprland fallback works cleanly.
	runner.legacyHypr = true
	if err := ad.PlaceFloating("0x55a001", "eDP-1", PixelRect{X: 100, Y: 60, W: 800, H: 700}); err != nil {
		t.Fatalf("expected legacy Hyprland fallback to succeed, got %v", err)
	}
	if err := ad.MoveWindowToWorkspace("0x55a001", 2); err != nil {
		t.Fatalf("expected legacy MoveWindowToWorkspace fallback to succeed, got %v", err)
	}
	if err := ad.SetTileRatio("0x55a001", 0.6); err != nil {
		t.Fatalf("expected legacy SetTileRatio fallback to succeed, got %v", err)
	}
}

func TestLiveAdapterHypr057MoveAndTileRatioDispatch(t *testing.T) {
	runner := &fakeWorkspaceRunner{}
	ad := NewLiveAdapter(runner)

	if err := ad.SetWorkspaceMode(3, ModeTiling); err != nil {
		t.Fatalf("SetWorkspaceMode: %v", err)
	}
	if err := ad.MoveWindowToWorkspace("0x55a001", 3); err != nil {
		t.Fatalf("MoveWindowToWorkspace: %v", err)
	}
	if err := ad.SetTileRatio("0x55a001", 0.42); err != nil {
		t.Fatalf("SetTileRatio: %v", err)
	}

	joined := strings.Join(runner.invocations, "\n")
	wantSubstrings := []string{
		`hyprctl eval o.workspace_mode({ workspace = "3", mode = "dwindle" })`,
		`omarchy-shell -q omarchy.workspaces refresh`,
		`omarchy-shell -q omarchy.dock refresh`,
		`hyprctl dispatch hl.dsp.window.move({ workspace = "3", follow = false, window = "address:0x55a001" })`,
		`hyprctl dispatch hl.dsp.focus({ window = "address:0x55a001" })`,
		`hyprctl dispatch hl.dsp.layout("splitratio exact 0.42")`,
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(joined, want) {
			t.Errorf("expected invocation containing %q\ngot:\n%s", want, joined)
		}
	}
}

func TestLiveAdapterWindowsMapsNonContiguousMonitorIDs(t *testing.T) {
	runner := &fakeWorkspaceRunner{
		monitors: []hyprMonitorWire{
			{ID: 0, Name: "eDP-1", Width: 3840, Height: 2160, Scale: 2.0, Focused: true},
			{ID: 3, Name: "DP-2", X: 1920, Width: 2560, Height: 1440, Scale: 1.0},
		},
		clients: []hyprClientWire{
			{Address: "0x55a010", Class: "borderline-term", Monitor: 3, Workspace: struct{ ID int `json:"id"` }{ID: 2}},
		},
	}
	ad := NewLiveAdapter(runner)
	wins, err := ad.Windows()
	if err != nil {
		t.Fatalf("Windows: %v", err)
	}
	if len(wins) != 1 || wins[0].MonitorID != "DP-2" {
		t.Fatalf("expected MonitorID=DP-2 for non-contiguous Hyprland monitor ID 3, got %+v", wins)
	}
}

type failingTileRatioAdapter struct {
	*FakeAdapter
}

func (f *failingTileRatioAdapter) SetTileRatio(string, float64) error {
	return fmt.Errorf("compositor rejected splitratio")
}

func TestEngineApplyTreatsTileRatioErrorAsBestEffortWarning(t *testing.T) {
	base := NewFakeAdapter()
	base.WindowList = []OpenWindow{
		{WindowID: "win-1", AppID: "borderline-term", ProjectID: "proj-a", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1"},
	}
	ad := &failingTileRatioAdapter{FakeAdapter: base}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "tile-warn", ProjectID: "proj-a", WorkspaceID: 1, Mode: ModeTiling,
		Roles: []RoleSpec{{RoleID: "terminal", ProjectID: "proj-a", AppID: "borderline-term", TileRatio: 0.4}},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false})
	if err != nil {
		t.Fatalf("expected tile ratio error to be best-effort non-fatal, got error: %v", err)
	}
	if !res.Applied || !res.UndoAvailable || len(res.Warnings) != 1 {
		t.Fatalf("expected Applied=true UndoAvailable=true 1 warning, got %+v", res)
	}
}

func TestPersistedSingleUndoAcrossEnginesClosedAndUnexpectedWindows(t *testing.T) {
	undoPath := filepath.Join(t.TempDir(), "state", "borderline-panel", "last-undo.json")

	ad := NewFakeAdapter()
	ad.Modes[2] = ModeTiling
	ad.WindowList = []OpenWindow{
		{WindowID: "win-1", AppID: "borderline-term", ProjectID: "proj-a", RoleID: "terminal", WorkspaceID: 2, MonitorID: "eDP-1", Floating: true, Rect: PixelRect{X: 10, Y: 40, W: 500, H: 400}},
		{WindowID: "win-2", AppID: "borderline-notes", ProjectID: "proj-a", RoleID: "notes", WorkspaceID: 2, MonitorID: "eDP-1", Floating: true, Rect: PixelRect{X: 520, Y: 40, W: 500, H: 400}},
	}

	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "u1-persist", ProjectID: "proj-a", WorkspaceID: 2, Mode: ModeFreeform,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-a", AppID: "borderline-term", NormRect: &NormRect{X: 0, Y: 0, W: 0.5, H: 0.8}},
			{RoleID: "notes", ProjectID: "proj-a", AppID: "borderline-notes", NormRect: &NormRect{X: 0.5, Y: 0, W: 0.5, H: 0.8}},
		},
	}

	// Dry-run must NOT create an undo file.
	eng1 := NewEngine(ad)
	eng1.SetUndoPath(undoPath)
	if _, err := eng1.Apply(snap, ApplyOptions{DryRun: true}); err != nil {
		t.Fatalf("DryRun Apply: %v", err)
	}
	if _, err := os.Stat(undoPath); !os.IsNotExist(err) {
		t.Fatalf("expected dry-run not to persist undo file, stat err=%v", err)
	}

	// Real Apply persists the single Undo record atomically.
	res, err := eng1.Apply(snap, ApplyOptions{DryRun: false})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !res.Applied || !res.UndoAvailable {
		t.Fatalf("expected Applied=true UndoAvailable=true, got %+v", res)
	}
	if _, err := os.Stat(undoPath); err != nil {
		t.Fatalf("expected persisted undo file at %s: %v", undoPath, err)
	}

	// Simulate user closing win-2 and opening an unexpected music app before Undo
	// in a brand-new Engine instance (simulating a separate CLI invocation).
	ad.WindowList = []OpenWindow{
		ad.WindowList[0],
		{WindowID: "win-music", AppID: "spotify", WorkspaceID: 2, MonitorID: "eDP-1"},
	}

	eng2 := NewEngine(ad)
	eng2.SetUndoPath(undoPath)
	if !eng2.HasUndo() {
		t.Fatal("expected new Engine instance to see persisted undo record")
	}
	u1, err := eng2.Undo()
	if err != nil {
		t.Fatalf("Undo 1: %v", err)
	}
	if !u1.Undone || u1.RestoredMode != ModeTiling || u1.RestoredWindows != 1 || u1.SkippedClosed != 1 {
		t.Fatalf("unexpected undo result: %+v", u1)
	}
	// Unexpected app must remain untouched and closed win-2 must not be reopened.
	if len(ad.WindowList) != 2 || ad.WindowList[1].WindowID != "win-music" {
		t.Fatalf("expected unexpected window preserved and closed window not reopened, got %+v", ad.WindowList)
	}
	if ad.WindowList[0].Rect != (PixelRect{X: 10, Y: 40, W: 500, H: 400}) {
		t.Fatalf("expected win-1 prior rect restored, got %+v", ad.WindowList[0].Rect)
	}
	// Undo file must be consumed (one-shot).
	if _, err := os.Stat(undoPath); !os.IsNotExist(err) {
		t.Fatalf("expected undo file to be consumed after one-shot Undo, stat err=%v", err)
	}
	if eng2.HasUndo() {
		t.Fatal("expected HasUndo=false after one-shot consumption")
	}

	// Second Undo in a third Engine instance must cleanly report Undone=false.
	eng3 := NewEngine(ad)
	eng3.SetUndoPath(undoPath)
	u2, err := eng3.Undo()
	if err != nil {
		t.Fatalf("Undo 2: %v", err)
	}
	if u2.Undone {
		t.Fatalf("expected second Undo to be no-op, got %+v", u2)
	}
}

func TestDefaultUndoPathUsesXDGStateHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	got, err := DefaultUndoPath()
	if err != nil {
		t.Fatalf("DefaultUndoPath: %v", err)
	}
	want := filepath.Join(dir, "borderline-panel", "last-undo.json")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestUndoScopesStrictlyToTargetWorkspaceAndTouchedWindows(t *testing.T) {
	ad := NewFakeAdapter()
	ad.Modes[9] = ModeScrolling
	ad.WindowList = []OpenWindow{
		{WindowID: "win-other-1", AppID: "browser", WorkspaceID: 1, MonitorID: "eDP-1"},
		{WindowID: "win-other-3", AppID: "editor", WorkspaceID: 3, MonitorID: "eDP-1"},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "empty-ws9", ProjectID: "u2", WorkspaceID: 9, Mode: ModeFreeform,
		Roles: []RoleSpec{{RoleID: "term", ProjectID: "u2", AppID: "eggentic.u2.missing", Optional: true}},
	}
	eng := NewEngine(ad)
	if _, err := eng.Apply(snap, ApplyOptions{DryRun: false}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	u, err := eng.Undo()
	if err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if !u.Undone || u.RestoredMode != ModeScrolling || u.RestoredWindows != 0 || u.SkippedClosed != 0 {
		t.Fatalf("expected Undo on empty ws9 to touch 0 unrelated windows, got %+v", u)
	}
}
