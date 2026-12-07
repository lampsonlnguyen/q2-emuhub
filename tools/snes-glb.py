#!/usr/bin/env python3
"""Build the Super Famicom console model (a GLB) for Emu-Hub's row from the owner's turntable GIF, then convert it
with glb2q2m.py.

    python3 tools/snes-glb.py superfamicom.gif snes.glb
    python3 tools/glb2q2m.py snes.glb card/.emuhub/assets/10-snes.q2m
    python3 tools/relabel.py card/.emuhub/assets/10-snes.q2m "Super Famicom" --font "Ronaldo Regular.ttf"

The GIF (500 x 375, 101 frames, one turn) is the model's paint: a box of the console's proportions whose faces
are cut from its frames. The front and the top come from frame 0 (the top's trapezoid straightened out with a
perspective warp), the right side from frame 25, the back from frame 50 and the left side from frame 75. The
emblem and wordmark on the top are painted out with the grey round them, as the other consoles carry no logos.
The rectangles below were measured on that GIF; another GIF needs them measured again.

The shipped 10-snes.q2m's label is Poppins Medium, its capitals set on the rows of the Ronaldo labels (top row 3,
baseline row 27), as Ronaldo wasn't to hand; relabel with Ronaldo to match the others exactly.

Needs numpy and Pillow.
"""
import io, json, struct, sys
import numpy as np
from PIL import Image, ImageSequence

W, D, H = 200.0, 242.0, 50.0          # millimetres (the GIF's console is flatter than the real 72 mm)

# (frame, left, top, right, bottom) of each face in the GIF
FRONT = (0, 127, 209, 386, 264)
BACK = (50, 128, 205, 386, 281)
RIGHT = (25, 112, 188, 406, 264)
LEFT = (75, 106, 188, 398, 264)
# the top in frame 0: back left, back right, front right, front left
TOP = (0, [(171, 119), (336, 119), (381, 207), (132, 207)])
# painted out in frame 0 before the top is cut: the wordmark and the emblem's coloured dots
ERASE = [(176, 184, 232, 202), (312, 127, 330, 136)]


def frames(path):
    return [f.convert('RGB') for f in ImageSequence.Iterator(Image.open(path))]


def erase(im, boxes):
    a = np.array(im).astype(np.float32)
    for (x0, y0, x1, y1) in boxes:
        # fill each row from the pixels just left and right of the box, blended across
        for y in range(y0, y1):
            l, r = a[y, x0 - 3], a[y, x1 + 2]
            for x in range(x0, x1):
                t = (x - x0) / max(1, x1 - x0)
                a[y, x] = l * (1 - t) + r * t
    return Image.fromarray(a.clip(0, 255).astype(np.uint8))


def warp(im, quad, size):
    """The quad (tl, tr, br, bl) straightened into a size[0] x size[1] picture."""
    w, h = size
    dst = [(0, 0), (w, 0), (w, h), (0, h)]
    A, B = [], []
    for (x, y), (u, v) in zip(quad, dst):   # solve for the map from output to input
        A.append([u, v, 1, 0, 0, 0, -x * u, -x * v]); B.append(x)
        A.append([0, 0, 0, u, v, 1, -y * u, -y * v]); B.append(y)
    coeffs = np.linalg.solve(np.array(A, float), np.array(B, float))
    return im.transform(size, Image.PERSPECTIVE, tuple(coeffs), Image.BICUBIC)


def no_background(im):
    """The GIF's white background, where a face's corner rounds away, becomes the shell's grey."""
    a = np.array(im)
    a[(a > 246).all(2)] = (196, 196, 200)
    # and its greys pulled apart, so the panel, the slot and the switches survive the character cells
    a = ((a.astype(np.float32) - 190) * 1.35 + 188).clip(0, 255).astype(np.uint8)
    return Image.fromarray(a)


def cut(fr, spec, size):
    i, x0, y0, x1, y1 = spec
    return fr[i].crop((x0, y0, x1, y1)).resize(size, Image.LANCZOS)


def png(im):
    b = io.BytesIO()
    im.save(b, 'PNG')
    return b.getvalue()


def build(gif, path):
    fr = frames(gif)
    fr[0] = erase(fr[0], ERASE)
    tex = [no_background(t) for t in [warp(fr[TOP[0]], TOP[1], (256, 310)),
           cut(fr, FRONT, (256, 64)), cut(fr, BACK, (256, 64)),
           cut(fr, RIGHT, (310, 64)), cut(fr, LEFT, (310, 64))]]
    x0, x1, y0, y1, z0, z1 = -W / 2, W / 2, 0, H, -D / 2, D / 2
    # each face: corners as seen from outside, top-left first (u right, v down), its normal, its texture
    faces = [([(x0, y1, z0), (x1, y1, z0), (x1, y1, z1), (x0, y1, z1)], (0, 1, 0), 0),     # top: back at the top
             ([(x0, y1, z1), (x1, y1, z1), (x1, y0, z1), (x0, y0, z1)], (0, 0, 1), 1),     # front
             ([(x1, y1, z0), (x0, y1, z0), (x0, y0, z0), (x1, y0, z0)], (0, 0, -1), 2),    # back
             ([(x1, y1, z1), (x1, y1, z0), (x1, y0, z0), (x1, y0, z1)], (1, 0, 0), 3),     # right: the front on its left
             ([(x0, y1, z0), (x0, y1, z1), (x0, y0, z1), (x0, y0, z0)], (-1, 0, 0), 4)]    # left: the back on its left
    blob, views, accessors, prims = bytearray(), [], [], []

    def add_view(data, target=None):
        while len(blob) % 4:
            blob.append(0)
        views.append({'buffer': 0, 'byteOffset': len(blob), 'byteLength': len(data), **({'target': target} if target else {})})
        blob.extend(data)
        return len(views) - 1

    def add_acc(arr, comp, typ, target):
        arr = np.ascontiguousarray(arr)
        acc = {'bufferView': add_view(arr.tobytes(), target), 'componentType': comp, 'count': len(arr), 'type': typ}
        if typ == 'VEC3':
            acc['min'] = arr.min(0).tolist(); acc['max'] = arr.max(0).tolist()
        accessors.append(acc)
        return len(accessors) - 1

    for corners, n, m in faces:
        P = np.array(corners, np.float32)
        I = [0, 1, 2, 0, 2, 3]
        if np.dot(np.cross(P[1] - P[0], P[2] - P[0]), n) < 0:
            I = [0, 2, 1, 0, 3, 2]
        prims.append({'attributes': {'POSITION': add_acc(P, 5126, 'VEC3', 34962),
                                     'NORMAL': add_acc(np.array([n] * 4, np.float32), 5126, 'VEC3', 34962),
                                     'TEXCOORD_0': add_acc(np.array([(0, 0), (1, 0), (1, 1), (0, 1)], np.float32), 5126, 'VEC2', 34962)},
                      'indices': add_acc(np.array(I, np.uint32), 5125, 'SCALAR', 34963), 'material': m})
    # the bottom, plain grey
    P = np.array([(x0, y0, z1), (x1, y0, z1), (x1, y0, z0), (x0, y0, z0)], np.float32)
    prims.append({'attributes': {'POSITION': add_acc(P, 5126, 'VEC3', 34962),
                                 'NORMAL': add_acc(np.array([(0, -1, 0)] * 4, np.float32), 5126, 'VEC3', 34962)},
                  'indices': add_acc(np.array([0, 2, 1, 0, 3, 2], np.uint32), 5125, 'SCALAR', 34963), 'material': 5})
    img_views = [add_view(png(t)) for t in tex]
    plastic = {'metallicFactor': 0.0, 'roughnessFactor': 0.7}
    mats = [{'name': n, 'pbrMetallicRoughness': {**plastic, 'baseColorTexture': {'index': i}}}
            for i, n in enumerate(['top', 'front', 'back', 'right', 'left'])]
    mats.append({'name': 'bottom', 'pbrMetallicRoughness': {**plastic, 'baseColorFactor': [0.35, 0.35, 0.37, 1]}})
    js = {'asset': {'version': '2.0', 'generator': 'q2-emuhub tools/snes-glb.py'},
          'scene': 0, 'scenes': [{'nodes': [0]}], 'nodes': [{'mesh': 0, 'name': 'SuperFamicom'}],
          'meshes': [{'primitives': prims}], 'materials': mats,
          'textures': [{'source': i} for i in range(len(tex))],
          'images': [{'bufferView': v, 'mimeType': 'image/png'} for v in img_views],
          'accessors': accessors, 'bufferViews': views, 'buffers': [{'byteLength': len(blob)}]}
    j = json.dumps(js, separators=(',', ':')).encode()
    j += b' ' * (-len(j) % 4)
    while len(blob) % 4:
        blob.append(0)
    with open(path, 'wb') as f:
        f.write(struct.pack('<III', 0x46546C67, 2, 12 + 8 + len(j) + 8 + len(blob)))
        f.write(struct.pack('<I4s', len(j), b'JSON') + j)
        f.write(struct.pack('<I4s', len(blob), b'BIN\0') + bytes(blob))
    if '--textures' in sys.argv:
        for t, n in zip(tex, ['top', 'front', 'back', 'right', 'left']):
            t.save(f'{path}.{n}.png')


if __name__ == '__main__':
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    build(sys.argv[1], sys.argv[2])
