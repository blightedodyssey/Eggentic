"""Draws art/cozy/contact-sheet.png from the skin's PNG files and manifest.

A picture for people only; code reads the PNG files and manifest.json. It puts
the pieces together the simple way: the wallpaper, a window, panel frames
stretched from their nine slices and creatures standing on the perches.

    python3 tools/contact_sheet.py [OUT.png]
"""
import json
import os
import sys

from PIL import Image, ImageDraw, ImageFont

SKIN = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
SHOWN = {"squidlet": "inky"}  # the name people see, where it is not the id
INK, PAPER, WALL = (0x33, 0x24, 0x1F), (0xF7, 0xE5, 0xCE), (0xF2, 0xDC, 0xC2)


def load(rel):
    return Image.open(os.path.join(SKIN, rel)).convert("RGBA")


def up(img, k):
    return img.resize((img.width * k, img.height * k), Image.NEAREST)


def nine(img, ns, w, h):
    """Nine-slice: corners as drawn, edge bands and middle tiled."""
    L, T, R, B = ns
    sw, sh = img.size
    out = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cols = [(0, L, 0, L), (L, sw - R, L, w - R), (sw - R, sw, w - R, w)]
    rows = [(0, T, 0, T), (T, sh - B, T, h - B), (sh - B, sh, h - B, h)]
    for sx0, sx1, dx0, dx1 in cols:
        for sy0, sy1, dy0, dy1 in rows:
            part = img.crop((sx0, sy0, sx1, sy1))
            for y in range(dy0, dy1, sy1 - sy0):
                for x in range(dx0, dx1, sx1 - sx0):
                    piece = part.crop((0, 0, min(sx1 - sx0, dx1 - x), min(sy1 - sy0, dy1 - y)))
                    out.alpha_composite(piece, (x, y))
    return out


def main(out_path):
    m = json.load(open(os.path.join(SKIN, "manifest.json"), encoding="utf-8"))
    P, C = m["pieces"], m["creatures"]
    try:
        font, small = ImageFont.truetype(FONT, 22), ImageFont.truetype(FONT, 18)
    except OSError:
        font = small = ImageFont.load_default()
    sheet = Image.new("RGBA", (1960, 1836), PAPER + (255,))
    d = ImageDraw.Draw(sheet)

    room = load(P["wallpaper"]["file"])
    w = P["window_evening"]
    room.alpha_composite(load(w["file"]), tuple(w["place_at"]))
    room.alpha_composite(nine(load(P["frame"]["file"]), P["frame"]["nine_slice"], 168, 230), (452, 24))
    room.alpha_composite(nine(load(P["frame_needs"]["file"]), P["frame_needs"]["nine_slice"], 160, 64), (24, 40))
    ax, ay = C["anchor"]
    perch = P["wallpaper"]["perches"]
    spots = []
    for cname, state, where in [("gloop", "asleep", "cushion"), ("frogram", "working", "rug_left"),
                                ("squidlet", "waiting", "rug_right"), ("bytebat", "stuck", "shelf"),
                                ("dragling", "done", "window_sill")]:
        px, py = perch[where]["at"]
        spots.append((up(load(C["files"][cname][state]), 4), (2 * px - 4 * ax, 2 * py - 4 * ay)))
    room = up(room, 2)
    for img, xy in spots:  # creatures at twice the wallpaper's scale
        room.alpha_composite(img, xy)
    sheet.alpha_composite(room, (20, 50))
    d.text((20, 14), "cozy put together (wallpaper 2x, creatures 4x); where things sit is only for show",
           font=small, fill=INK)

    x0 = 1320
    d.text((x0, 14), "windows (2x)", font=small, fill=INK)
    for i, t in enumerate(("morning", "day", "evening", "night")):
        bx, by = x0 + (i % 2) * 300, 50 + (i // 2) * 220
        sheet.alpha_composite(up(load(P["window_" + t]["file"]), 2), (bx, by))
        d.text((bx + 80, by + 190), t, font=small, fill=INK)
    d.text((x0, 500), "frame, frame-needs (6x)", font=small, fill=INK)
    sheet.alpha_composite(up(load(P["frame"]["file"]), 6), (x0, 530))
    sheet.alpha_composite(up(load(P["frame_needs"]["file"]), 6), (x0 + 170, 530))
    sheet.alpha_composite(up(nine(load(P["frame"]["file"]), P["frame"]["nine_slice"], 60, 40), 3), (x0 + 340, 530))

    top = 780
    names = list(C["files"])
    per = (len(names) + 1) // 2  # two columns of rows
    for g in range(2):
        gx = 20 + g * 980
        for j, st in enumerate(C["states"]):
            d.text((gx + 170 + j * 156 + 14, top), st, font=font, fill=INK)
        for r, name in enumerate(names[g * per:(g + 1) * per]):
            ry = top + 36 + r * 146
            d.text((gx, ry + 56), SHOWN.get(name, name), font=font, fill=INK)
            for j, st in enumerate(C["states"]):
                cx = gx + 170 + j * 156
                d.rectangle([cx, ry, cx + 145, ry + 139], fill=WALL)
                sheet.alpha_composite(up(load(C["files"][name][st]), 5), (cx + 13, ry + 10))
    sheet.save(out_path)
    print("wrote", out_path)


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else os.path.join(SKIN, "contact-sheet.png"))
