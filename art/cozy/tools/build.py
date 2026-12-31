"""Draws the cozy room skin's pixel art at native size, in the eggentic-art/1 format.

One file pixel is one art pixel. The wallpaper is 640x360, so 1920x1080 shows it
at 3x. Every PNG is RGBA and every pixel is either fully clear or one of the
manifest's palette colours. The creatures' shapes are read from the panel's
Creatures.js ("#" main colour, "+" second colour), so they are never copied.

    python3 tools/build.py [--creatures PATH] [--out DIR]
"""
import argparse
import json
import os

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
SKIN = os.path.dirname(HERE)
REPO = os.path.dirname(os.path.dirname(SKIN))

# ------------------------------------------------------------------ palette
# The first eleven slots are the ones every skin has; the rest are the room's.
PALETTE = [
    ("clear", "#00000000"),
    ("ink", "#33241F"),         # outlines, text
    ("paper", "#FFF4E4"),       # light fill, a creature's second colour
    ("panel", "#FFF7EA"),       # inside of the panel frame
    ("panel_edge", "#74462F"),  # the frame's edge and title board
    ("muted", "#8E6B58"),
    ("needs", "#F07A2E"),       # "needs you", and nothing else
    ("needs_ink", "#2B1E1A"),   # what is drawn on needs
    ("done", "#9DBFA5"),        # the done flag
    ("stuck", "#F5CFC2"),       # the stuck thought
    ("asleep", "#86644F"),      # the Zs
    ("wall", "#F2DCC2"),
    ("wall_stripe", "#EBD0B2"),
    ("wall_shadow", "#D6B494"),
    ("wood", "#B87A56"),
    ("wood_dark", "#7A4A31"),
    ("floor", "#C68B62"),
    ("floor_alt", "#BC8159"),
    ("floor_seam", "#A26C4A"),
    ("rose", "#E3A091"),
    ("rose_light", "#F0C2B5"),
    ("sage", "#97BBA0"),
    ("sage_dark", "#6E9A78"),
    ("sage_light", "#B8D4BE"),
    ("needs_light", "#F7A46A"),
    ("glow", "#FFE4A6"),
    ("pot", "#C46A4A"),
    ("peach", "#F4A988"),
    ("mint", "#9FD3B5"),
    ("lavender", "#B9A6E0"),
    ("butter", "#F3D27A"),
    ("sky_blue", "#9CC7E8"),
    ("pink", "#EBA2B4"),
    ("drop", "#7FB6E2"),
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
    ("coat", "#FFFFFF"),        # Patch the dog's white coat
    ("coat_shade", "#DCD3CE"),  # the dog's floppy ears, a shade darker than its coat
]
SLOT = {n: i for i, (n, _) in enumerate(PALETTE)}


def rgba(h):
    h = h.lstrip("#")
    a = int(h[6:8], 16) if len(h) == 8 else 255
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4)) + (a,)


class Art:
    """A canvas of palette slots; saved as RGBA."""

    def __init__(self, w, h):
        self.img = Image.new("P", (w, h), 0)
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

    def get(self, x, y):
        if 0 <= x < self.img.width and 0 <= y < self.img.height:
            return PALETTE[self.img.getpixel((x, y))][0]
        return "clear"

    def rows(self, rows, x, y, slots):
        for j, r in enumerate(rows):
            for i, ch in enumerate(r):
                if ch in slots:
                    self.px(x + i, y + j, slots[ch])

    def outlined(self, rows, x, y, slots, edge="ink"):
        """Pixel rows with a one-pixel outline that follows their shape."""
        pts = [(i, j) for j, r in enumerate(rows) for i, ch in enumerate(r) if ch in slots]
        inside = set(pts)
        for i, j in pts:
            for dx in (-1, 0, 1):
                for dy in (-1, 0, 1):
                    if (i + dx, j + dy) not in inside:
                        self.px(x + i + dx, y + j + dy, edge)
        self.rows(rows, x, y, slots)

    def used(self):
        return sorted({PALETTE[i][0] for _, i in self.img.getcolors(256) if i != 0})

    def save(self, path):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        lut = [rgba(h) for _, h in PALETTE]
        out = Image.new("RGBA", self.img.size)
        out.putdata([lut[i] for i in self.img.tobytes()])
        out.save(path, optimize=False)


# ------------------------------------------------------------------ room
W, H = 640, 360
WALL_BOTTOM = 277           # first row of the skirting board
FLOOR_TOP = 285             # first floor row
STRIPE_STEP, STRIPE_AT, STRIPE_W = 20, 8, 5
PLANK_H, PLANK_STEP = 9, 100

GLASS = (19, 12, 76, 72)    # the window's glass inside its piece
WINDOW_SIZE = (114, 93)
WINDOW_AT = (172, 177)      # where the window piece's top-left goes on the wallpaper


def wall(a, x0, w):
    a.rect(x0, 0, w, WALL_BOTTOM, "wall")
    for x in range(0, x0 + w, STRIPE_STEP):
        s0, s1 = max(x0, x + STRIPE_AT), min(x0 + w, x + STRIPE_AT + STRIPE_W)
        a.rect(s0, 0, s1 - s0, WALL_BOTTOM, "wall_stripe")
    a.rect(x0, WALL_BOTTOM, w, FLOOR_TOP - WALL_BOTTOM, "wood_dark")
    a.rect(x0, WALL_BOTTOM, w, 1, "wood")


def floor(a, x0, y0, w, h):
    for i, y in enumerate(range(y0, y0 + h, PLANK_H)):
        a.rect(x0, y, w, PLANK_H, "floor" if i % 2 else "floor_alt")
        a.rect(x0, y + PLANK_H - 1, w, 1, "floor_seam")
        off = PLANK_STEP // 2 if i % 2 else 0  # every other row shifts half a plank
        for x in range(off, w, PLANK_STEP):
            a.rect(x0 + x, y, 1, PLANK_H - 1, "floor_seam")


POT = ["#####################", ".###################.", "..#################..",
       "..#################..", "...###############...", "....#############...."]
LEAVES = ["........#..#........", ".......##..##.......", "..##..###..###..##..",
          ".####.###..###.####.", "..#####.#..#.#####..", "....####.##.####....",
          "......###..###......", "........####........"]


def wallpaper():
    a = Art(W, H)
    wall(a, 0, W)
    floor(a, 0, FLOOR_TOP, W, H - FLOOR_TOP)
    perches = {}
    # shelf with books and a plant
    sx, sy, sw = 284, 248, 157
    books = [("rose", 9, 23), ("sage", 7, 20), ("butter", 10, 25), ("sky_blue", 7, 19), ("lavender", 9, 22)]
    bx = sx + 10
    for slot, bw, bh in books:
        a.rect(bx, sy - bh, bw, bh, slot)
        a.frame(bx, sy - bh, bw, bh, "ink")
        a.rect(bx + 2, sy - bh + 4, bw - 4, 1, "ink")
        bx += bw + 1
    px, py = sx + 66, sy - 6
    a.outlined(POT, px, py, {"#": "pot"})
    a.rect(px, py, 21, 1, "ink")
    a.outlined(LEAVES, px, py - 9, {"#": "sage_dark"})
    a.rect(sx, sy, sw, 5, "wood")
    a.rect(sx, sy + 5, sw, 2, "wood_dark")
    a.rect(sx, sy - 1, sw, 1, "ink")
    for bx in (sx + 8, sx + sw - 12):
        a.rect(bx, sy + 7, 4, 9, "wood_dark")
    perches["shelf"] = {"at": [sx + 125, sy - 1], "note": "free end of the shelf, right of the plant"}
    # rug
    rx, ry, rw, rh = 187, 313, 233, 37
    a.rect(rx, ry, rw, rh, "rose")
    a.frame(rx, ry, rw, rh, "ink")
    a.rect(rx + 7, ry + 7, rw - 14, rh - 14, "rose_light")
    for x in range(rx + 13, rx + rw - 13, 13):
        a.rect(x, ry + 17, 7, 3, "rose")
    perches["rug_left"] = {"at": [253, 333], "note": "on the rug, left"}
    perches["rug_right"] = {"at": [347, 333], "note": "on the rug, right"}
    # cushion
    cx, cy, cw, ch = 40, 320, 73, 27
    a.rect(cx, cy, cw, ch, "sage")
    a.frame(cx, cy, cw, ch, "ink")
    a.rect(cx + 5, cy + 5, cw - 10, 4, "sage_light")
    perches["cushion"] = {"at": [cx + cw // 2, cy + 2], "note": "top of the cushion"}
    perches["window_sill"] = {"at": [WINDOW_AT[0] + GLASS[0] + GLASS[2] // 2, WINDOW_AT[1] + GLASS[1] + GLASS[3] + 4],
                              "note": "on the window's sill, with the window drawn behind"}
    return a, perches


def wall_tile():
    a = Art(STRIPE_STEP, FLOOR_TOP)
    wall(a, 0, STRIPE_STEP)
    return a


def floor_tile():
    a = Art(PLANK_STEP, PLANK_H * 2)
    floor(a, 0, 0, PLANK_STEP, PLANK_H * 2)
    return a


# ------------------------------------------------------------------ window
def disc(a, cx, cy, r, slot):
    for y in range(-r, r + 1):
        for x in range(-r, r + 1):
            if x * x + y * y <= r * r + r:
                a.px(cx + x, cy + y, slot)


CLOUD = ["......####..........", "....########........", "..############.####.", "####################"]
CLOUD_S = ["..####....", "##########"]
MOON = ["...####.", ".####...", "####....", "###.....", "###.....", "####....", ".####...", "...####."]


def window(time):
    a = Art(*WINDOW_SIZE)
    gx, gy, gw, gh = GLASS
    bands = {
        "morning": ["morning_1", "morning_1", "morning_2", "morning_2", "morning_3", "morning_4"],
        "day": ["day_1", "day_1", "day_2", "day_2", "day_3", "day_4"],
        "evening": ["evening_1", "evening_1", "evening_2", "evening_2", "evening_3", "evening_4"],
        "night": ["night_1", "night_1", "night_2", "night_2", "night_3", "night_4"],
    }[time]
    for i, slot in enumerate(bands):
        a.rect(gx, gy + i * 12, gw, 12, slot)
    if time == "morning":
        disc(a, gx + 14, gy + gh - 2, 8, "glow")  # just rising
        a.rows(CLOUD_S, gx + 46, gy + 16, {"#": "paper"})
    elif time == "day":
        disc(a, gx + 58, gy + 13, 7, "glow")
        a.rows(CLOUD, gx + 4, gy + 12, {"#": "paper"})
        a.rows(CLOUD_S, gx + 42, gy + 46, {"#": "paper"})
        a.rows(["#...#", ".#.#.", "..#.."], gx + 28, gy + 30, {"#": "muted"})  # a bird
    elif time == "evening":
        disc(a, gx + 52, gy + 44, 8, "glow")  # low, going down
        a.rows(CLOUD, gx + 5, gy + 22, {"#": "paper"})
    else:
        a.rows(MOON, gx + 50, gy + 8, {"#": "moon"})
        for sx_, sy_ in [(8, 7), (30, 5), (12, 40), (64, 34), (32, 52), (6, 62), (58, 62)]:
            a.px(gx + sx_, gy + sy_, "moon")
        for sx_, sy_ in [(24, 16), (60, 54)]:  # two bigger stars
            for dx, dy in ((0, 0), (-1, 0), (1, 0), (0, -1), (0, 1)):
                a.px(gx + sx_ + dx, gy + sy_ + dy, "glow")
    a.frame(gx - 5, gy - 5, gw + 10, gh + 10, "wood_dark", 5)
    a.rect(gx + gw // 2 - 1, gy, 2, gh, "wood_dark")
    a.rect(gx, gy + gh // 2 - 1, gw, 2, "wood_dark")
    a.rect(gx - 9, gy + gh + 4, gw + 18, 5, "wood")  # sill
    a.rect(gx - 9, gy + gh + 8, gw + 18, 1, "wood_dark")
    for cx in (gx - 15, gx + gw + 4):  # curtains
        a.rect(cx, gy - 9, 11, gh + 16, "rose")
        for yy in range(gy - 9, gy + gh + 7, 8):
            a.rect(cx + 3, yy, 3, 4, "rose_light")
    a.rect(0, gy - 12, WINDOW_SIZE[0], 3, "wood_dark")  # rod
    return a


# ------------------------------------------------------------------ panel frames (nine slice, 8 on every side)
def frame(needs=False):
    a = Art(24, 24)
    a.rect(3, 3, 21, 21, "ink" if needs else "wall_shadow")  # hard block shadow
    a.rect(0, 0, 21, 21, "needs" if needs else "panel")
    a.frame(0, 0, 21, 21, "ink" if needs else "panel_edge", 2)
    a.frame(2, 2, 17, 17, "needs_light" if needs else "wood", 1)
    a.rect(2, 2, 17, 6, "needs_ink" if needs else "panel_edge")  # title board: the shell writes the title here
    return a


# ------------------------------------------------------------------ creatures
EYES = {
    "Bytebat": [(3, 2), (6, 2)], "Kernel Kit": [(1, 3), (5, 3)], "Debuggle": [(3, 2), (5, 2)],
    "Squidlet": [(2, 3), (6, 3)], "Gloop": [(3, 3), (6, 3)],
    "Hoot Loop": [(1, 3), (2, 3), (6, 3), (7, 3), (1, 4), (2, 4), (6, 4), (7, 4)],
    "Daemon": [(2, 2), (5, 2)], "Frogram": [(2, 1), (7, 1)], "Bitbot": [(2, 3), (6, 3)],
    "Forkfox": [(1, 3), (3, 3)], "Rubber Duck": [(3, 2)], "Dragling": [(2, 2), (5, 2)],
    "Patch": [(2, 2), (4, 2)],
}
BODY = {
    "Bytebat": "sky_blue", "Kernel Kit": "lavender", "Debuggle": "mint", "Squidlet": "lavender",
    "Gloop": "pink", "Hoot Loop": "peach", "Daemon": "mint", "Frogram": "mint", "Bitbot": "sky_blue",
    "Forkfox": "peach", "Rubber Duck": "butter", "Dragling": "butter", "Patch": "coat",
}
# The colour of "+" where it is not paper: the dog's patch, spots and nose are black.
SECOND = {"Patch": "ink"}
# Cells drawn a shade darker than the body, so the dog's floppy ears show on its white head.
SHADE = {"Patch": ("coat_shade", [(0, 1), (0, 2), (0, 3), (0, 4), (0, 5), (6, 1), (6, 2), (6, 3), (6, 4)])}
STATES = ["working", "waiting", "done", "stuck", "asleep"]
CELL_SIZE, ANCHOR = (24, 24), (12, 23)

BANG = ["##", "##", "##", "##", "##", "..", "##"]
SCRIBBLE = [".###.", "#..#.", "#.#.#", ".#..#", "..##."]
Z_BIG = ["####", "..#.", ".#..", "####"]
Z_SMALL = ["###", ".#.", "#..", "###"]
DROP = [".#.", "###", "###", ".#."]


def load_creatures(path):
    src = open(path, encoding="utf-8").read()
    body = src.split("var CREATURES = ", 1)[1].split("var FRAMES", 1)[0]
    return {c["name"]: c["rows"] for c in json.loads(body)}


def creature(name, rows, state):
    a = Art(*CELL_SIZE)
    body = BODY[name]
    bw, bh = max(len(r) for r in rows), len(rows)
    ox, oy = ANCHOR[0] - bw // 2, ANCHOR[1] - bh  # bottom outline row lands on the anchor row
    cells = {(x, y): ("m" if ch == "#" else "s") for y, r in enumerate(rows) for x, ch in enumerate(r) if ch in "#+"}
    if state == "waiting":
        # a raised arm on the left side (the tails are mostly on the right)
        mn = min(x for (x, y) in cells if y == 4)
        for c in [(mn - 1, 4), (mn - 2, 3), (mn - 2, 2), (mn - 2, 1), (mn - 3, 1), (mn - 2, 0),
                  (mn - 3, 0), (mn - 4, 1), (mn - 2, -1)]:
            cells[c] = "m"
    for (x, y) in cells:
        for dx in (-1, 0, 1):
            for dy in (-1, 0, 1):
                if (x + dx, y + dy) not in cells:
                    a.px(ox + x + dx, oy + y + dy, "ink")
    for (x, y), k in cells.items():
        a.px(ox + x, oy + y, body if k == "m" else SECOND.get(name, "paper"))
    if name in SHADE:
        shade, where = SHADE[name]
        for (x, y) in where:
            if cells.get((x, y)) == "m":
                a.px(ox + x, oy + y, shade)
    eyes = EYES[name]

    def lid(ex, ey):
        near = [cells.get((ex + d, ey)) for d in (-1, 1)]
        return SECOND.get(name, "paper") if "s" in near and "m" not in near else body

    big = len(eyes) == 8  # Hoot Loop: each eye is 2x2
    for (ex, ey) in eyes:
        x, y = ox + ex, oy + ey
        if state == "asleep":
            a.px(x, y, lid(ex, ey))
        else:
            a.px(x, y, "ink")
    if state == "asleep":
        # closed eyes: a short dash
        last = max(ey for _, ey in eyes)
        for (ex, ey) in eyes:
            if big:
                if ey == last:
                    a.px(ox + ex, oy + ey, "ink")
            else:
                mid = sum(e[0] for e in eyes) / len(eyes)
                out_ = -1 if ex < mid else 1
                a.px(ox + ex, oy + ey, "ink")
                if (ex + out_, ey) in cells:
                    a.px(ox + ex + out_, oy + ey, "ink")
        zx = ox + bw - 2
        a.rows(Z_SMALL, zx, oy - 6, {"#": "asleep"})
        a.rows(Z_BIG, zx + 3, oy - 10, {"#": "asleep"})
    if state == "stuck":
        # a scribbled thought above the head, and a sweat drop by the face
        tx, ty = ox + bw - 6, oy - 10
        a.rect(tx - 1, ty - 1, 9, 9, "ink")
        a.rect(tx, ty, 7, 7, "stuck")
        a.rows(SCRIBBLE, tx + 1, ty + 1, {"#": "ink"})
        a.px(tx + 1, ty + 9, "ink")
        dxp = ox - 4
        a.outlined(DROP, dxp, oy + 1, {"#": "drop"})
        a.px(dxp + 1, oy + 2, "paper")
    if state == "working":
        kx, ky, kw, kh = ox - 2, oy + 7, bw + 4, 2
        a.rect(kx - 1, ky - 1, kw + 2, kh + 2, "ink")
        a.rect(kx, ky, kw, kh, "wood_dark")
        for ix in range(kx + 1, kx + kw - 1, 2):
            a.px(ix, ky, "paper")
        a.rect(kx - 2, ky - 4, 1, 2, "ink")  # tap ticks, past the body's sides
        a.rect(kx + kw + 1, ky - 5, 1, 2, "ink")
    if state == "done":
        pole = ox - 1  # held against the body's side
        a.rect(pole, oy - 5, 1, bh + 4, "ink")
        a.rect(pole - 5, oy - 5, 6, 6, "ink")
        a.rect(pole - 4, oy - 4, 4, 4, "done")
        a.rows(["...#", "..#.", "#.#.", ".#.."], pole - 4, oy - 4, {"#": "ink"})
    if state == "waiting":
        mn = min(x for (x, y) in cells if y == 4 and x >= 0)
        hx, hy = ox + mn - 3, oy
        for p in ((hx - 2, hy - 3), (hx - 3, hy - 1), (hx + 1, hy - 3)):  # motion marks by the hand
            a.px(p[0], p[1], "needs")
        # the loud bubble with a "!"
        qx, qy = ox + bw - 5, 0
        a.rect(qx, qy, 9, 11, "ink")
        a.rect(qx + 1, qy + 1, 7, 9, "paper")
        a.rect(qx + 2, qy + 2, 5, 7, "needs")
        a.rows(BANG, qx + 3, qy + 2, {"#": "needs_ink"})
        a.rect(qx + 2, qy + 11, 2, 1, "ink")
        a.px(qx + 2, qy + 12, "ink")
    return a


def slug(name):
    return name.lower().replace(" ", "-")


# ------------------------------------------------------------------ build
def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--creatures", default=os.path.join(REPO, "shell", "plugins", "borderline.panel", "Creatures.js"))
    ap.add_argument("--out", default=SKIN)
    args = ap.parse_args()
    out = args.out
    pieces, slots = {}, {}

    def put(key, art, rel, **more):
        art.save(os.path.join(out, rel))
        slots[rel] = art.used()
        e = {"file": rel, "size": [art.img.width, art.img.height]}
        e.update(more)
        e["slots"] = slots[rel]
        if key:
            pieces[key] = e
        return e

    wp, perches = wallpaper()
    put("wallpaper", wp, "wallpaper.png", anchor=[0, 0], perches=perches, floor_top=FLOOR_TOP)
    put("frame", frame(), "frame.png", nine_slice=[8, 8, 8, 8],
        title_board={"rect": [2, 2, 17, 6], "text_slot": "paper",
                     "note": "rect is x, y, w, h; it stretches with the top band"})
    put("frame_needs", frame(True), "frame-needs.png", nine_slice=[8, 8, 8, 8],
        title_board={"rect": [2, 2, 17, 6], "text_slot": "paper"})
    for t in ("morning", "day", "evening", "night"):
        put("window_" + t, window(t), "window-%s.png" % t, anchor=[0, 0], place_at=list(WINDOW_AT), time=t)
    put("wall_tile", wall_tile(), "wall-tile.png", anchor=[0, 0],
        note="wall and skirting; lay at x = 0, 20, 40 ... to widen the wallpaper")
    put("floor_tile", floor_tile(), "floor-tile.png", anchor=[0, 0],
        note="lay at x = 0, 100, 200 ... and y = floor_top, +18 ...; it matches the wallpaper's floor")
    files, cslots = {}, {}
    for name, rows in load_creatures(args.creatures).items():
        if name not in BODY:
            raise SystemExit("no body colour for " + name)
        s = slug(name)
        files[s] = {}
        for st in STATES:
            rel = "creatures/%s-%s.png" % (s, st)
            art = creature(name, rows, st)
            art.save(os.path.join(out, rel))
            files[s][st] = rel
            cslots[rel] = art.used()
    manifest = {
        "format": "eggentic-art/1",
        "skin": "cozy",
        "scale": "integer, nearest",
        "palette": [{"slot": n, "hex": h} for n, h in PALETTE],
        "pieces": pieces,
        "creatures": {
            "cell": list(CELL_SIZE), "anchor": list(ANCHOR), "states": STATES,
            "body_slot": {slug(n): b for n, b in BODY.items()},
            "files": files,
            "slots": cslots,
        },
    }
    with open(os.path.join(out, "manifest.json"), "w", encoding="utf-8") as f:
        json.dump(manifest, f, indent=2)
        f.write("\n")
    print("wrote %d PNG files" % (len(slots) + len(cslots)))


if __name__ == "__main__":
    main()
