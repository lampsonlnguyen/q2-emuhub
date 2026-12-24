/* Drawing onto the view-sized frame: fills and gradients, anti-aliased rounded boxes (iPhone OS's
 * bars, buttons and selections are all rounded boxes and gradients), masks, scaled pictures,
 * baked text, and a PNG reader for the games' icons. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "at.h"

uint32_t *fb;
static int cx0, cy0, cx1 = VIEW_W, cy1 = VIEW_H; /* the clip, end exclusive */
static int ax0, ay0, ax1 = VIEW_W, ay1 = VIEW_H;  /* the area: no clip reaches past it */

/* the area being drawn (a scrolled list between the bars): what a piece of it clips to stays inside */
void clip_area(int x0, int y0, int x1, int y1) {
    ax0 = x0 < 0 ? 0 : x0, ay0 = y0 < 0 ? 0 : y0;
    ax1 = x1 > VIEW_W ? VIEW_W : x1, ay1 = y1 > VIEW_H ? VIEW_H : y1;
    cx0 = ax0, cy0 = ay0, cx1 = ax1, cy1 = ay1;
}
void clip_set(int x0, int y0, int x1, int y1) {
    cx0 = x0 < ax0 ? ax0 : x0, cy0 = y0 < ay0 ? ay0 : y0;
    cx1 = x1 > ax1 ? ax1 : x1, cy1 = y1 > ay1 ? ay1 : y1;
}
void clip_reset(void) { cx0 = ax0, cy0 = ay0, cx1 = ax1, cy1 = ay1; }

uint32_t mix(uint32_t a, uint32_t b, int t) {
    if (t <= 0) return a;
    if (t >= 256) return b;
    uint32_t rb = ((a & 0xff00ff) * (256 - t) + (b & 0xff00ff) * t) >> 8 & 0xff00ff;
    uint32_t g = ((a & 0xff00) * (256 - t) + (b & 0xff00) * t) >> 8 & 0xff00;
    return rb | g;
}

void blend(int x, int y, uint32_t c, int a) {
    if (x < cx0 || y < cy0 || x >= cx1 || y >= cy1 || a <= 0) return;
    uint32_t *p = &fb[y * VIEW_W + x];
    *p = a >= 255 ? (c & 0xffffff) : mix(*p, c, a + (a >> 7));
}

void fill(int x0, int y0, int x1, int y1, uint32_t c) {
    if (x0 < cx0) x0 = cx0;
    if (y0 < cy0) y0 = cy0;
    if (x1 > cx1) x1 = cx1;
    if (y1 > cy1) y1 = cy1;
    for (int y = y0; y < y1; ++y)
        for (int x = x0; x < x1; ++x) fb[y * VIEW_W + x] = c & 0xffffff;
}

void vgrad(int x0, int y0, int x1, int y1, uint32_t top, uint32_t bot) {
    int h = y1 - y0;
    for (int y = y0; y < y1; ++y) {
        uint32_t c = mix(top, bot, h > 1 ? (y - y0) * 256 / (h - 1) : 0);
        int sy0 = cy0, sy1 = cy1;
        if (y < sy0 || y >= sy1) continue;
        fill(x0, y, x1, y + 1, c);
    }
}

void hline(int x0, int x1, int y, uint32_t c, int a) {
    for (int x = x0; x < x1; ++x) blend(x, y, c, a);
}

/* ---------------------------------------------------------------------------------------------
 * Rounded boxes */

typedef struct {
    float x0, y0, x1, y1, r;
    int point;
} Shape;

static int inside(const Shape *s, float x, float y) {
    if (x < s->x0 || x >= s->x1 || y < s->y0 || y >= s->y1) return 0;
    float mid = (s->y0 + s->y1) * 0.5f, half = (s->y1 - s->y0) * 0.5f;
    float bx0 = s->x0;
    if (s->point) {
        bx0 = s->x0 + s->point;
        if (x < bx0) { /* the arrow: its edges from the tip to the box's corners, the tip rounded off */
            float dy = y > mid ? y - mid : mid - y;
            float lim = (x - s->x0) / s->point * half;
            if (x - s->x0 < 1.5f) lim -= 0.8f * (1.5f - (x - s->x0));
            return dy <= lim;
        }
    }
    float r = s->r, ex = 0, ey = 0;
    if (x < bx0 + r && !s->point) ex = bx0 + r - x;
    else if (x > s->x1 - r) ex = x - (s->x1 - r);
    if (y < s->y0 + r) ey = s->y0 + r - y;
    else if (y > s->y1 - r) ey = y - (s->y1 - r);
    if (s->point && x < bx0 + r && x >= bx0) return 1; /* the arrow side has no corners */
    return ex * ex + ey * ey <= r * r;
}

static int coverage(const Shape *s, int px, int py) {
    /* well inside: whole */
    float x = px + 0.5f, y = py + 0.5f;
    float bx0 = s->x0 + (s->point ? s->point : 0);
    if (x > bx0 + s->r + 1 && x < s->x1 - s->r - 1 && y > s->y0 + 1 && y < s->y1 - 1) return 255;
    if (x > bx0 + 1 && x < s->x1 - 1 && y > s->y0 + s->r + 1 && y < s->y1 - s->r - 1) return 255;
    int n = 0;
    for (int j = 0; j < 4; ++j)
        for (int i = 0; i < 4; ++i) n += inside(s, px + (i + 0.5f) / 4, py + (j + 0.5f) / 4);
    return n * 255 / 16;
}

void rbox(float x0, float y0, float x1, float y1, float r, uint32_t c0, uint32_t c1, uint32_t c2, int point, int alpha) {
    Shape s = { x0, y0, x1, y1, r, point };
    int ix0 = (int)x0, iy0 = (int)y0, ix1 = (int)(x1 + 0.999f), iy1 = (int)(y1 + 0.999f);
    float h = y1 - y0, mid = y0 + h * 0.5f;
    for (int y = iy0; y < iy1; ++y) {
        if (y < cy0 || y >= cy1) continue;
        uint32_t c;
        float fy = y + 0.5f;
        if (c2) {
            c = fy < mid ? mix(c0, c1, (int)((fy - y0) / (h * 0.5f) * 256)) : mix(c2, mix(c2, 0, 40), (int)((fy - mid) / (h * 0.5f) * 256));
        } else
            c = mix(c0, c1, (int)((fy - y0) / h * 256));
        for (int x = ix0; x < ix1; ++x) {
            int a = coverage(&s, x, y);
            if (a) blend(x, y, c, a * alpha / 255);
        }
    }
}

void mask_fill(const Mask *m, int x, int y, uint32_t top, uint32_t bot, int alpha) {
    for (int j = 0; j < m->h; ++j) {
        uint32_t c = mix(top, bot, m->h > 1 ? j * 256 / (m->h - 1) : 0);
        for (int i = 0; i < m->w; ++i) {
            int a = m->a[j * m->w + i];
            if (a) blend(x + i, y + j, c, a * alpha / 255);
        }
    }
}

/* scaled by averaging the source pixels under each one (the icons go down from 52 to 44 and 29),
 * or by the nearest above 1:1; the corners rounded at radius */
void img_draw(const Img *im, int x, int y, int w, int h, float radius, int alpha) {
    if (!im || !im->w || w <= 0 || h <= 0) return;
    Shape s = { (float)x, (float)y, (float)(x + w), (float)(y + h), radius, 0 };
    for (int j = 0; j < h; ++j) {
        int sy0 = j * im->h / h, sy1 = (j + 1) * im->h / h;
        if (sy1 <= sy0) sy1 = sy0 + 1;
        for (int i = 0; i < w; ++i) {
            int sx0 = i * im->w / w, sx1 = (i + 1) * im->w / w;
            if (sx1 <= sx0) sx1 = sx0 + 1;
            unsigned r = 0, g = 0, b = 0, a = 0, n = 0;
            for (int sy = sy0; sy < sy1; ++sy)
                for (int sx = sx0; sx < sx1; ++sx) {
                    uint32_t p = im->px[sy * im->w + sx];
                    unsigned pa = p >> 24;
                    r += (p >> 16 & 255) * pa, g += (p >> 8 & 255) * pa, b += (p & 255) * pa, a += pa, ++n;
                }
            if (!a) continue;
            uint32_t c = (r / a) << 16 | (g / a) << 8 | b / a;
            int cov = radius > 0 ? coverage(&s, x + i, y + j) : 255;
            blend(x + i, y + j, c, (int)(a / n) * cov / 255 * alpha / 255);
        }
    }
}

uint32_t img_average(const Img *im) {
    unsigned long long r = 0, g = 0, b = 0, n = 0;
    for (int i = 0; im && i < im->w * im->h; ++i) {
        uint32_t p = im->px[i];
        unsigned a = p >> 24;
        r += (p >> 16 & 255) * a, g += (p >> 8 & 255) * a, b += (p & 255) * a, n += a;
    }
    if (!n) return 0x6080a0;
    return (uint32_t)(r / n) << 16 | (uint32_t)(g / n) << 8 | (uint32_t)(b / n);
}

void img_free(Img *i) {
    free(i->px);
    i->px = 0, i->w = i->h = 0;
}

/* ---------------------------------------------------------------------------------------------
 * Text: UTF-8, in the baked fonts */

static int utf8(const char **s) {
    const unsigned char *p = (const unsigned char *)*s;
    int c = *p++;
    if (c >= 0xc0 && c < 0xe0 && (*p & 0xc0) == 0x80) c = (c & 31) << 6 | (*p++ & 63);
    else if (c >= 0xe0 && c < 0xf0 && (p[0] & 0xc0) == 0x80 && (p[1] & 0xc0) == 0x80)
        c = (c & 15) << 12 | (p[0] & 63) << 6 | (p[1] & 63), p += 2;
    else if (c >= 0xf0) {
        while ((*p & 0xc0) == 0x80) ++p;
        c = '?';
    }
    *s = (const char *)p;
    return c;
}

static const Glyph *glyph(const Font *f, int cp) {
    if (cp >= 32 && cp < 127 && f->g[cp - 32].cp == cp) return &f->g[cp - 32];
    for (int i = 95; i < f->n; ++i)
        if (f->g[i].cp == cp) return &f->g[i];
    return cp == '\t' ? &f->g[0] : cp >= 0x80 ? &f->g['?' - 32] : 0;
}

/* The Q2 Pod language's own type (q2_lang.h), at the sizes of fonts[] */
static const int LANG_SIZE[F_COUNT] = { 28, 22, 16, 13 };
typedef struct { uint32_t c; int alpha; } LangInk;
static void lang_put(void *context, int x, int y, unsigned a) {
    const LangInk *k = context;
    blend(x, y, k->c, (int)a * k->alpha / 255);
}
static int lang_text(int size, int font, int x, int y, const char *s, uint32_t c, int alpha) {
    LangInk k = { c, alpha };
    return q2l_draw(s, size, LANG_SIZE[font], x, y - 1, 1 << 20, lang_put, &k);   /* a baseline, as text's */
}

int text_w(int font, const char *s) {
    if (q2l_on()) return q2l_width(s, LANG_SIZE[font]);
    const Font *f = &fonts[font];
    int w16 = 0;
    while (*s) {
        const Glyph *g = glyph(f, utf8(&s));
        if (g) w16 += g->adv16;
    }
    return (w16 + 8) >> 4;
}

int text(int font, int x, int y, const char *s, uint32_t c, int alpha) {
    if (q2l_on()) return lang_text(LANG_SIZE[font], font, x, y, s, c, alpha);
    const Font *f = &fonts[font];
    int x16 = x << 4;
    y -= f->asc;
    while (*s) {
        const Glyph *g = glyph(f, utf8(&s));
        if (!g) continue;
        int gx = (x16 + 8) >> 4;
        const unsigned char *a = f->a + g->off;
        for (int j = 0; j < g->h; ++j)
            for (int i = 0; i < g->w; ++i)
                if (a[j * g->w + i]) blend(gx + g->x + i, y + g->y + j, c, a[j * g->w + i] * alpha / 255);
        x16 += g->adv16;
    }
    return (x16 + 8) >> 4;
}

int text_fit(int font, int x, int y, int maxw, const char *s, uint32_t c) {
    if (text_w(font, s) <= maxw) return text(font, x, y, s, c, 255);
    char buf[256];
    int size = 0;
    if (q2l_on()) { /* a translation is made smaller first */
        size = q2l_fit(s, LANG_SIZE[font], maxw);
        if (q2l_width(s, size) <= maxw) return lang_text(size, font, x, y, s, c, 255);
    }
    int n = (int)strlen(s);
    if (n > 250) n = 250;
    while (n > 0) {
        while (n > 0 && ((unsigned char)s[n] & 0xc0) == 0x80) --n; /* whole characters */
        memcpy(buf, s, (size_t)n);
        strcpy(buf + n, "...");
        if ((size ? q2l_width(buf, size) : text_w(font, buf)) <= maxw) break;
        --n;
    }
    return size ? lang_text(size, font, x, y, buf, c, 255) : text(font, x, y, buf, c, 255);
}

int text_mid(int font, int x, int y, int w, const char *s, uint32_t c) {
    int tw = text_w(font, s);
    if (tw > w && q2l_on()) tw = q2l_width(s, q2l_fit(s, LANG_SIZE[font], w));
    return tw <= w ? text_fit(font, x + (w - tw) / 2, y, w, s, c) : text_fit(font, x, y, w, s, c);
}

/* the next line of s that fits w: its length, and where the line after starts */
static int line_break(int font, int w, const char *s, const char **next) {
    int n = 0, cut = -1;
    char buf[512];
    while (s[n] && s[n] != '\n' && n < 500) {
        int m = n + 1;
        while (((unsigned char)s[m] & 0xc0) == 0x80) ++m;
        memcpy(buf, s, (size_t)m);
        buf[m] = 0;
        if (text_w(font, buf) > w && n > 0) break;
        if (s[n] == ' ') cut = n;
        n = m;
    }
    if (s[n] && s[n] != '\n' && cut > 0) n = cut;
    const char *p = s + n;
    if (*p == '\n') ++p;
    else
        while (*p == ' ') ++p;
    *next = p;
    return n;
}

int text_wrap(int font, int x, int y, int w, int lh, int max_lines, const char *s, uint32_t c) {
    int lines = 0;
    char buf[512];
    while (*s && lines < max_lines) {
        const char *next;
        int n = line_break(font, w, s, &next);
        memcpy(buf, s, (size_t)n);
        buf[n] = 0;
        if (lines == max_lines - 1 && *next) { /* the last line there's room for: as much as fits, then ... */
            char rest[512];
            snprintf(rest, sizeof rest, "%s", s);
            for (char *q = rest; *q; ++q)
                if (*q == '\n') *q = ' ';
            text_fit(font, x, y, w, rest, c);
        } else
            text(font, x, y, buf, c, 255);
        s = next, y += lh, ++lines;
    }
    return lines;
}

int text_lines(int font, int w, const char *s) {
    int lines = 0;
    while (*s) {
        const char *next;
        line_break(font, w, s, &next);
        s = next, ++lines;
    }
    return lines;
}

/* ---------------------------------------------------------------------------------------------
 * PNG: 8- and 16-bit grey, RGB, palette, grey-alpha and RGBA; palette and grey also at 1, 2, 4
 * bits; not interlaced. Enough for any card's icon.png. */

static unsigned be32(const uint8_t *p) { return (unsigned)p[0] << 24 | p[1] << 16 | p[2] << 8 | p[3]; }

static int paeth(int a, int b, int c) {
    int p = a + b - c, pa = abs(p - a), pb = abs(p - b), pc = abs(p - c);
    return pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
}

Img png_load(const char *path) {
    Img im = { 0, 0, 0 };
    FILE *f = fopen(path, "rb");
    if (!f) return im;
    fseek(f, 0, SEEK_END);
    long size = ftell(f);
    fseek(f, 0, SEEK_SET);
    if (size < 57 || size > 4 << 20) return fclose(f), im;
    uint8_t *d = malloc((size_t)size);
    if (!d || fread(d, 1, (size_t)size, f) != (size_t)size || memcmp(d, "\x89PNG\r\n\x1a\n", 8)) {
        fclose(f), free(d);
        return im;
    }
    fclose(f);
    unsigned w = 0, h = 0, depth = 0, type = 0, interlace = 0, idat_n = 0, npal = 0;
    uint8_t pal[256][4];
    memset(pal, 255, sizeof pal);
    int trns_grey = -1;
    uint8_t *idat = malloc((size_t)size);
    for (long at = 8; idat && at + 12 <= size;) {
        unsigned len = be32(d + at);
        const uint8_t *t = d + at + 4, *c = d + at + 8;
        if (len > (unsigned)(size - at - 12)) break;
        if (!memcmp(t, "IHDR", 4) && len >= 13)
            w = be32(c), h = be32(c + 4), depth = c[8], type = c[9], interlace = c[12];
        else if (!memcmp(t, "PLTE", 4))
            for (unsigned i = 0; i < len / 3 && i < 256; ++i) pal[i][0] = c[3 * i], pal[i][1] = c[3 * i + 1], pal[i][2] = c[3 * i + 2], npal = i + 1;
        else if (!memcmp(t, "tRNS", 4)) {
            if (type == 3) for (unsigned i = 0; i < len && i < 256; ++i) pal[i][3] = c[i];
            else if (type == 0 && len >= 2) trns_grey = c[0] << 8 | c[1];
        } else if (!memcmp(t, "IDAT", 4))
            memcpy(idat + idat_n, c, len), idat_n += len;
        else if (!memcmp(t, "IEND", 4))
            break;
        at += 12 + len;
    }
    free(d);
    (void)npal;
    static const int chans[7] = { 1, 0, 3, 1, 2, 0, 4 };
    if (!w || !h || w > 1024 || h > 1024 || interlace || type > 6 || !chans[type] || idat_n < 3 ||
        !(depth == 8 || depth == 16 || (depth < 8 && (type == 0 || type == 3)))) {
        free(idat);
        return im;
    }
    unsigned bpp_bits = (unsigned)chans[type] * depth, stride = (w * bpp_bits + 7) / 8, bpp = bpp_bits < 8 ? 1 : bpp_bits / 8;
    unsigned raw_n = h * (stride + 1);
    uint8_t *raw = malloc(raw_n);
    if (!raw || inflate_raw(idat + 2, idat_n - 2, raw, raw_n)) { /* the zlib stream less its header */
        free(raw), free(idat);
        return im;
    }
    free(idat);
    im.px = malloc((size_t)w * h * 4);
    if (!im.px) return free(raw), im;
    uint8_t *prev = 0;
    for (unsigned y = 0; y < h; ++y) {
        uint8_t *row = raw + y * (stride + 1), ft = row[0], *p = row + 1;
        for (unsigned i = 0; i < stride; ++i) {
            int a = i >= bpp ? p[i - bpp] : 0, b = prev ? prev[i] : 0, c = prev && i >= bpp ? prev[i - bpp] : 0;
            p[i] = (uint8_t)(p[i] + (ft == 1 ? a : ft == 2 ? b : ft == 3 ? (a + b) / 2 : ft == 4 ? paeth(a, b, c) : 0));
        }
        prev = p;
        for (unsigned x = 0; x < w; ++x) {
            unsigned r, g, bl, al = 255, step = depth == 16 ? 2 : 1;
            if (depth < 8) {
                unsigned v = p[x * depth / 8] >> (8 - depth - x * depth % 8) & ((1u << depth) - 1);
                if (type == 3) r = pal[v][0], g = pal[v][1], bl = pal[v][2], al = pal[v][3];
                else r = g = bl = v * 255 / ((1u << depth) - 1), al = (int)v == trns_grey ? 0 : 255;
            } else {
                const uint8_t *q = p + x * bpp;
                switch (type) {
                case 0: r = g = bl = q[0]; al = trns_grey >= 0 && q[0] == (depth == 16 ? (trns_grey >> 8) : trns_grey) ? 0 : 255; break;
                case 2: r = q[0], g = q[step], bl = q[2 * step]; break;
                case 3: r = pal[q[0]][0], g = pal[q[0]][1], bl = pal[q[0]][2], al = pal[q[0]][3]; break;
                case 4: r = g = bl = q[0], al = q[step]; break;
                default: r = q[0], g = q[step], bl = q[2 * step], al = q[3 * step]; break;
                }
            }
            im.px[y * w + x] = al << 24 | r << 16 | g << 8 | bl;
        }
    }
    free(raw);
    im.w = (int)w, im.h = (int)h;
    return im;
}
