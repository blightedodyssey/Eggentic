"""Draws the cozy room skin's pixel art at its native size.

Every file is an indexed PNG that shares one palette: the index of a pixel is
its palette slot, so a skin can recolour a slot without redrawing. Index 0 is
see-through. One native pixel is one pixel of the art; the room is 480x270, so
a 1920x1080 screen shows it at 4x.

The creatures are read from Creatures.js (one string per row, "#" the main
colour, "+" the second), so this file never holds a third copy of them.

    python3 tools/build.py [--creatures PATH] [--out DIR]
"""
import argparse
import json
import os

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
SKIN = os.path.dirname(HERE)
REPO = os.path.dirname(os.path.dirname(os.path.dirname(SKIN)))

# ------------------------------------------------------------------ palette
# (slot name, colour). The order is the index in every PNG; never reorder,
# only add at the end.
PALETTE = [
    ("clear", "#000000"),
    ("outline", "#33241F"),
    ("cream", "#FFF4E4"),
    ("paper", "#F7E5CE"),
    ("wall", "#F2DCC2"),
    ("wall_stripe", "#EBD0B2"),
    ("wall_shadow", "#D6B494"),
    ("wood", "#B87A56"),
    ("wood_dark", "#74462F"),
    ("floor", "#C68B62"),
    ("floor_alt", "#BC8159"),
    ("floor_seam", "#A26C4A"),
    ("rose", "#E3A091"),
    ("rose_light", "#F0C2B5"),
    ("sage", "#9DBFA5"),
    ("sage_dark", "#6E9A78"),
    ("sage_light", "#B8D4BE"),
    ("loud", "#F07A2E"),
    ("loud_light", "#F7A46A"),
    ("glow", "#FFE4A6"),
    ("pot", "#C46A4A"),
    ("muted", "#8E6B58"),
    ("peach", "#F4A988"),
    ("mint", "#9FD3B5"),
    ("lavender", "#B9A6E0"),
    ("butter", "#F3D27A"),
    ("sky_blue", "#9CC7E8"),
    ("pink", "#EBA2B4"),
    ("morning_1", "#CFE3F0"),
    ("morning_2", "#F6E3C8"),
    ("morning_3", "#F8CDB0"),
    ("morning_4", "#F4B9A6"),
    ("day_1", "#8EC3EA"),
    ("day_2", "#A7D2EF"),
    ("day_3", "#BFDDF2"),
    ("day_4", "#D5E9F5"),
    ("evening_1", "#F7C590"),
    ("evening_2", "#F1A88C"),
    ("evening_3", "#C98DA4"),
    ("evening_4", "#8E7BAA"),
    ("night_1", "#2B2A4A"),
    ("night_2", "#35345A"),
    ("night_3", "#403F68"),
    ("night_4", "#4C4A74"),
    ("moon", "#F6EBCF"),
]
SLOT = {n: i for i, (n, _) in enumerate(PALETTE)}


def _flat_palette():
    out = []
    for _, h in PALETTE:
        h = h.lstrip("#")
        out += [int(h[i:i + 2], 16) for i in (0, 2, 4)]
    return out + [0, 0, 0] * (256 - len(PALETTE))


class Art:
    """A canvas of palette slots."""

    def __init__(self, w, h):
        self.img = Image.new("P", (w, h), 0)
        self.img.putpalette(_flat_palette())
        self.d = ImageDraw.Draw(self.img)

    def rect(self, x, y, w, h, slot):
        if w > 0 and h > 0:
            self.d.rectangle([x, y, x + w - 1, y + h - 1], fill=SLOT[slot])

    def frame(self, x, y, w, h, slot, t=1):
        self.rect(x, y, w, t, slot)
        self.rect(x, y + h - t, w, t, slot)
        self.rect(x, y, t, h, slot)
        self.rect(x + w - t, y, t, h, slot)

    def px(self, x, y, slot):
        if 0 <= x < self.img.width and 0 <= y < self.img.height:
            self.img.putpixel((x, y), SLOT[slot])

    def rows(self, rows, x, y, slots, cell=1):
        """Pixel rows; each character maps to a slot through `slots` ('.' is skipped)."""
        for j, r in enumerate(rows):
            for i, ch in enumerate(r):
                if ch in slots:
                    self.rect(x + i * cell, y + j * cell, cell, cell, slots[ch])

    def blob(self, rows, x, y, fill, cell=2):
        """Chunky cells with a one-pixel outline, the creatures' way of drawing."""
        cells = [(i, j) for j, r in enumerate(rows) for i, ch in enumerate(r) if ch != "."]
        for i, j in cells:
            self.rect(x + i * cell - 1, y + j * cell - 1, cell + 2, cell + 2, "outline")
        for i, j in cells:
            ch = rows[j][i]
            self.rect(x + i * cell, y + j * cell, cell, cell, fill.get(ch, fill.get("#")))

    def used(self):
        return sorted({PALETTE[i][0] for _, i in self.img.getcolors(256) if i != 0})

    def save(self, path):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        # transparency=0 writes a tRNS chunk for index 0 only.
        self.img.save(path, transparency=0, optimize=False)


# ------------------------------------------------------------------ room
W, H = 480, 270
FLOOR_Y = 214          # first floor row under the skirting board
WALL_BOTTOM = 208      # first row of the skirting board
STRIPE_STEP, STRIPE_AT, STRIPE_W = 16, 6, 4
PLANK_H, PLANK_STEP = 7, 75

WINDOW_AT = (129, 132)  # where window/*.png goes on the room, top-left
WINDOW_SIZE = (86, 74)


def wall(a, x0, w, h):
    a.rect(x0, 0, w, h, "wall")
    for x in range(x0 - (x0 % STRIPE_STEP), x0 + w, STRIPE_STEP):
        a.rect(max(x0, x + STRIPE_AT), 0, min(STRIPE_W, x0 + w - (x + STRIPE_AT)), h, "wall_stripe")


def floor(a, x0, y0, w, h):
    for i, y in enumerate(range(y0, y0 + h, PLANK_H)):
        a.rect(x0, y, w, PLANK_H, "floor" if i % 2 else "floor_alt")
        a.rect(x0, y + PLANK_H - 1, w, 1, "floor_seam")
        off = 37 if i % 2 else 0  # every other plank row shifts by half a plank
        for x in range(off, w, PLANK_STEP):
            a.rect(x0 + x, y, 1, PLANK_H - 1, "floor_seam")


def skirting(a, x0, w):
    a.rect(x0, WALL_BOTTOM, w, 6, "wood_dark")
    a.rect(x0, WALL_BOTTOM, w, 1, "wood")


PLANT_LEAVES = ["...#.#...", "..##.##..", ".###.###.", "##.###.##", ".#######.", "..#####..", "...###..."]
PLANT_BUD = ["....#....", "...###...", "....#...."]
POT = ["#########", ".#######.", ".#######.", "..#####.."]
LAMP_SHADE = ["..######..", ".########.", "##########"]


def room_background():
    a = Art(W, H)
    wall(a, 0, W, WALL_BOTTOM)
    floor(a, 0, FLOOR_Y, W, H - FLOOR_Y)
    skirting(a, 0, W)
    perches = {}
    # shelf with books, a plant and a lamp
    sx, sy, sw = 213, 186, 118
    books = [("rose", 7, 18), ("sage", 6, 15), ("butter", 8, 19), ("sky_blue", 5, 14), ("lavender", 7, 17)]
    bx = sx + 8
    for slot, bw, bh in books:
        a.rect(bx, sy - bh, bw, bh, slot)
        a.frame(bx, sy - bh, bw, bh, "outline")
        a.rect(bx + 2, sy - bh + 3, bw - 4, 1, "outline")
        bx += bw + 1
    a.blob(POT, sx + 54, sy - 8, {"#": "pot"})
    a.blob(PLANT_LEAVES, sx + 54, sy - 22, {"#": "sage_dark"})
    a.blob(PLANT_BUD, sx + 54, sy - 28, {"#": "sage"})
    # lamp: base, stand and a glowing shade
    a.rect(sx + 94, sy - 4, 10, 4, "wood_dark")
    a.frame(sx + 94, sy - 4, 10, 4, "outline")
    a.rect(sx + 98, sy - 16, 2, 12, "outline")
    a.blob(LAMP_SHADE, sx + 89, sy - 23, {"#": "glow"})
    a.rect(sx, sy, sw, 4, "wood")
    a.rect(sx, sy + 4, sw, 2, "wood_dark")
    a.rect(sx, sy - 1, sw, 1, "outline")
    for bx in (sx + 6, sx + sw - 9):
        a.rect(bx, sy + 6, 3, 7, "wood_dark")
    perches["shelf"] = {"x": sx + 76, "y": sy - 1, "note": "free end of the shelf, between the plant and the lamp"}
    # rug
    rx, ry, rw, rh = 140, 235, 175, 28
    a.rect(rx, ry, rw, rh, "rose")
    a.frame(rx, ry, rw, rh, "outline")
    a.rect(rx + 5, ry + 5, rw - 10, rh - 10, "rose_light")
    for x in range(rx + 10, rx + rw - 10, 10):
        a.rect(x, ry + 13, 5, 2, "rose")
    perches["rug_left"] = {"x": rx + 50, "y": ry + 15, "note": "on the rug, left"}
    perches["rug_right"] = {"x": rx + 120, "y": ry + 15, "note": "on the rug, right"}
    # cushion
    cx, cy, cw, ch = 30, 240, 55, 20
    a.rect(cx, cy, cw, ch, "sage")
    a.frame(cx, cy, cw, ch, "outline")
    a.rect(cx + 4, cy + 4, cw - 8, 3, "sage_light")
    perches["cushion"] = {"x": cx + cw // 2, "y": cy + 3, "note": "top of the cushion"}
    perches["window_sill"] = {"x": WINDOW_AT[0] + 43, "y": WINDOW_AT[1] + 67,
                              "note": "on the window's sill, with the window drawn behind"}
    return a, perches


def wall_tile():
    a = Art(STRIPE_STEP, FLOOR_Y)
    wall(a, 0, STRIPE_STEP, WALL_BOTTOM)
    skirting(a, 0, STRIPE_STEP)
    return a


def floor_tile():
    # planks repeat every PLANK_STEP across and every 2 planks down
    a = Art(PLANK_STEP, PLANK_H * 2)
    floor(a, 0, 0, PLANK_STEP, PLANK_H * 2)
    return a


# ------------------------------------------------------------------ window
SUN = [".####.", "######", "######", "######", "######", ".####."]
SUN_BIG = ["..####..", ".######.", "########", "########", "########", "########", ".######.", "..####.."]
CLOUD = ["..###....", ".######..", "#########"]
CLOUD_S = [".###..", "######"]
MOON = ["..###.", ".##...", "##....", "##....", "##....", ".##...", "..###."]


def window(time):
    a = Art(*WINDOW_SIZE)
    gx, gy, gw, gh = 14, 10, 56, 54
    bands = {
        "morning": ["morning_1", "morning_1", "morning_2", "morning_2", "morning_3", "morning_4"],
        "day": ["day_1", "day_1", "day_2", "day_2", "day_3", "day_4"],
        "evening": ["evening_1", "evening_1", "evening_2", "evening_2", "evening_3", "evening_4"],
        "night": ["night_1", "night_1", "night_2", "night_2", "night_3", "night_4"],
    }[time]
    for i, slot in enumerate(bands):
        a.rect(gx, gy + i * 9, gw, 9, slot)
    if time == "morning":
        a.rows(SUN_BIG[:5], gx + 6, gy + gh - 5, {"#": "glow"})  # rising, cut by the sill
        a.rows(CLOUD_S, gx + 34, gy + 12, {"#": "cream"})
    elif time == "day":
        a.rows(SUN_BIG, gx + 40, gy + 5, {"#": "glow"})
        a.rows(CLOUD, gx + 4, gy + 9, {"#": "cream"})
        a.rows(CLOUD_S, gx + 30, gy + 34, {"#": "cream"})
        a.rows(["#.#", ".#."], gx + 22, gy + 21, {"#": "muted"})  # one bird
    elif time == "evening":
        a.rows(SUN_BIG, gx + 35, gy + 6, {"#": "glow"})
        a.rows(CLOUD, gx + 4, gy + 18, {"#": "cream"})
    else:
        a.rows(MOON, gx + 38, gy + 6, {"#": "moon"})
        for sx_, sy_, s in [(6, 5, "moon"), (19, 12, "glow"), (28, 4, "moon"), (9, 31, "glow"),
                            (48, 26, "moon"), (24, 40, "moon"), (44, 46, "glow"), (4, 46, "moon")]:
            a.px(gx + sx_, gy + sy_, s)
        for sx_, sy_ in [(19, 12), (44, 46)]:  # two bigger stars, a plus each
            for dx, dy in ((-1, 0), (1, 0), (0, -1), (0, 1)):
                a.px(gx + sx_ + dx, gy + sy_ + dy, "glow")
    # frame and cross bars
    a.frame(gx - 4, gy - 4, gw + 8, gh + 8, "wood_dark", 4)
    a.rect(gx + gw // 2 - 1, gy, 2, gh, "wood_dark")
    a.rect(gx, gy + gh // 2 - 1, gw, 2, "wood_dark")
    # sill
    a.rect(7, gy + gh + 4, 70, 4, "wood")
    a.rect(7, gy + gh + 7, 70, 1, "wood_dark")
    # curtains and rod
    for cx in (3, 73):
        a.rect(cx, 3, 8, gh + 12, "rose")
        for yy in range(3, gh + 12, 6):
            a.rect(cx + 2, yy, 2, 3, "rose_light")
    a.rect(0, 1, WINDOW_SIZE[0], 3, "wood_dark")
    return a


# ------------------------------------------------------------------ panel frame (nine slice)
def panel_frame(loud=False):
    edge = "loud" if loud else "wood_dark"
    inner = "loud_light" if loud else "wood"
    shadow = 4
    w, h = 40, 40
    a = Art(w, h)
    bw, bh = w - shadow, h - shadow
    a.rect(shadow, shadow, bw, bh, "wall_shadow")  # hard block shadow, down and right
    a.rect(0, 0, bw, bh, "cream")
    a.frame(0, 0, bw, bh, edge, 2)
    a.frame(2, 2, bw - 4, bh - 4, inner, 1)
    a.rect(2, 2, bw - 4, 10, "wood_dark")  # title board: the app writes the title on it
    return a, {"left": 3, "top": 13, "right": 3 + shadow, "bottom": 3 + shadow}


# ------------------------------------------------------------------ creatures
CELL = 3

EYES = {
    "Bytebat": [(3, 2), (6, 2)],
    "Kernel Kit": [(1, 3), (5, 3)],
    "Debuggle": [(3, 2), (5, 2)],
    "Squidlet": [(2, 3), (6, 3)],
    "Gloop": [(3, 3), (6, 3)],
    "Hoot Loop": [(1, 3), (2, 3), (6, 3), (7, 3), (1, 4), (2, 4), (6, 4), (7, 4)],
    "Daemon": [(2, 2), (5, 2)],
    "Frogram": [(2, 1), (7, 1)],
    "Bitbot": [(2, 3), (6, 3)],
    "Forkfox": [(1, 3), (3, 3)],
    "Rubber Duck": [(3, 2)],
    "Dragling": [(2, 2), (5, 2)],
}

BODY = {
    "Bytebat": "sky_blue", "Kernel Kit": "lavender", "Debuggle": "mint", "Squidlet": "lavender",
    "Gloop": "pink", "Hoot Loop": "peach", "Daemon": "mint", "Frogram": "mint", "Bitbot": "sky_blue",
    "Forkfox": "peach", "Rubber Duck": "butter", "Dragling": "butter",
}

STATES = ["working", "waiting", "done", "stuck", "asleep"]

Z_BIG = ["#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"]
Z_SMALL = ["###", "..#", ".#.", "#..", "###"]
BANG = ["##", "##", "##", "##", "##", "##", "..", "##"]
TICK = ["....#", "...#.", "#.#..", ".#..."]
SCRIBBLE = ["...####.....", "..#....#....", ".#..##..#...", ".#.#..#..#..", "..#.##.#.#..",
            "...#...#..#.", "#...###..#..", ".#.......#.#", "..#######..."]
DROP = [".#.", "###", "###", ".#."]


def load_creatures(path):
    src = open(path, encoding="utf-8").read()
    body = src.split("var CREATURES = ", 1)[1].split("var FRAMES", 1)[0]
    return {c["name"]: c["rows"] for c in json.loads(body)}


def creature_cells(rows, pose):
    cells = {}
    for y, row in enumerate(rows):
        for x, ch in enumerate(row):
            if ch in "#+":
                cells[(x, y)] = "m" if ch == "#" else "s"
    extra = {}
    if pose == "wave":
        mx = max(x for (x, y) in cells if y == 4)
        for c in [(mx + 1, 4), (mx + 2, 3), (mx + 2, 2), (mx + 2, 1), (mx + 3, 1), (mx + 2, 0),
                  (mx + 3, 0), (mx + 4, 1), (mx + 2, -1)]:
            cells[c] = "m"
        extra["hand"] = (mx + 3, 0)
    return cells, extra


def draw_creature(a, name, rows, state, ox, oy):
    """Body grid cell (0, 0) at (ox, oy). Returns the feet point."""
    body = BODY[name]
    pose = {"waiting": "wave"}.get(state, "sit")
    cells, extra = creature_cells(rows, pose)
    eyes = EYES[name]
    c = CELL
    for (x, y) in cells:
        a.rect(ox + x * c - 1, oy + y * c - 1, c + 2, c + 2, "outline")
    for (x, y), k in cells.items():
        a.rect(ox + x * c, oy + y * c, c, c, body if k == "m" else "cream")
    bw = max(len(r) for r in rows)
    bh = len(rows)
    for (ex, ey) in eyes:
        x, y = ox + ex * c, oy + ey * c
        if state == "asleep":
            a.rect(x, y, c, c, body)
        elif state == "stuck":
            a.rect(x, y, c, c, body)
        else:
            a.rect(x, y, c, c, "outline")
    if state == "stuck":
        # x eyes; an eye made of four cells (Hoot Loop) gets one big x
        cols = sorted({ex for ex, _ in eyes})
        groups = [[e for e in eyes if e[0] in (cx_, cx_ + 1)] for cx_ in cols[::2]] if len(eyes) == 8 else [[e] for e in eyes]
        for g in groups:
            x0 = ox + min(e[0] for e in g) * c
            y0 = oy + min(e[1] for e in g) * c
            n = c * (2 if len(g) == 4 else 1)
            for dd in range(n):
                a.px(x0 + dd, y0 + dd, "outline")
                a.px(x0 + n - 1 - dd, y0 + dd, "outline")
    if state == "asleep":
        last = max(ey for _, ey in eyes)
        for (ex, ey) in eyes:
            if ey == last:
                wide = len(eyes) < 8
                a.rect(ox + ex * c - (1 if wide else 0), oy + ey * c + c - 1, c + (2 if wide else 0), 1, "outline")
        zx = ox + bw * c + 1
        a.rows(Z_SMALL, zx, oy - 2, {"#": "muted"})
        a.rows(Z_BIG, zx + 4, oy - 11, {"#": "muted"})
    if state == "working":
        kx, ky = ox - c, oy + 6 * c
        kw, kh = bw * c + 2 * c, 3 * c
        a.rect(kx - 1, ky - 1, kw + 2, kh + 2, "outline")
        a.rect(kx, ky, kw, kh, "wood_dark")
        for ix in range(kx + 1, kx + kw - 1, 2):
            for iy in (ky + 2, ky + 5):
                a.px(ix, iy, "cream")
        for px_ in (kx + c * 2, kx + kw - c * 3):  # paws on the keys
            a.rect(px_ - 1, ky - 2, c + 2, c + 1, "outline")
            a.rect(px_, ky - 1, c, c - 1, body)
        a.rect(kx + c * 2 + 1, ky - 6, 1, 3, "outline")  # tap ticks
        a.rect(kx + kw - c * 3 + 1, ky - 7, 1, 3, "outline")
    if state == "done":
        px_ = ox + bw * c + 2
        a.rect(px_ - 1, oy - c - 1, 3, c * 7 + 2, "outline")
        a.rect(px_, oy - c, 1, c * 7, "outline")
        fx, fy, fw, fh = px_ + 1, oy - c, 12, 9
        a.rect(fx, fy - 1, fw + 1, fh + 2, "outline")
        a.rect(fx, fy, fw, fh, "sage")
        a.rows(TICK, fx + 4, fy + 2, {"#": "outline"})
    if state == "waiting":
        hx, hy = extra["hand"]
        bx, by = ox + (hx + 2) * c, oy + hy * c
        for tx, ty, tw, th in ((bx, by - c, 3, 1), (bx + 1, by + 1, 3, 1), (bx, by + c + 1, 3, 1),
                               (ox + (hx - 3) * c, by - 2 * c, 1, 3)):
            a.rect(tx - 1, ty - 1, tw + 2, th + 2, "outline")
            a.rect(tx, ty, tw, th, "loud")
        # the loud speech bubble with a "!"
        qw, qh = 14, 17
        qx, qy = ox + 1, oy - qh - 9
        a.rect(qx - 1, qy - 1, qw + 2, qh + 2, "outline")
        a.rect(qx, qy, qw, qh, "loud")
        a.rows(BANG, qx + 6, qy + 5, {"#": "outline"})
        a.rect(qx + 2, qy + qh + 1, 4, 2, "outline")
        a.rect(qx + 3, qy + qh, 2, 1, "loud")
        a.rect(qx + 2, qy + qh + 3, 2, 2, "outline")
    if state == "stuck":
        sx_, sy_ = ox + 2, oy - 18
        a.rect(sx_ - 2, sy_ - 2, 16, 13, "outline")
        a.rect(sx_ - 1, sy_ - 1, 14, 11, "paper")
        a.rows(SCRIBBLE, sx_ + 1, sy_, {"#": "outline"})
        a.rect(sx_ + 2, sy_ + 12, 2, 2, "outline")  # thought dots
        a.rect(sx_ + 5, sy_ + 15, 1, 1, "outline")
        dx_ = ox + bw * c + 1
        a.rows(DROP, dx_ + 1, oy + 2, {"#": "sky_blue"})
        a.frame(dx_, oy + 1, 5, 6, "outline")
    return ox + (bw * c) // 2, oy + bh * c  # feet: bottom centre of the body


# A shared box for every creature sprite, so a state swap never moves a creature.
SPRITE_W, SPRITE_H = 64, 60
BODY_AT = (12, 30)  # where body cell (0, 0) goes inside the box


def creature_sprite(name, rows, state):
    a = Art(SPRITE_W, SPRITE_H)
    feet = draw_creature(a, name, rows, state, *BODY_AT)
    return a, feet


def bbox_ok(a):
    """True if nothing touches the box edge (so nothing got cut off)."""
    im = a.img
    for x in range(im.width):
        if im.getpixel((x, 0)) or im.getpixel((x, im.height - 1)):
            return False
    for y in range(im.height):
        if im.getpixel((0, y)) or im.getpixel((im.width - 1, y)):
            return False
    return True


def slug(name):
    return name.lower().replace(" ", "-")


# ------------------------------------------------------------------ build
def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--creatures", default=os.path.join(REPO, "shell", "plugins", "borderline.panel", "Creatures.js"))
    ap.add_argument("--out", default=SKIN)
    args = ap.parse_args()
    out = args.out
    creatures = load_creatures(args.creatures)
    sprites = []

    def add(art, rel, kind, anchor, **more):
        art.save(os.path.join(out, rel))
        e = {"id": rel[:-4].replace("/", "."), "file": rel, "kind": kind,
             "size": [art.img.width, art.img.height], "anchor": anchor, "slots": art.used()}
        e.update(more)
        sprites.append(e)

    room, perches = room_background()
    add(room, "room/background.png", "background", {"x": 0, "y": 0, "what": "top-left of the screen"},
        perches=perches, wall_bottom=WALL_BOTTOM, floor_top=FLOOR_Y)
    add(wall_tile(), "room/wall-tile.png", "tile",
        {"x": 0, "y": 0, "what": "wall and skirting; repeats across at x = 0, 16, 32 ... to widen the room"})
    add(floor_tile(), "room/floor-tile.png", "tile",
        {"x": 0, "y": 0, "what": "repeats at x = 0, 75, 150 ... and y = floor_top, +14 ...; matches the background's floor"})
    for t in ("morning", "day", "evening", "night"):
        add(window(t), "window/%s.png" % t, "window",
            {"x": 0, "y": 0, "what": "top-left; goes on the room at place_at"},
            place_at={"x": WINDOW_AT[0], "y": WINDOW_AT[1]}, time=t)
    for loud in (False, True):
        art, ns = panel_frame(loud)
        add(art, "panel/frame%s.png" % ("-loud" if loud else ""), "nine_slice",
            {"x": 0, "y": 0, "what": "top-left of the panel"}, nine_slice=ns,
            title_board={"x": 2, "y": 2, "height": 10, "text_slot": "cream"},
            note="square corners; edges and centre stretch or tile, corners stay as drawn")
    for name, rows in creatures.items():
        if name not in BODY:
            raise SystemExit("no body colour for " + name)
        for state in STATES:
            art, feet = creature_sprite(name, rows, state)
            if not bbox_ok(art):
                raise SystemExit("%s %s touches the sprite edge" % (name, state))
            add(art, "creatures/%s/%s.png" % (slug(name), state), "creature",
                {"x": feet[0], "y": feet[1], "what": "feet: bottom centre of the body"},
                creature=name, state=state, body_slot=BODY[name])
    manifest = {
        "skin": "cozy-room",
        "format": 1,
        "native": {"width": W, "height": H,
                   "note": "one art pixel is one native pixel; draw at a whole-number scale (4x on 1920x1080)"},
        "png": "indexed; each pixel's index is its palette slot, index 0 is see-through",
        "palette": [{"index": i, "slot": n, "hex": h} for i, (n, h) in enumerate(PALETTE)],
        "states": {
            "working": "typing at a keyboard",
            "waiting": "waiting for the user: raised hand and a loud orange ! bubble; the loudest state",
            "done": "holding a flag with a tick",
            "stuck": "x eyes, a scribbled thought and a sweat drop",
            "asleep": "closed eyes and Zs",
        },
        "sprites": sprites,
    }
    with open(os.path.join(out, "manifest.json"), "w", encoding="utf-8") as f:
        json.dump(manifest, f, indent=2)
        f.write("\n")
    print("wrote %d PNG files" % len(sprites))


if __name__ == "__main__":
    main()
