# Skins

A skin is the look of the whole desktop: wallpaper, window frames, title strips,
bar, menus, notifications, terminal colours and the panel's cards. The first one
is the cozy room. A mode, such as Showdown, can bring a look of its own over it.

![The four skins, drawn from their own files](../docs/img/skins.png)

```
./scripts/fit-skins.sh              install the packs in art/ and a small hook (--back undoes it)
eggentic-theme skin cozy            put it on
eggentic-theme skin off             the desktop from before, at once, also during a mode
eggentic-theme skin list
eggentic-theme skin cozy --colors theme    the skin turned towards the theme that was on
eggentic-theme skin cozy --out DIR         only write the theme folder, change nothing
eggentic-theme skin preview cozy FILE.png  the desktop as a picture
eggentic-theme skin mode showdown | off    what Border-line and the mode wheel call
eggentic-theme skin sync            finish a change that was cut off (the next command does it too)
```

It needs an Omarchy that draws window frames from a theme (since 27 December
2026) and its package `omarchy-hyprland-titlebars`. Without them the command says
so and changes nothing.

## The pack

`art/<name>/` holds plain files and nothing for one system only, so another
desktop can read the same folder:

- `manifest.json` and the drawings, see [art/FORMAT.md](../art/FORMAT.md).
- `skin.json` (`eggentic-skin/1`): which colour goes where, the font, and what
  the creatures say. A colour is a name from the manifest's palette or `#rrggbb`.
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
- `eggentic-skin.lua` in `~/.local/state/omarchy/toggles/hypr`, which gives tiled
  windows a title strip too;
- `~/.local/state/eggentic/skin`: the way back (`state.json`) and what the panel
  reads (`now.json`).

If a step fails, the ones before it are taken back. If the computer goes down
halfway, the next command finishes the change. If you pick another theme in
Omarchy, that theme stays and the skin tidies itself away.

A mood goes over the skin: its colours are drawn into the skin, and `mood off`
takes them out again. A mood that was on before the skin comes back with
`skin off`.

## Modes

Border-line owns which mode is on. `skin mode NAME` only dresses the desktop, in
one change from one mode to the next. A mode without a pack keeps the skin below
and is no error. `skin mode off` brings the skin back, or the plain desktop.
Border-line waits ten seconds at most, so the work goes on in a second process
and the desktop never ends with half a look.
