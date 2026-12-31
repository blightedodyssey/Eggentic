"""Detective: a noir office at night. Greys only; red is kept for "needs you"
(and for the red string, which leads to the case that needs you)."""
from PIL import ImageDraw
from common import Skin, Costume, put_rows, text3, outline, badge, nine

PALETTE = [
    ("clear", "#000000"), ("ink", "#0e0e0f"), ("paper", "#ecebe4"), ("panel", "#141415"),
    ("panel_edge", "#c9c9c4"), ("muted", "#5a5a5e"), ("needs", "#d6262b"), ("needs_ink", "#fff4f0"),
    ("done", "#8a8a8f"), ("stuck", "#6d6d72"), ("asleep", "#8a8a8e"),
    ("deep", "#161617"), ("stripe", "#1b1b1d"), ("dark", "#202022"), ("mid", "#2e2e31"),
    ("mid2", "#48484c"), ("light", "#8a8a8f"), ("pale", "#c9c9c4"), ("glass", "#232326"),
    ("lens", "#a9aeb0"), ("hat", "#56565b"), ("hat_band", "#1f1f21"), ("string", "#d6262b"),
    ("board", "#3a3a3e"), ("board_dot", "#333337"),
]

TONES = [("#f4f3ee", "#8a8a8f"), ("#dcdbd4", "#5f5f63"), ("#e8e7e0", "#a3a3a6"), ("#cfcec8", "#6d6d72"),
         ("#f0efe8", "#5f5f63"), ("#d6d5ce", "#8a8a8f"), ("#e4e3dc", "#6d6d72"), ("#c8c7c0", "#a3a3a6"),
         ("#ecebe4", "#6d6d72"), ("#dfded7", "#a3a3a6"), ("#f7f6f1", "#5f5f63"), ("#d2d1ca", "#8a8a8f")]
NAMES = ["bytebat", "kernel-kit", "debuggle", "squidlet", "gloop", "hoot-loop", "daemon",
         "frogram", "bitbot", "forkfox", "rubber-duck", "dragling"]
BODIES = {n: TONES[i % len(TONES)] for i, n in enumerate(NAMES)}


class DetectiveCostume(Costume):
    hat_rows = [
        "....hhhhhh....",
        "...hBBBBBBh...",
        "..hhhhhhhhhh..",
        "hhhhhhhhhhhhhh",
    ]
    hat_colours = {"h": "hat", "B": "hat_band"}

    def prop(self, img, state, b):
        sk = self.skin
        if state == "working":    # magnifying glass
            x, y = b["x0"] + b["w"] + 1, b["y0"] + 1
            put_rows(img, x, y, [".ooo.", "o,,,o", "o,,,o", "o,,,o", ".ooo.", "....h", ".....h"],
                     {"o": sk.c("pale"), ",": sk.c("lens"), "h": sk.c("mid2")})
        if state == "stuck":      # a cold cup of coffee left at the feet
            put_rows(img, 0, 18, ["####.", "#..##", "#..#.", "####.", "####."],
                     {"#": sk.c("pale"), ".": sk.c("mid")})

    def marks(self, img, state, b):
        sk = self.skin
        if state == "waiting":
            badge(img, sk, 14, 0, "?", "needs", "ink", "needs_ink", size=10)
        elif state == "done":     # case closed: a white tag with a tick
            layer = sk.new(24, 24)
            put_rows(layer, 16, 2, ["#######", "#####.#", "####.##", "#.#.###", "##.####", "#######"],
                     {"#": sk.c("done"), ".": sk.c("ink")})
            outline(layer, sk.c("ink"))
            img.alpha_composite(layer)
        elif state == "stuck":
            badge(img, sk, 14, 1, "X", "stuck", "ink", "paper", size=9)
        elif state == "asleep":
            text3(img, 15, 6, "z", sk.c("asleep"))
            text3(img, 19, 1, "z", sk.c("asleep"))


def wallpaper(sk):
    img = sk.new(640, 360, "deep")
    d = ImageDraw.Draw(img)
    for k in range(-360, 640, 10):          # rain-streaked diagonal stripes
        d.line([(k, 360), (k + 360, 0)], fill=sk.c("stripe"), width=3)
    wx0, wy0, wx1, wy1 = 372, 26, 612, 206  # window, city outside, blinds half down
    d.rectangle([wx0 - 6, wy0 - 6, wx1 + 6, wy1 + 6], fill=sk.c("mid2"))
    d.rectangle([wx0, wy0, wx1, wy1], fill=sk.c("glass"))
    d.ellipse([560, 104, 580, 124], fill=sk.c("pale"))
    d.ellipse([566, 102, 586, 122], fill=sk.c("glass"))
    for (x, w, h) in ((372, 30, 50), (404, 22, 74), (428, 40, 44), (470, 26, 82), (498, 34, 60),
                      (534, 20, 70), (556, 30, 40), (588, 24, 64)):
        d.rectangle([x, wy1 - h, x + w, wy1], fill=sk.c("mid"))
        for yy in range(wy1 - h + 6, wy1 - 4, 9):
            for xx in range(x + 4, x + w - 3, 7):
                if (xx * 7 + yy * 3) % 5 == 0:
                    d.rectangle([xx, yy, xx + 1, yy + 2], fill=sk.c("light"))
    for y in range(wy0, wy0 + 72, 6):       # blinds
        d.rectangle([wx0, y, wx1, y + 3], fill=sk.c("mid2"))
        d.rectangle([wx0, y + 3, wx1, y + 3], fill=sk.c("dark"))
    d.rectangle([wx0 + 118, wy0, wx0 + 122, wy1], fill=sk.c("mid2"))
    d.rectangle([wx0, wy0 + 118, wx1, wy0 + 121], fill=sk.c("mid2"))
    for i in range(6):                      # blind light on the floor
        y = 300 + i * 10
        d.polygon([(260 + i * 34, y), (370 + i * 34, y), (378 + i * 34, y + 4), (268 + i * 34, y + 4)], fill=sk.c("mid"))
    d.rectangle([0, 290, 639, 295], fill=sk.c("dark"))
    for x in range(0, 640, 46):
        d.rectangle([x, 296, x, 359], fill=sk.c("dark"))
    # desk
    d.rectangle([24, 254, 316, 262], fill=sk.c("mid2"))
    d.rectangle([24, 254, 316, 254], fill=sk.c("light"))
    d.rectangle([30, 262, 120, 330], fill=sk.c("mid"))
    for y in (276, 300):
        d.rectangle([38, y, 112, y + 18], fill=sk.c("dark"))
        d.rectangle([70, y + 8, 80, y + 9], fill=sk.c("light"))
    d.rectangle([300, 262, 308, 330], fill=sk.c("mid"))
    # lamp, typewriter, files, mug
    d.rectangle([250, 250, 280, 253], fill=sk.c("mid2"))
    d.rectangle([263, 214, 266, 250], fill=sk.c("mid2"))
    d.polygon([(244, 214), (286, 214), (276, 202), (254, 202)], fill=sk.c("light"))
    d.rectangle([248, 215, 282, 216], fill=sk.c("pale"))
    d.rectangle([130, 232, 196, 253], fill=sk.c("dark"))
    d.rectangle([126, 244, 200, 253], fill=sk.c("mid"))
    for x in range(134, 194, 6):
        d.rectangle([x, 236, x + 3, 239], fill=sk.c("mid2"))
    d.rectangle([140, 220, 186, 231], fill=sk.c("pale"))
    d.rectangle([60, 244, 100, 253], fill=sk.c("pale"))
    d.rectangle([62, 240, 98, 243], fill=sk.c("light"))
    d.rectangle([212, 242, 222, 253], fill=sk.c("pale"))
    d.rectangle([223, 245, 225, 250], fill=sk.c("pale"))
    # coat rack with a fedora and a trench coat
    d.rectangle([340, 150, 343, 290], fill=sk.c("mid2"))
    d.rectangle([330, 288, 353, 291], fill=sk.c("mid2"))
    d.rectangle([328, 146, 356, 149], fill=sk.c("hat"))
    d.rectangle([334, 138, 350, 145], fill=sk.c("hat"))
    d.rectangle([334, 143, 350, 144], fill=sk.c("hat_band"))
    d.rectangle([332, 152, 351, 210], fill=sk.c("mid"))
    d.rectangle([341, 152, 342, 210], fill=sk.c("dark"))
    return img


def frame(sk, needs=False):
    n = 1 if needs else 0
    img = sk.new(24, 24, "panel")
    d = ImageDraw.Draw(img)
    d.rectangle([0, 0, 23, 23], fill=sk.c("ink"))
    d.rectangle([1, 1, 22, 22], fill=sk.c("needs" if needs else "panel_edge"))
    d.rectangle([2 + n, 2 + n, 21 - n, 21 - n], fill=sk.c("ink"))
    d.rectangle([3 + n, 3 + n, 20 - n, 20 - n], fill=sk.c("needs" if needs else "panel"))
    if not needs:
        d.rectangle([3, 3, 20, 6], fill=sk.c("dark"))
        d.rectangle([3, 7, 20, 7], fill=sk.c("mid2"))
    return img


def board(sk):
    img = sk.new(24, 24, "board")
    d = ImageDraw.Draw(img)
    d.rectangle([0, 0, 23, 23], fill=sk.c("ink"))
    d.rectangle([1, 1, 22, 22], fill=sk.c("mid2"))
    d.rectangle([4, 4, 19, 19], fill=sk.c("ink"))
    d.rectangle([5, 5, 18, 18], fill=sk.c("board"))
    for y in range(8, 16):
        for x in range(8, 16):
            if (x * 3 + y * 5) % 7 == 0:
                d.point((x, y), fill=sk.c("board_dot"))
    return img


def note(sk):
    img = sk.new(16, 16)
    d = ImageDraw.Draw(img)
    d.rectangle([1, 1, 15, 15], fill=sk.c("mid"))      # hard drop shadow
    d.rectangle([0, 0, 14, 14], fill=sk.c("paper"))
    return img


def pin(sk, red=False):
    img = sk.new(5, 5)
    put_rows(img, 0, 0, [".###.", "##o##", "#####", ".###.", "..i.."],
             {"#": sk.c("needs" if red else "light"), "o": sk.c("needs_ink" if red else "pale"), "i": sk.c("ink")})
    return img


def board_sample(sk, bd, nt, pn, pr):
    img = nine(bd, 220, 130, 8, 8, 8, 8)
    d = ImageDraw.Draw(img)
    notes = [(14, 14, 54, 30), (14, 66, 50, 34), (160, 12, 48, 28), (160, 56, 48, 26), (164, 94, 44, 24)]
    cause = (84, 40, 58, 46)
    for (x, y, w, h) in notes:
        d.line([(x + w // 2, y + 2), (cause[0] + cause[2] // 2, cause[1] + 2)], fill=sk.c("string"))
    for (x, y, w, h) in notes:
        img.alpha_composite(nine(nt, w, h, 3, 3, 4, 4), (x, y))
        for k in range(3):
            d.rectangle([x + 4, y + 7 + k * 6, x + w - 8 - (k * 7) % 12, y + 8 + k * 6], fill=sk.c("mid2"))
        img.alpha_composite(pn, (x + w // 2 - 2, y))
    x, y, w, h = cause
    d.rectangle([x - 2, y - 2, x + w + 1, y + h + 1], fill=sk.c("needs"))
    img.alpha_composite(nine(nt, w, h, 3, 3, 4, 4), (x, y))
    d.rectangle([x + 4, y + 6, x + w - 6, y + 20], fill=sk.c("ink"))
    text3(img, x + 7, y + 10, "LINE", sk.c("needs"))
    d.rectangle([x + 4, y + 26, x + w - 14, y + 27], fill=sk.c("mid2"))
    d.rectangle([x + 4, y + 32, x + w - 20, y + 33], fill=sk.c("mid2"))
    img.alpha_composite(pr, (x + w // 2 - 2, y))
    return img


def build(root):
    sk = Skin("detective", root, PALETTE)
    DetectiveCostume(sk, BODIES).build_all()
    sk.piece("wallpaper", wallpaper(sk), "wallpaper.png", anchor=[0, 0])
    sk.piece("frame", frame(sk), "frame.png", nine_slice=[8, 8, 8, 8])
    sk.piece("frame_needs", frame(sk, True), "frame-needs.png", nine_slice=[8, 8, 8, 8])
    bd, nt, pn, pr = board(sk), note(sk), pin(sk), pin(sk, True)
    sk.piece("board", bd, "board.png", nine_slice=[8, 8, 8, 8], note="evidence board")
    sk.piece("note", nt, "note.png", nine_slice=[3, 3, 4, 4], note="clue card; hard shadow in the right and bottom slices")
    sk.piece("pin", pn, "pin.png", anchor=[2, 4])
    sk.piece("pin_needs", pr, "pin-needs.png", anchor=[2, 4], note="only on the card that needs you")
    sk.piece("board_sample", board_sample(sk, bd, nt, pn, pr), "board-sample.png", anchor=[0, 0],
             note="example only: red string from each clue to the proven cause")
    sk.tile_box = (440, 300, 464, 324)
    sk.check()
    sk.manifest({"signature": "board", "string": {"slot": "string", "width": 1,
                 "note": "1 px straight line from a clue's pin to the cause's pin"}})
    return sk
