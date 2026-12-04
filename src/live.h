/* Live ASCII: draws a .q2m model with a .q2l look, the way Q2 ASCII Lab's preview does. */
#ifndef LIVE_H
#define LIVE_H
#include <stdint.h>
#include "screen.h"

typedef struct {
    int cols, rows, cw, ch, x, y, nglyph, shade, sample, ss;
    int invert, edges, set_color, greyscale, fill, spin;
    float color[3], bg[3], backdrop[3];
    int has_backdrop;
    float exposure, contrast, gamma, edge_thr, speed, tilt, bob, fov, zoom, off_y, light_az, light_el, ambient, light;
    const uint8_t *masks;
} look_t;

typedef struct {
    int w, h, first, count, alpha_mode, double_sided;   /* alpha_mode: 0 opaque, 1 mask, 2 blend */
    float rough, metal, cutoff;
    float pal[256][3];
    const uint8_t *ix, *al;                           /* al: per-texel alpha, or 0 */
} mat_t;

typedef struct {
    int nv, nt, nm;
    float *v;              /* nv * 8: x y z nx ny nz u v */
    const uint8_t *t;      /* nt * 3 u16, little-endian */
    mat_t *m;
    uint8_t *vm;           /* each vertex's material */
    float fit, fit_dy;     /* live_fit: scale, and vertical shift (fraction of the grid's height) */
    int label_w, label_h;  /* the console's name, pre-drawn: coverage bytes, or label 0 */
    const uint8_t *label;
} model_t;

typedef void *(*alloc_fn)(unsigned bytes);   /* zeroed memory, never freed */

const char *look_parse(look_t *l, const uint8_t *b, uint32_t len);
const char *model_parse(model_t *m, const uint8_t *b, uint32_t len, alloc_fn alloc);

typedef struct {
    int W, H, nv_cap;
    uint8_t *rgb, *cov;                    /* the render, W x H samples: sRGB bytes and alpha, as the Lab's GPU target */
    float *z;
    int bx0[2], by0[2], bx1[2], by1[2];    /* what each band's last frame wrote: all that needs clearing */
    /* optional, for two cores: par runs fn(arg, part, 2) on both and returns when both are done;
     * sync is a barrier both parts call between phases */
    void (*par)(void (*fn)(void *, int, int), void *arg);
    void (*sync)(void);
    /* what live_render drew, in screen pixels (inclusive): grown by every call, reset by the caller */
    int dx0, dy0, dx1, dy1;
    int px0[2], py0[2], px1[2], py1[2];    /* each part's share of it */
    float *cr, *cg, *cb, *ca, *cy;         /* per cell */
    float *vs;                             /* per vertex scratch */
    float gamma_lut[1025], srgb_lut[4097];
    uint8_t enc8[4097];
    float gamma_for, dec_lut[256];
    int16_t *dbg;                          /* optional: each cell's glyph (-1 blank), for tests */
    unsigned (*clock)(void);               /* optional: milliseconds, to time the stages */
    unsigned t_raster, t_ascii;            /* accumulated by live_render when clock is set */
} live_buf_t;

const char *live_buf_init(live_buf_t *b, const look_t *l, const model_t *m, alloc_fn alloc);
/* Scales a model so its outline over a whole turn fits box_w x box_h (fractions of the screen), centred at
 * height center_y (a fraction of the screen, from the top). */
/* the outline over a turn at the model's fit: half its width and its height, in screen pixels */
void live_extent(const look_t *l, const model_t *m, float *half_w, float *height);
void live_fit(const look_t *l, model_t *m, float box_w, float box_h, float center_y);
/* Fills the panel with the look's background: all of it, or the rectangle x0..x1, y0..y1 (inclusive). */
void live_clear(const look_t *l, uint32_t *panel);
void live_clear_rect(const look_t *l, uint32_t *panel, int x0, int y0, int x1, int y1);
/* yaw and tilt_extra in degrees, t in seconds (for bob). Draws the model over the panel shifted dx pixels
 * sideways (the carousel), and only works on the part that lands on screen. */
void live_render(live_buf_t *b, const look_t *l, const model_t *m, float yaw, float tilt_extra, float t, uint32_t *panel, int dx);
#endif
