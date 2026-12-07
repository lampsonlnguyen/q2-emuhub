#!/usr/bin/env python3
"""Build the Super Famicom console model (a GLB) for Emu-Hub's row, then convert it with glb2q2m.py.

    python3 tools/snes-glb.py snes.glb
    python3 tools/glb2q2m.py snes.glb card/.emuhub/assets/10-snes.q2m --brighten 1.1
    python3 tools/relabel.py card/.emuhub/assets/10-snes.q2m "Super Famicom" --font "Ronaldo Regular.ttf"

There was no model to convert, so this one is built here from rounded blocks after the owner's reference (a
turntable of the Super Famicom, the shape the European Super Nintendo shares): the light grey body with soft
corners standing on a narrower base, the darker grey top panel with the slot's surround and opening, the POWER
and RESET sliders either side and the eject button between them, the power light, the dark port panel with the
two controller ports in front, and the vents along the base front and back. It stays the "snes" console, so
Pocket Boy plays it. No logos, wordmarks or lettering are drawn.

The shipped 10-snes.q2m's label is Poppins Medium, its capitals set on the rows of the Ronaldo labels (top row 3,
baseline row 27), as Ronaldo wasn't to hand; relabel with Ronaldo to match the others exactly.

Needs numpy.
"""
import json, struct, sys
import numpy as np

SHELL = (214, 214, 218)        # the Super Famicom's light grey
SKIRT = (168, 168, 174)        # the narrower base it stands on
TOP = (178, 178, 186)          # the darker grey top panel
TRIM = (198, 198, 204)         # round the slot
SWITCH = (148, 148, 158)       # POWER, RESET and eject
GROOVE = (96, 96, 108)
PANEL = (122, 122, 132)        # the front's port panel
BLACK = (44, 44, 52)
LED = (220, 40, 40)

# Parts: ('rr', x0, x1, z0, z1, radius, y0, y1, colour) a rounded box (soft sides), or ('box', x0, x1, y0, y1, z0,
# z1, colour) a sharp one; x across (mm, centred), y up from the floor, z front (+) to back (-).
PARTS = [
    ('rr', -90, 90, -108, 108, 16, 0, 14, SKIRT),                  # the base, set in
    ('rr', -100, 100, -118, 118, 18, 14, 44, SHELL),               # the body, softly rounded
    ('rr', -98, 98, -116, 116, 16, 44, 48, SHELL),
    ('rr', -90, 90, -108, 84, 10, 48, 50, TOP),                    # the darker top panel
    ('rr', -64, 64, -90, -50, 6, 50, 51.5, TRIM),                  # the slot's surround
    ('box', -56, 56, 51.5, 52.2, -78, -62, BLACK),                 # and its opening
    ('box', -90, 90, 50, 50.6, 10, 12, GROOVE),                    # the line across the panel
    ('rr', -82, -50, 28, 60, 4, 50, 54, SWITCH),                   # POWER, left
    ('box', -70, -62, 54, 54.6, 32, 56, GROOVE),
    ('rr', 50, 82, 28, 60, 4, 50, 54, SWITCH),                     # RESET, right
    ('box', 62, 70, 54, 54.6, 32, 56, GROOVE),
    ('rr', -24, 24, 24, 60, 4, 50, 52.5, SWITCH),                  # eject, in front of the slot
    ('box', 72, 76, 50, 51, 66, 70, LED),                          # the power light
    ('box', -72, 72, 18, 34, 117.5, 119.2, PANEL),                 # the front's port panel
    ('box', -54, -18, 22, 30, 119.2, 120.4, BLACK),                # the controller ports
    ('box', 18, 54, 22, 30, 119.2, 120.4, BLACK),
]
# the vents along the base, front and back
for x in range(-66, 67, 6):
    PARTS.append(('box', x - 1.2, x + 1.2, 3, 11, 107.5, 108.6, GROOVE))
    PARTS.append(('box', x - 1.2, x + 1.2, 3, 11, -108.6, -107.5, GROOVE))


def rr_outline(x0, x1, z0, z1, r, seg=8):
    """A rounded rectangle's outline in the x-z plane, with outward normals."""
    pts = []
    for cx, cz, a0 in [(x1 - r, z1 - r, 90), (x1 - r, z0 + r, 0), (x0 + r, z0 + r, -90), (x0 + r, z1 - r, -180)]:
        for k in range(seg + 1):
            a = (a0 - 90 * k / seg) * np.pi / 180
            pts.append((cx + r * np.cos(a), cz + r * np.sin(a), np.cos(a), np.sin(a)))
    return pts


def rr_prism(x0, x1, z0, z1, r, y0, y1):
    """Rounded sides with smooth normals, a flat top and bottom."""
    P, N, I = [], [], []
    ring = rr_outline(x0, x1, z0, z1, r)
    n = len(ring)
    for i in range(n):
        j = (i + 1) % n
        a, b = ring[i], ring[j]
        k = len(P)
        P += [(a[0], y0, a[1]), (b[0], y0, b[1]), (b[0], y1, b[1]), (a[0], y1, a[1])]
        N += [(a[2], 0, a[3]), (b[2], 0, b[3]), (b[2], 0, b[3]), (a[2], 0, a[3])]
        I += [k, k + 2, k + 1, k, k + 3, k + 2]
    for y, ny in ((y1, 1), (y0, -1)):
        k = len(P)
        P.append(((x0 + x1) / 2, y, (z0 + z1) / 2)); N.append((0, ny, 0))
        for p in ring:
            P.append((p[0], y, p[1])); N.append((0, ny, 0))
        for i in range(n):
            a, b = k + 1 + i, k + 1 + (i + 1) % n
            I += [k, a, b]
    return P, N, orient(P, N, I)


def orient(P, N, I):
    """Wind each triangle so it faces along its vertices' normal."""
    P, out = np.array(P), []
    for t in range(0, len(I), 3):
        a, b, c = I[t:t + 3]
        n = np.cross(P[b] - P[a], P[c] - P[a])
        out += [a, b, c] if np.dot(n, np.array(N[a]) + N[b] + N[c]) >= 0 else [a, c, b]
    return out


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
    for part in PARTS:
        c = part[-1]
        if c not in colours:
            colours.append(c)
        P, N, I = rr_prism(*part[1:8]) if part[0] == 'rr' else box(*part[1:7])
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
          'scene': 0, 'scenes': [{'nodes': [0]}], 'nodes': [{'mesh': 0, 'name': 'SuperFamicom'}],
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
