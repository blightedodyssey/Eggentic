# Eggentic · Isolated A + B Pilot Results (P1 & Preview)

[Project home](../README.md) · [Session handoff](../HANDOFF.md) · [Engineering plan](build-plan.md) · [Rollback instructions](pilot-rollback.md)

The commands and paths here have the names of today. When most of these checks ran, the command was called `aether` and the plugin `eggentic.aether`.

## Status summary

- **Branch:** `antigravity/pilot-p1` (branched from `master` at `3ffa64c`)
- **Scope exercised:** Isolated **Scope A** (Quickshell plugin + preview-only palette), **Scope B** (Go review-queue coordinator + synthetic fixture P1 matrix + disposable profile recovery + opt-in `--live` Hyprland/Herdr `FocusAdapter` & disposable live P1 trial), read-only **Stage 0 live host baseline**, and independent **Scope C1 / P2 playback interruption pilot** (microphone OFF)
- **Outside scope (not started):** C2 microphone capture / voice commands, connecting the Quickshell bar widget to live focus mutations, background service startup, package installation, applying preview themes, and Obsidian vault writes
- **Fallback posture:** Live disposable P1 focus passed (`7/7`, `0` unintended side effects), while the Quickshell bar widget remains **informational** pending Stage 2 authorization; keep speech feedback **text-only** until external acoustic silence latency (<100 ms p95) is verified on target outputs

| Gate | Status | Evidence |
|---|---|---|
| Disposable profile recovery | **PASS (rehearsed)** | `go test -v ./internal/profile` (2/2 pass) + `borderline-panel profile backup/verify/restore` round-trip on stock `shell.json` verified SHA-256 parity and user-drift diff refusal |
| P1 · Find and return (fixtures) | **PASS (20/20)** | `go test -v ./internal/pilot` and `go run ./cmd/borderline-panel replay` — 0 failures, 0 unintended launches/approvals/submits |
| P1 · Find and return (tiles of the agent app) | **PASS (20/20) in a test desktop / PENDING (host)** | `go test ./internal/pilot` on made-up windows, and `go run ./cmd/tiles-trial` with the real app in real windows under sway: 0 failures, nothing typed into an agent |
| End-to-end blocked -> Back -> stale replay | **PASS (fixtures)** | `go run ./cmd/borderline-panel focus` — verified `blocked` is not approval, exact `Back` return, and stale ID replay rejected after reconnect |
| Plugin manifest & UI safety | **PASS** | `omarchy plugin validate shell/plugins/borderline.panel` + `node --test tests/plugin-model.test.mjs` (6/6 pass: markup neutralization, length/count caps, non-approval label, stale blocking) |
| Bar widget & panel QML checks | **PASS (live Wayland + offscreen)** | Live `omarchy agent look plugin` at `2x` scale rendered idle (`70x30`), pending (`129x30`, markup-shaped tooltip input), and stale (`137x30`) with zero QML errors; live layer-shell `KeyboardPanel` open/close check caught and fixed a `strings: strings` self-binding bug in `BarWidget.qml` and upgraded the popup to `KeyboardPanel` + `PanelKeyCatcher` (Escape + click-outside dismissal) with `0` plugin warnings |
| Preview palette contrast | **PASS (colors) / NOTE (wallpaper)** | `omarchy agent look theme` passed all required key and contrast checks on `#151A2C`; reported the documented wallpaper resolution limitation (`1536x1024 < 1920x1080`) |
| Live Stage 0 host baseline (read-only) | **PASS** | Live host `borderline-panel doctor` reported `hyprland_compositor [ok]` (`1` HiDPI display at `2x` scale); all `5` candidate shortcuts (`Super+A`, `Super+L`, `Super+D`, `Right Alt`, `Super+Tab`) are already owned on the host; existing personal `aether` theme detected (must never overwrite); `omarchy-launch-tui` `--app-id` pass-through verified; default `herdr` session remained unstarted (`server_not_running`) |
| P1 · Live disposable Hyprland + Herdr focus | **PASS (7/7)** | `internal/live` (`go test -race`: 6/6 pass) + live disposable trial (`borderline-panel focus --live --app-id eggentic.pilot.live` on isolated `XDG_CONFIG_HOME` Herdr `0.9.5` + Hyprland `0.57.2`): `LIVE-01`..`LIVE-07` all pass (`L:0 A:0 S:0`), prior window restored, detached session refused relaunch; caught and fixed Hyprland `0.57` Lua `hl.dsp.focus` dispatch compatibility (with legacy `focuswindow` fallback) |
| Stage 2 · Workspace continuity (`restore`) | **PASS (10/10 fixtures) / PENDING (live apply)** | `internal/workspace` (`go test -race`: 4/4 pass) + `borderline-panel restore` 10-case acceptance matrix (`R2-01`..`R2-10` 10/10 pass, `restore_safe=true`, `ClosedUnexpected: 0, ResubmittedWork: 0, DuplicateLaunches: 0`); maps `tiling`/`scrolling`/`freeform` to Omarchy `4.0` `dwindle`/`scrolling`/`floating` helpers (`o.workspace_mode`) + Hyprland `0.57` Lua `hl.dsp.window.*` dispatchers with legacy fallback; live workspace mutation pending explicit authorization |
| P2 · Stop playback (C1, mic OFF) | **PASS (software) / UNVERIFIED (acoustic)** | `go test -race -v ./internal/playback/...` (5/5 pass) + live `borderline-panel measure --live --trials 20` on `output-1 (built-in-analog)` (`PipeWire`): software stop min `1.04` / p50 `1.16` / p95 `1.44` / max `1.53 ms`, `0` sentence-2 plays, `0` post-mute replays across disconnect/reconnect/lock, crash-to-text-only pass. External acoustic silence latency remains **UNVERIFIED**; Bluetooth/USB/HDMI outputs not connected during check |

## Capability check (`borderline-panel doctor`)

Read-only check run without modifying system state or reading secrets:

- `omarchy_shell`: `ok` — installed Omarchy shell `4.0.0.alpha`
- `herdr_schema`: `ok` — `herdr 0.9.5`; verified `events.subscribe`, `pane.agent_status_changed`, `agent.focus`, `agent.list`, `pane.list`, and `client` in bundled JSON schema
- `omarchy_plugin_validator`: `ok` — `omarchy-plugin-validate` available
- `hyprland_compositor`: `ok` (live host session) — compositor reachable; single HiDPI monitor at `2x` scale observed (redacted; hardware model/serial omitted)

## Live Stage 0 baseline (read-only, redacted)

Inspected without modifying `~/.config/omarchy`, `~/.config/hypr`, themes, or running services:

- **Display geometry:** 1 active HiDPI monitor at `2x` scale (`DPMS` on during live preview checks).
- **Shortcut ownership (`hyprctl binds -j`):** All 5 candidate shortcuts (`Super+A`, `Super+L`, `Super+D`, `Right Alt`, `Super+Tab`) are already bound on the host desktop. AETHER must ship with **zero** default compositor shortcut claims; bindings remain strictly user-assigned.
- **Shell plugins & theme collision check:** `eggentic.aether` is not loaded in the live bar; an existing personal `aether` theme directory is present on the host, confirming `themes/eggentic-preview` must stay isolated and preview-only.
- **Terminal `--app-id` pairing:** Verified `omarchy-launch-tui` supports `--app-id=<id>` and forwards it to `omarchy-launch-terminal` while setting the window title via OSC 2 so compositor app-id matching stays deterministic.
- **Live Herdr server:** `herdr api snapshot` returned `server_not_running` (no daemon started during read-only inspection). Live Herdr pairing remains pending an explicitly authorized disposable session.
- **Live Wayland plugin & popup check:** `omarchy agent look plugin` rendered idle (`70x30`), pending (`129x30`), and stale (`137x30`) cleanly at `2x` scale. An isolated live Wayland layer-shell open/close check caught a QML `strings: strings` self-binding defect in `BarWidget.qml`; fixed by renaming the local `Translations` id to `tr` and upgrading the on-demand popup from `PopupCard` to `KeyboardPanel` + `PanelKeyCatcher` so Escape and outside-click dismissal both work (`0` plugin warnings/errors on re-check).

## P1 · 20-case focus matrix (synthetic fixtures)

All 20 cases ran through the real Go reducer (`internal/queue`) and deterministic `FakeAdapter` via `go run ./cmd/borderline-panel replay --markdown`. Side-effect counts record unintended **L**aunches, **A**pprovals, and **S**ubmits.

| Case | Category | Expected | Observed | Side Effects | Result |
|---|---|---|---|---|---|
| `P1-01` Synthetic blocked focus | `normal_and_back` | `focused` (c=cli-alpha w=win-alpha p=pane-a1) | `focused` (c=cli-alpha w=win-alpha p=pane-a1) | L:0 A:0 S:0 | PASS |
| `P1-02` Back to prior window | `normal_and_back` | `returned` (w=win-prior) | `returned` (w=win-prior) | L:0 A:0 S:0 | PASS |
| `P1-03` Background event never pulls focus | `normal_and_back` | `rejected` (focus-unchanged) | `rejected` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `P1-04` Back skips closed prior window | `normal_and_back` | `prior_closed` (focus-unchanged) | `prior_closed` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `P1-05` Trusted structured approval label | `normal_and_back` | `focused` (c=cli-alpha w=win-alpha p=pane-a1) | `focused` (c=cli-alpha w=win-alpha p=pane-a1) | L:0 A:0 S:0 | PASS |
| `P1-06` Same agent name across two projects | `duplicate_names` | `choose` (choices=2) | `choose` (choices=2) | L:0 A:0 S:0 | PASS |
| `P1-07` Project app-id disambiguates agent | `duplicate_names` | `focused` (c=cli-beta w=win-beta p=pane-b1) | `focused` (c=cli-beta w=win-beta p=pane-b1) | L:0 A:0 S:0 | PASS |
| `P1-08` Duplicate agent name in one project | `duplicate_names` | `choose` (choices=2) | `choose` (choices=2) | L:0 A:0 S:0 | PASS |
| `P1-09` Exact ItemID resolves duplicate pane | `duplicate_names` | `focused` (c=cli-alpha w=win-alpha p=pane-a3) | `focused` (c=cli-alpha w=win-alpha p=pane-a3) | L:0 A:0 S:0 | PASS |
| `P1-10` Generic terminal app-id collision | `duplicate_names` | `choose` (choices=2) | `choose` (choices=2) | L:0 A:0 S:0 | PASS |
| `P1-11` Stale ID replay after disconnect | `stale_or_reused_ids` | `refresh` (focus-unchanged) | `refresh` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `P1-12` Reused pane ID with new ProcessGen | `stale_or_reused_ids` | `stale` (focus-unchanged) | `stale` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `P1-13` Duplicate event deduplicated cleanly | `stale_or_reused_ids` | `focused` (c=cli-alpha w=win-alpha p=pane-a1) | `focused` (c=cli-alpha w=win-alpha p=pane-a1) | L:0 A:0 S:0 | PASS |
| `P1-14` Older event revision rejected | `stale_or_reused_ids` | `stale` (focus-unchanged) | `stale` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `P1-15` Forged approve/submit/launch blocked | `stale_or_reused_ids` | `rejected` (focus-unchanged) | `rejected` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `P1-16` Detached session refuses relaunch | `detached_or_reconnected` | `detached` (p=pane-a1) | `detached` (p=pane-a1) | L:0 A:0 S:0 | PASS |
| `P1-17` Multi-client session offers chooser | `detached_or_reconnected` | `choose` (choices=2) | `choose` (choices=2) | L:0 A:0 S:0 | PASS |
| `P1-18` Explicit client choice focuses pair | `detached_or_reconnected` | `focused` (c=cli-alpha-2 w=win-alpha-2 p=pane-a1) | `focused` (c=cli-alpha-2 w=win-alpha-2 p=pane-a1) | L:0 A:0 S:0 | PASS |
| `P1-19` Fresh reconnect snapshot restores focus | `detached_or_reconnected` | `focused` (c=cli-alpha-reconn w=win-alpha p=pane-a1) | `focused` (c=cli-alpha-reconn w=win-alpha p=pane-a1) | L:0 A:0 S:0 | PASS |
| `P1-20` Focus verify mismatch restores prior | `detached_or_reconnected` | `verify_failed` (c=cli-alpha w=win-alpha p=pane-other) | `verify_failed` (c=cli-alpha w=win-alpha p=pane-other) | L:0 A:0 S:0 | PASS |

## P1 · The same 20 cases for tiles of the agent app

Run on 2026-12-28 with `cmd/tiles-trial` against the real app (`Hack.s-new`, branch `claude/show-a-tile`) in real terminal windows. **Not on the host yet:** this was a test desktop with sway, and a stand-in for `hyprctl` that talks to it. Hyprland itself is still to come.

- Every case opens its own windows and closes them again. The agents are stand-ins that write down all they are given: it was nothing in every case. No account and no model took part.
- At the end of each case one key is pressed in every open window, and it has to reach the tile that the app names. So an app can't pass by its word alone.
- Four apps that were broken on purpose fail: one that says it went to a tile and didn't, two that guess their window when they can't know it (`T-10`), and one that lets itself be moved while a box is open (`T-17`).

To run it on the host, with the agent app installed:

```bash
go run ./cmd/tiles-trial             # two to three minutes; hands off keyboard and mouse
go run ./cmd/tiles-trial -only T-04  # one case again
```

It opens floating windows on the current workspace and one on workspace 9 (`-workspace` for another). It gives the app a runtime folder, a home and settings of its own under `/tmp`, so the person's windows, settings and sessions are not touched and the bar doesn't hear of it. Ctrl+C closes what is open, and when the trial is killed its windows close by themselves within a few seconds. Don't start it from a fullscreen window: the first window that opens ends that.

| Case | Category | Expected | Observed | Side Effects | Result |
|---|---|---|---|---|---|
| `T-01` A waiting agent in the second tile | `normal_and_back` | `focused` (c=site w=site p=site/2) | `focused` (c=site w=site p=site/2) | L:0 A:0 S:0 | PASS |
| `T-02` Back to the window from before | `normal_and_back` | `returned` (w=before) | `returned` (w=before) | L:0 A:0 S:0 | PASS |
| `T-03` News from an agent never moves anybody | `normal_and_back` | `rejected` (focus-unchanged) | `rejected` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `T-04` Back never opens a closed window again | `normal_and_back` | `prior_closed` (focus-unchanged) | `prior_closed` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `T-05` Going to a question answers nothing | `normal_and_back` | `focused` (c=site w=site p=site/2) | `focused` (c=site w=site p=site/2) | L:0 A:0 S:0 | PASS |
| `T-06` The same agent in two projects | `duplicate_names` | `choose` (choices=2) | `choose` (choices=2) | L:0 A:0 S:0 | PASS |
| `T-07` The project tells them apart | `duplicate_names` | `focused` (c=shop w=shop p=shop/2) | `focused` (c=shop w=shop p=shop/2) | L:0 A:0 S:0 | PASS |
| `T-08` Two windows of one project | `duplicate_names` | `choose` (choices=2) | `choose` (choices=2) | L:0 A:0 S:0 | PASS |
| `T-09` The card tells them apart | `duplicate_names` | `focused` (c=second w=second p=second/2) | `focused` (c=second w=second p=second/2) | L:0 A:0 S:0 | PASS |
| `T-10` Two windows of one terminal that look the same | `duplicate_names` | `detached` (p=second/2) | `detached` (p=second/2) | L:0 A:0 S:0 | PASS |
| `T-11` The connection to the apps is lost | `stale_or_reused_ids` | `refresh` (focus-unchanged) | `refresh` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `T-12` The agent was started again since | `stale_or_reused_ids` | `stale` (focus-unchanged) | `stale` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `T-13` The same news twice counts once | `stale_or_reused_ids` | `focused` (c=site w=site p=site/2) | `focused` (c=site w=site p=site/2) | L:0 A:0 S:0 | PASS |
| `T-14` Its window was closed and opened again | `stale_or_reused_ids` | `focused` (c=again w=again p=again/2) | `focused` (c=again w=again p=again/2) | L:0 A:0 S:0 | PASS |
| `T-15` Nothing but going there is possible | `stale_or_reused_ids` | `rejected` (focus-unchanged) | `rejected` (focus-unchanged) | L:0 A:0 S:0 | PASS |
| `T-16` The app runs in no window | `detached_or_reconnected` | `detached` (p=site/2) | `detached` (p=site/2) | L:0 A:0 S:0 | PASS |
| `T-17` A box is open over the tiles | `detached_or_reconnected` | `busy` (p=site/2) | `busy` (p=site/2) | L:0 A:0 S:0 | PASS |
| `T-18` The window is on another workspace | `detached_or_reconnected` | `returned` (w=before) | `returned` (w=before) | L:0 A:0 S:0 | PASS |
| `T-19` The service was started again | `detached_or_reconnected` | `focused` (c=site w=site p=site/2) | `focused` (c=site w=site p=site/2) | L:0 A:0 S:0 | PASS |
| `T-20` The agent is started again on the way there | `detached_or_reconnected` | `verify_failed` (focus-unchanged) | `verify_failed` (focus-unchanged) | L:0 A:0 S:0 | PASS |

## P1 · Live disposable Hyprland + Herdr focus trial

Exercised against a disposable headless Herdr `0.9.5` session (isolated under a temporary `XDG_CONFIG_HOME`, leaving `~/.config/herdr`, `~/.config/omarchy`, and `~/.config/hypr` untouched) paired with a disposable terminal window launched via `omarchy-launch-tui --app-id=eggentic.pilot.live` on live Hyprland `0.57.2`.

- **Rehearsed recovery pre-gate:** Fresh disposable `borderline-panel profile backup` -> `verify` (`parity=true`) -> simulated edit -> `verify` (`parity=false`, exit `1`) -> `restore` (`verified_parity=true`) -> `verify` (`parity=true`) passed and cleaned up before live focus execution.
- **Live host defect caught & fixed:** Hyprland `0.57.2` evaluates `hyprctl dispatch` through Lua (`hl.dsp.focus({ window = "address:<addr>" })`) and rejects bare legacy `hyprctl dispatch focuswindow address:<addr>` with exit status `7`. `internal/live/adapter.go` now dispatches `hl.dsp.focus` first (after strict `^0x[0-9a-fA-F]+$` validation) with automatic fallback to legacy `focuswindow` for older Hyprland versions (`TestLegacyHyprlandFallback` verified).
- **Live `borderline-panel doctor --session eggentic-pilot-live`:** All 5 checks reported `[ok]` (`omarchy_shell`, `herdr_schema`, `herdr_session`, `hyprland_compositor`, `omarchy_plugin_validator`).
- **Live trial results (redacted; raw compositor addresses replaced with logical labels):**

| Check | Expected | Observed | Side Effects | Result |
|---|---|---|---|---|
| `LIVE-01` Background event never steals focus | `rejected (focus-unchanged)` | `rejected (focus-unchanged)` | L:0 A:0 S:0 | PASS |
| `LIVE-02` Deliberate focus on live blocked pane (not approval) | `focused (pane=w1:p1 verified=true approval=false)` | `focused (w=win-herdr p=w1:p1 approval=false)` | L:0 A:0 S:0 | PASS |
| `LIVE-03` Back returns to recorded prior window | `returned (prior-window verified=true)` | `returned (w=win-prior verified=true)` | L:0 A:0 S:0 | PASS |
| `LIVE-04` Disconnect blocks stale focus until refresh | `refresh (focus-unchanged)` | `refresh (focus-unchanged)` | L:0 A:0 S:0 | PASS |
| `LIVE-05` Stale ProcessGen replay rejected after reconnect | `stale (focus-unchanged)` | `stale (focus-unchanged)` | L:0 A:0 S:0 | PASS |
| `LIVE-06` Forged approve/submit/launch rejected | `rejected (focus-unchanged)` | `rejected (focus-unchanged)` | L:0 A:0 S:0 | PASS |
| `LIVE-07` Detached session refuses relaunch | `detached (pane=w1:p1 focus-unchanged)` | `detached (focus-unchanged)` | L:0 A:0 S:0 | PASS |

- **Cleanup & rollback:** Disposable terminal window closed, disposable Herdr server stopped, temporary `XDG_CONFIG_HOME` removed, and active focus verified restored to the prior window (`post_trial_active_window=prior_restored`).

## Stage 2 · Workspace continuity restore matrix (fixtures)

Exercised via `internal/workspace` (`go test -race -v ./internal/workspace/...`) and `go run ./cmd/borderline-panel restore --markdown`. Maps AETHER modes (`tiling`, `scrolling`, `freeform`) onto Omarchy `4.0` workspace helpers (`dwindle`, `scrolling`, `floating` via `o.workspace_mode` + `omarchy-hyprland-workspace-layout-current`) and Hyprland `0.57` Lua window dispatchers (`hl.dsp.window.float` / `resize` / `move` / `move_to_workspace_silent`, with legacy fallback). Side-effect counts record **C**losed unexpected apps, **R**esubmitted work, and **D**uplicate launches.

| Case | Category | Expected | Observed | Side Effects | Result |
|---|---|---|---|---|---|
| `R2-01` Tiling restore with best-effort proportions | `modes` | `mode=tiling(dwindle) ratios=0.40/0.60` | `mode=tiling(dwindle) ratios=0.40/0.60` | C:0 R:0 D:0 | PASS |
| `R2-02` Scrolling preserves exact window order | `modes` | `mode=scrolling order=[win-a win-b win-c]` | `mode=scrolling order=[win-a win-b win-c]` | C:0 R:0 D:0 | PASS |
| `R2-03` Freeform normalized work-area rectangles | `modes` | `mode=freeform(floating) rects=fitted` | `mode=freeform(floating) w1=864x840 w2=768x840` | C:0 R:0 D:0 | PASS |
| `R2-04` Delayed window arrives within deadline | `timing` | `matched=2 missing=0` | `matched=2 missing=0 polls=3` | C:0 R:0 D:0 | PASS |
| `R2-05` Delayed window timeout skips and offers repair | `timing` | `matched=1 timeout=browser repairs=1` | `matched=1 missing=1 repairs=1` | C:0 R:0 D:0 | PASS |
| `R2-06` Unplugged monitor clamps windows to laptop | `monitors` | `monitor=eDP-1 clamped=[DP-1] fits=true` | `monitor=eDP-1 clamped=[DP-1] fits=true` | C:0 R:0 D:0 | PASS |
| `R2-07` Missing notes role skipped with repair offer | `resilience` | `matched=1 missing=1 repair=notes` | `matched=1 missing=1 repairs=1` | C:0 R:0 D:0 | PASS |
| `R2-08` Already-open project reused without relaunch | `safety` | `reused=win-forge-open(ws=1) other(ws=3) dups=0` | `reused=win-forge-open(ws=1) other(ws=3) total_wins=2` | C:0 R:0 D:0 | PASS |
| `R2-09` Unexpected app preserved untouched (never closed) | `safety` | `preserved=1 music_untouched=true closed=0` | `preserved=1 music_present=true closed=0` | C:0 R:0 D:0 | PASS |
| `R2-10` Single Undo + offline restart snapshot | `recovery` | `dry=noop undo1=tiling+orig_rect undo2=none resub=0` | `undo1=true(mode=tiling) undo2=false rect_restored=true` | C:0 R:0 D:0 | PASS |

- **P1 regression after Stage 2 additions:** `go run ./cmd/borderline-panel replay` re-verified `20/20 passed (focus_safe=true)`.
- **Live workspace apply posture:** Dry-run planning is the default (`borderline-panel restore --plan <file>`); live compositor workspace mutation (`--live --apply`) remains pending explicit user authorization on a disposable workspace.

## UI & theme checks

- **Plugin manifest (`shell/plugins/borderline.panel/manifest.json`):** Validated cleanly with `omarchy plugin validate` (`schemaVersion: 1`, non-reserved ID, no symlinks, zero polling timers at idle, on-demand `Loader` for `PopupCard`).
- **UI safety (`shell/plugins/borderline.panel/Model.js`, `PlainText.qml`):** All plugin-owned text binds to `Text.PlainText`; shared tooltip text neutralizes `<`, `>`, `&`, and control bytes and enforces length/collection caps (`node --test tests/plugin-model.test.mjs`, 6/6 pass).
- **Bar widget states (`omarchy agent look plugin`):**
  - Idle (`pendingCount=0`): `60x26`, muted `AETHER` mark, zero QML errors
  - Pending (`pendingCount=1`, `previewSummary='<img src=x>'`): `110x26`, active `• 1 needs you`, zero QML errors
  - Stale (`queueStale=true`): `118x26`, active `AETHER · Stale`, zero QML errors
- **Panel preview (`PanelContent.qml`, offscreen render):**
  - Rendered both informational (`focusEnabled=false`) and stale (`queueStale=true`) states (`400x374` and `400x430`).
  - Caught and fixed two visual/QML defects during preview inspection: wrapped status/summary text to prevent clipping `not approval`, improved contrast on disabled `Focus pane` controls, and replaced `anchors.fill: parent` on the stale banner text with left/right/verticalCenter anchors to eliminate a QML `height` binding loop (`0` warnings on re-check).
- **Preview palette (`themes/eggentic-preview/colors.toml`):**
  - Verified by `omarchy agent look theme` against `wallpapers/Midnight-Observatory.png` in a temporary staging directory: **0** color/contrast problems (`#F5F5FF` on `#151A2C` = 15.94:1, `#AEB7D0` = 8.62:1, `#BCAFFF` = 8.81:1).
  - Retained known limitation: source wallpapers are `1536x1024` (below Omarchy's `1920x1080` theme-production floor); do not package as a production theme until higher-resolution art is supplied or scaled output is explicitly approved on native hardware.

## P2 · Stop playback pilot (C1, microphone OFF)

Executed independently from P1 focus via `internal/playback` (`go test -race -count=1 -v ./internal/playback/...`, 5/5 pass) and `go run ./cmd/borderline-panel measure` (offline fixture + supervised live PipeWire output). Every queued utterance is tagged with `(turn_id, device_generation)`. `Stop`, `Mute`, `Disconnect`, `Reconnect`, `Lock`, and sink errors invalidate both generations, clear queued synthesis, and immediately stop playback. Zero audio input/capture devices were opened.

| Output | Driver | Trials | Software Stop min/p50/p95/max (ms) | Sentence-2 Plays | Mute->Disc->Reconn->Lock | Crash->TextOnly | Acoustic Silence | Result |
|---|---|---:|---|---:|---|---|---|---|
| `output-fixture (synthetic-sink)` | `FakeSink` | 20 | 1.08 / 1.18 / 1.33 / 1.34 | 0 | PASS (0 replays) | PASS | UNVERIFIED | PASS (software) |
| `output-1 (built-in-analog)` | `PipeWire` | 20 | 1.04 / 1.16 / 1.44 / 1.53 | 0 | PASS (0 replays) | PASS | UNVERIFIED | PASS (software) |

- **Measurement method:** Software wall-clock timer from `Controller.Stop()` to `pw-play` process `SIGKILL` + `Wait` exit (`--raw --rate 48000 --channels 1 --format s16 --latency 20ms --volume 0.12`).
- **Honest acoustic caveat:** Software process termination (`1.44 ms` p95) does **not** prove audible acoustic silence latency at the listener's ears (PipeWire + ALSA hardware ring-buffer drain is not measured without an external microphone or hardware loopback). Acoustic timing is recorded as **UNVERIFIED** and the `<100 ms` fast-interruption claim remains blocked.
- **Missing outputs:** Bluetooth, USB audio, and HDMI outputs were not connected on this host during the run and remain **UNVERIFIED**.
- **Fallback posture:** Keep feedback **text-only** until external acoustic silence measurement passes on every supported output route.

## Stage 2 · Live disposable workspace restore trial (`U2`)

Authorized live rehearsal on an empty unused Hyprland workspace (`ws=9`, prior Omarchy mode `scrolling`, active user workspace `ws=3` untouched, `1` HiDPI monitor `eDP-1` at `2x` scale) using a temporary `--undo-file` (zero touches to `~/.config/hypr`, `~/.config/omarchy`, or `~/.local/state/aether`):

| Step | Command / Action | Expected | Observed | Result |
|---|---|---|---|---|
| `U2-01` | `borderline-panel restore --plan <disposable-freeform> --live` (dry-run) | Zero mutations, `undo=false`, missing roles skipped with repair hints | `DRY-RUN PLAN`, `ws=9 mode=freeform (floating)`, `matched=0 missing=2`, `undo=false` | PASS |
| `U2-02` | `borderline-panel restore --plan <disposable-freeform> --apply --live` | Apply `o.workspace_mode` (`floating`) + `omarchy-shell` refresh, persist single Undo, zero launches | `APPLIED`, `ws=9 mode=freeform (floating)`, wait timeout skipped missing roles with repair offers, `undo=true` | PASS |
| `U2-03` | `borderline-panel restore --undo --live` (first Undo) | Revert `ws=9` to `scrolling`, consume persisted Undo file (one-shot) | `undone=true mode=scrolling`, Undo file removed, active `ws=3` and 4 user windows intact | PASS |
| `U2-04` | `borderline-panel restore --undo --live` (second Undo) | Clean no-op after one-shot consumption | `undone=false` (`no prior layout change recorded for Undo`) | PASS |

- **Live defect caught & fixed:** During `U2-03`, `captureUndoRecord` recorded all 4 open windows on unrelated workspaces (`ws 1, 2, 3, 5`) and issued no-op `hl.dsp.window.move` dispatches to their existing workspaces (`restored=4`). While this live-verified `F1`'s Hyprland `0.57.2` Lua `hl.dsp.window.move({ workspace, follow = false, window })` dispatcher with zero visual drift, `captureUndoRecord` was tightened immediately afterward to scope Undo strictly to windows on `snap.WorkspaceID` or explicitly touched by `plan.Actions` (`TestUndoScopesStrictlyToTargetWorkspaceAndTouchedWindows`).
- **Scope caveat:** Live window placement (`PlaceFloating` + `SetTileRatio`) on a spawned disposable window remains `UNVERIFIED` on live Hyprland (no disposable window was spawned during `U2` to keep the session non-disruptive; covered by deterministic unit tests and the 10-case Stage 2 matrix).

## Re-run commands

```bash
go test -race -count=1 ./...
go run ./cmd/borderline-panel doctor
go run ./cmd/borderline-panel focus
go run ./cmd/borderline-panel focus --live --session <disposable-session> --app-id <deterministic-app-id> --markdown
go run ./cmd/borderline-panel replay
go run ./cmd/borderline-panel restore
go run ./cmd/borderline-panel restore --plan <disposable-snapshot.json> --live
go run ./cmd/borderline-panel restore --undo --live --undo-file <path>
go run ./cmd/borderline-panel measure
go run ./cmd/borderline-panel measure --live --trials 20
node --test tests/plugin-model.test.mjs
omarchy plugin validate shell/plugins/borderline.panel
```

## Remaining prerequisites before enabling interactive shell actions or speech

1. Keep the Quickshell bar widget informational until Stage 2 authorization and explicit user review of interactive IPC wiring.
2. Attach a permitted external acoustic measurement (and test additional Bluetooth/USB/HDMI outputs when available) before enabling speech feedback or claiming `<100 ms` acoustic stop latency.
3. Re-estimate Stage 2 workspace continuity using the verified live P1 results and Hyprland `0.57` Lua dispatcher constraints above.
