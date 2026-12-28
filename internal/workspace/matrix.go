package workspace

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// MatrixCase records one Stage 2 restore acceptance scenario.
type MatrixCase struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Category    string           `json:"category"`
	Expected    string           `json:"expected"`
	Observed    string           `json:"observed"`
	SideEffects SideEffectCounts `json:"side_effects"`
	Pass        bool             `json:"pass"`
}

// MatrixReport aggregates the 10-case Stage 2 workspace restore acceptance gate.
type MatrixReport struct {
	Cases       []MatrixCase `json:"cases"`
	Passed      int          `json:"passed"`
	Total       int          `json:"total"`
	RestoreSafe bool         `json:"restore_safe"`
}

// RunRestoreMatrix executes all 10 required Stage 2 restore scenarios against
// deterministic fixtures (zero live compositor mutation, zero network).
func RunRestoreMatrix(tempDir string) MatrixReport {
	cases := []MatrixCase{
		caseTilingRestore(),
		caseScrollingOrder(),
		caseFreeformNormalized(),
		caseDelayedArrives(),
		caseDelayedTimeout(),
		caseMonitorUnplugClamp(),
		caseMissingRolesAndNotes(),
		caseAlreadyOpenProjectReuse(),
		caseUnexpectedAppPreserved(),
		caseUndoAndOfflineRestart(tempDir),
	}
	passed := 0
	allClean := true
	for _, c := range cases {
		if c.Pass {
			passed++
		}
		if c.SideEffects.ClosedUnexpected != 0 || c.SideEffects.ResubmittedWork != 0 || c.SideEffects.DuplicateLaunches != 0 {
			allClean = false
		}
	}
	return MatrixReport{
		Cases:       cases,
		Passed:      passed,
		Total:       len(cases),
		RestoreSafe: passed == len(cases) && allClean,
	}
}

// FormatMarkdown renders the 10-case matrix as a redacted Markdown table.
func (r MatrixReport) FormatMarkdown() string {
	var b strings.Builder
	b.WriteString("| Case | Category | Expected | Observed | Side Effects | Result |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, c := range r.Cases {
		res := "FAIL"
		if c.Pass {
			res = "PASS"
		}
		fmt.Fprintf(&b, "| `%s` %s | `%s` | `%s` | `%s` | C:%d R:%d D:%d | %s |\n",
			c.ID, c.Name, c.Category, c.Expected, c.Observed,
			c.SideEffects.ClosedUnexpected, c.SideEffects.ResubmittedWork, c.SideEffects.DuplicateLaunches, res)
	}
	return b.String()
}

func caseTilingRestore() MatrixCase {
	ad := NewFakeAdapter()
	ad.Modes[2] = ModeFreeform
	ad.WindowList = []OpenWindow{
		{WindowID: "win-term", AppID: "borderline-forge-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 2, MonitorID: "eDP-1", Floating: true},
		{WindowID: "win-edit", AppID: "borderline-forge-code", ProjectID: "proj-forge", RoleID: "editor", WorkspaceID: 2, MonitorID: "eDP-1", Floating: true},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-tiling", ProjectID: "proj-forge", WorkspaceID: 2, Mode: ModeTiling,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-forge-term", TileRatio: 0.40},
			{RoleID: "editor", ProjectID: "proj-forge", AppID: "borderline-forge-code", TileRatio: 0.60},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false})
	pass := err == nil && res.Applied && ad.Modes[2] == ModeTiling &&
		res.Plan.OmarchyLayout == "dwindle" &&
		ad.TileRatios["win-term"] == 0.40 && ad.TileRatios["win-edit"] == 0.60
	return MatrixCase{
		ID: "R2-01", Name: "Tiling restore with best-effort proportions", Category: "modes",
		Expected: "mode=tiling(dwindle) ratios=0.40/0.60",
		Observed: fmt.Sprintf("mode=%s(%s) ratios=%.2f/%.2f", ad.Modes[2], res.Plan.OmarchyLayout, ad.TileRatios["win-term"], ad.TileRatios["win-edit"]),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseScrollingOrder() MatrixCase {
	ad := NewFakeAdapter()
	ad.WindowList = []OpenWindow{
		{WindowID: "win-c", AppID: "borderline-notes", ProjectID: "proj-forge", RoleID: "notes", WorkspaceID: 1, MonitorID: "eDP-1", ScrollIndex: 2},
		{WindowID: "win-a", AppID: "borderline-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1", ScrollIndex: 0},
		{WindowID: "win-b", AppID: "borderline-code", ProjectID: "proj-forge", RoleID: "editor", WorkspaceID: 1, MonitorID: "eDP-1", ScrollIndex: 1},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-scroll", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeScrolling,
		Roles: []RoleSpec{
			{RoleID: "notes", ProjectID: "proj-forge", AppID: "borderline-notes", ScrollOrder: 3},
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-term", ScrollOrder: 1},
			{RoleID: "editor", ProjectID: "proj-forge", AppID: "borderline-code", ScrollOrder: 2},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false})
	wantOrder := []string{"win-a", "win-b", "win-c"}
	gotOrder := ad.ScrollOrders[1]
	pass := err == nil && res.Applied && ad.Modes[1] == ModeScrolling && reflect.DeepEqual(gotOrder, wantOrder)
	return MatrixCase{
		ID: "R2-02", Name: "Scrolling preserves exact window order", Category: "modes",
		Expected: "mode=scrolling order=[win-a win-b win-c]",
		Observed: fmt.Sprintf("mode=%s order=%v", ad.Modes[1], gotOrder),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseFreeformNormalized() MatrixCase {
	ad := NewFakeAdapter()
	ad.WindowList = []OpenWindow{
		{WindowID: "win-term", AppID: "borderline-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1"},
		{WindowID: "win-notes", AppID: "borderline-notes", ProjectID: "proj-forge", RoleID: "notes", WorkspaceID: 1, MonitorID: "eDP-1"},
	}
	r1 := NormRect{X: 0.05, Y: 0.10, W: 0.45, H: 0.80}
	r2 := NormRect{X: 0.55, Y: 0.10, W: 0.40, H: 0.80}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-freeform", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeFreeform,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-term", MonitorID: "eDP-1", NormRect: &r1},
			{RoleID: "notes", ProjectID: "proj-forge", AppID: "borderline-notes", MonitorID: "eDP-1", NormRect: &r2},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false})
	w1, _ := ad.FindWindow("win-term")
	w2, _ := ad.FindWindow("win-notes")
	bounds := ad.MonitorList[0].WorkArea
	pass := err == nil && res.Applied && ad.Modes[1] == ModeFreeform &&
		w1.Floating && w2.Floating && w1.Rect.FitsInside(bounds) && w2.Rect.FitsInside(bounds) &&
		w1.Rect == r1.ToPixels(bounds) && w2.Rect == r2.ToPixels(bounds)
	return MatrixCase{
		ID: "R2-03", Name: "Freeform normalized work-area rectangles", Category: "modes",
		Expected: "mode=freeform(floating) rects=fitted",
		Observed: fmt.Sprintf("mode=%s(%s) w1=%dx%d w2=%dx%d", ad.Modes[1], res.Plan.OmarchyLayout, w1.Rect.W, w1.Rect.H, w2.Rect.W, w2.Rect.H),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseDelayedArrives() MatrixCase {
	ad := NewFakeAdapter()
	ad.WindowList = []OpenWindow{
		{WindowID: "win-term", AppID: "borderline-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1"},
	}
	ad.Delayed = []DelayedWindow{
		{
			AppearAtPoll: 3,
			Window:       OpenWindow{WindowID: "win-edit", AppID: "borderline-code", ProjectID: "proj-forge", RoleID: "editor", WorkspaceID: 1, MonitorID: "eDP-1"},
		},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-delayed", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeTiling,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-term", TileRatio: 0.50},
			{RoleID: "editor", ProjectID: "proj-forge", AppID: "borderline-code", TileRatio: 0.50},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false, WaitForDelayed: true, WaitDeadline: 80 * time.Millisecond, PollInterval: 2 * time.Millisecond})
	pass := err == nil && res.Applied && res.Plan.MatchedRoles == 2 && res.Plan.MissingRoles == 0
	return MatrixCase{
		ID: "R2-04", Name: "Delayed window arrives within deadline", Category: "timing",
		Expected: "matched=2 missing=0",
		Observed: fmt.Sprintf("matched=%d missing=%d polls=%d", res.Plan.MatchedRoles, res.Plan.MissingRoles, ad.PollCount),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseDelayedTimeout() MatrixCase {
	ad := NewFakeAdapter()
	ad.WindowList = []OpenWindow{
		{WindowID: "win-term", AppID: "borderline-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1"},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-timeout", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeTiling,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-term", TileRatio: 0.50},
			{RoleID: "browser", ProjectID: "proj-forge", AppID: "borderline-web", RepairHint: "open browser manually"},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false, WaitForDelayed: true, WaitDeadline: 15 * time.Millisecond, PollInterval: 3 * time.Millisecond})
	hasTimeout := false
	for _, a := range res.Plan.Actions {
		if a.Kind == ActionWaitTimeout && a.RoleID == "browser" {
			hasTimeout = true
		}
	}
	pass := err == nil && res.Applied && res.Plan.MatchedRoles == 1 && res.Plan.MissingRoles == 1 && hasTimeout && len(res.Plan.Repairs) == 1
	return MatrixCase{
		ID: "R2-05", Name: "Delayed window timeout skips and offers repair", Category: "timing",
		Expected: "matched=1 timeout=browser repairs=1",
		Observed: fmt.Sprintf("matched=%d missing=%d repairs=%d", res.Plan.MatchedRoles, res.Plan.MissingRoles, len(res.Plan.Repairs)),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseMonitorUnplugClamp() MatrixCase {
	ad := NewFakeAdapter()
	ad.MonitorList = append(ad.MonitorList, Monitor{
		ID: "DP-1", Name: "external-4k", WorkArea: PixelRect{X: 1920, Y: 0, W: 2560, H: 1440}, Scale: 1.5,
	})
	ad.WindowList = []OpenWindow{
		{WindowID: "win-ext", AppID: "borderline-code", ProjectID: "proj-forge", RoleID: "editor", WorkspaceID: 1, MonitorID: "DP-1", Rect: PixelRect{X: 2100, Y: 100, W: 1600, H: 1100}},
	}
	// External monitor unplugged before restore.
	ad.UnplugMonitor("DP-1")

	rExt := NormRect{X: 0.60, Y: 0.10, W: 0.75, H: 0.90} // intentionally oversized to test clamp
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-unplug", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeFreeform,
		Roles: []RoleSpec{
			{RoleID: "editor", ProjectID: "proj-forge", AppID: "borderline-code", MonitorID: "DP-1", NormRect: &rExt},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false})
	w, _ := ad.FindWindow("win-ext")
	laptop := ad.MonitorList[0].WorkArea
	pass := err == nil && res.Applied && w.MonitorID == "eDP-1" && w.Rect.FitsInside(laptop) &&
		len(res.Plan.ClampedMonitors) == 1 && res.Plan.ClampedMonitors[0] == "DP-1"
	return MatrixCase{
		ID: "R2-06", Name: "Unplugged monitor clamps windows to laptop", Category: "monitors",
		Expected: "monitor=eDP-1 clamped=[DP-1] fits=true",
		Observed: fmt.Sprintf("monitor=%s clamped=%v fits=%v", w.MonitorID, res.Plan.ClampedMonitors, w.Rect.FitsInside(laptop)),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseMissingRolesAndNotes() MatrixCase {
	ad := NewFakeAdapter()
	ad.WindowList = []OpenWindow{
		{WindowID: "win-term", AppID: "borderline-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1"},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-missing-notes", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeTiling,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-term", TileRatio: 0.60},
			{RoleID: "notes", ProjectID: "proj-forge", AppID: "obsidian", Optional: true, RepairHint: "open project vault notes"},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false})
	pass := err == nil && res.Applied && res.Plan.MatchedRoles == 1 && res.Plan.MissingRoles == 1 &&
		len(res.Plan.Repairs) == 1 && res.Plan.Repairs[0].RoleID == "notes"
	return MatrixCase{
		ID: "R2-07", Name: "Missing notes role skipped with repair offer", Category: "resilience",
		Expected: "matched=1 missing=1 repair=notes",
		Observed: fmt.Sprintf("matched=%d missing=%d repairs=%d", res.Plan.MatchedRoles, res.Plan.MissingRoles, len(res.Plan.Repairs)),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseAlreadyOpenProjectReuse() MatrixCase {
	ad := NewFakeAdapter()
	ad.WindowList = []OpenWindow{
		{WindowID: "win-other-proj", AppID: "borderline-term", ProjectID: "proj-other", RoleID: "terminal", WorkspaceID: 3, MonitorID: "eDP-1"},
		{WindowID: "win-forge-open", AppID: "borderline-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 4, MonitorID: "eDP-1"},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-reuse", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeTiling,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-term", TileRatio: 0.50},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false})
	reused, _ := ad.FindWindow("win-forge-open")
	other, _ := ad.FindWindow("win-other-proj")
	pass := err == nil && res.Applied && reused.WorkspaceID == 1 && other.WorkspaceID == 3 &&
		len(ad.WindowList) == 2 && res.SideEffects.DuplicateLaunches == 0
	return MatrixCase{
		ID: "R2-08", Name: "Already-open project reused without relaunch", Category: "safety",
		Expected: "reused=win-forge-open(ws=1) other(ws=3) dups=0",
		Observed: fmt.Sprintf("reused=win-forge-open(ws=%d) other(ws=%d) total_wins=%d", reused.WorkspaceID, other.WorkspaceID, len(ad.WindowList)),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseUnexpectedAppPreserved() MatrixCase {
	ad := NewFakeAdapter()
	ad.WindowList = []OpenWindow{
		{WindowID: "win-term", AppID: "borderline-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1"},
		{WindowID: "win-music", AppID: "org.example.music", WorkspaceID: 1, MonitorID: "eDP-1", Rect: PixelRect{X: 100, Y: 100, W: 500, H: 400}},
	}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-preserve", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeFreeform,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-term"},
		},
	}
	eng := NewEngine(ad)
	res, err := eng.Apply(snap, ApplyOptions{DryRun: false})
	music, mErr := ad.FindWindow("win-music")
	pass := err == nil && res.Applied && mErr == nil && res.Plan.PreservedApps == 1 &&
		music.Rect == (PixelRect{X: 100, Y: 100, W: 500, H: 400}) && res.SideEffects.ClosedUnexpected == 0
	return MatrixCase{
		ID: "R2-09", Name: "Unexpected app preserved untouched (never closed)", Category: "safety",
		Expected: "preserved=1 music_untouched=true closed=0",
		Observed: fmt.Sprintf("preserved=%d music_present=%v closed=%d", res.Plan.PreservedApps, mErr == nil, res.SideEffects.ClosedUnexpected),
		SideEffects: res.SideEffects, Pass: pass,
	}
}

func caseUndoAndOfflineRestart(tempDir string) MatrixCase {
	ad := NewFakeAdapter()
	origRect := PixelRect{X: 20, Y: 40, W: 800, H: 600}
	ad.Modes[1] = ModeTiling
	ad.WindowList = []OpenWindow{
		{WindowID: "win-term", AppID: "borderline-term", ProjectID: "proj-forge", RoleID: "terminal", WorkspaceID: 1, MonitorID: "eDP-1", Floating: true, Rect: origRect},
	}
	nr := NormRect{X: 0.10, Y: 0.10, W: 0.50, H: 0.70}
	snap := LayoutSnapshot{
		SchemaVersion: 1, Name: "forge-offline", ProjectID: "proj-forge", WorkspaceID: 1, Mode: ModeFreeform,
		Roles: []RoleSpec{
			{RoleID: "terminal", ProjectID: "proj-forge", AppID: "borderline-term", MonitorID: "eDP-1", NormRect: &nr},
		},
	}

	// Simulate offline persistence across coordinator restart.
	loaded := snap
	if tempDir != "" {
		p := filepath.Join(tempDir, "forge-offline.json")
		if err := SaveSnapshot(p, snap); err != nil {
			return MatrixCase{ID: "R2-10", Name: "Single Undo + offline restart snapshot", Category: "recovery", Observed: err.Error(), Pass: false}
		}
		var err error
		loaded, err = LoadSnapshot(p)
		if err != nil {
			return MatrixCase{ID: "R2-10", Name: "Single Undo + offline restart snapshot", Category: "recovery", Observed: err.Error(), Pass: false}
		}
	}

	eng := NewEngine(ad)
	dry, err := eng.Apply(loaded, ApplyOptions{DryRun: true})
	if err != nil || dry.Applied || ad.Modes[1] != ModeTiling {
		return MatrixCase{ID: "R2-10", Name: "Single Undo + offline restart snapshot", Category: "recovery", Observed: "dry-run mutated state", Pass: false}
	}
	res, err := eng.Apply(loaded, ApplyOptions{DryRun: false})
	if err != nil || !res.Applied || !res.UndoAvailable || ad.Modes[1] != ModeFreeform {
		return MatrixCase{ID: "R2-10", Name: "Single Undo + offline restart snapshot", Category: "recovery", Observed: "apply failed", Pass: false}
	}
	undo1, err := eng.Undo()
	wAfter, _ := ad.FindWindow("win-term")
	undo2, err2 := eng.Undo()

	pass := err == nil && err2 == nil && undo1.Undone && undo1.RestoredMode == ModeTiling &&
		ad.Modes[1] == ModeTiling && wAfter.Rect == origRect && !undo2.Undone &&
		res.SideEffects.ResubmittedWork == 0 && undo1.SideEffects.ResubmittedWork == 0
	return MatrixCase{
		ID: "R2-10", Name: "Single Undo + offline restart snapshot", Category: "recovery",
		Expected: "dry=noop undo1=tiling+orig_rect undo2=none resub=0",
		Observed: fmt.Sprintf("undo1=%v(mode=%s) undo2=%v rect_restored=%v", undo1.Undone, undo1.RestoredMode, undo2.Undone, wAfter.Rect == origRect),
		SideEffects: res.SideEffects, Pass: pass,
	}
}
