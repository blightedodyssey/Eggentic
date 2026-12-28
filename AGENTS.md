# Eggentic · Agent Navigation

- **Active branch handoff:** Read [docs/pilot-handoff.md](docs/pilot-handoff.md) first on `antigravity/pilot-p1`. Leave root [HANDOFF.md](HANDOFF.md) untouched on feature branches so merges stay clean.
- **Verification guardrail:** Run `./scripts/check.sh` before committing or pushing (also wired to `.githooks/pre-commit` and `.github/workflows/ci.yml`).
- **Local deployment:** Run `./scripts/deploy-local.sh` (and `./scripts/smoke-live-ipc.sh` to verify the live socket and `omarchy-shell` journal).
  - Always install the CLI binary as `borderline-panel` — never `aether`, which shadows `/usr/bin/aether` (`aether` theme app), and never `borderline`, which is the app.
  - Never overwrite an existing personal `aether` theme or claim the 5 owned host shortcuts listed in [docs/pilot-handoff.md](docs/pilot-handoff.md).
- **Public-repo discipline:** Keep real user paths, hostnames, private IPs, vault contents, and secrets out of every commit. Pin repo-local git identity to `blightedodyssey <132093976+blightedodyssey@users.noreply.github.com>`.
- **Design & evidence:** See [docs/build-plan.md](docs/build-plan.md), [docs/pilot-p1-results.md](docs/pilot-p1-results.md), and [docs/pilot-rollback.md](docs/pilot-rollback.md).
