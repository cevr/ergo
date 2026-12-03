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
        switch (x % 5u) {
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
        case 2:
            hand_put(ergo_alloc(16u + (size_t)((x >> 16) % 300u)));
            break;
        case 3:
            ergo_free(hand_take());
            break;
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
    for (uint64_t seed = 1; seed <= 200u; seed++) {
        CHECK(run_seed(seed, 1u + (uint32_t)(seed % 4u)));
    }
    if (failures != 0) {
        return 1;
    }
    printf("heap_test: 200 seeds on 1 to 4 workers: the live blocks after each run are those before it\n");
    return 0;
}
