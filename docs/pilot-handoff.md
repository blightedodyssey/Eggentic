# Eggentic · Antigravity Pilot Handoff (`antigravity/pilot-p1`)

[Project home](../README.md) · [Root handoff](../HANDOFF.md) · [Engineering plan](build-plan.md) · [Pilot results](pilot-p1-results.md) · [Rollback instructions](pilot-rollback.md)

**Start here after refreshing the session.** Do not edit root `HANDOFF.md` on this branch so `antigravity/pilot-p1` stays merge-clean against `master` and any parallel branch.

## Current state

- **Branch:** `antigravity/pilot-p1` (branched from `master` at `3ffa64c`; local commits ahead of `origin/antigravity/pilot-p1` — push when authorized)
- **Latest implementation commit:** `2eed8b3` (*Add Stage 2 workspace continuity engine, 10-case restore matrix, and aether restore CLI*)
- **Completed & verified:**
  - Disposable profile backup, SHA-256 parity verification, and user-drift diff refusal (`internal/profile`, 2/2 tests + fresh Step 3 CLI rehearsal)
  - Single stdlib-only Go coordinator (`cmd/aether`, `internal/queue`, `internal/live`, `internal/workspace`, `internal/doctor`, `internal/playback`)
  - 20-case P1 focus matrix (`internal/pilot`: 20/20 PASS, `focus_safe=true`, `Launches: 0, Approvals: 0, Submits: 0`)
  - Opt-in `--live` Hyprland + Herdr `FocusAdapter` (`internal/live`: `go test -race` 6/6 PASS) + live disposable P1 focus trial (`LIVE-01`..`LIVE-07` 7/7 PASS, `L:0 A:0 S:0`, prior window restored, detached refusal verified, zero touches to `~/.config/herdr`, `~/.config/omarchy`, or `~/.config/hypr`; caught & fixed Hyprland `0.57` Lua `hl.dsp.focus` dispatch syntax with legacy `focuswindow` fallback)
  - Stage 2 workspace continuity (`internal/workspace` + `aether restore`): dry-run planner, tiling/scrolling/freeform restore engine mapped onto Omarchy `4.0` `o.workspace_mode` + Hyprland `0.57` Lua `hl.dsp.window.*` dispatchers, monitor-unplug clamping to laptop primary, delayed-window deadline wait, single Undo, offline snapshot persistence, and 10-case acceptance matrix (`R2-01`..`R2-10` 10/10 PASS, `restore_safe=true`, `C:0 R:0 D:0`) + P1 20/20 regression pass
  - Isolated Quickshell plugin preview (`shell/plugins/eggentic.aether`: `omarchy plugin validate` PASS, `node --test tests/plugin-model.test.mjs` 6/6 PASS, live Wayland `2x` HiDPI renders clean, live layer-shell `KeyboardPanel` + `PanelKeyCatcher` open/close verified with `0` plugin warnings)
  - Preview-only palette (`themes/eggentic-aether-preview/colors.toml`: 0 color/contrast issues via `omarchy agent look theme`; documented `1536x1024 < 1920x1080` wallpaper size note retained)
  - Read-only live Stage 0 host baseline: `aether doctor` verified `hyprland_compositor [ok]` (`1` HiDPI monitor at `2x` scale); confirmed all 5 candidate shortcuts (`Super+A`, `Super+L`, `Super+D`, `Right Alt`, `Super+Tab`) are already owned on the host; confirmed an existing personal `aether` theme is present (never overwrite); verified `omarchy-launch-tui --app-id` pass-through; confirmed default `herdr` daemon remained unstarted
  - Independent C1 / P2 playback interruption pilot (`internal/playback` + `aether measure`, microphone OFF): `go test -race` 5/5 PASS; live `aether measure --live --trials 20` on `output-1 (built-in-analog)` (`PipeWire`) recorded software stop min `1.04` / p50 `1.16` / p95 `1.44` / max `1.53 ms`, `0` sentence-2 plays, `0` post-mute replays across disconnect/reconnect/lock, crash-to-text-only PASS; acoustic silence latency honestly marked `UNVERIFIED` (keep text-only fallback)
- **Next scope (awaiting user decision):**
  1. Build `aether preview` (typed proposal & authorization contract — `docs/build-plan.md` §4 "Who can authorize an action?" + 5th of 6 coordinator commands) and/or local Unix-socket IPC (`$XDG_RUNTIME_DIR/aether/`) for the Quickshell plugin.
  2. Run a live disposable Stage 2 workspace restore dry-run/apply/undo rehearsal on an unused Hyprland workspace (with explicit authorization).
  3. Optionally measure external acoustic silence latency for P2 (and test Bluetooth/USB/HDMI outputs when connected) before lifting the text-only speech fallback.

## Exact next steps

### Step 1 · Orient & verify clean baseline

Run at the repository root on branch `antigravity/pilot-p1`:

```bash
git status -sb
git log -3 --oneline
git fetch origin
go test -race -count=1 ./...
go run ./cmd/aether measure
node --test tests/plugin-model.test.mjs
omarchy plugin validate shell/plugins/eggentic.aether
```

Confirm no unexpected changes exist on `master` or parallel remote branches before editing.

### Step 2 · Live Stage 0 baseline & C1 / P2 playback pilot (Completed)

Both authorized stages are recorded (redacted) in [docs/pilot-p1-results.md](pilot-p1-results.md):

- **Stage 0 findings to carry forward:** Do not claim `Super+A`, `Super+L`, `Super+D`, `Right Alt`, or `Super+Tab` by default (all 5 are owned on the host). Keep `themes/eggentic-aether-preview` strictly separate from the host's personal `aether` theme.
- **P2 posture:** Software stop and mute/disconnect/reconnect/lock safety pass (`0` sentence-2 plays, `0` post-mute replays), while external acoustic silence latency remains `UNVERIFIED` and Bluetooth/USB/HDMI outputs were not connected. Keep feedback text-only until external acoustic verification passes.

### Step 3 · Opt-in live Hyprland + Herdr focus pilot (Completed)

Authorized and recorded (redacted) in [docs/pilot-p1-results.md](pilot-p1-results.md):

- **Disposable recovery pre-gate:** Fresh `aether profile backup` / `verify` / `restore` rehearsal passed with SHA-256 parity and drift detection without touching `~/.config/omarchy`, `~/.config/hypr`, or `~/.config/herdr`.
- **Opt-in live `FocusAdapter` (`internal/live`):** Added Hyprland (`hyprctl`) + Herdr (`herdr --session`) `queue.FocusAdapter` behind `aether focus --live --app-id <id>`, with deterministic `--app-id` pairing (never window title alone), FNV-64a `ProcessGen` derived from `terminal_id` + `shell_pid`, zero launch/approve/submit code paths, and Hyprland `0.57` Lua `hl.dsp.focus` dispatch + legacy `focuswindow` fallback (`go test -race ./internal/live/...` 6/6 PASS).
- **Live disposable P1 trial:** `LIVE-01`..`LIVE-07` all PASSED (`7/7`, `Launches: 0, Approvals: 0, Submits: 0`) against an isolated `XDG_CONFIG_HOME` Herdr `0.9.5` session and disposable `--app-id=eggentic.pilot.live` window on live Hyprland `0.57.2`.

### Step 4 · Next decisions

1. **Optional P2 acoustic / multi-output follow-up:** If an external acoustic measurement path or Bluetooth/USB/HDMI output is attached, re-run `aether measure --live --trials 20` and record per-output acoustic silence latency before lifting the text-only speech fallback.
2. **Re-estimate Stage 2:** Scope workspace continuity and any interactive bar-widget IPC using the verified live P1 results and Hyprland `0.57` Lua dispatcher constraints.
3. **Branch review / PR:** Run a public release redaction check (`git diff master..HEAD`) and open a PR when ready; never push directly to `master`.

## Boundaries & invariants to preserve

- **Out of scope until separately authorized:** C2 microphone capture / voice commands, live Obsidian vault writes, applying `themes/eggentic-aether-preview` to personal apps, overwriting any existing theme (personal `aether` theme exists on host), background systemd services, package installation, or pushing directly to `master`.
- **Commit identity:** Repo-local git identity is pinned to `blightedodyssey <132093976+blightedodyssey@users.noreply.github.com>`.
- **Code, shortcut & audio invariants:**
  - `blocked` never implies approval (`TrustedStructuredApproval == true` required).
  - Never bind `Super+A`, `Super+L`, `Super+D`, `Right Alt`, or `Super+Tab` by default (all 5 are owned on the live host).
  - Never report software stop timing as acoustic silence latency; keep feedback text-only until external acoustic verification (`<100 ms` p95) passes on every supported output.
  - All QML text sinks use `Text.PlainText`; shared tooltips/notifications sanitize via `Model.js`; keep `BarWidget.qml` on-demand `KeyboardPanel` + `PanelKeyCatcher` with `0` plugin warnings.
  - Keep single logic files at or under 500 lines, zero external Go/Node dependencies unless justified, keep public docs redacted, and run the SEMD gate before every commit or push.
