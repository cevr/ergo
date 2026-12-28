/* ergo_std_test.c: the laws of ergo_std.c's primitives, the C side of
   the laws std's native.laws names (slices.TextPrimitivesAgree,
   strings.WordSearchAgreesWithGo, bits.CountsAgreeWithGo,
   bits.WideAgreesWithGo, bits.DivAgreesWithGo, math.BitCastsRoundTrip,
   math.SqrtIsCorrectlyRounded). Each law runs
   over seeded inputs against a reference written the slow, obvious way;
   a failure prints the law, the seed and the case. Run hosted, under
   ASan and UBSan, and freestanding (make test-std). */

#include "ergo_rt.h"

typedef struct ErgoU64Pair {
    uint64_t hi;
    uint64_t lo;
} ErgoU64Pair;

ErgoStr ergo_std_str_slice(const uint8_t *p, int64_t n, int64_t i, int64_t j);
ErgoStr ergo_str_sub(const uint8_t *p, int64_t n, int64_t i, int64_t j);
ErgoBytes ergo_std_str_bytes(const uint8_t *p, int64_t n);
ErgoStr ergo_std_bytes_text(const uint8_t *p, int64_t len, int64_t cap);
ErgoBytes ergo_std_append_str(uint8_t *p, int64_t len, int64_t cap, const uint8_t *s, int64_t n);
ErgoBytes ergo_std_append_bytes(uint8_t *p, int64_t len, int64_t cap, const uint8_t *q, int64_t qlen, int64_t qcap);
ErgoBytes ergo_std_append_from(uint8_t *p, int64_t len, int64_t cap, int64_t start, int64_t n);
ErgoBytes ergo_std_grow_bytes(uint8_t *p, int64_t len, int64_t cap, int64_t n);
ErgoStr ergo_std_rune_text(int32_t r);
uint64_t ergo_std_float64_bits(double f);
double ergo_std_float64_frombits(uint64_t b);
uint32_t ergo_std_float32_bits(float f);
float ergo_std_float32_frombits(uint32_t b);
double ergo_std_sqrt(double x);
double ergo_std_fma(double x, double y, double z);
int64_t ergo_std_ones_count64(uint64_t x);
int64_t ergo_std_trailing_zeros64(uint64_t x);
int64_t ergo_std_leading_zeros64(uint64_t x);
ErgoU64Pair ergo_std_mul64(uint64_t x, uint64_t y);
ErgoU64Pair ergo_std_div64(uint64_t hi, uint64_t lo, uint64_t y);
int64_t ergo_std_find_substring(const uint8_t *s, int64_t n, const uint8_t *sub, int64_t m);
int64_t ergo_std_count_substring(const uint8_t *s, int64_t n, const uint8_t *sub, int64_t m);

static int g_failures = 0;
static uint64_t g_seed = 0x9E3779B97F4A7C15ull;

#define OUT_LIT(s) ((void)ergo_write(2, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))

static void out_u64(uint64_t v) {
    uint8_t buf[20];
    int i = 20;
    do {
        buf[--i] = (uint8_t)('0' + (v % 10u));
        v /= 10u;
    } while (v != 0u);
    (void)ergo_write(2, buf + i, (int64_t)(20 - i));
}

/* LAW(name, case, cond): a failing case prints the law, the seed it ran
   from, the case number and the line; the seed is fixed, so a rerun
   replays it. */
#define LAW(name, k, cond)                                                       \
    do {                                                                         \
        if (!(cond)) {                                                           \
            OUT_LIT("FAIL law " name " case ");                                  \
            out_u64((uint64_t)(k));                                              \
            OUT_LIT(" seed ");                                                   \
            out_u64(g_seed);                                                     \
            OUT_LIT(" line ");                                                   \
            out_u64((uint64_t)__LINE__);                                         \
            OUT_LIT(": " #cond "\n");                                            \
            g_failures++;                                                        \
        }                                                                        \
    } while (0)

static uint64_t g_state;

static uint64_t next(void) {
    uint64_t x = g_state;
    x ^= x << 13;
    x ^= x >> 7;
    x ^= x << 17;
    g_state = x;
    return x;
}

/* An edge-heavy word: zero, all ones, a power of two or its neighbour,
   or a random word. */
static uint64_t word(void) {
    switch (next() % 6u) {
    case 0:
        return 0u;
    case 1:
        return ~0ull;
    case 2:
        return 1ull << (next() % 64u);
    case 3:
        return (1ull << (next() % 64u)) - 1u;
    default:
        return next();
    }
}

static void drop(const void *p) { ergo_rc_drop((void *)p, NULL); }

static bool same(const uint8_t *a, const uint8_t *b, int64_t n) {
    for (int64_t i = 0; i < n; i++) {
        if (a[i] != b[i]) {
            return false;
        }
    }
    return true;
}

enum { CASES = 2000 };

/* bits.CountsAgreeWithGo: the counts are the bit-by-bit counts. */
static void law_counts(void) {
    for (int k = 0; k < CASES; k++) {
        uint64_t x = word();
        int64_t ones = 0, tz = 64, lz = 64;
        for (int b = 0; b < 64; b++) {
            if ((x >> b) & 1u) {
                ones++;
                if (tz == 64) {
                    tz = b;
                }
                lz = 63 - b;
            }
        }
        LAW("bits.CountsAgreeWithGo", k, ergo_std_ones_count64(x) == ones);
        LAW("bits.CountsAgreeWithGo", k, ergo_std_trailing_zeros64(x) == tz);
        LAW("bits.CountsAgreeWithGo", k, ergo_std_leading_zeros64(x) == lz);
    }
}

/* The 128-bit product by four 32-bit partial products, the reference. */
static ErgoU64Pair slow_mul(uint64_t x, uint64_t y) {
    uint64_t x0 = x & 0xFFFFFFFFu, x1 = x >> 32, y0 = y & 0xFFFFFFFFu, y1 = y >> 32;
    uint64_t w0 = x0 * y0;
    uint64_t t = x1 * y0 + (w0 >> 32);
    uint64_t w1 = (t & 0xFFFFFFFFu) + x0 * y1;
    ErgoU64Pair r;
    r.hi = x1 * y1 + (t >> 32) + (w1 >> 32);
    r.lo = x * y;
    return r;
}

/* bits.WideAgreesWithGo and bits.DivAgreesWithGo: Mul64 is the partial
   products' sum, and Div64's quotient and remainder rebuild the
   dividend with the remainder under the divisor. */
static void law_wide(void) {
    for (int k = 0; k < CASES; k++) {
        uint64_t x = word(), y = word();
        ErgoU64Pair p = ergo_std_mul64(x, y), q = slow_mul(x, y);
        LAW("bits.WideAgreesWithGo", k, p.hi == q.hi && p.lo == q.lo);
        uint64_t d = word() | 1u;
        uint64_t hi = d == 1u ? 0u : next() % d, lo = word();
        ErgoU64Pair r = ergo_std_div64(hi, lo, d);
        ErgoU64Pair back = ergo_std_mul64(r.hi, d);
        uint64_t blo = back.lo + r.lo;
        uint64_t bhi = back.hi + (blo < back.lo ? 1u : 0u);
        LAW("bits.DivAgreesWithGo", k, r.lo < d && bhi == hi && blo == lo);
    }
}

/* math.BitCastsRoundTrip: the bits of a float and the float of the bits
   are inverses, and agree with the IEEE layout of known values. */
static void law_bitcasts(void) {
    LAW("math.BitCastsRoundTrip", 0, ergo_std_float64_bits(1.0) == 0x3FF0000000000000ull);
    LAW("math.BitCastsRoundTrip", 0, ergo_std_float64_bits(-0.0) == 0x8000000000000000ull);
    LAW("math.BitCastsRoundTrip", 0, ergo_std_float32_bits(1.0f) == 0x3F800000u);
    for (int k = 0; k < CASES; k++) {
        uint64_t b = word();
        double f = ergo_std_float64_frombits(b);
        LAW("math.BitCastsRoundTrip", k, ergo_std_float64_bits(f) == b);
        uint32_t b32 = (uint32_t)b;
        LAW("math.BitCastsRoundTrip", k, ergo_std_float32_bits(ergo_std_float32_frombits(b32)) == b32);
    }
}

/* Dekker's exact product error: a*b - fl(a*b), the reference of
   fma(a, b, -fl(a*b)) when nothing overflows or underflows. */
static void split(double a, double *hi, double *lo) {
    double c = 134217729.0 * a;
    *hi = c - (c - a);
    *lo = a - *hi;
}

static double two_product_err(double a, double b, double p) {
    double ah, al, bh, bl;
    split(a, &ah, &al);
    split(b, &bh, &bl);
    return ((ah * bh - p) + ah * bl + al * bh) + al * bl;
}

static double unit(void) {
    /* A float in [1, 2) times a power of two in [2^-20, 2^20]. */
    double m = ergo_std_float64_frombits(0x3FF0000000000000ull | (next() >> 12));
    int e = (int)(next() % 41u) - 20;
    double s = 1.0;
    for (int i = 0; i < (e < 0 ? -e : e); i++) {
        s *= 2.0;
    }
    return e < 0 ? m / s : m * s;
}

static double fabs_(double x) { return x < 0.0 ? -x : x; }

/* math.SqrtIsCorrectlyRounded: FMA rounds once (its result is the exact
   product error, and small integers' exact sums), and Sqrt's result is
   the float whose square is nearest x: neither neighbour's residual,
   computed exactly with FMA, is smaller. */
static void law_sqrt_fma(void) {
    for (int k = 0; k < CASES; k++) {
        double a = unit(), b = unit();
        if (next() & 1u) {
            a = -a;
        }
        double p = a * b;
        LAW("math.SqrtIsCorrectlyRounded", k, ergo_std_fma(a, b, -p) == two_product_err(a, b, p));
        int64_t x = (int64_t)(next() % 67108864u), y = (int64_t)(next() % 67108864u), z = (int64_t)(next() % 4096u) - 2048;
        LAW("math.SqrtIsCorrectlyRounded", k, ergo_std_fma((double)x, (double)y, (double)z) == (double)(x * y + z));

        double v = unit();
        double r = ergo_std_sqrt(v);
        double up = ergo_std_float64_frombits(ergo_std_float64_bits(r) + 1u);
        double down = ergo_std_float64_frombits(ergo_std_float64_bits(r) - 1u);
        double e = fabs_(ergo_std_fma(r, r, -v));
        LAW("math.SqrtIsCorrectlyRounded", k, e <= fabs_(ergo_std_fma(up, up, -v)) && e <= fabs_(ergo_std_fma(down, down, -v)));
    }
    LAW("math.SqrtIsCorrectlyRounded", 0, ergo_std_sqrt(4.0) == 2.0 && ergo_std_sqrt(0.0) == 0.0);
    double nan = ergo_std_sqrt(-1.0);
    LAW("math.SqrtIsCorrectlyRounded", 0, nan != nan);
    double inf = ergo_std_float64_frombits(0x7FF0000000000000ull);
    LAW("math.SqrtIsCorrectlyRounded", 0, ergo_std_fma(inf, 2.0, 1.0) == inf && ergo_std_fma(1.0, 2.0, inf) == inf);
    LAW("math.SqrtIsCorrectlyRounded", 0, ergo_std_fma(2.0, 3.0, -6.0) == 0.0);
}

static int64_t slow_find(const uint8_t *s, int64_t n, const uint8_t *sub, int64_t m) {
    for (int64_t i = 0; i + m <= n; i++) {
        if (same(s + i, sub, m)) {
            return i;
        }
    }
    return -1;
}

/* strings.WordSearchAgreesWithGo: find substring is the first offset
   the byte-by-byte search finds, at every alignment of s (the text sits
   at an offset into a larger array) and for texts over a two-letter
   alphabet, where near matches are common. */
static void law_find(void) {
    uint8_t buf[96], sub[12];
    for (int k = 0; k < CASES * 4; k++) {
        int64_t off = (int64_t)(next() % 8u);
        int64_t n = (int64_t)(next() % 80u);
        int64_t m = (int64_t)(next() % 12u);
        uint8_t alpha = (uint8_t)(next() % 3u + 1u);
        for (int64_t i = 0; i < off + n; i++) {
            buf[i] = (uint8_t)('a' + next() % alpha);
        }
        for (int64_t i = 0; i < m; i++) {
            sub[i] = (uint8_t)('a' + next() % alpha);
        }
        if (m > 0 && n >= m && (next() & 1u)) {
            int64_t at = (int64_t)(next() % (uint64_t)(n - m + 1));
            for (int64_t i = 0; i < m; i++) {
                buf[off + at + i] = sub[i];
            }
        }
        const uint8_t *s = buf + off;
        LAW("strings.WordSearchAgreesWithGo", k, ergo_std_find_substring(s, n, sub, m) == slow_find(s, n, sub, m));
    }
}

/* The rune length a decoder takes at s: the longest L in 4, 3, 2 whose
   bytes have UTF-8's shape and whose code point needs L bytes, is no
   surrogate and is at most U+10FFFF; else 1. */
static int64_t slow_rune_len(const uint8_t *s, int64_t n) {
    static const uint8_t lead_mask[5] = {0, 0, 0x1Fu, 0x0Fu, 0x07u};
    static const uint8_t lead_tag[5] = {0, 0, 0xC0u, 0xE0u, 0xF0u};
    static const uint32_t least[5] = {0, 0, 0x80u, 0x800u, 0x10000u};
    for (int64_t l = 4; l >= 2; l--) {
        if (n < l || (s[0] & (uint8_t)~lead_mask[l]) != lead_tag[l]) {
            continue;
        }
        uint32_t v = s[0] & lead_mask[l];
        int ok = 1;
        for (int64_t j = 1; j < l; j++) {
            ok = ok && (s[j] & 0xC0u) == 0x80u;
            v = (v << 6) | (s[j] & 0x3Fu);
        }
        if (ok && v >= least[l] && v <= 0x10FFFFu && (v < 0xD800u || v > 0xDFFFu)) {
            return l;
        }
    }
    return 1;
}

static int64_t slow_count(const uint8_t *s, int64_t n, const uint8_t *sub, int64_t m) {
    int64_t k = 0;
    if (m == 0) {
        for (int64_t i = 0; i < n; i += slow_rune_len(s + i, n - i)) {
            k++;
        }
        return k + 1;
    }
    for (int64_t i = 0; i + m <= n;) {
        if (same(s + i, sub, m)) {
            k++;
            i += m;
        } else {
            i++;
        }
    }
    return k;
}

/* strings.WordSearchAgreesWithGo (count substring): the count is the
   byte-by-byte count of non-overlapping matches, at every alignment; one
   byte over its one-bit neighbours (c^1, c^0x80, c+1: what a borrowing
   word compare mistakes for c); an empty sub over UTF-8's edge bytes
   (overlong, surrogate and beyond-U+10FFFF leads, truncated tails). */
static void law_count(void) {
    static const uint8_t edges[] = {'a', 0x80u, 0x8Fu, 0x90u, 0x9Fu, 0xA0u, 0xBFu, 0xC0u, 0xC2u, 0xDFu, 0xE0u, 0xEDu, 0xEFu, 0xF0u, 0xF4u, 0xF5u, 0xFFu};
    uint8_t buf[96], sub[12];
    for (int k = 0; k < CASES * 4; k++) {
        int64_t off = (int64_t)(next() % 8u);
        int64_t n = (int64_t)(next() % 80u);
        int64_t m = (int64_t)(next() % 4u);
        uint8_t c = (uint8_t)next();
        uint8_t alpha[5] = {c, (uint8_t)(c ^ 1u), (uint8_t)(c ^ 0x80u), (uint8_t)(c + 1u), 'a'};
        for (int64_t i = 0; i < off + n; i++) {
            uint64_t r = next();
            buf[i] = m == 0 ? edges[r % sizeof edges] : m == 1 ? alpha[r % 5u] : (uint8_t)('a' + r % 2u);
        }
        sub[0] = c;
        for (int64_t i = 1; i < m; i++) {
            sub[i] = (uint8_t)('a' + next() % 2u);
        }
        if (m > 1) {
            sub[0] = (uint8_t)('a' + next() % 2u);
        }
        const uint8_t *s = buf + off;
        LAW("strings.WordSearchAgreesWithGo", k, ergo_std_count_substring(s, n, sub, m) == slow_count(s, n, sub, m));
    }
}

static int64_t slow_rune(int32_t r, uint8_t out[4]) {
    uint32_t u = (uint32_t)r;
    if (r < 0 || u > 0x10FFFFu || (u >= 0xD800u && u <= 0xDFFFu)) {
        u = 0xFFFDu;
    }
    int64_t n = u < 0x80u ? 1 : u < 0x800u ? 2 : u < 0x10000u ? 3 : 4;
    if (n == 1) {
        out[0] = (uint8_t)u;
        return 1;
    }
    for (int64_t i = n - 1; i > 0; i--) {
        out[i] = (uint8_t)(0x80u | (u & 0x3Fu));
        u >>= 6;
    }
    out[0] = (uint8_t)((0xF00u >> n) | u);
    return n;
}

/* slices.TextPrimitivesAgree: a slice is a window, Bytes and Text copies,
   an append is the concatenation (in place while the capacity holds),
   AppendFrom the byte-by-byte back reference, Grow leaves room, and a
   rune's text is its UTF-8 (U+FFFD for no rune). */
static void law_text(void) {
    uint8_t src[64], ref[256];
    for (int k = 0; k < CASES; k++) {
        int64_t n = (int64_t)(next() % 64u);
        for (int64_t i = 0; i < n; i++) {
            src[i] = (uint8_t)next();
        }
        int64_t j = n == 0 ? 0 : (int64_t)(next() % (uint64_t)(n + 1));
        int64_t i = j == 0 ? 0 : (int64_t)(next() % (uint64_t)(j + 1));
        ErgoStr w = ergo_std_str_slice(src, n, i, j);
        LAW("slices.TextPrimitivesAgree", k, w.ptr == src + i && w.len == j - i);

        ErgoBytes b = ergo_std_str_bytes(src, n);
        LAW("slices.TextPrimitivesAgree", k, b.len == n && b.cap == n && b.ptr != src && same(b.ptr, src, n));
        ErgoStr t = ergo_std_bytes_text(b.ptr, b.len, b.cap);
        LAW("slices.TextPrimitivesAgree", k, t.len == n && same(t.ptr, src, n));
        drop(t.ptr);

        /* Append w, then w's bytes, then a back reference. */
        int64_t rl = 0;
        for (int64_t q = 0; q < n; q++) {
            ref[rl++] = src[q];
        }
        ErgoBytes a = ergo_std_append_str(b.ptr, b.len, b.cap, w.ptr, w.len);
        for (int64_t q = 0; q < w.len; q++) {
            ref[rl++] = w.ptr[q];
        }
        LAW("slices.TextPrimitivesAgree", k, a.len == rl && a.cap >= a.len && same(a.ptr, ref, rl));
        if (a.ptr != b.ptr) {
            drop(b.ptr);
        }
        ErgoBytes c = ergo_std_append_bytes(a.ptr, a.len, a.cap, src, i, i);
        for (int64_t q = 0; q < i; q++) {
            ref[rl++] = src[q];
        }
        LAW("slices.TextPrimitivesAgree", k, c.len == rl && same(c.ptr, ref, rl));
        if (c.ptr != a.ptr) {
            drop(a.ptr);
        }
        if (c.len > 0) {
            int64_t start = (int64_t)(next() % (uint64_t)c.len);
            int64_t cnt = (int64_t)(next() % 40u);
            ErgoBytes d = ergo_std_append_from(c.ptr, c.len, c.cap, start, cnt);
            for (int64_t q = 0; q < cnt; q++) {
                ref[rl] = ref[start + q];
                rl++;
            }
            LAW("slices.TextPrimitivesAgree", k, d.len == rl && same(d.ptr, ref, rl));
            if (d.ptr != c.ptr) {
                drop(c.ptr);
            }
            c = d;
        }
        int64_t more = (int64_t)(next() % 100u);
        ErgoBytes g = ergo_std_grow_bytes(c.ptr, c.len, c.cap, more);
        LAW("slices.TextPrimitivesAgree", k, g.len == c.len && g.cap - g.len >= more && same(g.ptr, ref, rl));
        if (g.ptr != c.ptr) {
            drop(c.ptr);
        }
        /* The room Grow promised takes the bytes in place. */
        ErgoBytes h = ergo_std_append_str(g.ptr, g.len, g.cap, src, more < n ? more : n);
        LAW("slices.TextPrimitivesAgree", k, h.ptr == g.ptr);
        drop(h.ptr);

        int32_t r = (int32_t)(next() % 6u == 0u ? next() : next() % 0x110000u);
        uint8_t want[4];
        int64_t wn = slow_rune(r, want);
        ErgoStr rt = ergo_std_rune_text(r);
        LAW("slices.TextPrimitivesAgree", k, rt.len == wn && same(rt.ptr, want, wn));
        drop(rt.ptr);
    }
}

/* The rune edges: each length's ends, the surrogates' ends, the last
   rune and the first past it, a negative. */
static void law_rune_edges(void) {
    static const int32_t edges[] = {0, 0x7F, 0x80, 0x7FF, 0x800, 0xD7FF, 0xD800, 0xDFFF, 0xE000, 0xFFFF, 0x10000, 0x10FFFF, 0x110000, -1};
    for (int k = 0; k < (int)(sizeof edges / sizeof edges[0]); k++) {
        uint8_t want[4];
        int64_t wn = slow_rune(edges[k], want);
        ErgoStr rt = ergo_std_rune_text(edges[k]);
        LAW("slices.TextPrimitivesAgree", k, rt.len == wn && same(rt.ptr, want, wn));
        drop(rt.ptr);
    }
}

/* The growth of an append past its capacity, around 2^31, 2^32, 2^62 and
   INT64_MAX: it always holds what is needed and is an int (never a size
   that wrapped short), doubles a small buffer, and gives need when a
   step would pass int, as Go's nextslicecap. */
int64_t ergo_std_grown(int64_t cap, int64_t need);

static void law_grown(void) {
    static const int64_t bases[] = {(int64_t)1 << 31, (int64_t)1 << 32, (int64_t)1 << 62, INT64_MAX - 8};
    int k = 0;
    for (int b = 0; b < 4; b++) {
        for (int64_t d = -3; d <= 3; d++) {
            int64_t cap = bases[b] + (d < 0 ? d : 0);
            int64_t need = cap + 1 + (int64_t)(next() % 8u);
            if (need < cap) {
                need = INT64_MAX;
            }
            int64_t g = ergo_std_grown(cap, need);
            LAW("slices.TextPrimitivesAgree", k, g >= need && g > 0);
            k++;
        }
    }
    LAW("slices.TextPrimitivesAgree", k, ergo_std_grown(100, 101) == 200 && ergo_std_grown(100, 300) == 300);
    LAW("slices.TextPrimitivesAgree", k + 1, ergo_std_grown(1024, 1025) == 1024 + (1024 + 768) / 4);
    LAW("slices.TextPrimitivesAgree", k + 2, ergo_std_grown((int64_t)1 << 62, ((int64_t)1 << 62) + 1) == ((int64_t)1 << 62) + 1);
}

/* One-byte string slices (ergo_str_sub with j - i == 1) return read-only
   static blocks with zero heap allocations, outlive their source buffer,
   report non-unique/static RC metadata, survive dup/share/drop, and copy
   into a fresh buffer when converted to []byte and appended to. */
static void law_str_sub_one_byte_static(void) {
    uint64_t live0 = ergo_alloc_stats().live_blocks;
    uint8_t all[256];
    for (int b = 0; b < 256; b++) {
        all[b] = (uint8_t)b;
    }
    ErgoStr src = ergo_std_bytes_text(all, 256, 256);
    ErgoStr subs[256];
    uint64_t before = ergo_alloc_stats().allocs;
    for (int b = 0; b < 256; b++) {
        subs[b] = ergo_str_sub(src.ptr, src.len, b, b + 1);
    }
    uint64_t after = ergo_alloc_stats().allocs;
    LAW("StrSubOneByteStatic", 0, after == before);
    /* Drop the heap source before reading any one-byte substring. */
    drop(src.ptr);
    for (int b = 0; b < 256; b++) {
        ErgoStr s = subs[b];
        bool ok = s.ptr != NULL && s.len == 1 && s.ptr[0] == (uint8_t)b &&
                  !ergo_rc_is_unique(s.ptr) &&
                  (ergo_rc_flags(s.ptr) & ERGO_RC_FLAG_STATIC) != 0u &&
                  ergo_rc_payload_size(s.ptr) == 1u;
        LAW("StrSubOneByteStatic", b + 1, ok);
        uint64_t a0 = ergo_alloc_stats().allocs;
        void *d = ergo_rc_dup((void *)s.ptr);
        uint32_t sh = ergo_rc_share((void *)s.ptr);
        drop(d);
        drop(s.ptr);
        LAW("StrSubOneByteStatic", b + 257, d == (const void *)s.ptr && sh == 0u && s.ptr[0] == (uint8_t)b && ergo_alloc_stats().allocs == a0);
    }
    for (int k = 0; k < 64; k++) {
        int64_t n = 1 + (int64_t)(next() % 64u);
        uint8_t buf[64];
        for (int64_t i = 0; i < n; i++) {
            buf[i] = (uint8_t)next();
        }
        int64_t at = (int64_t)(next() % (uint64_t)n);
        uint64_t a0 = ergo_alloc_stats().allocs;
        ErgoStr s = ergo_str_sub(buf, n, at, at + 1);
        LAW("StrSubOneByteStatic", 600 + k, ergo_alloc_stats().allocs == a0 && s.len == 1 && s.ptr[0] == buf[at]);
        ErgoBytes cp = ergo_std_str_bytes(s.ptr, s.len);
        LAW("StrSubOneByteStatic", 700 + k, cp.ptr != s.ptr && cp.len == 1 && cp.ptr[0] == buf[at]);
        cp.ptr[0] = (uint8_t)(buf[at] ^ 0xffu);
        uint8_t tail[2] = {0x21u, 0x3fu};
        ErgoBytes ap = ergo_std_append_str(cp.ptr, cp.len, cp.cap, tail, 2);
        if (ap.ptr != cp.ptr) {
            drop(cp.ptr);
        }
        LAW("StrSubOneByteStatic", 800 + k, ap.len == 3 && ap.ptr[0] == (uint8_t)(buf[at] ^ 0xffu) && s.ptr[0] == buf[at]);
        drop(ap.ptr);
        drop(s.ptr);
    }
    LAW("StrSubOneByteStatic", 900, ergo_alloc_stats().live_blocks == live0);
}

int main(void) {
    g_state = g_seed;
    law_str_sub_one_byte_static();
    law_grown();
    law_rune_edges();
    law_counts();
    law_wide();
    law_bitcasts();
    law_sqrt_fma();
    law_find();
    law_count();
    law_text();
    ErgoAllocStats st = ergo_alloc_stats();
    if (st.live_blocks != 0u) {
        OUT_LIT("FAIL ergo_std_test: blocks left live: ");
        out_u64(st.live_blocks);
        OUT_LIT("\n");
        g_failures++;
    }
    if (g_failures != 0) {
        OUT_LIT("ergo_std_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_std_test: all laws hold\n");
    return 0;
}
