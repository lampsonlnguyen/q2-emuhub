#!/usr/bin/env python3
"""Build the Super NES console model (a GLB) for Emu-Hub's row, then convert it with glb2q2m.py.

    python3 tools/snes-glb.py snes.glb
    python3 tools/glb2q2m.py snes.glb card/.emuhub/assets/10-snes.q2m --brighten 1.1
    python3 tools/relabel.py card/.emuhub/assets/10-snes.q2m "Super NES" --font "Ronaldo Regular.ttf"

There was no model to convert, so this one is built here from blocks after the owner's reference (a low-poly
turntable of the North American Super NES): the pale lavender shell, a deck stepped back from the front, the
raised band down the middle that runs to the front face, the cartridge slot housing at the back with its
opening, the grey channel and eject button between the magenta POWER and RESET sliders, the controller ports
and power light in front and the vents and ports at the back. The controller in the reference is left out, as
the other consoles stand alone. No logos, wordmarks or lettering are drawn.

The shipped 10-snes.q2m's label is Poppins Medium, its capitals set on the rows of the Ronaldo labels (top row 3,
baseline row 27), as Ronaldo wasn't to hand; relabel with Ronaldo to match the others exactly.

Needs numpy.
"""
import json, struct, sys
import numpy as np

BODY = (224, 220, 242)         # the shell: a pale lavender grey, as in the reference
BODY_TOP = (234, 231, 248)
BODY_DARK = (196, 192, 220)    # the slot housing's trim and the deck's bevels
GROOVE = (150, 146, 178)
CHANNEL = (150, 150, 164)      # the grey channel between the sliders
BLACK = (40, 38, 52)
MAGENTA = (226, 36, 214)       # POWER and RESET
LED = (230, 40, 40)

# Blocks: (x0, x1, y0, y1, z0, z1, colour); x across (mm, centred), y up from the floor, z front (+) to back (-).
BLOCKS = [
    (-100, 100, 0, 38, -120, 120, BODY),                   # the base
    (-96, 96, 38, 46, -116, 62, BODY_TOP),                 # the deck, stepped back from the front
    (-26, 26, 38, 56, -116, 121, BODY_TOP),                # the raised band down the middle, to the front
    (-72, 72, 46, 60, -112, -40, BODY_TOP),                # the cartridge slot housing at the back
    (-58, 58, 60, 61, -96, -84, BLACK),                    # the slot's opening
    (-62, 62, 60, 60.6, -72, -68, BODY_DARK),              # and the lines on its lid
    (-62, 62, 60, 60.6, -60, -56, BODY_DARK),
    (-14, 14, 56, 56.8, -40, 50, CHANNEL),                 # the grey channel, the eject button's way
    (-12, 12, 56.8, 60, -38, -22, CHANNEL),                # the eject button
    (-64, -30, 46, 52, 2, 22, MAGENTA),                    # POWER slider
    (30, 64, 46, 52, 2, 22, MAGENTA),                      # RESET slider
    (-68, -26, 46, 46.6, -4, 28, GROOVE),                  # their tracks
    (26, 68, 46, 46.6, -4, 28, GROOVE),
    (-60, -44, 14, 24, 120, 121.4, BLACK),                 # the controller ports, in the front
    (44, 60, 14, 24, 120, 121.4, BLACK),
    (-74, -71, 30, 32, 120, 121.4, LED),                   # the power light
    (-100.5, 100.5, 36, 38, -120.5, 120.5, BODY_DARK),     # the seam under the deck
    (-40, 40, 10, 16, -121.4, -120, BLACK),                # the ports at the back
]
# the vents along the back
for x in range(-84, 85, 12):
    BLOCKS.append((x - 1.5, x + 1.5, 20, 30, -121, -120, GROOVE))
# the bevels along the band's top edges
for x in (-26, 23):
    BLOCKS.append((x, x + 3, 56, 56.6, -116, 121, BODY_DARK))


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
