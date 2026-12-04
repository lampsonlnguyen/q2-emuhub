#!/usr/bin/env python3
"""Convert a GLB model into a small .q2m file that the Q2 draws live.

    python3 glb2q2m.py console.glb console.q2m [--tris 4000] [--tex 128] [--rotate-x 90] [--rotate-z 90]
                       [--label "PlayStation" --font Ronaldo.ttf [--label-px 28]] [--only N64,cartridge]
                       [--brighten 2.5] [--saturate 1.6]

Needs numpy and Pillow. The mesh is simplified by vertex clustering to about --tris triangles (what the Q2's
cell grid can show; 0 keeps every triangle), textures are cut to --tex pixels, and a texture that is one
colour becomes that colour. The model is centred and scaled to radius 1 the way Q2 ASCII Lab does it.

.q2m, little-endian:
  'Q2M2', u32 verts, u32 tris, u16 materials, u16 0
  materials (20 bytes): u16 texW, texH, u32 firstTri, u32 triCount, u16 colours, u8 roughness, u8 metalness,
                        u8 alphaMode (0 opaque, 1 mask, 2 blend), u8 alphaCutoff, u8 hasAlpha, u8 doubleSided
  (each texture, after all tables: its palette of sRGB RGB888 colours, texW*texH u8 indices,
   then, with hasAlpha, texW*texH u8 alpha)
  verts (14 bytes): i16 x, y, z (1/32767), i8 nx, ny, nz, u8 0, i16 u, v (1/2048)
  tris:  u16 a, b, c
  textures, in material order
  optional label: 'LBL1', u16 w, h, then w*h u8 coverage (the console's name, drawn with --font; every label
  of one size has the same height and baseline, so they line up)
"""
import io, json, math, struct, sys
import numpy as np
from PIL import Image

CT = {5120: np.int8, 5121: np.uint8, 5122: np.int16, 5123: np.uint16, 5125: np.uint32, 5126: np.float32}
NC = {'SCALAR': 1, 'VEC2': 2, 'VEC3': 3, 'VEC4': 4, 'MAT4': 16}

def load_glb(path):
    b = open(path, 'rb').read()
    if b[:4] != b'glTF':
        sys.exit('not a GLB file')
    off, js, binc = 12, None, b''
    while off < len(b):
        ln, kind = struct.unpack_from('<I4s', b, off)
        chunk = b[off + 8:off + 8 + ln]
        if kind == b'JSON': js = json.loads(chunk)
        elif kind == b'BIN\0': binc = chunk
        off += 8 + ln
    return js, binc

def accessor(js, binc, i):
    a = js['accessors'][i]
    dt, n, cnt = np.dtype(CT[a['componentType']]), NC[a['type']], a['count']
    if 'bufferView' not in a:
        return np.zeros((cnt, n), np.float32)
    bv = js['bufferViews'][a['bufferView']]
    start = bv.get('byteOffset', 0) + a.get('byteOffset', 0)
    stride = bv.get('byteStride') or dt.itemsize * n
    raw = np.frombuffer(binc, np.uint8, count=stride * (cnt - 1) + dt.itemsize * n, offset=start)
    rows = np.lib.stride_tricks.as_strided(raw, (cnt, dt.itemsize * n), (stride, 1)).copy()
    out = rows.view(dt).reshape(cnt, n).astype(np.float32)
    if a.get('normalized'):
        out /= float(np.iinfo(dt).max)
    return out

def node_matrix(nd):
    if 'matrix' in nd:
        return np.array(nd['matrix'], np.float64).reshape(4, 4).T
    t = nd.get('translation', [0, 0, 0]); r = nd.get('rotation', [0, 0, 0, 1]); s = nd.get('scale', [1, 1, 1])
    x, y, z, w = r
    R = np.array([[1 - 2 * (y * y + z * z), 2 * (x * y - z * w), 2 * (x * z + y * w)],
                  [2 * (x * y + z * w), 1 - 2 * (x * x + z * z), 2 * (y * z - x * w)],
                  [2 * (x * z - y * w), 2 * (y * z + x * w), 1 - 2 * (x * x + y * y)]])
    M = np.eye(4); M[:3, :3] = R * np.array(s); M[:3, 3] = t
    return M

def image_of(js, binc, tex_index, mode='RGB'):
    src = js['textures'][tex_index].get('source')
    if src is None:
        return None
    im = js['images'][src]
    if 'bufferView' in im:
        bv = js['bufferViews'][im['bufferView']]
        data = binc[bv.get('byteOffset', 0):bv.get('byteOffset', 0) + bv['byteLength']]
    elif im.get('uri', '').startswith('data:'):
        import base64
        data = base64.b64decode(im['uri'].split(',', 1)[1])
    else:
        print(f'  texture {im.get("uri")} is a separate file: using the material colour', file=sys.stderr)
        return None
    return Image.open(io.BytesIO(data)).convert(mode)

def spec_gloss(m):
    """KHR_materials_pbrSpecularGlossiness (older exporters): its diffuse as the base colour, its
    glossiness as smoothness, no metal"""
    sg = m.get('extensions', {}).get('KHR_materials_pbrSpecularGlossiness')
    if sg is None or 'pbrMetallicRoughness' in m:
        return None
    pbr = {'baseColorFactor': sg.get('diffuseFactor', [1, 1, 1, 1]), 'metallicFactor': 0.0,
           'roughnessFactor': 1.0 - sg.get('glossinessFactor', 1.0)}
    if 'diffuseTexture' in sg:
        pbr['baseColorTexture'] = sg['diffuseTexture']
    return pbr

def material_props(js, binc, mi):
    """roughness, metalness 0-255: factor times the metallicRoughness texture's mean (G, B)."""
    if isinstance(mi, tuple): mi = mi[0]
    m = js['materials'][mi] if mi is not None and 'materials' in js else {}
    pbr = spec_gloss(m) or m.get('pbrMetallicRoughness', {})
    r, mt = pbr.get('roughnessFactor', 1.0), pbr.get('metallicFactor', 1.0 if m else 0.0)
    if 'metallicRoughnessTexture' in pbr:
        img = image_of(js, binc, pbr['metallicRoughnessTexture']['index'])
        if img is not None:
            a = np.asarray(img, np.float64) / 255
            r *= a[..., 1].mean(); mt *= a[..., 2].mean()
    return int(round(np.clip(r, 0, 1) * 255)), int(round(np.clip(mt, 0, 1) * 255))

def material_texture(js, binc, mi, tex_px, brighten=1.0, saturate=1.0):
    """sRGB texels (h, w, 3) and alpha (h, w) or None, for a material: base colour texture times its factor,
    as three.js combines them (texture decoded to linear, times the linear factor). Alpha is kept for
    MASK and BLEND materials only, as three.js ignores it on opaque ones."""
    vcol = None
    if isinstance(mi, tuple): mi, vcol = mi   # a vertex colour (linear), times the material's, as three.js does
    m = js['materials'][mi] if mi is not None and 'materials' in js else {}
    pbr = spec_gloss(m) or m.get('pbrMetallicRoughness', {})
    fa = pbr.get('baseColorFactor', [1, 1, 1, 1])
    f = np.array(fa[:3], np.float64)
    if vcol is not None: f = f * np.array(vcol, np.float64) / 255
    want_alpha = m.get('alphaMode', 'OPAQUE') != 'OPAQUE'
    img = image_of(js, binc, pbr['baseColorTexture']['index'], 'RGBA') if 'baseColorTexture' in pbr else None
    lin = lambda c: np.where(c <= .04045, c / 12.92, ((c + .055) / 1.055) ** 2.4)
    enc = lambda c: np.where(c <= .0031308, c * 12.92, 1.055 * np.maximum(c, 0) ** (1 / 2.4) - .055)
    if img is None:
        a = np.ones((1, 1, 4))
    else:
        raw = np.asarray(img, np.float64) / 255
        a = np.concatenate([lin(raw[..., :3]), raw[..., 3:]], -1)
        if not want_alpha:
            a[..., 3] = 1
        if a.reshape(-1, 4).std(0).max() < 1e-3:   # one colour
            a = a.reshape(-1, 4).mean(0).reshape(1, 1, 4)
        else:
            w, h = img.size
            k = min(1, tex_px / max(w, h))
            if k < 1:   # shrink in linear light, as a GPU's mipmaps do
                size = (max(1, round(w * k)), max(1, round(h * k)))
                a = np.stack([np.asarray(Image.fromarray(np.float32(a[..., c]), 'F').resize(size, Image.BOX))
                              for c in range(4)], -1)
    c = a[..., :3] * f * brighten   # --brighten: a dark console's colours lifted (in linear light)
    if saturate != 1:              # --saturate: colours pushed away from their grey
        y = (c * np.array([0.2126, 0.7152, 0.0722])).sum(-1, keepdims=True)
        c = y + (c - y) * saturate
    rgb = np.uint8(np.round(enc(np.clip(c, 0, 1)) * 255))
    al = np.clip(a[..., 3] * fa[3], 0, 1)
    return rgb, (np.uint8(np.round(al * 255)) if want_alpha else None)

def simplify(P, N, U, T, M, target):
    """Vertex clustering: merge vertices that share a grid cell, a material, a normal direction and a UV patch."""
    if target <= 0 or len(T) <= target:
        return P, N, U, T, M
    best = None
    lo, hi = 8, 512
    while lo <= hi:
        g = (lo + hi) // 2
        r = cluster(P, N, U, T, M, g)
        if len(r[3]) <= target:
            best, lo = r, g + 1
        else:
            hi = g - 1
    return best or cluster(P, N, U, T, M, 8)

def cluster(P, N, U, T, M, g):
    vm = np.zeros(len(P), np.int64)
    vm[T.reshape(-1)] = np.repeat(M, 3)          # a vertex's material
    cell = np.floor((P + 1) * 0.5 * g).astype(np.int64).clip(0, g - 1)
    nb = np.round(N * 1.2).astype(np.int64) + 1  # 27 normal directions keep hard edges hard
    ub = np.floor(U * 4).astype(np.int64)        # UV patches keep texture seams
    key = np.stack([cell[:, 0], cell[:, 1], cell[:, 2], nb[:, 0], nb[:, 1], nb[:, 2], ub[:, 0], ub[:, 1], vm], 1)
    _, inv = np.unique(key, axis=0, return_inverse=True)
    inv = inv.reshape(-1)
    k = inv.max() + 1
    cnt = np.bincount(inv, minlength=k)[:, None]
    avg = lambda A: np.stack([np.bincount(inv, A[:, c], k) for c in range(A.shape[1])], 1) / cnt
    P2, U2, N2 = avg(P), avg(U), avg(N)
    N2 /= np.maximum(np.linalg.norm(N2, axis=1, keepdims=True), 1e-9)
    T2 = inv[T]
    ok = (T2[:, 0] != T2[:, 1]) & (T2[:, 1] != T2[:, 2]) & (T2[:, 0] != T2[:, 2])
    T2, M2 = T2[ok], M[ok]
    s = np.sort(T2, 1)
    _, first = np.unique(np.concatenate([s, M2[:, None]], 1), axis=0, return_index=True)
    first.sort()
    return P2, N2, U2, T2[first], M2[first]

def rot(axis, deg):
    c, s = math.cos(math.radians(deg)), math.sin(math.radians(deg))
    if axis == 'x': return np.array([[1, 0, 0], [0, c, -s], [0, s, c]])
    return np.array([[c, -s, 0], [s, c, 0], [0, 0, 1]])

def main(argv):
    vals = {argv[i + 1] for i, a in enumerate(argv[:-1]) if a in ('--label', '--font', '--label-px', '--tris', '--tex', '--rotate-x', '--rotate-z', '--only', '--brighten', '--saturate')}
    args = [a for a in argv if not a.startswith('--') and a not in vals]
    opt = lambda k, d: float(argv[argv.index(k) + 1]) if k in argv else d
    sopt = lambda k: argv[argv.index(k) + 1] if k in argv else None
    if len(args) < 2:
        sys.exit(__doc__)
    tris_target, tex_px = int(opt('--tris', 4000)), int(opt('--tex', 128))
    js, binc = load_glb(args[0])
    if 'KHR_draco_mesh_compression' in js.get('extensionsUsed', []) or 'EXT_meshopt_compression' in js.get('extensionsUsed', []):
        sys.exit('This GLB has compressed meshes (Draco or meshopt). Re-export it uncompressed, '
                 'for example with: npx gltf-transform copy in.glb out.glb (or Blender: export with compression off).')
    Ps, Ns, Us, Ts, Ms, mats = [], [], [], [], [], {}
    base = 0

    only = set(filter(None, (sopt('--only') or '').split(',')))   # keep just these parts (node names) and what is under them

    def walk(ni, parent, keep):
        nonlocal base
        nd = js['nodes'][ni]
        W = parent @ node_matrix(nd)
        keep = keep or nd.get('name') in only
        if 'mesh' in nd and keep:
            for pr in js['meshes'][nd['mesh']]['primitives']:
                if pr.get('mode', 4) != 4:
                    continue
                at = pr['attributes']
                p = accessor(js, binc, at['POSITION'])[:, :3].astype(np.float64)
                n = accessor(js, binc, at['NORMAL'])[:, :3].astype(np.float64) if 'NORMAL' in at else None
                u = accessor(js, binc, at['TEXCOORD_0'])[:, :2].astype(np.float64) if 'TEXCOORD_0' in at else np.zeros((len(p), 2))
                idx = accessor(js, binc, pr['indices'])[:, 0].astype(np.int64) if 'indices' in pr else np.arange(len(p))
                t = idx.reshape(-1, 3)
                p = p @ W[:3, :3].T + W[:3, 3]
                if n is None:   # flat normals from the faces
                    fn = np.cross(p[t[:, 1]] - p[t[:, 0]], p[t[:, 2]] - p[t[:, 0]])
                    n = np.zeros_like(p); np.add.at(n, t.reshape(-1), np.repeat(fn, 3, 0))
                else:
                    n = n @ np.linalg.inv(W[:3, :3])   # normals: inverse transpose, as row vectors
                n /= np.maximum(np.linalg.norm(n, axis=1, keepdims=True), 1e-9)
                mi = pr.get('material')
                if 'COLOR_0' in at:   # vertex colours: a material for each colour its triangles have
                    vc = accessor(js, binc, at['COLOR_0'])[:, :3].astype(np.float64)
                    if vc.max() > 1.5: vc = vc / (255 if vc.max() < 256 else 65535)   # normalized integers
                    tc = np.round(vc[t].mean(1) * 255).astype(int)
                    keys = [(mi, tuple(c)) for c in tc]
                else:
                    keys = [mi] * len(t)
                for k in keys:
                    if k not in mats:
                        mats[k] = len(mats)
                Ps.append(p); Ns.append(n); Us.append(u); Ts.append(t + base); Ms.append(np.array([mats[k] for k in keys]))
                base += len(p)
        for c in nd.get('children', []):
            walk(c, W, keep)

    scene = js['scenes'][js.get('scene', 0)] if 'scenes' in js else {'nodes': list(range(len(js['nodes'])))}
    for ni in scene['nodes']:
        walk(ni, np.eye(4), not only)
    if not Ps:
        sys.exit('no triangles in that file' + (' under ' + ', '.join(sorted(only)) if only else ''))
    P, N, U, T, M = (np.concatenate(x) for x in (Ps, Ns, Us, Ts, Ms))
    R = np.eye(3)
    if '--rotate-x' in argv: R = rot('x', opt('--rotate-x', 0)) @ R
    if '--rotate-z' in argv: R = rot('z', opt('--rotate-z', 0)) @ R
    # Q2 ASCII Lab: centre on the bounding box, scale by the box's bounding sphere (half its diagonal)
    lo, hi = P.min(0), P.max(0)
    P = (P - (lo + hi) / 2) / (np.linalg.norm(hi - lo) / 2)
    P, N = P @ R.T, N @ R.T
    n0 = len(T)
    if n0 == 0 or not np.isfinite(P).all():
        sys.exit('no usable triangles in that file')
    P, N, U, T, M = simplify(P, N, U, T, M, tris_target)
    if len(T) < min(n0, 200):
        sys.exit(f'simplifying left only {len(T)} triangles: try a higher --tris, or --tris 0')
    if len(P) > 65535:
        sys.exit(f'{len(P)} vertices left: use a lower --tris')
    order = np.argsort(M, kind='stable')
    T, M = T[order], M[order]
    texa = [material_texture(js, binc, mi, tex_px, opt('--brighten', 1.0), opt('--saturate', 1.0)) for mi in mats]
    texs, alphas = [t for t, _ in texa], [a for _, a in texa]
    props = [material_props(js, binc, mi) for mi in mats]
    def mode(mi):
        if isinstance(mi, tuple): mi = mi[0]
        m = js['materials'][mi] if mi is not None and 'materials' in js else {}
        am = {'OPAQUE': 0, 'MASK': 1, 'BLEND': 2}.get(m.get('alphaMode', 'OPAQUE'), 0)
        return am, int(round(np.clip(m.get('alphaCutoff', 0.5), 0, 1) * 255)), int(bool(m.get('doubleSided', False)))
    modes = [mode(mi) for mi in mats]
    pals = []
    for tx in texs:   # 256-colour palette: a quarter of the size, nothing lost at the Q2's cell size
        q = Image.fromarray(tx, 'RGB').quantize(256, Image.Quantize.MEDIANCUT, dither=Image.Dither.NONE)
        pal = np.array(q.getpalette()[:3 * (int(np.asarray(q).max()) + 1)], np.uint8)
        pals.append((pal, np.asarray(q, np.uint8)))
    head = b'Q2M2' + struct.pack('<IIHH', len(P), len(T), len(texs), 0)
    for i, tx in enumerate(texs):
        first = int(np.searchsorted(M, i)); cnt = int((M == i).sum())
        head += struct.pack('<HHIIHBBBBBB', tx.shape[1], tx.shape[0], first, cnt, len(pals[i][0]) // 3, *props[i],
                            modes[i][0], modes[i][1], int(alphas[i] is not None), modes[i][2])
    V = np.zeros(len(P), [('p', '<i2', 3), ('n', 'i1', 3), ('z', 'u1'), ('u', '<i2', 2)])
    V['p'] = np.round(np.clip(P, -1, 1) * 32767)
    V['n'] = np.round(np.clip(N, -1, 1) * 127)
    V['u'] = np.round(np.clip(U, -15.99, 15.99) * 2048)
    body = V.tobytes() + T.astype('<u2').tobytes() + b''.join(pal.tobytes() + ix.tobytes() + (alphas[i].tobytes() if alphas[i] is not None else b'') for i, (pal, ix) in enumerate(pals))
    label = sopt('--label')
    if label:
        font = sopt('--font')
        if not font:
            sys.exit('--label needs --font (a .ttf or .otf file)')
        from PIL import ImageFont, ImageDraw
        f = ImageFont.truetype(font, int(opt('--label-px', 28)))
        asc, desc = f.getmetrics()
        x0, _, x1, _ = f.getbbox(label)
        im = Image.new('L', (x1 - x0 + 2, asc + desc), 0)
        ImageDraw.Draw(im).text((1 - x0, 0), label, font=f, fill=255)
        if im.width > 375:
            sys.exit(f'label is {im.width} px wide, wider than the screen: use a smaller --label-px')
        body += b'LBL1' + struct.pack('<HH', im.width, im.height) + im.tobytes()
    open(args[1], 'wb').write(head + body)
    print(f'{args[1]}: {n0} -> {len(T)} triangles, {len(P)} vertices, {len(texs)} materials '
          f'({", ".join(f"{t.shape[1]}x{t.shape[0]}" for t in texs)}), {len(head) + len(body) // 1} bytes')

if __name__ == '__main__':
    main(sys.argv[1:])
