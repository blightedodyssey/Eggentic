# Moods

Describe a mood in words and the desktop changes with it.

```
eggentic-theme mood "today feeling confident, feeling contrastable, medium colors, nothing super light, nothing super dark"
eggentic-theme mood last                 # the last mood again, no agent (Super+Ctrl+M)
eggentic-theme mood save confident-day   # give the last mood a name
eggentic-theme mood use confident-day    # a named mood, no agent
eggentic-theme mood list | forget NAME | off
eggentic-theme mood "..." --dry-run      # show the values and the checks, change nothing
eggentic-theme mood --values FILE|-      # values you write yourself, no agent
```

## What the agent does, and what it can't

The agent gets your words and a short list to fill in. It answers with one JSON object and nothing else is used. It is started in an empty folder of its own, and it never writes code or settings: Eggentic checks every value and writes the files itself.

| Value | Range | What it changes |
| --- | --- | --- |
| `colors.saturation` | -1 to 1 | greyer or more colourful |
| `colors.contrast` | -1 to 1 | how much text stands out from the background |
| `colors.background_lightness` | 0.04 to 0.30 | how dark the background is (always dark) |
| `colors.text_lightness_max` | 0.70 to 0.97 | how light text may get |
| `spacing.gaps_in`, `gaps_out` | 0 to 10, 0 to 20 | pixels between windows and around the edge |
| `spacing.border_size` | 1 to 4 | window border |
| `movement` | `still`, `calm`, `lively` | `still` switches window animations off; the other two keep Omarchy's |
| `tiles` | `keep`, `tiling`, `scrolling` | the layout of the workspace you are on |
| `creatures` | `none`, `sleepy`, `calm`, `playful`, `bold` | read by the egg; nothing else uses it yet |

A value outside its range, a missing value or one that is not on the list is refused, and then nothing changes.

The agent is `claude -p` unless `EGGENTIC_MOOD_AGENT` names another command (split on spaces, no shell). The words go to its standard input. It gets two minutes.

## The colours

They always come from the theme that is on (or the one `--base` names): its hues stay, and the mood only moves saturation and lightness. Then they go through the wallpaper command's readability rules: 4.5:1 for text, the accent and colours 1-7 and 9-15, 3:1 for colour 8, and 4.5:1 for selected text. A mood whose colours wouldn't pass is not put on. Readability wins over `text_lightness_max`; the command says when it had to.

The theme's colours are read the way Omarchy reads them, whichever kind of `colors.toml` it has: the names of Omarchy quattro's themes (`background`, `muted`, `red`, `bright_red` and so on) or `color0` to `color15` of Omarchy 3.x, with the colours a theme leaves out filled in as Omarchy fills them (see `src/omarchy_colors.rs`). For the theme that is on, they come from the `colors.toml` Omarchy staged for it in `~/.local/state/omarchy/current/theme/`, which also covers a theme that has only a `theme.toml`. For another theme, a `theme.toml` is read through Omarchy's own `omarchy-theme-unpack --colors`. Themes are looked for in `~/.config/omarchy/themes`, then `$OMARCHY_PATH/themes`, `~/.local/share/omarchy/themes` and `/usr/share/omarchy/themes`.

## What changes on the desktop

- The theme folder `~/.config/omarchy/themes/eggentic-mood`, set with `omarchy-theme-set`. Its `colors.toml` has both kinds of names, and its square corners are in `hyprland.lua` (quattro) and `hyprland.conf` (3.x). Its wallpapers are links to the theme the mood was made from. A folder of that name that Eggentic didn't make is left alone.
- `~/.local/state/omarchy/toggles/hypr/eggentic-mood.lua` (gaps, border, animations), then one Hyprland reload. If Hyprland doesn't take it, the file from before comes back.
- With `tiles` other than `keep`, the layout of the workspace you are on.

Nothing else. A mood never closes a window and never stops an agent or any other program, and nothing runs in the background afterwards.

`mood off` takes the Hyprland file away and sets the theme from before. `mood last` makes the same colours as last time, from the same theme; `mood use NAME` shapes the theme that is on now.

## Files

`~/.local/state/eggentic/moods/last.json` holds the last mood (words, values, the theme it was made from), and `named/NAME.json` the named ones. The egg reads `values.creatures` from `last.json`.

## The key

`./scripts/fit-moods.sh` gives `Super+Ctrl+M` to `eggentic-theme mood last`, in a file of its own (`shell/hypr/eggentic-moods.lua`, copied to Omarchy's toggles folder). It refuses if the key is taken. `--back` takes it away.
