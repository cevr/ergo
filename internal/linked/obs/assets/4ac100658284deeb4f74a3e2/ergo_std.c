/* ergo_std.c: the runtime primitives std's native bodies are written over
   (docs/specs/native-backend/std-externs.md, the primitive set). Each is
   here because Ergo cannot say it: a string's bytes or a buffer's memory
   (no unsafe view of memory in Ergo), a float's bits (no bit cast), one
   instruction Ergo has no operator for (population count, leading and
   trailing zeros, the 128-bit product and quotient, square root), or a
   search Go's assembly does a vector at a time. Every symbol is named in
   std's native.externs c rows, and its law in native.laws; ergo_std_test.c
   runs the laws here, under ASan in test-std-asan.

   ABI (the native route's, compiler/nativert.Extern): a string is two
   words, its bytes' address then its length; a []byte is three, address,
   length and capacity; a result over two words is written through
   memory (System V sret). A new buffer is a reference-counted block
   (ergo_rc_alloc, type tag ERGO_STD_BYTES), so the caller's Perceus drops
   it as any other; an append writes in place while the capacity holds,
   as Go's append does, and the old buffer stays the caller's to drop.
   Defects write Go's report to stderr and exit 2, as the Go route's do.

   Freestanding: no libc; memcpy and memmove come from ergo_mem.c. */

#include "ergo_rt.h"

enum { ERGO_STD_BYTES = 0x5354u };

typedef struct ErgoU64Pair {
    uint64_t hi;
    uint64_t lo;
} ErgoU64Pair;

ErgoStr ergo_std_str_slice(const uint8_t *p, int64_t n, int64_t i, int64_t j);
ErgoStr ergo_str_sub(const uint8_t *p, int64_t n, int64_t i, int64_t j);
void ergo_strs_drop(void *p);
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
uint64_t ergo_std_allocs_now(void);
int64_t ergo_std_allocs_per_run(int64_t runs, void *f);
void ergo_std_sleep(int64_t d);

/* Defects: Go's report, exit 2. */

static int std_itoa(int64_t v, uint8_t out[24]) {
    uint8_t tmp[24];
    int k = 0;
    uint64_t u = v < 0 ? (uint64_t)0 - (uint64_t)v : (uint64_t)v;
    do {
        tmp[k++] = (uint8_t)('0' + u % 10u);
        u /= 10u;
    } while (u != 0u);
    int n = 0;
    if (v < 0) {
        out[n++] = '-';
    }
    while (k > 0) {
        out[n++] = tmp[--k];
    }
    return n;
}

/* A panic's report is built in a StdText on the raising frame's stack
   (touched for CALL) and ended by ergo_exit_defect, which copies it into
   the fiber's defect cell at once and runs the pending exit actions; a
   fatal error is written at once and runs none, as Go's. A stack buffer,
   never a shared one: two fibers on two threads defect at once. */
typedef struct StdText {
    uint8_t b[192];
    int64_t n;
} StdText;

static void std_put(StdText *t, const char *s) {
    for (int64_t k = 0; s[k] != '\0' && t->n < (int64_t)sizeof(t->b); k++) {
        t->b[t->n++] = (uint8_t)s[k];
    }
}

/* std_report starts a panic's report; a panic inside an exit action that
   a defect runs is not reported (the first one is: it only counts). */
static void std_report(StdText *t) {
    t->n = 0;
    if (ergo_exit_unwinding()) {
        ergo_exit_defect(t->b, 0);
    }
}

static void std_put_int(StdText *t, int64_t v) {
    uint8_t b[25];
    int n = std_itoa(v, b);
    b[n] = 0u;
    std_put(t, (const char *)b);
}

_Noreturn static void std_defect(const char *text) {
    if (text[0] == 'f') {
        /* "fatal error: ...": no exit action runs. */
        int64_t n = 0;
        while (text[n] != '\0') {
            n++;
        }
        (void)ergo_write(2, (const uint8_t *)text, n);
        ergo_sys_exit(2);
    }
    StdText t;
    std_report(&t);
    std_put(&t, text);
    ergo_exit_defect(t.b, t.n);
}

_Noreturn void ergo_assert_failed(const uint8_t *msg, int64_t n) {
    static const char head[] = "panic: ";
    const int64_t h = (int64_t)(sizeof(head) - 1u);
    if (ergo_exit_unwinding() || n < 0) {
        ergo_exit_defect(msg, 0);
    }
    uint8_t *b = (uint8_t *)ergo_alloc((size_t)(h + n + 1));
    if (b == NULL) {
        std_defect("fatal error: runtime: out of memory\n");
    }
    for (int64_t k = 0; k < h; k++) {
        b[k] = (uint8_t)head[k];
    }
    for (int64_t k = 0; k < n; k++) {
        b[h + k] = msg[k];
    }
    b[h + n] = (uint8_t)'\n';
    ergo_exit_defect(b, h + n + 1);
}

/* Go's panic of a text (runtime/v1 IOLinesFailed; touched for CALL:
   POLY's rows): std io's Lines' read failure, "panic: " and the text. */
_Noreturn void ergo_io_lines_failed(const uint8_t *p, int64_t n) { ergo_assert_failed(p, n); }

/* "slice bounds out of range [:j] with length n", or "[i:j]" when i > j,
   Go's runtime/error.go boundsError texts for s[i:j]. */
_Noreturn static void std_bounds(int64_t i, int64_t j, int64_t n) {
    StdText t;
    std_report(&t);
    std_put(&t, "panic: runtime error: slice bounds out of range [");
    if (j < 0 || j > n) {
        std_put(&t, ":");
        std_put_int(&t, j);
        std_put(&t, "] with length ");
        std_put_int(&t, n);
    } else {
        std_put_int(&t, i);
        std_put(&t, ":");
        std_put_int(&t, j);
        std_put(&t, "]");
    }
    std_put(&t, "\n");
    ergo_exit_defect(t.b, t.n);
}

/* A buffer of cap bytes: as large as memory allows, as in Go; a size the
   heap cannot hold (ergo_rc_alloc's NULL) is the out-of-memory defect. */
static uint8_t *std_buffer(int64_t cap) {
    if (cap < 0) {
        std_defect("fatal error: runtime: out of memory\n");
    }
    uint8_t *p = ergo_rc_alloc((uint64_t)(cap == 0 ? 1 : cap), ERGO_STD_BYTES, 0u);
    if (p == NULL) {
        std_defect("fatal error: runtime: out of memory\n");
    }
    return p;
}

/* Go's growslice capacity for one-byte elements (runtime/slice.go
   nextslicecap): double a small slice, grow a large one by a quarter and
   192 until it holds need. Go's int arithmetic wraps: a doubled capacity
   past int is negative, so need is the answer, and so it is when a step
   passes int. Here the steps are unsigned (cap and need are below 2^63,
   so none wraps) and the doubling wraps as Go's does. */
int64_t ergo_std_grown(int64_t cap, int64_t need) {
    uint64_t c = (uint64_t)cap;
    int64_t dbl = (int64_t)(c + c);
    if (need > dbl) {
        return need;
    }
    if (cap < 256) {
        return dbl;
    }
    while (c < (uint64_t)need) {
        c += (c + 3u * 256u) >> 2;
    }
    if (c > (uint64_t)INT64_MAX) {
        return need;
    }
    return (int64_t)c;
}

int64_t ergo_slice_room(const void *p, int64_t cap, uint64_t size) {
    if (p == NULL) {
        return 0;
    }
    if (size == 0u) {
        return cap;
    }
    uint64_t held = ergo_rc_payload_size(p) / size;
    return held < (uint64_t)cap ? (int64_t)held : cap;
}

static ErgoBytes std_bytes(uint8_t *p, int64_t len, int64_t cap) {
    ErgoBytes b;
    b.ptr = p;
    b.len = len;
    b.cap = cap;
    return b;
}

/* Room for n more bytes after len: p itself when its block holds them
   (ergo_slice_room), else a copy of its len bytes in a block of cap when
   cap holds them (cap kept), else of Go's grown capacity. */
static ErgoBytes std_room(uint8_t *p, int64_t len, int64_t cap, int64_t n) {
    if (n <= cap - len && n <= ergo_slice_room(p, cap, 1u) - len) {
        return std_bytes(p, len, cap);
    }
    /* A length past int is more than memory holds: the out-of-memory
       defect, as Go's append runs out of memory first. */
    int64_t need;
    if (__builtin_add_overflow(len, n, &need)) {
        std_defect("fatal error: runtime: out of memory\n");
    }
    int64_t c = n <= cap - len ? cap : ergo_std_grown(cap, need);
    uint8_t *q = std_buffer(c);
    if (len > 0) {
        __builtin_memcpy(q, p, (size_t)len);
    }
    return std_bytes(q, len, c);
}

ErgoStr ergo_std_str_slice(const uint8_t *p, int64_t n, int64_t i, int64_t j) {
    if (j < 0 || j > n || i < 0 || i > j) {
        std_bounds(i, j, n);
    }
    ErgoStr s;
    s.ptr = p + i;
    s.len = j - i;
    return s;
}

ErgoBytes ergo_std_str_bytes(const uint8_t *p, int64_t n) {
    uint8_t *q = std_buffer(n);
    if (n > 0) {
        __builtin_memcpy(q, p, (size_t)n);
    }
    return std_bytes(q, n, n);
}

/* Static one-byte string blocks (0x00..0xFF), in read-only storage: each
   entry carries its own static ErgoRCHeader (ERGO_RC_STATIC_HEADER) right
   before its one byte (as Go's runtime.staticuint64s serves one-byte
   strings in runtime/string.go). Every string's data pointer remains its
   block's payload so no part shares its source's block, and dup, drop,
   share and ergo_rc_is_unique treat ERGO_RC_FLAG_STATIC as read-only and
   immortal so one-byte slices allocate nothing. */
typedef struct StdOneByte {
    ErgoRCHeader hdr;
    uint8_t b;
    uint8_t pad[7];
} StdOneByte;

_Static_assert(offsetof(StdOneByte, b) == sizeof(ErgoRCHeader), "StdOneByte payload must follow header");

#define STD_ONE_BYTE_1(v) {ERGO_RC_STATIC_HEADER(1u, ERGO_STD_BYTES), (uint8_t)(v), {0}}
#define STD_ONE_BYTE_16(hi)     STD_ONE_BYTE_1((hi) + 0x0u), STD_ONE_BYTE_1((hi) + 0x1u), STD_ONE_BYTE_1((hi) + 0x2u), STD_ONE_BYTE_1((hi) + 0x3u),     STD_ONE_BYTE_1((hi) + 0x4u), STD_ONE_BYTE_1((hi) + 0x5u), STD_ONE_BYTE_1((hi) + 0x6u), STD_ONE_BYTE_1((hi) + 0x7u),     STD_ONE_BYTE_1((hi) + 0x8u), STD_ONE_BYTE_1((hi) + 0x9u), STD_ONE_BYTE_1((hi) + 0xau), STD_ONE_BYTE_1((hi) + 0xbu),     STD_ONE_BYTE_1((hi) + 0xcu), STD_ONE_BYTE_1((hi) + 0xdu), STD_ONE_BYTE_1((hi) + 0xeu), STD_ONE_BYTE_1((hi) + 0xfu)

static const StdOneByte std_one_byte[256] = {
    STD_ONE_BYTE_16(0x00u), STD_ONE_BYTE_16(0x10u), STD_ONE_BYTE_16(0x20u), STD_ONE_BYTE_16(0x30u),
    STD_ONE_BYTE_16(0x40u), STD_ONE_BYTE_16(0x50u), STD_ONE_BYTE_16(0x60u), STD_ONE_BYTE_16(0x70u),
    STD_ONE_BYTE_16(0x80u), STD_ONE_BYTE_16(0x90u), STD_ONE_BYTE_16(0xa0u), STD_ONE_BYTE_16(0xb0u),
    STD_ONE_BYTE_16(0xc0u), STD_ONE_BYTE_16(0xd0u), STD_ONE_BYTE_16(0xe0u), STD_ONE_BYTE_16(0xf0u),
};

#undef STD_ONE_BYTE_16
#undef STD_ONE_BYTE_1

/* s[i:j] of a string on the native route: Go's bounds defect, else the
   empty string's nil when empty, a one-byte static block from std_one_byte
   when j - i == 1, or the bytes in a block of their own. A string's data
   pointer is always its block's payload, so a part cannot share its
   source's block; the static table satisfies that rule by giving each of
   the 256 one-byte strings its own static RC block. */
ErgoStr ergo_str_sub(const uint8_t *p, int64_t n, int64_t i, int64_t j) {
    if (j < 0 || j > n || i < 0 || i > j) {
        std_bounds(i, j, n);
    }
    ErgoStr s;
    if (i == j) {
        s.ptr = NULL;
        s.len = 0;
        return s;
    }
    if (j - i == 1) {
        s.ptr = &std_one_byte[p[i]].b;
        s.len = 1;
        return s;
    }
    uint8_t *q = std_buffer(j - i);
    __builtin_memcpy(q, p + i, (size_t)(j - i));
    s.ptr = q;
    s.len = j - i;
    return s;
}

/* The drop routine of a []string's block on the native route: it drops
   each element's data word. The block's slots past the slice's length are
   zero (ergo_rc_alloc zeroes a block, and a slice only grows into a
   fresh one), so they drop nothing. */
void ergo_strs_drop(void *p) {
    ErgoStr *v = (ErgoStr *)p;
    uint64_t n = ergo_rc_payload_size(p) / sizeof(ErgoStr);
    for (uint64_t i = 0; i < n; i++) {
        ergo_rc_drop((void *)(uintptr_t)v[i].ptr, NULL);
    }
}

ErgoStr ergo_std_bytes_text(const uint8_t *p, int64_t len, int64_t cap) {
    (void)cap;
    uint8_t *q = std_buffer(len);
    if (len > 0) {
        __builtin_memcpy(q, p, (size_t)len);
    }
    ErgoStr s;
    s.ptr = q;
    s.len = len;
    return s;
}

ErgoBytes ergo_std_append_str(uint8_t *p, int64_t len, int64_t cap, const uint8_t *s, int64_t n) {
    ErgoBytes b = std_room(p, len, cap, n);
    if (n > 0) {
        __builtin_memmove(b.ptr + b.len, s, (size_t)n);
    }
    b.len += n;
    return b;
}

ErgoBytes ergo_std_append_bytes(uint8_t *p, int64_t len, int64_t cap, const uint8_t *q, int64_t qlen, int64_t qcap) {
    (void)qcap;
    return ergo_std_append_str(p, len, cap, q, qlen);
}

/* StringsBuilderAppendFrom: n bytes from start appended, the copy reading
   what it wrote once start+n passes len (a repeat of the period
   len-start, LZ77's back reference). */
ErgoBytes ergo_std_append_from(uint8_t *p, int64_t len, int64_t cap, int64_t start, int64_t n) {
    if (start < 0 || start >= len || n < 0) {
        if (!(n == 0 && start >= 0 && start <= len)) {
            StdText t;
            std_report(&t);
            std_put(&t, "panic: runtime error: index out of range [");
            std_put_int(&t, start);
            std_put(&t, "] with length ");
            std_put_int(&t, len);
            std_put(&t, "\n");
            ergo_exit_defect(t.b, t.n);
        }
    }
    ErgoBytes b = std_room(p, len, cap, n);
    for (int64_t k = 0; k < n; k++) {
        b.ptr[b.len + k] = b.ptr[start + k];
    }
    b.len += n;
    return b;
}

ErgoBytes ergo_std_grow_bytes(uint8_t *p, int64_t len, int64_t cap, int64_t n) {
    if (n < 0) {
        std_defect("panic: strings.Builder.Grow: negative count\n");
    }
    if (cap - len >= n) {
        return std_bytes(p, len, cap);
    }
    /* Go's make([]byte, len, 2*cap+n): a capacity past int is makeslice's
       panic, never a wrapped small buffer. */
    int64_t c;
    if (__builtin_mul_overflow(cap, (int64_t)2, &c) || __builtin_add_overflow(c, n, &c)) {
        std_defect("panic: runtime error: makeslice: cap out of range\n");
    }
    uint8_t *q = std_buffer(c);
    if (len > 0) {
        __builtin_memcpy(q, p, (size_t)len);
    }
    return std_bytes(q, len, c);
}

ErgoStr ergo_std_rune_text(int32_t r) {
    uint8_t b[4];
    int n;
    uint32_t u = (uint32_t)r;
    if (r < 0 || u > 0x10FFFFu || (u >= 0xD800u && u <= 0xDFFFu)) {
        u = 0xFFFDu;
    }
    if (u < 0x80u) {
        b[0] = (uint8_t)u;
        n = 1;
    } else if (u < 0x800u) {
        b[0] = (uint8_t)(0xC0u | (u >> 6));
        b[1] = (uint8_t)(0x80u | (u & 0x3Fu));
        n = 2;
    } else if (u < 0x10000u) {
        b[0] = (uint8_t)(0xE0u | (u >> 12));
        b[1] = (uint8_t)(0x80u | ((u >> 6) & 0x3Fu));
        b[2] = (uint8_t)(0x80u | (u & 0x3Fu));
        n = 3;
    } else {
        b[0] = (uint8_t)(0xF0u | (u >> 18));
        b[1] = (uint8_t)(0x80u | ((u >> 12) & 0x3Fu));
        b[2] = (uint8_t)(0x80u | ((u >> 6) & 0x3Fu));
        b[3] = (uint8_t)(0x80u | (u & 0x3Fu));
        n = 4;
    }
    uint8_t *q = std_buffer(n);
    __builtin_memcpy(q, b, (size_t)n);
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

/* Bit casts. */

uint64_t ergo_std_float64_bits(double f) {
    uint64_t b;
    __builtin_memcpy(&b, &f, sizeof b);
    return b;
}

double ergo_std_float64_frombits(uint64_t b) {
    double f;
    __builtin_memcpy(&f, &b, sizeof f);
    return f;
}

uint32_t ergo_std_float32_bits(float f) {
    uint32_t b;
    __builtin_memcpy(&b, &f, sizeof b);
    return b;
}

float ergo_std_float32_frombits(uint32_t b) {
    float f;
    __builtin_memcpy(&f, &b, sizeof f);
    return f;
}

/* One instruction: SQRTSD or FSQRT, written as the instruction so no
   libm call (errno's path) is emitted. */
double ergo_std_sqrt(double x) {
#if defined(__x86_64__)
    double r;
    __asm__("sqrtsd %1, %0" : "=x"(r) : "x"(x));
    return r;
#elif defined(__aarch64__)
    double r;
    __asm__("fsqrt %d0, %d1" : "=w"(r) : "w"(x));
    return r;
#else
    return __builtin_sqrt(x);
#endif
}

/* Counts. */

/* The SWAR count (Go's math/bits.OnesCount64): __builtin_popcountll
   calls libgcc's __popcountdi2 on a target without POPCNT, which a
   freestanding link does not have; compilers turn this form into the
   instruction where the target has it. */
int64_t ergo_std_ones_count64(uint64_t x) {
    x = x - ((x >> 1) & 0x5555555555555555ull);
    x = (x & 0x3333333333333333ull) + ((x >> 2) & 0x3333333333333333ull);
    x = (x + (x >> 4)) & 0x0F0F0F0F0F0F0F0Full;
    return (int64_t)((x * 0x0101010101010101ull) >> 56);
}

int64_t ergo_std_trailing_zeros64(uint64_t x) { return x == 0u ? 64 : (int64_t)__builtin_ctzll(x); }

int64_t ergo_std_leading_zeros64(uint64_t x) { return x == 0u ? 64 : (int64_t)__builtin_clzll(x); }

ErgoU64Pair ergo_std_mul64(uint64_t x, uint64_t y) {
    unsigned __int128 p = (unsigned __int128)x * y;
    ErgoU64Pair r;
    r.hi = (uint64_t)(p >> 64);
    r.lo = (uint64_t)p;
    return r;
}

/* bits.Div64: (hi, lo) / y as quotient and remainder; y == 0 is Go's
   divide defect and y <= hi its overflow defect. */
ErgoU64Pair ergo_std_div64(uint64_t hi, uint64_t lo, uint64_t y) {
    if (y == 0u) {
        std_defect("panic: runtime error: integer divide by zero\n");
    }
    if (y <= hi) {
        std_defect("panic: runtime error: integer overflow\n");
    }
    /* Go's math/bits.Div64 (Hacker's Delight 9-4), 64-bit words only: a
       128-bit quotient would call libgcc's __udivti3, which a
       freestanding link does not have. */
    ErgoU64Pair r;
    if (hi == 0u) {
        r.hi = lo / y;
        r.lo = lo % y;
        return r;
    }
    const uint64_t two32 = 1ull << 32, mask32 = two32 - 1u;
    unsigned s = (unsigned)__builtin_clzll(y);
    y <<= s;
    uint64_t yn1 = y >> 32, yn0 = y & mask32;
    uint64_t un32 = s == 0u ? hi : (hi << s) | (lo >> (64u - s));
    uint64_t un10 = lo << s;
    uint64_t un1 = un10 >> 32, un0 = un10 & mask32;
    uint64_t q1 = un32 / yn1;
    uint64_t rhat = un32 - q1 * yn1;
    while (q1 >= two32 || q1 * yn0 > two32 * rhat + un1) {
        q1--;
        rhat += yn1;
        if (rhat >= two32) {
            break;
        }
    }
    uint64_t un21 = un32 * two32 + un1 - q1 * y;
    uint64_t q0 = un21 / yn1;
    rhat = un21 - q0 * yn1;
    while (q0 >= two32 || q0 * yn0 > two32 * rhat + un0) {
        q0--;
        rhat += yn1;
        if (rhat >= two32) {
            break;
        }
    }
    r.hi = q1 * two32 + q0;
    r.lo = (un21 * two32 + un0 - q0 * y) >> s;
    return r;
}

/* Go's math.FMA, its integer algorithm (math/fma.go): x*y+z rounded once,
   on any target, with no FMA instruction and no libm. */

static uint64_t fma_nonzero(uint64_t x) { return x != 0u ? 1u : 0u; }

static void fma_shl(uint64_t *u1, uint64_t *u2, unsigned n) {
    if (n == 0u) {
        return;
    }
    if (n >= 128u) {
        *u1 = 0u;
        *u2 = 0u;
    } else if (n >= 64u) {
        *u1 = *u2 << (n - 64u);
        *u2 = 0u;
    } else {
        *u1 = (*u1 << n) | (*u2 >> (64u - n));
        *u2 <<= n;
    }
}

static void fma_shr(uint64_t *u1, uint64_t *u2, unsigned n) {
    if (n == 0u) {
        return;
    }
    if (n >= 128u) {
        *u1 = 0u;
        *u2 = 0u;
    } else if (n >= 64u) {
        *u2 = *u1 >> (n - 64u);
        *u1 = 0u;
    } else {
        *u2 = (*u2 >> n) | (*u1 << (64u - n));
        *u1 >>= n;
    }
}

static void fma_shrcompress(uint64_t *u1, uint64_t *u2, unsigned n) {
    if (n == 0u) {
        return;
    }
    if (n == 64u) {
        *u2 = *u1 | fma_nonzero(*u2);
        *u1 = 0u;
        return;
    }
    if (n >= 128u) {
        *u2 = fma_nonzero(*u1 | *u2);
        *u1 = 0u;
        return;
    }
    uint64_t a = *u1, b = *u2;
    fma_shr(u1, u2, n);
    if (n < 64u) {
        *u2 |= fma_nonzero(b & ((1ull << n) - 1u));
    } else {
        *u2 |= fma_nonzero((a & ((1ull << (n - 64u)) - 1u)) | b);
    }
}

static int32_t fma_lz(uint64_t u1, uint64_t u2) {
    int32_t l = (int32_t)ergo_std_leading_zeros64(u1);
    if (l == 64) {
        l += (int32_t)ergo_std_leading_zeros64(u2);
    }
    return l;
}

static void fma_split(uint64_t b, uint32_t *sign, int32_t *exp, uint64_t *mant) {
    *sign = (uint32_t)(b >> 63);
    *exp = (int32_t)(b >> 52) & 0x7FF;
    *mant = b & ((1ull << 52) - 1u);
    if (*exp == 0) {
        unsigned shift = (unsigned)(ergo_std_leading_zeros64(*mant) - 11);
        *mant <<= shift;
        *exp = 1 - (int32_t)shift;
    } else {
        *mant |= 1ull << 52;
    }
}

double ergo_std_fma(double x, double y, double z) {
    const uint64_t uvinf = 0x7FF0000000000000ull;
    const int32_t bias = 1023;
    uint64_t bx = ergo_std_float64_bits(x), by = ergo_std_float64_bits(y), bz = ergo_std_float64_bits(z);
    if (x == 0.0 || y == 0.0 || (bx & uvinf) == uvinf || (by & uvinf) == uvinf) {
        return x * y + z;
    }
    if (z == 0.0) {
        return x * y;
    }
    if ((bz & uvinf) == uvinf) {
        return z;
    }
    uint32_t xs, ys, zs;
    int32_t xe, ye, ze;
    uint64_t xm, ym, zm;
    fma_split(bx, &xs, &xe, &xm);
    fma_split(by, &ys, &ye, &ym);
    fma_split(bz, &zs, &ze, &zm);

    int32_t pe = xe + ye - bias + 1;
    ErgoU64Pair pp = ergo_std_mul64(xm << 10, ym << 11);
    uint64_t pm1 = pp.hi, pm2 = pp.lo;
    uint64_t zm1 = zm << 10, zm2 = 0u;
    uint32_t ps = xs ^ ys;

    unsigned is62zero = (unsigned)((~pm1 >> 62) & 1u);
    fma_shl(&pm1, &pm2, is62zero);
    pe -= (int32_t)is62zero;

    if (pe < ze || (pe == ze && pm1 < zm1)) {
        uint32_t ts = ps;
        int32_t te = pe;
        uint64_t t1 = pm1, t2 = pm2;
        ps = zs;
        pe = ze;
        pm1 = zm1;
        pm2 = zm2;
        zs = ts;
        ze = te;
        zm1 = t1;
        zm2 = t2;
    }
    if (ps != zs && pe == ze && pm1 == zm1 && pm2 == zm2) {
        return 0.0;
    }
    fma_shrcompress(&zm1, &zm2, (unsigned)(pe - ze));

    uint64_t m;
    if (ps == zs) {
        unsigned __int128 sum = (((unsigned __int128)pm1 << 64) | pm2) + (((unsigned __int128)zm1 << 64) | zm2);
        pm1 = (uint64_t)(sum >> 64);
        pm2 = (uint64_t)sum;
        pe -= (int32_t)(~pm1 >> 63);
        fma_shrcompress(&pm1, &pm2, (unsigned)(64u + (pm1 >> 63)));
        m = pm2;
    } else {
        unsigned __int128 dif = (((unsigned __int128)pm1 << 64) | pm2) - (((unsigned __int128)zm1 << 64) | zm2);
        pm1 = (uint64_t)(dif >> 64);
        pm2 = (uint64_t)dif;
        int32_t nz = fma_lz(pm1, pm2);
        pe -= nz;
        fma_shl(&pm1, &pm2, (unsigned)(nz - 1));
        m = pm1 | fma_nonzero(pm2);
    }

    if (pe > 1022 + bias || (pe == 1022 + bias && ((m + (1ull << 9)) >> 63) == 1u)) {
        return ergo_std_float64_frombits(((uint64_t)ps << 63) | uvinf);
    }
    if (pe < 0) {
        unsigned n = (unsigned)(-pe);
        m = n >= 64u ? fma_nonzero(m) : (m >> n) | fma_nonzero(m & ((1ull << n) - 1u));
        pe = 0;
    }
    uint64_t halfway = ((m & ((1ull << 10) - 1u)) ^ (1ull << 9)) == 0u ? 1u : 0u;
    m = ((m + (1ull << 9)) >> 10) & ~halfway;
    if (m == 0u) {
        pe = 0;
    }
    return ergo_std_float64_frombits(((uint64_t)ps << 63) + ((uint64_t)pe << 52) + m);
}

/* Find substring: the first sub in s, or -1; a word-at-a-time scan for
   sub's first byte, then a compare (the vector form is owed: NB-6C). */

static uint64_t std_load64(const uint8_t *p) {
    uint64_t w;
    __builtin_memcpy(&w, p, sizeof w);
    return w;
}

int64_t ergo_std_find_substring(const uint8_t *s, int64_t n, const uint8_t *sub, int64_t m) {
    if (m == 0) {
        return 0;
    }
    if (m > n) {
        return -1;
    }
    const uint64_t lsb = 0x0101010101010101ull, msb = 0x8080808080808080ull;
    uint64_t pat = (uint64_t)sub[0] * lsb;
    int64_t last = n - m;
    int64_t i = 0;
    while (i <= last) {
        int64_t at = -1;
        while (i + 8 <= n && i <= last) {
            uint64_t x = std_load64(s + i) ^ pat;
            uint64_t t = (x - lsb) & ~x & msb;
            if (t != 0u) {
                at = i + (int64_t)(__builtin_ctzll(t) >> 3);
                break;
            }
            i += 8;
        }
        if (at < 0) {
            while (i <= last && s[i] != sub[0]) {
                i++;
            }
            if (i > last) {
                return -1;
            }
            at = i;
        }
        if (at > last) {
            return -1;
        }
        int64_t k = 1;
        while (k < m && s[at + k] == sub[k]) {
            k++;
        }
        if (k == m) {
            return at;
        }
        i = at + 1;
    }
    return -1;
}

/* Count substring: Go's strings.Count, the number of non-overlapping sub
   in s; an empty sub counts the runes of s plus one, a rune being what
   Go's UTF-8 decoder takes in one step (an invalid byte is one). One
   byte is counted a word at a time with the exact zero-byte mask (no
   borrow between bytes) and a population count; a longer sub is find
   substring repeated past each match. */

static int64_t std_rune_len(const uint8_t *s, int64_t n) {
    uint8_t c = s[0];
    if (c < 0xC2u || c > 0xF4u || n < 2) {
        return 1;
    }
    uint8_t lo = 0x80u, hi = 0xBFu;
    if (c == 0xE0u) {
        lo = 0xA0u;
    } else if (c == 0xEDu) {
        hi = 0x9Fu;
    } else if (c == 0xF0u) {
        lo = 0x90u;
    } else if (c == 0xF4u) {
        hi = 0x8Fu;
    }
    if (s[1] < lo || s[1] > hi) {
        return 1;
    }
    if (c < 0xE0u) {
        return 2;
    }
    if (n < 3 || s[2] < 0x80u || s[2] > 0xBFu) {
        return 1;
    }
    if (c < 0xF0u) {
        return 3;
    }
    if (n < 4 || s[3] < 0x80u || s[3] > 0xBFu) {
        return 1;
    }
    return 4;
}

int64_t ergo_std_count_substring(const uint8_t *s, int64_t n, const uint8_t *sub, int64_t m) {
    if (m == 0) {
        int64_t k = 0;
        for (int64_t i = 0; i < n; i += std_rune_len(s + i, n - i)) {
            k++;
        }
        return k + 1;
    }
    if (m == 1) {
        const uint64_t lsb = 0x0101010101010101ull, low = 0x7F7F7F7F7F7F7F7Full;
        uint64_t pat = (uint64_t)sub[0] * lsb;
        int64_t k = 0, i = 0;
        for (; i + 8 <= n; i += 8) {
            uint64_t x = std_load64(s + i) ^ pat;
            k += ergo_std_ones_count64(~(((x & low) + low) | x | low));
        }
        for (; i < n; i++) {
            k += s[i] == sub[0];
        }
        return k;
    }
    int64_t k = 0;
    for (;;) {
        int64_t at = ergo_std_find_substring(s, n, sub, m);
        if (at < 0) {
            return k;
        }
        k++;
        s += at + m;
        n -= at + m;
    }
}

/* testing.Allocs.PerRun (runtime/v1 AllocsPerRun): the mean heap allocation
   count of one call of f over runs calls after one warm-up call, read from
   ergo_alloc_stats. Runs below 1 is the defect Go raises. */
uint64_t ergo_std_allocs_now(void) { return ergo_alloc_stats().allocs; }

int64_t ergo_std_allocs_per_run(int64_t runs, void *f) {
    if (runs < 1) {
        StdText t;
        std_report(&t);
        std_put(&t, "panic: testing.AllocCounter.PerRun: runs ");
        std_put_int(&t, runs);
        std_put(&t, " is below 1\n");
        ergo_exit_defect(t.b, t.n);
    }
    uint64_t out[2] = {0u, 0u};
    ergo_call_closure1(f, NULL, out);
    uint64_t before = ergo_std_allocs_now();
    for (int64_t i = 0; i < runs; i++) {
        ergo_call_closure1(f, NULL, out);
    }
    uint64_t after = ergo_std_allocs_now();
    return (int64_t)((after - before) / (uint64_t)runs);
}

/* Prelude Sleep (runtime/rt.Sleep): parks a running fiber via ergo_sleep
   so a stop interrupts a long sleep, and falls back to nanosleep outside
   a fiber. Weak declarations keep single-fiber programs (which link no
   scheduler) from pulling sched.c out of the runtime archive. */
typedef struct ErgoFiber ErgoFiber;
typedef struct ErgoIoResult {
    int64_t res;
    uint32_t status;
    uint32_t _pad;
} ErgoIoResult;
enum { STD_IO_CANCELED = 1, STD_IO_UNSUPPORTED = 2 };
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);
__attribute__((weak)) ErgoIoResult ergo_sleep(uint64_t ns);
__attribute__((weak)) void ergo_unwind_stop(void);
#if defined(__APPLE__)
typedef struct StdTimespec {
    int64_t tv_sec;
    int64_t tv_nsec;
} StdTimespec;
int nanosleep(const StdTimespec *req, StdTimespec *rem);
int *__error(void);
#endif

void ergo_std_sleep(int64_t d) {
    if (d <= 0) {
        return;
    }
    if (ergo_sleep != NULL && ergo_fiber_self != NULL && ergo_fiber_self() != NULL) {
        ErgoIoResult r = ergo_sleep((uint64_t)d);
        if (r.status == STD_IO_CANCELED && ergo_unwind_stop != NULL) {
            /* A stop ended the sleep: the fiber unwinds here. */
            ergo_unwind_stop();
        }
        if (r.status != STD_IO_UNSUPPORTED) {
            return;
        }
    }
    ergo_stdout_flush();
#if defined(__APPLE__)
    StdTimespec ts = { d / 1000000000, d % 1000000000 };
    while (nanosleep(&ts, &ts) != 0 && (*__error()) == ERGO_SYS_EINTR) {
    }
#elif defined(__linux__) && (defined(__x86_64__) || defined(__aarch64__))
#if defined(__x86_64__)
    enum { STD_NR_NANOSLEEP = 35 };
#else
    enum { STD_NR_NANOSLEEP = 101 };
#endif
    struct {
        int64_t sec;
        int64_t nsec;
    } ts = { d / 1000000000, d % 1000000000 };
    while (ergo_sys_call6(STD_NR_NANOSLEEP, (int64_t)(uintptr_t)&ts, (int64_t)(uintptr_t)&ts, 0, 0, 0, 0) == -ERGO_SYS_EINTR) {
    }
#endif
}
