# Skins

A skin is the look of the whole desktop: wallpaper, window frames, title strips,
bar, menus, notifications, terminal colours and the panel's cards. The first one
is the cozy room. A mode, such as Showdown, can bring a look of its own over it.

![The four skins, drawn from their own files](../docs/img/skins.png)

```
./scripts/fit-skins.sh              install the packs in art/, the creatures and a small hook (--back undoes it)
eggentic-theme skin cozy            put it on
eggentic-theme skin off             the desktop from before, at once, also during a mode
eggentic-theme skin list
eggentic-theme skin cozy --colors theme    the skin turned towards the theme that was on
eggentic-theme skin cozy --out DIR         only write the theme folder, change nothing
eggentic-theme skin preview cozy FILE.png  the desktop as a picture
eggentic-theme skin mode showdown | off    what Border-line and the mode wheel call
eggentic-theme skin sync            finish a change that was cut off (the next command does it too)
```

`./scripts/try-skin.sh` does all of it in one go over a panel that is installed
already: it checks Omarchy first, saves what it replaces, and
`~/.local/share/eggentic-try-skin/try-skin.sh --back` brings that back.

It needs an Omarchy that draws window frames from a theme (since 27 December
2026) and its package `omarchy-hyprland-titlebars`. Without them the command says
so and changes nothing.

## The pack

`art/<name>/` holds plain files and nothing for one system only, so another
desktop can read the same folder:

- `manifest.json` and the drawings, see [art/FORMAT.md](../art/FORMAT.md).
- `skin.json` (`eggentic-skin/1`): which colour goes where, the font, and what
  the creatures say. `sleep_rows` says how many rows at the top of an `asleep`
  drawing hold only the letters, so that a sleeper can turn without them. A
  creature can have lines of its own in `creature_lines`, and says the common
  `lines` for a state without them. A colour is a name from the manifest's
  palette or `#rrggbb`.
  `frame` has three rings from the outside in, `strip` nine rows from the top
  down.
- `fonts/`: the font and its license. All four use Departure Mono by Helena
  Zhang, SIL Open Font License 1.1.

The loader refuses a pack with a link, a way out of the folder, a file over 1 MB,
a wrong size, a pixel that is not in the palette or half see-through, or a
missing creature, in one sentence, and the desktop stays as it is.

## Rules

- `needs` is only for "needs you". Nothing recolours it. It is also Omarchy's
  warning colour (`yellow`), as the panel's cards already use that.
- Moods over a skin leave the border to the drawn frame.
- Every text reads at 4.5:1 on what lies behind it, or the skin is refused.
- No title-bar buttons, no round corners. All pictures are still.
- The bar's widgets are never named: a theme that lists them replaces the bar.

## What it changes, and the way back

- the theme folder `~/.config/omarchy/themes/eggentic-skin`, put on with
  `omarchy-theme-set`;
- `zz-eggentic-skin.lua` in `~/.local/state/omarchy/toggles/hypr`, which gives
  tiled windows a title strip too, and 36 pixels of room above the windows for the
  creatures, also when the gaps are switched off;
- `~/.local/state/eggentic/skin`: the way back (`state.json`) and what the panel
  reads (`now.json`).

If a step fails, the ones before it are taken back. If the computer goes down
halfway, the next command finishes the change. If you pick another theme in
Omarchy, that theme stays and the skin tidies itself away.

A mood goes over the skin: its colours are drawn into the skin, and `mood off`
takes them out again. A mood that was on before the skin comes back with
`skin off`.

## The creatures on windows

![Four agents, eight agents, the service gone, and no window open](../docs/img/creatures.png)

While a skin is on, each agent has one creature on the screen, the same one as
on its card. The plugin is `shell/plugins/eggentic.creatures`, on its own, so a
fault in it leaves the panel alone. `fit-skins.sh` switches it on, and without a
skin it does nothing at all.

- **Real states.** Needs you: it waves with its sign. Working, done, idle
  (asleep). Asleep and grey: nobody knows, because the service is gone or behind.
- **Where.** On Border-line's window when that is in view, else on the window
  used last, else on the room's floor. Never in full screen.
- **What they never cover:** the bar, another window that may lie above, or the
  window's own name. With little room they are drawn smaller, with less they
  stay away.
- **How many.** Six, and `+3` for the rest. Those that need you go first.
- **What they say**. One line of the pack for six seconds when something
  changes, one creature at a time, and none in the first ten seconds. Never an
  agent's own words.
- **Each one is an animal of its own.** Its place, the way it looks, its tempo and
  its habits come from its agent, so they stay the same (`nature` in `Stand.js`).
- **Movement.** About a second when one comes, changes or the window moves, each
  in its own time. Every 5 to 15 seconds one of them looks around, hops or
  breathes, and nothing runs in between. One that needs you keeps still beside
  its sign. None of it on battery or with Omarchy's animations off.

They only show: clicks go through them, and they answer nothing. Where they
stand is worked out in `Stand.js` (`tests/creatures.test.mjs`). Hyprland tells
nobody when a window is dragged or resized, so its place is asked for every
second, five times a second while it floats, and never when no agent is there.

## Modes

Border-line owns which mode is on. `skin mode NAME` only dresses the desktop, in
one change from one mode to the next. A mode without a pack keeps the skin below
and is no error. `skin mode off` brings the skin back, or the plain desktop.
Border-line waits ten seconds at most, so the work goes on in a second process
and the desktop never ends with half a look.
