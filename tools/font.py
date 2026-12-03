"""assets/font/*.bin: the faces Q2 Pod writes with, at the sizes its bar, Cover Flow's captions, its
pop-ups and its messages have them, printable ASCII and the ellipsis. Arial's twin Liberation Sans stands for the system
face, Liberation Sans Bold (SIL OFL 1.1, both) is Modern's title and Q2 Pod Classic Light, its cut of
TeX Gyre Heros Bold (GUST-FONT-LICENSE.txt), is Classic's. Unhinted, as the Q2 draws them, an alpha
byte a pixel. Each file: the row count, then 96 advances, then each glyph's rows, 2 px wider than its
advance and drawn 1 px left of it. Run when a size changes; the build needs no Python."""
import pathlib
from PIL import Image, ImageDraw, ImageFont

HERE = pathlib.Path(__file__).parent
K = 8  # drawn this much larger, then averaged down
for name, ttf, px in (
    ('sans20', 'LiberationSans-Regular', 20.5),
    ('sans19', 'LiberationSans-Regular', 18.83),
    ('sans17', 'LiberationSans-Regular', 16.75),
    ('sans15', 'LiberationSans-Regular', 15.41),
    ('bold18', 'LiberationSans-Bold', 18),
    ('classic19', 'Q2PodClassicLight-Bold', 18.85),
    ('classic16', 'Q2PodClassicLight-Bold', 16.05),
    ('classic15', 'Q2PodClassicLight-Bold', 14.75),
):
    font = ImageFont.truetype(str(HERE / f'{ttf}.ttf'), px * K, layout_engine=ImageFont.Layout.BASIC)
    h = round(px * 1.2)
    base = round(px * 0.95)  # the baseline's row
    adv, data = bytearray(), bytearray()
    for c in [*map(chr, range(32, 127)), '…']:
        w = max(1, round(font.getlength(c) / K))
        im = Image.new('L', ((w + 2) * K, h * K), 0)
        ImageDraw.Draw(im).text((K, base * K), c, font=font, fill=255, anchor='ls')
        adv.append(w)
        data.extend(im.resize((w + 2, h), Image.BOX).tobytes())
    (HERE.parent / 'assets' / 'font' / f'{name}.bin').write_bytes(bytes([h]) + adv + data)
