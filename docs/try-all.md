# Eggentic · Trying everything at once (`try-all`)

[Project home](../README.md) · [Pilot handoff](pilot-handoff.md) · [Rollback instructions](pilot-rollback.md)

The `try-all` branch is `antigravity/pilot-p1` with the five draft PRs on top: 14 (wallpaper theme command), 15 (square pixel look, theme warning colour), 16 (keyboard notification panel), 17 (moods) and 18 (the egg). None of the PRs is merged.

## Put it on the laptop

From the Eggentic folder:

```bash
git fetch origin && git switch try-all && ./scripts/try-all.sh
```

First it saves what is there now, in `~/.local/share/eggentic-try-all/backups/TIME/`:

- the theme, the bar and the settings: `~/.config/omarchy` (with `shell.json`, `shell.toml`, plugins, hooks and themes) and `~/.local/state/omarchy` (the theme that is on, Omarchy's toggles folder)
- the hotkeys: `~/.config/hypr`
- the service: `~/.config/systemd/user`, and whether `borderline-panel.service` was running
- Eggentic's own state: `~/.local/state/eggentic` (the look, moods, the egg's collection)
- `borderline-panel`, `eggentic-egg` and `eggentic-theme` in `~/.local/bin`
- what links in these point to, inside your home (a dotfiles folder, say). Omarchy's own files in `~/.local/share/omarchy` are not saved, because nothing here changes them.

It checks the backup by unpacking it elsewhere and comparing every file. Then it builds and installs the theme command, runs `scripts/deploy-local.sh` (panel, service, egg), `scripts/look.sh` (square corners, one coding font) and `scripts/fit-moods.sh` (Super+Ctrl+M for the last mood).

Before anything changes it asks Hyprland whether Super+Ctrl+M is already used. If it is, that key is left alone and the install says what has it; `eggentic-theme mood last` still brings the last mood back.

If a step fails, everything is put back by itself.

## Put it all back

```bash
~/.local/share/eggentic-try-all/try-all.sh --back
```

It works from any branch. It saves what is there at that moment in `before-put-back.tar` in the backup folder, sets the old theme again if a mood changed it, makes every saved folder the same as in the backup, starts the service again only if it ran before, reloads Hyprland and restarts the Omarchy shell. Then it compares every file with the backup and says `PUT_BACK_OK` only if all are the same, byte for byte. `--back DIR` puts back one backup by its folder.

What it does not take away: the build caches of Go and Cargo (`~/.cache/go-build`, `~/.cargo`, Go's counters in `~/.config/go`), and the backups themselves.

## Tried on a made-up home

`tests/try-all-fake-home.sh` runs both commands on a made-up Omarchy home with stand-ins for Hyprland, systemd and Omarchy (the panel's service, the egg and the theme command are real): once with Super+Ctrl+M free, once with it taken, and once with an install that fails halfway. After each put-back, the home has to be the same as before, by `diff -r` and by a listing of every entry with its mode and link. CI runs it too.
