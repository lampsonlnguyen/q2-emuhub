/* Downloads: the "..." screen. Every emulator in the catalogue, a row each, with what's on the card
 * and what GitHub has: GET, UPDATE or PLAY. Opening it asks GitHub again (at most every few minutes).
 *
 *   wheel           choose a row (or a choice in a sheet)
 *   Centre, a tap   the row's button: GET and UPDATE download; an installed emulator opens a sheet
 *                   (Play, Update, Uninstall, Cancel)
 *   Return, the x   back to the consoles (a download goes on meanwhile)
 *   the gear        Settings (settings.cfg): hide the consoles whose emulator isn't installed; the
 *                   background, Slate or Sand
 *
 * Drawn whole into a landscape frame (gfx.c), in Ronaldo, in the look's colours, and copied to the
 * screen only when something changed. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

#include "at.h"

#define ROW_Y0 74       /* the first row's top */
#define ROW_H 86
#define ROW_X0 16
#define ROW_X1 (VIEW_W - 16)
#define LIST_Y1 282     /* rows end here; the status line is under them */
#define STATUS_Y 306
#define BTN_W 84
#define BTN_H 30
#define CLOSE_CX 326    /* the x, where the consoles' magnifying glass is */
#define CLOSE_CY 40
#define WHEEL_STEP 30
#define CHECK_EVERY 300 /* seconds between GitHub checks on opening */

static uint32_t *frame;

/* ---- settings (settings.cfg in the folder: name=value lines) ---- */
#define SETTINGS "settings.cfg"
static int hide_uninstalled, background = 1;   /* background: 0 slate, 1 sand (the default) */
int setting_hide_uninstalled(void) { return hide_uninstalled; }
static const uint32_t BACKGROUNDS[] = { 0x47515b, 0xd6cbb3 };
static const char *const BG_NAME[] = { "Slate", "Sand" };
#define N_BACKGROUNDS 2
uint32_t setting_background(void) { return BACKGROUNDS[background]; }
/* names and icons: a light ink on a dark background, a dark one on a light background */
uint32_t ink_for(uint32_t bg)
{
    unsigned r = bg >> 16 & 255, g = bg >> 8 & 255, b = bg & 255;
    return r * 299 + g * 587 + b * 114 < 128000 ? 0xe8e6df : 0x1b1b1b;
}

void settings_load(void)
{
    FILE *f = fopen(SETTINGS, "r");
    char line[128];
    int v;
    while (f && fgets(line, sizeof line, f))
        if (sscanf(line, "hide_uninstalled=%d", &v) == 1) hide_uninstalled = v != 0;
        else if (!strncmp(line, "background=", 11))
            for (int k = 0; k < N_BACKGROUNDS; k++)
                if (!strncasecmp(line + 11, BG_NAME[k], strlen(BG_NAME[k]))) background = k;
    if (f) fclose(f);
}

static void settings_save(void)
{
    FILE *f = fopen(SETTINGS ".new", "w");
    if (!f) return;
    fprintf(f, "# Emu Hub settings (Downloads -> the gear)\nhide_uninstalled=%d\nbackground=%s\n", hide_uninstalled,
            BG_NAME[background]);
    if (fclose(f) == 0) rename(SETTINGS ".new", SETTINGS);
}

/* the settings: a row each, a switch on the right */
enum { S_HIDE, S_BACKGROUND, S_COUNT };
static uint32_t BG, INK, DIM, HI;
static void colours(void)
{
    BG = setting_background(), INK = ink_for(BG);
    HI = mix(BG, INK, 40), DIM = mix(BG, INK, 80);
}
static int settings_open, ssel;
static void setting_toggle(int i)
{
    if (i == S_HIDE) hide_uninstalled = !hide_uninstalled;
    if (i == S_BACKGROUND) background = (background + 1) % N_BACKGROUNDS, colours();
    settings_save();
    note("settings: hide uninstalled %d, background %s\n", hide_uninstalled, BG_NAME[background]);
}
static long checked_at;
static char status[400];

/* ---- results of a finished job, whichever screen is showing ---- */
int downloads_poll(void)
{
    if (net.state != NET_DONE && net.state != NET_FAILED) return 0;
    int what = net.what, failed = net.state == NET_FAILED, gi = net.game;
    char msg[160];
    snprintf(msg, sizeof msg, "%s", net.msg);
    net_finish();
    card_scan();
    if (what == NJ_REFRESH) {
        if (failed) snprintf(status, sizeof status, F("Offline: %s"), msg);
        else checked_at = (long)time(0), status[0] = 0;
    } else if (gi >= 0 && gi < n_games) {
        if (failed) snprintf(status, sizeof status, F("%s didn't install: %s"), games[gi].name, msg);
        else snprintf(status, sizeof status, F("%s %s installed"), games[gi].name, games[gi].version);
        if (!failed) games[gi].patch_seen = 0, card_scan();   /* a new program: looked at again */
    }
    net.msg[0] = 0;
    note("downloads: %s %s%s%s\n", what == NJ_REFRESH ? "check" : "install", failed ? "failed: " : "done", failed ? msg : "", "");
    return 1;
}

static int installing(int i) { return net.state == NET_BUSY && net.what == NJ_INSTALL && net.game == i; }
static int busy(void) { return net.state == NET_BUSY; }

static const char *button(const Emu *g, int i)
{
    if (installing(i)) return "";
    if (update_available(g)) return "UPDATE";
    if (g->installed) return "PLAY";
    return "GET";
}

/* ---- the sheet: Play / Update / Uninstall / Cancel, or a question ---- */
enum { A_PLAY, A_UPDATE, A_UNINSTALL, A_YES_UNINSTALL, A_CANCEL };
static const char *const A_NAME[] = { "Play", "Update", "Uninstall", "Uninstall", "Cancel" };
static struct {
    int open, game, n, sel;
    int act[5];
    char title[160], sub[200];
} sh;

static void sheet_actions(int gi)
{
    const Emu *g = &games[gi];
    sh.open = 1, sh.game = gi, sh.n = 0, sh.sel = 0;
    snprintf(sh.title, sizeof sh.title, "%s", g->name);
    if (g->experimental && g->version[0]) snprintf(sh.sub, sizeof sh.sub, F("Experimental - %s"), g->version);
    else if (g->experimental) snprintf(sh.sub, sizeof sh.sub, "%s", T("Experimental - bugs possible"));
    else if (g->version[0]) snprintf(sh.sub, sizeof sh.sub, F("Version %s"), g->version);
    else snprintf(sh.sub, sizeof sh.sub, "%s", T("Installed"));
    sh.act[sh.n++] = A_PLAY;
    if (update_available(g)) sh.act[sh.n++] = A_UPDATE;
    sh.act[sh.n++] = A_UNINSTALL;
    sh.act[sh.n++] = A_CANCEL;
}

static void sheet_confirm(int gi)
{
    const Emu *g = &games[gi];
    sh.open = 1, sh.game = gi, sh.n = 0, sh.sel = 1;
    snprintf(sh.title, sizeof sh.title, F("Uninstall %s?"), g->name);
    snprintf(sh.sub, sizeof sh.sub, "%s", g->keep[0] ? T("Games, BIOS and saves stay.") : "");
    sh.act[sh.n++] = A_YES_UNINSTALL;
    sh.act[sh.n++] = A_CANCEL;
}

/* the sheet's box and its rows, for drawing and taps */
#define SH_W 270
#define SH_ROW 34
static void sheet_box(int *x0, int *y0, int *x1, int *y1)
{
    int h = 58 + sh.n * SH_ROW + 10;
    *x0 = (VIEW_W - SH_W) / 2, *x1 = *x0 + SH_W;
    *y0 = (VIEW_H - h) / 2, *y1 = *y0 + h;
}

/* ---- the list ---- */
static int sel, scroll, wheel_acc;

static int row_top(int i) { return ROW_Y0 + i * ROW_H - scroll; }
static void keep_visible(void)
{
    if (row_top(sel) < ROW_Y0) scroll = sel * ROW_H;
    if (row_top(sel) + ROW_H > LIST_Y1) scroll = (sel + 1) * ROW_H - (LIST_Y1 - ROW_Y0);
    if (scroll < 0) scroll = 0;
}

static void start_install(int gi)
{
    if (busy()) {
        snprintf(status, sizeof status, "%s", T(net.what == NJ_INSTALL ? "One download at a time" : "Checking GitHub first..."));
        return;
    }
    if (!net_available()) {
        snprintf(status, sizeof status, "%s", T("No libcurl on this firmware: downloads can't run"));
        return;
    }
    if (!games[gi].asset[0]) {
        if (games[gi].checked == 2) snprintf(status, sizeof status, F("%s has no release with a card zip yet"), games[gi].name);
        else net_refresh(), snprintf(status, sizeof status, F("Asking GitHub for %s first"), games[gi].name);
        return;
    }
    status[0] = 0;
    net_install(gi);
}

/* the row's button, or the sheet. Returns an emulator to start, else -1 */
static int primary(int gi)
{
    const Emu *g = &games[gi];
    if (installing(gi)) return -1;
    if (g->installed) { sheet_actions(gi); return -1; }
    start_install(gi);
    return -1;
}

static int choose(void)
{
    int gi = sh.game, a = sh.act[sh.sel];
    sh.open = 0;
    switch (a) {
    case A_PLAY: return gi;
    case A_UPDATE: start_install(gi); break;
    case A_UNINSTALL: sheet_confirm(gi); break;
    case A_YES_UNINSTALL: {
        char err[160];
        if (installing(gi)) break;
        if (game_uninstall(gi, err, sizeof err)) snprintf(status, sizeof status, F("%s uninstalled"), games[gi].name);
        else snprintf(status, sizeof status, F("%s couldn't be uninstalled: %s"), games[gi].name, err);
        card_scan();
        break;
    }
    default: break;
    }
    return -1;
}

/* ---- drawing ---- */
/* the cross, as the consoles' inspect mode draws it (app.c, draw_icon): two 2.5 px strokes between
 * (-8, -8) and (8, 8) */
static float seg_d(float px, float py, float ax, float ay, float bx, float by)
{
    float vx = bx - ax, vy = by - ay, t = ((px - ax) * vx + (py - ay) * vy) / (vx * vx + vy * vy);
    t = t < 0 ? 0 : t > 1 ? 1 : t;
    float dx = px - (ax + t * vx), dy = py - (ay + t * vy), d2 = dx * dx + dy * dy, r = d2;
    if (d2 > 0) for (int k = 0; k < 8; k++) r = 0.5f * (r + d2 / r);   /* square root */
    return d2 > 0 ? r : 0;
}
static void cross(int cx, int cy, uint32_t c)
{
    for (int y = cy - 14; y <= cy + 14; y++)
        for (int x = cx - 14; x <= cx + 14; x++) {
            float px = x + 0.5f - cx, py = y + 0.5f - cy;
            float d1 = seg_d(px, py, -8, -8, 8, 8), d2 = seg_d(px, py, -8, 8, 8, -8), d = d1 < d2 ? d1 : d2;
            float a = 1.25f + 0.5f - d;
            if (a > 0) blend(x, y, c, a >= 1 ? 255 : (int)(a * 255 + 0.5f));
        }
}

static void progress(int x0, int y, int x1, unsigned got, unsigned total)
{
    rbox((float)x0, (float)y, (float)x1, (float)y + 8, 4, DIM, DIM, 0, 0, 255);
    int w = total ? (int)((x1 - x0) * (unsigned long long)(got > total ? total : got) / total) : 0;
    if (w >= 8) rbox((float)x0, (float)y, (float)(x0 + w), (float)y + 8, 4, INK, INK, 0, 0, 255);
}

static void size_text(unsigned b, char *s, size_t n)
{
    if (b >= 1048576) snprintf(s, n, "%.1f MB", b / 1048576.0);
    else snprintf(s, n, "%u KB", (b + 1023) / 1024);
}

static void row_status(const Emu *g, int i, char *m, size_t n)
{
    if (installing(i)) {
        char sz[24];
        size_text(net.total ? net.total : net.got, sz, sizeof sz);
        if (net.total) snprintf(m, n, F("Downloading: %u%% of %s"), (unsigned)(net.got * 100ull / net.total), sz);
        else snprintf(m, n, F("Downloading: %s"), sz);
    } else if (update_available(g)) snprintf(m, n, F("%s installed, %s out"), g->version[0] ? g->version : T("An older one"), g->latest);
    else if (g->installed && g->version[0]) snprintf(m, n, F("%s: %s"), T("Installed"), g->version);
    else if (g->installed) snprintf(m, n, "%s", T("Installed"));
    else if (g->asset[0]) {
        char sz[24];
        size_text(g->asset_size, sz, sizeof sz);
        snprintf(m, n, "%s, %s", g->latest[0] ? g->latest : T("Ready"), sz);
    }
    else if (g->checked == 2) snprintf(m, n, "%s", T("No release with a card zip yet"));
    else snprintf(m, n, "%s", T("Not installed"));
}

/* a gear: eight teeth around a hole, drawn 4 x 4 per pixel */
static void gear(int cx, int cy, uint32_t c)
{
    for (int y = cy - 12; y <= cy + 12; y++)
        for (int x = cx - 12; x <= cx + 12; x++) {
            int cov = 0;
            for (int sy = 0; sy < 4; sy++)
                for (int sx = 0; sx < 4; sx++) {
                    float px = x + (sx + 0.5f) / 4 - cx, py = y + (sy + 0.5f) / 4 - cy;
                    float r2 = px * px + py * py, r = 0;
                    if (r2 > 0) { float g = r2; r = g; for (int k = 0; k < 6; k++) r = 0.5f * (r + g / r); }
                    /* teeth: the outer radius steps out where the angle is near one of eight */
                    float ang = 0;
                    if (r > 0) {
                        float ax = px / r, ay = py / r, best = -2;
                        for (int k = 0; k < 8; k++) {
                            static const float C[8] = { 1, .70711f, 0, -.70711f, -1, -.70711f, 0, .70711f };
                            static const float S[8] = { 0, .70711f, 1, .70711f, 0, -.70711f, -1, -.70711f };
                            float d = ax * C[k] + ay * S[k];
                            if (d > best) best = d;
                        }
                        ang = best;   /* cos of the angle to the nearest tooth */
                    }
                    float outer = ang > 0.955f ? 10.5f : 8.0f;
                    if (r <= outer && r >= 3.4f) cov++;
                }
            if (cov) blend(x, y, c, cov * 255 / 16);
        }
}

static void toggle_switch(int x1, int cy, int on)
{
    const int w = 44, h = 24, x0 = x1 - w;
    rbox((float)x0, (float)(cy - h / 2), (float)x1, (float)(cy + h / 2), h / 2.f, on ? INK : DIM, on ? INK : DIM, 0, 0, 255);
    const float kx = on ? x1 - h / 2.f : x0 + h / 2.f;
    rbox(kx - 9, cy - 9.f, kx + 9, cy + 9.f, 9, on ? BG : mix(BG, INK, 200), on ? BG : mix(BG, INK, 200), 0, 0, 255);
}

static const char *const S_NAME[S_COUNT] = { "Hide uninstalled emulators", "Background" };
static const char *const S_SUB[S_COUNT] = { "Only consoles you can play", "Slate or Sand" };
static int s_value(int i) { return i == S_HIDE ? hide_uninstalled : 0; }

static void draw_settings(void)
{
    fb = frame;
    clip_area(0, 0, VIEW_W, VIEW_H);
    fill(0, 0, VIEW_W, VIEW_H, BG);
    const char *title = T("Settings");
    text(F_TITLE, (VIEW_W - text_w(F_TITLE, title)) / 2, 50, title, INK, 255);
    cross(CLOSE_CX, CLOSE_CY, INK);
    for (int i = 0; i < S_COUNT; i++) {
        const int y = ROW_Y0 + i * 70, tx = ROW_X0 + 16, sx1 = ROW_X1 - 14;
        if (i == ssel) rbox(ROW_X0, (float)y, ROW_X1, (float)(y + 62), 12, HI, HI, 0, 0, 255);
        text_fit(F_BODY, tx, y + 27, sx1 - 44 - 12 - tx, T(S_NAME[i]), INK);
        text_fit(F_SMALL, tx, y + 47, sx1 - 44 - 12 - tx, T(S_SUB[i]), mix(BG, INK, 190));
        if (i == S_BACKGROUND) {   /* the choice in a pill, with its colour as a dot */
            const char *v = T(BG_NAME[background]);
            const int pw = text_w(F_BODY, v) + 44, px0 = sx1 - pw, cy = y + 31;
            rbox((float)px0, cy - 14.f, (float)sx1, cy + 14.f, 14, INK, INK, 0, 0, 255);
            rbox(px0 + 8.f, cy - 7.f, px0 + 22.f, cy + 7.f, 7, BG, BG, 0, 0, 255);
            text(F_BODY, px0 + 30, cy + fonts[F_BODY].asc / 2 - 1, v, BG, 255);
        } else toggle_switch(sx1, y + 31, s_value(i));
    }
}

static void draw(void)
{
    if (settings_open) { draw_settings(); return; }
    fb = frame;
    clip_area(0, 0, VIEW_W, VIEW_H);
    fill(0, 0, VIEW_W, VIEW_H, BG);
    const char *title = T("Downloads");
    text(F_TITLE, (VIEW_W - text_w(F_TITLE, title)) / 2, 50, title, INK, 255);
    cross(CLOSE_CX, CLOSE_CY, INK);
    gear(VIEW_W - CLOSE_CX, CLOSE_CY, INK);

    clip_area(0, ROW_Y0 - 4, VIEW_W, LIST_Y1);
    if (!n_games) text_mid(F_BODY, 24, 160, VIEW_W - 48, T("No emulators in catalog.txt"), INK);
    for (int i = 0; i < n_games; i++) {
        const Emu *g = &games[i];
        int y = row_top(i);
        if (y + ROW_H < ROW_Y0 || y > LIST_Y1) continue;
        if (i == sel) rbox(ROW_X0, (float)y, ROW_X1, (float)(y + ROW_H - 6), 12, HI, HI, 0, 0, 255);
        const int tx = ROW_X0 + 16, bx1 = ROW_X1 - 14, bx0 = bx1 - BTN_W, by = y + 14;
        text_fit(F_NAME, tx, y + 32, bx0 - tx - 8, g->name, INK);
        /* "Experimental" beside the name, whole; past a long name ("Neo Geo Pocket") it leads the
         * status line instead, never cut short */
        int badge_inline = 0;
        if (g->experimental) {
            int ex = tx + text_w(F_NAME, g->name) + 8;
            badge_inline = ex + text_w(F_SMALL, T("Experimental")) <= bx0 - 8;
            if (badge_inline) text_fit(F_SMALL, ex, y + 32, bx0 - ex - 8, T("Experimental"), INK);
        }
        char m[256], ms[400];
        row_status(g, i, m, sizeof m);
        if (g->experimental && !badge_inline) snprintf(ms, sizeof ms, F("Experimental - %s"), m);
        else snprintf(ms, sizeof ms, "%s", m);
        text_fit(F_SMALL, tx, y + 53, bx0 - tx - 8, ms, INK);
        if (g->needs[0]) {
            char nd[256];
            snprintf(nd, sizeof nd, F("Needs %s"), T(g->needs));
            text_fit(F_SMALL, tx, y + 70, ROW_X1 - 14 - tx, nd, mix(BG, INK, 170));
        }
        const char *b = T(button(g, i));
        if (installing(i)) progress(bx0, by + BTN_H / 2 - 4, bx1, net.got, net.total);
        else if (b[0]) {
            rbox((float)bx0, (float)by, (float)bx1, (float)(by + BTN_H), BTN_H / 2.f, INK, INK, 0, 0, 255);
            text_mid(F_BODY, bx0 + 6, by + BTN_H / 2 + fonts[F_BODY].asc / 2 - 1, BTN_W - 12, b, BG);
        }
    }
    clip_area(0, 0, VIEW_W, VIEW_H);

    char line[400];
    if (busy() && net.what == NJ_REFRESH) snprintf(line, sizeof line, "%s", T("Checking GitHub..."));
    else if (status[0]) snprintf(line, sizeof line, "%s", status);
    else if (checked_at) {
        struct tm tm;
        time_t tt = checked_at;
        localtime_r(&tt, &tm);
        snprintf(line, sizeof line, F("Checked GitHub at %02d:%02d"), tm.tm_hour, tm.tm_min);
    } else line[0] = 0;
    if (line[0]) {
        int w = text_w(F_SMALL, line);
        if (w > VIEW_W - 24) text_mid(F_SMALL, q2l_on() ? 28 : 12, STATUS_Y, VIEW_W - (q2l_on() ? 56 : 24), line, INK);
        else text(F_SMALL, (VIEW_W - w) / 2, STATUS_Y, line, INK, 255);
    }

    if (sh.open) {
        for (int y = 0; y < VIEW_H; y++)   /* the list dims under it */
            for (int x = 0; x < VIEW_W; x++) frame[y * VIEW_W + x] = mix(frame[y * VIEW_W + x], BG, 150);
        int x0, y0, x1, y1;
        sheet_box(&x0, &y0, &x1, &y1);
        rbox((float)x0, (float)y0, (float)x1, (float)y1, 14, INK, INK, 0, 0, 255);
        rbox((float)x0 + 2, (float)y0 + 2, (float)x1 - 2, (float)y1 - 2, 12, BG, BG, 0, 0, 255);
        text_fit(F_BODY, x0 + 16, y0 + 26, SH_W - 32, sh.title, INK);
        text_fit(F_SMALL, x0 + 16, y0 + 46, SH_W - 32, sh.sub, mix(BG, INK, 190));
        for (int k = 0; k < sh.n; k++) {
            int ry = y0 + 58 + k * SH_ROW;
            if (k == sh.sel) rbox((float)x0 + 8, (float)ry, (float)x1 - 8, (float)(ry + SH_ROW - 4), 10, INK, INK, 0, 0, 255);
            text_fit(F_BODY, x0 + 20, ry + SH_ROW / 2 + fonts[F_BODY].asc / 2 - 2, SH_W - 40, T(A_NAME[sh.act[k]]), k == sh.sel ? BG : INK);
        }
    }
}

static int hit(int x, int y, int x0, int y0, int x1, int y1) { return x >= x0 && x < x1 && y >= y0 && y < y1; }

/* a tap: what it did, an emulator to start (>= 0), -2 to close, else -1 */
static int tap(int x, int y)
{
    if (settings_open) {
        if (hit(x, y, VIEW_W - 84, 0, VIEW_W, 72) || hit(x, y, 0, 0, 84, 72)) { settings_open = 0; return -1; }
        for (int i = 0; i < S_COUNT; i++)
            if (hit(x, y, ROW_X0, ROW_Y0 + i * 70, ROW_X1, ROW_Y0 + i * 70 + 62)) ssel = i, setting_toggle(i);
        return -1;
    }
    if (sh.open) {
        int x0, y0, x1, y1;
        sheet_box(&x0, &y0, &x1, &y1);
        if (!hit(x, y, x0, y0, x1, y1)) { sh.open = 0; return -1; }
        int k = (y - (y0 + 58)) / SH_ROW;
        if (y >= y0 + 58 && k >= 0 && k < sh.n) { sh.sel = k; return choose(); }
        return -1;
    }
    if (hit(x, y, VIEW_W - 84, 0, VIEW_W, 72)) return -2;
    if (hit(x, y, 0, 0, 84, 72)) { settings_open = 1, ssel = 0; return -1; }
    for (int i = 0; i < n_games; i++) {
        int ry = row_top(i);
        if (ry < ROW_Y0 - ROW_H || !hit(x, y, ROW_X0, ry > ROW_Y0 ? ry : ROW_Y0, ROW_X1, ry + ROW_H > LIST_Y1 ? LIST_Y1 : ry + ROW_H)) continue;
        sel = i;
        keep_visible();
        return primary(i);
    }
    return -1;
}

int downloads_run(int first, uint32_t bg, uint32_t ink, uint32_t *panel)
{
    if (!frame && !(frame = malloc(VIEW_W * VIEW_H * 4))) return -1;
    (void)bg, (void)ink;
    colours();
    sel = first >= 0 && first < n_games ? first : 0, scroll = 0, wheel_acc = 0, sh.open = 0, settings_open = 0;
    keep_visible();
    card_scan();
    if (!busy() && net_available() && (!checked_at || (long)time(0) - checked_at > CHECK_EVERY)) net_refresh();
    note("downloads: open at %d\n", sel);

    int result = -1, dirty = 1, down = 0, dx = 0, dy = 0, moved = 0;
    unsigned last = 0, sig = 0;
    while (!quit_asked()) {
        int kind, a, b, c;
        while (next_event(&kind, &a, &b, &c)) {
            dirty = 1;
            if (kind == 'k' && a) {
                if (b == K_RETURN) { if (settings_open) settings_open = 0; else if (sh.open) sh.open = 0; else result = -2; }
                else if (b == K_CENTRE) {
                    if (settings_open) setting_toggle(ssel);
                    else result = sh.open ? choose() : n_games ? primary(sel) : -1;
                }
            } else if (kind == 'w') {
                wheel_acc += a;
                int *s = settings_open ? &ssel : sh.open ? &sh.sel : &sel, n = settings_open ? S_COUNT : sh.open ? sh.n : n_games;
                while (wheel_acc <= -WHEEL_STEP) wheel_acc += WHEEL_STEP, *s += *s < n - 1;
                while (wheel_acc >= WHEEL_STEP) wheel_acc -= WHEEL_STEP, *s -= *s > 0;
                if (!sh.open && !settings_open) keep_visible();
            } else if (kind == 't') {
                if (a == 'd') down = 1, dx = b, dy = c, moved = 0;
                else if (a == 'm' && down) {
                    if ((b - dx) * (b - dx) + (c - dy) * (c - dy) > 100) moved = 1;
                } else if (a == 'u' && down) {
                    down = 0;
                    if (!moved) result = tap(b, c);
                }
            }
            if (result != -1) break;
        }
        if (result >= 0 || result == -2) break;
        result = -1;
        if (downloads_poll()) dirty = 1;
        unsigned now = now_ms();
        if (busy() && now - last > 150) dirty = 1;   /* progress */
        if (!dirty) { sleep_ms(15); continue; }
        dirty = 0, last = now;
        draw();
        frame_to_panel(frame, panel, (rect_t){ 0, 0, VIEW_W - 1, VIEW_H - 1 });
        show(panel, (rect_t){ 0, 0, VIEW_W - 1, VIEW_H - 1 }, (rect_t){ 0, 0, -1, -1 }, ++sig);
    }
    state_save();
    note("downloads: closed%s%s\n", result >= 0 ? ", starting " : "", result >= 0 ? games[result].id : "");
    return result >= 0 ? result : -1;
}
