#!/usr/bin/env python3
"""Build the click-wheel player model (a GLB) for the iPod Games console in Emu-Hub's row, then convert it.

    python3 tools/ipod-glb.py ipod.glb [--textures]
    python3 tools/glb2q2m.py ipod.glb card/.emuhub/assets/12-ipod.q2m --brighten 1.3 \\
        --label "iPod Games" --font Poppins-Medium.ttf --label-px 35
    python3 tools/ipod-glb.py --raise-label card/.emuhub/assets/12-ipod.q2m
        (capitals on rows 3-27, like the Neo Geo Pocket's, clear of the "Experimental" line under it)

An original pocket player, not a copy of any Apple product: a teal body, squared at the top and
rounded right round the wheel at the bottom, a screen with a small brick-and-ball game on it, and a dark notched
wheel with a yellow centre. No logos, wordmarks or button
legends are drawn. The mesh and GLB writing are neogeopocket-glb.py's; only the size and the paintings differ.

Needs numpy and Pillow.
"""
import importlib.util, math, os, struct, sys
from PIL import Image, ImageDraw, ImageFilter

spec = importlib.util.spec_from_file_location('slab', os.path.join(os.path.dirname(os.path.abspath(__file__)), 'neogeopocket-glb.py'))
slab = importlib.util.module_from_spec(spec)
spec.loader.exec_module(slab)

W, H = 420, 640
SHELL, RIM, SIDE = (64, 176, 168), (34, 112, 110), (240, 226, 190)
WHEEL, NOTCH, HUB, HUB_HI = (38, 46, 58), (240, 226, 190), (250, 196, 60), (255, 232, 160)
GLASS, SKY = (16, 20, 30), (28, 44, 70)


def shaded(im, outline):
    edge = Image.new('L', (W, H), 0)
    ImageDraw.Draw(edge).polygon([(x * W, y * H) for x, y in outline], fill=255)
    rim = edge.filter(ImageFilter.MinFilter(15)).filter(ImageFilter.GaussianBlur(5))
    return Image.composite(im, Image.new('RGB', im.size, RIM), rim)


def front(outline):
    im = Image.new('RGB', (W, H), SHELL)
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((34, 38, W - 34, 288), 24, fill=GLASS)
    d.rounded_rectangle((52, 56, W - 52, 270), 8, fill=SKY)
    colours = [(236, 110, 84), (242, 184, 80), (108, 196, 160)]
    for row in range(3):                                   # an original brick-and-ball game
        for col in range(6):
            if (row, col) in ((2, 2), (2, 3), (1, 3)): continue
            x, y = 64 + col * 50, 72 + row * 28
            d.rectangle((x, y, x + 41, y + 19), fill=colours[row])
    d.ellipse((222, 176, 242, 196), fill=(250, 250, 244))
    d.rounded_rectangle((170, 240, 256, 254), 6, fill=(226, 232, 240))
    cx, cy, r = W / 2, 456, 138
    d.ellipse((cx - r - 7, cy - r - 7, cx + r + 7, cy + r + 7), fill=RIM)
    d.ellipse((cx - r, cy - r, cx + r, cy + r), fill=WHEEL)
    for a in range(0, 360, 30):                            # notches round the wheel
        c, s = math.cos(math.radians(a)), math.sin(math.radians(a))
        d.line((cx + c * 108, cy + s * 108, cx + c * 127, cy + s * 127), fill=NOTCH, width=13 if a % 90 == 0 else 8)
    d.ellipse((cx - 59, cy - 59, cx + 59, cy + 59), fill=RIM)
    d.ellipse((cx - 52, cy - 52, cx + 52, cy + 52), fill=HUB)
    d.ellipse((cx - 30, cy - 34, cx + 2, cy - 12), fill=HUB_HI)
    return shaded(im, outline)


def back(outline):
    im = Image.new('RGB', (W, H), SHELL)
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((60, 70, W - 60, H - 70), 34, outline=RIM, width=9)
    for i in range(5):
        d.rounded_rectangle((130, 440 + i * 24, W - 130, 450 + i * 24), 5, fill=RIM)
    d.ellipse((W / 2 - 40, 160, W / 2 + 40, 240), fill=HUB)
    return shaded(im, outline).transpose(Image.FLIP_LEFT_RIGHT)


slab.FACE_W, slab.FACE_H, slab.DEPTH = 66.0, 100.0, 15.0
slab.TEX_W, slab.TEX_H, slab.SIDE = W, H, SIDE
slab.front_texture, slab.back_texture = front, back


def outline_points(top=0.08, bottom=0.31, n=12):
    """The body going round clockwise, 0..1: small corners at the top, large ones at the bottom."""
    k = slab.FACE_H / slab.FACE_W
    pts = []
    for right, low, a0, r in ((1, 0, -90, top), (1, 1, 0, bottom), (0, 1, 90, bottom), (0, 0, 180, top)):
        cx, cy = (1 - r * k if right else r * k), (1 - r if low else r)
        for i in range(n + 1):
            t = math.radians(a0 + 90 * i / n)
            pts.append((cx + r * k * math.cos(t), cy + r * math.sin(t)))
    return pts


slab.rounded_rect = outline_points


def raise_label(path, first=3):
    """Moves the name's ink up so it starts at row `first`, keeping the label's size."""
    b = open(path, 'rb').read()
    i = b.rindex(b'LBL1') + 8
    w, h = struct.unpack('<HH', b[i - 4:i])
    ink = b[i:]
    top = next(y for y in range(h) if any(ink[y * w:(y + 1) * w]))
    if top > first:
        open(path, 'wb').write(b[:i] + ink[(top - first) * w:] + bytes((top - first) * w))


if __name__ == '__main__':
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    if sys.argv[1] == '--raise-label':
        raise_label(sys.argv[2])
    else:
        slab.build(sys.argv[1])
