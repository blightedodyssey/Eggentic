"""Writes art/showdown, art/detective and art/grill plus a contact sheet each.

    python3 scripts/art/build.py            # from the repo root
"""
import os
import sys
from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from common import CREATURES, STATES, slug, nine  # noqa: E402
import showdown  # noqa: E402
import detective  # noqa: E402
import grill  # noqa: E402

ROOT = os.path.join(os.path.dirname(os.path.dirname(HERE)), "art")
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"


def font(size):
    try:
        return ImageFont.truetype(FONT, size)
    except OSError:
        return ImageFont.load_default()


def up(img, k):
    return img.resize((img.width * k, img.height * k), Image.NEAREST)


def contact_sheet(sk, title):
    bg, fg, dim = (24, 22, 26), (236, 232, 222), (150, 145, 140)
    W = 1420
    sheet = Image.new("RGB", (W, 3200), bg)
    d = ImageDraw.Draw(sheet)
    d.text((30, 20), "%s  ·  eggentic-art/1  ·  all pieces at native size x scale shown" % title, font=font(22), fill=fg)
    y = 60
    wp = Image.open(os.path.join(sk.dir, "wallpaper.png"))
    d.text((30, y), "wallpaper.png  640x360  (shown x2)", font=font(15), fill=dim)
    sheet.paste(up(wp, 2), (30, y + 22))
    y += 22 + 720 + 24
    # pieces row
    x = 30
    d.text((x, y), "pieces (x4)", font=font(15), fill=dim)
    y += 22
    row_h = 0
    for key, p in sk.pieces.items():
        if key == "wallpaper":
            continue
        im = Image.open(os.path.join(sk.dir, p["file"]))
        if "nine_slice" in p:
            l, t, r, b = p["nine_slice"]
            im = nine(im, 64, 40, l, t, r, b)
            label = "%s  (9-slice to 64x40)" % p["file"]
        else:
            label = "%s  %dx%d" % (p["file"], im.width, im.height)
        k = 4 if im.width <= 80 else 2
        big = up(im, k)
        if x + big.width > W - 30:
            x = 30
            y += row_h + 30
            row_h = 0
        checker(sheet, x, y, big.width, big.height)
        sheet.paste(big, (x, y), big)
        d.text((x, y + big.height + 4), label, font=font(13), fill=dim)
        x += max(big.width, len(label) * 8) + 30
        row_h = max(row_h, big.height + 20)
    y += row_h + 36
    d.text((30, y), "creatures, 24x24 cell, anchor (12,23)  (shown x4)", font=font(15), fill=dim)
    y += 24
    cw = 104
    for i, st in enumerate(STATES):
        d.text((30, y + 22 + i * (96 + 16) + 40), st, font=font(15), fill=fg)
    for j, (name, _) in enumerate(CREATURES):
        cx = 130 + j * cw
        d.text((cx, y), name[:12], font=font(12), fill=dim)
        for i, st in enumerate(STATES):
            im = Image.open(os.path.join(sk.dir, "creatures", "%s-%s.png" % (slug(name), st)))
            big = up(im, 4)
            py = y + 22 + i * (96 + 16)
            tile = up(Image.open(os.path.join(sk.dir, "wallpaper.png")).crop(sk.tile_box), 4)
            sheet.paste(tile, (cx, py))
            sheet.paste(big, (cx, py), big)
    y += 22 + 5 * 112 + 20
    sheet = sheet.crop((0, 0, W, y))
    sheet.save(os.path.join(sk.dir, "contact-sheet.png"))


def checker(sheet, x, y, w, h):
    d = ImageDraw.Draw(sheet)
    for yy in range(y, y + h, 8):
        for xx in range(x, x + w, 8):
            c = (44, 42, 46) if ((xx - x) // 8 + (yy - y) // 8) % 2 else (36, 34, 38)
            d.rectangle([xx, yy, min(xx + 7, x + w - 1), min(yy + 7, y + h - 1)], fill=c)


def main():
    only = sys.argv[1:]
    for mod, title in ((showdown, "SHOWDOWN"), (detective, "DETECTIVE"), (grill, "GRILL")):
        if only and mod.__name__ not in only:
            continue
        sk = mod.build(ROOT)
        contact_sheet(sk, title)
        print("wrote", sk.dir)


if __name__ == "__main__":
    main()
