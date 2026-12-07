#!/usr/bin/env python3
"""Build the Super NES console model (a GLB) for Emu-Hub's row, then convert it with glb2q2m.py.

    python3 tools/snes-glb.py snes.glb
    python3 tools/glb2q2m.py snes.glb card/.emuhub/assets/10-snes.q2m --brighten 1.2
    python3 tools/relabel.py card/.emuhub/assets/10-snes.q2m "Super NES" --font "Ronaldo Regular.ttf"

There was no model to convert, so this one is built here from blocks, after the North American Super NES
(1991; 200 x 242 x 72 mm): the light grey base with its two controller ports in front, the stepped upper body
with its grooved shoulders, the darker raised cartridge slot in the middle with its black opening and its
lavender eject button, and the lavender POWER and RESET sliders either side, the purple of its era. No logos,
wordmarks or lettering are drawn.

The shipped 10-snes.q2m's label is Poppins Medium, its capitals set on the rows of the Ronaldo labels (top row 3,
baseline row 27), as Ronaldo wasn't to hand; relabel with Ronaldo to match the others exactly.

Needs numpy.
"""
import json, struct, sys
import numpy as np

GREY = (196, 196, 202)         # the shell
GREY_TOP = (206, 206, 212)
GREY_DARK = (150, 150, 160)    # the slot housing and the grooves
GROOVE = (104, 104, 118)
BLACK = (34, 34, 40)
PURPLE = (108, 84, 190)       # the sliders and the eject button
LAVENDER = (150, 136, 214)
PORT = (84, 84, 94)

# Blocks: (x0, x1, y0, y1, z0, z1, colour); x across (mm, centred), y up from the floor, z front (+) to back (-).
W, D = 200.0, 242.0
BLOCKS = [
    (-100, 100, 0, 44, -121, 121, GREY),                   # the base
    (-100, 100, 44, 58, -121, 40, GREY_TOP),               # the upper body, stepped back from the front
    (-100, 100, 58, 66, -121, -10, GREY_TOP),              # and its higher rear deck
    (-58, 58, 66, 74, -96, 0, GREY_DARK),                  # the raised cartridge slot housing
    (-46, 46, 74, 75.5, -66, -50, BLACK),                  # the slot's opening
    (-18, 18, 58, 68, 6, 28, LAVENDER),                    # eject button, in front of the slot
    (-90, -60, 58.5, 64, 2, 28, PURPLE),                   # POWER slider (left)
    (60, 90, 58.5, 64, 2, 28, PURPLE),                     # RESET slider (right)
    (-94, -56, 58, 58.6, -2, 32, GROOVE),                   # their tracks
    (56, 94, 58, 58.6, -2, 32, GROOVE),
    (-40, -14, 6, 26, 120.5, 121.6, PORT),                 # the controller ports, in the front
    (14, 40, 6, 26, 120.5, 121.6, PORT),
    (-100.6, 100.6, 30, 32, -121.6, 121.6, GROOVE),        # the seam round the base
    (-60, 60, 40, 42, 121, 121.8, GROOVE),                 # the front's lip under the ports' cover
    (-30, 30, 0, 1, -121.6, -100, BLACK),                  # the expansion port's shadow at the back
]
# the grooves along the shoulders, either side of the slot
for x in (-95, -88, -81, -74, 74, 81, 88, 95):
    BLOCKS.append((x - 2, x + 2, 66, 66.8, -116, -18, GROOVE))
# the front's ribs, under the upper body's step
for y in (48, 52):
    BLOCKS.append((-100.4, 100.4, y, y + 1.4, 40, 40.6, GROOVE))


def box(x0, x1, y0, y1, z0, z1):
    """Six faces, each with its own normal (so edges stay crisp), wound outward."""
    P, N, I = [], [], []
    faces = [((1, 0, 0), [(x1, y0, z1), (x1, y0, z0), (x1, y1, z0), (x1, y1, z1)]),
             ((-1, 0, 0), [(x0, y0, z0), (x0, y0, z1), (x0, y1, z1), (x0, y1, z0)]),
             ((0, 1, 0), [(x0, y1, z1), (x1, y1, z1), (x1, y1, z0), (x0, y1, z0)]),
             ((0, -1, 0), [(x0, y0, z0), (x1, y0, z0), (x1, y0, z1), (x0, y0, z1)]),
             ((0, 0, 1), [(x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1)]),
             ((0, 0, -1), [(x1, y0, z0), (x0, y0, z0), (x0, y1, z0), (x1, y1, z0)])]
    for n, q in faces:
        k = len(P)
        P += q
        N += [n] * 4
        I += [k, k + 1, k + 2, k, k + 2, k + 3]
    return P, N, I


def build(path):
    colours = []
    groups = {}
    for b in BLOCKS:
        c = b[6]
        if c not in colours:
            colours.append(c)
        P, N, I = box(*b[:6])
        g = groups.setdefault(colours.index(c), ([], [], []))
        k = len(g[0])
        g[0].extend(P); g[1].extend(N); g[2].extend(i + k for i in I)
    blob, views, accessors, prims = bytearray(), [], [], []

    def add_acc(arr, comp, typ, target):
        arr = np.ascontiguousarray(arr)
        while len(blob) % 4:
            blob.append(0)
        views.append({'buffer': 0, 'byteOffset': len(blob), 'byteLength': arr.nbytes, 'target': target})
        blob.extend(arr.tobytes())
        acc = {'bufferView': len(views) - 1, 'componentType': comp, 'count': len(arr), 'type': typ}
        if typ == 'VEC3':
            acc['min'] = arr.min(0).tolist(); acc['max'] = arr.max(0).tolist()
        accessors.append(acc)
        return len(accessors) - 1

    for m, (P, N, I) in sorted(groups.items()):
        prims.append({'attributes': {'POSITION': add_acc(np.array(P, np.float32), 5126, 'VEC3', 34962),
                                     'NORMAL': add_acc(np.array(N, np.float32), 5126, 'VEC3', 34962)},
                      'indices': add_acc(np.array(I, np.uint32), 5125, 'SCALAR', 34963), 'material': m})
    mats = [{'name': 'c%d' % i, 'pbrMetallicRoughness': {'metallicFactor': 0.0, 'roughnessFactor': 0.6,
             'baseColorFactor': [(v / 255) ** 2.2 for v in c] + [1]}} for i, c in enumerate(colours)]
    js = {'asset': {'version': '2.0', 'generator': 'q2-emuhub tools/snes-glb.py'},
          'scene': 0, 'scenes': [{'nodes': [0]}], 'nodes': [{'mesh': 0, 'name': 'SuperNES'}],
          'meshes': [{'primitives': prims}], 'materials': mats,
          'accessors': accessors, 'bufferViews': views, 'buffers': [{'byteLength': len(blob)}]}
    j = json.dumps(js, separators=(',', ':')).encode()
    j += b' ' * (-len(j) % 4)
    while len(blob) % 4:
        blob.append(0)
    with open(path, 'wb') as f:
        f.write(struct.pack('<III', 0x46546C67, 2, 12 + 8 + len(j) + 8 + len(blob)))
        f.write(struct.pack('<I4s', len(j), b'JSON') + j)
        f.write(struct.pack('<I4s', len(blob), b'BIN\0') + bytes(blob))


if __name__ == '__main__':
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    build(sys.argv[1])
