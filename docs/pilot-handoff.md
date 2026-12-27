# Eggentic · Antigravity Pilot Handoff (`antigravity/pilot-p1`)

[Project home](../README.md) · [Root handoff](../HANDOFF.md) · [Engineering plan](build-plan.md) · [Pilot results](pilot-p1-results.md) · [Rollback instructions](pilot-rollback.md)

**Start here after refreshing the session.** Do not edit root `HANDOFF.md` on this branch so `antigravity/pilot-p1` stays merge-clean against `master` and any parallel branch.

## Current state

- **Branch:** `antigravity/pilot-p1` (branched from `master` at `3ffa64c`)
- **Latest pilot commit:** `1bc4165` (*Add isolated A+B pilot: Go focus queue, 20-case P1 matrix, and plugin preview*)
- **Completed & verified (offline / fixtures):**
  - Disposable profile backup, SHA-256 parity verification, and user-drift diff refusal (`internal/profile`, 2/2 tests + stock `shell.json` CLI rehearsal)
  - Single stdlib-only Go coordinator (`cmd/aether`, `internal/queue`, `internal/doctor`)
  - 20-case P1 focus matrix (`internal/pilot`: 20/20 PASS, `focus_safe=true`, `Launches: 0, Approvals: 0, Submits: 0`)
  - Isolated Quickshell plugin preview (`shell/plugins/eggentic.aether`: `omarchy plugin validate` PASS, `node --test tests/plugin-model.test.mjs` 6/6 PASS, offscreen `BarWidget` and `PanelContent` renders clean with 0 QML errors/warnings)
  - Preview-only palette (`themes/eggentic-aether-preview/colors.toml`: 0 color/contrast issues via `omarchy agent look theme`; documented `1536x1024 < 1920x1080` wallpaper size note retained)
- **Authorized for the next session (user explicitly approved):**
  1. Run the **read-only live Stage 0 baseline** on the host Wayland/Hyprland session.
  2. Build and run the independent **C1 / P2 playback interruption harness** (microphone OFF).

## Exact next steps

### Step 1 · Orient & verify clean baseline

Run at the repository root on branch `antigravity/pilot-p1`:

```bash
git status -sb
git log -3 --oneline
git fetch origin
go test -count=1 ./...
node --test tests/plugin-model.test.mjs
omarchy plugin validate shell/plugins/eggentic.aether
```

Confirm no unexpected changes exist on `master` or parallel remote branches before editing.

### Step 2 · Run the read-only live Stage 0 check (host session)

Inspect live host capabilities without mutating `~/.config/omarchy`, `~/.config/hypr`, themes, or services:

1. `go run ./cmd/aether doctor` — verify `hyprland_compositor` transitions from `unverified` to `ok`.
2. Check monitor geometry and scale (`hyprctl monitors -j`).
3. Check active shortcut ownership (`hyprctl binds -j`) against `Super + A`, `Super + L`, `Super + D`, `Right Alt`, and `Super + Tab`.
4. Check loaded shell plugins (`omarchy plugin list --json`) and verify whether a personal Aether theme already exists (never overwrite it).
5. Verify terminal `--app-id` pairing behavior with `omarchy-launch-tui` and live `herdr api snapshot`.
6. Run on-screen `omarchy agent look plugin shell/plugins/eggentic.aether` (and verify `PopupCard` opens, dismisses on click-outside/Escape, and leaves zero QML errors on the live Wayland session).
7. Record only **redacted pass/fail capability summaries** in [docs/pilot-p1-results.md](pilot-p1-results.md). Keep hostnames, usernames, private paths, personal bindings, and live window titles out of the public repository.

### Step 3 · Build and run the C1 / P2 playback interruption pilot

Keep C1 completely independent from P1 focus and leave the **microphone OFF**:

1. Add a focused stdlib-only Go package (`internal/playback`) and wire `aether measure` in `cmd/aether/main.go`.
2. Tag every queued utterance with `(turn_id, device_generation)`. Stopping or muting must invalidate both, clear queued synthesis, and immediately stop playback so a second queued sentence **never** plays.
3. Build a deterministic unit test suite first (fake audio sink proving cancellation, mute, disconnect/reconnect, lock, and zero replay of sentence 2).
4. With explicit local playback on approved output devices, run **20 interruption trials per supported output** (`docs/build-plan.md#pilot-decision`):
   - Queue two synthetic local sentences; interrupt sentence 1 with `Stop`.
   - Test mute followed by output disconnect, reconnect, and session lock.
   - Report per-output stop latency and measurement method honestly: **do not report software/button stop timing as acoustic silence latency** — mark acoustic timing `UNVERIFIED` unless measured externally.
5. Record C1/P2 results and fallback posture in [docs/pilot-p1-results.md](pilot-p1-results.md). If any output replays after mute or fails safety checks, disable speech on that route and keep feedback text-only.

### Step 4 · Gate before connecting live focus adapters

Only after Steps 2 and 3 are recorded:

1. Rehearse `aether profile backup` on a fresh disposable test profile directory and verify hash parity (`docs/pilot-rollback.md`).
2. Keep the live Hyprland + Herdr `FocusAdapter` behind an explicit opt-in flag (`--live`) while keeping the bar widget informational until live P1 focus verification passes.
3. Re-estimate Stage 2 (workspace continuity) before expanding scope.

## Boundaries & invariants to preserve

- **Out of scope until separately authorized:** C2 microphone capture / voice commands, live Obsidian vault writes, applying `themes/eggentic-aether-preview` to personal apps, overwriting any existing theme, background systemd services, package installation, or pushing directly to `master`.
- **Commit identity:** Repo-local git identity is pinned to `blightedodyssey <132093976+blightedodyssey@users.noreply.github.com>`.
- **Code & UI invariants:**
  - `blocked` never implies approval (`TrustedStructuredApproval == true` required).
  - All QML text sinks use `Text.PlainText`; shared tooltips/notifications sanitize via `Model.js`.
  - Keep single logic files at or under 500 lines, zero external Go/Node dependencies unless justified, and run the SEMD gate before every commit or push.
