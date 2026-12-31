"""Checks art/cozy against the eggentic-art/1 format and the skin's look rules.

    python3 tools/check.py

Prints what it measured and exits 1 if any check fails.
"""
import json
import os
import sys

from PIL import Image

SKIN = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
STATES = ["working", "waiting", "done", "stuck", "asleep"]
NAMES = ["bytebat", "kernel-kit", "debuggle", "squidlet", "gloop", "hoot-loop", "daemon", "frogram",
         "bitbot", "forkfox", "rubber-duck", "dragling", "patch"]
SHARED = ["clear", "ink", "paper", "panel", "panel_edge", "muted", "needs", "needs_ink", "done", "stuck", "asleep"]


def rgba(h):
    h = h.lstrip("#")
    a = int(h[6:8], 16) if len(h) == 8 else 255
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4)) + (a,)


def main():
    m = json.load(open(os.path.join(SKIN, "manifest.json"), encoding="utf-8"))
    fails = []

    def need(ok, what):
        if not ok:
            fails.append(what)

    need(m.get("format") == "eggentic-art/1", "format is not eggentic-art/1")
    need(m.get("skin") == "cozy", "skin is not cozy")
    slots = [p["slot"] for p in m["palette"]]
    need(len(slots) == len(set(slots)), "palette slot names repeat")
    hexes = [p["hex"].lower() for p in m["palette"]]
    need(len(hexes) == len(set(hexes)), "two palette slots share a colour, so a pixel cannot name its slot")
    for s in SHARED:
        need(s in slots, "palette lacks shared slot " + s)
    colours = {rgba(p["hex"]) for p in m["palette"] if p["slot"] != "clear"}
    needs_rgb = rgba(next(p["hex"] for p in m["palette"] if p["slot"] == "needs"))

    files = {}
    for key, p in m["pieces"].items():
        files[p["file"]] = ("piece", key, p)
    C = m["creatures"]
    need(C["cell"] == [24, 24] and C["anchor"] == [12, 23], "creature cell or anchor differs from the format")
    need(C["states"] == STATES, "creature states differ from the format")
    need(sorted(C["files"]) == sorted(NAMES), "creature names differ from the format")
    for n in NAMES:
        for st in STATES:
            rel = C["files"].get(n, {}).get(st)
            need(rel == "creatures/%s-%s.png" % (n, st), "creature file name for %s %s" % (n, st))
            if rel:
                files[rel] = ("creature", (n, st), None)

    loud = {st: [] for st in STATES}
    for rel, (kind, key, p) in files.items():
        path = os.path.join(SKIN, rel)
        if not os.path.exists(path):
            need(False, rel + " is missing")
            continue
        im = Image.open(path)
        need(im.mode == "RGBA", rel + " is not RGBA")
        im = im.convert("RGBA")
        px = list(im.getdata()) if not hasattr(im, "get_flattened_data") else list(im.get_flattened_data())
        stray = {c for c in px if c[3] != 0 and c not in colours}
        need(not stray, "%s has %d colours outside the palette" % (rel, len(stray)))
        need(all(c[3] in (0, 255) for c in px), rel + " has part-clear pixels")
        n_loud = sum(1 for c in px if c == needs_rgb)
        if kind == "piece":
            need(list(im.size) == p["size"], "%s is %s, manifest says %s" % (rel, im.size, p["size"]))
            if "anchor" in p:
                ax, ay = p["anchor"]
                need(0 <= ax < im.width and 0 <= ay < im.height, rel + " anchor outside")
            if key != "frame_needs":
                need(n_loud == 0, "needs colour used in %s" % rel)
            if "nine_slice" in p:
                need(p["nine_slice"] == [8, 8, 8, 8] and im.size == (24, 24), rel + " is not a 24x24 8-8-8-8 nine slice")
                # every edge band must be the same all along, and the middle must tile
                g = lambda x, y: im.getpixel((x, y))
                for y in range(24):
                    need(len({g(x, y) for x in range(8, 16)}) == 1, "%s: top/middle/bottom band row %d varies" % (rel, y))
                for x in range(24):
                    need(len({g(x, y) for y in range(8, 16)}) == 1, "%s: left/middle/right band column %d varies" % (rel, x))
        else:
            need(im.size == (24, 24), rel + " is not 24x24")
            n, st = key
            loud[st].append(n_loud)
            w, h = im.size
            edge = [im.getpixel((x, 0))[3] for x in range(w)] + [im.getpixel((0, y))[3] for y in range(h)] + \
                   [im.getpixel((w - 1, y))[3] for y in range(h)]
            need(not any(edge[w:]), rel + " touches the left or right edge")
            feet = [x for x in range(w) if im.getpixel((x, 23))[3]]
            need(bool(feet) and min(feet) <= 12 <= max(feet), rel + ": nothing stands on the anchor row at x 12")

    on_disk = set()
    for root, dirs, fs in os.walk(SKIN):
        for f in fs:
            if f.endswith(".png"):
                on_disk.add(os.path.relpath(os.path.join(root, f), SKIN).replace(os.sep, "/"))
    on_disk.discard("contact-sheet.png")
    need(on_disk == set(files), "PNG files not in the manifest: %s, missing: %s"
         % (sorted(on_disk - set(files)), sorted(set(files) - on_disk)))

    print("pieces: %d, creature files: %d (%d creatures x %d states)"
          % (len(m["pieces"]), sum(len(v) for v in C["files"].values()), len(C["files"]), len(STATES)))
    print("wallpaper size: %s" % m["pieces"]["wallpaper"]["size"])
    for st in STATES:
        print("needs-colour pixels in %-8s min %3d max %3d" % (st, min(loud[st]), max(loud[st])))
    need(min(loud["waiting"]) > 0, "a waiting creature has no needs colour")
    for st in STATES:
        if st != "waiting":
            need(max(loud[st]) == 0, "needs colour used in " + st)
    for f in fails:
        print("FAIL:", f)
    print("ALL CHECKS PASSED" if not fails else "%d FAILED" % len(fails))
    return 1 if fails else 0


if __name__ == "__main__":
    sys.exit(main())
