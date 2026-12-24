/* The catalogue, GitHub and the card: after iPod Classic: Collection's (github.com/Carbon-66/Q2-iPodGames),
 * for emulators instead of games.
 *
 * catalog.txt names each console's emulator by its GitHub repository. For each, the launcher asks
 * GitHub's API for the latest release, offers its card zip to get or update, and unpacks it as Q2 Pod's
 * own App Store names it: the repository's name less "q2-", lower case. The folder lives inside the
 * launcher's own, .emuhub/emus/<id>, so Q2 Pod's Games list (which looks only at the card's root)
 * shows the launcher and not every emulator a second time. An emulator already at the root (Q2 Pod's
 * App Store, a copy by hand) is moved in when the launcher starts, with the player's games, BIOS and
 * saves, unless its program names its own root folder. Uninstall keeps what the catalogue's "keep:"
 * names (the player's own files).
 *
 * libcurl is the rootfs's own, opened with dlopen, so without it the launcher still starts what is
 * installed. Certificates: assets/cacert.pem in the card folder, else the firmware's /etc/scrobble-ca.pem;
 * their dates aren't checked (Q2 Pod's tls_untimed). One job at a time on its thread; the UI takes
 * the results with net_finish(). */
#include <dlfcn.h>
#include <dirent.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

#include "at.h"

#define USER_AGENT "Q2-EmuHub/2.0 (Shanling Q2, Q2 Pod card app)"
#define CATALOG "catalog.txt"
#define CATALOG_CACHE "catalog-cache.txt"
#define SAVE "emuhub.sav"
#define ZIP_MAX (48u << 20)
#define TEXT_MAX (1u << 20)

Emu games[MAX_GAMES];
int n_games;
NetJob net;

static char catalog_source[300];

static const char *api_base(void) { const char *e = getenv("AT_API"); return e ? e : "https://api.github.com"; }

static void copy(char *dst, size_t n, const char *src) {
    snprintf(dst, n, "%s", src ? src : "");
}

/* ---------------------------------------------------------------------------------------------
 * The catalogue: blocks of "key: value" lines, one block a game, a blank line between */

static void trim(char *s) {
    char *e = s + strlen(s);
    while (e > s && (e[-1] == '\n' || e[-1] == '\r' || e[-1] == ' ' || e[-1] == '\t')) *--e = 0;
}

static int valid_id(const char *s, char *id) {
    int n = 0;
    for (; s[n]; ++n) {
        char c = s[n];
        if (c >= 'A' && c <= 'Z') c = (char)(c - 'A' + 'a');
        if (!((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') || n >= 15) return 0;
        id[n] = c;
    }
    id[n] = 0;
    return n > 0 && strcmp(id, "emuhub") != 0;
}

/* the card folder's name from the repository's, as Q2 Pod's App Store makes it */
static int repo_id(const char *repo, char *id) {
    const char *name = strchr(repo, '/');
    if (!name || strchr(name + 1, '/') || name == repo) return 0;
    ++name;
    if (!strncasecmp(name, "q2-", 3)) name += 3;
    return valid_id(name, id);
}

/* parses catalogue text into out; the number of games, 0 if none */
static int catalog_parse(const char *text, Emu *out, int max, char *source, size_t source_n) {
    int n = 0;
    Emu *g = 0;
    const char *p = text;
    char line[640];
    while (*p) {
        size_t len = strcspn(p, "\n");
        if (len >= sizeof line) len = sizeof line - 1;
        memcpy(line, p, len);
        line[len] = 0;
        p += strcspn(p, "\n");
        if (*p) ++p;
        trim(line);
        if (line[0] == '#') continue;
        if (!line[0]) {
            g = 0;
            continue;
        }
        char *colon = strchr(line, ':');
        if (!colon) continue;
        *colon = 0;
        char *v = colon + 1;
        while (*v == ' ' || *v == '\t') ++v;
        if (!strcmp(line, "source")) {
            if (source) snprintf(source, source_n, "%s", v);
            continue;
        }
        if (!strcmp(line, "repo")) {
            char id[16];
            g = 0;
            if (n >= max || !repo_id(v, id)) continue;
            int dup = 0;
            for (int i = 0; i < n; ++i) dup |= !strcmp(out[i].id, id);
            if (dup) continue;
            g = &out[n++];
            memset(g, 0, sizeof *g);
            copy(g->repo, sizeof g->repo, v);
            copy(g->id, sizeof g->id, id);
            copy(g->name, sizeof g->name, id);
            continue;
        }
        if (!g) continue;
        if (!strcmp(line, "folder")) { /* a card folder not named after the repository */
            char id[16];
            int dup = 0;
            if (*v == '.') ++v;
            if (!valid_id(v, id)) continue;
            for (int i = 0; i < n - 1; ++i) dup |= !strcmp(out[i].id, id);
            if (dup) {
                --n, g = 0; /* two emulators can't share a folder */
                continue;
            }
            if (!strcmp(g->name, g->id)) copy(g->name, sizeof g->name, id);
            copy(g->id, sizeof g->id, id);
        } else if (!strcmp(line, "root"))   /* yes: at the card's root; no: never, whatever its program says */
            g->at_root = !strcasecmp(v, "yes") || !strcmp(v, "1") ? 1 : !strcasecmp(v, "no") || !strcmp(v, "0") ? -1 : 0;
        else if (!strcmp(line, "card")) g->card_hub = !strcasecmp(v, "hub");
        else if (!strcmp(line, "move")) {   /* several lines add up */
            size_t l = strlen(g->moves);
            if (l + strlen(v) + 2 < sizeof g->moves) snprintf(g->moves + l, sizeof g->moves - l, "%s%s", l ? " " : "", v);
        }
        else if (!strcmp(line, "experimental")) g->experimental = !strcasecmp(v, "yes") || !strcmp(v, "1");
        else if (!strcmp(line, "name")) copy(g->name, sizeof g->name, v);
        else if (!strcmp(line, "console")) copy(g->console, sizeof g->console, v);
        else if (!strcmp(line, "needs")) copy(g->needs, sizeof g->needs, v);
        else if (!strcmp(line, "keep")) copy(g->keep, sizeof g->keep, v);
        else if (!strcmp(line, "env")) copy(g->env, sizeof g->env, v);
        else if (!strcmp(line, "folders")) copy(g->folders, sizeof g->folders, v);
        else if (!strcmp(line, "data") && !strchr(v, '/') && strcmp(v, ".") && strcmp(v, "..") && *v != '.') copy(g->data, sizeof g->data, v);
    }
    return n;
}

static char *read_file(const char *path, unsigned max, unsigned *size) {
    FILE *f = fopen(path, "rb");
    if (!f) return 0;
    fseek(f, 0, SEEK_END);
    long n = ftell(f);
    fseek(f, 0, SEEK_SET);
    char *d = n >= 0 && (unsigned long)n <= max ? malloc((size_t)n + 1) : 0;
    if (d && fread(d, 1, (size_t)n, f) != (size_t)n) free(d), d = 0;
    fclose(f);
    if (d) d[n] = 0;
    if (size) *size = (unsigned)n;
    return d;
}

/* ---------------------------------------------------------------------------------------------
 * The store's own file: plays, the release each game was installed from, and what GitHub said
 * last (so the store reads right with Wi-Fi off) */

static void esc(FILE *f, const char *s) {
    for (; *s; ++s) {
        if (*s == '\n') fputs("\\n", f);
        else if (*s == '\\') fputs("\\\\", f);
        else if (*s == '\t' || *s == '\r') fputc(' ', f);
        else fputc(*s, f);
    }
}

static void unesc(char *s) {
    char *o = s;
    for (; *s; ++s) {
        if (*s == '\\' && s[1] == 'n') *o++ = '\n', ++s;
        else if (*s == '\\' && s[1] == '\\') *o++ = '\\', ++s;
        else *o++ = *s;
    }
    *o = 0;
}

void state_save(void) {
    FILE *f = fopen(SAVE ".new", "w");
    if (!f) return;
    fputs("# Emu Hub: plays, installed releases, GitHub's last answer\n", f);
    for (int i = 0; i < n_games; ++i) {
        Emu *g = &games[i];
        fprintf(f, "game\t%s\t%d\t%ld\t%s\n", g->id, g->plays, g->last_played, g->version[0] ? g->version : "-");
        if (g->checked == 2) {
            fprintf(f, "rel\t%s\t%s\t%s\t%u\t%s\t", g->id, g->latest[0] ? g->latest : "-",
                    g->published[0] ? g->published : "-", g->asset_size, g->asset[0] ? g->asset : "-");
            esc(f, g->notes);
            fputc('\n', f);
        }
    }
    fclose(f);
    rename(SAVE ".new", SAVE);
}

static void state_load(void) {
    unsigned n;
    char *t = read_file(SAVE, TEXT_MAX, &n);
    if (!t) return;
    char *save = 0;
    for (char *line = strtok_r(t, "\n", &save); line; line = strtok_r(0, "\n", &save)) {
        char *f[8] = { 0 };
        int k = 0;
        for (char *p = line; k < 8;) {
            f[k++] = p;
            p = strchr(p, '\t');
            if (!p) break;
            *p++ = 0;
        }
        if (k < 2) continue;
        Emu *g = 0;
        for (int i = 0; i < n_games; ++i)
            if (!strcmp(games[i].id, f[1])) g = &games[i];
        if (!g) continue;
        if (!strcmp(f[0], "game") && k >= 5) {
            g->plays = atoi(f[2]), g->last_played = atol(f[3]);
            copy(g->version, sizeof g->version, strcmp(f[4], "-") ? f[4] : "");
        } else if (!strcmp(f[0], "rel") && k >= 7) {
            copy(g->latest, sizeof g->latest, strcmp(f[2], "-") ? f[2] : "");
            copy(g->published, sizeof g->published, strcmp(f[3], "-") ? f[3] : "");
            g->asset_size = (unsigned)atol(f[4]);
            copy(g->asset, sizeof g->asset, strcmp(f[5], "-") ? f[5] : "");
            unesc(f[6]);
            copy(g->notes, sizeof g->notes, f[6]);
            g->checked = 2;
        }
    }
    free(t);
}

static int dir_exists(const char *path) {
    DIR *d = opendir(path);
    if (d) closedir(d);
    return d != 0;
}

/* where a game lives: .ipodgames/games/<id>, or the card's root .<id> for one that is there and
 * isn't inside (one that must stay at the root, or one not moved in yet) */
void game_dir(const char *id, char *out, size_t n) {
    char in[320], root[320];
    snprintf(in, sizeof in, "%s/emus/%s", app_dir(), id);
    snprintf(root, sizeof root, "%s/.%s", card_root(), id);
    for (int i = 0; i < n_games; ++i)
        if (games[i].at_root > 0 && !strcmp(games[i].id, id)) {
            snprintf(out, n, "%s", root);
            return;
        }
    snprintf(out, n, "%s", dir_exists(in) || !dir_exists(root) ? in : root);
}

/* does this program open files in its own folder at the root by name ("/mnt/mmc/.zuma/assets/...")?
 * Then it only works from there. The folder's bare name isn't enough: Vortex and Challenger Deep
 * keep "/mnt/mmc/.vortex" only as a fallback for when argv[0] doesn't say where they are, and
 * otherwise use the folder they're started in. */
static int pins_root(const char *prog, unsigned n, const char *id) {
    char needle[40];
    int l = snprintf(needle, sizeof needle, "/mnt/mmc/.%s", id);
    for (unsigned i = 0; prog && i + (unsigned)l <= n; ++i)
        if (prog[i] == '/' && !memcmp(prog + i, needle, (size_t)l)) {
            if (i + (unsigned)l < n && prog[i + l] == '/') return 1;
        }
    return 0;
}

/* src's contents into dst: what dst lacks is renamed in, folders both have are merged, and a file both
 * have stays where it is (the one already inside wins). src goes if it ends up empty. */
static void merge_into(const char *src, const char *dst, int depth) {
    DIR *d = opendir(src);
    struct dirent *e;
    mkdir(dst, 0755);
    while (d && (e = readdir(d))) {
        if (!strcmp(e->d_name, ".") || !strcmp(e->d_name, "..")) continue;
        char a[512], b[512];
        snprintf(a, sizeof a, "%s/%s", src, e->d_name);
        snprintf(b, sizeof b, "%s/%s", dst, e->d_name);
        if (access(b, F_OK)) {
            if (rename(a, b)) printf("couldn't move %s into %s\n", a, dst);
        } else if (depth < 8 && dir_exists(a) && dir_exists(b))
            merge_into(a, b, depth + 1);
    }
    if (d) closedir(d);
    rmdir(src);
}

/* ASCII Turn, as this launcher was called before, kept its emulators in .asciiturn/emus and its state
 * in asciiturn.sav: both move here, so they needn't be downloaded again. .asciiturn itself is left for
 * the player to delete. */
static void old_name_move_in(void) {
    char old[320], emus[320], sav[400];
    snprintf(old, sizeof old, "%s/.asciiturn/emus", card_root());
    if (!dir_exists(old)) return;
    snprintf(emus, sizeof emus, "%s/emus", app_dir());
    merge_into(old, emus, 0);
    snprintf(sav, sizeof sav, "%s/.asciiturn/asciiturn.sav", card_root());
    if (access(SAVE, F_OK) && !access(sav, F_OK) && rename(sav, SAVE)) printf("couldn't move %s here\n", sav);
    printf("moved ASCII Turn's emulators in from %s%s\n", old, dir_exists(old) ? " (some were in both: those stay)" : "");
}

/* "{card}/q2-n64" with the card's root, .emuhub ({hub}) and the emulator's folder ({dir}) put in */
static void expand(const char *in, const char *dir, char *out, size_t n) {
    size_t o = 0;
    out[0] = 0;
    while (*in && o + 1 < n) {
        const char *put = 0;
        if (!strncmp(in, "{card}", 6)) put = card_root(), in += 6;
        else if (!strncmp(in, "{hub}", 5)) put = app_dir(), in += 5;
        else if (!strncmp(in, "{dir}", 5)) put = dir, in += 5;
        if (put) o += (size_t)snprintf(out + o, n - o, "%s", put);
        else out[o++] = *in++, out[o] = 0;
        if (o >= n) o = n - 1;
    }
    out[o] = 0;
}

static void mkdirs_to(const char *path) {   /* path and every folder above it */
    char p[400];
    snprintf(p, sizeof p, "%s", path);
    for (char *s = p + 1; *s; ++s)
        if (*s == '/') *s = 0, mkdir(p, 0755), *s = '/';
    mkdir(p, 0755);
}

/* Everything an emulator keeps stays inside .emuhub. Its folders at the card's root (from an install
 * there, or an older Emu-Hub's shared layout at the root) are merged into .emuhub's, by the catalogue's
 * "move: SRC>DST": what DST lacks is moved in, nothing is overwritten, and a file both have stays where
 * it is. The shared ROM library's systems likewise, from the card's ROMs to .emuhub/ROMs. */
static const char *const SYSTEMS[] = { "gb", "gbc", "gba", "nes", "snes", "n64", "pico8", "atari2600", "playdate", "arduboy", "ngp", "ipod" };
void data_move_in(void) {
    char a[400], b[400];
    for (unsigned k = 0; k < sizeof SYSTEMS / sizeof SYSTEMS[0]; ++k) {   /* the shared library */
        snprintf(a, sizeof a, "%s/ROMs/%s", card_root(), SYSTEMS[k]);
        snprintf(b, sizeof b, "%s/ROMs/%s", app_dir(), SYSTEMS[k]);
        if (!dir_exists(a)) continue;
        mkdirs_to(b);
        merge_into(a, b, 0);
        printf("moved %s into %s%s\n", a, b, dir_exists(a) ? " (what both had stays)" : "");
    }
    snprintf(a, sizeof a, "%s/ROMs", card_root());
    rmdir(a);   /* goes only if empty */
    for (int i = 0; i < n_games; ++i) {
        char dir[320];
        game_dir(games[i].id, dir, sizeof dir);
        for (const char *p = games[i].moves; *p;) {
            while (*p == ' ') ++p;
            size_t w = strcspn(p, " ");
            char tok[200], src[400], dst[400];
            if (!w || w >= sizeof tok) { p += w; continue; }
            memcpy(tok, p, w), tok[w] = 0;
            p += w;
            char *gt = strchr(tok, '>');
            if (!gt) continue;
            *gt = 0;
            expand(tok, dir, src, sizeof src);
            expand(gt + 1, dir, dst, sizeof dst);
            if (!dir_exists(src) || !strcmp(src, dst)) continue;
            mkdirs_to(dst);
            merge_into(src, dst, 0);
            printf("moved %s into %s%s\n", src, dst, dir_exists(src) ? " (what both had stays)" : "");
        }
    }
}

/* "/mnt/mmc" in an emulator's program (catalogue "card: hub"), as each whole C string that is it or
 * starts with it, becomes HUB_LINK's same length ("/tmp/eh/", the rest of the string as it was), so
 * the paths it has built in for its files at the card's root land in .emuhub instead, through a link
 * in /tmp that Emu-Hub keeps pointing at its folder. Left as they are: "/mnt/mmc/" itself (programs
 * test their own path against it), and paths into a hidden folder ("/mnt/mmc/.emuhub/...",
 * "/mnt/mmc/.atari2600/..."): those are installs, which Emu-Hub handles. Done after each install. */
static void patch_card(const char *bin, const char *id, long *seen) {
    FILE *f = fopen(bin, "rb");
    if (!f) return;
    fseek(f, 0, SEEK_END);
    long n = ftell(f);
    fseek(f, 0, SEEK_SET);
    if (n == *seen) { fclose(f); return; }
    char *b = n > 0 && n < (64L << 20) ? malloc((size_t)n) : 0;
    int ok = b && fread(b, 1, (size_t)n, f) == (size_t)n;
    fclose(f);
    static const char from[] = "/mnt/mmc", to[] = HUB_LINK "/";
    _Static_assert(sizeof from == sizeof to, "the link's path must be as long as the card's");
    const long L = (long)sizeof from - 1;
    /* Released Playdate also names its standalone folder when starting its itch.io
     * helper. EmuHub starts it in its installed folder. Keep the exact byte width
     * (no ELF offsets or shared string suffixes change); repeated ./ is just cwd. */
    static const char pd_from[] = "/mnt/mmc/.playdate/", pd_to[] = "./././././././././/";
    _Static_assert(sizeof pd_from == sizeof pd_to, "Playdate path width");
    const long P = (long)sizeof pd_from - 1;
    int playdate = !strcmp(id, "playdate");
    int hits = 0;
    for (long i = 0; ok && i + L < n; ++i) {
        if (playdate && i + P < n && (!i || !b[i - 1]) &&
            !memcmp(b + i, pd_from, (size_t)P)) {
            memcpy(b + i, pd_to, (size_t)P), ++hits;
            continue;
        }
        if (b[i] != '/' || memcmp(b + i, from, (size_t)L) || (i && b[i - 1])) continue;
        const char c = b[i + L], d = c == '/' ? b[i + L + 1] : 0;
        if (c && c != '/') continue;           /* "/mnt/mmcX": not the card */
        if (c == '/' && (!d || d == '.')) continue;   /* "/mnt/mmc/" itself, or a hidden folder */
        memcpy(b + i, to, (size_t)L), ++hits;
    }
    if (hits) {
        char tmp[420];
        snprintf(tmp, sizeof tmp, "%s.patch", bin);
        FILE *o = fopen(tmp, "wb");
        int wrote = o && fwrite(b, 1, (size_t)n, o) == (size_t)n;
        if (o && fclose(o)) wrote = 0;
        if (wrote) chmod(tmp, 0755), rename(tmp, bin);
        else unlink(tmp);
        printf("%s: %d card paths now .emuhub's%s\n", bin, hits, wrote ? "" : ", but it couldn't be written");
    }
    free(b);
    if (ok) *seen = n;
}

void hub_link(void) {
    char cur[400];
    ssize_t l = readlink(HUB_LINK, cur, sizeof cur - 1);
    if (l >= 0) {
        cur[l] = 0;
        if (!strcmp(cur, app_dir())) return;
        unlink(HUB_LINK);
    }
    if (symlink(app_dir(), HUB_LINK)) printf("couldn't link %s to %s\n", HUB_LINK, app_dir());
}

/* games at the card's root moved into .ipodgames/games, so they're in Q2 Pod's list once */
static void games_move_in(void) {
    char in[320], root[320], prog[360], games_dir[320];
    snprintf(games_dir, sizeof games_dir, "%s/emus", app_dir());
    for (int i = 0; i < n_games; ++i) {
        const char *id = games[i].id;
        snprintf(in, sizeof in, "%s/%s", games_dir, id);
        snprintf(root, sizeof root, "%s/.%s", card_root(), id);
        if (!dir_exists(root) || dir_exists(in)) continue;
        snprintf(prog, sizeof prog, "%s/q2-%s", root, id);
        unsigned n = 0;
        char *p = read_file(prog, ZIP_MAX, &n);
        int pinned = games[i].at_root > 0 || (!games[i].at_root && !games[i].card_hub && pins_root(p, n, id));
        free(p);
        if (pinned) {
            printf("%s stays at .%s: its program names that folder\n", id, id);
            continue;
        }
        mkdir(games_dir, 0755);
        if (rename(root, in)) printf("%s couldn't be moved into %s\n", id, games_dir);
        else printf("moved .%s into %s\n", id, in);
    }
}

/* The shared ROM library, .emuhub/ROMs/<system>: never inside an emulator's folder, nor at the card's root. */
static void shared_rom_folders(void) {
    char root[320], path[400];
    int n = snprintf(root, sizeof root, "%s/ROMs", app_dir());
    if (n < 0 || n >= (int)sizeof root) return;
    if (mkdir(root, 0755) && !dir_exists(root)) return;
    const char *systems[] = {"gb", "gbc", "gba", "nes", "snes", "n64", "pico8", "atari2600", "playdate", "arduboy", "ngp", "ipod"};
    for (unsigned i = 0; i < sizeof systems / sizeof systems[0]; ++i) {
        n = snprintf(path, sizeof path, "%s/%s", root, systems[i]);
        if (n >= 0 && n < (int)sizeof path) mkdir(path, 0755);
    }
}

void card_scan(void) {
    shared_rom_folders();
    char path[400];
    for (int i = 0; i < n_games; ++i) {
        Emu *g = &games[i];
        char dir[320];
        game_dir(g->id, dir, sizeof dir);
        snprintf(g->dir, sizeof g->dir, "%s", dir);
        snprintf(path, sizeof path, "%s/q2-%s", dir, g->id);
        g->installed = access(path, F_OK) == 0;
        if (g->installed && g->card_hub) patch_card(path, g->id, &g->patch_seen);
        if (g->installed && g->folders[0])   /* the folders the player's files go in, ready to find */
            for (const char *p = g->folders; *p;) {
                while (*p == ' ') ++p;
                size_t w = strcspn(p, " ");
                if (w && w < 40 && !memchr(p, '/', w) && *p != '.') {
                    char f[400];
                    snprintf(f, sizeof f, "%s/%.*s", dir, (int)w, p);
                    mkdir(f, 0755);
                }
                p += w;
            }
        if (!g->installed) g->version[0] = 0;
    }
}

int emu_for_console(const char *console) {
    size_t l = strlen(console);
    for (int i = 0; i < n_games; ++i)
        for (const char *p = games[i].console; *p;) {   /* one of its names */
            while (*p == ' ' || *p == ',') ++p;
            size_t w = strcspn(p, " ,");
            if (w && w == l && !strncasecmp(p, console, l)) return i;
            p += w;
        }
    return -1;
}

void catalogue_load(void) {
    static Emu tmp[MAX_GAMES];
    int n = 0;
    /* Prefer the shipped catalogue to obsolete cached storage rules. */
    char *t = read_file(CATALOG, TEXT_MAX, 0);
    if (t) n = catalog_parse(t, tmp, MAX_GAMES, catalog_source, sizeof catalog_source), free(t);
    if (!n) {
        t = read_file(CATALOG_CACHE, TEXT_MAX, 0);
        if (t) n = catalog_parse(t, tmp, MAX_GAMES, catalog_source, sizeof catalog_source), free(t);
    }
    memcpy(games, tmp, sizeof(Emu) * (size_t)n);
    n_games = n;
    printf("catalogue: %d emulators, source %s\n", n, catalog_source[0] ? catalog_source : "-");
    old_name_move_in();
    state_load();
    games_move_in();
    data_move_in();
    card_scan();
}

/* installed from another release than GitHub's latest, or from somewhere the store doesn't know
 * (Q2 Pod's App Store, a copy by hand): updating then is harmless and tells the store the version */
int update_available(const Emu *g) {
    return g->installed && g->latest[0] && g->asset[0] && strcmp(g->version, g->latest) != 0;
}

/* ---------------------------------------------------------------------------------------------
 * Uninstalling: everything in the emulator's folder goes but what the catalogue's "keep:" names (the
 * player's games, BIOS, saves, settings), so GET puts it back ready to play. The program goes
 * first, so a stop part-way leaves no half emulator. */

/* is this one of the player's own (catalogue "keep:", names separated by spaces)? */
/* Preserve legacy user data even before the updated emulator has migrated it.
 * Do not apply this policy to PSX, whose existing catalogue remains authoritative. */
static const char *legacy_keep(const char *id) {
    if (!strcmp(id, "boy")) return "ROMs Saves saves bios settings.cfg favorites.txt recent.txt config.cfg";
    if (!strcmp(id, "n64")) return "ROMs Roms SaveGames SaveStates Covers settings.ini .cover-cache";
    if (!strcmp(id, "pico8")) return "carts covers cdata library.cfg recent.txt";
    if (!strcmp(id, "atari2600")) return "ROMs Covers .cover-cache";
    if (!strcmp(id, "playdate")) return "games saves";
    return "";
}

static int kept(const char *keep, const char *name) {
    size_t l = strlen(name);
    for (const char *p = keep; *p;) {
        while (*p == ' ' || *p == ',') ++p;
        size_t w = strcspn(p, " ,");
        if (w && w == l && !strncasecmp(p, name, l)) return 1;
        p += w;
    }
    return 0;
}

/* everything under path (a folder); 1 if all went */
static int remove_tree(const char *path, const char *keep, const char *legacy, int depth) {
    DIR *d = opendir(path);
    if (!d) return 0;
    struct dirent *e;
    int ok = 1;
    char sub[512];
    while ((e = readdir(d))) {
        if (!strcmp(e->d_name, ".") || !strcmp(e->d_name, "..")) continue;
        if ((keep && kept(keep, e->d_name)) || (legacy && kept(legacy, e->d_name))) continue;
        snprintf(sub, sizeof sub, "%s/%s", path, e->d_name);
        DIR *s = depth < 8 ? opendir(sub) : 0; /* a folder if it opens as one */
        if (s) {
            closedir(s);
            ok &= remove_tree(sub, 0, 0, depth + 1);
            ok &= rmdir(sub) == 0;
        } else
            ok &= unlink(sub) == 0;
    }
    closedir(d);
    return ok;
}

int game_uninstall(int gi, char *err, size_t errn) {
    if (gi < 0 || gi >= n_games) return snprintf(err, errn, "no such game"), 0;
    Emu *g = &games[gi];
    char dir[320], bin[360];
    if (!g->id[0] || strchr(g->id, '/') || strchr(g->id, '.') || !strcmp(g->id, "emuhub"))
        return snprintf(err, errn, "its folder name isn't one the launcher would touch"), 0;
    game_dir(g->id, dir, sizeof dir);
    snprintf(bin, sizeof bin, "%s/q2-%s", dir, g->id);
    if (access(bin, F_OK) == 0 && unlink(bin)) return snprintf(err, errn, "its program couldn't be deleted (is the card read-only?)"), 0;
    int ok = remove_tree(dir, g->keep, legacy_keep(g->id), 0);
    rmdir(dir); /* goes only if nothing was kept */
    printf("uninstalled %s%s\n", g->id, ok ? "" : " (some files stayed)");
    g->version[0] = 0;
    card_scan();
    state_save();
    if (!ok) snprintf(err, errn, "some of its files couldn't be deleted");
    return ok;
}

/* ---------------------------------------------------------------------------------------------
 * libcurl */

/* what the network thread is fetching, for the crash line in the log */
static const char *volatile crash_what;
const char *net_doing(void) { return crash_what; }

enum {
    O_URL = 10002, O_NOSIGNAL = 99, O_CONNECTTIMEOUT = 78, O_TIMEOUT = 13, O_LOW_SPEED_LIMIT = 19,
    O_LOW_SPEED_TIME = 20, O_CAINFO = 10065, O_VERIFYPEER = 64, O_VERIFYHOST = 81,
    O_SSL_CTX_FUNCTION = 20108, O_WRITEFUNCTION = 20011, O_WRITEDATA = 10001, O_USERAGENT = 10018,
    O_FOLLOWLOCATION = 52, O_MAXREDIRS = 68, O_NOPROGRESS = 43, O_XFERINFOFUNCTION = 20219,
    O_XFERINFODATA = 10057, O_HTTPHEADER = 10023, O_FAILONERROR = 45,
    O_PROTOCOLS = 181, O_REDIR_PROTOCOLS = 182, O_SSLVERSION = 32,
    I_RESPONSE_CODE = 0x200002,
};
#define X509_V_FLAG_NO_CHECK_TIME 0x200000

struct slist {
    char *data;
    struct slist *next;
};

static struct {
    void *(*init)(void);
    int (*setopt)(void *, int, ...);
    int (*perform)(void *);
    int (*getinfo)(void *, int, ...);
    void (*cleanup)(void *);
    const char *(*strerror)(int);
    void *(*ctx_param)(void *);
    int (*param_flags)(void *, unsigned long);
    int loaded, failed;
} cu;

static int load_curl(void) {
    if (cu.loaded) return 1;
    if (cu.failed) return 0;
    void *h = dlopen("libcurl.so.4", RTLD_NOW);
    if (!h) h = dlopen("libcurl.so", RTLD_NOW);
    if (!h) {
        printf("net: no libcurl: %s\n", dlerror());
        cu.failed = 1;
        return 0;
    }
    cu.init = (void *(*)(void))dlsym(h, "curl_easy_init");
    cu.setopt = (int (*)(void *, int, ...))dlsym(h, "curl_easy_setopt");
    cu.perform = (int (*)(void *))dlsym(h, "curl_easy_perform");
    cu.getinfo = (int (*)(void *, int, ...))dlsym(h, "curl_easy_getinfo");
    cu.cleanup = (void (*)(void *))dlsym(h, "curl_easy_cleanup");
    cu.strerror = (const char *(*)(int))dlsym(h, "curl_easy_strerror");
    if (!cu.init || !cu.setopt || !cu.perform || !cu.getinfo || !cu.cleanup) {
        printf("net: libcurl lacks the easy interface\n");
        cu.failed = 1;
        return 0;
    }
    /* OpenSSL's two functions for leaving certificate dates unchecked (a Q2 whose clock isn't set),
     * looked up through libcurl's own handle, so they're from the OpenSSL libcurl loaded. Opening
     * libssl by name could find another version still on the rootfs: Q2 Pod 2.0 rebuilt its
     * libraries, and giving one version's SSL_CTX to another's functions crashed on the first
     * request (as in iPod Classic: Collection 1.7 and Wordle 1.2). Not found (libcurl built on
     * another TLS library): certificate dates get checked. */
    cu.ctx_param = (void *(*)(void *))dlsym(h, "SSL_CTX_get0_param");
    cu.param_flags = (int (*)(void *, unsigned long))dlsym(h, "X509_VERIFY_PARAM_set_flags");
    if (!cu.ctx_param || !cu.param_flags) cu.ctx_param = 0, cu.param_flags = 0;
    const char *(*version)(void) = (const char *(*)(void))dlsym(h, "curl_version");
    if (version) printf("net: %s\n", version());
    printf("net: libcurl loaded%s\n", cu.ctx_param && cu.param_flags ? ", certificate dates unchecked" : "");
    cu.loaded = 1;
    return 1;
}

int net_available(void) { return load_curl(); }

static int ssl_ctx(void *curl, void *ctx, void *arg) {
    (void)curl, (void)arg;
    if (cu.ctx_param && cu.param_flags) cu.param_flags(cu.ctx_param(ctx), X509_V_FLAG_NO_CHECK_TIME);
    return 0;
}

typedef struct {
    char *d;
    unsigned n, cap, max;
} Buf;

static size_t on_data(const char *p, size_t size, size_t n, void *arg) {
    Buf *b = arg;
    unsigned len = (unsigned)(size * n);
    if (b->n + len + 1 > b->max) return 0;
    if (b->n + len + 1 > b->cap) {
        unsigned cap = b->cap ? b->cap * 2 : 65536;
        while (cap < b->n + len + 1) cap *= 2;
        if (cap > b->max) cap = b->max;
        char *d = realloc(b->d, cap);
        if (!d) return 0;
        b->d = d, b->cap = cap;
    }
    memcpy(b->d + b->n, p, len);
    b->n += len;
    b->d[b->n] = 0;
    return len;
}

static int on_progress(void *arg, long long dltotal, long long dlnow, long long ut, long long un) {
    (void)arg, (void)ut, (void)un;
    if (dltotal > 0) net.total = (unsigned)dltotal;
    net.got = (unsigned)dlnow;
    return quit_asked();
}

/* GET url into b; the HTTP status (0 if it never got one), err set if it failed */
static int fetch(const char *url, Buf *b, unsigned max, int progress, char *err, size_t errn) {
    memset(b, 0, sizeof *b);
    crash_what = url;
    b->max = max;
    err[0] = 0;
    void *c = cu.init();
    if (!c) return snprintf(err, errn, "libcurl couldn't start"), 0;
    char ca[320];
    snprintf(ca, sizeof ca, "%s/assets/cacert.pem", app_dir());
    if (access(ca, R_OK)) snprintf(ca, sizeof ca, "%s/cacert.pem", app_dir());
    if (access(ca, R_OK)) snprintf(ca, sizeof ca, "/etc/scrobble-ca.pem");
    struct slist accept = { (char *)"Accept: application/vnd.github+json", 0 };
    cu.setopt(c, O_URL, url);
    cu.setopt(c, O_NOSIGNAL, 1L);
    cu.setopt(c, O_CONNECTTIMEOUT, 10L);
    cu.setopt(c, O_LOW_SPEED_LIMIT, 64L);
    cu.setopt(c, O_LOW_SPEED_TIME, 20L);
    cu.setopt(c, O_CAINFO, ca);
    cu.setopt(c, O_VERIFYPEER, 1L);
    cu.setopt(c, O_VERIFYHOST, 2L);
    cu.setopt(c, O_SSL_CTX_FUNCTION, ssl_ctx);
    cu.setopt(c, O_USERAGENT, USER_AGENT);
    cu.setopt(c, O_FOLLOWLOCATION, 1L);
    cu.setopt(c, O_MAXREDIRS, 6L);
    /* A program is installed from this: a redirect must not lead from https to plain http. */
    if (!strncmp(url, "https:", 6)) cu.setopt(c, O_PROTOCOLS, 2L); /* CURLPROTO_HTTPS */
    cu.setopt(c, O_REDIR_PROTOCOLS, 2L);
    cu.setopt(c, O_SSLVERSION, 6L); /* TLS 1.2 or newer */
    cu.setopt(c, O_WRITEFUNCTION, on_data);
    cu.setopt(c, O_WRITEDATA, b);
    if (strstr(url, "/repos/")) cu.setopt(c, O_HTTPHEADER, &accept);
    if (progress) {
        cu.setopt(c, O_NOPROGRESS, 0L);
        cu.setopt(c, O_XFERINFOFUNCTION, on_progress);
        cu.setopt(c, O_XFERINFODATA, (void *)0);
    }
    int rc = cu.perform(c);
    long status = 0;
    cu.getinfo(c, I_RESPONSE_CODE, &status);
    if (!strncmp(url, "file:", 5) && !rc) status = 200;
    cu.cleanup(c);
    if (rc) snprintf(err, errn, "%s", cu.strerror ? cu.strerror(rc) : "network error");
    else if (status != 200)
        snprintf(err, errn, status == 404 ? "not found on GitHub" : status == 403 || status == 429 ?
                 "GitHub is busy (hourly limit): try again later" : "GitHub answered %ld", status);
    printf("net: %s -> %ld, %u bytes%s%s\n", url, status, b->n, err[0] ? ": " : "", err);
    if (err[0]) free(b->d), b->d = 0, b->n = 0;
    return (int)status;
}

/* ---------------------------------------------------------------------------------------------
 * JSON: enough to read a release. A value is skipped or read where it stands. */

typedef struct {
    const char *p;
} J;

static void ws(J *j) {
    while (*j->p == ' ' || *j->p == '\n' || *j->p == '\r' || *j->p == '\t') ++j->p;
}

/* a string into out (UTF-8, escapes undone; n 0 to skip); 0 if it isn't one */
static int jstr(J *j, char *out, size_t n) {
    ws(j);
    if (*j->p != '"') return 0;
    ++j->p;
    size_t o = 0;
    while (*j->p && *j->p != '"') {
        unsigned c = (unsigned char)*j->p++;
        if (c == '\\') {
            char e = *j->p;
            if (!e) break; /* the text ends inside an escape */
            ++j->p;
            c = e == 'n' ? '\n' : e == 't' ? ' ' : e == 'r' ? '\r' : e == 'b' || e == 'f' ? ' ' : (unsigned char)e;
            if (e == 'u') {
                if (!j->p[0] || !j->p[1] || !j->p[2] || !j->p[3]) {
                    j->p += strlen(j->p);
                    break;
                }
                c = (unsigned)strtol((char[5]){ j->p[0], j->p[1], j->p[2], j->p[3], 0 }, 0, 16);
                j->p += 4;
                if (c >= 0xd800 && c < 0xdc00 && j->p[0] == '\\' && j->p[1] == 'u') {
                    c = '?';
                    for (int i = 0; i < 6 && *j->p; ++i) ++j->p;
                }
                if (c >= 0x80 && n) { /* to UTF-8 */
                    char u[3];
                    int k = c < 0x800 ? 2 : 3;
                    if (k == 2) u[0] = (char)(0xc0 | c >> 6), u[1] = (char)(0x80 | (c & 63));
                    else u[0] = (char)(0xe0 | c >> 12), u[1] = (char)(0x80 | (c >> 6 & 63)), u[2] = (char)(0x80 | (c & 63));
                    for (int i = 0; i < k; ++i)
                        if (o + 1 < n) out[o++] = u[i];
                    continue;
                }
            }
        }
        if (c == '\r') continue;
        if (n && o + 1 < n) out[o++] = (char)c;
    }
    if (*j->p == '"') ++j->p;
    if (n) out[o] = 0;
    return 1;
}

#define JSON_DEPTH 64 /* a release nests about 5 deep; the thread's stack must not decide */

static void jskip_at(J *j, int depth) {
    ws(j);
    char c = *j->p;
    if (depth > JSON_DEPTH) j->p += strlen(j->p);
    else if (c == '"') jstr(j, 0, 0);
    else if (c == '{' || c == '[') {
        char close = c == '{' ? '}' : ']';
        ++j->p;
        ws(j);
        while (*j->p && *j->p != close) {
            if (c == '{') jstr(j, 0, 0), ws(j), j->p += *j->p == ':';
            jskip_at(j, depth + 1);
            ws(j);
            if (*j->p == ',') ++j->p;
            ws(j);
        }
        if (*j->p) ++j->p;
    } else
        while (*j->p && *j->p != ',' && *j->p != '}' && *j->p != ']') ++j->p;
}

static void jskip(J *j) { jskip_at(j, 0); }

typedef struct {
    char tag[32], published[24], notes[600], asset[300], message[120];
    unsigned asset_size;
    int same; /* the card already has this release */
} Rel;

/* one release object, from its '{' to past its '}'; *draft set if it is one */
static void release_one(J *jp, Rel *r, int *draft) {
    J j = *jp;
    memset(r, 0, sizeof *r);
    *draft = 0;
    ws(&j);
    if (*j.p != '{') {
        jskip(&j), *jp = j;
        return;
    }
    ++j.p;
    char key[32];
    while (jstr(&j, key, sizeof key)) {
        ws(&j);
        if (*j.p == ':') ++j.p;
        ws(&j);
        if (!strcmp(key, "draft")) *draft = !strncmp(j.p, "true", 4), jskip(&j);
        else if (!strcmp(key, "tag_name")) jstr(&j, r->tag, sizeof r->tag);
        else if (!strcmp(key, "published_at")) jstr(&j, r->published, sizeof r->published);
        else if (!strcmp(key, "body")) {
            if (!jstr(&j, r->notes, sizeof r->notes)) jskip(&j);
        } else if (!strcmp(key, "message")) jstr(&j, r->message, sizeof r->message);
        else if (!strcmp(key, "assets")) {
            ws(&j);
            if (*j.p != '[') { jskip(&j); continue; }
            ++j.p;
            ws(&j);
            while (*j.p == '{') {
                ++j.p;
                char name[128] = "", url[300] = "", k2[32];
                unsigned size = 0;
                while (jstr(&j, k2, sizeof k2)) {
                    ws(&j);
                    if (*j.p == ':') ++j.p;
                    ws(&j);
                    if (!strcmp(k2, "name")) jstr(&j, name, sizeof name);
                    else if (!strcmp(k2, "browser_download_url")) jstr(&j, url, sizeof url);
                    else if (!strcmp(k2, "size")) size = (unsigned)strtol(j.p, 0, 10), jskip(&j);
                    else jskip(&j);
                    ws(&j);
                    if (*j.p == ',') ++j.p;
                }
                ws(&j);
                if (*j.p == '}') ++j.p;
                size_t l = strlen(name);
                if (!r->asset[0] && l > 4 && !strcasecmp(name + l - 4, ".zip") && url[0])
                    copy(r->asset, sizeof r->asset, url), r->asset_size = size;
                ws(&j);
                if (*j.p == ',') ++j.p;
                ws(&j);
            }
            if (*j.p == ']') ++j.p;
        } else
            jskip(&j);
        ws(&j);
        if (*j.p == ',') ++j.p;
    }
    ws(&j);
    if (*j.p == '}') ++j.p;
    *jp = j;
    /* trailing blank lines in the notes go */
    trim(r->notes);
}

/* Select the newest published release with a card ZIP, including prereleases.
 * Do not assume API list order. A single release object reads as itself. */
static void release_parse(const char *text, Rel *r) {
    J j = { text };
    int draft;
    ws(&j);
    if (*j.p == '{') {
        release_one(&j, r, &draft);
        return;
    }
    memset(r, 0, sizeof *r);
    if (*j.p != '[') return;
    ++j.p;
    ws(&j);
    while (*j.p == '{') {
        Rel one;
        release_one(&j, &one, &draft);
        /* The API may list a stable release before a newer prerelease.
         * Compare ISO UTC publication timestamps rather than list position. */
        if (!draft && one.asset[0] && one.tag[0] &&
            (!r->asset[0] || strcmp(one.published, r->published) > 0))
            *r = one;
        ws(&j);
        if (*j.p == ',') ++j.p;
        ws(&j);
    }
}

/* ---------------------------------------------------------------------------------------------
 * Installing: the card zip unpacked as .<id> */

static unsigned u16(const uint8_t *p) { return p[0] | p[1] << 8; }
static unsigned u32(const uint8_t *p) { return p[0] | p[1] << 8 | p[2] << 16 | (unsigned)p[3] << 24; }

static int mkdirs(const char *path) { /* path's folders, as far as its last slash */
    char p[400];
    copy(p, sizeof p, path);
    for (char *s = p + 1; *s; ++s)
        if (*s == '/') {
            *s = 0;
            mkdir(p, 0755);
            *s = '/';
        }
    return 1;
}

/* the zip in d unpacked into card_root/.<id>/: the folder holding q2app is the card folder,
 * wherever it sits in the zip (".vortex/q2app", "q2app", "dist/.vortex/q2app"); 0 and err if not */
/* the zip's central directory (count entries at *cd) and the card folder in it: the folder holding
 * q2app, wherever it sits (".vortex/q2app", "q2app", "dist/.vortex/q2app"); 0 and err if none */
static int zip_card(const uint8_t *d, unsigned n, unsigned *count_out, unsigned *cd_out, char *prefix, size_t pn,
                    char *err, size_t errn) {
    unsigned eocd = 0;
    for (unsigned i = n >= 22 ? n - 22 : 0; i + 22 <= n && i + 65557 >= n; --i) {
        if (u32(d + i) == 0x06054b50) { eocd = i + 1; break; }
        if (!i) break;
    }
    if (!eocd) return snprintf(err, errn, "the release isn't a zip"), 0;
    const uint8_t *e = d + eocd - 1;
    unsigned count = u16(e + 10), cd = u32(e + 16), cd_size = u32(e + 12);
    if (cd > n || cd_size > n - cd) return snprintf(err, errn, "the zip is cut short"), 0;
    int found = 0;
    prefix[0] = 0;
    for (unsigned i = 0, at = cd; i < count && at <= n && n - at >= 46; ++i) {
        unsigned nl = u16(d + at + 28), xl = u16(d + at + 30), cl = u16(d + at + 32);
        if (nl > n - at - 46) break;
        const char *name = (const char *)d + at + 46;
        if ((nl == 5 && !memcmp(name, "q2app", 5)) || (nl > 6 && !memcmp(name + nl - 6, "/q2app", 6))) {
            unsigned pl = nl - 5;
            if (!found || pl < strlen(prefix)) {
                if (pl >= pn) pl = (unsigned)pn - 1;
                memcpy(prefix, name, pl), prefix[pl] = 0, found = 1;
            }
        }
        at += 46 + nl + xl + cl;
    }
    if (!found) return snprintf(err, errn, "the release has no card folder (q2app)"), 0;
    *count_out = count, *cd_out = cd;
    (void)pn;
    return 1;
}

static int unpack(const uint8_t *d, unsigned n, const char *folder, const Emu *g, char *err, size_t errn) {
    unsigned count, cd;
    char prefix[200];
    if (!zip_card(d, n, &count, &cd, prefix, sizeof prefix, err, errn)) return 0;
    size_t plen = strlen(prefix);
    char dir[320], path[480], tmp[500];
    snprintf(dir, sizeof dir, "%s/", folder);
    mkdirs(dir);
    int files = 0;
    for (unsigned i = 0, at = cd; i < count && at <= n && n - at >= 46; ++i) {
        unsigned method = u16(d + at + 10), csize = u32(d + at + 20), usize = u32(d + at + 24);
        unsigned nl = u16(d + at + 28), xl = u16(d + at + 30), cl = u16(d + at + 32), local = u32(d + at + 42);
        if (nl > n - at - 46) break;
        char name[256];
        unsigned l = nl < sizeof name - 1 ? nl : sizeof name - 1;
        memcpy(name, d + at + 46, l), name[l] = 0;
        at += 46 + nl + xl + cl;
        if (strncmp(name, prefix, plen) || !name[plen] || name[l - 1] == '/') continue; /* not ours, or a folder */
        const char *rel = name + plen;
        if (strstr(rel, "..") || strchr(rel, '\\') || strchr(rel, ':') || rel[0] == '/') continue;
        if (usize > ZIP_MAX || local > n || n - local < 30) return snprintf(err, errn, "the zip is damaged"), 0;
        unsigned data = local + 30 + u16(d + local + 26) + u16(d + local + 28);
        if (data > n || csize > n - data) return snprintf(err, errn, "the zip is cut short"), 0;
        uint8_t *out = malloc(usize ? usize : 1);
        if (!out) return snprintf(err, errn, "not enough memory"), 0;
        if (method == 0 && csize == usize) memcpy(out, d + data, usize);
        else if (method != 8 || inflate_raw(d + data, csize, out, usize)) {
            free(out);
            return snprintf(err, errn, "the zip is damaged (%s)", rel), 0;
        }
        snprintf(path, sizeof path, "%s%s", dir, rel);
        /* Never replace a user's retained file with a packaged default. */
        char top[256];
        size_t tl = strcspn(rel, "/");
        if (tl < sizeof top) {
            memcpy(top, rel, tl);
            top[tl] = 0;
            if ((kept(g->keep, top) || kept(legacy_keep(g->id), top)) && !access(path, F_OK)) {
                free(out);
                ++files;
                continue;
            }
        }
        snprintf(tmp, sizeof tmp, "%s.part", path);
        mkdirs(path);
        FILE *f = fopen(tmp, "wb");
        int ok = f && fwrite(out, 1, usize, f) == usize;
        if (f) ok &= fclose(f) == 0;
        free(out);
        if (!ok || rename(tmp, path)) {
            unlink(tmp);
            return snprintf(err, errn, "couldn't write %s (is the card full?)", rel), 0;
        }
        if (!strncmp(rel, "q2-", 3)) chmod(path, 0755);
        ++files;
    }
    printf("net: unpacked %d files into %s\n", files, dir);
    return files > 0 || (snprintf(err, errn, "the release's card folder is empty"), 0);
}

/* ---------------------------------------------------------------------------------------------
 * Is what's on the card this release? A release's tag says nothing about a game installed by Q2
 * Pod's App Store or by hand, and a tag can move on with the files the same. So when the tag
 * differs from the one the store installed, the release's zip is fetched (they're small) and the
 * game's program and q2app on the card are compared with the zip's, by size and CRC-32. */

static unsigned crc_table[256];

static unsigned crc32(const uint8_t *p, unsigned n) {
    if (!crc_table[1])
        for (unsigned i = 0; i < 256; ++i) {
            unsigned c = i;
            for (int k = 0; k < 8; ++k) c = c & 1 ? 0xedb88320u ^ (c >> 1) : c >> 1;
            crc_table[i] = c;
        }
    unsigned c = 0xffffffffu;
    while (n--) c = crc_table[(c ^ *p++) & 255] ^ (c >> 8);
    return c ^ 0xffffffffu;
}

/* 1 the card has this release's program and q2app, 0 it hasn't, -1 can't tell */
static int same_as_installed(const uint8_t *d, unsigned n, const char *id) {
    unsigned count, cd;
    char prefix[200], err[100], bin[24];
    if (!zip_card(d, n, &count, &cd, prefix, sizeof prefix, err, sizeof err)) return -1;
    snprintf(bin, sizeof bin, "q2-%s", id);
    size_t plen = strlen(prefix);
    int compared = 0;
    for (unsigned i = 0, at = cd; i < count && at <= n && n - at >= 46; ++i) {
        unsigned crc = u32(d + at + 16), usize = u32(d + at + 24);
        unsigned nl = u16(d + at + 28), xl = u16(d + at + 30), cl = u16(d + at + 32);
        if (nl > n - at - 46) break;
        char name[256];
        unsigned l = nl < sizeof name - 1 ? nl : sizeof name - 1;
        memcpy(name, d + at + 46, l), name[l] = 0;
        at += 46 + nl + xl + cl;
        if (strncmp(name, prefix, plen)) continue;
        const char *rel = name + plen;
        if (strcmp(rel, bin) && strcmp(rel, "q2app")) continue;
        char path[400];
        unsigned have_n;
        char gdir[320];
        game_dir(id, gdir, sizeof gdir);
        snprintf(path, sizeof path, "%s/%s", gdir, rel);
        char *have = read_file(path, ZIP_MAX, &have_n);
        if (!have) return 0;
        int same = have_n == usize && crc32((const uint8_t *)have, have_n) == crc;
        free(have);
        if (!same) return 0;
        ++compared;
    }
    return compared ? 1 : -1;
}

/* ---------------------------------------------------------------------------------------------
 * The jobs, on their thread */

static pthread_t th;
static int th_running;
static Emu staged[MAX_GAMES];
static int staged_n;
static Rel rels[MAX_GAMES];
static int rel_ok[MAX_GAMES];
static char staged_version[32];

/* a file in a release zip's card folder, malloc'd; 0 if it has none (or it's over max) */
static char *zip_get(const uint8_t *d, unsigned n, const char *want, unsigned max, unsigned *size) {
    unsigned count, cd;
    char prefix[200], err[100];
    if (!zip_card(d, n, &count, &cd, prefix, sizeof prefix, err, sizeof err)) return 0;
    size_t plen = strlen(prefix);
    for (unsigned i = 0, at = cd; i < count && at <= n && n - at >= 46; ++i) {
        unsigned method = u16(d + at + 10), csize = u32(d + at + 20), usize = u32(d + at + 24);
        unsigned nl = u16(d + at + 28), xl = u16(d + at + 30), cl = u16(d + at + 32), local = u32(d + at + 42);
        if (nl > n - at - 46) break;
        const char *name = (const char *)d + at + 46;
        at += 46 + nl + xl + cl;
        size_t wl = strlen(want);
        if (nl != plen + wl || strncmp(name, prefix, plen) || memcmp(name + plen, want, wl)) continue;
        if (usize > max || local > n || n - local < 30) return 0;
        unsigned data = local + 30 + u16(d + local + 26) + u16(d + local + 28);
        if (data > n || csize > n - data) return 0;
        char *out = malloc(usize ? usize : 1);
        if (!out) return 0;
        if (method == 0 && csize == usize) memcpy(out, d + data, usize);
        else if (method != 8 || inflate_raw(d + data, csize, (uint8_t *)out, usize)) {
            free(out);
            return 0;
        }
        *size = usize;
        return out;
    }
    return 0;
}

static void *refresh_main(void *arg) {
    (void)arg;
    const char *delay = getenv("AT_TEST_DELAY_MS"); /* tests: a slow network */
    if (delay) usleep((unsigned)atoi(delay) * 1000);
    char url[400], err[160];
    Buf b;
    int failures = 0, asked = 0;
    staged_n = 0;
    if (catalog_source[0]) {
        fetch(catalog_source, &b, TEXT_MAX, 0, err, sizeof err);
        if (b.d) {
            char src[300] = "";
            staged_n = catalog_parse(b.d, staged, MAX_GAMES, src, sizeof src);
            if (staged_n) {
                FILE *f = fopen(CATALOG_CACHE ".new", "w");
                if (f) fwrite(b.d, 1, b.n, f), fclose(f), rename(CATALOG_CACHE ".new", CATALOG_CACHE);
            }
            free(b.d);
        }
    }
    const Emu *list = staged_n ? staged : games;
    int n = staged_n ? staged_n : n_games;
    for (int i = 0; i < n && !quit_asked(); ++i) {
        rel_ok[i] = 0;
        snprintf(url, sizeof url, "%s/repos/%s/releases?per_page=10", api_base(), list[i].repo);
        int status = fetch(url, &b, TEXT_MAX, 0, err, sizeof err);
        ++asked;
        if (b.d) {
            release_parse(b.d, &rels[i]);
            rel_ok[i] = 1;
            free(b.d);
            Rel *r = &rels[i];
            Buf zip = { 0 };
            char have[400];
            char gdir[320];
            game_dir(list[i].id, gdir, sizeof gdir);
            snprintf(have, sizeof have, "%s/q2-%s", gdir, list[i].id);
            const char *installed_tag = "";
            for (int k = 0; k < n_games; ++k)
                if (!strcmp(games[k].id, list[i].id)) installed_tag = games[k].version;
            if (r->tag[0] && r->asset[0] && strcmp(installed_tag, r->tag) && !access(have, F_OK)) {
                char zerr[160];
                if (!zip.d) fetch(r->asset, &zip, 16u << 20, 0, zerr, sizeof zerr);
                if (zip.d) {
                    int same = same_as_installed((const uint8_t *)zip.d, zip.n, list[i].id);
                    r->same = same == 1;
                    printf("net: %s: the card %s %s\n", list[i].id, same == 1 ? "already has" : same == 0 ? "differs from" : "can't be compared with", r->tag);
                }
            }
            free(zip.d);
        } else if (status == 404) {
            memset(&rels[i], 0, sizeof rels[i]); /* no release yet: say so, don't fail */
            rel_ok[i] = 1;
        } else {
            ++failures;
            copy(net.msg, sizeof net.msg, err);
            if (!status) break; /* no network: don't wait on every game */
        }
    }
    net.state = failures && failures >= asked ? NET_FAILED : NET_DONE;
    return 0;
}

static void *install_main(void *arg) {
    (void)arg;
    Emu *g = &games[net.game];
    char err[160];
    Buf b;
    net.got = 0, net.total = g->asset_size;
    fetch(g->asset, &b, ZIP_MAX, 1, err, sizeof err);
    if (!b.d) {
        copy(net.msg, sizeof net.msg, err);
        net.state = NET_FAILED;
        return 0;
    }
    /* inside .emuhub/emus, unless the program names its own root folder */
    char bin[24], in[320], root[320], games_dir[320];
    unsigned pn = 0;
    snprintf(bin, sizeof bin, "q2-%s", g->id);
    char *prog = zip_get((const uint8_t *)b.d, b.n, bin, ZIP_MAX, &pn);
    int pinned = g->at_root > 0 || (!g->at_root && !g->card_hub && pins_root(prog, pn, g->id));
    free(prog);
    snprintf(games_dir, sizeof games_dir, "%s/emus", app_dir());
    snprintf(in, sizeof in, "%s/%s", games_dir, g->id);
    snprintf(root, sizeof root, "%s/.%s", card_root(), g->id);
    mkdir(games_dir, 0755);
    /* what's there already (the player's games, BIOS, saves) goes where the emulator will be */
    if (!pinned && dir_exists(root) && !dir_exists(in)) rename(root, in);
    if (pinned && dir_exists(in) && !dir_exists(root)) rename(in, root);
    printf("net: installing %s into %s\n", g->id, pinned ? root : in);
    int ok = unpack((const uint8_t *)b.d, b.n, pinned ? root : in, g, err, sizeof err);
    free(b.d);
    if (!ok) {
        copy(net.msg, sizeof net.msg, err);
        net.state = NET_FAILED;
        return 0;
    }
    copy(staged_version, sizeof staged_version, g->latest);
    net.state = NET_DONE;
    return 0;
}

static void start(int what, void *(*fn)(void *)) {
    if (net.state == NET_BUSY) return;
    net.msg[0] = 0;
    net.what = what;
    if (!load_curl()) {
        copy(net.msg, sizeof net.msg, "this firmware has no internet library (libcurl)");
        net.state = NET_FAILED;
        return;
    }
    net.state = NET_BUSY;
    if (pthread_create(&th, 0, fn, 0)) {
        copy(net.msg, sizeof net.msg, "couldn't start");
        net.state = NET_FAILED;
        return;
    }
    th_running = 1;
}

void net_refresh(void) { start(NJ_REFRESH, refresh_main); }

void net_install(int game) {
    if (game < 0 || game >= n_games || !games[game].asset[0]) return;
    net.game = game;
    start(NJ_INSTALL, install_main);
}

void net_finish(void) {
    if (th_running) pthread_join(th, 0), th_running = 0;
    if (net.what == NJ_REFRESH) {
        if (staged_n) { /* the catalogue changed under us: keep what we know of each game */
            static Emu old[MAX_GAMES];
            int old_n = n_games;
            memcpy(old, games, sizeof(Emu) * (size_t)old_n);
            memcpy(games, staged, sizeof(Emu) * (size_t)staged_n);
            n_games = staged_n;
            for (int i = 0; i < n_games; ++i)
                for (int k = 0; k < old_n; ++k)
                    if (!strcmp(old[k].id, games[i].id)) {
                        Emu *g = &games[i], *o = &old[k];
                        g->plays = o->plays, g->last_played = o->last_played, g->checked = o->checked;
                        memcpy(g->version, o->version, sizeof g->version);
                        memcpy(g->latest, o->latest, sizeof g->latest);
                        memcpy(g->published, o->published, sizeof g->published);
                        memcpy(g->notes, o->notes, sizeof g->notes);
                        memcpy(g->asset, o->asset, sizeof g->asset);
                        g->asset_size = o->asset_size;
                    }
            staged_n = 0;
        }
        for (int i = 0; i < n_games; ++i)
            if (rel_ok[i]) {
                Emu *g = &games[i];
                Rel *r = &rels[i];
                copy(g->latest, sizeof g->latest, r->tag);
                copy(g->published, sizeof g->published, r->published);
                copy(g->notes, sizeof g->notes, r->notes);
                copy(g->asset, sizeof g->asset, r->asset);
                g->asset_size = r->asset_size;
                g->checked = 2;
                if (r->same) copy(g->version, sizeof g->version, r->tag); /* no update: it's what's installed */
                rel_ok[i] = 0;
            }
    } else if (net.what == NJ_INSTALL && net.state == NET_DONE) {
        Emu *g = &games[net.game];
        copy(g->version, sizeof g->version, staged_version);
    }
    card_scan();
    if (net.what == NJ_INSTALL && net.state == NET_DONE) copy(games[net.game].version, sizeof games[net.game].version, staged_version);
    state_save();
    net.state = NET_IDLE;
}
