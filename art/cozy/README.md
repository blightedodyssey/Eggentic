# Cozy room skin: pixel art

The art for Eggentic v1's cozy pixel room, as separate files at native size,
in the shared `eggentic-art/1` format (`art/FORMAT.md` on the mode art
branch, draft PR #23). This folder is only the art and its manifest. How a shell puts
creatures on top of windows comes later and lives elsewhere.

![Contact sheet](contact-sheet.png)

## What is here

| File | What | Size (px) |
| --- | --- | --- |
| `wallpaper.png` | wall, floor, skirting, shelf with books and a plant, rug, cushion | 640 x 360 |
| `window-morning.png`, `window-day.png`, `window-evening.png`, `window-night.png` | the window with its curtains, one per time of day; goes on the wallpaper at `place_at` | 114 x 93 |
| `frame.png` | panel frame, nine slice 8/8/8/8, with a title board along the top | 24 x 24 |
| `frame-needs.png` | the same frame for a "needs you" card, solid orange with a dark title board | 24 x 24 |
| `wall-tile.png`, `floor-tile.png` | to widen the wallpaper for wider screens | 20 x 285, 100 x 18 |
| `creatures/<creature>-<state>.png` | the 13 creatures in `working`, `waiting`, `done`, `stuck`, `asleep` | 24 x 24, anchor (12, 23) |
| `contact-sheet.png` | a picture of all of it, for people | |

`manifest.json` gives each piece its size, the palette slots it uses and,
where it has one, its anchor; the wallpaper's perches (spots where a creature can sit), where the
window goes, and the frames' nine-slice insets.

## Rules the files keep

- One file pixel is one art pixel; scale by whole numbers with no smoothing.
  The wallpaper is 3x on 1920 x 1080. At the same scale as the wallpaper the
  creatures are small; the contact sheet shows them at twice its scale.
- RGBA, and every pixel is fully clear or exactly one palette colour. No two
  slots share a colour, so a pixel always names its slot.
- Square corners, hard block shadows, one-pixel dark outlines, no gradients.
- Each creature state is one still picture, and the creature's feet stand on
  row 23 at x 12 in every state, so a state swap never moves it.
- `needs` (the loud orange) is used only by the waiting state and
  `frame-needs.png`. `tools/check.py` fails if anything else uses it.
- A creature's "+" cells are `paper`, except Patch the dog's, which are `ink`
  (its patch, spots and nose); its white coat (`coat`) has a shade for its
  floppy ears (`coat_shade`). Files are named by a creature's id, so
  Squidlet, which people see as Inky, keeps `squidlet-<state>.png`.
- Palette slots can be shared by more than one piece (`sky_blue` is two
  creatures and a book); each piece's `slots` list says which it uses.

The creatures' shapes come from `shell/plugins/borderline.panel/Creatures.js`.
The build reads that file, so the shapes are never copied.

## Rebuilding

Needs Python 3 and Pillow.

```
python3 tools/build.py
python3 tools/check.py
python3 tools/contact_sheet.py
```

`build.py` rewrites every PNG and the manifest; hand edits to a PNG are lost
the next time it runs.
