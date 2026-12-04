/* Host check: draw a model with a look at a yaw, write the upright screen (PPM) and the character grid. */
#include <stdio.h>
#include <stdlib.h>
#include <time.h>
#include "../src/live.h"
static void *zalloc(unsigned n) { return calloc(1, n); }
static uint8_t *slurp(const char *p, uint32_t *n)
{
    FILE *f = fopen(p, "rb"); if (!f) { perror(p); exit(1); }
    fseek(f, 0, SEEK_END); *n = ftell(f); rewind(f);
    uint8_t *b = malloc(*n); if (fread(b, 1, *n, f) != *n) exit(1); fclose(f); return b;
}
int main(int argc, char **argv)
{
    if (argc < 5) { fprintf(stderr, "usage: host_live look.q2l model.q2m yaw out.ppm [grid.txt]\n"); return 2; }
    uint32_t ln, mn; uint8_t *lb = slurp(argv[1], &ln), *mb = slurp(argv[2], &mn);
    look_t l; model_t m; live_buf_t b = {0}; const char *e;
    if ((e = look_parse(&l, lb, ln)) || (e = model_parse(&m, mb, mn, zalloc)) || (e = live_buf_init(&b, &l, &m, zalloc))) { fprintf(stderr, "%s\n", e); return 1; }
    b.dbg = calloc(l.cols * l.rows, 2);
    static uint32_t panel[PANEL_W * PANEL_H];
    struct timespec t0, t1; clock_gettime(CLOCK_MONOTONIC, &t0);
    int reps = getenv("REPS") ? atoi(getenv("REPS")) : 1;
    for (int i = 0; i < reps; i++) { live_clear(&l, panel); live_render(&b, &l, &m, atof(argv[3]) + i, 0, 0, panel, getenv("DX") ? atoi(getenv("DX")) : 0); }
    clock_gettime(CLOCK_MONOTONIC, &t1);
    fprintf(stderr, "%.3f ms a frame\n", ((t1.tv_sec - t0.tv_sec) * 1e3 + (t1.tv_nsec - t0.tv_nsec) / 1e6) / reps);
    FILE *o = fopen(argv[4], "wb"); fprintf(o, "P6 %d %d 255\n", VIEW_W, VIEW_H);
    for (int Y = 0; Y < VIEW_H; Y++) for (int X = 0; X < VIEW_W; X++) {
        uint32_t p = PANEL_AT(panel, X, Y); fputc(p >> 16 & 255, o); fputc(p >> 8 & 255, o); fputc(p & 255, o); }
    fclose(o);
    if (argc > 5) { FILE *g = fopen(argv[5], "w");
        for (int r = 0; r < l.rows; r++) { for (int c = 0; c < l.cols; c++) fprintf(g, "%c", b.dbg[r * l.cols + c] < 0 ? '.' : '0' + b.dbg[r * l.cols + c]); fputc('\n', g); }
        fclose(g); }
    return 0;
}
