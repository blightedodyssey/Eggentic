"""Shared pieces for the mode art: the twelve creatures, a tiny pixel font,
a palette that every PNG must keep to, and the creature costume builder.

Run scripts/art/build.py to write art/<skin>/. Needs Python 3 and Pillow.
"""
import json
import os
from PIL import Image, ImageDraw

STATES = ["working", "waiting", "done", "stuck", "asleep"]
CELL = 24
ANCHOR = (12, 23)

# The egg's first twelve, the same rows as internal/egg/creatures.go on
# claude/hatch-egg: "#" body, "+" belly, "." empty (eyes are enclosed holes).
CREATURES = [
    ("Bytebat", ["..#....#..", "..######..", "#.#.##.#.#", "##########", "####++####",
                 "###++++###", ".#.####.#.", "...####...", "...#..#..."]),
    ("Kernel Kit", ["#.....#...", "##...##...", "#######...", "#.###.#..#", "+#####+..#",
                    "#######.#.", "########..", "#######...", "#.#..#.#.."]),
    ("Debuggle", ["..#...#..", "..+++++..", "..+.+.+..", ".###.###.", "##.#.#.##",
                  "####.####", "#.##.##.#", ".###.###.", "..#...#.."]),
    ("Squidlet", ["...###...", ".#######.", "#########", "##.###.##", "#+#####+#",
                  ".#######.", ".#.#.#.#.", "#..#..#..", ".#..#..#."]),
    ("Gloop", ["....##....", "...####...", "..######..", ".##.##.##.", ".########.",
               "#+######+#", "##########", "##########", ".#.####.#."]),
    ("Hoot Loop", ["#.......#", "##.....##", "#########", "#..###..#", "#..#+#..#",
                   "#########", "#+++++++#", ".#+++++#.", "..#...#.."]),
    ("Daemon", ["..####....", ".######...", "##.##.##..", "########..", "#+#..#+###",
                "########..", ".#######..", "..######..", "....#####."]),
    ("Frogram", [".###..###.", ".#.#..#.#.", "##########", "#+######+#", "##########",
                 ".#++++++#.", ".########.", "##.####.##", "#..#..#..#"]),
    ("Bitbot", ["....+....", "....#....", ".#######.", ".#.###.#.", ".#######.",
                ".##+++##.", "#.#####.#", "#.#####.#", "..#...#.."]),
    ("Forkfox", ["#...#.....", "##.##.....", "#####...##", "#.#.#..###", "+###+.####",
                 ".###.####.", ".########.", ".#######..", ".#.#.#.#.."]),
    ("Rubber Duck", ["..###.....", ".#####....", ".##.##....", "++#####...", "..#####..#",
                     ".########.", "##########", "#########.", ".#######.."]),
    ("Dragling", [".+....+...", ".######...", "##.##.#...", "########..", ".+####...+",
                  "..######+#", ".#++++###.", ".#++++##..", "..#..#...."]),
]


# Eye pixels (x, y) in each creature's rows. Some eyes touch the outline, so
# they are listed here rather than found as enclosed holes.
EYES = {
    "bytebat": [(3, 2), (6, 2)], "kernel-kit": [(1, 3), (5, 3)], "debuggle": [(3, 2), (5, 2)],
    "squidlet": [(2, 3), (6, 3)], "gloop": [(3, 3), (6, 3)], "hoot-loop": [],
    "daemon": [(2, 2), (5, 2)], "frogram": [(2, 1), (7, 1)], "bitbot": [(2, 3), (6, 3)],
    "forkfox": [(1, 3), (3, 3)], "rubber-duck": [(3, 2)], "dragling": [(2, 2), (5, 2)],
}


# Ears, horns and antennae: the columns in row 0 they grow from, and the
# shape of the left one above the hat ("#" body, "+" belly). The right one is
# the mirror. The number is the shape column that sits on the creature's
# own ear column. Each keeps its bare look: short cat and fox triangles,
# wide bat ears, owl tufts, beetle feelers, a robot's bulb, dragon horns.
EARS = {
    "bytebat": ([2, 7], ["##.", "###"], 1),          # wide bat ears
    "kernel-kit": ([0, 6], ["#.", "##"], 0),         # short cat triangles
    "forkfox": ([0, 4], ["#.", "##"], 0),            # short fox triangles
    "hoot-loop": ([0, 8], ["#..", ".##"], 0),        # owl tufts, swept out
    "debuggle": ([2, 6], ["#.", ".#", ".#"], 1),     # feelers with a bend
    "bitbot": ([4], ["+", "#", "#"], 0),             # antenna with a bulb
    "dragling": ([1, 6], ["+..", ".++"], 1),         # small horns
}


def slug(name):
    return name.lower().replace(" ", "-")


# 3x5 font for signs and badges.
FONT3 = {
    "A": ["###", "#.#", "###", "#.#", "#.#"], "B": ["##.", "#.#", "##.", "#.#", "##."],
    "C": ["###", "#..", "#..", "#..", "###"], "D": ["##.", "#.#", "#.#", "#.#", "##."],
    "E": ["###", "#..", "##.", "#..", "###"], "F": ["###", "#..", "##.", "#..", "#.."],
    "G": ["###", "#..", "#.#", "#.#", "###"], "H": ["#.#", "#.#", "###", "#.#", "#.#"],
    "I": ["###", ".#.", ".#.", ".#.", "###"], "K": ["#.#", "#.#", "##.", "#.#", "#.#"],
    "L": ["#..", "#..", "#..", "#..", "###"], "M": ["#.#", "###", "###", "#.#", "#.#"],
    "N": ["##.", "#.#", "#.#", "#.#", "#.#"], "O": ["###", "#.#", "#.#", "#.#", "###"],
    "P": ["###", "#.#", "###", "#..", "#.."], "R": ["##.", "#.#", "##.", "#.#", "#.#"],
    "S": ["###", "#..", "###", "..#", "###"], "T": ["###", ".#.", ".#.", ".#.", ".#."],
    "U": ["#.#", "#.#", "#.#", "#.#", "###"], "V": ["#.#", "#.#", "#.#", "#.#", ".#."],
    "W": ["#.#", "#.#", "###", "###", "#.#"], "Y": ["#.#", "#.#", ".#.", ".#.", ".#."],
    "!": [".#.", ".#.", ".#.", "...", ".#."], "?": ["##.", "..#", ".#.", "...", ".#."],
    "x": ["...", "#.#", ".#.", "#.#", "..."], "z": ["...", "###", ".#.", "#..", "###"],
    " ": ["...", "...", "...", "...", "..."],
}

# 5x7 digits for scores.
DIGITS5 = {
    "0": [".###.", "#...#", "#..##", "#.#.#", "##..#", "#...#", ".###."],
    "1": ["..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."],
    "2": [".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"],
    "3": ["####.", "....#", "....#", ".###.", "....#", "....#", "####."],
    "4": ["...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."],
    "5": ["#####", "#....", "####.", "....#", "....#", "#...#", ".###."],
    "6": [".###.", "#....", "#....", "####.", "#...#", "#...#", ".###."],
    "7": ["#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."],
    "8": [".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."],
    "9": [".###.", "#...#", "#...#", ".####", "....#", "....#", ".###."],
    "|": ["..#..", "..#..", "..#..", "..#..", "..#..", "..#..", "..#.."],
}


def hexrgb(h):
    h = h.lstrip("#")
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4))


def shade(h, f):
    r, g, b = hexrgb(h)
    if f < 1:
        return "#%02x%02x%02x" % (int(r * f), int(g * f), int(b * f))
    return "#%02x%02x%02x" % tuple(int(v + (255 - v) * (f - 1)) for v in (r, g, b))


class Skin:
    """One skin's palette and output folder. Every colour drawn goes through
    c(slot), so the palette in the manifest is exactly what the PNGs use."""

    def __init__(self, name, root, palette):
        self.name = name
        self.dir = os.path.join(root, name)
        self.palette = dict(palette)
        self.pieces = {}
        self.creature_files = {}
        os.makedirs(os.path.join(self.dir, "creatures"), exist_ok=True)

    def add(self, slot, hexv):
        self.palette.setdefault(slot, hexv)

    def c(self, slot):
        return hexrgb(self.palette[slot]) + (255,)

    def new(self, w, h, fill=None):
        return Image.new("RGBA", (w, h), self.c(fill) if fill else (0, 0, 0, 0))

    def save(self, img, rel, **meta):
        img.save(os.path.join(self.dir, rel))
        return dict(file=rel, size=list(img.size), **meta)

    def piece(self, key, img, rel, **meta):
        self.pieces[key] = self.save(img, rel, **meta)

    def check(self):
        allowed = {hexrgb(v) for v in self.palette.values()}
        for root, _, files in os.walk(self.dir):
            for f in files:
                if not f.endswith(".png") or f == "contact-sheet.png":
                    continue
                im = Image.open(os.path.join(root, f)).convert("RGBA")
                for (r, g, b, a) in set(im.getdata()):
                    if a == 0:
                        continue
                    if a != 255 or (r, g, b) not in allowed:
                        raise SystemExit("%s/%s: colour %r not in palette" % (self.name, f, (r, g, b, a)))

    def manifest(self, extra=None):
        m = {
            "format": "eggentic-art/1",
            "skin": self.name,
            "scale": "integer, nearest",
            "palette": [{"slot": k, "hex": v} for k, v in self.palette.items()],
            "pieces": self.pieces,
            "creatures": {
                "cell": [CELL, CELL], "anchor": list(ANCHOR), "states": STATES,
                "files": self.creature_files,
            },
        }
        if extra:
            m.update(extra)
        with open(os.path.join(self.dir, "manifest.json"), "w") as fh:
            json.dump(m, fh, indent=2)
            fh.write("\n")


def put_rows(img, x, y, rows, colours):
    """colours maps a row character to an RGBA tuple; other characters skip."""
    for j, row in enumerate(rows):
        for i, ch in enumerate(row):
            if ch in colours:
                px = (x + i, y + j)
                if 0 <= px[0] < img.width and 0 <= px[1] < img.height:
                    img.putpixel(px, colours[ch])


def text3(img, x, y, s, col, scale=1):
    for k, ch in enumerate(s):
        g = FONT3[ch]
        for j, row in enumerate(g):
            for i, v in enumerate(row):
                if v == "#":
                    for dy in range(scale):
                        for dx in range(scale):
                            img.putpixel((x + (k * 4 + i) * scale + dx, y + j * scale + dy), col)


def outline(img, col, src=None):
    """Draws a 1 px outline (4-neighbour) around every opaque pixel of src
    (default img) onto img's clear pixels."""
    src = src or img
    w, h = img.size
    a = src.load()
    out = img.load()
    todo = []
    for y in range(h):
        for x in range(w):
            if a[x, y][3]:
                continue
            for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                nx, ny = x + dx, y + dy
                if 0 <= nx < w and 0 <= ny < h and a[nx, ny][3]:
                    todo.append((x, y))
                    break
    for p in todo:
        if not out[p][3]:
            out[p] = col


def enclosed_holes(rows):
    """'.' cells not reachable from the edge: the eyes."""
    h, w = len(rows), max(len(r) for r in rows)
    grid = [r.ljust(w, ".") for r in rows]
    seen = set()
    stack = [(x, y) for x in range(w) for y in (0, h - 1)] + [(x, y) for y in range(h) for x in (0, w - 1)]
    while stack:
        x, y = stack.pop()
        if (x, y) in seen or not (0 <= x < w and 0 <= y < h) or grid[y][x] != ".":
            continue
        seen.add((x, y))
        stack += [(x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)]
    return {(x, y) for y in range(h) for x in range(w) if grid[y][x] == "." and (x, y) not in seen}


def badge(img, skin, x, y, glyph, fill, ink, glyph_col, tail=True, size=9):
    """A square speech badge with a 3x5 glyph, ink outline, square corners."""
    d = ImageDraw.Draw(img)
    d.rectangle([x, y, x + size - 1, y + size - 1], fill=skin.c(ink))
    d.rectangle([x + 1, y + 1, x + size - 2, y + size - 2], fill=skin.c(fill))
    if tail:
        img.putpixel((x + 1, y + size), skin.c(ink))
        img.putpixel((x + 2, y + size), skin.c(ink))
        img.putpixel((x + 1, y + size + 1), skin.c(ink))
    if glyph == "X":   # a clear 5x5 cross
        gx, gy = x + (size - 5) // 2, y + (size - 5) // 2
        for i in range(5):
            img.putpixel((gx + i, gy + i), skin.c(glyph_col))
            img.putpixel((gx + 4 - i, gy + i), skin.c(glyph_col))
        return
    gx = x + (size - 3) // 2
    gy = y + (size - 5) // 2
    text3(img, gx, gy, glyph, skin.c(glyph_col))


class Costume:
    """What one mode puts on the creatures. Subclasses draw the hat, the prop
    for each state and the state marks; build() puts it together."""

    hat_rows = []          # rows of the hat; chars mapped by hat_colours
    hat_colours = {}       # char -> slot
    hat_sleep_drop = 2     # rows the hat slips down when asleep

    def __init__(self, skin, bodies):
        self.skin = skin
        self.bodies = bodies   # slug -> (body hex, belly hex)
        for s, (b, be) in bodies.items():
            skin.add("c_%s" % s, b)
            skin.add("c_%s_belly" % s, be)
            skin.add("c_%s_sleep" % s, shade(b, 0.72))
            skin.add("c_%s_sleep_belly" % s, shade(be, 0.72))

    def ears(self, img, rows, s, x0, y0, hy, body, belly):
        """Ears poke up through the hat, never hidden by it. Over the crown,
        the ear sits on the hat and its base goes one row into a slit in the
        crown. Beside the crown, a 1 px stalk comes up through the brim."""
        if s not in EARS:
            return
        sk = self.skin
        cols, shape, anchor = EARS[s]
        w = max(len(r) for r in rows)
        hat = {sk.c(v) for v in self.hat_colours.values()}
        colour = {"#": body, "+": belly}
        # Ears go through the crown, side by side about its middle, so a pair
        # always matches even when the head is off-centre under the hat.
        hx = 12 - max(len(r) for r in self.hat_rows) // 2
        crown = [hx + i for i, ch in enumerate(self.hat_rows[0]) if ch in self.hat_colours]
        cl, cr = min(crown), max(crown)
        if len(cols) == 2:
            gap = min(cols[1] - cols[0], cr - cl)
            lx = int((cl + cr - gap) / 2 + 0.5)
            spots = [(lx, True), (lx + gap, False)]
        else:
            spots = [(x0 + cols[0], True)]
        for (ax_cell, left) in spots:
            sh = shape if left else [r[::-1] for r in shape]
            ax = anchor if left else len(shape[0]) - 1 - anchor
            ox = ax_cell - ax                                   # shape's left edge in the cell
            ex = ax_cell - x0
            hits = [y for y in range(hy, y0 + 1) if img.getpixel((ax_cell, y)) in hat]
            first = hits[0] if hits else y0
            beside = first > hy + 1                             # no crown above this column
            base = hy - 1 if beside else first - 1              # bottom row sits on top of the hat
            top = base - len(sh) + 1
            put_rows(img, ox, top, sh, colour)
            bottom = sh[-1]
            fill = [ox + i for i, ch in enumerate(bottom) if ch in colour]
            start, reach = (hy, y0) if beside else (first, first)   # beside: a stalk down to the body; crown: one row in
            if beside:
                fill = [x0 + ex]
            ch = bottom[ax] if bottom[ax] in colour else "#"
            for y in range(start, reach + 1):
                for x in fill:
                    img.putpixel((x, y), colour[ch])
                for x in (min(fill) - 1, max(fill) + 1):
                    if 0 <= x < CELL and img.getpixel((x, y)) in hat:
                        img.putpixel((x, y), sk.c("ink"))

    # hooks
    def prop(self, img, state, box):
        pass

    def marks(self, img, state, box):
        pass

    def extra(self, img, state, box):
        pass

    def build(self, name, rows, state):
        sk = self.skin
        s = slug(name)
        img = sk.new(CELL, CELL)
        w, h = max(len(r) for r in rows), len(rows)
        x0 = 12 - w // 2
        y0 = ANCHOR[1] - h   # body rows y0..y0+h-1, outline row at 23
        sleep = state == "asleep"
        body = sk.c("c_%s_sleep" % s if sleep else "c_%s" % s)
        belly = sk.c("c_%s_sleep_belly" % s if sleep else "c_%s_belly" % s)
        put_rows(img, x0, y0, rows, {"#": body, "+": belly})
        holes = enclosed_holes(rows) | set(EYES[s])
        for (ex, ey) in holes:
            img.putpixel((x0 + ex, y0 + ey), sk.c("ink"))
            if sleep and ex + 1 < w and rows[ey][ex + 1] == "#":
                img.putpixel((x0 + ex + 1, y0 + ey), sk.c("ink"))   # shut eyes: a flat line
        box = dict(x0=x0, y0=y0, w=w, h=h, slug=s)
        if state == "waiting":   # raised arm, waving
            arm = [(x0 - 1, y0 + 4), (x0 - 2, y0 + 3), (x0 - 2, y0 + 2), (x0 - 3, y0 + 1), (x0 - 3, y0), (x0 - 2, y0)]
            for p in arm:
                img.putpixel(p, body)
        hw = max(len(r) for r in self.hat_rows)
        hx = 12 - hw // 2
        hy = y0 - len(self.hat_rows) + 1 + (self.hat_sleep_drop if sleep else 0)
        put_rows(img, hx, hy, self.hat_rows, {k: sk.c(v) for k, v in self.hat_colours.items()})
        box.update(hx=hx, hy=hy, hw=hw)
        self.ears(img, rows, s, x0, y0, hy, body, belly)
        self.prop(img, state, box)
        outline(img, sk.c("ink"))
        self.extra(img, state, box)
        self.marks(img, state, box)
        rel = "creatures/%s-%s.png" % (s, state)
        img.save(os.path.join(sk.dir, rel))
        sk.creature_files.setdefault(s, {})[state] = rel
        return img

    def build_all(self):
        for name, rows in CREATURES:
            for st in STATES:
                self.build(name, rows, st)


def nine(img, w, h, l=8, t=8, r=8, b=8):
    """Stretches a 9-slice to w x h by tiling the edges and middle."""
    out = Image.new("RGBA", (w, h))
    W, H = img.size
    mw, mh = W - l - r, H - t - b
    def tile(src_box, dst_box):
        tile_img = img.crop(src_box)
        x0, y0, x1, y1 = dst_box
        for y in range(y0, y1, tile_img.height):
            for x in range(x0, x1, tile_img.width):
                cw, ch = min(tile_img.width, x1 - x), min(tile_img.height, y1 - y)
                out.paste(tile_img.crop((0, 0, cw, ch)), (x, y))
    tile((0, 0, l, t), (0, 0, l, t))
    tile((W - r, 0, W, t), (w - r, 0, w, t))
    tile((0, H - b, l, H), (0, h - b, l, h))
    tile((W - r, H - b, W, H), (w - r, h - b, w, h))
    tile((l, 0, l + mw, t), (l, 0, w - r, t))
    tile((l, H - b, l + mw, H), (l, h - b, w - r, h))
    tile((0, t, l, t + mh), (0, t, l, h - b))
    tile((W - r, t, W, t + mh), (w - r, t, w, h - b))
    tile((l, t, l + mw, t + mh), (l, t, w - r, h - b))
    return out


def dither_band(d, skin, y0, y1, top, bottom, x1=640):
    """Hard band change with a checker row pair between, no smooth gradient."""
    d.rectangle([0, y0, x1 - 1, y1 - 1], fill=skin.c(top))
    for y in (y1 - 2, y1 - 1):
        for x in range(0, x1):
            if (x + y) % 2 == 0:
                d.point((x, y), fill=skin.c(bottom))
