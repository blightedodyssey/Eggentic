# Eggentic · Antigravity Pilot Handoff (`antigravity/pilot-p1`)

[Project home](../README.md) · [Root handoff](../HANDOFF.md) · [Engineering plan](build-plan.md) · [Pilot results](pilot-p1-results.md) · [Rollback instructions](pilot-rollback.md)

**Start here after refreshing the session.** Do not edit root `HANDOFF.md` on this branch so `antigravity/pilot-p1` stays merge-clean against `master` and any parallel branch.

## Current state

- **Branch:** `antigravity/pilot-p1` (branched from `master` at `3ffa64c`; synced to `origin/antigravity/pilot-p1`)
- **Latest implementation commit:** Real cards from the agent app's windows (branch `claude/real-cards`), after real state on the bar (`9b693fd`), guardrails, repo `AGENTS.md`, and local deploy/smoke scripts (`379baa7`, following `a6607cc` live QML IPC bridge and `0a62648` `Model.js` parser)
- **Completed & verified:**
  - Disposable profile backup, SHA-256 parity verification, and user-drift diff refusal (`internal/profile`, 2/2 tests + fresh Step 3 CLI rehearsal)
  - Single stdlib-only Go coordinator (`cmd/borderline-panel`, `internal/cmdexec`, `internal/queue`, `internal/live`, `internal/ipc`, `internal/workspace`, `internal/preview`, `internal/doctor`, `internal/playback`)
  - 20-case P1 focus matrix (`internal/pilot`: 20/20 PASS, `focus_safe=true`, `Launches: 0, Approvals: 0, Submits: 0`)
  - Opt-in `--live` Hyprland + Herdr `FocusAdapter` (`internal/live`: `go test -race` 8/8 PASS) + live disposable P1 focus trial (`LIVE-01`..`LIVE-07` 7/7 PASS, `L:0 A:0 S:0`, prior window restored, detached refusal verified, zero touches to `~/.config/herdr`, `~/.config/omarchy`, or `~/.config/hypr`; caught & fixed Hyprland `0.57` Lua `hl.dsp.focus` dispatch syntax with legacy `focuswindow` fallback)
  - Stage 2 workspace continuity (`internal/workspace` + `borderline-panel restore`): dry-run planner, tiling/scrolling/freeform restore engine mapped onto Omarchy `4.0` `o.workspace_mode` + Hyprland `0.57` Lua `hl.dsp.window.*` dispatchers, monitor-unplug clamping to laptop primary, delayed-window deadline wait, single Undo, offline snapshot persistence, and 10-case acceptance matrix (`R2-01`..`R2-10` 10/10 PASS, `restore_safe=true`, `C:0 R:0 D:0`) + P1 20/20 regression pass
  - Step 4 retrospective fixes (`F1`–`F5`): shared bounded-timeout runner + hex address validator (`internal/cmdexec`), verified Hyprland `0.57.2` Lua dispatchers (`hl.dsp.window.move({ workspace, follow = false, window })`, `hl.dsp.layout("splitratio exact ...")`, Omarchy shell bar/dock refresh, non-fatal best-effort tile-ratio warnings), non-contiguous Hyprland monitor ID mapping after hot-unplug, single-pane `ReadPane` process-info lookup (eliminating N+1 fan-out), and `TrialOptions.RotateShell` hook for real `LIVE-05` `shell_pid` rotation verification (`go test -race -count=1 ./...` 8/8 packages PASS)
  - Step 5 `U1` persisted single-Undo (`internal/workspace/undo_store.go`, `engine.go`, `cmd/borderline-panel/main.go`): atomic `0600` persistence to `$XDG_STATE_HOME/borderline-panel/last-undo.json` (with `--undo-file` override), `borderline-panel restore --undo [--live]`, one-shot consumption, closed-window skip without reopening, and unexpected-window preservation (`go test -race ./internal/workspace` 10/10 PASS + live CLI cross-process smoke PASS)
  - Step 5 `U2` authorized live Stage 2 workspace trial (empty `ws=9` on Hyprland `0.57.2` + Omarchy `4.0`, redacted in [docs/pilot-p1-results.md](pilot-p1-results.md)): dry-run -> `--apply` (`o.workspace_mode` + `omarchy-shell` refresh) -> `--undo` (reverted `ws=9` to `scrolling`, one-shot consumed) -> second `--undo` (`undone=false`) all PASS with active `ws=3` and 4 user windows intact; caught and fixed `captureUndoRecord` workspace scoping so Undo never touches unrelated workspaces (`TestUndoScopesStrictlyToTargetWorkspaceAndTouchedWindows`)
  - Step 5 `U3` `borderline-panel preview` authorization contract (`internal/preview`, `cmd/borderline-panel/preview.go`): 6th of 6 coordinator commands; strict `DisallowUnknownFields` JSON proposal resolver, ANSI/HTML/control-char sanitization, canonical SHA-256 digest, one-shot `ConsentGrant` bound to trusted review surface + unlocked session + target/source/content/tool revisions + short expiry + side-effect/egress/native-auth checks, and 16-case permission acceptance matrix (`PERM-01`..`PERM-16` 16/16 PASS, `permission_safe=true`, `go test -race -count=1 ./...` 9/9 packages PASS)
  - Step 5 `U4` coordinator IPC, Herdr `events.subscribe` stream, and plugin live IPC bridge (`internal/ipc`, `internal/live/events.go`, `cmd/borderline-panel/serve.go`, `shell/plugins/borderline.panel/Model.js`, `shell/plugins/borderline.panel/BarWidget.qml`, `tests/plugin-model.test.mjs`): private `0700` `$XDG_RUNTIME_DIR/aether/` + `0600` Unix socket with Linux `SO_PEERCRED` UID enforcement, bounded 64 KiB `aether.ipc.v1` frames, version handshake, read-only sanitized `queue_snapshot` frames (forged consent/action frames rejected), `inventory -> events.subscribe -> reconcile` startup race closure + thin `pane.agent_status_changed` re-read + disconnect-to-stale (`go test -race -count=1 ./...` 10/10 packages PASS), pure Qt-free `Model.js` `buildClientFrame` + `parseIpcFrame` + `countActionable` (`node --test tests/plugin-model.test.mjs` 11/11 PASS), and on-demand zero-polling Quickshell `Socket` + `SplitParser` client in `BarWidget.qml` (`omarchy plugin validate` PASS, `omarchy agent look plugin` PASS with `0` warnings)
  - Isolated Quickshell plugin preview (`shell/plugins/borderline.panel`: `omarchy plugin validate` PASS, `node --test tests/plugin-model.test.mjs` 11/11 PASS, live Wayland `2x` HiDPI renders clean, live layer-shell `KeyboardPanel` + `PanelKeyCatcher` open/close verified with `0` plugin warnings)
  - Preview-only palette (`themes/eggentic-preview/colors.toml`: 0 color/contrast issues via `omarchy agent look theme`; documented `1536x1024 < 1920x1080` wallpaper size note retained)
  - Read-only live Stage 0 host baseline: `borderline-panel doctor` verified `hyprland_compositor [ok]` (`1` HiDPI monitor at `2x` scale); confirmed all 5 candidate shortcuts (`Super+A`, `Super+L`, `Super+D`, `Right Alt`, `Super+Tab`) are already owned on the host; confirmed an existing personal `aether` theme is present (never overwrite); verified `omarchy-launch-tui --app-id` pass-through; confirmed default `herdr` daemon remained unstarted
  - Independent C1 / P2 playback interruption pilot (`internal/playback` + `borderline-panel measure`, microphone OFF): `go test -race` 5/5 PASS; live `borderline-panel measure --live --trials 20` on `output-1 (built-in-analog)` (`PipeWire`) recorded software stop min `1.04` / p50 `1.16` / p95 `1.44` / max `1.53 ms`, `0` sentence-2 plays, `0` post-mute replays across disconnect/reconnect/lock, crash-to-text-only PASS; acoustic silence latency honestly marked `UNVERIFIED` (keep text-only fallback)
  - Step 5 `U5` public release redaction, PR hygiene, CI, and local deployment:
    - Automated guardrail (`scripts/check.sh`) wired into `.github/workflows/ci.yml` and `.githooks/pre-commit` (`core.hooksPath = .githooks`), verifying Go race tests, all 4 CLI matrices, Node plugin tests, `omarchy plugin validate`, zero external Go deps, 500-line logic-file cap, QML `PlainText` guard, public redaction audit, and relative Markdown links (`9/9` checks PASS).
    - Repo navigation pointer (`AGENTS.md`), `.gitignore`, one-command local deploy (`scripts/deploy-local.sh`), and live IPC/journal smoke check (`scripts/smoke-live-ipc.sh`).
    - Authorized local host deployment completed & verified: `~/.local/bin/eggentic-aether` (leaves `/usr/bin/aether` untouched), `~/.config/omarchy/plugins/eggentic.aether` on the Omarchy bar (`shell.json.bak.eggentic` backed up with SHA-256 parity), and `eggentic-aether.service` user unit serving read-only `aether.ipc.v1` on `$XDG_RUNTIME_DIR/aether/aether.sock` (`700`/`600`, `SMOKE_LIVE_IPC_PASS`).
    - Branch `antigravity/pilot-p1` pushed to `origin/antigravity/pilot-p1` (`master` and root `HANDOFF.md` untouched).
  - Real state on the bar: no sample cards in the plugin or in `borderline-panel serve`, whose empty snapshot reads "No agents connected". Until an agent source is connected that is all it can say, whatever runs in other terminals. **On the host** since 2026-12-29, installed from `1de0779`, so without Arrange and Make.
    - A service that can't be reached shows `Border-line · Offline` plus a panel banner. The widget tries three times to reach it again, then waits for the panel to open or for Refresh.
    - A second `borderline-panel serve` on the same socket exits instead of taking it over. The claim is an empty lock file, `borderline.sock.lock`, next to the socket.
    - `scripts/deploy-local.sh` restarts `omarchy-shell`, which can otherwise keep running the plugin code it loaded first.
    - In `BarWidget.qml`, never disconnect the `Socket` inside `onError`: Quickshell `0.3.2` crashes the whole shell.
  - Names: everything on show is called Border-line, because Aether is Omarchy's theme app. The runtime folder is `$XDG_RUNTIME_DIR/borderline/` with `borderline.sock`, and the language is `borderline.ipc.v1`. The command and the service are called `borderline-panel`, the plugin `borderline.panel`, and `restore --undo` keeps its file in `$XDG_STATE_HOME/borderline-panel/`. "Aether" is only left where the theme app is meant, in notes about what was done before 2026-12-28, and in the README, the build plan and the root `HANDOFF.md`, which are the owner's own text.
    - The host has these names since 2026-12-29. For one that still has the old names (`eggentic-aether.service`, `~/.local/bin/eggentic-aether`, plugin `eggentic.aether`), `scripts/change-names.sh` changes them and installs, and `scripts/change-names.sh --back` goes back. It keeps the old files, puts the panel where the old one was on the bar, and goes back by itself if a step fails or somebody stops it. If it was killed halfway, `--back` puts everything in order. Until it has run, `scripts/deploy-local.sh` refuses. After it, `scripts/deploy-local.sh` brings updates.
  - Real cards (`internal/sources`, `internal/ipc/watch.go`): the bar shows the agents of every open window of the agent app that is built in `Hack.s-new`. It needs that app's own side too, its package `internal/feed`.
    - Each window puts a read-only `borderline.ipc.v1` socket into `$XDG_RUNTIME_DIR/borderline/sources/` once it answers, and takes it away before it hangs up. Any other app can do the same, but it has to hang up on its readers before it uses a socket's name again. The service finds the sockets with inotify, so there is no polling and nothing to configure. With `--herdr-socket` it reads Herdr instead, and `watch` gets only the first snapshot.
    - New request `watch`: a snapshot now and after every change, at most ten a second. `get_snapshot` still works. Everything else is refused as before.
    - A window that closed or crashed takes its cards with it. One that is still there but can't be read makes the list stale, and is tried again after 1, 5 and then every 30 seconds.
    - `trusted_structured_approval` counts only together with `blocked`. The card shows it. Nothing in the panel can answer it.
    - The widget keeps one connection open while the bar lives. The panel scrolls, shows all cards, and names its `focusTarget`: without that, no key reached it on Omarchy `4.0`.
  - Going to an agent's tile (`internal/tiles`): the way to a tile of the agent app and back, with the same reducer as for Herdr panes. "Go to it" and "Back" in the panel use it, and are **switched off** until the 20 tile cases pass on the host with the person there. Then `omarchy bar set borderline.panel focusEnabled true --json` switches them on, and `false` off again.
    - A click runs a command, `borderline-panel show CARD` or `borderline-panel back`. The service's socket still only tells, and refuses everything that acts. The card's ID says which run of the agent it was, so an old card leads nowhere.
    - The panel closes before the command runs, because no window gets the keyboard while the panel has it. If it leads nowhere, the panel comes back and says why.
    - The window for "Back" is kept in `$XDG_RUNTIME_DIR/borderline/back.json` between clicks.
    - It needs the app's door (its package `internal/door`): a second socket for each window in `$XDG_RUNTIME_DIR/borderline/doors/`, with two words. `look` says which tile has the keyboard and what Hyprland calls the window, and `show` goes to a tile as a click on it does. Neither answers, types, starts or stops anything.
    - The window is always the one that the app itself names. If it can't tell, as in tmux, nothing happens. The app looks at titles only when one terminal process has several windows, and here nothing does.
    - Back goes only to the very window from before, not to a later one that got the same number (`stableId` from Hyprland, or else the program's class). A click that fails on the way brings the person back only if they have not gone somewhere else meanwhile.
    - New refusal `busy`: somebody types in that window, or it has a question open. Nothing moves then.
    - The 20 tile cases (`internal/pilot/tiles_cases.go`) run in the tests on made-up windows with real sockets, and with `go run ./cmd/tiles-trial` in disposable windows of the real app. Results: [Pilot results](pilot-p1-results.md).
  - Arrange (`internal/arrange`, `ArrangePane.qml` and its helpers): the panel moves, pins and restores the windows of one space. **Not tried on the host yet.**
    - It has a socket of its own, `borderline-arrange.sock` with the language `borderline.arrange.v1`, so `borderline.ipc.v1` stays read-only. It is open only while the Arrange view is on show, and follows Hyprland's own events, so nothing polls.
    - Look, propose, preview, apply. A preview changes nothing. It is good for one minute, for one connection and for one use, and it is bound to the exact windows by their address, `stableId` and process. Before every single command the service checks again that the session is unlocked and that the window is still the same one. Some milliseconds stay between that check and the command.
    - `apply` and `save` work only for the process whose Omarchy panel is open on the screen, by the caller's process number and `hyprctl layers`. The commands it can run are listed in `internal/arrange/helper_test.go`. None of them can close, start or type anything.
    - Restore names the windows that are missing and never opens them. One that opens within ten seconds gets its place too, and one Undo takes back both. Both leave a window alone that was moved by hand since. The ten seconds go on when the panel closes.
    - Saved spaces are in `$XDG_STATE_HOME/borderline-panel/layouts/space-N.json`, without window titles. Saving again keeps the one before as `space-N-before.json`. Snapshots that were written by hand go into the same folder.
    - `internal/hyprtest` stands in for Hyprland in the tests. It follows the source of `0.57.2`: a dispatch answers `ok` also for a window that is gone, so every change is read back.
    - A tiling snapshot with `norm_rect` now gets its tiles back at these places, also with `borderline-panel restore --live --apply`. Before, `norm_rect` was ignored there.
    - The order of tiles always comes back. Their sizes do too when the space is on the screen or is still cut the same way. When it has to be cut anew, the windows get the keyboard in turn for a moment, and what is typed then goes to them. The draft of a restore and of an undo says so. After every change the panel asks for the keyboard again, so its keys go on working.
- **Next scope:**
  1. **PR / merge when ready:** Open a PR from `antigravity/pilot-p1` -> `master` (never push directly to `master`).
  2. **Optional live Herdr event feed:** Point `borderline-panel.service` at `--herdr-socket <path>` when running a live Herdr daemon instead of the default empty snapshot ("No agents connected"). First close three gaps. In `internal/live/events.go`, a status change is dropped when its pane can't be re-read, so the old state still counts as fresh, and an error reply to `events.subscribe` is ignored. In `cmd/borderline-panel/serve.go`, the service connects to Herdr once, so if Herdr starts later or its stream ends, the queue stays stale until the service restarts.
  3. **Optional post-pilot extensions (require separate authorization):** P2 external acoustic / multi-output (Bluetooth/USB/HDMI) latency verification before lifting the text-only speech fallback, C2 microphone capture / voice commands, and live Obsidian vault writes.

## Exact next steps

### Step 1 · Orient & verify clean baseline

Run at the repository root on branch `antigravity/pilot-p1`:

```bash
git status -sb
git log -3 --oneline
git fetch origin
./scripts/check.sh          # runs all 9 deterministic guardrails (also wired to pre-commit & CI)
./scripts/smoke-live-ipc.sh # optional: verifies live socket perms, handshake, and omarchy-shell journal
```

Confirm no unexpected changes exist on `master` or parallel remote branches before editing.

### Step 2 · Live Stage 0 baseline & C1 / P2 playback pilot (Completed)

Both authorized stages are recorded (redacted) in [docs/pilot-p1-results.md](pilot-p1-results.md):

- **Stage 0 findings to carry forward:** Do not claim `Super+A`, `Super+L`, `Super+D`, `Right Alt`, or `Super+Tab` by default (all 5 are owned on the host). Keep `themes/eggentic-preview` strictly separate from the host's personal `aether` theme.
- **P2 posture:** Software stop and mute/disconnect/reconnect/lock safety pass (`0` sentence-2 plays, `0` post-mute replays), while external acoustic silence latency remains `UNVERIFIED` and Bluetooth/USB/HDMI outputs were not connected. Keep feedback text-only until external acoustic verification passes.

### Step 3 · Opt-in live Hyprland + Herdr focus pilot (Completed)

Authorized and recorded (redacted) in [docs/pilot-p1-results.md](pilot-p1-results.md):

- **Disposable recovery pre-gate:** Fresh `borderline-panel profile backup` / `verify` / `restore` rehearsal passed with SHA-256 parity and drift detection without touching `~/.config/omarchy`, `~/.config/hypr`, or `~/.config/herdr`.
- **Opt-in live `FocusAdapter` (`internal/live`):** Added Hyprland (`hyprctl`) + Herdr (`herdr --session`) `queue.FocusAdapter` behind `borderline-panel focus --live --app-id <id>`, with deterministic `--app-id` pairing (never window title alone), FNV-64a `ProcessGen` derived from `terminal_id` + `shell_pid`, zero launch/approve/submit code paths, and Hyprland `0.57` Lua `hl.dsp.focus` dispatch + legacy `focuswindow` fallback (`go test -race ./internal/live/...` 6/6 PASS).
- **Live disposable P1 trial:** `LIVE-01`..`LIVE-07` all PASSED (`7/7`, `Launches: 0, Approvals: 0, Submits: 0`) against an isolated `XDG_CONFIG_HOME` Herdr `0.9.5` session and disposable `--app-id=eggentic.pilot.live` window on live Hyprland `0.57.2`.

### Step 4 · Retrospective fixes (`F1`–`F5`) (Completed)

All five fixes are implemented and verified (`go test -race -count=1 ./...` 8/8 packages PASS, Stage 2 `10/10` PASS, P1 `20/20` PASS):

1. **`F1` · Hyprland `0.57` Lua dispatch & best-effort tile ratios (`internal/workspace/live.go`, `internal/workspace/engine.go`, `internal/workspace/model.go`):**
   - Verified against `/usr/share/hypr/stubs/hl.meta.lua` and Omarchy `4.0`: replaced unverified `hl.dsp.window.move_to_workspace_silent` with `hl.dsp.window.move({ workspace = "<id>", follow = false, window = "address:<addr>" })` (+ legacy `movetoworkspacesilent` fallback).
   - `SetTileRatio` now focuses `windowID` first (`hl.dsp.focus` + `focuswindow` fallback), dispatches `hl.dsp.layout("splitratio exact <r>")` (+ legacy `splitratio` fallback), and `Engine.Apply` records tile-ratio errors as non-fatal `RestoreResult.Warnings`.
   - `SetWorkspaceMode` now issues best-effort `omarchy-shell -q omarchy.workspaces refresh` and `omarchy-shell -q omarchy.dock refresh` matching `omarchy-hyprland-workspace-layout-toggle`.
2. **`F2` · Monitor ID mapping after hot-unplug (`internal/workspace/live.go`):**
   - `LiveAdapter.Windows()` now keys monitor names by Hyprland's integer `hyprMonitorWire.ID` rather than slice index, verified with non-contiguous ID unit test (`TestLiveAdapterWindowsMapsNonContiguousMonitorIDs`).
3. **`F3` · Single-pane `ReadPane` process-info lookup (`internal/live/adapter.go`):**
   - `Adapter.ReadPane(paneID)` now queries `herdr pane process-info` only for `paneID` instead of fanning out across every pane (`TestReadPaneQueriesOnlyTargetProcessInfo`).
4. **`F4` · Shared bounded-timeout command runner (`internal/cmdexec/cmdexec.go`):**
   - Extracted stdlib-only `cmdexec.Runner`, `cmdexec.ExecRunner`, `cmdexec.RunWithTimeout`, and `cmdexec.IsHyprAddress`, wiring `internal/doctor`, `internal/live`, and `internal/workspace` onto it (`TestRunWithTimeoutSetsDeadline`, `TestRunWithRunnerUsesBoundedTimeouts`).
5. **`F5` · Real `LIVE-05` `ProcessGen` rotation hook (`internal/live/trial.go`):**
   - Added optional `TrialOptions.RotateShell func(paneID string) error` (kept outside `Adapter` so `Adapter` retains zero launch/submit code paths). When provided, `LIVE-05` rotates the target pane's shell, asserts `ProcessGen` changed in `snap2`, and replays the unmodified `stalePin` (`TestRunTrialLiveShellPIDRotation`).

### Step 5 · Follow-up upgrades after fixes (`U1`–`U5`)

After `F1`–`F5` pass `go test -race -count=1 ./...` and P1/Stage 2 regression gates:

1. **`U1` · Persisted single-Undo across CLI invocations (`borderline-panel restore --undo`) (Completed):**
   - Persisted `Engine`'s single Undo record atomically (`0600` temp + `fsync` + rename) to `$XDG_STATE_HOME/borderline-panel/last-undo.json` (with `--undo-file` override), exposed `borderline-panel restore --undo [--live]` with one-shot consumption and closed/unexpected-window safety tests (`TestPersistedSingleUndoAcrossEnginesClosedAndUnexpectedWindows`, `TestDefaultUndoPathUsesXDGStateHome`, plus cross-process CLI smoke verification).
2. **`U2` · Authorized live disposable Stage 2 workspace restore trial (Completed):**
   - Authorized rehearsal completed on empty unused Hyprland workspace `9` (`dry-run` -> `--apply` -> `--undo` -> second `--undo` no-op, active `ws=3` and 4 user windows verified unchanged) and recorded redacted in [docs/pilot-p1-results.md](pilot-p1-results.md). Caught and fixed `captureUndoRecord` workspace scoping (`TestUndoScopesStrictlyToTargetWorkspaceAndTouchedWindows`).
3. **`U3` · Build `borderline-panel preview` (6th of 6 coordinator commands — Authorization Contract) (Completed):**
   - Implemented `internal/preview` (`proposal.go`, `authorizer.go`, `matrix.go`, `preview_test.go`) + `cmd/borderline-panel/preview.go` (`borderline-panel preview [--file FILE] [--json | --markdown]`) enforcing strict JSON decoding, plain-text sanitization, canonical digests, trusted-surface-only one-shot consent tokens, and the 16-case permission acceptance matrix (`PERM-01`..`PERM-16` 16/16 PASS, `permission_safe=true`).
4. **`U4` · Herdr `events.subscribe` stream + local Unix socket IPC (`$XDG_RUNTIME_DIR/aether/`) + plugin parser & live QML bridge (Completed):**
   - Implemented `internal/ipc` (`protocol.go`, `server.go`, `ipc_test.go`), `internal/live/events.go` (+ `events_test.go`), `borderline-panel serve` (`cmd/borderline-panel/serve.go`), `Model.js` `buildClientFrame` + `parseIpcFrame` + `countActionable` (`shell/plugins/borderline.panel/Model.js`, `tests/plugin-model.test.mjs`), and on-demand zero-polling `Socket` + `SplitParser` client in `BarWidget.qml`: private `0700` dir / `0600` socket, `SO_PEERCRED` UID verification, 64 KiB bounded `aether.ipc.v1` frames, read-only sanitized `queue_snapshot` export (rejecting forged consent/action messages), `inventory -> events.subscribe -> reconcile` + thin event re-read + disconnect-to-stale (`go test -race -count=1 ./...` 10/10 packages PASS, `node --test tests/plugin-model.test.mjs` 11/11 PASS, `omarchy plugin validate` PASS, `omarchy agent look plugin` PASS with `0` warnings, live Go->Node Unix-socket interop PASS).
5. **`U5` · Guardrails, local deployment, and branch push (Completed):**
   - Automated all redaction, link, line-cap, zero-dependency, `PlainText`, Go race, CLI matrix, and plugin validation checks in `scripts/check.sh` + `.github/workflows/ci.yml` + `.githooks/pre-commit`; added repo `AGENTS.md`, `scripts/deploy-local.sh`, and `scripts/smoke-live-ipc.sh`; deployed locally (`~/.local/bin/eggentic-aether`, `~/.config/omarchy/plugins/eggentic.aether`, `eggentic-aether.service`) and pushed `antigravity/pilot-p1` to `origin/antigravity/pilot-p1` (never pushing directly to `master`). Optional P2 external acoustic / multi-output (Bluetooth/USB/HDMI) checks remain unverified so feedback stays text-only.

## Boundaries & invariants to preserve

- **Out of scope until separately authorized:** C2 microphone capture / voice commands, live Obsidian vault writes, applying `themes/eggentic-preview` to personal apps, overwriting any existing theme (personal `aether` theme exists on host), package installation, or pushing directly to `master`. (User systemd service `eggentic-aether.service` for read-only local IPC was explicitly authorized and deployed on the host.)
- **Commit identity:** Repo-local git identity is pinned to `blightedodyssey <132093976+blightedodyssey@users.noreply.github.com>`.
- **Code, shortcut & audio invariants:**
  - `blocked` never implies approval (`TrustedStructuredApproval == true` required).
  - Never bind `Super+A`, `Super+L`, `Super+D`, `Right Alt`, or `Super+Tab` by default (all 5 are owned on the live host).
  - Never report software stop timing as acoustic silence latency; keep feedback text-only until external acoustic verification (`<100 ms` p95) passes on every supported output.
  - All QML text sinks use `Text.PlainText`; shared tooltips/notifications sanitize via `Model.js`; keep `BarWidget.qml` on-demand `KeyboardPanel` + `PanelKeyCatcher` with `0` plugin warnings.
  - Keep single logic files at or under 500 lines, zero external Go/Node dependencies unless justified, keep public docs redacted, and run the SEMD gate before every commit or push.
