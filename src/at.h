/* Emu Hub: a launcher for emulators on the Shanling Q2 under Q2 Pod. Consoles spin as live ASCII art
 * in a row; Centre starts the console's emulator, "..." manages them (GitHub releases, installed
 * inside this app's folder), the magnifying glass inspects a console full screen.
 *
 * Shared declarations for every file in src/. */
#ifndef AT_H
#define AT_H
#include <stddef.h>
#include <stdint.h>
#include "screen.h"

/* Q2 Pod's AWTK key codes */
#define K_RETURN 170
#define K_PLAY 171
#define K_CENTRE 218
#define K_PREV 222
#define K_NEXT 223

#define MAX_GAMES 32      /* emulators in the catalogue */

/* ---------------------------------------------------------------------------------------------
 * q2.c: the platform */
const char *app_dir(void);     /* this card app's folder */
const char *card_root(void); /* the card's root, /mnt/mmc on the Q2 */
int quit_asked(void);
unsigned now_ms(void);
void sleep_ms(unsigned ms);
/* input: 'k' (a 1 down / 0 up, b code), 't' (a 'd'/'m'/'u', b x, c y), 'w' (a travel, 200 a turn) */
int next_event(int *kind, int *a, int *b, int *c);
/* the screen: a panel-shaped frame (PANEL_W x PANEL_H, see screen.h) shown with only what changed
 * copied: the model's rectangle, then the text's when its signature differs from what that page has */
typedef struct { int x0, y0, x1, y1; } rect_t;
void show(const uint32_t *panel, rect_t model, rect_t text, unsigned sig);
void show_all(const uint32_t *panel); /* everything copied: after an emulator, or a whole new screen */
unsigned show_copied_px(int reset);
const uint32_t *shown_page(unsigned *line_words); /* the page on show (the test build checks it) */
int can_flip(void);
/* runs dir/q2-<id> with Q2 Pod's sound arguments, input relayed; its exit status, -1 if it didn't start */
int run_emu(const char *dir, const char *id, const char *env);
/* the second core: fn(arg, part, 2) on both, back when both are done; 0 if there is no second thread */
typedef void (*part_fn)(void *, int, int);
int cores(void);
void run_both(part_fn fn, void *arg);
void barrier(void);
void note(const char *fmt, ...); /* the log, emuhub.log */

/* ---------------------------------------------------------------------------------------------
 * gfx.c (from iPod Classic: Collection): drawing onto a VIEW_W x VIEW_H landscape frame */
typedef struct { int w, h; uint32_t *px; } Img;
typedef struct { int w, h; const unsigned char *a; } Mask;
typedef struct { short cp, w, h, x, y, adv16; int off; } Glyph;
typedef struct { const Glyph *g; int n, asc, desc; const unsigned char *a; } Font;

/* Ronaldo at the sizes the screens use (tools/font.py) */
enum { F_TITLE, F_NAME, F_BODY, F_SMALL, F_COUNT };
extern const Font fonts[F_COUNT];

/* The Q2 Pod language's texts (q2_lang.h): T a text, F a printf format. Names (emulators, versions)
 * are never looked up. */
#include "q2_lang.h"
#define T q2l_text
#define F q2l_format

extern uint32_t *fb; /* the landscape frame being drawn */
void clip_set(int x0, int y0, int x1, int y1);
void clip_reset(void);
void clip_area(int x0, int y0, int x1, int y1);
uint32_t mix(uint32_t a, uint32_t b, int t);
void blend(int x, int y, uint32_t c, int a);
void fill(int x0, int y0, int x1, int y1, uint32_t c);
void vgrad(int x0, int y0, int x1, int y1, uint32_t top, uint32_t bot);
void hline(int x0, int x1, int y, uint32_t c, int a);
void rbox(float x0, float y0, float x1, float y1, float r, uint32_t c0, uint32_t c1, uint32_t c2, int point, int alpha);
void mask_fill(const Mask *m, int x, int y, uint32_t top, uint32_t bot, int alpha);
void img_draw(const Img *im, int x, int y, int w, int h, float radius, int alpha);
int text_w(int font, const char *s);
int text(int font, int x, int y, const char *s, uint32_t c, int alpha); /* y: the baseline; the end x */
/* s in the middle of the width w at x, smaller or cut short when it's longer */
int text_mid(int font, int x, int y, int w, const char *s, uint32_t c);
int text_fit(int font, int x, int y, int maxw, const char *s, uint32_t c);
int text_wrap(int font, int x, int y, int w, int lh, int max_lines, const char *s, uint32_t c);
int text_lines(int font, int w, const char *s);
Img png_load(const char *path);
void img_free(Img *i);
uint32_t img_average(const Img *im);
int inflate_raw(const uint8_t *in, unsigned inlen, uint8_t *out, unsigned outlen);
/* landscape frame <-> panel, a rectangle of it (screen pixels, inclusive) */
void frame_to_panel(const uint32_t *frame, uint32_t *panel, rect_t r);
void panel_to_frame(const uint32_t *panel, uint32_t *frame, rect_t r);

/* ---------------------------------------------------------------------------------------------
 * net.c (after iPod Classic: Collection's): the catalogue, GitHub releases, installs */
typedef struct {
    char repo[80];     /* owner/name on GitHub */
    char id[16];       /* the card folder less its dot: the repository's name less q2-, lower case */
    char console[64];  /* the models it plays, names separated by spaces ("gameboy nes") */
    char name[40];     /* the emulator's name, e.g. "PSX Emu" */
    char needs[120];   /* what the player brings */
    char keep[120];    /* kept by Uninstall: the player's files and folders ("games bios saves psx.cfg") */
    char folders[80];  /* made in its folder for the player's files ("ROMs Covers") */
    char data[40];     /* a folder at the card's root it kept its files in, moved into its own folder ("q2-n64") */
    char env[160];     /* set for it when it starts: "NAME=value", {card} the card's root, {dir} its folder, several separated by spaces */
    /* from GitHub */
    char latest[32], published[24], notes[600], asset[300];
    unsigned asset_size;
    int checked;       /* 1 asked, 2 answered */
    /* on the card */
    int installed;
    char version[32];  /* the release this launcher installed, "" if not known */
    char dir[320];     /* emus/<id>, or the card's root .<id> for one that must stay there */
    int at_root, plays;      /* at_root: 1 at the card's root, -1 never, 0 as its program says */
    int experimental;       /* catalogue experimental: yes; informational, not a launch restriction */
    int card_hub;            /* catalogue "card: hub": its program's card paths are .emuhub's (net.c) */
    long patch_seen;         /* the program's size when last looked at for that (0: look again) */
    char moves[320];         /* catalogue "move:": SRC>DST folders merged in at start ({card} {hub} {dir}) */
    long last_played;
} Emu;

extern Emu games[MAX_GAMES];
extern int n_games;

void catalogue_load(void);
void card_scan(void);
void state_save(void);
int emu_for_console(const char *console);
void game_dir(const char *id, char *out, size_t n);
#define HUB_LINK "/tmp/eh"   /* a link to .emuhub: "/mnt/mmc" in an emulator's program becomes "/tmp/eh/" */
void hub_link(void);
void data_move_in(void); /* catalogue "data:" folders at the card's root moved into their emulators' */ /* the catalogue's index, -1 if none */

enum { NET_IDLE, NET_BUSY, NET_DONE, NET_FAILED };
typedef struct {
    volatile int state, what, game;
    volatile unsigned got, total;
    char msg[160];
} NetJob;
enum { NJ_REFRESH = 1, NJ_INSTALL };
extern NetJob net;
const char *net_doing(void);   /* the address being fetched, for a crash report */
int net_available(void);
void net_refresh(void);
void net_install(int game);
void net_finish(void);
int update_available(const Emu *g);
int game_uninstall(int game, char *err, size_t errn);

/* ---------------------------------------------------------------------------------------------
 * downloads.c: the "..." screen, drawn whole into fb and copied to the panel. Opens with the
 * emulator sel selected (-1: the first) and returns when closed: an emulator to start, or -1.
 * downloads_poll takes a finished download's results while the consoles show; 1 if one finished. */
int downloads_run(int sel, uint32_t bg, uint32_t ink, uint32_t *panel);
int downloads_poll(void);
void settings_load(void);
uint32_t setting_background(void); /* Settings' background, 0xRRGGBB */
uint32_t ink_for(uint32_t bg);      /* text on it: light on dark, dark on light */
int setting_hide_uninstalled(void); /* the row shows only consoles whose emulator is installed */

/* app.c */
int app_main(void);

#endif
