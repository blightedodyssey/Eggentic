"""Grill: a backyard barbecue at dusk. The meat thermometer shows how cooked
the plan is (how many holes are left)."""
import math
from PIL import ImageDraw
from common import Skin, Costume, put_rows, text3, outline, badge, shade

PALETTE = [
    ("clear", "#000000"), ("ink", "#2a1a14"), ("paper", "#fbf1dc"), ("panel", "#f7ead0"),
    ("panel_edge", "#3a2a2a"), ("muted", "#9c8a7a"), ("needs", "#ffc400"), ("needs_ink", "#2a1a14"),
    ("done", "#5fae4f"), ("stuck", "#8a8580"), ("asleep", "#9a88c2"),
    ("night1", "#241a33"), ("night2", "#33244a"), ("night3", "#4a2f57"), ("night4", "#6a3a58"),
    ("star", "#f4e9c8"), ("bulb", "#f0a45a"), ("wire", "#1a1420"),
    ("fence", "#7a4f34"), ("fence_dark", "#523322"), ("fence_lite", "#8f5f3f"),
    ("grass", "#2f5a2a"), ("grass_dark", "#23451f"), ("grass_lite", "#3f7334"),
    ("metal", "#2b2b30"), ("metal_lite", "#4b4b52"), ("leg", "#6b6b72"), ("steel", "#b9b9bf"),
    ("ember", "#e2542b"), ("ember_hot", "#f39a3a"), ("cloth", "#c8352c"), ("hat_shade", "#d9cbb3"),
    ("handle", "#8a5333"),
]

TONES = ["#f0b48a", "#e0a774", "#f2a66b", "#e8c08e", "#c98a58", "#eea08f",
         "#d99a6c", "#b77c55", "#f09a7c", "#e8b896", "#d98a5a", "#ecd2a6"]
NAMES = ["bytebat", "kernel-kit", "debuggle", "squidlet", "gloop", "hoot-loop", "daemon",
         "frogram", "bitbot", "forkfox", "rubber-duck", "dragling"]
BODIES = {n: (t, shade(t, 1.55)) for n, t in zip(NAMES, TONES)}


class GrillCostume(Costume):
    hat_rows = [
        "..pp.pp.pp..",
        ".pppppppppp.",
        ".pppppppppp.",
        "..pPpPpPpP..",
        "..SSSSSSSS..",
    ]
    hat_colours = {"p": "paper", "P": "hat_shade", "S": "hat_shade"}
    hat_sleep_drop = 1

    def prop(self, img, state, b):
        sk = self.skin
        if state == "working":    # spatula, blade up
            put_rows(img, b["x0"] + b["w"], b["y0"] - 2, ["..###", "..#.#", "..###", "..#..", ".h...", "h...."],
                     {"#": sk.c("steel"), "h": sk.c("handle")})
        if state == "stuck":      # smoke from something burnt
            put_rows(img, 0, 8, ["..##.", ".####", "####.", ".##..", "...##", "..###"], {"#": sk.c("stuck")})

    def marks(self, img, state, b):
        sk = self.skin
        if state == "waiting":   # yellow block in a thick ink frame: loud on cream, grass and sky
            badge(img, sk, 13, 0, "!", "needs", "ink", "needs_ink", size=11)
            ImageDraw.Draw(img).rectangle([14, 1, 22, 9], outline=sk.c("ink"))
            ImageDraw.Draw(img).rectangle([15, 2, 21, 8], fill=sk.c("needs"))
            text3(img, 17, 3, "!", sk.c("needs_ink"))
        elif state == "done":
            layer = sk.new(24, 24)
            put_rows(layer, 16, 2, ["#######", "#####.#", "####.##", "#.#.###", "##.####", "#######"],
                     {"#": sk.c("done"), ".": sk.c("paper")})
            outline(layer, sk.c("ink"))
            img.alpha_composite(layer)
        elif state == "stuck":
            badge(img, sk, 14, 1, "X", "stuck", "ink", "paper", size=9)
        elif state == "asleep":
            text3(img, 15, 6, "z", sk.c("asleep"))
            text3(img, 19, 1, "z", sk.c("asleep"))


def band(d, sk, y0, y1, a, b):
    d.rectangle([0, y0, 639, y1 - 1], fill=sk.c(a))
    for y in (y1 - 2, y1 - 1):
        for x in range(0, 640, 2):
            d.point((x + y % 2, y), fill=sk.c(b))


def wallpaper(sk):
    img = sk.new(640, 360, "night1")
    d = ImageDraw.Draw(img)
    band(d, sk, 0, 80, "night1", "night2")
    band(d, sk, 80, 150, "night2", "night3")
    band(d, sk, 150, 200, "night3", "night4")
    d.rectangle([0, 200, 639, 236], fill=sk.c("night4"))
    for i in range(70):                     # stars, fixed spots
        x, y = (i * 97) % 640, (i * 53) % 170
        d.point((x, y), fill=sk.c("star"))
        if i % 9 == 0:
            d.point((x + 1, y), fill=sk.c("star"))
    d.ellipse([86, 24, 116, 54], fill=sk.c("star"))       # crescent moon
    d.ellipse([96, 20, 126, 50], fill=sk.c("night1"))
    # string lights in two droops
    for (xa, xb, sag) in ((0, 330, 34), (330, 640, 30)):
        pts = []
        for x in range(xa, xb + 1):
            t = (x - xa) / (xb - xa)
            pts.append((x, int(46 + sag * 4 * t * (1 - t))))
        d.line(pts, fill=sk.c("wire"))
        for k in range(1, 12):
            x, y = pts[int(k * (len(pts) - 1) / 12)]
            d.rectangle([x - 1, y + 1, x + 1, y + 4], fill=sk.c("bulb"))
            d.point((x, y + 1), fill=sk.c("wire"))
    # fence
    d.rectangle([0, 214, 639, 292], fill=sk.c("fence"))
    for x in range(0, 640, 22):
        d.rectangle([x, 214, x + 1, 292], fill=sk.c("fence_dark"))
        d.polygon([(x + 2, 214), (x + 11, 206), (x + 20, 214)], fill=sk.c("fence"))
        d.rectangle([x + 4, 216, x + 5, 290], fill=sk.c("fence_lite"))
    for y in (232, 270):
        d.rectangle([0, y, 639, y + 5], fill=sk.c("fence_dark"))
        d.rectangle([0, y, 639, y], fill=sk.c("fence_lite"))
    # grass
    d.rectangle([0, 292, 639, 359], fill=sk.c("grass"))
    d.rectangle([0, 292, 639, 293], fill=sk.c("grass_dark"))
    for i in range(160):
        x, y = (i * 37) % 640, 298 + (i * 29) % 60
        col = "grass_lite" if i % 3 else "grass_dark"
        d.rectangle([x, y, x, y + 2], fill=sk.c(col))
        d.point((x + 1, y + 1), fill=sk.c(col))
    layer = sk.new(640, 360)
    kettle(sk, ImageDraw.Draw(layer), 470, 236)
    outline(layer, sk.c("ink"))
    img.alpha_composite(layer)
    return img


def kettle(sk, d, cx, top):
    d.rectangle([cx - 4, top - 10, cx + 4, top - 8], fill=sk.c("leg"))       # lid handle
    d.rectangle([cx - 1, top - 8, cx + 1, top], fill=sk.c("leg"))
    d.pieslice([cx - 44, top, cx + 44, top + 70], 180, 360, fill=sk.c("metal"))        # lid
    d.pieslice([cx - 40, top + 4, cx + 30, top + 66], 200, 250, fill=sk.c("metal_lite"))
    d.rectangle([cx - 46, top + 33, cx + 46, top + 36], fill=sk.c("ember"))          # glow at the seam
    for x in range(cx - 44, cx + 44, 6):
        d.rectangle([x, top + 33, x + 2, top + 33], fill=sk.c("ember_hot"))
    d.pieslice([cx - 44, top + 6, cx + 44, top + 70], 0, 180, fill=sk.c("metal"))    # bowl
    for (lx, rx) in ((cx - 30, cx - 44), (cx + 30, cx + 44)):
        d.line([(lx, top + 64), (rx, top + 112)], fill=sk.c("leg"), width=3)
    d.line([(cx, top + 70), (cx, top + 112)], fill=sk.c("leg"), width=3)
    d.rectangle([cx - 32, top + 96, cx + 32, top + 97], fill=sk.c("leg"))


def frame(sk, needs=False):
    img = sk.new(24, 24, "needs" if needs else "panel")
    d = ImageDraw.Draw(img)
    d.rectangle([0, 0, 23, 23], fill=sk.c("ink"))
    d.rectangle([1, 8, 22, 22], fill=sk.c("needs" if needs else "panel_edge"))
    d.rectangle([2 + needs, 8, 21 - needs, 21 - needs], fill=sk.c("ink"))
    d.rectangle([3 + needs, 8, 20 - needs, 20 - needs], fill=sk.c("needs" if needs else "panel"))
    a, b = ("needs", "ink") if needs else ("cloth", "paper")
    for y in range(1, 7):                   # picnic-cloth band on top
        for x in range(1, 23):
            d.point((x, y), fill=sk.c(a if ((x - 1) // 2 + (y - 1) // 2) % 2 == 0 else b))
    return img


STEPS = ["raw", "rare", "medium", "well", "done"]


def thermometer(sk, step):
    img = sk.new(48, 48)
    cx, cy = 24, 22
    segs = [(180, 225, "ember"), (225, 270, "ember_hot"), (270, 315, "bulb"), (315, 360, "done")]
    for y in range(48):
        for x in range(48):
            r = math.hypot(x - cx, y - cy)
            a = math.degrees(math.atan2(y - cy, x - cx)) % 360
            if r <= 20.5:
                col = "paper"
                if 14.5 < r <= 19 and 180 <= a < 360:
                    col = next(c for (lo, hi, c) in segs if lo <= a < hi)
                if r > 19:
                    col = "metal_lite"
                img.putpixel((x, y), sk.c(col))
    d = ImageDraw.Draw(img)
    for k in range(5):                      # tick marks between steps
        a = math.radians(180 + k * 45)
        d.point((round(cx + 13 * math.cos(a)), round(cy + 13 * math.sin(a))), fill=sk.c("muted"))
    i = STEPS.index(step)
    a = math.radians(196 + i * 37)
    d.line([(cx, cy), (round(cx + 15 * math.cos(a)), round(cy + 15 * math.sin(a)))], fill=sk.c("ink"), width=2)
    d.rectangle([cx - 1, cy - 1, cx + 1, cy + 1], fill=sk.c("ink"))
    d.rectangle([cx - 1, 43, cx + 1, 47], fill=sk.c("steel"))     # probe stem
    outline(img, sk.c("ink"))
    return img


def build(root):
    sk = Skin("grill", root, PALETTE)
    GrillCostume(sk, BODIES).build_all()
    sk.piece("wallpaper", wallpaper(sk), "wallpaper.png", anchor=[0, 0])
    sk.piece("frame", frame(sk), "frame.png", nine_slice=[8, 8, 8, 8])
    sk.piece("frame_needs", frame(sk, True), "frame-needs.png", nine_slice=[8, 8, 8, 8])
    for st in STEPS:
        sk.piece("thermometer_" + st, thermometer(sk, st), "thermometer-%s.png" % st, anchor=[24, 47],
                 note="meat thermometer; raw = most holes left, done = no holes left")
    sk.tile_box = (300, 320, 324, 344)
    sk.check()
    sk.manifest({"signature": "thermometer", "thermometer_steps": STEPS})
    return sk
