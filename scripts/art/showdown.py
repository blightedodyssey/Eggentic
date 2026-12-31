"""Showdown: high noon in a western town. Sheriff's star with the score."""
import math
from PIL import ImageDraw
from common import (Skin, Costume, CREATURES, slug, put_rows, text3, outline, badge,
                    dither_band, DIGITS5)

PALETTE = [
    ("clear", "#000000"), ("ink", "#2a1610"), ("paper", "#f8e8c4"), ("panel", "#f3dcae"),
    ("panel_edge", "#6b3a26"), ("muted", "#a5785a"), ("needs", "#f26b1d"), ("needs_ink", "#fff3d6"),
    ("done", "#f2c14e"), ("stuck", "#8e8a80"), ("asleep", "#7d6a9e"),
    ("sky_hi", "#f8ecc9"), ("sky", "#f5d7a1"), ("sky_low", "#f0b678"), ("glow", "#e9935a"),
    ("sun", "#fff6d8"), ("mesa", "#c96b45"), ("mesa_dark", "#a04b31"), ("mesa_far", "#dc9466"),
    ("sand", "#e9c38c"), ("sand_dark", "#d8a96f"), ("sand_deep", "#c48f58"),
    ("wood", "#8a5333"), ("wood_dark", "#5c3220"), ("wood_lite", "#a8693f"),
    ("gold_dark", "#b8802a"), ("gold_lite", "#fbe08a"), ("cactus", "#4b9a3e"),
    ("cactus_dark", "#2f6c2b"), ("hat", "#6e3e24"), ("hat_dark", "#4a2716"), ("band", "#c8352c"),
    ("rope", "#d9b27a"), ("weed", "#a77c4a"),
]

BODIES = {
    "bytebat": ("#7a68b8", "#c9bdf0"), "kernel-kit": ("#ee9a86", "#fbd3c6"),
    "debuggle": ("#5fb8a2", "#c4ecdc"), "squidlet": ("#e591b4", "#f8cfe0"),
    "gloop": ("#9ccd5e", "#dbf0b5"), "hoot-loop": ("#c49a62", "#f1dcb6"),
    "daemon": ("#a58adf", "#ddd0f6"), "frogram": ("#6cc99b", "#cdf1dc"),
    "bitbot": ("#9fb4c8", "#e0e9f1"), "forkfox": ("#e98a4a", "#f9d2ad"),
    "rubber-duck": ("#f2cf4a", "#fbeeb0"), "dragling": ("#6fa6e6", "#cde1f8"),
}


class ShowdownCostume(Costume):
    hat_rows = [
        "....hhhhhh....",
        "...hhhhhhhh...",
        "...hrrrrrrh...",
        "hhhhhhhhhhhhhh",
        ".HHHHHHHHHHHH.",
    ]
    hat_colours = {"h": "hat", "H": "hat_dark", "r": "band"}

    def prop(self, img, state, b):
        sk = self.skin
        if state == "working":   # coiled lasso at the side
            x, y = b["x0"] + b["w"] + 1, b["y0"] + 2
            put_rows(img, x, y, [".###.", "#...#", "#.#.#", "#...#", ".###.", "#...."], {"#": sk.c("rope")})
        if state == "stuck":     # a tumbleweed caught at the feet
            weed = sk.c("weed")
            put_rows(img, 0, 18, [".###.", "#.#.#", "##.##", "#.#.#", ".###."], {"#": weed})

    def marks(self, img, state, b):
        sk = self.skin
        if state == "waiting":
            badge(img, sk, 14, 0, "!", "needs", "ink", "needs_ink", size=10)
        elif state == "done":    # a small sheriff's star
            star = ["...#...", "..###..", "#######", ".#####.", ".##.##.", "#.....#"]
            layer = sk.new(24, 24)
            put_rows(layer, 16, 2, star, {"#": sk.c("done")})
            outline(layer, sk.c("ink"))
            img.alpha_composite(layer)
        elif state == "stuck":
            badge(img, sk, 15, 1, "x", "stuck", "ink", "paper", size=8)
        elif state == "asleep":
            text3(img, 15, 6, "z", sk.c("asleep"))
            text3(img, 19, 1, "z", sk.c("asleep"))


def wallpaper(sk):
    img = sk.new(640, 360, "sky_hi")
    d = ImageDraw.Draw(img)
    dither_band(d, sk, 0, 70, "sky_hi", "sky")
    dither_band(d, sk, 70, 140, "sky", "sky_low")
    dither_band(d, sk, 140, 196, "sky_low", "glow")
    d.rectangle([0, 196, 639, 236], fill=sk.c("glow"))
    d.ellipse([452, 78, 524, 150], fill=sk.c("sun"))
    for y in range(96, 140, 8):        # hard stripes across the low sun
        d.rectangle([450, y, 526, y + 1], fill=sk.c("sky_low"))
    # far mesas
    d.polygon([(0, 214), (40, 214), (52, 196), (120, 196), (132, 214), (250, 214), (250, 236), (0, 236)], fill=sk.c("mesa_far"))
    d.polygon([(330, 236), (360, 204), (372, 192), (440, 192), (452, 204), (500, 204), (512, 216), (640, 216), (640, 236)], fill=sk.c("mesa_far"))
    # near mesas
    d.polygon([(150, 236), (176, 212), (186, 200), (262, 200), (272, 212), (300, 236)], fill=sk.c("mesa"))
    d.rectangle([186, 200, 262, 203], fill=sk.c("mesa_dark"))
    d.polygon([(520, 236), (540, 220), (600, 220), (620, 236)], fill=sk.c("mesa"))
    for x in range(196, 260, 14):
        d.rectangle([x, 206, x + 1, 236], fill=sk.c("mesa_dark"))
    # ground
    d.rectangle([0, 236, 639, 359], fill=sk.c("sand"))
    d.rectangle([0, 236, 639, 237], fill=sk.c("sand_dark"))
    for y, step in ((248, 37), (262, 29), (280, 23), (302, 19), (328, 17)):
        for x in range((y * 7) % step, 640, step * 2):
            d.rectangle([x, y, x + step // 2, y], fill=sk.c("sand_dark"))
    d.rectangle([0, 344, 639, 359], fill=sk.c("sand_dark"))
    for x in range(0, 640, 2):
        d.point((x + (1 if x % 4 else 0), 343), fill=sk.c("sand_deep"))
    # road, two hard ruts toward the middle
    d.rectangle([0, 300, 639, 300], fill=sk.c("sand_deep"))
    d.rectangle([0, 316, 639, 316], fill=sk.c("sand_deep"))
    saloon(sk, img, d)
    cactus(sk, d, 566, 196, 60)
    cactus(sk, d, 410, 262, 26)
    hitching_post(sk, d, 150, 296)
    return img


def saloon(sk, img, d):
    x0, x1, top = 8, 128, 168
    d.rectangle([x0, top + 22, x1, 300], fill=sk.c("wood"))
    for x in range(x0 + 6, x1, 8):
        d.rectangle([x, top + 22, x, 300], fill=sk.c("wood_dark"))
    d.rectangle([x0 - 4, top, x1 + 4, top + 24], fill=sk.c("wood_dark"))   # false front
    d.rectangle([x0, top + 3, x1, top + 21], fill=sk.c("wood_lite"))
    text3(img, x0 + 26, top + 7, "SALOON", sk.c("paper"), scale=2)
    d.rectangle([x0 - 6, top + 46, x1 + 6, top + 49], fill=sk.c("wood_dark"))    # porch roof
    for x in (x0 - 4, x1 + 2):
        d.rectangle([x, top + 49, x + 2, 300], fill=sk.c("wood_dark"))
    d.rectangle([52, 248, 82, 300], fill=sk.c("ink"))       # door
    d.rectangle([54, 256, 66, 276], fill=sk.c("wood_lite"))  # swing doors
    d.rectangle([68, 256, 80, 276], fill=sk.c("wood_lite"))
    d.rectangle([18, 236, 40, 256], fill=sk.c("ink"))       # windows
    d.rectangle([94, 236, 116, 256], fill=sk.c("ink"))
    d.rectangle([20, 238, 38, 254], fill=sk.c("sky_low"))
    d.rectangle([96, 238, 114, 254], fill=sk.c("sky_low"))
    d.rectangle([x0 - 6, 300, x1 + 6, 304], fill=sk.c("wood_dark"))           # boardwalk


def cactus(sk, d, x, y, h):
    w = max(4, h // 7)
    d.rectangle([x, y, x + w, y + h], fill=sk.c("cactus"))
    d.rectangle([x + w - 1, y, x + w, y + h], fill=sk.c("cactus_dark"))
    arm = h // 3
    d.rectangle([x - arm // 2 - w, y + h // 3, x - arm // 2, y + h // 3 + w - 1], fill=sk.c("cactus"))
    d.rectangle([x - arm // 2 - w, y + h // 3 - arm // 2, x - arm // 2 - 1, y + h // 3], fill=sk.c("cactus"))
    d.rectangle([x + w, y + h // 2, x + w + arm // 2 + w, y + h // 2 + w - 1], fill=sk.c("cactus"))
    d.rectangle([x + w + arm // 2 + 1, y + h // 2 - arm // 2, x + w + arm // 2 + w, y + h // 2], fill=sk.c("cactus_dark"))


def hitching_post(sk, d, x, y):
    d.rectangle([x, y - 18, x + 3, y], fill=sk.c("wood_dark"))
    d.rectangle([x + 36, y - 18, x + 39, y], fill=sk.c("wood_dark"))
    d.rectangle([x - 2, y - 18, x + 41, y - 15], fill=sk.c("wood"))


def frame(sk, needs=False):
    edge = "needs" if needs else "wood"
    img = sk.new(24, 24, "panel")
    d = ImageDraw.Draw(img)
    d.rectangle([0, 0, 23, 23], fill=sk.c("ink"))
    d.rectangle([1, 1, 22, 22], fill=sk.c(edge))
    d.rectangle([3, 7, 20, 20], fill=sk.c("ink"))
    d.rectangle([4, 8, 19, 19], fill=sk.c("needs_ink" if needs else "panel"))
    d.rectangle([1, 1, 22, 1], fill=sk.c("needs_ink" if needs else "wood_lite"))   # top light edge
    for (x, y) in ((2, 3), (21, 3), (2, 21), (21, 21)):                           # rivets
        d.point((x, y), fill=sk.c("done"))
    return img


def star(sk):
    img = sk.new(64, 64)
    d = ImageDraw.Draw(img)
    pts = []
    for i in range(10):
        r = 29 if i % 2 == 0 else 13
        a = math.radians(-90 + i * 36)
        pts.append((32 + r * math.cos(a), 33 + r * math.sin(a)))
    d.polygon(pts, fill=sk.c("done"))
    inner = [(32 + (p[0] - 32) * 0.72, 33 + (p[1] - 33) * 0.72) for p in pts]
    d.polygon(inner, fill=sk.c("gold_lite"))
    d.polygon([(32 + (p[0] - 32) * 0.5, 33 + (p[1] - 33) * 0.5) for p in pts], fill=sk.c("done"))
    for i in range(0, 10, 2):           # balls on the points
        x, y = pts[i]
        d.rectangle([round(x) - 2, round(y) - 2, round(x) + 2, round(y) + 2], fill=sk.c("done"))
    outline(img, sk.c("gold_dark"))
    outline(img, sk.c("ink"))
    # the score plate across the middle
    d.rectangle([12, 27, 51, 42], fill=sk.c("ink"))
    d.rectangle([13, 28, 50, 41], fill=sk.c("paper"))
    d.rectangle([13, 40, 50, 41], fill=sk.c("panel"))
    return img


def digits(sk):
    order = "0123456789|"
    img = sk.new(6 * len(order), 7)
    for k, ch in enumerate(order):
        put_rows(img, k * 6, 0, DIGITS5[ch], {"#": sk.c("ink")})
    return img


def star_sample(sk, star_img, dig, a="41", b="38"):
    img = star_img.copy()
    s = a + "|" + b
    w = len(s) * 6 - 1
    x = 32 - w // 2
    for ch in s:
        k = "0123456789|".index(ch)
        img.alpha_composite(dig.crop((k * 6, 0, k * 6 + 5, 7)), (x, 31))
        x += 6
    return img


def build(root):
    sk = Skin("showdown", root, PALETTE)
    ShowdownCostume(sk, BODIES).build_all()
    sk.piece("wallpaper", wallpaper(sk), "wallpaper.png", anchor=[0, 0])
    sk.piece("frame", frame(sk), "frame.png", nine_slice=[8, 8, 8, 8])
    sk.piece("frame_needs", frame(sk, True), "frame-needs.png", nine_slice=[8, 8, 8, 8])
    st, dg = star(sk), digits(sk)
    sk.piece("star", st, "star.png", anchor=[32, 33], score_box=[13, 28, 38, 13],
             note="sheriff's star; the shell writes the score in score_box with digits.png")
    sk.piece("digits", dg, "digits.png", glyph=[5, 7], pitch=6, order="0123456789|")
    sk.piece("star_sample", star_sample(sk, st, dg), "star-sample.png", anchor=[32, 33],
             note="example only: 41|38")
    sk.tile_box = (300, 250, 324, 274)
    sk.check()
    sk.manifest({"signature": "star"})
    return sk
