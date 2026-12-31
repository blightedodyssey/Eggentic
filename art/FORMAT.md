# Eggentic art format (eggentic-art/1)

Shared by every skin: the cozy room and the modes (Showdown, Detective, Grill).
Plain PNG files, RGBA, drawn at native pixel size (one file pixel = one art
pixel). Nothing here is tied to Linux or to any one shell; a consumer only has
to read PNG and JSON.

## Folders

    art/<skin>/manifest.json
    art/<skin>/wallpaper.png
    art/<skin>/frame.png            panel frame, 9-slice
    art/<skin>/frame-needs.png      the same frame for a "needs you" card
    art/<skin>/<signature pieces>.png
    art/<skin>/creatures/<creature>-<state>.png
    art/<skin>/contact-sheet.png    for people, not read by code

`<skin>` is lower case: `cozy`, `showdown`, `detective`, `grill`.

## Names

Creature names are the egg's twelve, as slugs: `bytebat`, `kernel-kit`,
`debuggle`, `squidlet`, `gloop`, `hoot-loop`, `daemon`, `frogram`, `bitbot`,
`forkfox`, `rubber-duck`, `dragling`.

States, in this order: `working`, `waiting` (waiting for the user, "needs
you"), `done`, `stuck`, `asleep`.

## Sizes

| piece      | size (px)        | notes                                         |
|------------|------------------|-----------------------------------------------|
| wallpaper  | 640 x 360        | integer scale: 3x = 1920x1080, 4x = 2560x1440, 6x = 3840x2160 |
| frame      | 24 x 24          | 9-slice, 8 px on every side; the middle 8 x 8 tiles |
| creature   | 24 x 24 cell     | anchor (12, 23): bottom middle, where the feet stand |
| signature  | per piece        | size and anchor are in the manifest           |

The shell scales every piece by a whole number only (nearest neighbour).

## Palette slots

Each manifest has a `palette`: an ordered list of `{ "slot", "hex" }`. Every
pixel in that skin's PNGs is one of those colours or fully clear. Names a
shell can rely on in every skin:

`clear, ink, paper, panel, panel_edge, muted, needs, needs_ink, done, stuck,
asleep`

`needs` is the loudest colour of the skin and is used only for "needs you".
A skin can add slots of its own (`sand`, `brass`, `ember`, ...).

## Manifest

    {
      "format": "eggentic-art/1",
      "skin": "showdown",
      "scale": "integer, nearest",
      "palette": [ { "slot": "ink", "hex": "#2a1610" }, ... ],
      "pieces": {
        "wallpaper":   { "file": "wallpaper.png", "size": [640, 360], "anchor": [0, 0] },
        "frame":       { "file": "frame.png", "size": [24, 24], "nine_slice": [8, 8, 8, 8] },
        "<piece>":     { "file": "...", "size": [w, h], "anchor": [x, y] }
      },
      "creatures": {
        "cell": [24, 24], "anchor": [12, 23],
        "states": ["working", "waiting", "done", "stuck", "asleep"],
        "files": { "bytebat": { "working": "creatures/bytebat-working.png", ... }, ... }
      }
    }

`nine_slice` is `[left, top, right, bottom]`. `anchor` is the pixel that
lines up with the point the shell places the piece at.

## Look rules

- Square corners only. No rounded corners, no soft shadows, no blur, no
  gradients other than hard pixel bands or dither.
- Nothing that looks like Windows: no title-bar buttons, no blue bars.
- Still in between: one still picture per state, no idle animation.
- "Needs you" is the loudest thing on screen in every skin.
- Costume hats never hide ears, horns or antennae: they poke up through the hat.
