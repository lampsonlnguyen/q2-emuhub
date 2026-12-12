#!/usr/bin/env python3
"""Build the Neo Geo Pocket Color model (a GLB) for Emu-Hub's row, then convert it with glb2q2m.py.

    python3 tools/neogeopocket-glb.py neogeopocket.glb
    python3 tools/glb2q2m.py neogeopocket.glb card/.emuhub/assets/11-neogeopocket.q2m --brighten 1.3
    # label: Poppins Medium 35 px, capitals on rows 3-27 like the Pokemon mini (relabel.py puts them higher)

Made here, like the Pokemon mini, as there was no model to convert: a landscape slab in the proportions of the
Neo Geo Pocket Color (about 130 x 80 x 30 mm, drawn a little slimmer), its outline a rectangle with rounded
corners, after the owner's reference, and its faces painted in Platinum Silver: the dark screen surround and the
160 x 152 LCD in the middle, the microswitch stick in its round gate on the left, A and B on a diagonal at
the right, power and Option at the top, a small speaker grille; on the back the two-AA battery door, the
cartridge slot at the top and the screws. No logos or wordmarks are drawn.

Needs numpy and Pillow.
"""
import io, json, math, struct, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter

FACE_W, FACE_H, DEPTH = 130.0, 80.0, 24.0        # millimetres; glb2q2m scales to radius 1
TEX_W, TEX_H = 650, 400                           # the faces' paintings, 5 px a millimetre

SHELL = (196, 199, 206)        # Platinum Silver
SHELL_DARK = (160, 164, 172)
SIDE = (170, 174, 182)
BEZEL = (40, 43, 50)
BEZEL_TRIM = (120, 124, 132)
LCD = (150, 170, 150)
LCD_DARK = (96, 112, 98)
STICK = (34, 36, 40)
STICK_HI = (88, 92, 98)
BUTTON = (58, 62, 70)
BUTTON_HI = (120, 126, 134)


def rounded_rect(r=0.16, n_corner=10):
    """x right, y down, 0..1: the body's outline, a rectangle with rounded corners (r of the face's height),
    going round clockwise from the top left corner's start."""
    rx, ry = r * FACE_H / FACE_W, r
    pts = []
    for (cx, cy, a0) in [(1 - rx, ry, -90), (1 - rx, 1 - ry, 0), (rx, 1 - ry, 90), (rx, ry, 180)]:
        for k in range(n_corner + 1):
            t = math.radians(a0 + 90 * k / n_corner)
            pts.append((cx + rx * math.cos(t), cy + ry * math.sin(t)))
    return pts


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
    # the screen surround: a tall dark panel, the LCD (160 x 152, near square) in its upper part
    rrect(d, 0.258, 0.085, 0.752, 0.945, 20, fill=BEZEL_TRIM)
    rrect(d, 0.268, 0.100, 0.742, 0.930, 16, fill=BEZEL)
    lw = 0.330; lh = lw * TEX_W / TEX_H * 152 / 160
    lx, ly = 0.5 - lw / 2, 0.165
    rrect(d, lx, ly, lx + lw, ly + lh, 5, fill=LCD)
    for y in range(int(ly * TEX_H) + 3, int((ly + lh) * TEX_H) - 2, 5):   # the LCD's grain
        d.line([(lx + 0.006) * TEX_W, y, (lx + lw - 0.006) * TEX_W, y], fill=(142, 162, 142), width=1)
    rrect(d, lx, ly, lx + lw, ly + lh, 5, outline=LCD_DARK, width=4)
    # the stick: its round gate, the shaft's shadow and the knurled cap
    cx, cy = 0.135, 0.470
    ellipse(d, cx, cy, 0.085, 0.138, fill=SHELL_DARK)
    ellipse(d, cx, cy, 0.074, 0.120, fill=BEZEL_TRIM)
    ellipse(d, cx + 0.005, cy + 0.010, 0.050, 0.081, fill=(20, 21, 24))
    ellipse(d, cx, cy, 0.048, 0.078, fill=STICK)
    for a in range(0, 360, 30):
        r = math.radians(a)
        x0, y0 = cx + 0.038 * math.cos(r), cy + 0.062 * math.sin(r)
        x1, y1 = cx + 0.048 * math.cos(r), cy + 0.078 * math.sin(r)
        d.line([x0 * TEX_W, y0 * TEX_H, x1 * TEX_W, y1 * TEX_H], fill=STICK_HI, width=3)
    ellipse(d, cx - 0.012, cy - 0.020, 0.016, 0.026, fill=STICK_HI)
    # A (lower left) and B (upper right) in their recess
    d.line([0.840 * TEX_W, 0.585 * TEX_H, 0.915 * TEX_W, 0.475 * TEX_H], fill=SHELL_DARK, width=58)
    for (x, y) in [(0.840, 0.585), (0.915, 0.475)]:
        ellipse(d, x, y, 0.040, 0.065, fill=SHELL_DARK)
        ellipse(d, x, y, 0.032, 0.052, fill=BUTTON)
        ellipse(d, x - 0.008, y - 0.014, 0.012, 0.020, fill=BUTTON_HI)
    # Option (a pill, top left) and power (a round button, top right), with the power lamp
    rrect(d, 0.040, 0.105, 0.105, 0.150, 9, fill=SHELL_DARK)
    rrect(d, 0.046, 0.112, 0.099, 0.143, 7, fill=BUTTON)
    ellipse(d, 0.925, 0.130, 0.020, 0.032, fill=SHELL_DARK)
    ellipse(d, 0.925, 0.130, 0.015, 0.024, fill=BUTTON)
    ellipse(d, 0.150, 0.128, 0.006, 0.010, fill=(150, 40, 40))
    # the speaker grille under the stick, and the row of dots under A and B
    for i in range(4):
        for j in range(4):
            ellipse(d, 0.085 + i * 0.020, 0.700 + j * 0.045, 0.0055, 0.009, fill=BEZEL)
    for i in range(4):
        for j in range(2):
            ellipse(d, 0.830 + i * 0.024, 0.790 + j * 0.050, 0.0045, 0.0075, fill=SHELL_DARK)
    # a soft rim, the shell rounding over at its edge
    edge = Image.new('L', (TEX_W, TEX_H), 0)
    ImageDraw.Draw(edge).polygon([(x * TEX_W, y * TEX_H) for x, y in outline], fill=255)
    rim = edge.filter(ImageFilter.MinFilter(17)).filter(ImageFilter.GaussianBlur(7))
    return Image.composite(im, Image.new('RGB', im.size, SIDE), rim)


def back_texture(outline):
    im = Image.new('RGB', (TEX_W, TEX_H), SHELL)
    d = ImageDraw.Draw(im)
    rrect(d, 0.22, 0.04, 0.78, 0.16, 16, fill=BEZEL)                             # the cartridge slot
    rrect(d, 0.30, 0.36, 0.70, 0.82, 18, fill=SIDE, outline=SHELL_DARK, width=8) # the two-AA battery door
    for y in range(int(0.44 * TEX_H), int(0.76 * TEX_H), 24):                    # its grip ribs
        d.line([0.62 * TEX_W, y, 0.67 * TEX_W, y], fill=SHELL_DARK, width=6)
    for (cx, cy) in [(0.12, 0.25), (0.88, 0.25), (0.12, 0.78), (0.88, 0.78), (0.5, 0.92)]:
        ellipse(d, cx, cy, 0.014, 0.022, fill=BEZEL)
    return im.transpose(Image.FLIP_LEFT_RIGHT)   # seen from behind


def png(im):
    b = io.BytesIO()
    im.save(b, 'PNG')
    return b.getvalue()


def build(path):
    out = smooth_outline(rounded_rect(), 160)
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
    js = {'asset': {'version': '2.0', 'generator': 'q2-emuhub tools/neogeopocket-glb.py'},
          'scene': 0, 'scenes': [{'nodes': [0]}], 'nodes': [{'mesh': 0, 'name': 'NeoGeoPocketColor'}],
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
