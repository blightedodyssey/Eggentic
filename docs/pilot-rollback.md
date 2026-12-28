# Eggentic · Disposable Profile Recovery & Rollback Instructions

[Project home](../README.md) · [Engineering plan](build-plan.md) · [Pilot results](pilot-p1-results.md)

## Isolation guarantees

- Keep original user configuration (`~/.config/omarchy`, `~/.config/hypr`, existing themes, Obsidian vaults, provider accounts) untouched during the pilot.
- Never apply `themes/eggentic-preview` to personal applications or overwrite an existing theme.
- Run pilot experiments manually (no enabled systemd service, no background restart loop, no automatic login change).
- The stock Omarchy menu and keyboard fallback remain reachable without AETHER or the coordinator running.

## Rehearsed disposable profile recovery

The recovery flow in `internal/profile` (`borderline-panel profile backup | verify | restore`) was rehearsed on both synthetic multi-file profiles (`go test -v ./internal/profile`) and a disposable copy of the stock Omarchy `shell.json`:

1. **Baseline backup with hash manifest:**
   - Seeded disposable profile with stock `omarchy/shell.json` (`1632` bytes, SHA-256 `b9e7f983d61aa3a386b2e2c739b26fe55fc0e04bbb4d409068695cda79af3561`).
   - `borderline-panel profile backup` copied files with immediate post-copy hash verification and wrote `recovery-manifest.json`.
2. **Simulated pilot edit & drift detection:**
   - Added `"eggentic.aether"` (its name then) to `plugins[]` (`shell.json` SHA-256 changed to `90dac0a1095e51ef2454b937224edb67fb483887dd88bda52fd66ec16c382af9`).
   - `borderline-panel profile verify` exited non-zero with `"parity": false` and reported the modified digest.
3. **Hash-verified rollback:**
   - `borderline-panel profile restore` verified backup integrity against `recovery-manifest.json`, restored `omarchy/shell.json`, pruned only tracked pilot-added files, and returned `"verified_parity": true`.
   - Final `borderline-panel profile verify` exited `0` with `"parity": true`.
4. **User-edit conflict guard:**
   - `TestRestoreRefusesSilentOverwriteOnUserDrift` confirmed that if a file changes after pilot install (live SHA-256 differs from both baseline and post-install hash), `Restore` **refuses to overwrite it** and returns a line diff for manual review.

## Step-by-step rollback procedure

### 1. Stop any pilot test process

No background daemon is installed in the pilot. If you started a manual `borderline-panel` coordinator process in a terminal, stop it (`Ctrl+C`) and confirm no stray process remains.

### 2. Disable the pilot plugin in the disposable profile

If `borderline.panel` was staged inside a disposable test profile:

```bash
# Only inside your disposable profile (never overwrite personal configs blindly):
go run ./cmd/borderline-panel profile verify  --profile "$TEST_PROFILE" --backup "$TEST_BACKUP"
go run ./cmd/borderline-panel profile restore --profile "$TEST_PROFILE" --backup "$TEST_BACKUP"
go run ./cmd/borderline-panel profile verify  --profile "$TEST_PROFILE" --backup "$TEST_BACKUP"
```

If `restore` reports a conflict because you edited a file after staging the pilot:
- Inspect the emitted `--- backup/...` / `+++ live/...` diff.
- Merge or revert that file manually before re-running `verify`.
- Never force-overwrite personal configuration, vaults, or provider data.

### 3. Verify stock fallback

1. Confirm `shell.json` no longer lists `borderline.panel` in `bar.layout` or `plugins`.
2. Confirm no `borderline.panel` folder remains in the test profile's plugin directory.
3. Confirm stock Omarchy bindings (`Super + Space`, `Super + D`, `Super + L`, `Super + Tab`), layout, and audio routing work normally.

### 4. Revert repository branch (if discarding code changes)

All pilot code lives on an isolated branch (`antigravity/pilot-p1`) off `master` (`3ffa64c`):

```bash
git checkout master
git branch -D antigravity/pilot-p1
```
