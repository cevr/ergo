/* ergo_rand.c: std rand's host draws (RAND-HOST-NATIVE): the process's
   one host source, as Go's math/rand/v2 global is Go's. Each answers what
   its Go route twin in runtime/v1/rand answers, and the law that holds
   them equal is compiler/nativert/kernelcheck's
   TestNativeHostKernelsAgreeWithGo: a draw is not compared with Go's (two
   random draws differ by design), it is held to the contract Go's body has:
   IntN in 0..n-1, Float64 in [0, 1), a Uint64 that advances, SecureBytes of
   n bytes from the operating system, and Go's panics for an IntN of 0 and
   a negative length.

   The source is ChaCha8 seeded once from the kernel's random source, as
   Go's global is: 8 blocks (512 bytes) of keystream at a time, drawn as
   little-endian 64-bit words, under one lock (the native program runs on
   one worker, NB-4; a task's draw may still interleave with another's).

   A string is two words (ergo_rt.h's ErgoStr), a bool is 0 or 1, and a
   fresh string is a reference-counted block the caller owns. */

#include "ergo_os.h"
#include "ergo_rt.h"

int64_t ergo_sys_getrandom(void *buf, size_t n, uint32_t flags);

enum {
    RAND_BYTES = 0x5354u,
    RAND_KEY_WORDS = 8,
    RAND_BLOCK = 64,
    RAND_BLOCKS = 8,
    RAND_BUF = RAND_BLOCK * RAND_BLOCKS
};

static const uint32_t rand_const[4] = {0x61707865u, 0x3320646eu, 0x79622d32u, 0x6b206574u};

typedef struct RandState {
    uint32_t key[RAND_KEY_WORDS];
    uint64_t counter;
    uint8_t buf[RAND_BUF];
    int64_t pos;
    bool seeded;
} RandState;

static RandState rand_state;
static ErgoLock rand_lock = ERGO_LOCK_INIT;

static uint32_t rand_rotl(uint32_t x, int n) { return (x << n) | (x >> (32 - n)); }

static void rand_round(uint32_t *x, int a, int b, int c, int d) {
    x[a] += x[b];
    x[d] = rand_rotl(x[d] ^ x[a], 16);
    x[c] += x[d];
    x[b] = rand_rotl(x[b] ^ x[c], 12);
    x[a] += x[b];
    x[d] = rand_rotl(x[d] ^ x[a], 8);
    x[c] += x[d];
    x[b] = rand_rotl(x[b] ^ x[c], 7);
}

static uint32_t rand_le32(const uint8_t *p) {
    return (uint32_t)p[0] | ((uint32_t)p[1] << 8) | ((uint32_t)p[2] << 16) | ((uint32_t)p[3] << 24);
}

static void rand_put_le32(uint8_t *p, uint32_t v) {
    p[0] = (uint8_t)v;
    p[1] = (uint8_t)(v >> 8);
    p[2] = (uint8_t)(v >> 16);
    p[3] = (uint8_t)(v >> 24);
}

/* One ChaCha8 block of the state at key and counter, 8 rounds (four
   double rounds), the input added back. */
static void rand_block(const uint32_t key[RAND_KEY_WORDS], uint64_t counter, uint8_t out[RAND_BLOCK]) {
    uint32_t st[16];
    for (int i = 0; i < 4; i++) {
        st[i] = rand_const[i];
    }
    for (int i = 0; i < RAND_KEY_WORDS; i++) {
        st[4 + i] = key[i];
    }
    st[12] = (uint32_t)counter;
    st[13] = (uint32_t)(counter >> 32);
    st[14] = 0u;
    st[15] = 0u;
    uint32_t x[16];
    for (int i = 0; i < 16; i++) {
        x[i] = st[i];
    }
    for (int i = 0; i < 4; i++) {
        rand_round(x, 0, 4, 8, 12);
        rand_round(x, 1, 5, 9, 13);
        rand_round(x, 2, 6, 10, 14);
        rand_round(x, 3, 7, 11, 15);
        rand_round(x, 0, 5, 10, 15);
        rand_round(x, 1, 6, 11, 12);
        rand_round(x, 2, 7, 8, 13);
        rand_round(x, 3, 4, 9, 14);
    }
    for (int i = 0; i < 16; i++) {
        rand_put_le32(out + 4 * i, x[i] + st[i]);
    }
}

static _Noreturn void rand_fatal(const char *text);

/* rand_seed reads the operating system's 32 bytes, as Go's global rand is
   seeded at init: the kernel's source never fails (Go's Read crashes the
   program when the source does), so a failed read is a fatal error. */
static void rand_seed(void) {
    uint8_t seed[32];
    int64_t got = 0;
    while (got < (int64_t)sizeof seed) {
        int64_t r = ergo_sys_getrandom(seed + got, sizeof seed - (size_t)got, 0u);
        if (r < 0) {
            rand_fatal("fatal error: runtime: no entropy\n");
        }
        got += r;
    }
    for (int i = 0; i < RAND_KEY_WORDS; i++) {
        rand_state.key[i] = rand_le32(seed + 4 * i);
    }
    rand_state.counter = 0u;
    rand_state.pos = RAND_BUF;
    rand_state.seeded = true;
}

/* rand_refill fills the buffer with RAND_BLOCKS blocks; the lock is held. */
static void rand_refill(void) {
    if (!rand_state.seeded) {
        rand_seed();
    }
    for (int i = 0; i < RAND_BLOCKS; i++) {
        rand_block(rand_state.key, rand_state.counter, rand_state.buf + RAND_BLOCK * i);
        rand_state.counter += 1u;
    }
    rand_state.pos = 0;
}

/* rand_u64 is the source's next 64 bits, little-endian in the keystream. */
static uint64_t rand_u64(void) {
    ergo_lock(&rand_lock);
    if (!rand_state.seeded || rand_state.pos >= RAND_BUF) {
        rand_refill();
    }
    uint64_t v = (uint64_t)rand_le32(rand_state.buf + rand_state.pos) |
                 ((uint64_t)rand_le32(rand_state.buf + rand_state.pos + 4) << 32);
    rand_state.pos += 8;
    ergo_unlock(&rand_lock);
    return v;
}

/* Go's (*rand.Rand).uint64n on a 64-bit platform: Lemire's
   multiply-and-reject, a mask for a power of two. */
static uint64_t rand_u64n(uint64_t n) {
    if ((n & (n - 1u)) == 0u) {
        return rand_u64() & (n - 1u);
    }
    __uint128_t m = (__uint128_t)rand_u64() * n;
    uint64_t hi = (uint64_t)(m >> 64);
    uint64_t lo = (uint64_t)m;
    if (lo < n) {
        uint64_t thresh = (uint64_t)(0u - n) % n;
        while (lo < thresh) {
            m = (__uint128_t)rand_u64() * n;
            hi = (uint64_t)(m >> 64);
            lo = (uint64_t)m;
        }
    }
    return hi;
}

/* A panic's report ends the program with status 2, as Go's panic does
   (ergo_assert_failed, ergo_std.c). */
static _Noreturn void rand_panic(const char *text) {
    int64_t n = 0;
    while (text[n] != '\0') {
        n++;
    }
    ergo_assert_failed((const uint8_t *)text, n);
}

/* A fatal error's report is written as it is, newline and all, and runs no
   exit action, as Go's and ergo_std.c's std_defect do. */
static _Noreturn void rand_fatal(const char *text) {
    int64_t n = 0;
    while (text[n] != '\0') {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)text, n);
    ergo_sys_exit(2);
}

/* Go's global rand.Uint64. */
uint64_t ergo_rand_host_uint64(void);

uint64_t ergo_rand_host_uint64(void) { return rand_u64(); }

/* Go's global rand.IntN: a draw in 0..n-1; an n of zero or less panics
   with Go's text. */
int64_t ergo_rand_host_intn(int64_t n);

int64_t ergo_rand_host_intn(int64_t n) {
    if (n <= 0) {
        rand_panic("invalid argument to IntN");
    }
    return (int64_t)rand_u64n((uint64_t)n);
}

/* Go's global rand.Float64: float64(Uint64()>>11) / (1 << 53), a draw in
   [0, 1). */
double ergo_rand_host_float64(void);

double ergo_rand_host_float64(void) {
    return (double)(rand_u64() >> 11) / 9007199254740992.0;
}

/* Go's crypto/rand.Read over n bytes, as RandSecureBytes returns them: the
   kernel's source, which never fails. An n under zero panics as make
   does. */
ErgoStr ergo_rand_secure_bytes(int64_t n);

ErgoStr ergo_rand_secure_bytes(int64_t n) {
    if (n < 0) {
        rand_panic("runtime error: makeslice: len out of range");
    }
    uint8_t *q = ergo_rc_alloc((uint64_t)(n == 0 ? 1 : n), RAND_BYTES, 0u);
    if (q == NULL) {
        rand_fatal("fatal error: runtime: out of memory\n");
    }
    int64_t got = 0;
    while (got < n) {
        int64_t r = ergo_sys_getrandom(q + got, (size_t)(n - got), 0u);
        if (r < 0) {
            rand_fatal("fatal error: runtime: no entropy\n");
        }
        got += r;
    }
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}
