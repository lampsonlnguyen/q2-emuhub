/* Emu Hub's platform layer: the Shanling Q2 under Q2 Pod, as a card game, with a launcher's part
 * (after iPod Classic: Collection's src/q2.c, github.com/Carbon-66/Q2-iPodGames).
 *
 * Q2 Pod (github.com/DiamondBond/q2-pod, docs/internals.md "Card games") forks this binary from
 * Library -> Games, since /mnt/mmc/.emuhub/q2app holds game=1. While it runs, demo stops painting:
 *
 *   screen  /dev/fb0: the portrait panel, 320 x 375, 32 bpp, two pages. The view is landscape,
 *           375 x 320: view pixel (X, Y) is the panel's row X, column 319 - Y (screen.h).
 *   input   text datagrams on /tmp/q2-emuhub.input.sock: "k d CODE" / "k u CODE",
 *           "t d|m|u X Y" and "w N" (wheel travel, 200 a turn, rising anticlockwise). Return held
 *           700 ms is Q2 Pod's: it TERMs us.
 *   sound   audio=2: the music plays on while the consoles show. An emulator that takes the sound at
 *           its start (its q2app's audio=1) gets it from Q2 Pod first, by /tmp/q2-emuhub.audio, as
 *           its arguments; one that asks as it goes (audio=2) asks through the same file, mirrored.
 *   view    gameview=1: all five buttons come to us; an emulator's Now Playing (gameview=1 too), dim,
 *           volume and quit files are mirrored the same way. Return held ends one without gameview=1,
 *           as Q2 Pod would.
 *
 * Starting an emulator: Q2 Pod only knows about us, so we fork its own binary (q2-<id> in its folder,
 * .emuhub/emus/<id>, run from there, with our argv[1] and argv[2] and the catalogue's env:) and pass every datagram on to
 * its socket, /tmp/q2-<id>.input.sock, untouched. It draws to /dev/fb0 itself and hands back the page
 * we last showed when it ends; then everything is drawn and copied again. A held Return ends it all:
 * Q2 Pod TERMs us and we TERM the emulator (the kernel TERMs it too if we die first). */
#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

#include "at.h"

#define VERSION "2.0"
#define APP_ID "emuhub"
#define APP_DIR "/mnt/mmc/.emuhub"
#define INPUT_SOCK "/tmp/q2-emuhub.input.sock"
#define LOG_FILE "emuhub.log"

#define FBIOGET_VSCREENINFO 0x4600
#define FBIOGET_FSCREENINFO 0x4602
#define FBIOPAN_DISPLAY 0x4606
#define PR_SET_PDEATHSIG 1

int prctl(int, unsigned long, unsigned long, unsigned long, unsigned long);
long syscall(long, ...);
int app_main(void);

static char dir[256], root[256];
static const char *snd_dev, *snd_vol;
const char *app_dir(void) { return dir; }
const char *card_root(void) { return root; }

static volatile sig_atomic_t quit_flag;
int quit_asked(void) { return quit_flag; }
static void on_term(int sig) { (void)sig; quit_flag = 1; }

unsigned now_ms(void)
{
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (unsigned)t.tv_sec * 1000u + (unsigned)(t.tv_nsec / 1000000);
}
void sleep_ms(unsigned ms) { usleep(ms * 1000); }

void note(const char *fmt, ...)
{
    va_list ap;
    va_start(ap, fmt);
    vprintf(fmt, ap);
    va_end(ap);
    fflush(stdout);
}

/* ---------------------------------------------------------------------------------------------
 * Screen: two pages, flipped; each page gets copied only what it lacks */

static struct {
    int fd, open, can_pan;
    unsigned var[40], fix[20];
    uint8_t *mem;
    unsigned line, yres, page, page0;
} fbd = { .fd = -1 };

static rect_t pg_m[2], pg_t[2];
static unsigned pg_sig[2];
static unsigned copied;

static void pages_unknown(void) /* both pages hold who knows what: copy everything next time */
{
    for (int i = 0; i < 2; i++) {
        pg_m[i] = (rect_t){ 0, 0, VIEW_W - 1, VIEW_H - 1 };
        pg_t[i] = (rect_t){ 0, 0, -1, -1 };
        pg_sig[i] = 0xffffffffu;
    }
}

static int fb_open(void)
{
    fbd.fd = open("/dev/fb0", O_RDWR | O_CLOEXEC);
    if (fbd.fd < 0 || ioctl(fbd.fd, FBIOGET_VSCREENINFO, fbd.var) || ioctl(fbd.fd, FBIOGET_FSCREENINFO, fbd.fix))
        return 0;
    fbd.line = fbd.fix[11];
    fbd.yres = fbd.var[1];
    if (fbd.var[0] != PANEL_W || fbd.yres != PANEL_H || fbd.var[6] != 32 || fbd.line < PANEL_W * 4) return 0;
    unsigned pages = fbd.var[3] / fbd.yres;
    fbd.can_pan = pages >= 2 && fbd.fix[5] >= 2 * fbd.yres * fbd.line;
    fbd.mem = mmap(0, fbd.fix[5], PROT_READ | PROT_WRITE, MAP_SHARED, fbd.fd, 0);
    if (fbd.mem == MAP_FAILED) return 0;
    fbd.page = fbd.page0 = fbd.var[5] / fbd.yres > 1 ? 0 : fbd.var[5] / fbd.yres;
    fbd.open = 1;
    pages_unknown();
    return 1;
}

int can_flip(void) { return fbd.can_pan; }

static void grow_rect(rect_t *a, rect_t b)
{
    if (b.x1 < b.x0 || b.y1 < b.y0) return;
    if (a->x1 < a->x0 || a->y1 < a->y0) { *a = b; return; }
    if (b.x0 < a->x0) a->x0 = b.x0;
    if (b.y0 < a->y0) a->y0 = b.y0;
    if (b.x1 > a->x1) a->x1 = b.x1;
    if (b.y1 > a->y1) a->y1 = b.y1;
}

static void copy_rect(uint8_t *dst, const uint32_t *panel, rect_t r)
{
    if (r.x0 < 0) r.x0 = 0;
    if (r.y0 < 0) r.y0 = 0;
    if (r.x1 >= VIEW_W) r.x1 = VIEW_W - 1;
    if (r.y1 >= VIEW_H) r.y1 = VIEW_H - 1;
    if (r.x1 < r.x0 || r.y1 < r.y0) return;
    const int c0 = VIEW_H - 1 - r.y1, c1 = VIEW_H - 1 - r.y0;   /* screen rows -> panel columns */
    for (int X = r.x0; X <= r.x1; X++) {                         /* screen columns -> panel rows */
        uint32_t *d = (uint32_t *)(dst + X * fbd.line);
        const uint32_t *s = panel + X * PANEL_W;
        for (int i = c0; i <= c1; i++) d[i] = s[i];
    }
    copied += (unsigned)(r.x1 - r.x0 + 1) * (unsigned)(r.y1 - r.y0 + 1);
}

/* A page gets copied the model's rectangle it showed and the one it shows now, and the text's only
 * when the text's signature differs from what that page has. */
void show(const uint32_t *panel, rect_t model, rect_t text, unsigned sig)
{
    if (!fbd.open) return;
    unsigned target = fbd.can_pan ? fbd.page ^ 1 : fbd.page;
    uint8_t *dst = fbd.mem + target * fbd.yres * fbd.line;
    rect_t m = model, t = { 0, 0, -1, -1 };
    grow_rect(&m, pg_m[target]);
    if (sig != pg_sig[target]) { t = text; grow_rect(&t, pg_t[target]); }
    if (t.x1 >= t.x0 && m.x1 >= m.x0 && !(t.x0 > m.x1 || t.x1 < m.x0 || t.y0 > m.y1 || t.y1 < m.y0)) {
        grow_rect(&m, t);
        t.x1 = -1;
    }
    copy_rect(dst, panel, m);
    copy_rect(dst, panel, t);
    pg_m[target] = model; pg_t[target] = text; pg_sig[target] = sig;
    if (fbd.can_pan) {
        fbd.var[4] = 0; fbd.var[5] = target * fbd.yres;
        if (ioctl(fbd.fd, FBIOPAN_DISPLAY, fbd.var)) {   /* no flipping: one page, drawn in place */
            fbd.can_pan = 0;
            pages_unknown();
            show(panel, model, text, sig);
            return;
        }
        fbd.page = target;
    }
}

void show_all(const uint32_t *panel)
{
    pages_unknown();
    rect_t all = { 0, 0, VIEW_W - 1, VIEW_H - 1 }, none = { 0, 0, -1, -1 };
    show(panel, all, none, 0xfffffffeu);
    pg_m[fbd.page] = all;   /* everything is on that page now; the other still needs all of it */
}

unsigned show_copied_px(int reset) { unsigned c = copied; if (reset) copied = 0; return c; }

/* the shown page, for the test build's check */
const uint32_t *shown_page(unsigned *line_words)
{
    *line_words = fbd.line / 4;
    return (const uint32_t *)(fbd.mem + fbd.page * fbd.yres * fbd.line);
}

/* A held Return during an emulator: Q2 Pod TERMs us, we TERM it, it pans back to the page we last
 * showed, and we pan back to Q2 Pod's own before Q2 Pod repaints. So the emulator's last frame is
 * copied onto the page not showing first (iPod Classic: Collection's fix for a flash of the store). */
static void fb_hide_launcher(void)
{
    if (!fbd.open || !fbd.can_pan) return;
    unsigned var[40];
    if (ioctl(fbd.fd, FBIOGET_VSCREENINFO, var)) return;
    unsigned shown = var[5] / fbd.yres, other = shown ^ 1;
    if (shown < 2) memcpy(fbd.mem + other * fbd.yres * fbd.line, fbd.mem + shown * fbd.yres * fbd.line, (size_t)fbd.yres * fbd.line);
}

static void fb_close(void)
{
    if (!fbd.open) return;
    if (fbd.can_pan && fbd.page != fbd.page0) fbd.var[4] = 0, fbd.var[5] = fbd.page0 * fbd.yres, ioctl(fbd.fd, FBIOPAN_DISPLAY, fbd.var);
    fbd.open = 0;
}

void frame_to_panel(const uint32_t *frame, uint32_t *panel, rect_t r)
{
    for (int X = r.x0 < 0 ? 0 : r.x0; X <= r.x1 && X < VIEW_W; X++)
        for (int Y = r.y0 < 0 ? 0 : r.y0; Y <= r.y1 && Y < VIEW_H; Y++)
            PANEL_AT(panel, X, Y) = frame[Y * VIEW_W + X] | 0xff000000u;
}

void panel_to_frame(const uint32_t *panel, uint32_t *frame, rect_t r)
{
    for (int X = r.x0 < 0 ? 0 : r.x0; X <= r.x1 && X < VIEW_W; X++)
        for (int Y = r.y0 < 0 ? 0 : r.y0; Y <= r.y1 && Y < VIEW_H; Y++)
            frame[Y * VIEW_W + X] = PANEL_AT(panel, X, Y);
}

/* ---------------------------------------------------------------------------------------------
 * Input */

static int sock = -1;

static int parse(const char *m, int *kind, int *a, int *b, int *c)
{
    char ch = 0;
    int x = 0, y = 0;
    if (sscanf(m, "k %c %d", &ch, &x) == 2 && (ch == 'd' || ch == 'u')) return *kind = 'k', *a = ch == 'd', *b = x, *c = 0, 1;
    if (sscanf(m, "t %c %d %d", &ch, &x, &y) == 3 && (ch == 'd' || ch == 'm' || ch == 'u')) return *kind = 't', *a = ch, *b = x, *c = y, 1;
    if (sscanf(m, "w %d", &x) == 1) return *kind = 'w', *a = x, *b = *c = 0, 1;
    return 0;
}

int next_event(int *kind, int *a, int *b, int *c)
{
    char m[64];
    ssize_t n;
    while (sock >= 0 && (n = recv(sock, m, sizeof m - 1, MSG_DONTWAIT)) > 0) {
        m[n] = 0;
        if (parse(m, kind, a, b, c)) return 1;
    }
    return 0;
}

static int input_open(void)
{
    struct sockaddr_un addr;
    memset(&addr, 0, sizeof addr);
    addr.sun_family = AF_UNIX;
    strcpy(addr.sun_path, INPUT_SOCK);
    sock = socket(AF_UNIX, SOCK_DGRAM | SOCK_CLOEXEC, 0);
    unlink(INPUT_SOCK);
    return sock >= 0 && !bind(sock, (const struct sockaddr *)&addr, sizeof addr);
}

/* ---------------------------------------------------------------------------------------------
 * Starting an emulator (iPod Classic: Collection's run_game) */

/* the catalogue's "env:" for one emulator: NAME=value pairs separated by spaces, {card} the card's root,
 * {dir} the emulator's folder, {hub} .emuhub */
static void set_env(const char *env, const char *edir)
{
    char buf[400];
    while (*env) {
        while (*env == ' ') ++env;
        size_t n = strcspn(env, " ");
        if (!n) break;
        size_t o = 0;
        for (size_t i = 0; i < n && o < sizeof buf - 1;)
            if (!strncmp(env + i, "{card}", 6) && i + 6 <= n) o += (size_t)snprintf(buf + o, sizeof buf - o, "%s", root), i += 6;
            else if (!strncmp(env + i, "{dir}", 5) && i + 5 <= n) o += (size_t)snprintf(buf + o, sizeof buf - o, "%s", edir), i += 5;
            else if (!strncmp(env + i, "{hub}", 5) && i + 5 <= n) o += (size_t)snprintf(buf + o, sizeof buf - o, "%s", dir), i += 5;
            else buf[o++] = env[i++];
        buf[o < sizeof buf ? o : sizeof buf - 1] = 0;
        char *eq = strchr(buf, '=');
        if (eq && eq != buf) *eq = 0, setenv(buf, eq + 1, 1);
        env += n;
    }
}

/* The emulator's own q2app: does it take the sound at its start (audio=1), ask for it as it goes
 * (audio=2), and keep all five buttons and ask for Now Playing (gameview=1)? */
static void emu_manifest(const char *edir, int *audio, int *gameview)
{
    char path[400], line[96];
    *audio = *gameview = 0;
    snprintf(path, sizeof path, "%s/q2app", edir);
    FILE *f = fopen(path, "r");
    while (f && fgets(line, sizeof line, f)) {
        if (!strncmp(line, "audio=", 6)) *audio = atoi(line + 6);
        else if (!strncmp(line, "gameview=", 9)) *gameview = atoi(line + 9) == 1;
    }
    if (f) fclose(f);
}

static int has_cap(const char *word)   /* Q2 Pod's /tmp/q2-addon.caps */
{
    char caps[1024];
    FILE *f = fopen("/tmp/q2-addon.caps", "r");
    size_t n = f ? fread(caps, 1, sizeof caps - 1, f) : 0;
    if (f) fclose(f);
    caps[n] = 0;
    size_t l = strlen(word);
    for (char *w = caps; *w;) {
        while (*w == ' ' || *w == '\n' || *w == '\r') ++w;
        size_t k = strcspn(w, " \n\r");
        if (k == l && !strncmp(w, word, l)) return 1;
        w += k;
    }
    return 0;
}

/* a small file in /tmp: its length, -1 if there's none */
#define SMALL 160
static int small_read(const char *path, char *buf)
{
    int fd = open(path, O_RDONLY | O_CLOEXEC);
    if (fd < 0) return -1;
    int n = (int)read(fd, buf, SMALL);
    close(fd);
    return n < 0 ? 0 : n;
}
static void small_write(const char *path, const char *s, int n)   /* whole, by a rename */
{
    char tmp[96];
    snprintf(tmp, sizeof tmp, "%s.new", path);
    int fd = open(tmp, O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, 0644);
    if (fd < 0) return;
    int ok = write(fd, s, (size_t)n) == n;
    close(fd);
    if (ok) rename(tmp, path);
    else unlink(tmp);
}

/* Q2 Pod talks to the game it started (us) through files named after it: /tmp/q2-emuhub.audio,
 * .view, .quit, .dim, .volume (docs/internals.md, Card games). An emulator we start writes its own,
 * /tmp/q2-<id>.*, which Q2 Pod never reads. So each is mirrored: what the emulator writes goes to ours,
 * and what Q2 Pod writes or removes in answer goes back to the emulator's. */
typedef struct {
    const char *name;
    char c[SMALL], h[SMALL];   /* what each side held when last seen */
    int cn, hn;
} relay_t;

static void relay_path(char *out, const char *id, const char *name) { snprintf(out, 64, "/tmp/q2-%s.%s", id, name); }

static void relay_step(relay_t *r, const char *id)
{
    char cp[64], hp[64], c[SMALL], h[SMALL];
    relay_path(cp, id, r->name);
    relay_path(hp, APP_ID, r->name);
    int cn = small_read(cp, c), hn = small_read(hp, h);
    if (cn != r->cn || (cn > 0 && memcmp(c, r->c, (size_t)cn))) {          /* the emulator's move */
        if (cn < 0) unlink(hp);
        else small_write(hp, c, cn);
        hn = cn;
        if (cn > 0) memcpy(h, c, (size_t)cn);
        note("relay %s: emulator %.*s\n", r->name, cn > 0 ? cn : 4, cn >= 0 ? c : "gone");
    } else if (hn != r->hn || (hn > 0 && memcmp(h, r->h, (size_t)hn))) {   /* Q2 Pod's answer */
        if (hn < 0) unlink(cp);
        else small_write(cp, h, hn);
        cn = hn;
        if (hn > 0) memcpy(c, h, (size_t)hn);
        note("relay %s: Q2 Pod %.*s\n", r->name, hn > 0 ? hn : 4, hn >= 0 ? h : "gone");
    } else return;
    r->cn = cn, r->hn = hn;
    if (cn > 0) memcpy(r->c, c, (size_t)cn);
    if (hn > 0) memcpy(r->h, h, (size_t)hn);
}

/* our own sound request: "game", then Q2 Pod's answer, the output (and volume) as one line */
static int take_sound(char *dev, size_t dn, char *vol, size_t vn)
{
    char hp[64], h[SMALL];
    relay_path(hp, APP_ID, "audio");
    small_write(hp, "game\n", 5);
    for (unsigned t0 = now_ms(); now_ms() - t0 < 2500 && !quit_flag; usleep(30000)) {
        int n = small_read(hp, h);
        if (n <= 0 || (n >= 4 && !strncmp(h, "game", 4))) continue;
        h[n < SMALL ? n : SMALL - 1] = 0;
        h[strcspn(h, "\r\n")] = 0;
        char *sp = strchr(h, ' ');
        if (sp) *sp = 0;
        snprintf(dev, dn, "%s", h);
        snprintf(vol, vn, "%s", sp ? sp + 1 : "");
        note("sound: %s %s\n", dev, vol);
        return 1;
    }
    note("sound: no answer from Q2 Pod\n");
    return 0;
}

static void give_sound_back(void)
{
    char hp[64], h[SMALL];
    relay_path(hp, APP_ID, "audio");
    int n = small_read(hp, h);
    if (n >= 0 && !(n >= 5 && !strncmp(h, "music", 5))) small_write(hp, "music\n", 6), note("sound: given back\n");
}

#define RETURN_HOLD_MS 700   /* as Q2 Pod's own for a game without gameview=1 */
#define KILL_AFTER_MS 3000

int run_emu(const char *edir, const char *id, const char *env)
{
    char bin[360];
    snprintf(bin, sizeof bin, "%s/q2-%s", edir, id);
    if (access(bin, F_OK)) return -1;
    struct sockaddr_un to;
    memset(&to, 0, sizeof to);
    to.sun_family = AF_UNIX;
    snprintf(to.sun_path, sizeof to.sun_path, "/tmp/q2-%s.input.sock", id);
    int audio, gameview;
    emu_manifest(edir, &audio, &gameview);
    hub_link();   /* its card paths may lead through it (net.c, patch_card) */

    /* The sound. Started with arguments (an older Emu Hub's audio=1), we hand them on to every emulator.
     * Else (audio=2) the music plays while we show the consoles: an audio=1 emulator gets the sound from
     * Q2 Pod before it starts, as Q2 Pod would give it, and an audio=2 one asks for it itself, through
     * the mirrored .audio file. */
    static relay_t rl[5] = { { .name = "view" }, { .name = "quit" }, { .name = "dim" }, { .name = "volume" }, { .name = "audio" } };
    const int n_rl = snd_dev || audio != 2 ? 4 : 5;
    char dev[64] = "", vol[16] = "";
    int took = 0;
    if (snd_dev) snprintf(dev, sizeof dev, "%s", snd_dev), snprintf(vol, sizeof vol, "%s", snd_vol ? snd_vol : "");
    else if (audio == 1 && has_cap("audio2")) took = take_sound(dev, sizeof dev, vol, sizeof vol);
    for (int i = 0; i < 5; i++) {   /* nothing stale on either side */
        char p[64];
        relay_path(p, id, rl[i].name), unlink(p);
        if (i < 4 || n_rl == 5) relay_path(p, APP_ID, rl[i].name), unlink(p);
        rl[i].cn = rl[i].hn = -1;
    }

    const int is_arduboy = !strcmp(id, "arduboy");
    const char *ready = "/tmp/q2-arduboy.ready";
    if (is_arduboy) unlink(ready);
    note("starting %s (audio=%d gameview=%d%s%s)\n", bin, audio, gameview, dev[0] ? ", sound " : "", dev);
    unsigned t0 = now_ms();
    pid_t pid = fork();
    if (pid < 0) {
        if (took) give_sound_back();
        return note("fork failed (errno %d)\n", errno), -1;
    }
    if (!pid) {
        prctl(PR_SET_PDEATHSIG, SIGTERM, 0, 0, 0); /* it goes if we do */
        signal(SIGTERM, SIG_DFL), signal(SIGINT, SIG_DFL), signal(SIGHUP, SIG_DFL), signal(SIGPIPE, SIG_DFL);
        if (chdir(edir)) _exit(126);
        if (env) set_env(env, edir);
        if (is_arduboy) {
            setenv("Q2_ARDUBOY_EMUHUB", "1", 1);
            setenv("Q2_ARDUBOY_READY", ready, 1);
        }
        char *argv[] = { bin, dev, vol[0] ? vol : 0, 0 };
        if (!dev[0]) argv[1] = 0;
        execv(bin, argv);
        _exit(127);
    }
    int status = 0, forwarded = 0, term_sent = 0, kill_sent = 0;
    int started = !is_arduboy, startup_failed = 0, wait_failed = 0;
    unsigned char down[256] = { 0 }; /* keys pressed since it started: a release is passed on only after its press */
    unsigned term_at = 0, return_at = 0;
    for (;;) {
        pid_t w = waitpid(pid, &status, WNOHANG);
        if (w == pid) break;
        if (w < 0 && errno != EINTR) { wait_failed = 1; break; }
        for (int i = 0; i < n_rl; i++) relay_step(&rl[i], id);
        const unsigned now = now_ms();
        if (!started && !access(ready, F_OK)) {
            started = 1;
            note("arduboy: first frame ready after %u ms\n", now - t0);
        }
        if (!started && !term_sent && now - t0 >= 8000) {
            note("arduboy: startup timed out; terminating child\n");
            startup_failed = 1;
            kill(pid, SIGTERM), term_sent = 1, term_at = now;
        }
        /* Return held ends an emulator without gameview=1, as Q2 Pod would; with gameview=1, Q2 Pod's
         * own Return and Centre held ends us all (unless the emulator's .quit says not to) */
        if (!gameview && return_at && now - return_at >= RETURN_HOLD_MS && !term_sent)
            note("Return held: ending %s\n", id), kill(pid, SIGTERM), term_sent = 1, term_at = now;
        if (quit_flag && !term_sent) fb_hide_launcher(), kill(pid, SIGTERM), term_sent = 1, term_at = now;
        if (term_sent && !kill_sent && now - term_at > KILL_AFTER_MS) kill(pid, SIGKILL), kill_sent = 1;
        struct pollfd p = { sock, POLLIN, 0 };
        if (sock >= 0 && poll(&p, 1, 30) > 0) {
            char m[64];
            ssize_t n;
            while ((n = recv(sock, m, sizeof m - 1, MSG_DONTWAIT)) > 0) {
                int kind, a, b, c;
                m[n] = 0;
                if (parse(m, &kind, &a, &b, &c) && kind == 'k' && b >= 0 && b < 256) {
                    if (!a && !down[b]) continue; /* the release of what started it */
                    down[b] = (unsigned char)a;
                    if (b == K_RETURN) return_at = a ? now_ms() | 1 : 0;
                }
                if (sendto(sock, m, (size_t)n, MSG_DONTWAIT, (const struct sockaddr *)&to, sizeof to) == n) ++forwarded;
            }
        } else if (sock < 0)
            usleep(30000);
    }
    if (is_arduboy) unlink(ready);
    int code = wait_failed ? 127 : WIFEXITED(status) ? WEXITSTATUS(status) : 128 + (status & 127);
    note("%s ended with %d after %u s, %d events passed on\n", id, code, (now_ms() - t0) / 1000, forwarded);
    /* as Q2 Pod does at a game's end: its files go, the brightness and Now Playing with them, and
     * the sound goes back to the music */
    for (int i = 0; i < 4; i++) {
        char pth[64];
        relay_path(pth, id, rl[i].name), unlink(pth);
        relay_path(pth, APP_ID, rl[i].name), unlink(pth);
    }
    if (took || n_rl == 5) give_sound_back();
    if (n_rl == 5) { char pth[64]; relay_path(pth, id, "audio"); unlink(pth); }
    char m[64];
    while (sock >= 0 && recv(sock, m, sizeof m, MSG_DONTWAIT) > 0) {} /* what left it isn't for us */
    /* it handed back the page we last showed; which one shows now is read again, and both pages
     * get everything next frame */
    if (fbd.open && !ioctl(fbd.fd, FBIOGET_VSCREENINFO, fbd.var) && fbd.var[5] / fbd.yres < 2) fbd.page = fbd.var[5] / fbd.yres;
    pages_unknown();
    if (startup_failed) return -2;
    if (is_arduboy && !started && !term_sent) return -1;
    return code == 126 || code == 127 ? -1 : code;
}

/* ---------------------------------------------------------------------------------------------
 * The second core: one worker thread, futex waits, a two-party barrier */

#ifdef __mips__
#define NR_FUTEX 4238
#else
#define NR_FUTEX 202   /* x86-64, the host test build */
#endif
#define FUTEX_WAIT 128 /* _PRIVATE */
#define FUTEX_WAKE 129
static void futex_wait(volatile int *a, int v) { syscall(NR_FUTEX, (long)a, FUTEX_WAIT, v, 0, 0, 0); }
static void futex_wake(volatile int *a) { syscall(NR_FUTEX, (long)a, FUTEX_WAKE, 0x7fffffff, 0, 0, 0); }
#define LOAD(x) __atomic_load_n(&(x), __ATOMIC_ACQUIRE)
#define STORE(x, v) __atomic_store_n(&(x), (v), __ATOMIC_RELEASE)
static void wait_while(volatile int *a, int v)
{
    for (int spin = 0; spin < 2000; spin++) if (__atomic_load_n(a, __ATOMIC_ACQUIRE) != v) return;
    while (__atomic_load_n(a, __ATOMIC_ACQUIRE) == v) futex_wait(a, v);
}

static part_fn job_fn;
static void *job_arg;
static volatile int job_seq, done_seq, bar_n, bar_gen;
static int n_cores = 1;
int cores(void) { return n_cores; }

void barrier(void)
{
    if (n_cores < 2) return;
    int g = LOAD(bar_gen);
    if (__atomic_add_fetch(&bar_n, 1, __ATOMIC_ACQ_REL) == 2) {
        __atomic_store_n(&bar_n, 0, __ATOMIC_RELAXED);
        STORE(bar_gen, g + 1);
        futex_wake(&bar_gen);
    } else wait_while(&bar_gen, g);
}

static void *worker(void *unused)
{
    (void)unused;
    int seen = 0;
    for (;;) {
        wait_while(&job_seq, seen);
        seen = LOAD(job_seq);
        job_fn(job_arg, 1, 2);
        STORE(done_seq, seen);
        futex_wake(&done_seq);
    }
    return 0;
}

void run_both(part_fn fn, void *arg)
{
    if (n_cores < 2) { fn(arg, 0, 1); return; }
    job_fn = fn; job_arg = arg;
    int s = __atomic_add_fetch(&job_seq, 1, __ATOMIC_ACQ_REL);
    futex_wake(&job_seq);
    fn(arg, 0, 2);
    for (int d; (d = LOAD(done_seq)) != s;) wait_while(&done_seq, d);
}

/* ---------------------------------------------------------------------------------------------
 * Start and end */

/* A crash: what was happening goes in the log, the panel goes back to the page Q2 Pod drew on, our
 * socket goes, and the signal ends us as it would have (an emulator we started goes with us). */
static void on_crash(int sig)
{
    char line[400];
    const char *what = net_doing();
    int n = snprintf(line, sizeof line, "crash: signal %d%s%s\n", sig, what ? " while fetching " : "", what ? what : "");
    if (n > 0) (void)!write(1, line, (size_t)(n < (int)sizeof line ? n : (int)sizeof line - 1));
    if (fbd.open && fbd.can_pan) fbd.var[4] = 0, fbd.var[5] = fbd.page0 * fbd.yres, ioctl(fbd.fd, FBIOPAN_DISPLAY, fbd.var);
    unlink(INPUT_SOCK);
    signal(sig, SIG_DFL);
    raise(sig);
}

int main(int argc, char **argv)
{
    signal(SIGTERM, on_term);
    signal(SIGINT, on_term);
    signal(SIGHUP, on_term);
    signal(SIGPIPE, SIG_IGN);
    signal(SIGSEGV, on_crash), signal(SIGBUS, on_crash), signal(SIGILL, on_crash);
    signal(SIGFPE, on_crash), signal(SIGABRT, on_crash);

    snprintf(dir, sizeof dir, "%s", argv[0]);
    char *slash = strrchr(dir, '/');
    if (slash) *slash = 0;
    else snprintf(dir, sizeof dir, "%s", APP_DIR);
    if (chdir(dir) || !getcwd(dir, sizeof dir)) snprintf(dir, sizeof dir, ".");
    snprintf(root, sizeof root, "%s", dir);
    slash = strrchr(root, '/');
    if (slash && slash != root) *slash = 0;
    else snprintf(root, sizeof root, "/mnt/mmc");
    if (freopen(LOG_FILE, "w", stdout)) setvbuf(stdout, 0, _IOLBF, 0);
    if (freopen(LOG_FILE, "a", stderr)) setvbuf(stderr, 0, _IONBF, 0);
    snd_dev = argc > 1 ? argv[1] : 0;
    snd_vol = argc > 2 ? argv[2] : 0;
    note("emuhub %s: started in %s (card %s), sound %s %s\n", VERSION, dir, root, snd_dev ? snd_dev : "-", snd_vol ? snd_vol : "-");

    (void)q2l_init_app();   /* the language Q2 Pod is set to; English without one */

    if (!fb_open()) { note("No Q2 framebuffer (errno %d)\n", errno); return 1; }
    if (!input_open()) note("No input socket at %s (errno %d)\n", INPUT_SOCK, errno);
    FILE *oom = fopen("/proc/self/oom_score_adj", "w");
    if (oom) fputs("1000", oom), fclose(oom);
    pthread_t t;
    if (!pthread_create(&t, 0, worker, 0)) n_cores = 2;

    int status = app_main();
    fb_close();
    if (sock >= 0) close(sock), sock = -1, unlink(INPUT_SOCK);
    note("ended\n");
    return status;
}
