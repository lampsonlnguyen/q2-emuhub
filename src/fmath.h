/* Small float maths with no libc: enough for a camera, lights and gamma. */
#ifndef FMATH_H
#define FMATH_H
#define PI_F 3.14159265f

static inline float f_abs(float x) { return x < 0 ? -x : x; }
static inline float f_floor(float x) { int i = (int)x; return (float)(x < (float)i ? i - 1 : i); }
static inline float f_sqrt(float x) { return __builtin_sqrtf(x); }
static inline float f_min(float a, float b) { return a < b ? a : b; }
static inline float f_max(float a, float b) { return a > b ? a : b; }
static inline float f_clamp01(float x) { return x < 0 ? 0 : x > 1 ? 1 : x; }

static inline float f_sin(float x)
{
    x -= 2 * PI_F * f_floor(x / (2 * PI_F) + 0.5f);          /* to [-pi, pi] */
    if (x > PI_F / 2) x = PI_F - x; else if (x < -PI_F / 2) x = -PI_F - x;
    float x2 = x * x;
    return x * (1 - x2 / 6 * (1 - x2 / 20 * (1 - x2 / 42 * (1 - x2 / 72 * (1 - x2 / 110)))));
}
static inline float f_cos(float x) { return f_sin(x + PI_F / 2); }
static inline float f_tan(float x) { return f_sin(x) / f_cos(x); }

static inline float f_log(float x)     /* natural log, x > 0 */
{
    union { float f; int i; } u = { x };
    int e = ((u.i >> 23) & 255) - 127;
    u.i = (u.i & 0x007fffff) | 0x3f800000;                     /* mantissa in [1, 2) */
    float m = u.f;
    if (m > 1.41421356f) { m *= 0.5f; e++; }
    float t = (m - 1) / (m + 1), t2 = t * t;
    return 2 * t * (1 + t2 / 3 + t2 * t2 / 5 + t2 * t2 * t2 / 7 + t2 * t2 * t2 * t2 / 9) + e * 0.69314718f;
}
static inline float f_exp(float x)
{
    if (x < -87) return 0;
    if (x > 88) x = 88;
    int k = (int)f_floor(x / 0.69314718f + 0.5f);
    float r = x - k * 0.69314718f, s = 1 + r * (1 + r / 2 * (1 + r / 3 * (1 + r / 4 * (1 + r / 5 * (1 + r / 6)))));
    union { float f; int i; } u; u.i = (k + 127) << 23;
    return s * u.f;
}
static inline float f_pow(float x, float y) { return x <= 0 ? 0 : f_exp(y * f_log(x)); }
static inline float f_atan2(float y, float x)   /* to about 1e-4 rad: plenty to pick - / | \ */
{
    float ax = f_abs(x), ay = f_abs(y), a, r;
    if (ax == 0 && ay == 0) return 0;
    a = ax > ay ? ay / ax : ax / ay;
    float s = a * a;
    r = ((-0.0464964749f * s + 0.15931422f) * s - 0.327622764f) * s * a + a;
    if (ay > ax) r = PI_F / 2 - r;
    if (x < 0) r = PI_F - r;
    return y < 0 ? -r : r;
}
#endif
