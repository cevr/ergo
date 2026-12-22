/* The heap across workers (NB-5A r8): after ergo_sched_run returns, the
   live blocks are the blocks live before it, over many workers and seeds.
   Tasks of a scope on four workers allocate blocks and hand some to other
   tasks, which free them (remote frees, collected by their owners or never
   reused), and dup and drop reference-counted cells they share. A cell
   another task may touch is marked shared (ERGO_RC_FLAG_SHARED), the
   runtime's contract for a count more than one thread changes
   (compiler/nativeabi/actor.ergo, "Ownership at the boundary", which a
   task's captures need as a message does): its counts are atomic.

   make test-heap-free runs it freestanding; test-heap-tsan hosted under
   TSan (Linux: the hosted allocator's system layer is Linux's).
   --flags F N allocates the cells with flags F and runs N seeds, printing
   the seeds whose count is off. F 0 (not shared) breaks the contract: a
   release build loses count updates, a leak or a double free now and then
   (the lowering lane's 2026-11-30 finding: 3 in 4,000 runs); the checked
   build (ERGO_RC_CHECK, ergo_rc.c) traps on the first run naming the cell,
   which test-heap-check holds it to. */
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#if defined(__APPLE__)
#include <sys/mman.h>
#include <unistd.h>
#endif

#include "scope.h"

static int failures = 0;

#define CHECK(cond)                                                                                \
    do {                                                                                           \
        if (!(cond)) {                                                                             \
            fprintf(stderr, "heap_test: %s:%d: check failed: %s\n", __FILE__, __LINE__, #cond);   \
            failures++;                                                                            \
        }                                                                                          \
    } while (0)

enum { TASKS = 24u, CELLS = 6u, HANDS = 64u, ROUNDS = 40u };

static uint32_t cell_flags = ERGO_RC_FLAG_SHARED;
static _Atomic uint32_t drops;

static void cell_drop(void *p) {
    (void)p;
    atomic_fetch_add(&drops, 1u);
}

/* Blocks one task hands to another, which frees them. */
static ErgoLock hand_mu = ERGO_LOCK_INIT;
static void *hand[HANDS];
static uint32_t hand_n;

static void hand_put(void *p) {
    ergo_lock(&hand_mu);
    if (hand_n < HANDS) {
        hand[hand_n++] = p;
        p = NULL;
    }
    ergo_unlock(&hand_mu);
    ergo_free(p);
}

static void *hand_take(void) {
    ergo_lock(&hand_mu);
    void *p = hand_n > 0u ? hand[--hand_n] : NULL;
    ergo_unlock(&hand_mu);
    return p;
}

typedef struct Plan {
    uint64_t seed;
    void *cells[CELLS];
} Plan;

typedef struct TaskEnv {
    Plan *plan;
    uint32_t id;
} TaskEnv;

static uint64_t rng_next(uint64_t *s) {
    *s ^= *s << 13;
    *s ^= *s >> 7;
    *s ^= *s << 17;
    return *s;
}

static uint32_t worker_task(void *env, uint64_t *value, uint64_t *failure) {
    (void)failure;
    TaskEnv *e = (TaskEnv *)env;
    uint64_t r = e->plan->seed * 0x9E3779B97F4A7C15ull + e->id + 1u;
    void *held[CELLS];
    uint32_t nheld = 0;
    for (uint32_t k = 0; k < ROUNDS; k++) {
        uint64_t x = rng_next(&r);
        switch (x % 6u) {
        case 0: {
            /* Dup a shared cell, keep it a while. */
            if (nheld < CELLS) {
                held[nheld++] = ergo_rc_dup(e->plan->cells[(x >> 8) % CELLS]);
            }
            break;
        }
        case 1:
            if (nheld > 0u) {
                ergo_rc_drop(held[--nheld], cell_drop);
            }
            break;
        case 2: {
            size_t sz = ((x >> 24) & 7u) == 0u
                ? (20480u + (size_t)((x >> 16) % 65536u))
                : (16u + (size_t)((x >> 16) % 300u));
            uint8_t *blk = (uint8_t *)ergo_alloc(sz);
            if (blk != NULL) {
                blk[0] = (uint8_t)x;
                blk[sz - 1u] = (uint8_t)(x >> 8);
            }
            hand_put(blk);
            break;
        }
        case 3:
            ergo_free(hand_take());
            break;
        case 4: {
            /* Exercise concurrent large RC allocation, dirtying and reuse. */
            size_t sz = 24576u + (size_t)(((x >> 16) % 3u) * 16384u);
            uint8_t *blk = (uint8_t *)ergo_rc_alloc(sz, 9u, 0u);
            if (blk != NULL) {
                if (blk[0] != 0u || blk[4096] != 0u || blk[sz - 1u] != 0u) {
                    *failure = 1u;
                    ergo_rc_drop(blk, NULL);
                    return ERGO_FAILED;
                }
                blk[0] = 0x5Au;
                blk[4096] = 0xA5u;
                blk[sz - 1u] = 0x3Cu;
                ergo_rc_drop(blk, NULL);
            }
            break;
        }
        default:
            ergo_yield();
            break;
        }
    }
    while (nheld > 0u) {
        ergo_rc_drop(held[--nheld], cell_drop);
    }
    *value = 0u;
    return ERGO_OK;
}

static uint32_t seed_bad;

static void seed_main(void *arg) {
    Plan *p = (Plan *)arg;
    for (uint32_t i = 0; i < CELLS; i++) {
        p->cells[i] = ergo_rc_alloc(8u + 8u * i, 7u, cell_flags);
    }
    TaskEnv envs[TASKS];
    ErgoScope s;
    ergo_scope_open(&s, false);
    for (uint32_t t = 0; t < TASKS; t++) {
        envs[t] = (TaskEnv){p, t};
        (void)ergo_sched_go(&s, "heap", worker_task, &envs[t]);
    }
    uint64_t f = 0;
    if (ergo_scope_end(&s, ERGO_OK, &f) != ERGO_OK) {
        seed_bad++;
    }
    for (uint32_t i = 0; i < CELLS; i++) {
        ergo_rc_drop(p->cells[i], cell_drop);
    }
    for (void *b = hand_take(); b != NULL; b = hand_take()) {
        ergo_free(b);
    }
}

/* One seed: true when the live blocks after the run are those before it
   and each cell was dropped once. */
static bool run_seed(uint64_t seed, uint32_t workers) {
    ErgoAllocStats before = ergo_alloc_stats();
    atomic_store(&drops, 0u);
    seed_bad = 0;
    Plan p = {.seed = seed};
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = workers;
    if (ergo_sched_run(&c, seed_main, &p, NULL) != 0) {
        return false;
    }
    ErgoAllocStats after = ergo_alloc_stats();
    return after.live_blocks == before.live_blocks && atomic_load(&drops) == CELLS && seed_bad == 0u;
}

/* ---- Large-block zero-skip and bounded reuse cache laws ---- */

/* Must match ergo_alloc.c's stated large-block reuse cache bounds. */
#define HEAP_LARGE_CACHE_MAX_LEN ((size_t)2u << 20)
#define HEAP_LARGE_CACHE_MAX_BYTES ((size_t)16u << 20)

#if defined(__linux__)
#if defined(__x86_64__)
enum { HEAP_NR_MINCORE = 27 };
#elif defined(__aarch64__)
enum { HEAP_NR_MINCORE = 232 };
#else
#error "heap_test: unsupported Linux architecture for mincore"
#endif

static size_t residency_page_size(void) {
    return 4096u;
}

static size_t count_resident_pages(uintptr_t page_base, size_t pages, uint8_t *vec) {
    memset(vec, 0, pages);
    int64_t rc = ergo_sys_call6(HEAP_NR_MINCORE, (int64_t)page_base, (int64_t)(pages * 4096u), (int64_t)(uintptr_t)vec, 0, 0, 0);
    CHECK(rc == 0);
    size_t n = 0u;
    for (size_t i = 0u; i < pages; i++) {
        if ((vec[i] & 1u) != 0u) {
            n++;
        }
    }
    return n;
}
#elif defined(__APPLE__)
/* Darwin has no stable system-call numbers (and no ergo_sys_call6): probe
   page residency through libSystem's mincore(2) in host pages (16 KiB on
   Apple silicon, 4 KiB on x86_64). ergo_alloc.c's large-block path maps
   anonymous memory through ergo_sys_mmap (mmap MAP_PRIVATE|MAP_ANONYMOUS)
   at CHUNK_SIZE (64 KiB) alignment with 80/160/320 KiB lengths for the
   64/128/256 KiB test payloads, all exact multiples of the host page size. */
static size_t residency_page_size(void) {
    long ps = sysconf(_SC_PAGESIZE);
    CHECK(ps > 0);
    return ps > 0 ? (size_t)ps : 4096u;
}

static size_t count_resident_pages(uintptr_t page_base, size_t pages, uint8_t *vec) {
    size_t page_size = residency_page_size();
    memset(vec, 0, pages);
    int rc = mincore((const void *)page_base, pages * page_size, (char *)vec);
    CHECK(rc == 0);
    size_t n = 0u;
    for (size_t i = 0u; i < pages; i++) {
        if ((vec[i] & 1u) != 0u) {
            n++;
        }
    }
    return n;
}
#else
#error "heap_test: unsupported OS for mincore residency probe"
#endif

/* Law: a freshly mapped large RC block is not touched past its header page
   before the program writes it, yet reads back zero from the kernel. */
static void fresh_large_block_is_not_touched(void) {
    static const size_t sizes[] = { 64u * 1024u, 256u * 1024u };
    uint8_t vec[64];
    size_t page_size = residency_page_size();
    CHECK(page_size >= 4096u && (page_size & (page_size - 1u)) == 0u);
    for (size_t s = 0u; s < sizeof(sizes) / sizeof(sizes[0]); s++) {
        size_t payload_size = sizes[s];
        size_t payload_pages = payload_size / page_size;
        CHECK(payload_pages > 0u && payload_pages <= sizeof(vec) && (payload_size % page_size) == 0u);
        if (payload_pages == 0u || payload_pages > sizeof(vec)) {
            continue;
        }
        ergo_alloc_give_back();
        uint8_t *p = (uint8_t *)ergo_rc_alloc(payload_size, 13u, 0u);
        CHECK(p != NULL);
        if (p == NULL) {
            continue;
        }
        uintptr_t page0 = (uintptr_t)p & ~(uintptr_t)(page_size - 1u);
        /* Pages 1..payload_pages are pure payload past the header page:
           none may be resident before the program touches them. */
        size_t before = count_resident_pages(page0 + page_size, payload_pages, vec);
        CHECK(before == 0u);
        /* Touch only the last byte: it reads zero, and after writing it only
           the last page becomes resident; every middle page stays untouched. */
        CHECK(p[payload_size - 1u] == 0u);
        p[payload_size - 1u] = 0xA5u;
        size_t after = count_resident_pages(page0 + page_size, payload_pages, vec);
        CHECK((vec[payload_pages - 1u] & 1u) != 0u);
        CHECK(after == 1u);
        ergo_rc_drop(p, NULL);
    }
    ergo_alloc_give_back();
}

/* Law: a freed large block is reused by the next allocation of its class with
   no new mapping; when reused through ergo_rc_alloc it is NOT treated as fresh
   and its full payload is zeroed before returning to the program. */
static void freed_large_block_is_reused_and_zeroed(void) {
    ergo_alloc_give_back();
    ErgoAllocStats s0 = ergo_alloc_stats();

    /* Raw ergo_alloc / ergo_free reuse within a size class. */
    uint8_t *a = (uint8_t *)ergo_alloc(65536u);
    CHECK(a != NULL);
    uint64_t mapped_once = ergo_alloc_stats().mapped_bytes;
    CHECK(mapped_once > s0.mapped_bytes);
    a[0] = 0x5Au;
    a[4096] = 0xA5u;
    a[65535] = 0x3Cu;
    ergo_free(a);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped_once);

    uint8_t *b = (uint8_t *)ergo_alloc(65536u);
    CHECK(b == a);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped_once);
    ergo_free(b);

    /* Another request in the same quarter-power-of-two class (80 KiB) reuses it too. */
    uint8_t *c = (uint8_t *)ergo_alloc(70000u);
    CHECK(c == a);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped_once);
    ergo_free(c);

    /* A class the cache has never seen is empty (must map fresh, not reuse 80 KiB). */
    uint64_t mapped_before_new_cls = ergo_alloc_stats().mapped_bytes;
    uint8_t *d = (uint8_t *)ergo_alloc(196608u);
    CHECK(d != NULL && d != a);
    CHECK(ergo_alloc_stats().mapped_bytes > mapped_before_new_cls);
    ergo_free(d);

    /* Reused large RC block: dirty every byte, drop into cache, reallocate
       in the same class, verify exact reuse AND full zeroing. */
    ergo_alloc_give_back();
    size_t sz = 128u * 1024u;
    size_t page_size = residency_page_size();
    size_t payload_pages = sz / page_size;
    uint8_t vec[32];
    CHECK(page_size >= 4096u && (page_size & (page_size - 1u)) == 0u);
    CHECK(payload_pages > 0u && payload_pages <= sizeof(vec) && (sz % page_size) == 0u);
    uint8_t *r1 = (uint8_t *)ergo_rc_alloc(sz, 17u, 0u);
    CHECK(r1 != NULL);
    if (r1 != NULL && payload_pages > 0u && payload_pages <= sizeof(vec)) {
        uintptr_t page0 = (uintptr_t)r1 & ~(uintptr_t)(page_size - 1u);
        CHECK(count_resident_pages(page0 + page_size, payload_pages, vec) == 0u);
    }
    memset(r1, 0xCC, sz);
    ergo_rc_drop(r1, NULL);

    uint64_t mapped_cached = ergo_alloc_stats().mapped_bytes;
    uint8_t *r2 = (uint8_t *)ergo_rc_alloc(sz, 19u, 0u);
    CHECK(r2 == r1);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped_cached);
    CHECK(ergo_rc_payload_size(r2) == sz);
    CHECK(ergo_rc_type_tag(r2) == 19u);
    CHECK(ergo_rc_count(r2) == 1u);
    size_t nonzero = 0u;
    for (size_t i = 0u; i < sz; i++) {
        if (r2[i] != 0u) {
            nonzero++;
        }
    }
    CHECK(nonzero == 0u);
    ergo_rc_drop(r2, NULL);
    ergo_alloc_give_back();
    CHECK(ergo_alloc_stats().live_blocks == s0.live_blocks);
    CHECK(ergo_alloc_stats().mapped_bytes == s0.mapped_bytes);
}

/* Law: the large-block reuse cache is bounded by HEAP_LARGE_CACHE_MAX_BYTES,
   evicting excess cached blocks back to the kernel; oversized blocks above
   HEAP_LARGE_CACHE_MAX_LEN are unmapped immediately on free; and
   ergo_alloc_give_back returns every retained large block to the kernel. */
static void large_block_cache_is_bounded_and_returns_excess(void) {
    ergo_alloc_give_back();
    ErgoAllocStats base = ergo_alloc_stats();

    /* Allocate ten 2 MiB-class blocks (20 MiB > 16 MiB cache bound), then
       free them all: retained mappings stay <= 16 MiB and > 0. */
    enum { K = 10 };
    void *blks[K];
    for (int i = 0; i < K; i++) {
        blks[i] = ergo_alloc((size_t)1800u * 1024u);
        CHECK(blks[i] != NULL);
        if (blks[i] != NULL) {
            ((uint8_t *)blks[i])[0] = (uint8_t)(i + 1);
        }
    }
    CHECK(ergo_alloc_stats().mapped_bytes >= base.mapped_bytes + (uint64_t)K * HEAP_LARGE_CACHE_MAX_LEN);
    for (int i = 0; i < K; i++) {
        ergo_free(blks[i]);
    }
    uint64_t retained = ergo_alloc_stats().mapped_bytes - base.mapped_bytes;
    CHECK(retained > 0u);
    CHECK(retained <= HEAP_LARGE_CACHE_MAX_BYTES);
    CHECK(ergo_alloc_reading() >= (int64_t)retained);

    /* Give-back drains every cached large block back to the kernel. */
    ergo_alloc_give_back();
    CHECK(ergo_alloc_stats().mapped_bytes == base.mapped_bytes);
    CHECK(ergo_alloc_reading() == 0);

    /* Oversized blocks (> HEAP_LARGE_CACHE_MAX_LEN): both just past the
       per-block cap and a 16 MiB block unmap immediately back to the kernel. */
    static const size_t over_sizes[] = {
        HEAP_LARGE_CACHE_MAX_LEN + 65536u,
        (size_t)16u << 20
    };
    for (size_t i = 0u; i < sizeof(over_sizes) / sizeof(over_sizes[0]); i++) {
        void *huge = ergo_alloc(over_sizes[i]);
        CHECK(huge != NULL);
        CHECK(ergo_alloc_stats().mapped_bytes > base.mapped_bytes);
        ergo_free(huge);
        CHECK(ergo_alloc_stats().mapped_bytes == base.mapped_bytes);
    }
    CHECK(ergo_alloc_stats().live_blocks == base.live_blocks);
}

/* Two-thread reuse law (runs under test-heap-tsan, test-heap-check and
   test-heap-free): thread A allocates and dirties a large RC block, hands it
   to thread B which drops it into the reuse cache, then thread A allocates
   the same class and verifies zeroing and reuse with a TSan-clean lock edge. */
typedef struct TwoThreadReuse {
    _Atomic(void *) handoff;
    _Atomic uint32_t freed;
    size_t sz;
} TwoThreadReuse;

static void two_thread_free_fn(void *arg) {
    TwoThreadReuse *st = (TwoThreadReuse *)arg;
    void *p = NULL;
    while ((p = atomic_load_explicit(&st->handoff, memory_order_acquire)) == NULL) {
        ergo_os_yield();
    }
    ergo_rc_drop(p, NULL);
    atomic_store_explicit(&st->freed, 1u, memory_order_release);
}

static void two_thread_large_block_reuse_and_zeroing(void) {
    ergo_alloc_give_back();
    ErgoAllocStats s0 = ergo_alloc_stats();
    TwoThreadReuse st;
    atomic_init(&st.handoff, NULL);
    atomic_init(&st.freed, 0u);
    st.sz = 128u * 1024u;

    ErgoThread t;
    CHECK(ergo_thread_start(&t, two_thread_free_fn, &st) == 0);
    uint8_t *p1 = (uint8_t *)ergo_rc_alloc(st.sz, 23u, ERGO_RC_FLAG_SHARED);
    CHECK(p1 != NULL);
    memset(p1, 0xEE, st.sz);
    uint64_t mapped_after_alloc = ergo_alloc_stats().mapped_bytes;
    atomic_store_explicit(&st.handoff, p1, memory_order_release);
    while (atomic_load_explicit(&st.freed, memory_order_acquire) == 0u) {
        ergo_os_yield();
    }
    ergo_thread_join(&t);

    /* Thread B freed p1 into the cache: thread A now reuses it and observes
       every byte zeroed, with no new kernel mapping. */
    uint8_t *p2 = (uint8_t *)ergo_rc_alloc(st.sz, 25u, 0u);
    CHECK(p2 == p1);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped_after_alloc);
    size_t nonzero = 0u;
    for (size_t i = 0u; i < st.sz; i++) {
        if (p2[i] != 0u) {
            nonzero++;
        }
    }
    CHECK(nonzero == 0u);
    ergo_rc_drop(p2, NULL);
    ergo_alloc_give_back();
    CHECK(ergo_alloc_stats().live_blocks == s0.live_blocks);
    CHECK(ergo_alloc_stats().mapped_bytes == s0.mapped_bytes);
}

int main(int argc, char **argv) {
    if (argc == 4 && strcmp(argv[1], "--flags") == 0) {
        cell_flags = (uint32_t)strtoul(argv[2], NULL, 0);
        uint32_t n = (uint32_t)strtoul(argv[3], NULL, 10);
        uint32_t off = 0;
        for (uint64_t seed = 1; seed <= n; seed++) {
            if (!run_seed(seed, 4u)) {
                off++;
            }
        }
        printf("heap_test: flags %u: %u of %u seeds left the count off\n", cell_flags, off, n);
        return 0;
    }
    fresh_large_block_is_not_touched();
    freed_large_block_is_reused_and_zeroed();
    large_block_cache_is_bounded_and_returns_excess();
    two_thread_large_block_reuse_and_zeroing();
    for (uint64_t seed = 1; seed <= 200u; seed++) {
        CHECK(run_seed(seed, 1u + (uint32_t)(seed % 4u)));
    }
    ergo_alloc_give_back();
    if (failures != 0) {
        return 1;
    }
    printf("heap_test: fresh large blocks untouched, freed large blocks reused/zeroed/bounded, and 200 seeds on 1 to 4 workers clean\n");
    return 0;
}
