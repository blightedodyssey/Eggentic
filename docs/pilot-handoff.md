# Eggentic · Antigravity Pilot Handoff (`antigravity/pilot-p1`)

[Project home](../README.md) · [Root handoff](../HANDOFF.md) · [Engineering plan](build-plan.md) · [Pilot results](pilot-p1-results.md) · [Rollback instructions](pilot-rollback.md)

**Start here after refreshing the session.** Do not edit root `HANDOFF.md` on this branch so `antigravity/pilot-p1` stays merge-clean against `master` and any parallel branch.

## Current state

- **Branch:** `antigravity/pilot-p1` (branched from `master` at `3ffa64c`)
- **Completed & verified:**
  - Disposable profile backup, SHA-256 parity verification, and user-drift diff refusal (`internal/profile`, 2/2 tests + stock `shell.json` CLI rehearsal)
  - Single stdlib-only Go coordinator (`cmd/aether`, `internal/queue`, `internal/doctor`, `internal/playback`)
  - 20-case P1 focus matrix (`internal/pilot`: 20/20 PASS, `focus_safe=true`, `Launches: 0, Approvals: 0, Submits: 0`)
  - Isolated Quickshell plugin preview (`shell/plugins/eggentic.aether`: `omarchy plugin validate` PASS, `node --test tests/plugin-model.test.mjs` 6/6 PASS, live Wayland `2x` HiDPI renders clean, live layer-shell `KeyboardPanel` + `PanelKeyCatcher` open/close verified with `0` plugin warnings after fixing a `strings: strings` self-binding defect)
  - Preview-only palette (`themes/eggentic-aether-preview/colors.toml`: 0 color/contrast issues via `omarchy agent look theme`; documented `1536x1024 < 1920x1080` wallpaper size note retained)
  - Read-only live Stage 0 host baseline: `aether doctor` verified `hyprland_compositor [ok]` (`1` HiDPI monitor at `2x` scale); confirmed all 5 candidate shortcuts (`Super+A`, `Super+L`, `Super+D`, `Right Alt`, `Super+Tab`) are already owned on the host; confirmed an existing personal `aether` theme is present (never overwrite); verified `omarchy-launch-tui --app-id` pass-through; confirmed no `herdr` daemon is running
  - Independent C1 / P2 playback interruption pilot (`internal/playback` + `aether measure`, microphone OFF): `go test -race` 5/5 PASS; live `aether measure --live --trials 20` on `output-1 (built-in-analog)` (`PipeWire`) recorded software stop min `1.04` / p50 `1.16` / p95 `1.44` / max `1.53 ms`, `0` sentence-2 plays, `0` post-mute replays across disconnect/reconnect/lock, crash-to-text-only PASS; acoustic silence latency honestly marked `UNVERIFIED` (keep text-only fallback)
- **Next scope (awaiting user authorization before mutating live adapters/profiles):**
  1. Rehearse disposable profile backup/verify/restore and connect a read-only/opt-in `--live` Hyprland + Herdr `FocusAdapter` against a disposable Herdr session.
  2. Optionally measure external acoustic silence latency for P2 (and test additional Bluetooth/USB/HDMI outputs when connected).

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

### Step 3 · Gate before connecting live focus adapters (Next)

Only after explicit user authorization for live disposable-session focus trials:

1. Rehearse `aether profile backup` / `verify` / `restore` on a fresh disposable test profile directory and verify hash parity (`docs/pilot-rollback.md`).
2. Add a live Hyprland + Herdr `FocusAdapter` behind an explicit opt-in flag (`--live`) while keeping the bar widget informational until live P1 focus verification passes against a disposable Herdr session.
3. Re-estimate Stage 2 (workspace continuity) before expanding scope.

## Boundaries & invariants to preserve

- **Out of scope until separately authorized:** C2 microphone capture / voice commands, live Obsidian vault writes, applying `themes/eggentic-aether-preview` to personal apps, overwriting any existing theme, background systemd services, package installation, or pushing directly to `master`.
- **Commit identity:** Repo-local git identity is pinned to `blightedodyssey <132093976+blightedodyssey@users.noreply.github.com>`.
- **Code & UI invariants:**
  - `blocked` never implies approval (`TrustedStructuredApproval == true` required).
  - All QML text sinks use `Text.PlainText`; shared tooltips/notifications sanitize via `Model.js`.
  - Keep single logic files at or under 500 lines, zero external Go/Node dependencies unless justified, and run the SEMD gate before every commit or push.
