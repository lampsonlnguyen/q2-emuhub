#!/usr/bin/env python3
"""Changes the name drawn under a console without converting its model again: replaces a .q2m's label
(the 'LBL1' block glb2q2m.py writes last) with a new one, drawn the same way.

    python3 tools/relabel.py model.q2m "Game Boy" --font Ronaldo.ttf [--label-px 28] [OUT.q2m]"""
import struct, sys
from PIL import Image, ImageDraw, ImageFont

a = sys.argv[1:]
def opt(name, default=None):
    if name in a:
        i = a.index(name); v = a[i + 1]; del a[i:i + 2]; return v
    return default
font, px = opt('--font'), int(opt('--label-px', 28))
if len(a) < 2 or not font:
    sys.exit(__doc__)
src, label = a[0], a[1]
out = a[2] if len(a) > 2 else src
d = open(src, 'rb').read()
i = d.rfind(b'LBL1')
if i >= 0:
    w, h = struct.unpack('<HH', d[i + 4:i + 8])
    if i + 8 + w * h == len(d):
        d = d[:i]
f = ImageFont.truetype(font, px)
asc, desc = f.getmetrics()
x0, _, x1, _ = f.getbbox(label)
im = Image.new('L', (x1 - x0 + 2, asc + desc), 0)
ImageDraw.Draw(im).text((1 - x0, 0), label, font=f, fill=255)
if im.width > 375:
    sys.exit(f'label is {im.width} px wide, wider than the screen: use a smaller --label-px')
open(out, 'wb').write(d + b'LBL1' + struct.pack('<HH', im.width, im.height) + im.tobytes())
print(f'{out}: label "{label}", {im.width}x{im.height}')
