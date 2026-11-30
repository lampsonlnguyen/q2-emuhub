"""assets/font/*.bin: printable ASCII from Liberation Sans Bold (SIL OFL 1.1), the face Q2 Pod's
game menus use (q2-fidget's tools/font.py), an alpha byte a pixel. Each file: the row count, then
95 advances, then each glyph's rows of its advance. Run when a size changes; the build needs no Python."""
import pathlib
from PIL import Image, ImageDraw, ImageFont

HERE = pathlib.Path(__file__).parent
for px in (20, 14):
    font = ImageFont.truetype(str(HERE / 'LiberationSans-Bold.ttf'), px)
    ascent, descent = font.getmetrics()
    h = ascent + descent
    adv, data = bytearray(), bytearray()
    for c in map(chr, range(32, 127)):
        w = max(1, round(font.getlength(c)))
        im = Image.new('L', (w, h))
        ImageDraw.Draw(im).text((0, 0), c, font=font, fill=255)
        adv.append(w)
        data.extend(im.tobytes())
    (HERE.parent / 'assets' / 'font' / f'{px}.bin').write_bytes(bytes([h]) + adv + data)
