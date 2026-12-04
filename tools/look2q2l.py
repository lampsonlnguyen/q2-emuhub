#!/usr/bin/env python3
"""Pack a Q2 ASCII Lab look (q2-ascii-look.json, or a v2 bake, which carries the same) into look.q2l.

    python3 look2q2l.py q2-ascii-look.json look.q2l

look.q2l, little-endian:
  'Q2L1'
  u16 cols, rows, cellW, cellH, x, y
  u8  glyphs (ramp + 4 edge characters), shade (0 normals, 1 lit, 2 materials, 3 depth), sample (0 centre, 1 average), ss
  u8  invert, edges, setColor, greyscale, fill, spin, 0, 0
  u8  colour r, g, b, bg r, g, b, 0, 0
  f32 exposure, contrast, gamma, edgeThr, speed, tilt, bob, fov, zoom, offY, lightAz, lightEl, ambient, light
  glyphs * cellW*cellH u8 masks
  u8  backdrop on, r, g, b   (inside the model, characters are drawn over this, then onto the background)
"""
import json, struct, sys

def rgb(h):
    h = h.lstrip('#')
    return [int(h[i:i + 2], 16) for i in (0, 2, 4)]

def main(argv):
    if len(argv) < 2:
        sys.exit(__doc__)
    j = json.load(open(argv[0], encoding='utf-8'))
    if 'glyphs' not in j or 'settings' not in j:
        sys.exit('needs a look exported from Q2 ASCII Lab (Export look for the Q2)')
    S, g, gl = j['settings'], j['grid'], j['glyphs']
    shade = {'normal': 0, 'lit': 1, 'original': 2, 'depth': 3}[S['shade']]
    out = b'Q2L1' + struct.pack('<6H', g['cols'], g['rows'], g['cellW'], g['cellH'], g['x'], g['y'])
    out += bytes([len(gl['masks']), shade, 0 if S['sample'] == 'center' else 1, int(S['ss'])])
    out += bytes([int(bool(S[k])) for k in ('invert', 'edges', 'setColor', 'greyscale', 'fill', 'spin')] + [0, 0])
    out += bytes(rgb(S['color']) + rgb(S['bg']) + [0, 0])
    out += struct.pack('<14f', *[float(S.get(k, d)) for k, d in (
        ('exposure', 1), ('contrast', 1), ('gamma', 1), ('edgeThr', .3), ('speed', 40), ('tilt', 15), ('bob', 0),
        ('fov', 0), ('zoom', 1), ('offY', 0), ('lightAz', 35), ('lightEl', 40), ('ambient', .35), ('light', 1))])
    for m in gl['masks']:
        assert len(m) == g['cellW'] * g['cellH']
        out += bytes(m)
    out += bytes([int(bool(S.get('useBackdrop'))), *rgb(S.get('backdrop', '#000000'))])
    open(argv[1], 'wb').write(out)
    print(f'{argv[1]}: {g["cols"]}x{g["rows"]} cells, {len(gl["masks"]) - 4} ramp characters, {len(out)} bytes')

if __name__ == '__main__':
    main(sys.argv[1:])
