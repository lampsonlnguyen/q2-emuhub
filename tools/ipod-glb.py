#!/usr/bin/env python3
"""Build the click-wheel player model (a GLB) for the iPod Games console in Emu-Hub's row, then convert it.

    python3 tools/ipod-glb.py ipod.glb [--textures]
    python3 tools/glb2q2m.py ipod.glb card/.emuhub/assets/12-ipod.q2m --brighten 1.3 \\
        --label "iPod Games" --font Poppins-Medium.ttf --label-px 35
    python3 tools/ipod-glb.py --raise-label card/.emuhub/assets/12-ipod.q2m
        (capitals on rows 3-27, like the Neo Geo Pocket's, clear of the "Experimental" line under it)

An original pocket player, not a copy of any Apple product: a midnight-blue slab with softly squared
corners, a screen with a small brick-and-ball game on it, and a pale notched wheel with a coral centre (the owner's
pick, 2026-12-23). No logos, wordmarks or button
legends are drawn. The mesh and GLB writing are neogeopocket-glb.py's; only the size and the paintings differ.

Needs numpy and Pillow.
"""
import importlib.util, math, os, struct, sys
from PIL import Image, ImageDraw, ImageFilter

spec = importlib.util.spec_from_file_location('slab', os.path.join(os.path.dirname(os.path.abspath(__file__)), 'neogeopocket-glb.py'))
slab = importlib.util.module_from_spec(spec)
spec.loader.exec_module(slab)

W, H = 420, 640
SHELL, RIM, SIDE = (52, 78, 122), (34, 52, 86), (150, 160, 176)
WHEEL, NOTCH, HUB, HUB_HI = (226, 228, 224), (120, 128, 140), (232, 104, 78), (250, 160, 136)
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
        d.line((cx + c * 108, cy + s * 108, cx + c * 127, cy + s * 127), fill=NOTCH, width=9 if a % 90 == 0 else 5)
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
corners = slab.rounded_rect
slab.rounded_rect = lambda: corners(0.11)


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
