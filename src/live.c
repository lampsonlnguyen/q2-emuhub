/* Live ASCII renderer. Each step mirrors Q2 ASCII Lab (q2-ascii-lab/index.html):
 *   camera()   -> camera setup below          (same fit, zoom, near/far)
 *   three.js   -> raster()                    (DoubleSide, depth test, Lambert / Standard diffuse, normals, depth)
 *   convert()  -> cells() and paint()         (sampling, sRGB per cell, tone, edges, glyphs, blend)
 * The model is drawn at the cell grid's sample size (cols*ss x rows*ss), never at screen size, which is
 * what makes it cheap enough for the Q2. */
#include "live.h"
#include "fmath.h"

static float srgb_to_lin(float c) { return c <= 0.04045f ? c / 12.92f : f_pow((c + 0.055f) / 1.055f, 2.4f); }
static unsigned u16le(const uint8_t *p) { return p[0] | p[1] << 8; }
static uint32_t u32le(const uint8_t *p) { return p[0] | p[1] << 8 | p[2] << 16 | (uint32_t)p[3] << 24; }
static float f32le(const uint8_t *p) { union { uint32_t u; float f; } x = { u32le(p) }; return x.f; }

const char *look_parse(look_t *l, const uint8_t *b, uint32_t len)
{
    if (len < 80 || b[0] != 'Q' || b[1] != '2' || b[2] != 'L' || b[3] != '1') return "not a look.q2l file";
    l->cols = u16le(b + 4); l->rows = u16le(b + 6); l->cw = u16le(b + 8); l->ch = u16le(b + 10);
    l->x = u16le(b + 12); l->y = u16le(b + 14);
    l->nglyph = b[16]; l->shade = b[17]; l->sample = b[18]; l->ss = b[19];
    l->invert = b[20]; l->edges = b[21]; l->set_color = b[22]; l->greyscale = b[23]; l->fill = b[24]; l->spin = b[25];
    for (int i = 0; i < 3; i++) { l->color[i] = b[28 + i] / 255.f; l->bg[i] = b[31 + i] / 255.f; }
    float *f[14] = { &l->exposure, &l->contrast, &l->gamma, &l->edge_thr, &l->speed, &l->tilt, &l->bob, &l->fov,
                     &l->zoom, &l->off_y, &l->light_az, &l->light_el, &l->ambient, &l->light };
    for (int i = 0; i < 14; i++) *f[i] = f32le(b + 36 + 4 * i);
    if (!l->cols || !l->rows || !l->cw || !l->ch || l->nglyph < 5 || l->ss < 1 || l->ss > 4) return "bad look";
    if (l->x + l->cols * l->cw > VIEW_W || l->y + l->rows * l->ch > VIEW_H) return "look's grid is larger than the screen";
    if (len < 92 + (uint32_t)l->nglyph * l->cw * l->ch) return "look file is cut short";
    l->masks = b + 92;
    uint32_t end = 92 + (uint32_t)l->nglyph * l->cw * l->ch;
    l->has_backdrop = len >= end + 4 && b[end];
    for (int i = 0; i < 3; i++) l->backdrop[i] = l->has_backdrop ? b[end + 1 + i] / 255.f : 0;
    return 0;
}

const char *model_parse(model_t *m, const uint8_t *b, uint32_t len, alloc_fn alloc)
{
    if (len < 16 || b[0] != 'Q' || b[1] != '2' || b[2] != 'M' || b[3] != '2') return "not a .q2m model (convert it again with tools/glb2q2m.py)";
    m->nv = (int)u32le(b + 4); m->nt = (int)u32le(b + 8); m->nm = u16le(b + 12);
    uint32_t off = 16 + 20u * m->nm, vbytes = 14u * m->nv, tbytes = 6u * m->nt;
    if (!m->nv || !m->nt || !m->nm || len < off + vbytes + tbytes) return "model file is cut short";
    m->v = alloc(4u * 8 * m->nv);
    m->m = alloc(sizeof(mat_t) * m->nm);
    if (!m->v || !m->m) return "not enough memory for the model";
    const uint8_t *v = b + off;
    for (int i = 0; i < m->nv; i++, v += 14) {
        float *o = m->v + 8 * i;
        for (int k = 0; k < 3; k++) o[k] = (int16_t)u16le(v + 2 * k) / 32767.f;
        for (int k = 0; k < 3; k++) o[3 + k] = (int8_t)v[6 + k] / 127.f;
        o[6] = (int16_t)u16le(v + 10) / 2048.f; o[7] = (int16_t)u16le(v + 12) / 2048.f;
    }
    m->t = b + off + vbytes;
    uint32_t tex = off + vbytes + tbytes;
    for (int i = 0; i < m->nm; i++) {
        const uint8_t *h = b + 16 + 20 * i;
        mat_t *mt = &m->m[i];
        mt->w = u16le(h); mt->h = u16le(h + 2); mt->first = (int)u32le(h + 4); mt->count = (int)u32le(h + 8);
        int nc = u16le(h + 12);
        mt->rough = h[14] / 255.f; mt->metal = h[15] / 255.f;
        mt->alpha_mode = h[16] > 2 ? 0 : h[16]; mt->cutoff = h[17] / 255.f; mt->double_sided = h[19];
        int has_alpha = h[18];
        if (!mt->w || !mt->h || nc < 1 || nc > 256 || mt->first + mt->count > m->nt) return "bad material";
        uint32_t texels = (uint32_t)mt->w * mt->h;
        if (len < tex + 3u * nc + texels * (has_alpha ? 2 : 1)) return "model textures are cut short";
        for (int c = 0; c < nc; c++)
            for (int k = 0; k < 3; k++) mt->pal[c][k] = srgb_to_lin(b[tex + 3 * c + k] / 255.f);
        mt->ix = b + tex + 3 * nc;
        mt->al = has_alpha ? mt->ix + texels : 0;
        tex += 3u * nc + texels * (has_alpha ? 2 : 1);
    }
    m->label = 0; m->label_w = m->label_h = 0;
    if (len >= tex + 8 && b[tex] == 'L' && b[tex + 1] == 'B' && b[tex + 2] == 'L' && b[tex + 3] == '1') {
        int w = u16le(b + tex + 4), h = u16le(b + tex + 6);
        if (w > 0 && h > 0 && w <= VIEW_W && h <= VIEW_H && len >= tex + 8 + (uint32_t)w * h) {
            m->label = b + tex + 8; m->label_w = w; m->label_h = h;
        }
    }
    for (int i = 0; i < 3 * m->nt; i++) if ((int)u16le(m->t + 2 * i) >= m->nv) return "bad triangle";
    m->vm = alloc(m->nv);
    if (!m->vm) return "not enough memory for the model";
    m->fit = 1; m->fit_dy = 0;
    for (int i = 0; i < m->nm; i++)
        for (int t = m->m[i].first; t < m->m[i].first + m->m[i].count; t++)
            for (int k = 0; k < 3; k++) m->vm[u16le(m->t + 6 * t + 2 * k)] = (uint8_t)i;
    return 0;
}

#define VS 12   /* per vertex scratch: sx sy z | colour or irradiance r g b (front) | the same from behind | specular front, back | spare */

const char *live_buf_init(live_buf_t *b, const look_t *l, const model_t *m, alloc_fn alloc)
{
    int n = l->cols * l->rows;
    b->W = l->cols * l->ss; b->H = l->rows * l->ss;
    unsigned s = (unsigned)b->W * b->H;
    b->rgb = alloc(3 * s); b->z = alloc(4 * s); b->cov = alloc(s);
    for (int k = 0; k < 2; k++) { b->bx0[k] = 0; b->by0[k] = 0; b->bx1[k] = b->W - 1; b->by1[k] = b->H - 1; }
    b->cr = alloc(4 * n); b->cg = alloc(4 * n); b->cb = alloc(4 * n); b->ca = alloc(4 * n); b->cy = alloc(4 * n);
    b->vs = alloc(4u * VS * m->nv); b->nv_cap = m->nv;
    if (!b->rgb || !b->z || !b->cov || !b->cr || !b->cg || !b->cb || !b->ca || !b->cy || !b->vs) return "not enough memory";
    for (int i = 0; i < 256; i++) b->dec_lut[i] = srgb_to_lin(i / 255.f);
    for (int i = 0; i <= 4096; i++) {
        float v = i / 4096.f;
        b->srgb_lut[i] = v <= 0.0031308f ? 12.92f * v : 1.055f * f_pow(v, 1 / 2.4f) - 0.055f;
        b->enc8[i] = (uint8_t)(b->srgb_lut[i] * 255 + 0.5f);   /* the same value, as the 8 bits stored */
    }
    b->gamma_for = -1;
    return 0;
}

/* three.js's direct specular for MeshStandardMaterial (BRDF_GGX, F_Schlick, V_GGX_SmithCorrelated, D_GGX) */
static float ggx(const float N[3], const float L[3], const float V[3], float rough, float f0)
{
    float r = f_min(1, f_max(rough, 0.0525f)), a = r * r, a2 = a * a;
    float H[3] = { L[0] + V[0], L[1] + V[1], L[2] + V[2] }, hl = f_sqrt(H[0] * H[0] + H[1] * H[1] + H[2] * H[2]);
    if (hl <= 0) return 0;
    for (int k = 0; k < 3; k++) H[k] /= hl;
    float nl = f_clamp01(N[0] * L[0] + N[1] * L[1] + N[2] * L[2]), nv = f_clamp01(N[0] * V[0] + N[1] * V[1] + N[2] * V[2]);
    float nh = f_clamp01(N[0] * H[0] + N[1] * H[1] + N[2] * H[2]), vh = f_clamp01(V[0] * H[0] + V[1] * H[1] + V[2] * H[2]);
    float fr = f_exp((-5.55473f * vh - 6.98316f) * vh * 0.69314718f), F = f0 * (1 - fr) + fr;
    float gv = nl * f_sqrt(nv * nv * (1 - a2) + a2), gl = nv * f_sqrt(nl * nl * (1 - a2) + a2);
    float Vis = 0.5f / f_max(gv + gl, 1e-6f), den = nh * nh * (a2 - 1) + 1, D = a2 / (PI_F * den * den);
    return nl * F * Vis * D;
}

static inline float srgb(const live_buf_t *b, float v) { int i = (int)(f_clamp01(v) * 4096 + 0.5f); return b->srgb_lut[i]; }

/* ---------- the render: what three.js draws into the Lab's render target ---------- */

enum { PX_NORMAL, PX_DEPTH, PX_CLAY, PX_FLAT, PX_TEX, PX_TEXA };   /* the pixel loop's kinds of shading */
typedef struct {
    live_buf_t *b;
    const mat_t *mt;
    const float *flat, *A, *B, *C;
    int mask, W, x0, x1, y0, y1;
    float ia, w0dx, w1dx, zc, zA, zB, cC, cA, cB, gC, gA, gB, bC, bA, bB, sC, sA, sB, uC, uA, uB, vC, vA, vB;
} tri_t;

/* x where a + d * (x - x0) crosses 0, kept as a range of x that can be inside: [*lo, *hi] */
static inline void span_limit(float a, float d, int x0, int *lo, int *hi)
{
    if (d > 0) {        /* rising: inside from the crossing on */
        float x = x0 + (-a) / d;
        int xi = x < -1e6f ? -1000000 : x > 1e6f ? 1000000 : (int)f_floor(x) - 1;   /* a sample of margin */
        if (xi > *lo) *lo = xi;
    } else if (d < 0) { /* falling: inside up to the crossing */
        float x = x0 + a / (-d);
        int xi = x < -1e6f ? -1000000 : x > 1e6f ? 1000000 : (int)f_floor(x) + 2;
        if (xi < *hi) *hi = xi;
    } else if (a < -1e-6f) *hi = *lo - 1;   /* never inside */
}

/* A triangle's samples, row by row. Each row's weights start from the row's own exact value (so a band
 * starting mid-triangle draws as one pass over the screen would) and are stepped along it; only the
 * stretch of the row the triangle can cover is visited (worked out from the weights, with a sample's
 * margin, and every sample in it still tested as before). */
static inline __attribute__((always_inline)) void tri_rows(const tri_t *T, const int mode, const int blend)
{
    live_buf_t *b = T->b;
    const mat_t *mt = T->mt;
    const float *A = T->A, *B = T->B, *C = T->C, ia = T->ia, w0dx = T->w0dx, w1dx = T->w1dx;
    const float px = T->x0 + 0.5f;
    const uint8_t *enc8 = b->enc8;
    uint8_t *rgb = b->rgb;
    for (int y = T->y0; y <= T->y1; y++) {
        const float pyc = y + 0.5f;
        const float r0 = ((B[0] - px) * (C[1] - pyc) - (C[0] - px) * (B[1] - pyc)) * ia;
        const float r1 = ((C[0] - px) * (A[1] - pyc) - (A[0] - px) * (C[1] - pyc)) * ia;
        int lo = T->x0, hi = T->x1;
        span_limit(r0, w0dx, T->x0, &lo, &hi);
        span_limit(r1, w1dx, T->x0, &lo, &hi);
        span_limit(1 - r0 - r1, -(w0dx + w1dx), T->x0, &lo, &hi);
        if (lo < T->x0) lo = T->x0;
        if (hi > T->x1) hi = T->x1;
        if (hi < lo) continue;
        float w0 = r0, w1 = r1;
        for (int x = T->x0; x < lo; x++) w0 += w0dx, w1 += w1dx;   /* stepped, as the whole row would be */
        const int row = y * T->W;
        for (int x = lo; x <= hi; x++, w0 += w0dx, w1 += w1dx) {
            if (w0 < 0 || w1 < 0 || w0 + w1 > 1) continue;
            float zn = T->zc + w0 * T->zA + w1 * T->zB;
            int p = row + x;
            if (zn > b->z[p] || zn < -1 || zn > 1) continue;
            float r, g, bl, alpha = 1;
            if (mode == PX_NORMAL) { r = T->cC + w0 * T->cA + w1 * T->cB; g = T->gC + w0 * T->gA + w1 * T->gB; bl = T->bC + w0 * T->bA + w1 * T->bB; }
            else if (mode == PX_DEPTH) r = g = bl = 0.5f - 0.5f * zn;   /* MeshDepthMaterial: 1 - gl_FragCoord.z */
            else {
                float I = T->cC + w0 * T->cA + w1 * T->cB;
                if (mode == PX_CLAY) r = g = bl = I;                     /* white clay */
                else {
                    const float *c = T->flat;
                    if (mode == PX_TEX || mode == PX_TEXA) {
                        float u = T->uC + w0 * T->uA + w1 * T->uB, v = T->vC + w0 * T->vA + w1 * T->vB;
                        u -= f_floor(u); v -= f_floor(v);
                        int tx = (int)(u * mt->w), ty = (int)(v * mt->h);
                        if (tx >= mt->w) tx = mt->w - 1;
                        if (ty >= mt->h) ty = mt->h - 1;
                        int ti2 = ty * mt->w + tx;
                        c = mt->pal[mt->ix[ti2]];
                        if (mode == PX_TEXA) {
                            alpha = mt->al[ti2] / 255.f;
                            if (T->mask && alpha < mt->cutoff) continue;   /* alphaTest: discarded, no depth */
                        }
                    }
                    float s = T->sC + w0 * T->sA + w1 * T->sB;
                    r = c[0] * I + s; g = c[1] * I + s; bl = c[2] * I + s;
                }
            }
            b->z[p] = zn;
            uint8_t *dpx = rgb + 3 * p;
            if (blend) {   /* SRC_ALPHA, ONE_MINUS_SRC_ALPHA in linear light (sRGB target); alpha ONE, ONE_MINUS_SRC_ALPHA */
                float ia2 = 1 - alpha;
                r = f_clamp01(r) * alpha + b->dec_lut[dpx[0]] * ia2;
                g = f_clamp01(g) * alpha + b->dec_lut[dpx[1]] * ia2;
                bl = f_clamp01(bl) * alpha + b->dec_lut[dpx[2]] * ia2;
                b->cov[p] = (uint8_t)(alpha * 255 + b->cov[p] * ia2 + 0.5f);
            } else b->cov[p] = 255;
            /* the Lab's render target is SRGB8_ALPHA8: each sample stored sRGB-encoded in 8 bits */
            dpx[0] = enc8[(int)(f_clamp01(r) * 4096 + 0.5f)];
            dpx[1] = enc8[(int)(f_clamp01(g) * 4096 + 0.5f)];
            dpx[2] = enc8[(int)(f_clamp01(bl) * 4096 + 0.5f)];
        }
    }
}

static void raster(live_buf_t *b, const look_t *l, const model_t *m, float yaw, float tilt, float py, int sx0, int sx1,
                   int part, int nparts)
{
    const int W = b->W, H = b->H;   /* only sample columns sx0 .. sx1 - 1 are drawn, and this part's band of rows */
    const int ys0 = l->rows * part / nparts * l->ss, ys1 = l->rows * (part + 1) / nparts * l->ss;
    const float fs = m->fit;
    const float aspect = (float)(l->cols * l->cw) / (l->rows * l->ch), fit = 1.12f * f_max(1, 1 / aspect);
    int ortho = l->fov < 1;
    float hh = 0, f = 0, d, n_, f_;
    if (ortho) { hh = fit / l->zoom; d = 5; n_ = 3.4f; f_ = 6.6f; }
    else {
        d = fit / f_tan(l->fov * PI_F / 360) / l->zoom + 0.4f;
        n_ = f_max(0.01f, d - 1.6f); f_ = d + 1.6f; f = 1 / f_tan(l->fov * PI_F / 360);
    }
    /* model: T(0, py, 0) * Rx(tilt) * Ry(yaw) */
    float cy = f_cos(yaw), sy = f_sin(yaw), cx = f_cos(tilt), sx = f_sin(tilt);
    float R[9] = { cy, 0, sy,  sx * sy, cx, -sx * cy,  -cx * sy, sx, cx * cy };
    float az = l->light_az * PI_F / 180, el = l->light_el * PI_F / 180;
    float L[3] = { f_sin(az) * f_cos(el), f_sin(el), f_cos(az) * f_cos(el) };
    float ll = f_sqrt(L[0] * L[0] + L[1] * L[1] + L[2] * L[2]); for (int k = 0; k < 3; k++) L[k] /= ll;
    const float amb = l->ambient * 2.5f, dir = 2.6f * l->light, inv_pi = 1 / PI_F;
    const int own = l->shade == 2;

    /* per vertex: position on screen, and the light both ways (a face seen from behind uses the flipped
     * normal, as three.js's DoubleSide does). Lit per vertex: against the Lab's bake this matched exactly
     * as well as lighting each pixel, at a fraction of the cost. */
    for (int i = m->nv * part / nparts; i < m->nv * (part + 1) / nparts; i++) {   /* each part, its share */
        const float *v = m->v + 8 * i;
        float *o = b->vs + VS * i;
        float wx = (R[0] * v[0] + R[1] * v[1] + R[2] * v[2]) * fs;
        float wy = (R[3] * v[0] + R[4] * v[1] + R[5] * v[2]) * fs + py;
        float wz = (R[6] * v[0] + R[7] * v[1] + R[8] * v[2]) * fs;
        float nx = R[0] * v[3] + R[1] * v[4] + R[2] * v[5];
        float ny = R[3] * v[3] + R[4] * v[4] + R[5] * v[5];
        float nz = R[6] * v[3] + R[7] * v[4] + R[8] * v[5];
        float zv = wz - d, xn, yn, zn;
        if (ortho) { xn = wx / (hh * aspect); yn = wy / hh; zn = (-2 * zv - (f_ + n_)) / (f_ - n_); }
        else {
            float w = -zv; if (w < 1e-4f) w = 1e-4f;
            float iw = 1 / w;
            xn = f / aspect * wx * iw; yn = f * wy * iw; zn = ((f_ + n_) / (f_ - n_) * zv + 2 * f_ * n_ / (f_ - n_)) * -iw;
        }
        o[0] = (xn + 1) * 0.5f * W; o[1] = (1 - yn) * 0.5f * H + m->fit_dy * H; o[2] = zn;
        float nl = f_sqrt(nx * nx + ny * ny + nz * nz); if (nl > 0) { nx /= nl; ny /= nl; nz /= nl; }
        if (l->shade == 0) {            /* MeshNormalMaterial: view normal * 0.5 + 0.5 */
            o[3] = nx * 0.5f + 0.5f; o[4] = ny * 0.5f + 0.5f; o[5] = nz * 0.5f + 0.5f;
            o[6] = 0.5f - nx * 0.5f; o[7] = 0.5f - ny * 0.5f; o[8] = 0.5f - nz * 0.5f;
        } else {
            float dl = nx * L[0] + ny * L[1] + nz * L[2];
            o[3] = (amb + dir * f_max(0, dl)) * inv_pi;      /* BRDF_Lambert: albedo / pi times irradiance */
            o[6] = (amb + dir * f_max(0, -dl)) * inv_pi;
            o[9] = o[10] = 0;
            if (own) {
                const mat_t *mt = &m->m[m->vm[i]];
                float V[3] = { 0, 0, 1 };
                if (!ortho) { V[0] = -wx; V[1] = -wy; V[2] = d - wz; float vl = f_sqrt(V[0] * V[0] + V[1] * V[1] + V[2] * V[2]); for (int k = 0; k < 3; k++) V[k] /= vl; }
                float f0 = 0.04f + 0.56f * mt->metal, Nf[3] = { nx, ny, nz }, Nb[3] = { -nx, -ny, -nz };
                o[3] *= 1 - mt->metal; o[6] *= 1 - mt->metal;
                o[9] = dir * ggx(Nf, L, V, mt->rough, f0);
                o[10] = dir * ggx(Nb, L, V, mt->rough, f0);
            }
        }
    }

    if (b->sync) b->sync();   /* every vertex is ready before any triangle is drawn */

    /* clear only what this band's last frame wrote */
    for (int y = b->by0[part] < ys0 ? ys0 : b->by0[part]; y <= b->by1[part] && y < ys1; y++) {
        int p = y * W + b->bx0[part], n = b->bx1[part] - b->bx0[part] + 1;
        for (int i = 0; i < n; i++) { b->z[p + i] = 2; b->cov[p + i] = 0; }
        uint8_t *c = b->rgb + 3 * p;
        for (int i = 0; i < 3 * n; i++) c[i] = 0;
    }
    int nbx0 = W, nby0 = H, nbx1 = -1, nby1 = -1;

    /* As three.js: opaque materials first, then transparent ones (blended, depth still written).
     * The Lab's other shadings replace every material with an opaque, double-sided one.
     * Opaque triangles facing the camera go before those facing away: what's behind then fails the
     * depth test before any shading (the same picture, depth decides; only exact ties could differ). */
    const int passes = own ? 3 : 2;   /* 0: opaque, facing; 1: opaque, facing away; 2: blended, in order */
    for (int pass = 0; pass < passes; pass++)
    for (int mi = 0; mi < m->nm; mi++) {
        const mat_t *mt = &m->m[mi];
        const int blend = own && mt->alpha_mode == 2, mask = own && mt->alpha_mode == 1, cull = own && !mt->double_sided;
        const int tex = own && (mt->w > 1 || mt->h > 1 || mt->al);
        if (blend != (pass == 2)) continue;
        const int mode = l->shade == 0 ? PX_NORMAL : l->shade == 3 ? PX_DEPTH : !own ? PX_CLAY : !tex ? PX_FLAT
                       : mt->al && (mask || blend) ? PX_TEXA : PX_TEX;
        tri_t T;
        T.b = b; T.mt = mt; T.flat = mt->pal[mt->ix[0]]; T.mask = mask; T.W = W;
        for (int ti = mt->first; ti < mt->first + mt->count; ti++) {
            const uint8_t *tp = m->t + 6 * ti;
            const int ia_ = u16le(tp), ib_ = u16le(tp + 2), ic_ = u16le(tp + 4);
            const float *A = b->vs + VS * ia_, *B = b->vs + VS * ib_, *C = b->vs + VS * ic_;
            float area = (B[0] - A[0]) * (C[1] - A[1]) - (C[0] - A[0]) * (B[1] - A[1]);
            if (area == 0) continue;
            int front = area < 0;            /* counter-clockwise with y up = front, as GL decides */
            if (cull && !front) continue;
            if (pass < 2 && front != (pass == 0)) continue;
            int x0 = (int)f_floor(f_min(A[0], f_min(B[0], C[0])) + 0.5f), x1 = (int)f_floor(f_max(A[0], f_max(B[0], C[0])) - 0.5f);
            int y0 = (int)f_floor(f_min(A[1], f_min(B[1], C[1])) + 0.5f), y1 = (int)f_floor(f_max(A[1], f_max(B[1], C[1])) - 0.5f);
            if (x0 < sx0) x0 = sx0;
            if (y0 < ys0) y0 = ys0;
            if (x1 >= sx1) x1 = sx1 - 1;
            if (y1 >= ys1) y1 = ys1 - 1;
            if (x1 < x0 || y1 < y0) continue;   /* covers no sample centre */
            const int k = front ? 3 : 6, sp = front ? 9 : 10;
            const float ia = 1 / area;
            T.A = A, T.B = B, T.C = C, T.ia = ia;
            T.x0 = x0, T.x1 = x1, T.y0 = y0, T.y1 = y1;
            T.w0dx = (B[1] - C[1]) * ia, T.w1dx = (C[1] - A[1]) * ia;
            /* attributes as planes over the screen: value = a + w0 * (A - C) + w1 * (B - C) */
            T.zc = C[2], T.zA = A[2] - T.zc, T.zB = B[2] - T.zc;
            T.cC = C[k], T.cA = A[k] - T.cC, T.cB = B[k] - T.cC;               /* irradiance or normal colour r */
            T.gC = C[k + 1], T.gA = A[k + 1] - T.gC, T.gB = B[k + 1] - T.gC;   /* normal colour g, b */
            T.bC = C[k + 2], T.bA = A[k + 2] - T.bC, T.bB = B[k + 2] - T.bC;
            T.sC = C[sp], T.sA = A[sp] - T.sC, T.sB = B[sp] - T.sC;
            const float *va = m->v + 8 * ia_ + 6, *vb = m->v + 8 * ib_ + 6, *vc = m->v + 8 * ic_ + 6;
            T.uC = vc[0], T.uA = va[0] - T.uC, T.uB = vb[0] - T.uC, T.vC = vc[1], T.vA = va[1] - T.vC, T.vB = vb[1] - T.vC;
            /* one copy of the pixel loop for each kind of shading, so its tests are made once a triangle */
            switch (mode * 2 + blend) {
            case PX_NORMAL * 2: tri_rows(&T, PX_NORMAL, 0); break;
            case PX_DEPTH * 2: tri_rows(&T, PX_DEPTH, 0); break;
            case PX_CLAY * 2: tri_rows(&T, PX_CLAY, 0); break;
            case PX_FLAT * 2: tri_rows(&T, PX_FLAT, 0); break;
            case PX_FLAT * 2 + 1: tri_rows(&T, PX_FLAT, 1); break;
            case PX_TEX * 2: tri_rows(&T, PX_TEX, 0); break;
            case PX_TEX * 2 + 1: tri_rows(&T, PX_TEX, 1); break;
            case PX_TEXA * 2: tri_rows(&T, PX_TEXA, 0); break;
            case PX_TEXA * 2 + 1: tri_rows(&T, PX_TEXA, 1); break;
            default: break;
            }
            if (x0 < nbx0) nbx0 = x0;
            if (x1 > nbx1) nbx1 = x1;
            if (y0 < nby0) nby0 = y0;
            if (y1 > nby1) nby1 = y1;
        }
    }
    if (nbx1 < 0) { nbx0 = nby0 = 0; nbx1 = nby1 = -1; }
    b->bx0[part] = nbx0; b->by0[part] = nby0; b->bx1[part] = nbx1; b->by1[part] = nby1;
}

/* ---------- convert(): sample each cell ---------- */
static void cells(live_buf_t *b, const look_t *l, int c0, int c1, int r0, int r1)
{
    const int W = b->W, ss = l->ss, mid = ss >> 1, enc = l->shade == 1 || l->shade == 2;
    for (int r = r0; r < r1; r++)
        for (int c = c0; c < c1; c++) {
            float sr = 0, sg = 0, sb = 0, sa = 0; int k = 0;
            for (int j = 0; j < ss; j++)
                for (int i = 0; i < ss; i++) {
                    if (l->sample == 0 && (i != mid || j != mid)) continue;
                    int p = (r * ss + j) * W + c * ss + i;
                    sr += b->rgb[3 * p]; sg += b->rgb[3 * p + 1]; sb += b->rgb[3 * p + 2]; sa += b->cov[p]; k++;
                }
            int q = r * l->cols + c;
            const float s = 1.f / (255 * k);
            float a = sa * s, R = sr * s, G = sg * s, B = sb * s;
            if (enc && a > 0) { R = srgb(b, R / a) * a; G = srgb(b, G / a) * a; B = srgb(b, B / a) * a; }
            b->ca[q] = a; b->cr[q] = R; b->cg[q] = G; b->cb[q] = B; b->cy[q] = R * 0.299f + G * 0.587f + B * 0.114f;
        }
}

static inline float at(const float *a, const look_t *l, int c, int r)
{
    r = r < 0 ? 0 : r >= l->rows ? l->rows - 1 : r;
    c = c < 0 ? 0 : c >= l->cols ? l->cols - 1 : c;
    return a[r * l->cols + c];
}

/* the backdrop goes under fully covered cells only: pulled in by at most a cell, so the outline shows no dark rim */
#define BD_COVER(a) ((a) >= 0.999f ? 1.f : 0.f)
static inline unsigned px8(float v) { int i = (int)(v * 255 + 0.5f); return i < 0 ? 0 : i > 255 ? 255 : (unsigned)i; }

/* ---------- convert(): pick each cell's character and paint it ---------- */
static void paint(live_buf_t *b, const look_t *l, uint32_t *panel, int c0, int c1, int r0, int r1, int dx, int part)
{
    int mx0 = VIEW_W, my0 = VIEW_H, mx1 = -1, my1 = -1;   /* what this part draws */
    const float *bg = l->bg, *C = l->color;
    const int lim = l->nglyph - 4, glyph = l->cw * l->ch;
    for (int r = r0; r < r1; r++)
        for (int c = c0; c < c1; c++) {
            const int q = r * l->cols + c;
            const float a = b->ca[q];
            float g = b->cy[q] * l->exposure;
            g = f_clamp01((g - 0.5f) * l->contrast + 0.5f);
            g = b->gamma_lut[(int)(g * 1024 + 0.5f)];
            if (l->invert) g = 1 - g;
            int edge = 0, gi = 0;
            if (l->edges && a > 0) {
                int rim = !(c == 0 || r == 0 || c == l->cols - 1 || r == l->rows - 1) &&
                          (b->ca[q - 1] == 0 || b->ca[q + 1] == 0 || b->ca[q - l->cols] == 0 || b->ca[q + l->cols] == 0);
                const float *F = rim ? b->ca : b->cy;
                float gx = at(F, l, c + 1, r - 1) + 2 * at(F, l, c + 1, r) + at(F, l, c + 1, r + 1)
                         - at(F, l, c - 1, r - 1) - 2 * at(F, l, c - 1, r) - at(F, l, c - 1, r + 1);
                float gy = at(F, l, c - 1, r + 1) + 2 * at(F, l, c, r + 1) + at(F, l, c + 1, r + 1)
                         - at(F, l, c - 1, r - 1) - 2 * at(F, l, c, r - 1) - at(F, l, c + 1, r - 1);
                if (rim || f_sqrt(gx * gx + gy * gy) / 4 > l->edge_thr) {
                    float t = f_atan2(gy, gx) * 180 / PI_F + 90 + 360;
                    t -= 180 * f_floor(t / 180);
                    gi = lim + (t < 22.5f || t >= 157.5f ? 0 : t < 67.5f ? 3 : t < 112.5f ? 2 : 1);  /* - / | \ order */
                    edge = 1;
                }
            }
            if (b->dbg) b->dbg[q] = -1;
            if (!edge) {
                if (a <= 0) continue;
                gi = (int)f_floor(g * (lim - 1));
                gi = gi < 0 ? 0 : gi > lim - 1 ? lim - 1 : gi;
            }
            if (b->dbg) b->dbg[q] = (int16_t)gi;
            const uint8_t *mk = l->masks + gi * glyph;
            {
                int ax = l->x + c * l->cw + dx, ay = l->y + r * l->ch;
                if (ax < mx0) mx0 = ax;
                if (ax + l->cw - 1 > mx1) mx1 = ax + l->cw - 1;
                if (ay < my0) my0 = ay;
                if (ay + l->ch - 1 > my1) my1 = ay + l->ch - 1;
            }
            const float gray = b->cy[q];
            const float pr = a > 0 ? b->cr[q] / a : 1, pg = a > 0 ? b->cg[q] / a : 1, pb = a > 0 ? b->cb[q] / a : 1;
            const int X0 = l->x + c * l->cw + dx, Y0 = l->y + r * l->ch;
            for (int yy = 0; yy < l->ch; yy++)
                for (int xx = 0; xx < l->cw; xx++) {
                    if ((unsigned)(X0 + xx) >= VIEW_W) continue;
                    float gv = mk[yy * l->cw + xx] / 255.f, o0, o1, o2, al;
                    if (l->fill && !edge) {
                        if (l->set_color) {
                            float k = l->greyscale ? gray : 1;
                            o0 = C[0] * (b->cr[q] > 0) * k; o1 = C[1] * (b->cg[q] > 0) * k; o2 = C[2] * (b->cb[q] > 0) * k;
                        } else if (l->greyscale) o0 = o1 = o2 = gray;
                        else { o0 = pr; o1 = pg; o2 = pb; }
                        o0 += gv; o1 += gv; o2 += gv; al = a;
                    } else if (l->set_color) {
                        float k = l->greyscale && !edge ? gray : 1;
                        o0 = C[0] * gv * k; o1 = C[1] * gv * k; o2 = C[2] * gv * k; al = edge ? gv : a;
                    } else if (l->greyscale) { o0 = o1 = o2 = (edge ? 1 : gray) * gv; al = gv; }
                    else { o0 = pr * gv; o1 = pg * gv; o2 = pb * gv; al = edge ? gv : a * gv; }
                    if (o0 + o1 + o2 <= 0 && !l->has_backdrop) continue;
                    al = f_min(1, al);
                    if (l->has_backdrop) {
                        /* the backdrop under the characters, laid on the background by the cell's cover, pulled
                         * in at the outline (a partly covered cell gets less of it) so no dark rim shows; the
                         * characters then go over it as usual. A fully covered cell is exactly the look on the
                         * backdrop colour. */
                        const float *bd = l->backdrop;
                        float cb = edge ? 0 : BD_COVER(a);
                        float u0 = bg[0] * (1 - cb) + bd[0] * cb, u1 = bg[1] * (1 - cb) + bd[1] * cb, u2 = bg[2] * (1 - cb) + bd[2] * cb;
                        PANEL_AT(panel, X0 + xx, Y0 + yy) = 0xff000000u | px8(u0 * (1 - al) + f_min(1, o0) * al) << 16
                            | px8(u1 * (1 - al) + f_min(1, o1) * al) << 8 | px8(u2 * (1 - al) + f_min(1, o2) * al);
                        continue;
                    }
                    PANEL_AT(panel, X0 + xx, Y0 + yy) = 0xff000000u
                        | px8(bg[0] * (1 - al) + f_min(1, o0) * al) << 16
                        | px8(bg[1] * (1 - al) + f_min(1, o1) * al) << 8
                        | px8(bg[2] * (1 - al) + f_min(1, o2) * al);
                }
        }
    b->px0[part] = mx0; b->py0[part] = my0; b->px1[part] = mx1; b->py1[part] = my1;
}

void live_clear_rect(const look_t *l, uint32_t *panel, int x0, int y0, int x1, int y1)
{
    const uint32_t bgpx = 0xff000000u | px8(l->bg[0]) << 16 | px8(l->bg[1]) << 8 | px8(l->bg[2]);
    if (x0 < 0) x0 = 0;
    if (y0 < 0) y0 = 0;
    if (x1 >= VIEW_W) x1 = VIEW_W - 1;
    if (y1 >= VIEW_H) y1 = VIEW_H - 1;
    for (int X = x0; X <= x1; X++) {   /* a screen column is a panel row */
        uint32_t *row = panel + X * PANEL_W;
        for (int c = VIEW_H - 1 - y1; c <= VIEW_H - 1 - y0; c++) row[c] = bgpx;
    }
}

void live_clear(const look_t *l, uint32_t *panel)
{
    const uint32_t bgpx = 0xff000000u | px8(l->bg[0]) << 16 | px8(l->bg[1]) << 8 | px8(l->bg[2]);
    for (int i = 0; i < PANEL_W * PANEL_H; i++) panel[i] = bgpx;
}

typedef struct {
    live_buf_t *b; const look_t *l; const model_t *m; uint32_t *panel;
    float yaw, tilt, py; int dx, c0, c1, e0, e1;
} job_t;

/* one part's share of a frame: its vertices, then (all vertices ready) its band of sample rows, its cells,
 * then (every cell ready: edge characters look at the next row) its characters */
static void work(void *arg, int part, int nparts)
{
    job_t *j = arg;
    live_buf_t *b = j->b;
    const look_t *l = j->l;
    const int r0 = l->rows * part / nparts, r1 = l->rows * (part + 1) / nparts;
    unsigned t0 = b->clock && !part ? b->clock() : 0;
    raster(b, l, j->m, j->yaw, j->tilt, j->py, j->e0 * l->ss, j->e1 * l->ss, part, nparts);
    unsigned t1 = b->clock && !part ? b->clock() : 0;
    cells(b, l, j->e0, j->e1, r0, r1);
    if (b->sync) b->sync();
    paint(b, l, j->panel, j->c0, j->c1, r0, r1, j->dx, part);
    if (b->clock && !part) { b->t_raster += t1 - t0; b->t_ascii += b->clock() - t1; }
}

void live_render(live_buf_t *b, const look_t *l, const model_t *m, float yaw, float tilt_extra, float t, uint32_t *panel, int dx)
{
    const float deg = PI_F / 180;
    if (b->gamma_for != l->gamma) {
        for (int i = 0; i <= 1024; i++) b->gamma_lut[i] = f_pow(i / 1024.f, l->gamma);
        b->gamma_for = l->gamma;
    }
    /* the model's own columns that land on screen, in cells; one more each side for edge characters */
    int vx0 = dx < 0 ? -dx : 0, vx1 = VIEW_W - (dx > 0 ? dx : 0);
    int c0 = (vx0 - l->x) / l->cw, c1 = (vx1 - l->x + l->cw - 1) / l->cw;
    c0 = c0 < 0 ? 0 : c0; c1 = c1 > l->cols ? l->cols : c1;
    if (c1 <= c0) return;
    job_t j = { b, l, m, panel, yaw * deg, (l->tilt + tilt_extra) * deg, l->off_y + f_sin(t * 2) * l->bob, dx,
                c0, c1, c0 > 0 ? c0 - 1 : 0, c1 < l->cols ? c1 + 1 : c1 };
    for (int k = 0; k < 2; k++) { b->px0[k] = VIEW_W; b->py0[k] = VIEW_H; b->px1[k] = b->py1[k] = -1; }
    if (b->par) b->par(work, &j);
    else work(&j, 0, 1);
    for (int k = 0; k < 2; k++) {
        if (b->px1[k] < 0) continue;
        if (b->px0[k] < b->dx0) b->dx0 = b->px0[k];
        if (b->px1[k] > b->dx1) b->dx1 = b->px1[k];
        if (b->py0[k] < b->dy0) b->dy0 = b->py0[k];
        if (b->py1[k] > b->dy1) b->dy1 = b->py1[k];
    }
}

/* the outline's extent over a whole turn, in grid pixels from the centre: x either way, y up and down */
static void envelope(const look_t *l, const model_t *m, float *ex, float *eup, float *edown)
{
    const float aspect = (float)(l->cols * l->cw) / (l->rows * l->ch), fit = 1.12f * f_max(1, 1 / aspect);
    const float GW = l->cols * l->cw * 0.5f, GH = l->rows * l->ch * 0.5f;
    int ortho = l->fov < 1;
    float hh = fit / l->zoom, d = 5, f = 0;
    if (!ortho) { d = fit / f_tan(l->fov * PI_F / 360) / l->zoom + 0.4f; f = 1 / f_tan(l->fov * PI_F / 360); }
    float tilt = l->tilt * PI_F / 180, cx = f_cos(tilt), sx = f_sin(tilt);
    *ex = *eup = *edown = 0;
    for (int k = 0; k < 24; k++) {
        float yaw = k * 2 * PI_F / 24, cy = f_cos(yaw), sy = f_sin(yaw);
        float R[9] = { cy, 0, sy,  sx * sy, cx, -sx * cy,  -cx * sy, sx, cx * cy };
        for (int i = 0; i < m->nv; i++) {
            const float *v = m->v + 8 * i;
            float wx = (R[0] * v[0] + R[1] * v[1] + R[2] * v[2]) * m->fit;
            float wy = (R[3] * v[0] + R[4] * v[1] + R[5] * v[2]) * m->fit + l->off_y;
            float wz = (R[6] * v[0] + R[7] * v[1] + R[8] * v[2]) * m->fit;
            float xn, yn;
            if (ortho) { xn = wx / (hh * aspect); yn = wy / hh; }
            else { float w = d - wz; if (w < 1e-4f) w = 1e-4f; xn = f / aspect * wx / w; yn = f * wy / w; }
            float x = f_abs(xn) * GW, y = yn * GH;
            if (x > *ex) *ex = x;
            if (y > *eup) *eup = y;
            if (-y > *edown) *edown = -y;
        }
    }
}

void live_extent(const look_t *l, const model_t *m, float *half_w, float *height)
{
    float ex, eu, ed;
    envelope(l, m, &ex, &eu, &ed);
    *half_w = ex, *height = eu + ed;
}

void live_fit(const look_t *l, model_t *m, float box_w, float box_h, float center_y)
{
    const float GH = l->rows * l->ch;
    m->fit = 1; m->fit_dy = 0;
    for (int it = 0; it < 4; it++) {     /* perspective makes size not quite proportional: settle in a few steps */
        float ex, eu, ed;
        envelope(l, m, &ex, &eu, &ed);
        float s = f_min(box_w * VIEW_W / (2 * ex), box_h * VIEW_H / (eu + ed));
        m->fit *= s;
        if (f_abs(s - 1) < 0.002f) break;
    }
    float ex, eu, ed;
    envelope(l, m, &ex, &eu, &ed);
    /* centre the outline's band at center_y: first on the grid's centre, then down to the asked height */
    m->fit_dy = ((eu - ed) * 0.5f + center_y * VIEW_H - (l->y + GH * 0.5f)) / GH;
}
