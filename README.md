# Eggentic

**AETHER is a proposed Omarchy desktop for people who work with several agents at once.** Ask “What needs me?” and the desktop should take you to the right pane. Say “Go back” and return to the window you left.

**Design study · No installer or running desktop yet.** Screens contain fictional tasks and example data. Performance numbers are targets.

[Session handoff](HANDOFF.md) · [Illustrated guide · 24 pages](docs/field-guide.pdf) · [Engineering plan](docs/build-plan.md) · [Retrospective](docs/review.md)

![AETHER Home with a single code review waiting against an alpine night sky](previews/home.png)

## One panel, three verbs

| Do | Make | Arrange |
|---|---|---|
| Focus a review, dictate a note or prepare a download. | Draft a skill, CLI profile, MCP connection, API action or HTML view. | Tile, scroll, float, pin and restore by voice or pointer. |

## First pilot

1. **Find the right pane and return.** Test selection and Back with duplicate names, stale events and disconnected clients. Leave the queue informational if a target cannot be matched reliably.
2. **Stop queued speech.** With playback permission, interrupt a local sample and reconnect the output. No buffered sentence may resume. Keep the microphone off until a separate voice trial.

Both experiments are pending. The [pilot decision](docs/build-plan.md#pilot-decision) defines the evidence required before expanding the build.

![Forge tiled review with an editor, terminal and agent panels](previews/AETHER-Forge.png)

| Build a skill with sample data | Trace a single task |
|---|---|
| ![Make panel showing a draft skill](previews/AETHER-Make.png) | ![Local activity map showing a draft waiting for review](previews/activity.png) |

## What we want to prove

- **Context survives a layout change.** Use Hyprland for windows and Herdr for terminal sessions. Preserve a human-readable handoff in a selected project vault.
- **Speech can be interrupted immediately.** Separate stopping output, stopping capture and cancelling a job. Keep authentication and protected decisions in their original interfaces.
- **The tool list stays short.** Resolve local navigation without an LLM. Give the selected agent only relevant actions and explicit project context.
- **The activity map is honest.** Show observed transitions, permission boundaries and unknowns. This design borrows the relationship model of [Skydive](https://github.com/skydive-project/skydive), without deploying network probes.

## Wallpaper studies

Four original AI-generated PNGs at 1536 × 1024. Each keeps the 3:2 composition. Preview at your actual display scale before deciding on production art.

| [Midnight Observatory](wallpapers/Midnight-Observatory.png) | [Ember Fold](wallpapers/Ember-Fold.png) |
|---|---|
| ![A mountain observatory under a warm moon](wallpapers/Midnight-Observatory.png) | ![Sculpted orange paper on plum](wallpapers/Ember-Fold.png) |
| [Pelagic](wallpapers/Pelagic.png) | [Solar Arc](wallpapers/Solar-Arc.png) |
| ![A manta ray in teal water](wallpapers/Pelagic.png) | ![A blue circular portal with a sunlit staircase](wallpapers/Solar-Arc.png) |

## Status and updates

The default branch is **master**. Keep a visible distinction between ideas, prototypes and measured behaviour. Each approved change should include its evidence, risks and rollback route. Future updates belong on small reviewed branches. Never import a personal configuration tree, a vault, transcripts, credentials or an unreviewed archive.

This is an independent design study. No third-party desktop or analyzer source is bundled. A distribution license has not been selected.
