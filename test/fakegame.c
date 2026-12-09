/* A stand-in card game for the host tests: run as .<id>/q2-<id>, it binds /tmp/q2-<id>.input.sock as
 * a real one does, writes its argv and working folder to started.txt, every datagram it gets to
 * received.txt, and ends on Play/Pause ("k d 171") with status 0, or on TERM. With $FAKE_DRAW it
 * also does what a real game does with the panel: draws a red frame on the page not showing, pans
 * to it, and at the end pans back to the page it found. */
#include <fcntl.h>
#include <signal.h>
#include <stdint.h>
#include <stdlib.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <stdio.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

static volatile sig_atomic_t quit;
static void on_term(int s) { (void)s, quit = 1; }

int main(int argc, char **argv) {
    signal(SIGTERM, on_term);
    const char *base = strrchr(argv[0], '/');
    base = base ? base + 1 : argv[0];
    struct sockaddr_un a;
    memset(&a, 0, sizeof a);
    a.sun_family = AF_UNIX;
    snprintf(a.sun_path, sizeof a.sun_path, "/tmp/%s.input.sock", base);
    int s = socket(AF_UNIX, SOCK_DGRAM, 0);
    unlink(a.sun_path);
    bind(s, (struct sockaddr *)&a, sizeof a);
    unsigned var[40], fix[17], y0 = 0;
    int fd = getenv("FAKE_DRAW") ? open("/dev/fb0", O_RDWR) : -1;
    if (fd >= 0 && !ioctl(fd, 0x4600, var) && !ioctl(fd, 0x4602, fix)) {
        uint32_t *mem = mmap(0, fix[5], PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
        y0 = var[5];
        unsigned page = y0 ? 0 : 375;
        for (unsigned i = 0; i < 320 * 375; ++i) mem[page * 320 + i] = 0xffff0000u;
        var[5] = page;
        ioctl(fd, 0x4606, var);
    }
    char cwd[256];
    FILE *f = fopen("started.txt", "w");
    fprintf(f, "cwd %s\nargc %d\n", getcwd(cwd, sizeof cwd), argc);
    for (int i = 0; i < argc; ++i) fprintf(f, "argv%d %s\n", i, argv[i]);
    if (getenv("Q2_ARDUBOY_DATA")) fprintf(f, "env Q2_ARDUBOY_DATA=%s\n", getenv("Q2_ARDUBOY_DATA"));
    if (getenv("Q2_ARDUBOY_ROMS")) fprintf(f, "env Q2_ARDUBOY_ROMS=%s\n", getenv("Q2_ARDUBOY_ROMS"));
    if (getenv("Q2N64_DATA")) fprintf(f, "env Q2N64_DATA=%s\n", getenv("Q2N64_DATA"));
    {   /* audio=2 in its q2app and no arguments: ask for the sound as a real one does, and note the answer */
        char q[256] = "";
        FILE *m = fopen("q2app", "r");
        size_t qn = m ? fread(q, 1, sizeof q - 1, m) : 0;
        if (m) fclose(m);
        q[qn] = 0;
        if (argc == 1 && strstr(q, "audio=2")) {
            char ap[96], ans[96] = "";
            snprintf(ap, sizeof ap, "/tmp/%s.audio", base);
            FILE *w = fopen(ap, "w");
            if (w) fputs("game\n", w), fclose(w);
            for (int i = 0; i < 60 && !quit; ++i) {
                usleep(50000);
                FILE *rd = fopen(ap, "r");
                size_t an = rd ? fread(ans, 1, sizeof ans - 1, rd) : 0;
                if (rd) fclose(rd);
                ans[an] = 0;
                if (an && strncmp(ans, "game", 4)) break;
                ans[0] = 0;
            }
            ans[strcspn(ans, "\n")] = 0;
            fprintf(f, "audio2 %s\n", ans[0] ? ans : "none");
        }
    }
    fclose(f);
    const char *ready = getenv("Q2_ARDUBOY_READY");
    if (ready && access("hang-startup", F_OK) != 0) {
        FILE *mark = fopen(ready, "w");
        if (mark) { fputs("ready\n", mark); fclose(mark); }
    }
    FILE *r = fopen("received.txt", "a");
    struct timeval tv = { 0, 100000 };
    setsockopt(s, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof tv);
    while (!quit) {
        char m[64];
        ssize_t n = recv(s, m, sizeof m - 1, 0);
        if (n <= 0) continue;
        m[n] = 0;
        fprintf(r, "%s\n", m), fflush(r);
        if (!strcmp(m, "k d 171")) break;
    }
    fclose(r);
    if (fd >= 0) var[5] = y0, ioctl(fd, 0x4606, var);
    close(s), unlink(a.sun_path);
    return quit ? 143 : 0;
}
