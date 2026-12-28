# Eggentic · Antigravity Pilot Handoff (`antigravity/pilot-p1`)

[Project home](../README.md) · [Root handoff](../HANDOFF.md) · [Engineering plan](build-plan.md) · [Pilot results](pilot-p1-results.md) · [Rollback instructions](pilot-rollback.md)

**Start here after refreshing the session.** Do not edit root `HANDOFF.md` on this branch so `antigravity/pilot-p1` stays merge-clean against `master` and any parallel branch.

## Current state

- **Branch:** `antigravity/pilot-p1` (branched from `master` at `3ffa64c`, pushed to `origin/antigravity/pilot-p1`)
- **Latest pushed implementation commit:** `f6a385c` (*Complete live Stage 0 baseline and C1/P2 playback interruption pilot*)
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

1. **Rehearse disposable profile recovery:** Run `aether profile backup`, `verify`, and `restore` on a fresh disposable test profile directory and confirm SHA-256 parity and drift refusal (`docs/pilot-rollback.md`). Never touch `~/.config/omarchy` or `~/.config/hypr` directly.
2. **Build opt-in live `FocusAdapter` (`--live`):** Add a live Hyprland (`hyprctl`) + Herdr (`herdr api`) implementation of `queue.FocusAdapter` behind an explicit `--live` opt-in flag (`aether focus --live` / `aether doctor`), verifying:
   - Deliberate focus only (background events never steal focus).
   - `Back` returns to the recorded prior window and never reopens a closed window.
   - Stale `(PaneID, ProcessGen, EventRev)` replay after disconnect/reconnect is rejected with `Launches: 0, Approvals: 0, Submits: 0`.
   - Terminal pairing uses deterministic `--app-id` (never window title alone).
3. **Run live disposable P1 check:** Exercise against a disposable Herdr session while keeping the Quickshell bar widget strictly informational until live P1 focus verification passes and is recorded (redacted) in [docs/pilot-p1-results.md](pilot-p1-results.md).
4. **Optional P2 acoustic / multi-output follow-up:** If an external acoustic measurement path or Bluetooth/USB/HDMI output is attached, re-run `aether measure --live --trials 20` and record per-output acoustic silence latency before lifting the text-only speech fallback.
5. **Re-estimate Stage 2:** Re-estimate workspace continuity only after live P1 results are recorded.

## Boundaries & invariants to preserve

- **Out of scope until separately authorized:** C2 microphone capture / voice commands, live Obsidian vault writes, applying `themes/eggentic-aether-preview` to personal apps, overwriting any existing theme (personal `aether` theme exists on host), background systemd services, package installation, or pushing directly to `master`.
- **Commit identity:** Repo-local git identity is pinned to `blightedodyssey <132093976+blightedodyssey@users.noreply.github.com>`.
- **Code, shortcut & audio invariants:**
  - `blocked` never implies approval (`TrustedStructuredApproval == true` required).
  - Never bind `Super+A`, `Super+L`, `Super+D`, `Right Alt`, or `Super+Tab` by default (all 5 are owned on the live host).
  - Never report software stop timing as acoustic silence latency; keep feedback text-only until external acoustic verification (`<100 ms` p95) passes on every supported output.
  - All QML text sinks use `Text.PlainText`; shared tooltips/notifications sanitize via `Model.js`; keep `BarWidget.qml` on-demand `KeyboardPanel` + `PanelKeyCatcher` with `0` plugin warnings.
  - Keep single logic files at or under 500 lines, zero external Go/Node dependencies unless justified, keep public docs redacted, and run the SEMD gate before every commit or push.
