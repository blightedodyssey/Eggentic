"""Draws a contact sheet of the cozy room skin from its PNG files and manifest.

This is only a picture to look at; the skin itself is the PNG files and
manifest.json. It puts the pieces together the simple way: the room, a window,
a panel stretched from its nine slices and creatures standing on the perches.

    python3 tools/contact_sheet.py OUT.png
"""
import json
import os
import sys

from PIL import Image, ImageDraw, ImageFont

SKIN = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
COCOA, CREAM, PAPER = (0x33, 0x24, 0x1F), (0xFF, 0xF4, 0xE4), (0xF7, 0xE5, 0xCE)


def load(rel):
    return Image.open(os.path.join(SKIN, rel)).convert("RGBA")


def up(img, k):
    return img.resize((img.width * k, img.height * k), Image.NEAREST)


def nine(img, ns, w, h):
    """Stretch a nine-slice image to w x h (edges and centre are flat, so stretch = tile)."""
    L, T, R, B = ns["left"], ns["top"], ns["right"], ns["bottom"]
    sw, sh = img.size
    out = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    xs = [(0, L, 0, L), (L, sw - R, L, w - R), (sw - R, sw, w - R, w)]
    ys = [(0, T, 0, T), (T, sh - B, T, h - B), (sh - B, sh, h - B, h)]
    for sx0, sx1, dx0, dx1 in xs:
        for sy0, sy1, dy0, dy1 in ys:
            part = img.crop((sx0, sy0, sx1, sy1)).resize((dx1 - dx0, dy1 - dy0), Image.NEAREST)
            out.alpha_composite(part, (dx0, dy0))
    return out


def main(out_path):
    m = json.load(open(os.path.join(SKIN, "manifest.json")))
    by = {s["id"]: s for s in m["sprites"]}
    font = ImageFont.truetype(FONT, 22)
    small = ImageFont.truetype(FONT, 18)
    sheet = Image.new("RGBA", (1920, 1480), PAPER + (255,))
    d = ImageDraw.Draw(sheet)

    # 1. the room put together, at 2x
    room = load("room/background.png")
    win = by["window.evening"]
    room.alpha_composite(load(win["file"]), (win["place_at"]["x"], win["place_at"]["y"]))
    pf = by["panel.frame"]
    room.alpha_composite(nine(load(pf["file"]), pf["nine_slice"], 128, 180), (337, 24))
    lf = by["panel.frame-loud"]
    room.alpha_composite(nine(load(lf["file"]), lf["nine_slice"], 150, 90), (14, 30))

    def stand(cid, perch_xy):
        s = by[cid]
        room.alpha_composite(load(s["file"]), (perch_xy[0] - s["anchor"]["x"], perch_xy[1] - s["anchor"]["y"]))

    p = by["room.background"]["perches"]
    stand("creatures.gloop.asleep", (p["cushion"]["x"], p["cushion"]["y"]))
    stand("creatures.frogram.working", (p["rug_left"]["x"], p["rug_left"]["y"]))
    stand("creatures.squidlet.waiting", (p["rug_right"]["x"], p["rug_right"]["y"]))
    stand("creatures.bytebat.stuck", (p["shelf"]["x"], p["shelf"]["y"]))
    stand("creatures.dragling.done", (p["window_sill"]["x"], p["window_sill"]["y"]))
    sheet.alpha_composite(up(room, 2), (20, 50))
    d.text((20, 14), "cozy-room put together (2x); placement here is only for show", font=small, fill=COCOA)

    # 2. the four windows and the two panel frames, at 2x
    x0, y0 = 1000, 50
    d.text((x0, 14), "windows (2x)", font=small, fill=COCOA)
    for i, t in enumerate(("morning", "day", "evening", "night")):
        img = up(load("window/%s.png" % t), 2)
        bx, by_ = x0 + (i % 2) * 200, y0 + (i // 2) * 186
        sheet.alpha_composite(img, (bx, by_))
        d.text((bx + 50, by_ + 150), t, font=small, fill=COCOA)
    d.text((x0 + 420, 14), "panel frame, plain and loud (4x)", font=small, fill=COCOA)
    for i, rel in enumerate(("panel/frame.png", "panel/frame-loud.png")):
        sheet.alpha_composite(up(load(rel), 4), (x0 + 420 + i * 180, y0))
    d.text((x0 + 420, 230), "stretched:", font=small, fill=COCOA)
    sheet.alpha_composite(up(nine(load(pf["file"]), pf["nine_slice"], 100, 60), 2), (x0 + 420, 260))
    sheet.alpha_composite(up(nine(load(lf["file"]), lf["nine_slice"], 100, 60), 2), (x0 + 640, 260))

    # 3. every creature in every state, at 2x on the wall colour
    states = ["working", "waiting", "done", "stuck", "asleep"]
    names = []
    for s in m["sprites"]:
        if s["kind"] == "creature" and s["creature"] not in names:
            names.append(s["creature"])
    top = 620
    for g in range(2):
        gx = 20 + g * 950
        for j, st in enumerate(states):
            d.text((gx + 160 + j * 150 + 10, top), st, font=font, fill=COCOA)
        for r, name in enumerate(names[g * 6:(g + 1) * 6]):
            ry = top + 36 + r * 136
            d.text((gx, ry + 50), name, font=font, fill=COCOA)
            for j, st in enumerate(states):
                cell = (gx + 160 + j * 150, ry)
                d.rectangle([cell[0], cell[1], cell[0] + 139, cell[1] + 129], fill=(0xF2, 0xDC, 0xC2))
                s = by["creatures.%s.%s" % (name.lower().replace(" ", "-"), st)]
                sheet.alpha_composite(up(load(s["file"]), 2), (cell[0] + 6, cell[1] + 5))
    sheet.convert("RGB").save(out_path)
    print("wrote", out_path)


if __name__ == "__main__":
    main(sys.argv[1])
