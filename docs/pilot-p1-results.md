# Eggentic · Isolated A + B Pilot Results (P1 & Preview)

[Project home](../README.md) · [Session handoff](../HANDOFF.md) · [Engineering plan](build-plan.md) · [Rollback instructions](pilot-rollback.md)

## Status summary

- **Branch:** `antigravity/pilot-p1` (branched from `master` at `3ffa64c`)
- **Scope exercised:** Isolated **Scope A** (Quickshell plugin + preview-only palette) and **Scope B** (Go review-queue coordinator + synthetic fixture P1 matrix + disposable profile recovery)
- **Outside scope (not started):** C1 audio playback / P2 interruption trial, C2 microphone capture, live compositor focus switching, background service startup, package installation, and Obsidian vault writes
- **Fallback posture:** Keep the review queue **informational** until live Hyprland + Herdr verification runs against a disposable test profile

| Gate | Status | Evidence |
|---|---|---|
| Disposable profile recovery | **PASS (rehearsed)** | `go test -v ./internal/profile` (2/2 pass) + `aether profile backup/verify/restore` round-trip on stock `shell.json` verified SHA-256 parity and user-drift diff refusal |
| P1 · Find and return (fixtures) | **PASS (20/20)** | `go test -v ./internal/pilot` and `go run ./cmd/aether replay` — 0 failures, 0 unintended launches/approvals/submits |
| End-to-end blocked -> Back -> stale replay | **PASS (fixtures)** | `go run ./cmd/aether focus` — verified `blocked` is not approval, exact `Back` return, and stale ID replay rejected after reconnect |
| Plugin manifest & UI safety | **PASS** | `omarchy plugin validate shell/plugins/eggentic.aether` + `node --test tests/plugin-model.test.mjs` (6/6 pass: markup neutralization, length/count caps, non-approval label, stale blocking) |
| Bar widget & panel QML checks | **PASS (offscreen)** | `omarchy agent look plugin` rendered idle (`60x26`), pending (`110x26`, with markup-shaped tooltip input), and stale (`118x26`) with zero QML errors; `PanelContent.qml` rendered clean (`400x430`) with zero warnings after fixing a height binding loop on the stale banner |
| Preview palette contrast | **PASS (colors) / NOTE (wallpaper)** | `omarchy agent look theme` passed all required key and contrast checks on `#151A2C`; reported the documented wallpaper resolution limitation (`1536x1024 < 1920x1080`) |
| Live compositor / Herdr socket trial | **UNVERIFIED** | Hyprland compositor socket was unreachable from the isolated build environment (`aether doctor` reports `hyprland_compositor [unverified]`); on-screen layer-shell `PopupCard` open and live shortcut conflict inspection remain pending |
| P2 · Stop playback (C1) | **UNVERIFIED (deferred)** | Requires separate playback authorization and per-output acoustic measurement; microphone stays off |

## Capability check (`aether doctor`)

Read-only check run without modifying system state or reading secrets:

- `omarchy_shell`: `ok` — installed Omarchy shell `4.0.0.alpha`
- `herdr_schema`: `ok` — `herdr 0.9.5`; verified `events.subscribe`, `pane.agent_status_changed`, `agent.focus`, `agent.list`, `pane.list`, and `client` in bundled JSON schema
- `omarchy_plugin_validator`: `ok` — `omarchy-plugin-validate` available
- `hyprland_compositor`: `unverified` — compositor socket unreachable from the isolated environment; live monitor scale, binding ownership, and window pairing checks remain pending

## P1 · 20-case focus matrix (synthetic fixtures)

All 20 cases ran through the real Go reducer (`internal/queue`) and deterministic `FakeAdapter` via `go run ./cmd/aether replay --markdown`. Side-effect counts record unintended **L**aunches, **A**pprovals, and **S**ubmits.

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

## UI & theme checks

- **Plugin manifest (`shell/plugins/eggentic.aether/manifest.json`):** Validated cleanly with `omarchy plugin validate` (`schemaVersion: 1`, non-reserved ID `eggentic.aether`, no symlinks, zero polling timers at idle, on-demand `Loader` for `PopupCard`).
- **UI safety (`shell/plugins/eggentic.aether/Model.js`, `PlainText.qml`):** All plugin-owned text binds to `Text.PlainText`; shared tooltip text neutralizes `<`, `>`, `&`, and control bytes and enforces length/collection caps (`node --test tests/plugin-model.test.mjs`, 6/6 pass).
- **Bar widget states (`omarchy agent look plugin`):**
  - Idle (`pendingCount=0`): `60x26`, muted `AETHER` mark, zero QML errors
  - Pending (`pendingCount=1`, `previewSummary='<img src=x>'`): `110x26`, active `• 1 needs you`, zero QML errors
  - Stale (`queueStale=true`): `118x26`, active `AETHER · Stale`, zero QML errors
- **Panel preview (`PanelContent.qml`, offscreen render):**
  - Rendered both informational (`focusEnabled=false`) and stale (`queueStale=true`) states (`400x374` and `400x430`).
  - Caught and fixed two visual/QML defects during preview inspection: wrapped status/summary text to prevent clipping `not approval`, improved contrast on disabled `Focus pane` controls, and replaced `anchors.fill: parent` on the stale banner text with left/right/verticalCenter anchors to eliminate a QML `height` binding loop (`0` warnings on re-check).
- **Preview palette (`themes/eggentic-aether-preview/colors.toml`):**
  - Verified by `omarchy agent look theme` against `wallpapers/Midnight-Observatory.png` in a temporary staging directory: **0** color/contrast problems (`#F5F5FF` on `#151A2C` = 15.94:1, `#AEB7D0` = 8.62:1, `#BCAFFF` = 8.81:1).
  - Retained known limitation: source wallpapers are `1536x1024` (below Omarchy's `1920x1080` theme-production floor); do not package as a production theme until higher-resolution art is supplied or scaled output is explicitly approved on native hardware.

## Re-run commands

```bash
go test -v ./...
go run ./cmd/aether doctor
go run ./cmd/aether focus
go run ./cmd/aether replay
node --test tests/plugin-model.test.mjs
omarchy plugin validate shell/plugins/eggentic.aether
```

## Remaining prerequisites before enabling live focus

1. Run `aether doctor` and live Hyprland/Herdr read-only inspection on an unlocked host session (monitors, scale, active user shortcuts, terminal `--app-id` ownership).
2. Visually inspect on-screen `PopupCard` open/close and Escape handling in a disposable profile before adding `eggentic.aether` to any live bar.
3. Run the independent C1 / P2 playback interruption test separately before enabling audio feedback.
