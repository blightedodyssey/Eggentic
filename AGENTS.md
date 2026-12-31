# Eggentic · Agent Navigation

- **Active branch handoff:** Read [docs/pilot-handoff.md](docs/pilot-handoff.md) first on `antigravity/pilot-p1`. Leave root [HANDOFF.md](HANDOFF.md) untouched on feature branches so merges stay clean.
- **Verification guardrail:** Run `./scripts/check.sh` before committing or pushing (also wired to `.githooks/pre-commit` and `.github/workflows/ci.yml`).
- **Local deployment:** Run `./scripts/deploy-local.sh` (and `./scripts/smoke-live-ipc.sh` to verify the live socket and `omarchy-shell` journal).
  - Always install the CLI binary as `borderline-panel` — never `aether`, which shadows `/usr/bin/aether` (`aether` theme app), and never `borderline`, which is the app.
  - Never overwrite an existing personal `aether` theme or claim the 5 owned host shortcuts listed in [docs/pilot-handoff.md](docs/pilot-handoff.md).
- **The app's place on the desktop:** After the local deployment, `./scripts/fit-desktop.sh` gives Border-line Super+B (the app), Super+Y (its panel), workspace 6, a start at login and the workspace numbers in the bar. `--back` takes it all away. It writes one file of its own (`shell/hypr/borderline.lua`) into `~/.local/state/omarchy/toggles/hypr/` and edits none of the person's.
- **The look:** `./scripts/look.sh` gives the desktop square corners (with Omarchy's own `omarchy hyprland corners`, so the bar, menus, panels and notifications follow) and one coding font for all of the shell's text, by one line in `~/.config/omarchy/shell.toml` and a `font-set` hook. Colours stay the theme's. `--back` puts it all back. The panel itself is square, in `Style.font.family`, with pixel icons from `shell/plugins/borderline.panel/Pixels.js` (`tests/sharp-look.test.mjs`).
- **Public-repo discipline:** Keep real user paths, hostnames, private IPs, vault contents, and secrets out of every commit. Pin repo-local git identity to `blightedodyssey <132093976+blightedodyssey@users.noreply.github.com>`.
- **Wallpaper theme command:** `theme/` is a Rust crate of its own, `eggentic-theme wallpaper <file>`, which writes a dark Omarchy theme folder. See [theme/README.md](theme/README.md). CI runs its clippy and tests in the `theme` job.
- **Design & evidence:** See [docs/build-plan.md](docs/build-plan.md), [docs/pilot-p1-results.md](docs/pilot-p1-results.md), [docs/make.md](docs/make.md), and [docs/pilot-rollback.md](docs/pilot-rollback.md).
