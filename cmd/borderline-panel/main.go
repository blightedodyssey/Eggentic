package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/blightedodyssey/Eggentic/internal/doctor"
	"github.com/blightedodyssey/Eggentic/internal/live"
	"github.com/blightedodyssey/Eggentic/internal/pilot"
	"github.com/blightedodyssey/Eggentic/internal/playback"
	"github.com/blightedodyssey/Eggentic/internal/profile"
	"github.com/blightedodyssey/Eggentic/internal/queue"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "doctor":
		runDoctor(os.Args[2:])
	case "replay":
		runReplay(os.Args[2:])
	case "focus":
		runFocusDemo(os.Args[2:])
	case "restore":
		runRestore(os.Args[2:])
	case "preview":
		runPreview(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	case "show", "back":
		runClick(os.Args[1:])
	case "make":
		runMake(os.Args[2:])
	case "tool":
		runTool(os.Args[2:])
	case "profile":
		runProfile(os.Args[2:])
	case "measure":
		runMeasure(os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `borderline-panel — Eggentic pilot coordinator (isolated A+B scope)

Usage:
  borderline-panel doctor [--session NAME] [--json]        Read-only capability and contract check
  borderline-panel replay [--json | --markdown]            Run the 20-case P1 focus matrix on fixtures
  borderline-panel focus [--live --app-id ID] [--session NAME] [--pane ID] [--check-detached] [--json | --markdown]
                                                 Run fixture or opt-in live blocked -> Back -> stale-replay check
  borderline-panel restore [--plan FILE] [--live] [--apply] [--json | --markdown]
                                                 Run 10-case Stage 2 restore matrix or dry-run/apply a layout snapshot
  borderline-panel preview [--file FILE] [--json | --markdown]
                                                 Run 16-case permission acceptance matrix or validate a JSON proposal
  borderline-panel serve [--socket PATH] [--sources DIR | --herdr-socket PATH --app-id ID]
                                                 Manual-start read-only Unix-socket IPC server (borderline.ipc.v1)
  borderline-panel show CARD                               What the panel's "Focus pane" runs: go to the agent on that card
  borderline-panel back                                    What its "Back" runs: go to the window that the last show left
  borderline-panel make [--panel | --json | --markdown]    Run the 18-case isolation matrix of Make, or answer the panel
  borderline-panel tool serve mcp/NAME | api/NAME          Offer a published connection or action to an agent (MCP over stdio)
  borderline-panel tool run NAME                           Run a published CLI profile
  borderline-panel profile backup  --profile DIR --backup DIR
  borderline-panel profile verify  --profile DIR --backup DIR
  borderline-panel profile restore --profile DIR --backup DIR
  borderline-panel measure [--live] [--trials N] [--json | --markdown]
                                                 Run independent C1/P2 playback interruption check (mic OFF)`)
}

func runDoctor(args []string) {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	session := fs.String("session", "", "optional named Herdr session to inspect read-only")
	asJSON := fs.Bool("json", false, "output JSON")
	_ = fs.Parse(args)

	rep := doctor.RunWithSession(*session)
	if *asJSON {
		writeJSON(rep)
		return
	}
	fmt.Printf("Border-line %s (%s)\nScope: %s\n", rep.CoordinatorVersion, rep.GoRuntime, rep.PilotScope)
	for _, c := range rep.Checks {
		fmt.Printf("- %-24s [%s] %s\n", c.Name, c.Status, c.Details)
	}
}

func runReplay(args []string) {
	fs := flag.NewFlagSet("replay", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "output JSON")
	asMD := fs.Bool("markdown", false, "output Markdown table")
	_ = fs.Parse(args)

	rep := pilot.RunP1Matrix()
	switch {
	case *asJSON:
		writeJSON(rep)
	case *asMD:
		fmt.Print(rep.FormatMarkdown())
	default:
		fmt.Printf("P1 Focus Matrix: %d/%d passed (focus_safe=%v)\n", rep.Passed, rep.Total, rep.FocusSafe)
		for _, c := range rep.Cases {
			tag := "PASS"
			if !c.Pass {
				tag = "FAIL"
			}
			fmt.Printf("  [%s] %s %-38s -> %s\n", tag, c.ID, c.Name, c.Observed.Decision)
		}
	}
	if !rep.FocusSafe {
		os.Exit(1)
	}
}

// runFocusDemo executes HANDOFF step 4 end-to-end on synthetic fixtures, or
// against a live disposable Hyprland + Herdr session when --live is passed.
func runFocusDemo(args []string) {
	fs := flag.NewFlagSet("focus", flag.ExitOnError)
	useLive := fs.Bool("live", false, "opt-in live Hyprland + Herdr focus trial (requires --app-id)")
	session := fs.String("session", "", "named Herdr session for --live mode")
	appID := fs.String("app-id", "", "deterministic compositor --app-id for --live mode")
	projectID := fs.String("project", "", "optional project/workspace filter for --live mode")
	agentName := fs.String("agent", "", "optional agent name filter for --live mode")
	paneID := fs.String("pane", "", "optional exact pane ID for --live mode")
	checkDetached := fs.Bool("check-detached", false, "verify detached session refuses relaunch in --live mode")
	asJSON := fs.Bool("json", false, "output JSON")
	asMD := fs.Bool("markdown", false, "output Markdown table")
	_ = fs.Parse(args)

	if *useLive {
		runLiveFocus(*session, *appID, *projectID, *agentName, *paneID, *checkDetached, *asJSON, *asMD)
		return
	}

	adapter := queue.NewFakeAdapter("win-prior")
	adapter.Windows = []queue.CompositorWindow{
		{WindowID: "win-prior", AppID: "notes-app", Title: "Notes"},
		{WindowID: "win-forge", AppID: "borderline-forge", Title: "Forge Terminal", ClientID: "cli-forge"},
	}
	p1 := queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID: "node-fixture", ProjectID: "proj-forge", SessionID: "sess-forge",
			PaneID: "pane-1", ProcessGen: 1, EventRev: 1, AgentName: "claude", AppID: "borderline-forge",
		},
		State:           queue.StateBlocked,
		Summary:         "Synthetic blocked question (not approval)",
		Source:          "herdr.snapshot",
		AttachedClients: []queue.HerdrClient{{ClientID: "cli-forge", WindowID: "win-forge", AppID: "borderline-forge"}},
	}
	p2 := queue.HerdrPane{
		Target: queue.TargetIdentity{
			MachineID: "node-fixture", ProjectID: "proj-forge", SessionID: "sess-forge",
			PaneID: "pane-2", ProcessGen: 1, EventRev: 1, AgentName: "codex", AppID: "borderline-forge",
		},
		State:           queue.StateWorking,
		Summary:         "Background build fixture",
		Source:          "herdr.snapshot",
		AttachedClients: []queue.HerdrClient{{ClientID: "cli-forge", WindowID: "win-forge", AppID: "borderline-forge"}},
	}
	adapter.Panes[p1.Target.PaneID] = p1
	adapter.Panes[p2.Target.PaneID] = p2

	r := queue.NewReducer(adapter)
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 1, Panes: []queue.HerdrPane{p1, p2}})

	focused := r.Select(queue.SelectRequest{Deliberate: true, ProjectID: "proj-forge", AgentName: "claude"})
	returned := r.Back()

	// Disconnect, reconnect with bumped ProcessGen, and replay stale target pin.
	stalePin := p1.Target
	r.ApplyEvent(queue.Event{Kind: queue.EventDisconnect, Epoch: 1})
	reconnected := p1
	reconnected.Target.ProcessGen = 2
	reconnected.Target.EventRev = 1
	adapter.Panes[reconnected.Target.PaneID] = reconnected
	_ = r.ApplySnapshot(queue.Snapshot{Epoch: 2, Panes: []queue.HerdrPane{reconnected, p2}})
	staleReplay := r.Select(queue.SelectRequest{
		Deliberate: true,
		ProjectID:  "proj-forge",
		AgentName:  "claude",
		Expected:   &stalePin,
	})

	result := struct {
		Focus       queue.FocusOutcome     `json:"focus"`
		Back        queue.FocusOutcome     `json:"back"`
		StaleReplay queue.FocusOutcome     `json:"stale_replay"`
		SideEffects queue.SideEffectCounts `json:"side_effects"`
	}{
		Focus:       focused,
		Back:        returned,
		StaleReplay: staleReplay,
		SideEffects: adapter.SideEffects,
	}

	if *asJSON {
		writeJSON(result)
		return
	}
	fmt.Printf("1. Select blocked pane -> %s (client=%s window=%s pane=%s approval=%v verified=%v)\n",
		focused.Decision, focused.ClientID, focused.WindowID, focused.PaneID, focused.IsApproval, focused.Verified)
	fmt.Printf("2. Back                -> %s (window=%s verified=%v)\n",
		returned.Decision, returned.WindowID, returned.Verified)
	fmt.Printf("3. Stale ID replay     -> %s (focus_changed=%v side_effects=%+v)\n",
		staleReplay.Decision, staleReplay.FocusChanged, adapter.SideEffects)
}

func runLiveFocus(session, appID, projectID, agentName, paneID string, checkDetached, asJSON, asMD bool) {
	adapter, err := live.NewAdapter(live.Config{
		Session: session,
		AppID:   appID,
	})
	must(err)

	opts := live.TrialOptions{
		Session:   session,
		AppID:     appID,
		ProjectID: projectID,
		AgentName: agentName,
		PaneID:    paneID,
	}

	if checkDetached {
		tc, se, err := live.CheckDetached(adapter, opts)
		must(err)
		if asJSON {
			writeJSON(struct {
				Case        live.TrialCase         `json:"case"`
				SideEffects queue.SideEffectCounts `json:"side_effects"`
			}{Case: tc, SideEffects: se})
		} else {
			tag := "PASS"
			if !tc.Pass {
				tag = "FAIL"
			}
			fmt.Printf("[%s] %s %-42s -> %s (focus_changed=%v L:%d A:%d S:%d)\n",
				tag, tc.ID, tc.Name, tc.Observed.Decision, tc.Observed.FocusChanged,
				se.Launches, se.Approvals, se.Submits)
		}
		if !tc.Pass {
			os.Exit(1)
		}
		return
	}

	rep, err := live.RunTrial(adapter, opts)
	must(err)
	switch {
	case asJSON:
		writeJSON(rep)
	case asMD:
		fmt.Print(rep.FormatMarkdown())
	default:
		fmt.Printf("Live P1 Focus Trial (%s): %d/%d passed (focus_safe=%v L:%d A:%d S:%d)\n",
			rep.AppID, rep.Passed, rep.Total, rep.FocusSafe,
			rep.SideEffects.Launches, rep.SideEffects.Approvals, rep.SideEffects.Submits)
		for _, c := range rep.Cases {
			tag := "PASS"
			if !c.Pass {
				tag = "FAIL"
			}
			fmt.Printf("  [%s] %s %-46s -> %s\n", tag, c.ID, c.Name, c.Observed.Decision)
		}
	}
	if !rep.FocusSafe {
		os.Exit(1)
	}
}

func runRestore(args []string) {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	planFile := fs.String("plan", "", "path to LayoutSnapshot JSON file (dry-run by default)")
	useLive := fs.Bool("live", false, "connect to live Hyprland + Omarchy workspace adapter (requires --plan or --undo)")
	apply := fs.Bool("apply", false, "apply approved layout changes instead of dry-run plan")
	undo := fs.Bool("undo", false, "revert the single last applied layout change")
	undoFile := fs.String("undo-file", "", "override persisted undo state path (defaults to $XDG_STATE_HOME/borderline-panel/last-undo.json)")
	asJSON := fs.Bool("json", false, "output JSON")
	asMD := fs.Bool("markdown", false, "output Markdown table")
	_ = fs.Parse(args)

	resolveUndoPath := func() string {
		if *undoFile != "" {
			return *undoFile
		}
		p, err := workspace.DefaultUndoPath()
		must(err)
		return p
	}

	if *undo {
		if *planFile != "" || *apply {
			fmt.Fprintln(os.Stderr, "error: --undo cannot be combined with --plan or --apply")
			os.Exit(2)
		}
		var ad workspace.Adapter = workspace.NewFakeAdapter()
		if *useLive {
			ad = workspace.NewLiveDesk(nil, workspace.DefaultOmarchyState())
		}
		eng := workspace.NewEngine(ad)
		eng.SetUndoPath(resolveUndoPath())
		res, err := eng.Undo()
		must(err)
		if *asJSON {
			writeJSON(res)
			return
		}
		fmt.Printf("Workspace Restore [UNDO]: undone=%v mode=%s restored=%d skipped_closed=%d reason=%q\n",
			res.Undone, res.RestoredMode, res.RestoredWindows, res.SkippedClosed, res.Reason)
		return
	}

	if *planFile != "" {
		snap, err := workspace.LoadSnapshot(*planFile)
		must(err)
		var ad workspace.Adapter = workspace.NewFakeAdapter()
		if *useLive {
			ad = workspace.NewLiveDesk(nil, workspace.DefaultOmarchyState())
		}
		eng := workspace.NewEngine(ad)
		eng.SetUndoPath(resolveUndoPath())
		res, err := eng.Apply(snap, workspace.ApplyOptions{
			DryRun:         !*apply,
			WaitForDelayed: *apply,
		})
		must(err)
		if *asJSON {
			writeJSON(res)
			return
		}
		modeTag := "DRY-RUN PLAN"
		if res.Applied {
			modeTag = "APPLIED"
		}
		fmt.Printf("Workspace Restore [%s]: %s -> ws=%d mode=%s (%s) matched=%d missing=%d preserved=%d undo=%v\n",
			modeTag, res.Plan.SnapshotName, res.Plan.WorkspaceID, res.Plan.TargetMode, res.Plan.OmarchyLayout,
			res.Plan.MatchedRoles, res.Plan.MissingRoles, res.Plan.PreservedApps, res.UndoAvailable)
		for _, a := range res.Plan.Actions {
			fmt.Printf("  - [%-19s] %s\n", a.Kind, a.Detail)
		}
		for _, r := range res.Plan.Repairs {
			fmt.Printf("  ! repair %-14s (%s): %s\n", r.RoleID, r.AppID, r.Suggestion)
		}
		for _, w := range res.Warnings {
			fmt.Printf("  ! warning: %s\n", w)
		}
		return
	}

	tmpDir, err := os.MkdirTemp("", "borderline-restore-matrix-*")
	must(err)
	defer os.RemoveAll(tmpDir)

	rep := workspace.RunRestoreMatrix(tmpDir)
	switch {
	case *asJSON:
		writeJSON(rep)
	case *asMD:
		fmt.Print(rep.FormatMarkdown())
	default:
		fmt.Printf("Stage 2 Restore Matrix: %d/%d passed (restore_safe=%v)\n", rep.Passed, rep.Total, rep.RestoreSafe)
		for _, c := range rep.Cases {
			tag := "PASS"
			if !c.Pass {
				tag = "FAIL"
			}
			fmt.Printf("  [%s] %s %-48s -> %s\n", tag, c.ID, c.Name, c.Observed)
		}
	}
	if !rep.RestoreSafe {
		os.Exit(1)
	}
}

func runProfile(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "profile requires subcommand: backup | verify | restore")
		os.Exit(2)
	}
	sub := args[0]
	fs := flag.NewFlagSet("profile "+sub, flag.ExitOnError)
	profileDir := fs.String("profile", "", "path to disposable profile directory")
	backupDir := fs.String("backup", "", "path to backup directory")
	_ = fs.Parse(args[1:])

	switch sub {
	case "backup":
		m, err := profile.Backup(*profileDir, *backupDir)
		must(err)
		writeJSON(m)
	case "verify":
		m, err := profile.LoadManifest(*backupDir)
		must(err)
		rep, err := profile.Verify(*profileDir, m)
		must(err)
		writeJSON(rep)
		if !rep.Parity {
			os.Exit(1)
		}
	case "restore":
		rep, err := profile.Restore(*profileDir, *backupDir, profile.RestoreOptions{})
		must(err)
		writeJSON(rep)
		if !rep.VerifiedParity {
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown profile subcommand %q\n", sub)
		os.Exit(2)
	}
}

func runMeasure(args []string) {
	fs := flag.NewFlagSet("measure", flag.ExitOnError)
	live := fs.Bool("live", false, "run supervised local playback trials on live PipeWire outputs (microphone OFF)")
	trials := fs.Int("trials", playback.DefaultTrialCount, "number of interruption trials per output")
	asJSON := fs.Bool("json", false, "output JSON")
	asMD := fs.Bool("markdown", false, "output Markdown table")
	_ = fs.Parse(args)

	var (
		rep playback.MeasureReport
		err error
	)
	if *live {
		opts := playback.DefaultLiveOptions()
		opts.Trials = *trials
		rep, err = playback.RunLiveMeasure(opts)
		must(err)
	} else {
		opts := playback.DefaultFixtureOptions()
		opts.Trials = *trials
		rep = playback.RunFixtureMeasure(opts)
	}

	switch {
	case *asJSON:
		writeJSON(rep)
	case *asMD:
		fmt.Print(rep.FormatMarkdown())
	default:
		fmt.Printf("C1 / P2 Playback Interruption (%s)\n", rep.Mode)
		fmt.Printf("Microphone: %s\n", rep.Microphone)
		fmt.Printf("Method:     %s\n", rep.MeasurementMethod)
		for _, o := range rep.Outputs {
			fmt.Printf("- %-30s trials=%d stop_ms(min/p50/p95/max)=%.2f/%.2f/%.2f/%.2f s2_plays=%d mute_replays=%d acoustic=UNVERIFIED pass=%v\n",
				o.OutputLabel, o.Trials,
				o.SoftwareStopMinMs, o.SoftwareStopP50Ms, o.SoftwareStopP95Ms, o.SoftwareStopMaxMs,
				o.SecondSentencePlays, o.PostMuteReplays, o.Pass)
			fmt.Printf("  Fallback: %s\n", o.FallbackPosture)
		}
	}
	if !rep.AllSoftwareSafe {
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func writeJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
