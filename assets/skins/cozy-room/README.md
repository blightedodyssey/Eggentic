# Cozy room skin: pixel art

The art for Eggentic v1's cozy pixel room, as separate files at their native
size. This folder is only the art and its manifest. How a skin puts creatures
on top of windows, and which state each agent is in, comes later and lives
elsewhere.

![Contact sheet](../../../previews/cozy-room-contact-sheet.png)

## What is here

| Folder | Files | Size (native pixels) |
| --- | --- | --- |
| `room/` | `background.png`, the wall, floor, shelf, rug and cushion | 480 x 270 |
| `room/` | `wall-tile.png` and `floor-tile.png`, to widen the room for wider screens | 16 x 214, 75 x 14 |
| `window/` | `morning.png`, `day.png`, `evening.png`, `night.png` | 86 x 74 each |
| `panel/` | `frame.png` and `frame-loud.png`, nine-slice frames for the panel | 40 x 40 each |
| `creatures/<name>/` | `working.png`, `waiting.png`, `done.png`, `stuck.png`, `asleep.png` for each of the 12 creatures | 64 x 60 each |

`manifest.json` lists every file with its size, its anchor point, the palette
slots it uses, and for the room its perches (spots where a creature can sit),
for the windows where they go on the room, and for the frames their nine-slice
insets.

## Rules the files keep

- One art pixel is one native pixel. The room is 480 x 270, so a 1920 x 1080
  screen shows everything at 4x. Draw at a whole-number scale with no smoothing.
- Every PNG is indexed and carries the same palette, in the same order. A
  pixel's index is its palette slot (see `palette` in the manifest), and index 0
  is see-through. A skin can recolour a slot without redrawing anything. New
  slots only ever go at the end.
- Square corners everywhere, hard block shadows, one-pixel dark outlines.
- Every creature sprite is the same size and its anchor is its feet, so
  swapping states never moves a creature.
- The waiting state ("needs you") is the only creature state that uses the
  loud orange; `tools/check.py` fails if any other state does.

The creatures' shapes come from `shell/plugins/borderline.panel/Creatures.js`
(the egg's hatchlings). The build reads that file, so the shapes are never
copied a third time.

## Rebuilding

Needs Python 3 and Pillow.

```
python3 tools/build.py --creatures path/to/Creatures.js
python3 tools/check.py
python3 tools/contact_sheet.py ../../../previews/cozy-room-contact-sheet.png
```

`--creatures` defaults to the panel's own `Creatures.js`, so it can be left out
once that file is on the branch. `build.py` rewrites every PNG and the manifest;
hand edits to a PNG are lost the next time it runs.
