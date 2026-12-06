#!/usr/bin/env python3
"""Build the Pokemon mini console model (a GLB) for Emu-Hub's row, then convert it with glb2q2m.py.

    python3 tools/pokemonmini-glb.py pokemonmini.glb
    python3 tools/glb2q2m.py pokemonmini.glb card/.emuhub/assets/08-pokemonmini.q2m \
        --label "Pokemon mini" --font "Ronaldo Regular.ttf" --brighten 1.3

There was no model to convert, so this one is made here from the owner's turntable reference: the outline
traced from its front (the bottom right hangs lower than the bottom left), a slab as deep as the real
thing's proportions (58 x 74 x 23 mm, drawn a little slimmer, as the reference is), and its faces painted:
the front in a clear green shell with the oval screen surround, the LCD, the D-pad, A, B, the C (shock)
button and power; the back ribbed, with its battery door and screws. No logos or wordmarks are drawn.

The shipped 08-pokemonmini.q2m was converted without --label and given Poppins Medium at 35 px, its capitals
set on the same rows as the Ronaldo labels (top row 3, baseline row 27), as Ronaldo wasn't to hand. To match
the others exactly: python3 tools/relabel.py card/.emuhub/assets/08-pokemonmini.q2m "Pokémon mini" --font Ronaldo...

Needs numpy and Pillow.
"""
import io, json, math, struct, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter

# The front face's outline, traced from the reference (x right, y down, 0..1 of the face's width and height),
# going round from the middle of the right side.
OUTLINE = [(0.995, 0.500), (1.001, 0.552), (1.001, 0.606), (1.002, 0.663), (0.997, 0.725), (0.990, 0.795),
           (0.985, 0.881), (0.952, 0.963), (0.869, 1.002), (0.753, 0.980), (0.655, 0.954), (0.574, 0.940),
           (0.500, 0.933), (0.428, 0.932), (0.352, 0.933), (0.276, 0.924), (0.194, 0.916), (0.116, 0.893),
           (0.054, 0.851), (0.014, 0.793), (0.003, 0.725), (-0.002, 0.663), (-0.001, 0.606), (-0.001, 0.552),
           (0.000, 0.500), (0.004, 0.449), (0.009, 0.397), (0.015, 0.342), (0.027, 0.285), (0.036, 0.220),
           (0.054, 0.149), (0.091, 0.081), (0.153, 0.028), (0.239, 0.004), (0.330, 0.003), (0.416, -0.002),
           (0.500, 0.002), (0.583, 0.002), (0.668, 0.007), (0.757, 0.012), (0.840, 0.037), (0.914, 0.076),
           (0.958, 0.140), (0.968, 0.218), (0.980, 0.282), (0.975, 0.346), (0.986, 0.398), (0.990, 0.449)]
FACE_W, FACE_H, DEPTH = 58.0, 74.0, 19.0          # millimetres; glb2q2m scales to radius 1
TEX_W, TEX_H = 580, 740                           # the faces' paintings, 10 px a millimetre

SHELL = (128, 196, 150)        # clear green shell (the Chikorita Green model)
SHELL_DARK = (96, 160, 120)    # what shows through it: the board's traces
SIDE = (104, 168, 126)
BEZEL = (38, 44, 48)
LCD = (164, 184, 120)
LCD_DARK = (118, 138, 86)
BUTTON = (62, 72, 76)
BUTTON_HI = (96, 108, 112)


def smooth_outline(points, n=120):
    """A closed Catmull-Rom curve through the traced points, resampled evenly."""
    P = np.array(points + points[:3], np.float64)
    dense = []
    for i in range(len(points)):
        p0, p1, p2, p3 = P[i - 1] if i else P[len(points) - 1], P[i], P[i + 1], P[i + 2]
        for t in np.linspace(0, 1, 16, endpoint=False):
            t2, t3 = t * t, t * t * t
            dense.append(0.5 * ((2 * p1) + (-p0 + p2) * t + (2 * p0 - 5 * p1 + 4 * p2 - p3) * t2 +
                                (-p0 + 3 * p1 - 3 * p2 + p3) * t3))
    dense = np.array(dense)
    seg = np.linalg.norm(np.diff(np.vstack([dense, dense[:1]]), axis=0), axis=1)
    s = np.concatenate([[0], np.cumsum(seg)])
    want = np.linspace(0, s[-1], n, endpoint=False)
    closed = np.vstack([dense, dense[:1]])
    return np.stack([np.interp(want, s, closed[:, 0]), np.interp(want, s, closed[:, 1])], 1).clip(0, 1)


def ellipse(d, cx, cy, rx, ry, **kw):
    d.ellipse([(cx - rx) * TEX_W, (cy - ry) * TEX_H, (cx + rx) * TEX_W, (cy + ry) * TEX_H], **kw)


def rrect(d, x0, y0, x1, y1, r, **kw):
    d.rounded_rectangle([x0 * TEX_W, y0 * TEX_H, x1 * TEX_W, y1 * TEX_H], radius=r, **kw)


def front_texture(outline):
    im = Image.new('RGB', (TEX_W, TEX_H), SHELL)
    d = ImageDraw.Draw(im)
    # the board seen through the clear shell: a few traces and pads, as in the reference
    for (x0, y0, x1, y1) in [(0.08, 0.10, 0.08, 0.60), (0.92, 0.12, 0.92, 0.58), (0.10, 0.62, 0.38, 0.62),
                             (0.55, 0.88, 0.85, 0.88), (0.85, 0.62, 0.85, 0.88), (0.30, 0.86, 0.30, 0.92),
                             (0.14, 0.06, 0.86, 0.06)]:
        d.line([x0 * TEX_W, y0 * TEX_H, x1 * TEX_W, y1 * TEX_H], fill=SHELL_DARK, width=7)
    for (cx, cy) in [(0.08, 0.10), (0.92, 0.12), (0.08, 0.60), (0.92, 0.58), (0.85, 0.88), (0.30, 0.92),
                     (0.14, 0.06), (0.86, 0.06), (0.40, 0.62)]:
        ellipse(d, cx, cy, 0.028, 0.022, outline=SHELL_DARK, width=6)
    # the oval screen surround, the badge at its top (left blank) and the LCD
    ellipse(d, 0.555, 0.340, 0.385, 0.222, fill=BEZEL)
    rrect(d, 0.42, 0.150, 0.69, 0.190, 14, outline=(150, 160, 160), width=4)
    rrect(d, 0.27, 0.215, 0.76, 0.462, 10, fill=LCD)
    for y in range(int(0.225 * TEX_H), int(0.455 * TEX_H), 6):   # the LCD's grain
        d.line([0.28 * TEX_W, y, 0.75 * TEX_W, y], fill=(156, 176, 114), width=1)
    rrect(d, 0.27, 0.215, 0.76, 0.462, 10, outline=LCD_DARK, width=5)
    # D-pad
    cx, cy, a, b = 0.255, 0.715, 0.130, 0.044
    for (w, h) in [(a, b * TEX_W / TEX_H), (b, a * TEX_W / TEX_H)]:
        rrect(d, cx - w, cy - h, cx + w, cy + h, 8, fill=BUTTON)
    ellipse(d, cx, cy, 0.028, 0.022, fill=BUTTON_HI)
    # C (the shock button), power, B and A
    ellipse(d, 0.490, 0.700, 0.034, 0.027, fill=BUTTON, outline=SHELL_DARK, width=4)
    ellipse(d, 0.497, 0.795, 0.013, 0.010, fill=BEZEL)
    for (x, y) in [(0.645, 0.766), (0.830, 0.655)]:
        ellipse(d, x, y, 0.066, 0.052, fill=BUTTON, outline=SHELL_DARK, width=5)
        ellipse(d, x - 0.015, y - 0.014, 0.022, 0.016, fill=BUTTON_HI)
    # a soft rim, the shell thickening at its edge
    edge = Image.new('L', (TEX_W, TEX_H), 0)
    ImageDraw.Draw(edge).polygon([(x * TEX_W, y * TEX_H) for x, y in outline], fill=255)
    rim = edge.filter(ImageFilter.MinFilter(25)).filter(ImageFilter.GaussianBlur(10))
    im = Image.composite(im, Image.new('RGB', im.size, SIDE), rim)
    return im


def back_texture(outline):
    im = Image.new('RGB', (TEX_W, TEX_H), SHELL)
    d = ImageDraw.Draw(im)
    for y in range(int(0.22 * TEX_H), int(0.86 * TEX_H), 46):    # the ribs, wide enough for a 128 px texture
        d.rectangle([0.08 * TEX_W, y, 0.92 * TEX_W, y + 20], fill=SHELL_DARK)
    rrect(d, 0.25, 0.45, 0.75, 0.78, 16, fill=SIDE, outline=BEZEL, width=10)   # battery door
    rrect(d, 0.16, 0.03, 0.84, 0.17, 20, fill=BEZEL)                            # the cartridge slot
    for (cx, cy) in [(0.10, 0.12), (0.90, 0.12), (0.10, 0.88), (0.90, 0.90)]:
        ellipse(d, cx, cy, 0.03, 0.024, fill=BEZEL)
    return im.transpose(Image.FLIP_LEFT_RIGHT)   # seen from behind


def png(im):
    b = io.BytesIO()
    im.save(b, 'PNG')
    return b.getvalue()


def build(path):
    out = smooth_outline(OUTLINE)
    n = len(out)
    X = (out[:, 0] - 0.5) * FACE_W
    Y = (0.5 - out[:, 1]) * FACE_H
    z = DEPTH / 2
    prims = []   # (positions, normals, uvs, indices, material)

    def face(sign, mat):
        P = [(0.0, 0.0, sign * z)] + [(X[i], Y[i], sign * z) for i in range(n)]
        U = [(0.5, 0.5)] + [((out[i, 0] if sign > 0 else 1 - out[i, 0]), out[i, 1]) for i in range(n)]
        N = [(0, 0, sign)] * (n + 1)
        I = []
        for i in range(n):
            a, b = 1 + i, 1 + (i + 1) % n
            I += [0, b, a] if sign > 0 else [0, a, b]   # the outline runs clockwise on screen
        prims.append((P, N, U, I, mat))

    face(1, 0)
    face(-1, 1)
    # the side: one quad a segment, each with its own outward normal
    P, N, U, I = [], [], [], []
    for i in range(n):
        j = (i + 1) % n
        ex, ey = X[j] - X[i], Y[j] - Y[i]
        nx, ny = ey, -ex
        l = math.hypot(nx, ny) or 1
        nx, ny = nx / l, ny / l
        if nx * (X[i] + X[j]) + ny * (Y[i] + Y[j]) < 0:
            nx, ny = -nx, -ny
        k = len(P)
        P += [(X[i], Y[i], z), (X[j], Y[j], z), (X[j], Y[j], -z), (X[i], Y[i], -z)]
        N += [(nx, ny, 0)] * 4
        U += [(0, 0), (1, 0), (1, 1), (0, 1)]
        t = [k, k + 1, k + 2, k, k + 2, k + 3]
        # facing outward: check the winding against the normal
        p0, p1, p2 = np.array(P[k]), np.array(P[k + 1]), np.array(P[k + 2])
        if np.dot(np.cross(p1 - p0, p2 - p0), (nx, ny, 0)) < 0:
            t = [k, k + 2, k + 1, k, k + 3, k + 2]
        I += t
    prims.append((P, N, U, I, 2))

    images = [png(front_texture(out)), png(back_texture(out))]
    blob, views, accessors, meshes_prims = bytearray(), [], [], []

    def add_view(data, target=None):
        while len(blob) % 4:
            blob.append(0)
        views.append({'buffer': 0, 'byteOffset': len(blob), 'byteLength': len(data), **({'target': target} if target else {})})
        blob.extend(data)
        return len(views) - 1

    def add_acc(arr, comp, typ, target):
        arr = np.ascontiguousarray(arr)
        v = add_view(arr.tobytes(), target)
        acc = {'bufferView': v, 'componentType': comp, 'count': len(arr), 'type': typ}
        if typ == 'VEC3':
            acc['min'] = arr.min(0).tolist(); acc['max'] = arr.max(0).tolist()
        accessors.append(acc)
        return len(accessors) - 1

    for P, N, U, I, mat in prims:
        meshes_prims.append({'attributes': {
            'POSITION': add_acc(np.array(P, np.float32), 5126, 'VEC3', 34962),
            'NORMAL': add_acc(np.array(N, np.float32), 5126, 'VEC3', 34962),
            'TEXCOORD_0': add_acc(np.array(U, np.float32), 5126, 'VEC2', 34962)},
            'indices': add_acc(np.array(I, np.uint32), 5125, 'SCALAR', 34963), 'material': mat})
    img_views = [add_view(b) for b in images]
    plastic = {'metallicFactor': 0.0, 'roughnessFactor': 0.55}
    js = {'asset': {'version': '2.0', 'generator': 'q2-emuhub tools/pokemonmini-glb.py'},
          'scene': 0, 'scenes': [{'nodes': [0]}], 'nodes': [{'mesh': 0, 'name': 'PokemonMini'}],
          'meshes': [{'primitives': meshes_prims}],
          'materials': [{'name': 'front', 'pbrMetallicRoughness': {**plastic, 'baseColorTexture': {'index': 0}}},
                        {'name': 'back', 'pbrMetallicRoughness': {**plastic, 'baseColorTexture': {'index': 1}}},
                        {'name': 'side', 'pbrMetallicRoughness': {**plastic,
                            'baseColorFactor': [(c / 255) ** 2.2 for c in SIDE] + [1]}}],
          'textures': [{'source': 0}, {'source': 1}],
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
        front_texture(out).save(path + '.front.png'); back_texture(out).save(path + '.back.png')


if __name__ == '__main__':
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    build(sys.argv[1])
