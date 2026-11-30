/* The allocator's cost per call (NB-5A r7): `alloc_bench MODE SIZE N`
   runs N rounds and prints nothing; `perf stat -e instructions:u` of two
   run lengths gives the instructions of one round by their difference
   (the Makefile's bench-alloc). MODE:
     pair   one ergo_alloc then its ergo_free (the fast paths);
     batch  64 allocations, then their 64 frees (carving and free lists),
            one round is 64 pairs;
     remote two workers: one allocates, the other frees what it was handed
            (the contended path: every free is another thread's), one round
            is one pair.
   Freestanding: it links with the runtime and no libc. */
#include "ergo_rt.h"
#include "ergo_os.h"

static uint64_t parse(const char *s) {
    uint64_t v = 0;
    while (*s >= '0' && *s <= '9') {
        v = v * 10u + (uint64_t)(*s - '0');
        s++;
    }
    return v;
}

static bool same(const char *a, const char *b) {
    while (*a != '\0' && *a == *b) {
        a++;
        b++;
    }
    return *a == *b;
}

static void *volatile sink;

enum { BATCH = 1024 };

/* The hand-over: turn is 1 while the freer owns the batch; each side
   sleeps on the futex, so waiting costs no user instructions. */
typedef struct Hand {
    void *slot[BATCH];
    _Atomic uint32_t turn;
    uint32_t done;
    size_t size;
    uint64_t n;
} Hand;

static Hand hand;

static void wait_turn(uint32_t want) {
    uint32_t v;
    while ((v = atomic_load_explicit(&hand.turn, memory_order_acquire)) != want) {
        (void)ergo_sys_futex_wait(&hand.turn, v);
    }
}

static void give_turn(uint32_t to) {
    atomic_store_explicit(&hand.turn, to, memory_order_release);
    (void)ergo_sys_futex_wake(&hand.turn, 1u);
}

static void freer(void *arg) {
    (void)arg;
    for (;;) {
        wait_turn(1u);
        if (hand.done != 0u) {
            return;
        }
        for (int k = 0; k < BATCH; k++) {
            ergo_free(hand.slot[k]);
        }
        give_turn(0u);
    }
}

static void pairs(void *arg) {
    Hand *h = (Hand *)arg;
    for (uint64_t i = 0; i < h->n; i++) {
        void *p = ergo_alloc(h->size);
        sink = p;
        ergo_free(p);
    }
}

int main(int argc, char **argv) {
    if (argc != 4) {
        return 2;
    }
    size_t size = (size_t)parse(argv[2]);
    uint64_t n = parse(argv[3]);
    if (same(argv[1], "pair")) {
        for (uint64_t i = 0; i < n; i++) {
            void *p = ergo_alloc(size);
            sink = p;
            ergo_free(p);
        }
    } else if (same(argv[1], "batch")) {
        void *b[64];
        for (uint64_t i = 0; i < n; i++) {
            for (int k = 0; k < 64; k++) {
                b[k] = ergo_alloc(size);
            }
            sink = b[63];
            for (int k = 0; k < 64; k++) {
                ergo_free(b[k]);
            }
        }
    } else if (same(argv[1], "remote")) {
        /* One round is a batch of 1024: allocated here, freed by the
           other thread, taken back by the next batch's collect. */
        ErgoThread t;
        if (ergo_thread_start(&t, freer, NULL) != 0) {
            return 3;
        }
        for (uint64_t i = 0; i < n; i++) {
            for (int k = 0; k < BATCH; k++) {
                hand.slot[k] = ergo_alloc(size);
            }
            give_turn(1u);
            wait_turn(0u);
        }
        hand.done = 1u;
        give_turn(1u);
        ergo_thread_join(&t);
    } else if (same(argv[1], "parallel")) {
        /* Four threads, each n pairs on its own heap. */
        Hand h[4];
        ErgoThread t[4];
        for (int k = 0; k < 4; k++) {
            h[k].size = size;
            h[k].n = n;
            if (ergo_thread_start(&t[k], pairs, &h[k]) != 0) {
                return 3;
            }
        }
        for (int k = 0; k < 4; k++) {
            ergo_thread_join(&t[k]);
        }
    } else {
        return 2;
    }
    return 0;
}
