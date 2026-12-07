#!/usr/bin/env python3
"""Build the J2ME console model (a GLB) for Emu-Hub's row: a candybar Java phone, then convert it with glb2q2m.py.

    python3 tools/j2me-glb.py j2me.glb
    python3 tools/glb2q2m.py j2me.glb card/.emuhub/assets/09-j2me.q2m --brighten 1.8 --saturate 1.4
    python3 tools/relabel.py card/.emuhub/assets/09-j2me.q2m "J2ME" --font "Ronaldo Regular.ttf"

There was no model to convert, so this one is made here from the owner's turntable reference (a navy and silver
candybar phone of the mid-2000s, the kind that ran Java ME games): a slab of a phone's proportions (46 x 104 x
17 mm) with rounded corners, its faces painted. The front: a silver frame round a navy face, the earpiece, the
colour screen showing a made-up platformer (blocks, clouds, a round little hero; nobody's characters), the
silver soft keys, call and end keys round a navy D-pad, and the twelve navy number keys. The back: navy, with
a silver band holding the camera, its flash and the speaker grille, and the battery cover's seam. The side:
the silver front frame over the navy back half. No logos or wordmarks are drawn.

The shipped 09-j2me.q2m's label is Poppins Medium, its capitals set on the rows of the Ronaldo labels (top row 3,
baseline row 27), as Ronaldo wasn't to hand; relabel with Ronaldo to match the others exactly.

Needs numpy and Pillow.
"""
import io, json, math, struct, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter

FACE_W, FACE_H, DEPTH = 46.0, 104.0, 17.0        # millimetres; glb2q2m scales to radius 1
TEX_W, TEX_H = 460, 1040                          # the faces' paintings, 10 px a millimetre

SILVER = (176, 180, 188)
SILVER_DARK = (128, 132, 142)
NAVY = (54, 72, 124)
NAVY_DARK = (32, 44, 80)
NAVY_KEY = (60, 80, 138)
GLASS = (16, 18, 24)
WHITE = (236, 238, 242)


def outline_points(n=120):
    """The face's outline: a rounded rectangle, the top corners rounder than the bottom ones, its sides
    bowing out a touch at the keypad as the reference's do (x right, y down, 0..1)."""
    pts = []
    rt, rb = 0.20, 0.15            # corner radii as a share of the width
    def side_x(y, right):           # the slight bow
        b = 0.006 * math.sin(math.pi * y)
        return 1 + b if right else -b
    path = []
    # walk the corners and straights as one polyline, then resample evenly
    for k in range(25):            # top right corner
        a = -math.pi / 2 + k / 24 * math.pi / 2
        path.append((1 - rt + rt * math.cos(a), rt * FACE_W / FACE_H + rt * FACE_W / FACE_H * math.sin(a)))
    for k in range(1, 40):         # right side
        y = rt * FACE_W / FACE_H + (1 - (rt + rb) * FACE_W / FACE_H) * k / 40
        path.append((side_x(y, True), y))
    for k in range(25):            # bottom right
        a = k / 24 * math.pi / 2
        path.append((1 - rb + rb * math.cos(a), 1 - rb * FACE_W / FACE_H + rb * FACE_W / FACE_H * math.sin(a)))
    for k in range(25):            # bottom left
        a = math.pi / 2 + k / 24 * math.pi / 2
        path.append((rb + rb * math.cos(a), 1 - rb * FACE_W / FACE_H + rb * FACE_W / FACE_H * math.sin(a)))
    for k in range(1, 40):         # left side, going up
        y = 1 - rb * FACE_W / FACE_H - (1 - (rt + rb) * FACE_W / FACE_H) * k / 40
        path.append((side_x(y, False), y))
    for k in range(25):            # top left
        a = math.pi + k / 24 * math.pi / 2
        path.append((rt + rt * math.cos(a), rt * FACE_W / FACE_H + rt * FACE_W / FACE_H * math.sin(a)))
    P = np.array(path)
    seg = np.linalg.norm(np.diff(np.vstack([P, P[:1]]), axis=0), axis=1)
    s = np.concatenate([[0], np.cumsum(seg)])
    want = np.linspace(0, s[-1], n, endpoint=False)
    closed = np.vstack([P, P[:1]])
    return np.stack([np.interp(want, s, closed[:, 0]), np.interp(want, s, closed[:, 1])], 1)


def ellipse(d, cx, cy, rx, ry, **kw):
    d.ellipse([(cx - rx) * TEX_W, (cy - ry) * TEX_H, (cx + rx) * TEX_W, (cy + ry) * TEX_H], **kw)


def rrect(d, x0, y0, x1, y1, r, **kw):
    d.rounded_rectangle([x0 * TEX_W, y0 * TEX_H, x1 * TEX_W, y1 * TEX_H], radius=r, **kw)


def mask_of(outline):
    m = Image.new('L', (TEX_W, TEX_H), 0)
    ImageDraw.Draw(m).polygon([(x * TEX_W, y * TEX_H) for x, y in outline], fill=255)
    return m


def screen_picture(w, h):
    """A made-up side-scroller: sky, clouds, floating blocks, hills, a ground of bricks and a round hero."""
    im = Image.new('RGB', (w, h), (110, 176, 248))
    d = ImageDraw.Draw(im)
    u = w / 40.0
    for (cx, cy) in [(8, 9), (30, 6)]:                       # clouds
        for dx, r in [(-2.5, 2.2), (0, 3.0), (2.5, 2.2)]:
            d.ellipse([(cx + dx - r) * u, (cy - r * 0.8) * u, (cx + dx + r) * u, (cy + r * 0.8) * u], fill=(250, 252, 255))
    d.ellipse([22 * u, 22 * u, 44 * u, 40 * u], fill=(86, 176, 86))   # a hill
    for bx in (12, 15, 18):                                   # floating blocks
        d.rectangle([bx * u, 16 * u, (bx + 3) * u - 1, 19 * u - 1], fill=(206, 120, 52), outline=(120, 60, 24))
    d.rectangle([21 * u, 16 * u, 24 * u - 1, 19 * u - 1], fill=(244, 196, 48), outline=(150, 100, 20))
    d.rectangle([0, 27 * u, w, h], fill=(150, 96, 48))         # ground
    d.rectangle([0, 27 * u, w, 28.5 * u], fill=(96, 186, 72))
    for gx in range(0, 40, 4):
        d.line([gx * u, 29 * u, gx * u, h], fill=(110, 70, 34), width=max(1, int(u / 2)))
    d.ellipse([7 * u, 21.5 * u, 12 * u, 26.8 * u], fill=(250, 110, 60))  # the hero, a round orange fellow
    d.ellipse([10 * u, 23 * u, 11.2 * u, 24.2 * u], fill=(30, 30, 40))
    d.ellipse([31 * u, 23.5 * u, 35 * u, 27 * u], fill=(120, 80, 160))   # and something to jump over
    for hx in (1.5, 4.5, 7.5):                                # the score bar's hearts
        d.ellipse([hx * u, 1.5 * u, (hx + 2.2) * u, 3.7 * u], fill=(230, 40, 60))
    d.rectangle([26 * u, 1.6 * u, 38 * u, 3.4 * u], fill=(255, 255, 255))
    return im


def front_texture(outline):
    im = Image.new('RGB', (TEX_W, TEX_H), SILVER)
    d = ImageDraw.Draw(im)
    # the navy face above the keys, inside the silver frame, and the earpiece
    rrect(d, 0.075, 0.025, 0.925, 0.500, 60, fill=NAVY)
    rrect(d, 0.36, 0.048, 0.64, 0.060, 6, fill=SILVER_DARK)
    # the screen in its black glass
    rrect(d, 0.13, 0.115, 0.87, 0.460, 18, fill=GLASS)
    rrect(d, 0.40, 0.125, 0.60, 0.137, 3, fill=(70, 74, 84))        # the maker's badge, left blank
    x0, y0, x1, y1 = int(0.17 * TEX_W), int(0.152 * TEX_H), int(0.83 * TEX_W), int(0.432 * TEX_H)
    im.paste(screen_picture(x1 - x0, y1 - y0), (x0, y0))
    # the soft keys, clear and the call / end keys, round a navy D-pad
    for (a, b, c, e) in [(0.10, 0.495, 0.33, 0.535), (0.67, 0.495, 0.90, 0.535),
                         (0.10, 0.545, 0.30, 0.585), (0.70, 0.545, 0.90, 0.585),
                         (0.10, 0.597, 0.33, 0.640), (0.67, 0.597, 0.90, 0.640)]:
        rrect(d, a, b, c, e, 14, fill=(196, 200, 206), outline=SILVER_DARK, width=3)
    for (cx, col) in [(0.215, (40, 160, 80)), (0.785, (210, 50, 50))]:
        rrect(d, cx - 0.06, 0.613, cx + 0.06, 0.624, 4, fill=col)
    ellipse(d, 0.5, 0.567, 0.20, 0.072, fill=NAVY_DARK)
    ellipse(d, 0.5, 0.567, 0.17, 0.060, fill=NAVY)
    rrect(d, 0.44, 0.553, 0.56, 0.581, 10, fill=(200, 204, 210))
    for (dx, dy) in [(0, -0.042), (0, 0.042), (-0.125, 0), (0.125, 0)]:
        ellipse(d, 0.5 + dx, 0.567 + dy, 0.012, 0.0055, fill=(170, 180, 210))
    # the number keys
    labels = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '*', '0', '#']
    from PIL import ImageFont
    try:
        font = ImageFont.truetype('/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf', 34)
    except OSError:
        font = ImageFont.load_default()
    for r in range(4):
        for c in range(3):
            kx0 = 0.085 + c * 0.285
            ky0 = 0.665 + r * 0.068
            rrect(d, kx0, ky0, kx0 + 0.26, ky0 + 0.054, 22, fill=NAVY_KEY, outline=NAVY_DARK, width=3)
            d.text(((kx0 + 0.13) * TEX_W, (ky0 + 0.027) * TEX_H), labels[r * 3 + c], fill=WHITE, font=font, anchor='mm')
    # the frame's edge catches the light
    edge = mask_of(outline)
    rim = edge.filter(ImageFilter.MinFilter(15)).filter(ImageFilter.GaussianBlur(6))
    return Image.composite(im, Image.new('RGB', im.size, SILVER_DARK), rim)


def back_texture(outline):
    im = Image.new('RGB', (TEX_W, TEX_H), NAVY)
    d = ImageDraw.Draw(im)
    # drawn as seen from behind: the back face's UVs are mirrored already
    rrect(d, 0.07, 0.100, 0.93, 0.330, 20, fill=SILVER)              # the silver band
    ellipse(d, 0.60, 0.215, 0.135, 0.062, fill=SILVER_DARK)          # the camera
    ellipse(d, 0.60, 0.215, 0.100, 0.046, fill=(30, 32, 40))
    ellipse(d, 0.60, 0.215, 0.045, 0.020, fill=(70, 80, 110))
    rrect(d, 0.20, 0.200, 0.30, 0.232, 6, fill=(230, 220, 150))     # the flash
    for gy in range(4):                                              # the speaker grille
        for gx in range(4):
            ellipse(d, 0.77 + gx * 0.035, 0.180 + gy * 0.018, 0.009, 0.004, fill=(40, 44, 52))
    rrect(d, 0.09, 0.345, 0.91, 0.965, 30, outline=NAVY_DARK, width=6)   # the battery cover's seam
    for k in range(3):
        rrect(d, 0.40, 0.375 + k * 0.012, 0.60, 0.379 + k * 0.012, 2, fill=NAVY_DARK)
    rrect(d, 0.42, 0.930, 0.58, 0.965, 8, fill=NAVY_DARK)           # the cover's catch
    return im


def side_texture():
    """Across the side, front to back: the silver frame, a dark seam, then the navy back half."""
    im = Image.new('RGB', (64, 64), NAVY)
    d = ImageDraw.Draw(im)
    d.rectangle([0, 0, 63, 26], fill=SILVER)
    d.rectangle([0, 0, 63, 2], fill=SILVER_DARK)
    d.rectangle([0, 27, 63, 29], fill=NAVY_DARK)
    return im


def png(im):
    b = io.BytesIO()
    im.save(b, 'PNG')
    return b.getvalue()


def build(path):
    out = outline_points()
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
        U += [(0.1, 0), (0.9, 0), (0.9, 1), (0.1, 1)]
        t = [k, k + 1, k + 2, k, k + 2, k + 3]
        # facing outward: check the winding against the normal
        p0, p1, p2 = np.array(P[k]), np.array(P[k + 1]), np.array(P[k + 2])
        if np.dot(np.cross(p1 - p0, p2 - p0), (nx, ny, 0)) < 0:
            t = [k, k + 2, k + 1, k, k + 3, k + 2]
        I += t
    prims.append((P, N, U, I, 2))

    images = [png(front_texture(out)), png(back_texture(out)), png(side_texture())]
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
    plastic = {'metallicFactor': 0.0, 'roughnessFactor': 0.45}
    js = {'asset': {'version': '2.0', 'generator': 'q2-emuhub tools/j2me-glb.py'},
          'scene': 0, 'scenes': [{'nodes': [0]}], 'nodes': [{'mesh': 0, 'name': 'J2MEPhone'}],
          'meshes': [{'primitives': meshes_prims}],
          'materials': [{'name': 'front', 'pbrMetallicRoughness': {**plastic, 'baseColorTexture': {'index': 0}}},
                        {'name': 'back', 'pbrMetallicRoughness': {**plastic, 'baseColorTexture': {'index': 1}}},
                        {'name': 'side', 'pbrMetallicRoughness': {**plastic, 'baseColorTexture': {'index': 2}}}],
          'textures': [{'source': 0}, {'source': 1}, {'source': 2}],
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
