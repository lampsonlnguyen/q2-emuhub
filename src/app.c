/* Emu Hub's consoles: each spins as live ASCII art in a row you slide along, and Centre starts its
 * emulator.
 *
 * Reads look.q2l (exported from Q2 ASCII Lab) and every *.q2m model (tools/glb2q2m.py) in the app's
 * folder, in file-name order, and draws each frame live with src/live.c.
 *
 *   wheel, a sideways swipe   the next or previous console (the row loops)
 *   Centre                    start the console's emulator; one not installed opens Downloads at it
 *   Play                      pause the spin
 *   "..." (top left)          Downloads: get, update, start and uninstall emulators
 *   magnifying glass (right)  the console full screen: drag turns and tilts, the wheel zooms,
 *                             Centre pauses (a drag holds the spin 3 s), the "?" opens its history
 *                             (NN-name.txt beside the model), the cross or Return goes
 *                             back, spinning again
 *   Return                    quit (held: Q2 Pod's own)
 *
 * A console's emulator is the catalogue's (catalog.txt) whose "console:" is the model's file name less
 * its "NN-" and ".q2m". emuhub.log gets the frame times every 5 seconds. */
#include <dirent.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

#include "at.h"
#include "fmath.h"
#include "live.h"

#define MAX_MODELS 32
#define FRAME_MS 33     /* 30 fps at most */
#define FIT_W 0.90f     /* every console's outline over a turn fits this box (fractions of the screen) */
#define FIT_H 0.58f
#define FIT_CY 0.42f    /* the box's centre, from the top: the name goes under it */
#define LABEL_Y 242     /* top of the name, in screen pixels */
#define PAGES_Y 300     /* the page underscores' baseline: Ronaldo's _ at the names' size is 17 x 2 px, */
#define PAGE_W 17       /* one every 24 px as "_ _ _"; the page you're on is bold (4 px) */
#define PAGE_PITCH 24
#define PAGE_THIN 2
#define PAGE_BOLD 4
#define TOAST_Y 304     /* "Coming soon", in place of the underscores for a moment */
#define TOAST_MS 1800

static void *zalloc(unsigned n) { return calloc(1, n); }
#ifdef HOST
int host_bad_frames, host_frames;   /* the test build checks every frame shown against the whole frame */
#endif

/* ---- what this frame drew (screen pixels, inclusive): all of it, and its text ---- */
static uint32_t label_rgb, bg_rgb;
static int fx0, fy0, fx1, fy1, tx0, ty0, tx1, ty1;
static void grow(int x0, int y0, int x1, int y1)
{
    if (x0 < 0) x0 = 0;
    if (y0 < 0) y0 = 0;
    if (x1 >= VIEW_W) x1 = VIEW_W - 1;
    if (y1 >= VIEW_H) y1 = VIEW_H - 1;
    if (x1 < x0 || y1 < y0) return;
    if (x0 < fx0) fx0 = x0;
    if (y0 < fy0) fy0 = y0;
    if (x1 > fx1) fx1 = x1;
    if (y1 > fy1) fy1 = y1;
    if (x0 < tx0) tx0 = x0;
    if (y0 < ty0) ty0 = y0;
    if (x1 > tx1) tx1 = x1;
    if (y1 > ty1) ty1 = y1;
}

static void put(uint32_t *panel, int X, int Y, unsigned a)
{
    if (!a || X < 0 || X >= VIEW_W || Y < 0 || Y >= VIEW_H) return;
    const unsigned fr = label_rgb >> 16 & 255, fg = label_rgb >> 8 & 255, fb_ = label_rgb & 255;
    uint32_t *p = &PANEL_AT(panel, X, Y), o = *p;
    *p = 0xff000000u | ((o >> 16 & 255) * (255 - a) + fr * a + 127) / 255 << 16
        | ((o >> 8 & 255) * (255 - a) + fg * a + 127) / 255 << 8 | ((o & 255) * (255 - a) + fb_ * a + 127) / 255;
}

/* a console's name, centred under it, sliding with it */
static void draw_label(uint32_t *panel, const model_t *m, int dx)
{
    if (!m->label) return;
    const int x0 = (VIEW_W - m->label_w) / 2 + dx;
    grow(x0, LABEL_Y, x0 + m->label_w - 1, LABEL_Y + m->label_h - 1);
    for (int y = 0; y < m->label_h; y++)
        for (int x = 0; x < m->label_w; x++) put(panel, x0 + x, LABEL_Y + y, m->label[y * m->label_w + x]);
}

/* which page: "_ _ _" along the bottom, the one on screen bold */
static void draw_pages(uint32_t *panel, int n, int cur)
{
    if (n < 2) return;
    const uint32_t ink = 0xff000000u | label_rgb;
    const int x0 = (VIEW_W - ((n - 1) * PAGE_PITCH + PAGE_W)) / 2;
    grow(x0, PAGES_Y - PAGE_BOLD + 1, x0 + (n - 1) * PAGE_PITCH + PAGE_W - 1, PAGES_Y);
    for (int i = 0; i < n; i++) {
        const int th = i == cur ? PAGE_BOLD : PAGE_THIN, X0 = x0 + i * PAGE_PITCH;
        for (int Y = PAGES_Y - th + 1; Y <= PAGES_Y; Y++)
            for (int X = X0; X < X0 + PAGE_W; X++)
                if (X >= 0 && X < VIEW_W && Y >= 0 && Y < VIEW_H) PANEL_AT(panel, X, Y) = ink;
    }
}

/* a line of text over the panel, centred: through the landscape frame gfx draws on */
static uint32_t *frame;
static void draw_line(uint32_t *panel, int font, int y, const char *s)
{
    int w = text_w(font, s);
    if (w > VIEW_W - 64) w = VIEW_W - 64;   /* clear of the round corners */
    const int x = (VIEW_W - w) / 2;
    /* a translation's marks reach further than the English type (Vietnamese, Thai) */
    const int up = fonts[font].asc + (q2l_on() ? 6 : 1), down = fonts[font].desc + (q2l_on() ? 4 : 1);
    rect_t r = { x - 2, y - up, x + w + 2, y + down < VIEW_H ? y + down : VIEW_H - 1 };
    fb = frame;
    panel_to_frame(panel, frame, r);
    text_mid(font, x, y, w, s, label_rgb);
    frame_to_panel(frame, panel, r);
    grow(r.x0, r.y0, r.x1, r.y1);
}

/* ---- the corner icons: a magnifying glass right (a cross while inspecting), three dots left ---- */
#define ICON_CX 326   /* in from the corner, clear of the glass's curve */
#define ICON_CY 40
#define DOTS_CX (VIEW_W - ICON_CX)
#define ICON_HIT(x, y) ((x) >= VIEW_W - 84 && (y) < 84)   /* with room for a thumb */
#define DOTS_HIT(x, y) ((x) < 84 && (y) < 84)
static float seg_dist(float px, float py, float ax, float ay, float bx, float by)
{
    float vx = bx - ax, vy = by - ay, t = ((px - ax) * vx + (py - ay) * vy) / (vx * vx + vy * vy);
    t = t < 0 ? 0 : t > 1 ? 1 : t;
    float dx = px - (ax + t * vx), dy = py - (ay + t * vy);
    return f_sqrt(dx * dx + dy * dy);
}
static void draw_icon(uint32_t *panel, int cross)
{
    const float half = 1.25f;   /* stroke 2.5 px */
    grow(ICON_CX - 14, ICON_CY - 14, ICON_CX + 14, ICON_CY + 14);
    for (int Y = ICON_CY - 14; Y <= ICON_CY + 14; Y++)
        for (int X = ICON_CX - 14; X <= ICON_CX + 14; X++) {
            float px = X + 0.5f - ICON_CX, py = Y + 0.5f - ICON_CY, d;
            if (cross) d = f_min(seg_dist(px, py, -8, -8, 8, 8), seg_dist(px, py, -8, 8, 8, -8));
            else {   /* ring centred up-left, handle down-right */
                float rx = px + 3, ry = py + 3, ring = f_abs(f_sqrt(rx * rx + ry * ry) - 7.5f);
                d = f_min(ring, seg_dist(px, py, 2.6f, 2.6f, 10, 10) - 0.4f);
            }
            float a = f_clamp01(half + 0.5f - d);
            if (a > 0) put(panel, X, Y, (unsigned)(a * 255 + 0.5f));
        }
}
static void draw_dots(uint32_t *panel)   /* ". . .": three 3.6 px dots, 7 px apart */
{
    grow(DOTS_CX - 14, ICON_CY - 4, DOTS_CX + 14, ICON_CY + 4);
    for (int Y = ICON_CY - 4; Y <= ICON_CY + 4; Y++)
        for (int X = DOTS_CX - 14; X <= DOTS_CX + 14; X++) {
            float px = X + 0.5f - DOTS_CX, py = Y + 0.5f - ICON_CY, d = 99;
            for (int k = -1; k <= 1; k++) d = f_min(d, f_sqrt((px - k * 9.f) * (px - k * 9.f) + py * py));
            float a = f_clamp01(1.8f + 0.5f - d);
            if (a > 0) put(panel, X, Y, (unsigned)(a * 255 + 0.5f));
        }
}

/* the "?" while inspecting: the console's history (NN-name.txt beside its model: a heading line, then
 * paragraphs) in a see-through window over it, still turning; the wheel or a drag scrolls it */
static char *history[MAX_MODELS];
static int hist_open, hist_drag, hist_y0;
static float hist_scroll, hist_scroll0, hist_max;

/* "?" where the dots are, while inspecting */
static void draw_help(uint32_t *panel)
{
    const char *q = "?";
    const int w = text_w(F_TITLE, q), x = DOTS_CX - w / 2, y = ICON_CY + fonts[F_TITLE].asc / 2 - 3;
    rect_t r = { DOTS_CX - 14, ICON_CY - 16, DOTS_CX + 14, ICON_CY + 16 };
    fb = frame;
    panel_to_frame(panel, frame, r);
    clip_area(r.x0, r.y0, r.x1 + 1, r.y1 + 1);
    text(F_TITLE, x, y, q, label_rgb, 255);
    clip_area(0, 0, VIEW_W, VIEW_H);
    frame_to_panel(frame, panel, r);
    grow(r.x0, r.y0, r.x1, r.y1);
}

/* the history window: see-through black over the console, a heading, the text scrolled */
#define HW_X0 26           /* in from the screen's round corners */
#define HW_X1 (VIEW_W - 26)
#define HW_Y0 62
#define HW_Y1 (VIEW_H - 24)
#define HW_PAD 16
#define HW_LH 20
static void draw_history(uint32_t *panel, const char *h)
{
    rect_t r = { HW_X0, HW_Y0, HW_X1, HW_Y1 };
    fb = frame;
    panel_to_frame(panel, frame, r);
    /* dark text (on Sand) gets a light pane, nearly opaque, as the consoles behind are dark; light text
     * a see-through black one */
    const int light = ((label_rgb >> 16 & 255) * 299 + (label_rgb >> 8 & 255) * 587 + (label_rgb & 255) * 114) < 128000;
    const uint32_t pane = light ? 0xf4efe4 : 0x000000;
    rbox(HW_X0, HW_Y0, HW_X1, HW_Y1, 14, pane, pane, 0, 0, light ? 222 : 150);
    const char *body = strchr(h, '\n');
    char head[80];
    snprintf(head, sizeof head, "%.*s", body ? (int)(body - h) : (int)strlen(h), h);
    body = body ? body + 1 : "";
    while (*body == '\n') body++;
    /* "Nintendo 64 (Nintendo, 1996)": the name, and under it who and when, smaller */
    char *sub = strstr(head, " (");
    if (sub) {
        *sub = 0, sub += 2;
        char *e = strrchr(sub, ')');
        if (e) *e = 0;
    }
    const int tx = HW_X0 + HW_PAD, tw = HW_X1 - HW_X0 - 2 * HW_PAD - 6, top = HW_Y0 + (sub ? 64 : 46), bottom = HW_Y1 - 10;
    clip_area(HW_X0, HW_Y0, HW_X1 + 1, HW_Y1 + 1);
    text_fit(F_NAME, tx, HW_Y0 + 32, tw, head, label_rgb);
    if (sub) text_fit(F_SMALL, tx, HW_Y0 + 50, tw, sub, mix(pane, label_rgb, 190));
    const int total = text_lines(F_BODY, tw, body) * HW_LH;
    hist_max = total > bottom - top ? (float)(total - (bottom - top)) : 0;
    if (hist_scroll > hist_max) hist_scroll = hist_max;
    clip_area(HW_X0, top, HW_X1 + 1, bottom);
    text_wrap(F_BODY, tx, top + fonts[F_BODY].asc - (int)hist_scroll, tw, HW_LH, 1000, body, label_rgb);
    if (hist_max > 0) {   /* where in it you are */
        const float vis = (float)(bottom - top), bar = vis * vis / total;
        const float by = top + (vis - bar) * hist_scroll / hist_max;
        rbox(HW_X1 - 9, by, HW_X1 - 6, by + bar, 1.5f, label_rgb, label_rgb, 0, 0, 120);
    }
    clip_area(0, 0, VIEW_W, VIEW_H);
    frame_to_panel(frame, panel, r);
    grow(r.x0, r.y0, r.x1, r.y1);
}

/* ---- the soft shadow under each console in the row: an oval as wide as most of its outline over a
 * turn, just under its lowest point, darkening only plain background (so never the console) ---- */
#define SH_RY 10        /* the oval's half height */
#define SH_PEAK 0.30f   /* darkest at its middle */
typedef struct { int cx, cy, rx, ok; } shadow_t;
static shadow_t shadows[32];
static uint32_t shade_px[256];   /* the background darkened by each alpha */
static void shadow_colours(void)
{
    for (int a = 0; a < 256; a++) {
        unsigned r = bg_rgb >> 16 & 255, g = bg_rgb >> 8 & 255, b = bg_rgb & 255, k = 255 - a;
        shade_px[a] = 0xff000000u | (r * k + 127) / 255 << 16 | (g * k + 127) / 255 << 8 | (b * k + 127) / 255;
    }
}
static void draw_shadow(uint32_t *panel, const shadow_t *s, int dx)
{
    if (!s->ok) return;
    const uint32_t bgpx = 0xff000000u | bg_rgb;
    const int x0 = s->cx - s->rx + dx, x1 = s->cx + s->rx + dx, y0 = s->cy - SH_RY, y1 = s->cy + SH_RY;
    int drew = 0;
    for (int X = x0 < 0 ? 0 : x0; X <= x1 && X < VIEW_W; X++) {
        const float fx = (X + 0.5f - (s->cx + dx)) / s->rx, fx2 = fx * fx;
        for (int Y = y0 < 0 ? 0 : y0; Y <= y1 && Y < VIEW_H; Y++) {
            const float fy = (Y + 0.5f - s->cy) / SH_RY, q = 1 - fx2 - fy * fy;
            if (q <= 0) continue;
            uint32_t *p = &PANEL_AT(panel, X, Y);
            if (*p != bgpx) continue;                      /* the console, its backdrop or a name: left alone */
            const float a = q * f_sqrt(q) * SH_PEAK;       /* (1 - d)^1.5: soft to the edge */
            *p = shade_px[(int)(a * 255 + 0.5f)];
            drew = 1;
        }
    }
    if (drew) grow(x0, y0, x1, y1);
}

/* ---- models ---- */
#define ASSETS "assets"   /* the look, the models and their histories */
static model_t models[MAX_MODELS];
static char names[MAX_MODELS][64];
static int nmodels;

static int by_name(const void *a, const void *b) { return strcmp(a, b); }
static void find_models(void)
{
    DIR *d = opendir(ASSETS);
    struct dirent *e;
    while (d && (e = readdir(d))) {
        size_t l = strlen(e->d_name);
        if (l > 4 && l < 64 && e->d_name[0] != '.' && !strcmp(e->d_name + l - 4, ".q2m") && nmodels < MAX_MODELS)
            snprintf(names[nmodels++], 64, "%s", e->d_name);
    }
    if (d) closedir(d);
    qsort(names, (size_t)nmodels, sizeof names[0], by_name);
}

static uint8_t *load(const char *name, uint32_t *len)
{
    char path[160];
    snprintf(path, sizeof path, ASSETS "/%s", name);
    FILE *f = fopen(path, "rb");
    if (!f) return 0;
    fseek(f, 0, 2);
    long n = ftell(f);
    fseek(f, 0, 0);
    uint8_t *b = n > 0 && n < (16L << 20) ? malloc((size_t)n) : 0;
    if (b && fread(b, 1, (size_t)n, f) != (size_t)n) free(b), b = 0;
    fclose(f);
    *len = (uint32_t)n;
    return b;
}

/* "01-playstation.q2m" -> "playstation" */
static void console_of(const char *file, char *out, size_t n)
{
    const char *s = file;
    while (*s >= '0' && *s <= '9') s++;
    if (*s == '-' && s > file) s++;
    else s = file;
    snprintf(out, n, "%s", s);
    char *dot = strrchr(out, '.');
    if (dot) *dot = 0;
}

/* ---- state ---- */
static unsigned hold_until;                              /* a drag while inspecting holds the spin until then */
#define DRAG_HOLD_MS 3000
static int playing = 1, wheel_acc, target;               /* target: the console to settle on (unbounded, wraps) */
static int drag_on, x0;
static float pos, pos0, yaw;                             /* pos: carousel position, 1.0 per console */
#define WHEEL_STEP 30      /* wheel travel per console (200 a turn) */
#define SWIPE_PX 50        /* a swipe this far moves one console */
/* the row: the consoles shown (all, or with "Hide uninstalled emulators" only those whose emulator is
 * installed), as indexes into models[]. target and pos count along it; wrap gives the model. */
static int vis[MAX_MODELS], nvis;
static int vpos(int i) { return ((i % nvis) + nvis) % nvis; }
static int wrap(int i) { return vis[vpos(i)]; }
static int ifloor(float x) { int i = (int)x; return x < (float)i ? i - 1 : i; }

/* inspect: the console on screen, full screen, turned, tilted and zoomed by hand */
static int inspect;                       /* asked for: 1 in, 0 out; ins_k eases after it */
static float ins_k, zoom = 1, tilt_extra;
static int idrag, imoved, ix0, iy0, ilx, ily, icon_down, dots_down, help_down;

static int want_quit, want_open = -2, want_downloads;   /* want_open: a console to start (-2 none) */
static char toast[80];
static unsigned toast_until;

static void set_inspect(int on)
{
    inspect = on;
    if (!on) playing = 1, hold_until = now_ms(), hist_open = 0;   /* back in the row it spins again, paused or held */
    if (on) { target = ifloor(pos + 0.5f); pos = (float)target; zoom = 1; tilt_extra = 0; }
}

static void handle(int kind, int a, int x, int y)
{
    if (kind == 'k' && a) {
        if (x == K_RETURN) { if (hist_open) hist_open = 0; else if (inspect) set_inspect(0); else want_quit = 1; }
        else if (x == K_CENTRE) { if (inspect) playing = !playing; else if (!drag_on) want_open = wrap(target); }
        else if (x == K_PLAY) playing = !playing;
    } else if (kind == 'w') {
        if (hist_open) {         /* clockwise scrolls down */
            hist_scroll -= a * 0.6f;
            hist_scroll = hist_scroll < 0 ? 0 : hist_scroll > hist_max ? hist_max : hist_scroll;
        } else if (inspect) {    /* clockwise zooms in */
            zoom *= f_exp(-a * 0.004f);
            zoom = zoom < 0.6f ? 0.6f : zoom > 3 ? 3 : zoom;
        } else if (!drag_on) {
            wheel_acc += a;      /* rising anticlockwise: clockwise is next, as on an iPod */
            while (wheel_acc <= -WHEEL_STEP) { wheel_acc += WHEEL_STEP; target++; }
            while (wheel_acc >= WHEEL_STEP) { wheel_acc -= WHEEL_STEP; target--; }
        }
    } else if (kind == 't') {
        if (a == 'd' && ICON_HIT(x, y)) { icon_down = 1; return; }
        if (a == 'd' && !inspect && DOTS_HIT(x, y)) { dots_down = 1; return; }
        if (a == 'd' && inspect && history[wrap(target)] && DOTS_HIT(x, y)) { help_down = 1; return; }
        if (icon_down || dots_down || help_down) {
            if (a == 'u') {
                if (icon_down && ICON_HIT(x, y)) set_inspect(!inspect);
                if (dots_down && DOTS_HIT(x, y) && !inspect) want_downloads = 1;
                if (help_down && DOTS_HIT(x, y) && inspect) hist_open = !hist_open, hist_scroll = 0;
                icon_down = dots_down = help_down = 0;
            }
            return;
        }
        if (hist_open) {         /* a drag scrolls the history */
            if (a == 'd') hist_drag = 1, hist_y0 = y, hist_scroll0 = hist_scroll;
            else if (a == 'm' && hist_drag) {
                hist_scroll = hist_scroll0 - (float)(y - hist_y0);
                hist_scroll = hist_scroll < 0 ? 0 : hist_scroll > hist_max ? hist_max : hist_scroll;
            } else if (a == 'u') hist_drag = 0;
            return;
        }
        if (inspect) {           /* as in the Lab: sideways turns, up and down tilts */
            if (a == 'd') { idrag = 1; imoved = 0; ix0 = ilx = x; iy0 = ily = y; }
            else if (a == 'm' && idrag) {
                if ((x - ix0) * (x - ix0) + (y - iy0) * (y - iy0) > 64) imoved = 1;
                if (imoved) {
                    hold_until = now_ms() + DRAG_HOLD_MS;   /* the spin waits 3 s after the last drag */
                    yaw += (x - ilx) * 0.012f * 180 / PI_F;
                    tilt_extra += (y - ily) * 0.4f;
                    tilt_extra = tilt_extra > 80 ? 80 : tilt_extra < -80 ? -80 : tilt_extra;
                }
                ilx = x; ily = y;
            } else if (a == 'u') idrag = 0;
            return;
        }
        if (a == 'd') { drag_on = 1; x0 = x; pos0 = pos; wheel_acc = 0; }
        else if (a == 'm' && drag_on && nvis > 1) pos = pos0 - (float)(x - x0) / VIEW_W;   /* the row follows the finger */
        else if (a == 'u' && drag_on) {
            drag_on = 0;
            int dx = x - x0, base = ifloor(pos0 + 0.5f);
            if (nvis > 1) target = dx <= -SWIPE_PX ? base + 1 : dx >= SWIPE_PX ? base - 1 : ifloor(pos + 0.5f);
            if (dx * dx < 100 && y > 60 && y < LABEL_Y + 40) want_open = wrap(base);   /* a tap on the console starts it */
        }
    }
}

static void say(const char *s)
{
    snprintf(toast, sizeof toast, "%s", s);
    toast_until = now_ms() + TOAST_MS;
}

static int experimental_for(int i)
{
    char console[64];
    console_of(names[i], console, sizeof console);
    int e = emu_for_console(console);
    return e >= 0 && games[e].experimental;
}

/* a console with no emulator in the catalogue yet (J2ME): shown in the row as a preview, Centre opens nothing */
static int coming_soon(int i)
{
    char console[64];
    console_of(names[i], console, sizeof console);
    return emu_for_console(console) < 0;
}

static int installed_for(int i)
{
    char console[64];
    console_of(names[i], console, sizeof console);
    int e = emu_for_console(console);
    return e >= 0 && games[e].installed;
}

/* which consoles the row shows; the one on screen stays there if it still shows. With nothing installed
 * and the setting on, all of them: an empty row would leave nothing to look at */
static void rebuild_row(void)
{
    const int was = nvis ? wrap(target) : -1;
    card_scan();
    nvis = 0;
    for (int i = 0; i < nmodels; i++)
        if (!setting_hide_uninstalled() || installed_for(i)) vis[nvis++] = i;
    if (!nvis)
        for (int i = 0; i < nmodels; i++) vis[nvis++] = i;
    target = 0;
    for (int k = 0; k < nvis; k++)
        if (vis[k] == was) target = k;
    pos = (float)target;
    note("row: %d of %d consoles\n", nvis, nmodels);
}

/* The look and models used to sit in the folder itself; now they're in assets/. What an older copy
 * left there goes: into assets/ if assets/ hasn't one of the name (a console of your own), else away,
 * as do the Game Boy Color's model and history, renamed Game Boy. */
static void tidy_assets(void)
{
    DIR *d = opendir(".");
    struct dirent *e;
    mkdir(ASSETS, 0755);
    while (d && (e = readdir(d))) {
        const char *n = e->d_name;
        size_t l = strlen(n);
        int ours = (l > 4 && (!strcmp(n + l - 4, ".q2m") || !strcmp(n + l - 4, ".q2l")))
                   || (l > 4 && n[0] >= '0' && n[0] <= '9' && !strcmp(n + l - 4, ".txt"));
        if (!ours || l > 100) continue;
        char in[120];
        snprintf(in, sizeof in, ASSETS "/%s", n);
        if (!access(in, F_OK) || !strncmp(n, "03-gameboycolor.", 16)) unlink(n);
        else rename(n, in);
        note("tidied %s\n", n);
    }
    if (d) closedir(d);
}

/* the background from Settings (Slate or Sand) in place of the look's; the names and icons in the
 * look's single colour if it has one, else light on a dark background and dark on a light one */
static void apply_background(look_t *look)
{
    bg_rgb = setting_background();
    for (int i = 0; i < 3; i++) look->bg[i] = (bg_rgb >> (16 - 8 * i) & 255) / 255.f;
    if (look->set_color)
        label_rgb = (unsigned)(look->color[0] * 255 + 0.5f) << 16 | (unsigned)(look->color[1] * 255 + 0.5f) << 8
                    | (unsigned)(look->color[2] * 255 + 0.5f);
    else label_rgb = ink_for(bg_rgb);
    shadow_colours();
}

/* Centre on a console: start its emulator, or open Downloads at it */
static int open_console(int i)
{
    char console[64];
    console_of(names[i], console, sizeof console);
    int e = emu_for_console(console);
    if (e < 0) { say(T("Coming soon")); return -1; }
    card_scan();
    return games[e].installed ? e : -2 - e;   /* -2 - e: not installed, Downloads at it */
}

static void start_emu(int e)
{
    data_move_in(); /* in case it made one at the root meanwhile (copied by hand, say) */
    Emu *g = &games[e];
    int r = run_emu(g->dir, g->id, g->env);
    if (r < 0 || (r != 0 && r != 143 && r != 137)) {
        char m[200];
        if (r == -2) snprintf(m, sizeof m, F("%s launch timed out - update emulator"), g->name);
        else if (r < 0) snprintf(m, sizeof m, F("%s couldn't start - check log"), g->name);
        else snprintf(m, sizeof m, F("%s stopped (code %d) - check log"), g->name, r);
        say(m);
        return;
    }
    g->plays++;
    g->last_played = (long)time(0);
    state_save();
}

int app_main(void)
{
    uint32_t len;
    tidy_assets();
    uint8_t *lbuf = load("look.q2l", &len);
    if (!lbuf) { note("look.q2l not found (export it from Q2 ASCII Lab)\n"); return 1; }
    look_t look;
    const char *err = look_parse(&look, lbuf, len);
    if (err) { note("look.q2l: %s\n", err); return 1; }

    find_models();
    int maxv = 0, ok = 0;
    for (int i = 0; i < nmodels; i++) {
        uint8_t *mb = load(names[i], &len);
        err = mb ? model_parse(&models[ok], mb, len, zalloc) : "cannot read";
        if (err) { note("%s: %s\n", names[i], err); continue; }
        if (models[ok].nv > maxv) maxv = models[ok].nv;
        if (ok != i) snprintf(names[ok], 64, "%s", names[i]);
        {   /* its history, if there's a .txt of the same name */
            char hp[72];
            snprintf(hp, sizeof hp, "%.*s.txt", (int)strlen(names[ok]) - 4, names[ok]);
            uint32_t hl;
            uint8_t *hb = load(hp, &hl);
            char *h = hb ? malloc(hl + 1) : 0;
            if (h) memcpy(h, hb, hl), h[hl] = 0;
            free(hb);
            for (char *c = h; c && *c; c++) if (*c == '\r') *c = ' ';
            history[ok] = h;
        }
        ok++;
    }
    nmodels = ok;
    if (!nmodels) { note("no .q2m models in the app's folder (make them with tools/glb2q2m.py)\n"); return 1; }
    catalogue_load();
    settings_load();
    rebuild_row();

    static live_buf_t lb;
    model_t biggest = models[0];
    biggest.nv = maxv;
    err = live_buf_init(&lb, &look, &biggest, zalloc);
    lb.clock = now_ms;
    if (cores() > 1) { lb.par = run_both; lb.sync = barrier; }
    static float fit_c[MAX_MODELS], dy_c[MAX_MODELS], fit_f[MAX_MODELS], dy_f[MAX_MODELS];
    for (int i = 0; i < nmodels; i++) {   /* in the row, and full screen for inspecting */
        live_fit(&look, &models[i], FIT_W, FIT_H, FIT_CY); fit_c[i] = models[i].fit; dy_c[i] = models[i].fit_dy;
        live_fit(&look, &models[i], 0.96f, 0.92f, 0.5f); fit_f[i] = models[i].fit; dy_f[i] = models[i].fit_dy;
        models[i].fit = fit_c[i]; models[i].fit_dy = dy_c[i];
        float hw, h;
        live_extent(&look, &models[i], &hw, &h);
        shadows[i] = (shadow_t){ VIEW_W / 2, (int)(FIT_CY * VIEW_H + h * 0.5f + 3.5f), (int)(hw * 0.85f + 0.5f), hw > 4 };
    }
    uint32_t *panel = zalloc(PANEL_W * PANEL_H * 4);
    frame = zalloc(VIEW_W * VIEW_H * 4);
    if (err || !panel || !frame) { note("not enough memory\n"); return 1; }
    const float spin = look.spin ? look.speed : 0;
    apply_background(&look);

    int px0 = 0, py0 = 0, px1 = -1, py1 = -1;   /* what the panel holds besides background */
    live_clear(&look, panel);
    int whole = 1;                               /* the next frame is copied whole (the screen held something else) */
    unsigned last = now_ms(), log_at = last + 5000, frames = 0, draw_ms = 0, show_ms = 0, worst = 0, skipped = 0;
    float t = 0;
    hold_until = last;
    while (!quit_asked() && !want_quit) {
        int kind, a, b, c;
        while (next_event(&kind, &a, &b, &c)) handle(kind, a, b, c);
        downloads_poll();
        if (want_downloads || want_open != -2) {
            int e = -1;
            if (want_downloads) e = downloads_run(-1, bg_rgb, label_rgb, panel);
            else {
                e = open_console(want_open);
                if (e <= -2) e = downloads_run(-2 - e, bg_rgb, label_rgb, panel);
            }
            want_downloads = 0; want_open = -2;
            if (e >= 0 && !quit_asked()) start_emu(e);
            rebuild_row();   /* an install, an uninstall or the setting can change the row */
            apply_background(&look);
            {   /* the screen held Downloads or an emulator: everything again */
                live_clear(&look, panel);
                px1 = -1;
                whole = 1;
            }
            drag_on = 0; wheel_acc = 0;
            last = now_ms();
            continue;
        }
        unsigned now = now_ms(), dt = now - last;
        if (dt < FRAME_MS) { sleep_ms(FRAME_MS - dt < 4 ? FRAME_MS - dt : 4); continue; }
        last = now;
        if (dt > 250) dt = 250;
        float s = dt / 1000.f;
        if (playing && (int)(now - hold_until) >= 0) yaw += spin * s;
        if (playing) t += s;
        /* inspect eases in and out over about a quarter second; the row holds still meanwhile */
        ins_k += ((inspect ? 1.f : 0.f) - ins_k) * (1 - f_exp(-s / 0.08f));
        if (f_abs(ins_k - inspect) < 0.003f) ins_k = (float)inspect;
        if (ins_k == 0 && !inspect) { zoom = 1; tilt_extra = 0; }
        if (!drag_on && ins_k == 0) {   /* ease to the target: most of the way in about 0.15 s */
            float k = 1 - f_exp(-s / 0.07f), dpos = target - pos;
            pos = f_abs(dpos) < 0.002f ? (float)target : pos + dpos * k;
        }
        int i0 = ifloor(pos), off = (int)((pos - i0) * VIEW_W + 0.5f);
        if (off >= VIEW_W) { i0++; off = 0; }
        const int cur = wrap(i0 + (off > VIEW_W / 2));
        if (yaw > 360) yaw -= 360;
        if (yaw < 0) yaw += 360;
        const int toasting = toast[0] && (int)(toast_until - now) > 0 && ins_k == 0;
        if (!toasting) toast[0] = 0;

        {   /* nothing on screen would change (paused, held after a drag, no spin): no frame at all */
            struct { float yaw, bob, ins_k, zoom, tilt, hs; int i0, off, inspect, hist, toasting, shown; unsigned toast_t; } key = {
                yaw, look.bob != 0 ? t : 0, ins_k, zoom, tilt_extra, hist_scroll, i0, off, inspect, hist_open,
                toasting, nvis, toasting ? toast_until : 0 };
            static char last_key[sizeof key];
            static int have_key;
            if (!whole && have_key && !memcmp(&key, last_key, sizeof key)) { skipped++; sleep_ms(8); continue; }
            memcpy(last_key, &key, sizeof key);
            have_key = 1;
        }
        unsigned ta = now_ms();
        /* clear only what the last frame drew; draw; note what this one draws.
         * During a slide each console draws only the part of it that is on screen, straight into place. */
        if (px1 >= 0) live_clear_rect(&look, panel, px0, py0, px1, py1);
        fx0 = tx0 = VIEW_W; fy0 = ty0 = VIEW_H; fx1 = fy1 = tx1 = ty1 = -1;
        lb.dx0 = VIEW_W; lb.dy0 = VIEW_H; lb.dx1 = lb.dy1 = -1;
        const int shown = wrap(i0);
        model_t *mc = &models[shown];
        if (ins_k > 0) {                 /* inspecting, or on the way: grow to full screen, zoom and tilt as asked */
            float k = ins_k * ins_k * (3 - 2 * ins_k);
            mc->fit = fit_c[shown] + (fit_f[shown] * zoom - fit_c[shown]) * k;
            mc->fit_dy = dy_c[shown] + (dy_f[shown] - dy_c[shown]) * k;
            live_render(&lb, &look, mc, yaw, tilt_extra * k, t, panel, 0);
            mc->fit = fit_c[shown]; mc->fit_dy = dy_c[shown];
        } else {
            live_render(&lb, &look, mc, yaw, 0, t, panel, -off);
            draw_shadow(panel, &shadows[shown], -off);
            draw_label(panel, mc, -off);
            if (off) {
                live_render(&lb, &look, &models[wrap(i0 + 1)], yaw, 0, t, panel, VIEW_W - off);
                draw_shadow(panel, &shadows[wrap(i0 + 1)], VIEW_W - off);
                draw_label(panel, &models[wrap(i0 + 1)], VIEW_W - off);
            }
            if (experimental_for(cur)) draw_line(panel, F_SMALL, 285, T("Experimental - bugs possible"));
            else if (coming_soon(cur)) draw_line(panel, F_SMALL, 285, T("Coming soon"));
            if (toasting) draw_line(panel, F_SMALL, TOAST_Y, toast);
            else draw_pages(panel, nvis, vpos(i0 + (off > VIEW_W / 2)));   /* the page nearest the middle, so bold moves halfway through a slide */
            draw_dots(panel);
        }
        if (inspect && ins_k > 0.5f && history[shown]) {
            if (hist_open) draw_history(panel, history[shown]);
            draw_help(panel);
        }
        draw_icon(panel, inspect);
        rect_t model = { lb.dx0, lb.dy0, lb.dx1, lb.dy1 }, text_r = { tx0, ty0, tx1, ty1 };
        if (lb.dx1 >= 0) grow(lb.dx0, lb.dy0, lb.dx1, lb.dy1);
        px0 = fx0; py0 = fy0; px1 = fx1; py1 = fy1;
        unsigned tb = now_ms();
        /* the text changes only with a slide, a page, a toast or the mode: its signature says when */
        unsigned sig = ins_k > 0 ? 0x80000000u | (unsigned)inspect << 1 | (unsigned)(ins_k > 0.5f) << 2
                                     | (unsigned)hist_open << 3 | (unsigned)(int)hist_scroll << 4
                                 : (((unsigned)wrap(i0) << 10 | (unsigned)off) << 2 | (unsigned)toasting << 1 | (unsigned)inspect);
        if (whole) show_all(panel), whole = 0;
        else show(panel, model, text_r, sig);
#ifdef HOST
        {   /* test build: the page on show must be exactly the whole frame */
            extern int host_bad_frames, host_frames;
            unsigned lw;
            const uint32_t *pg = shown_page(&lw);
            int bad = 0;
            for (int X = 0; X < VIEW_W && !bad; X++)
                if (memcmp(pg + X * lw, panel + X * PANEL_W, PANEL_W * 4)) bad = 1;
            host_frames++; host_bad_frames += bad;
        }
#endif
        unsigned tc = now_ms();
        frames++; draw_ms += tb - ta; show_ms += tc - tb; if (tb - ta > worst) worst = tb - ta;
        if ((int)(tc - log_at) >= 0) {
            note("%s: %u fps (%u unchanged frames not drawn), draw %u.%u ms (worst %u; 3D %u.%u, ASCII %u.%u), show %u.%u ms (%u%% of the screen copied); "
                 "%d triangles, %dx%d cells, %d core%s, pan %s\n",
                 names[cur], frames * 1000 / (tc - log_at + 5000), skipped, draw_ms / frames, draw_ms * 10 / frames % 10, worst,
                 lb.t_raster / frames, lb.t_raster * 10 / frames % 10, lb.t_ascii / frames, lb.t_ascii * 10 / frames % 10,
                 show_ms / frames, show_ms * 10 / frames % 10, show_copied_px(1) / frames * 100 / (VIEW_W * VIEW_H),
                 models[cur].nt, look.cols, look.rows, cores(), cores() > 1 ? "s" : "", can_flip() ? "on" : "off");
            log_at = tc + 5000; frames = draw_ms = show_ms = worst = skipped = 0; lb.t_raster = lb.t_ascii = 0;
        }
    }
    state_save();
#ifdef HOST
    note("host: %d frames shown, %d differed from the whole frame\n", host_frames, host_bad_frames);
#endif
    return 0;
}
