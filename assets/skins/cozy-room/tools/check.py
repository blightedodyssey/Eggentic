"""Checks the cozy room skin's files against its manifest and its look rules.

    python3 tools/check.py

Prints one line per check and exits 1 if any fails.
"""
import json
import os
import sys

from PIL import Image

SKIN = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
STATES = ["working", "waiting", "done", "stuck", "asleep"]


def main():
    m = json.load(open(os.path.join(SKIN, "manifest.json"), encoding="utf-8"))
    pal = m["palette"]
    want = []
    for e in pal:
        h = e["hex"].lstrip("#")
        want += [int(h[i:i + 2], 16) for i in (0, 2, 4)]
    names = {e["index"]: e["slot"] for e in pal}
    fails = []
    loud_px = {s: [] for s in STATES}
    sizes = {}
    listed = set()
    for s in m["sprites"]:
        f = os.path.join(SKIN, s["file"])
        listed.add(s["file"])
        im = Image.open(f)
        if im.mode != "P":
            fails.append("%s is %s, not indexed" % (s["file"], im.mode))
            continue
        if im.getpalette()[:len(want)] != want:
            fails.append("%s palette differs from the manifest" % s["file"])
        if list(im.size) != s["size"]:
            fails.append("%s is %s, manifest says %s" % (s["file"], im.size, s["size"]))
        if im.info.get("transparency") != 0:
            fails.append("%s: index 0 is not see-through" % s["file"])
        used = {i for _, i in im.getcolors(256)}
        bad = [i for i in used if i not in names]
        if bad:
            fails.append("%s uses indexes outside the palette: %s" % (s["file"], bad))
        slots = sorted(names[i] for i in used if i != 0)
        if slots != sorted(s["slots"]):
            fails.append("%s slots %s, manifest says %s" % (s["file"], slots, s["slots"]))
        ax, ay = s["anchor"]["x"], s["anchor"]["y"]
        if not (0 <= ax <= im.width and 0 <= ay <= im.height):
            fails.append("%s anchor outside the image" % s["file"])
        if s["kind"] == "creature":
            sizes.setdefault("creature", set()).add(tuple(s["size"]))
            n = sum(c for c, i in im.getcolors(256) if names.get(i) in ("loud", "loud_light"))
            loud_px[s["state"]].append(n)
        if s["kind"] == "window":
            sizes.setdefault("window", set()).add(tuple(s["size"]))
    on_disk = set()
    for root, _, files in os.walk(SKIN):
        for fn in files:
            if fn.endswith(".png"):
                on_disk.add(os.path.relpath(os.path.join(root, fn), SKIN).replace(os.sep, "/"))
    if on_disk != listed:
        fails.append("PNG files not in the manifest: %s; listed but missing: %s"
                     % (sorted(on_disk - listed), sorted(listed - on_disk)))
    creatures = {s["creature"] for s in m["sprites"] if s["kind"] == "creature"}
    for c in sorted(creatures):
        have = {s["state"] for s in m["sprites"] if s.get("creature") == c}
        if have != set(STATES):
            fails.append("%s has states %s" % (c, sorted(have)))
    for k, v in sizes.items():
        if len(v) != 1:
            fails.append("%s sprites are not all one size: %s" % (k, sorted(v)))
    print("files: %d listed, %d on disk" % (len(listed), len(on_disk)))
    print("creatures: %d, states each: %d" % (len(creatures), len(STATES)))
    print("creature sprite size: %s, window size: %s" % (sorted(sizes.get("creature", [])), sorted(sizes.get("window", []))))
    for st in STATES:
        v = loud_px[st]
        print("loud orange pixels in %-8s min %3d max %3d" % (st, min(v), max(v)))
    if min(loud_px["waiting"]) == 0:
        fails.append("a waiting sprite has no loud orange")
    for st in STATES:
        if st != "waiting" and max(loud_px[st]) > 0:
            fails.append("loud orange used in %s, which must stay quieter than waiting" % st)
    for f in fails:
        print("FAIL:", f)
    print("ALL CHECKS PASSED" if not fails else "%d FAILED" % len(fails))
    return 1 if fails else 0


if __name__ == "__main__":
    sys.exit(main())
