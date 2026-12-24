#define _GNU_SOURCE
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#if !defined(ERGO_FREESTANDING)
#include <sys/resource.h>
#include <sys/wait.h>
#endif
#include <unistd.h>

#include "fiber.h"

/* The scheduler's own tests (make -C compiler/nativert test-sched, and its
   ASan and TSan builds): seeded fiber programs against the runtime API.
   Each run's memory bound is the kernel's (the Makefile's cgroup scope).
   With --bench spawn|pingpong N it runs one workload for an instruction
   count (docs/receipts/nb-5a-sched.md); with --density N it prints the
   committed bytes of N parked fibers. */

static int failures = 0;

#define CHECK(cond)                                                                    \
    do {                                                                               \
        if (!(cond)) {                                                                 \
            fprintf(stderr, "sched_test: %s:%d: check failed: %s\n", __FILE__, __LINE__, #cond); \
            failures++;                                                                \
        }                                                                              \
    } while (0)

static uint64_t seed_next(uint64_t *s) {
    uint64_t x = *s;
    x ^= x << 13;
    x ^= x >> 7;
    x ^= x << 17;
    *s = x;
    return x;
}

static ErgoSchedConfig config(uint32_t workers) {
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = workers;
    return c;
}

/* ---- spawn N, join all ---- */

typedef struct SpawnArgs {
    uint32_t n;
    _Atomic uint64_t sum;
} SpawnArgs;

static SpawnArgs *spawn_args;

static void add_one(void *arg) {
    atomic_fetch_add_explicit(&spawn_args->sum, (uint64_t)(uintptr_t)arg, memory_order_relaxed);
}

static void spawn_n_main(void *arg) {
    SpawnArgs *a = (SpawnArgs *)arg;
    ErgoFiber **fs = (ErgoFiber **)malloc(a->n * sizeof(ErgoFiber *));
    for (uint32_t i = 0; i < a->n; i++) {
        fs[i] = ergo_spawn(add_one, (void *)(uintptr_t)(i + 1u));
    }
    for (uint32_t i = 0; i < a->n; i++) {
        ErgoFiberResult r = ergo_join(fs[i]);
        CHECK(r.status == ERGO_FIBER_DONE);
    }
    free(fs);
}

static void test_spawn_n(uint32_t workers, uint32_t n) {
    SpawnArgs a = { n, 0u };
    spawn_args = &a;
    ErgoSchedConfig c = config(workers);
    ErgoSchedStats st;
    CHECK(ergo_sched_run(&c, spawn_n_main, &a, &st) == 0);
    CHECK(atomic_load(&a.sum) == (uint64_t)n * (n + 1u) / 2u);
    CHECK(st.spawns == n);
    CHECK(st.workers == workers);
    CHECK(st.stack_regions <= 64u);
}

/* ---- ping-pong: two fibers hand a turn back and forth by park and wake ---- */

typedef struct Pong {
    _Atomic(ErgoFiber *) peer[2];
    _Atomic uint32_t turn;
    uint64_t hops;
    _Atomic uint64_t done;
} Pong;

static Pong *pong;

static void pong_side(void *arg) {
    uint32_t me = (uint32_t)(uintptr_t)arg;
    atomic_store(&pong->peer[me], ergo_fiber_self());
    while (atomic_load(&pong->peer[1u - me]) == NULL) {
        ergo_yield();
    }
    ErgoFiber *other = atomic_load(&pong->peer[1u - me]);
    for (uint64_t i = 0; i < pong->hops; i++) {
        while (atomic_load_explicit(&pong->turn, memory_order_acquire) != me) {
            ergo_park();
        }
        atomic_fetch_add_explicit(&pong->done, 1u, memory_order_relaxed);
        atomic_store_explicit(&pong->turn, 1u - me, memory_order_release);
        ergo_wake(other);
    }
}

static void pong_main(void *arg) {
    (void)arg;
    ErgoFiber *a = ergo_spawn(pong_side, (void *)(uintptr_t)0u);
    ErgoFiber *b = ergo_spawn(pong_side, (void *)(uintptr_t)1u);
    ergo_join(a);
    ergo_join(b);
}

static void run_pingpong(uint32_t workers, uint64_t hops) {
    Pong p;
    memset(&p, 0, sizeof p);
    p.hops = hops;
    pong = &p;
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, pong_main, NULL, NULL) == 0);
    CHECK(atomic_load(&p.done) == 2u * hops);
}

/* ---- a seeded fan-out tree: each node spawns 0..3 children and joins ---- */

typedef struct Node {
    uint64_t seed;
    uint32_t depth;
    uint64_t leaves;
} Node;

static uint64_t tree_leaves_ref(uint64_t seed, uint32_t depth) {
    if (depth == 0u) {
        return 1u;
    }
    uint64_t s = seed;
    uint32_t kids = (uint32_t)(seed_next(&s) % 4u);
    if (kids == 0u) {
        return 1u;
    }
    uint64_t sum = 0u;
    for (uint32_t i = 0; i < kids; i++) {
        sum += tree_leaves_ref(seed_next(&s), depth - 1u);
    }
    return sum;
}

static void tree_node(void *arg) {
    Node *n = (Node *)arg;
    if (n->depth == 0u) {
        n->leaves = 1u;
        return;
    }
    uint64_t s = n->seed;
    uint32_t kids = (uint32_t)(seed_next(&s) % 4u);
    if (kids == 0u) {
        n->leaves = 1u;
        return;
    }
    Node child[3];
    ErgoFiber *f[3];
    for (uint32_t i = 0; i < kids; i++) {
        child[i].seed = seed_next(&s);
        child[i].depth = n->depth - 1u;
        child[i].leaves = 0u;
        f[i] = ergo_spawn(tree_node, &child[i]);
    }
    n->leaves = 0u;
    for (uint32_t i = 0; i < kids; i++) {
        ergo_join(f[i]);
        n->leaves += child[i].leaves;
    }
}

static void test_tree(uint32_t workers, uint64_t seed, uint32_t depth) {
    Node root = { seed, depth, 0u };
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, tree_node, &root, NULL) == 0);
    if (root.leaves != tree_leaves_ref(seed, depth)) {
        fprintf(stderr, "sched_test: tree seed %llu depth %u: %llu leaves, want %llu (replay: sched_test --tree %llu)\n",
                (unsigned long long)seed, depth, (unsigned long long)root.leaves,
                (unsigned long long)tree_leaves_ref(seed, depth), (unsigned long long)seed);
        failures++;
    }
}

/* ---- reduction counting ---- */

typedef struct Steps {
    uint64_t iterations;
    uint64_t used;
} Steps;

static void spin_forever(void *arg) {
    Steps *s = (Steps *)arg;
    for (;;) {
        ergo_step();
        s->iterations++;
    }
}

static void spin_n(void *arg) {
    Steps *s = (Steps *)arg;
    for (uint64_t i = 0; i < s->iterations; i++) {
        ergo_step();
    }
    s->used = ergo_fiber_steps_used();
}

static uint64_t limits[] = { 1u, 2u, 1999u, 2000u, 2001u, 4000u, 12345u };

static void steps_main(void *arg) {
    (void)arg;
    for (size_t i = 0; i < sizeof limits / sizeof limits[0]; i++) {
        Steps s = { 0u, 0u };
        ErgoFiberResult r = ergo_join(ergo_spawn_limited(spin_forever, &s, limits[i]));
        CHECK(r.status == ERGO_FIBER_OVER_STEPS);
        CHECK(r.limit == limits[i]);
        CHECK(s.iterations == limits[i]);
    }
    /* Under its limit a fiber ends normally and counts exactly. */
    Steps ok = { 4000u, 0u };
    ErgoFiberResult r = ergo_join(ergo_spawn_limited(spin_n, &ok, 4000u));
    CHECK(r.status == ERGO_FIBER_DONE);
    CHECK(ok.used == 4000u);
    Steps free_run = { 10007u, 0u };
    ergo_join(ergo_spawn(spin_n, &free_run));
    CHECK(free_run.used == 10007u);
}

static void test_steps(void) {
    ErgoSchedConfig c = config(2u);
    ErgoSchedStats st;
    CHECK(ergo_sched_run(&c, steps_main, NULL, &st) == 0);
    /* 10007 reductions at a quantum of 2000 yield 5 times. */
    CHECK(st.yields >= 5u);
}

/* One worker: a fiber that spins until a peer sets a flag finishes only
   because its quantum runs out. */
static _Atomic uint32_t flag;

static void set_flag(void *arg);

static void spin_until_flag(void *arg) {
    *(ErgoFiber **)arg = ergo_spawn(set_flag, NULL);
    while (atomic_load(&flag) == 0u) {
        ergo_step();
    }
}

static void set_flag(void *arg) {
    (void)arg;
    atomic_store(&flag, 1u);
}

static void quantum_main(void *arg) {
    (void)arg;
    ErgoFiber *b = NULL;
    ergo_join(ergo_spawn(spin_until_flag, &b));
    ergo_join(b);
}

static void test_quantum_yield(void) {
    atomic_store(&flag, 0u);
    ErgoSchedConfig c = config(1u);
    ErgoSchedStats st;
    CHECK(ergo_sched_run(&c, quantum_main, NULL, &st) == 0);
    CHECK(st.yields >= 1u);
}

#if defined(__x86_64__)
/* The lowered pair calls ergo_steps_trap with live values in every
   caller-saved register; they survive the yields it makes. */
static void trap_keeps_registers(void *arg) {
    uint64_t *bad = (uint64_t *)arg;
    for (int i = 0; i < 5000; i++) {
        uint64_t a = 0x1111u + (uint64_t)i, c = 0x2222u, d = 0x3333u, si = 0x4444u, di = 0x5555u;
        uint64_t r8v = 0x6666u, r9v = 0x7777u, r10v = 0x8888u, r11v = 0x9999u;
        double x0 = 1.5, x7 = 7.25;
        __asm__ volatile(
            "movq %[r8i], %%r8\n\t"
            "movq %[r9i], %%r9\n\t"
            "movq %[r10i], %%r10\n\t"
            "movq %[r11i], %%r11\n\t"
            "subq $1, " ERGO_STEPS_OPERAND "\n\t"
            "jns 1f\n\t"
            "leaq -128(%%rsp), %%rsp\n\t"
            "call ergo_steps_trap\n\t"
            "leaq 128(%%rsp), %%rsp\n"
            "1:\n\t"
            "movq %%r8, %[r8i]\n\t"
            "movq %%r9, %[r9i]\n\t"
            "movq %%r10, %[r10i]\n\t"
            "movq %%r11, %[r11i]\n\t"
            : "+a"(a), "+c"(c), "+d"(d), "+S"(si), "+D"(di), [r8i] "+m"(r8v), [r9i] "+m"(r9v),
              [r10i] "+m"(r10v), [r11i] "+m"(r11v), "+x"(x0), "+x"(x7)
            :
            : "r8", "r9", "r10", "r11", "memory", "cc");
        if (a != 0x1111u + (uint64_t)i || c != 0x2222u || d != 0x3333u || si != 0x4444u || di != 0x5555u ||
            r8v != 0x6666u || r9v != 0x7777u || r10v != 0x8888u || r11v != 0x9999u || x0 != 1.5 || x7 != 7.25) {
            (*bad)++;
        }
    }
}

static void trap_main(void *arg) {
    ErgoFiber *a = ergo_spawn(trap_keeps_registers, arg);
    ErgoFiber *b = ergo_spawn(trap_keeps_registers, arg);
    ergo_join(a);
    ergo_join(b);
}

static void test_trap_registers(void) {
    uint64_t bad = 0u;
    ErgoSchedConfig c = config(1u);
    c.quantum = 7u;
    ErgoSchedStats st;
    CHECK(ergo_sched_run(&c, trap_main, &bad, &st) == 0);
    CHECK(bad == 0u);
    CHECK(st.yields >= 1000u);
}
#endif

/* ---- stack overflow ends that fiber only ---- */

static uint64_t deep(uint64_t n) {
    volatile char frame[256];
    frame[0] = (char)n;
    if ((uintptr_t)__builtin_frame_address(0) - sizeof frame < ergo_sched_tls.stack_limit) {
        ergo_stack_trap();
    }
    if (n > (1u << 30)) {
        return n;
    }
    return deep(n + 1u) + (uint64_t)frame[0];
}

static void recurse(void *arg) {
    (void)arg;
    deep(0u);
}

static void peer(void *arg) {
    atomic_fetch_add((_Atomic uint64_t *)arg, 1u);
}

static void overflow_main(void *arg) {
    ErgoFiber *bad = ergo_spawn(recurse, NULL);
    ErgoFiber *ok[16];
    for (int i = 0; i < 16; i++) {
        ok[i] = ergo_spawn(peer, arg);
    }
    CHECK(ergo_join(bad).status == ERGO_FIBER_STACK_OVERFLOW);
    for (int i = 0; i < 16; i++) {
        CHECK(ergo_join(ok[i]).status == ERGO_FIBER_DONE);
    }
}

static void test_stack_overflow(void) {
    _Atomic uint64_t peers = 0u;
    ErgoSchedConfig c = config(2u);
    CHECK(ergo_sched_run(&c, overflow_main, (void *)&peers, NULL) == 0);
    CHECK(atomic_load(&peers) == 16u);
}

/* ---- the run gives the calling thread its words back ---- */

static void outer_main(void *arg) {
    ErgoFiber *f = ergo_fiber_self();
    CHECK(ERGO_SCHED_TLS_PTR()->stack_limit == (uintptr_t)f->slot + ERGO_STACK_RED_ZONE);
    CHECK(ergo_join(ergo_spawn(peer, arg)).status == ERGO_FIBER_DONE);
}

/* Worker 0 is the caller's thread: after ergo_sched_run its %fs:8
   steps_remaining and %fs:16 stack_limit are what they were before, so
   code that runs the scheduler keeps its own stack limit. */
static void test_outer_words(uint32_t workers) {
    _Atomic uint64_t peers = 0u;
    ErgoSchedTLS *t = ERGO_SCHED_TLS_PTR();
    ErgoSchedTLS before = *t;
    t->steps_remaining = 12345;
    t->stack_limit = (uintptr_t)0x1000u;
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, outer_main, (void *)&peers, NULL) == 0);
    t = ERGO_SCHED_TLS_PTR();
    CHECK(t->steps_remaining == 12345);
    CHECK(t->stack_limit == (uintptr_t)0x1000u);
    CHECK(t->fiber == NULL);
    CHECK(atomic_load(&peers) == 1u);
    *t = before;
}

/* ---- the root fiber on the caller's region (nb2's Main: ergo_main_on_fiber) ---- */

enum { ROOT_REGION = 8u << 20, ROOT_MARGIN = 64u << 10 };

typedef struct RootRun {
    uint8_t *low;
    uint32_t root_status;
    uint32_t exits;
} RootRun;

static void root_event(void *ctx, const ErgoSchedEvent *ev) {
    RootRun *r = (RootRun *)ctx;
    if (ev->kind == ERGO_EV_EXIT && ev->fiber == 1u) {
        r->root_status = ev->status;
        r->exits++;
    }
}

static uint64_t bounded(uint64_t n) {
    volatile char frame[1024];
    frame[0] = (char)n;
    if ((uintptr_t)__builtin_frame_address(0) - sizeof frame < ergo_sched_tls.stack_limit) {
        ergo_stack_trap();
    }
    return n == 0u ? 0u : bounded(n - 1u) + 1u + (uint64_t)(frame[0] != (char)n);
}

static void margin_peer(void *arg) {
    (void)arg;
    ErgoFiber *f = ergo_fiber_self();
    CHECK(ERGO_SCHED_TLS_PTR()->stack_limit == (uintptr_t)f->slot + ROOT_MARGIN);
}

/* The root runs on the region (its record at the top, its limit the
   margin above the low end) and recurses past a pooled slot's 256 KiB; a
   task's limit is the same margin above its slot's low end. */
static void region_main(void *arg) {
    RootRun *r = (RootRun *)arg;
    ErgoFiber *f = ergo_fiber_self();
    /* The frame's address, not a local's: under ASan a local whose
       address is taken may live on a fake stack outside the region. */
    uint8_t *here = (uint8_t *)__builtin_frame_address(0);
    CHECK(f->slot == r->low);
    CHECK(here > r->low && here < r->low + ROOT_REGION);
    CHECK(ERGO_SCHED_TLS_PTR()->stack_limit == (uintptr_t)r->low + ROOT_MARGIN);
    CHECK(bounded(2048u) == 2048u);
    CHECK(ergo_join(ergo_spawn(margin_peer, NULL)).status == ERGO_FIBER_DONE);
}

static void pooled_main(void *arg) {
    (void)arg;
    ErgoFiber *f = ergo_fiber_self();
    CHECK(ERGO_SCHED_TLS_PTR()->stack_limit == (uintptr_t)f->slot + ROOT_MARGIN);
    deep(0u);
}

/* A root on the caller's region runs to its end and the region never goes
   to the pool; with no region (nb2 under a small RLIMIT_AS) the root takes
   a pooled slot and its overflow ends it as a task's does. The runtime's
   own blocks (ergo_os_live_blocks) are back where they started. */
static void test_root_stack(void) {
    int64_t before = ergo_os_live_blocks();
    uint8_t *low = (uint8_t *)mmap(NULL, ROOT_REGION, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0);
    CHECK(low != (uint8_t *)MAP_FAILED);
    RootRun r = { low, 99u, 0u };
    ErgoSchedConfig c = config(1u);
    c.deterministic = true;
    c.hooks.event = root_event;
    c.hooks.ctx = &r;
    c.root_stack = low;
    c.root_stack_size = ROOT_REGION;
    c.stack_margin = ROOT_MARGIN;
    ErgoSchedStats st;
    CHECK(ergo_sched_run(&c, region_main, &r, &st) == 0);
    CHECK(r.exits == 1u && r.root_status == ERGO_FIBER_DONE);
    CHECK(st.stack_slots <= 16u);
    munmap(low, ROOT_REGION);
    RootRun p = { NULL, 99u, 0u };
    ErgoSchedConfig pc = config(1u);
    pc.deterministic = true;
    pc.hooks.event = root_event;
    pc.hooks.ctx = &p;
    pc.stack_margin = ROOT_MARGIN;
    CHECK(ergo_sched_run(&pc, pooled_main, &p, NULL) == 0);
    CHECK(p.exits == 1u && p.root_status == ERGO_FIBER_STACK_OVERFLOW);
    CHECK(ergo_os_live_blocks() == before);
}

/* ---- a wake from a thread that is no worker (the inject queue) ---- */

static _Atomic(ErgoFiber *) parked_fiber;
static _Atomic uint32_t outside_woke;
static _Atomic uint32_t outside_done;

static void *outside_waker(void *arg) {
    (void)arg;
    ErgoFiber *f;
    while ((f = atomic_load(&parked_fiber)) == NULL) {
        sched_yield();
    }
    atomic_store(&outside_woke, 1u);
    ergo_wake(f);
    atomic_store(&outside_done, 1u);
    return NULL;
}

static void wait_outside(void *arg) {
    (void)arg;
    atomic_store(&parked_fiber, ergo_fiber_self());
    while (atomic_load(&outside_woke) == 0u) {
        ergo_park();
    }
    /* A foreign waker's ergo_wake must have returned before the scheduler
       ends: it still writes the worker's eventfd (TSan saw the teardown
       close it under the wake). */
    while (atomic_load(&outside_done) == 0u) {
        ergo_yield();
    }
}

/* ---- idle timers (ergo_timer_arm_idle): a virtual clock's settle fires
   only at quiescence, never while a fiber of the run could go on ---- */

enum { IDLE_FIBERS = 8, IDLE_YIELDS = 2000 };

static _Atomic uint32_t idle_done;
static _Atomic uint32_t idle_seen[2];
static _Atomic uint32_t idle_fired;
static ErgoFiber *_Atomic idle_root;
static ErgoIoOp idle_ops[2];

static void idle_yielder(void *arg) {
    (void)arg;
    for (int i = 0; i < IDLE_YIELDS; i++) {
        ergo_yield();
    }
    atomic_fetch_add(&idle_done, 1u);
}

/* Records how many yielders had ended when it fired, in arming order, and
   wakes the root after the second. */
static void idle_fire(ErgoIoOp *op, bool fired) {
    if (!fired) {
        return;
    }
    uint32_t k = atomic_fetch_add(&idle_fired, 1u);
    if (k < 2u) {
        atomic_store(&idle_seen[k], (uint32_t)(op - idle_ops) * 100u + atomic_load(&idle_done));
    }
    if (k == 1u) {
        ergo_wake(atomic_load(&idle_root));
    }
}

static void idle_main(void *arg) {
    (void)arg;
    atomic_store(&idle_root, ergo_fiber_self());
    ErgoFiber *f[IDLE_FIBERS];
    for (int i = 0; i < IDLE_FIBERS; i++) {
        f[i] = ergo_spawn(idle_yielder, NULL);
    }
    memset(idle_ops, 0, sizeof idle_ops);
    ergo_timer_arm_idle(&idle_ops[0], idle_fire);
    ergo_timer_arm_idle(&idle_ops[1], idle_fire);
    while (atomic_load(&idle_fired) < 2u) {
        ergo_park();
    }
    for (int i = 0; i < IDLE_FIBERS; i++) {
        ergo_join(f[i]);
    }
}

/* Both idle timers fire once every yielder has ended and the root parks,
   in the order they were armed, on one worker and on two. */
static void test_idle_timer(uint32_t workers) {
    atomic_store(&idle_done, 0u);
    atomic_store(&idle_fired, 0u);
    atomic_store(&idle_seen[0], 0u);
    atomic_store(&idle_seen[1], 0u);
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, idle_main, NULL, NULL) == 0);
    CHECK(atomic_load(&idle_fired) == 2u);
    CHECK(atomic_load(&idle_seen[0]) == 0u * 100u + IDLE_FIBERS);
    CHECK(atomic_load(&idle_seen[1]) == 1u * 100u + IDLE_FIBERS);
}

/* ---- a timer taken back (ergo_timer_disarm): the traces of
   testdata/tla/TimerDisarm ---- */

enum { TAKE_OPS = 8 };

static ErgoIoOp take_ops[TAKE_OPS];
static _Atomic uint32_t take_hits[TAKE_OPS];
static _Atomic uint32_t take_backs[TAKE_OPS];
static _Atomic uint32_t take_said;
static _Atomic uint32_t take_first;
static ErgoFiber *_Atomic take_root;

static uint32_t take_ended(uint32_t i) {
    return atomic_load(&take_hits[i]) + atomic_load(&take_backs[i]);
}

/* Counts the call and wakes the root. */
static void take_fire(ErgoIoOp *op, bool fired) {
    atomic_fetch_add(fired ? &take_hits[op - take_ops] : &take_backs[op - take_ops], 1u);
    if (atomic_load(&take_root) != NULL) {
        ergo_wake(atomic_load(&take_root));
    }
}

static void take_reset(void) {
    memset(take_ops, 0, sizeof take_ops);
    for (uint32_t i = 0; i < TAKE_OPS; i++) {
        atomic_store(&take_hits[i], 0u);
        atomic_store(&take_backs[i], 0u);
    }
    atomic_store(&take_said, 0u);
    atomic_store(&take_first, 0u);
    atomic_store(&take_root, NULL);
}

static void take_wait(uint32_t i) {
    while (take_ended(i) == 0u) {
        ergo_park();
    }
}

/* On the arming worker: the call has run when the disarm returns, a
   second one finds nothing, and the timers left in the heap all fire. */
static void take_own(void *arg) {
    (void)arg;
    atomic_store(&take_root, ergo_fiber_self());
    uint64_t now = ergo_now();
    for (uint32_t i = 0; i < TAKE_OPS; i++) {
        ergo_timer_arm(&take_ops[i], now + (TAKE_OPS - i), take_fire);
    }
    for (uint32_t i = 0; i < TAKE_OPS; i += 2u) {
        CHECK(ergo_timer_disarm(&take_ops[i]));
        CHECK(atomic_load(&take_backs[i]) == 1u && atomic_load(&take_hits[i]) == 0u);
        CHECK(!ergo_timer_disarm(&take_ops[i]));
    }
    for (uint32_t i = 1; i < TAKE_OPS; i += 2u) {
        take_wait(i);
        CHECK(!ergo_timer_disarm(&take_ops[i]));
        CHECK(atomic_load(&take_hits[i]) == 1u && atomic_load(&take_backs[i]) == 0u);
    }
}

static void take_far_caller(void *arg) {
    (void)arg;
    bool won = ergo_timer_disarm(&take_ops[0]);
    atomic_store(&take_said, won ? 1u : 2u);
}

/* From another worker (this fiber keeps its own until the disarm
   returned): nothing ran yet, for the heap is the arming worker's; the
   call comes on its thread. */
static void take_far(void *arg) {
    (void)arg;
    atomic_store(&take_root, ergo_fiber_self());
    ergo_timer_arm(&take_ops[0], ergo_now() + 3600ull * 1000000000ull, take_fire);
    ErgoFiber *f = ergo_spawn(take_far_caller, NULL);
    while (atomic_load(&take_said) == 0u) {
    }
    CHECK(atomic_load(&take_said) == 1u);
    CHECK(take_ended(0) == 0u);
    take_wait(0);
    CHECK(atomic_load(&take_backs[0]) == 1u && atomic_load(&take_hits[0]) == 0u);
    ergo_join(f);
}

static void take_due_caller(void *arg) {
    (void)arg;
    while (atomic_load(&take_first) == 0u) {
    }
    bool won = ergo_timer_disarm(&take_ops[1]);
    atomic_store(&take_said, won ? 1u : 2u);
}

/* The first due timer holds the arming worker in its fire until the
   other worker disarmed the second. */
static void take_first_fire(ErgoIoOp *op, bool fired) {
    atomic_store(&take_first, 1u);
    while (atomic_load(&take_said) == 0u) {
    }
    take_fire(op, fired);
}

/* A due timer disarmed before its owner's claim never fires, though the
   owner takes it off the heap: the queued disarm ends it. */
static void take_due(void *arg) {
    (void)arg;
    atomic_store(&take_root, ergo_fiber_self());
    uint64_t now = ergo_now();
    ErgoFiber *f = ergo_spawn(take_due_caller, NULL);
    ergo_timer_arm(&take_ops[0], now - 1u, take_first_fire);
    ergo_timer_arm(&take_ops[1], now, take_fire);
    take_wait(0);
    take_wait(1);
    CHECK(atomic_load(&take_said) == 1u);
    CHECK(atomic_load(&take_hits[0]) == 1u && atomic_load(&take_backs[0]) == 0u);
    CHECK(atomic_load(&take_hits[1]) == 0u && atomic_load(&take_backs[1]) == 1u);
    ergo_join(f);
}

static void take_none(void *arg) {
    (void)arg;
    ergo_timer_arm(&take_ops[0], ergo_now() + 3600ull * 1000000000ull, take_fire);
}

static void test_timer_disarm(uint32_t workers) {
    ErgoSchedConfig c = config(workers);
    take_reset();
    CHECK(ergo_sched_run(&c, take_own, NULL, NULL) == 0);
    if (workers > 1u) {
        take_reset();
        CHECK(ergo_sched_run(&c, take_far, NULL, NULL) == 0);
        take_reset();
        CHECK(ergo_sched_run(&c, take_due, NULL, NULL) == 0);
    }
    /* The scheduler's end calls a timer still armed once, as not fired,
       and a disarm after it finds nothing. */
    take_reset();
    CHECK(ergo_sched_run(&c, take_none, NULL, NULL) == 0);
    CHECK(atomic_load(&take_backs[0]) == 1u && atomic_load(&take_hits[0]) == 0u);
    CHECK(!ergo_timer_disarm(&take_ops[0]));
}

static void test_outside_wake(uint32_t workers) {
    atomic_store(&parked_fiber, NULL);
    atomic_store(&outside_woke, 0u);
    atomic_store(&outside_done, 0u);
    pthread_t t;
    CHECK(pthread_create(&t, NULL, outside_waker, NULL) == 0);
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, wait_outside, NULL, NULL) == 0);
    pthread_join(t, NULL);
}

/* ---- the deterministic mode: one worker, a seeded pick; the event
   sequence is byte-stable for a seed ---- */

typedef struct Log {
    ErgoSchedEvent ev[4096];
    uint32_t n;
} Log;

static void log_event(void *ctx, const ErgoSchedEvent *ev) {
    Log *l = (Log *)ctx;
    if (l->n < 4096u) {
        l->ev[l->n++] = *ev;
    }
}

static void det_worker(void *arg) {
    uint64_t s = (uint64_t)(uintptr_t)arg;
    for (int i = 0; i < 4; i++) {
        if (seed_next(&s) % 2u == 0u) {
            ergo_yield();
        }
    }
}

static void det_main(void *arg) {
    (void)arg;
    ErgoFiber *f[8];
    for (uint64_t i = 0; i < 8; i++) {
        f[i] = ergo_spawn(det_worker, (void *)(uintptr_t)(i * 7919u + 1u));
    }
    for (int i = 0; i < 8; i++) {
        ergo_join(f[i]);
    }
}

static void det_run(uint64_t seed, Log *l) {
    l->n = 0u;
    ErgoSchedConfig c = config(0u);
    c.deterministic = true;
    c.seed = seed;
    c.hooks.event = log_event;
    c.hooks.ctx = l;
    CHECK(ergo_sched_run(&c, det_main, NULL, NULL) == 0);
}

static void test_deterministic(void) {
    static Log a, b;
    bool differs = false;
    for (uint64_t seed = 1; seed <= 8; seed++) {
        det_run(seed, &a);
        det_run(seed, &b);
        CHECK(a.n == b.n && a.n > 0u && a.n < 4096u);
        CHECK(memcmp(a.ev, b.ev, a.n * sizeof(ErgoSchedEvent)) == 0);
        static Log first;
        if (seed == 1) {
            first = a;
        } else if (a.n != first.n || memcmp(a.ev, first.ev, a.n * sizeof(ErgoSchedEvent)) != 0) {
            differs = true;
        }
    }
    CHECK(differs);
}

/* ---- committed bytes of parked fibers ---- */

static uint32_t density_n;
static ErgoFiber **density_fibers;
static _Atomic uint32_t density_parked;

static void park_once(void *arg) {
    (void)arg;
    atomic_fetch_add(&density_parked, 1u);
    ergo_park();
}

static uint64_t resident_bytes(const ErgoFiber *f, size_t reserve) {
    size_t pages = reserve / 4096u;
    unsigned char vec[256 * 1024 / 4096 * 16];
    if (pages > sizeof vec || mincore(f->slot, reserve, (void *)vec) != 0) {
        return 0u;
    }
    uint64_t n = 0u;
    for (size_t i = 0; i < pages; i++) {
        n += vec[i] & 1u;
    }
    return n * 4096u;
}

static uint64_t density_bytes;

static void density_main(void *arg) {
    (void)arg;
    for (uint32_t i = 0; i < density_n; i++) {
        density_fibers[i] = ergo_spawn(park_once, NULL);
    }
    while (atomic_load(&density_parked) < density_n) {
        ergo_yield();
    }
    /* Each has run to its park: its state is PARKED once its worker
       finished the switch. */
    for (uint32_t i = 0; i < density_n; i++) {
        while (atomic_load(&density_fibers[i]->state) != ERGO_FIBER_PARKED) {
            ergo_yield();
        }
    }
    uint64_t bytes = 0u;
    for (uint32_t i = 0; i < density_n; i++) {
        bytes += resident_bytes(density_fibers[i], ERGO_STACK_RESERVE);
    }
    density_bytes = bytes;
    for (uint32_t i = 0; i < density_n; i++) {
        ergo_wake(density_fibers[i]);
        ergo_join(density_fibers[i]);
    }
}

static uint64_t run_density(uint32_t n, uint32_t workers, ErgoSchedStats *st) {
    density_n = n;
    density_fibers = (ErgoFiber **)calloc(n, sizeof(ErgoFiber *));
    atomic_store(&density_parked, 0u);
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, density_main, NULL, st) == 0);
    free(density_fibers);
    return density_bytes;
}

static void test_density(void) {
    ErgoSchedStats st;
    uint64_t bytes = run_density(10000u, 2u, &st);
#if !defined(ERGO_ASAN) && !defined(ERGO_TSAN)
    /* One page each: the record and the frames to the park. */
    CHECK(bytes == 10000u * 4096u);
#endif
    CHECK(bytes > 0u);
    CHECK(st.stack_regions <= 64u);
}

/* ---- stacks that grow in place, under a data bound ---- */

#if defined(__x86_64__) && !defined(ERGO_ASAN) && !defined(ERGO_TSAN) && !defined(ERGO_FREESTANDING)

static void nothing_bound(void *arg) {
    (void)arg;
}

/* In a child under RLIMIT_DATA of BOUND_DATA (a writable map of that size
   fails there, so the bound bites), a pool of slots reserved to 1 GiB
   that grow in place from a 256 KiB top (ergo_main_on_fiber's on Linux
   amd64) holds BOUND_TASKS fibers alive at once, and one more fiber
   grows its stack BOUND_DEEP bytes and writes every page of it, as Go
   runs both under the bound. A pool that maps its regions writable cannot
   map one region of sixteen 1 GiB slots there; a stack that does not
   grow stops at 256 KiB; one that keeps what it grew after its fiber
   ends runs the second deep fiber past the bound. */
enum {
    BOUND_TASKS = 256,
    BOUND_DEEP = 192 << 20
};
#define BOUND_DATA ((rlim_t)512 << 20)

static ErgoFiber *bound_fiber[BOUND_TASKS];
static int bound_mapped;
static int bound_deep;

static void bound_down(void *arg) {
    (void)arg;
    ErgoSchedTLS *t = ERGO_SCHED_TLS_PTR();
    uintptr_t start = t->stack_limit;
    while (start - t->stack_limit < (uintptr_t)BOUND_DEEP) {
        if (ergo_fiber_stack_grow() != 0) {
            return;
        }
    }
    for (uintptr_t a = t->stack_limit - (uintptr_t)(64u << 10); a < start; a += 4096u) {
        *(volatile uint8_t *)a = 1u;
    }
    bound_deep++;
}

/* The first deep fiber ends before the others start, so its slot is the
   first an idle fiber takes again, and the second deep fiber grows a
   fresh slot. */
static void bound_main(void *arg) {
    (void)arg;
    ErgoFiber *d = ergo_spawn(bound_down, NULL);
    if (d != NULL) {
        (void)ergo_join(d);
    }
    for (int i = 0; i < BOUND_TASKS; i++) {
        bound_fiber[i] = ergo_spawn(nothing_bound, NULL);
        if (bound_fiber[i] == NULL) {
            break;
        }
        bound_mapped++;
    }
    d = ergo_spawn(bound_down, NULL);
    if (d != NULL) {
        (void)ergo_join(d);
    }
    for (int i = 0; i < bound_mapped; i++) {
        (void)ergo_join(bound_fiber[i]);
    }
}

static void test_stacks_grow_under_a_data_bound(void) {
    pid_t pid = fork();
    if (pid == 0) {
        struct rlimit r = {BOUND_DATA, BOUND_DATA};
        CHECK(setrlimit(RLIMIT_DATA, &r) == 0);
        CHECK(mmap(NULL, (size_t)BOUND_DATA, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0) == MAP_FAILED);
        ErgoSchedConfig c = config(1u);
        c.stack_reserve = (size_t)1 << 30;
        c.stack_commit = (size_t)ERGO_STACK_RESERVE;
        c.stack_margin = (size_t)64u << 10;
        CHECK(ergo_sched_run(&c, bound_main, NULL, NULL) == 0);
        CHECK(bound_mapped == BOUND_TASKS);
        CHECK(bound_deep == 2);
        _exit(failures != 0 ? 1 : 0);
    }
    int st = -1;
    CHECK(pid > 0 && waitpid(pid, &st, 0) == pid);
    CHECK(WIFEXITED(st) && WEXITSTATUS(st) == 0);
}
#else
static void test_stacks_grow_under_a_data_bound(void) {
}
#endif

/* ---- benchmarks for the receipt ---- */

static uint64_t bench_n;

static void nothing(void *arg) {
    (void)arg;
}

static void bench_spawn_main(void *arg) {
    (void)arg;
    for (uint64_t i = 0; i < bench_n; i++) {
        ergo_join(ergo_spawn(nothing, NULL));
    }
}

int main(int argc, char **argv) {
    if (argc == 4 && strcmp(argv[1], "--bench") == 0) {
        bench_n = strtoull(argv[3], NULL, 10);
        ErgoSchedConfig c = config(0u);
        if (strcmp(argv[2], "spawn") == 0) {
            CHECK(ergo_sched_run(&c, bench_spawn_main, NULL, NULL) == 0);
        } else if (strcmp(argv[2], "pingpong") == 0) {
            run_pingpong(0u, bench_n);
        }
        return failures != 0;
    }
    if (argc == 3 && strcmp(argv[1], "--density") == 0) {
        uint32_t n = (uint32_t)strtoul(argv[2], NULL, 10);
        ErgoSchedStats st;
        uint64_t bytes = run_density(n, 0u, &st);
        printf("parked fibers %u: committed stack bytes %llu (%llu per fiber), record %llu B, regions %llu, slots %llu\n", n,
               (unsigned long long)bytes, (unsigned long long)(bytes / n), (unsigned long long)st.fiber_record_bytes,
               (unsigned long long)st.stack_regions, (unsigned long long)st.stack_slots);
        return failures != 0;
    }
    if (argc == 3 && strcmp(argv[1], "--tree") == 0) {
        test_tree(4u, strtoull(argv[2], NULL, 10), 7u);
        return failures != 0;
    }
    CHECK(ergo_sched_default_workers() >= 1u);
    test_spawn_n(1u, 1000u);
    test_spawn_n(4u, 5000u);
    run_pingpong(1u, 20000u);
    run_pingpong(4u, 20000u);
    for (uint64_t seed = 1; seed <= 20; seed++) {
        test_tree(seed % 2u == 0u ? 4u : 3u, seed * 0x9E3779B97F4A7C15ull, 7u);
    }
    test_steps();
    test_quantum_yield();
#if defined(__x86_64__)
    test_trap_registers();
#endif
    test_stack_overflow();
    test_outer_words(1u);
    test_outer_words(3u);
    test_root_stack();
    test_outside_wake(1u);
    test_outside_wake(3u);
    test_idle_timer(1u);
    test_idle_timer(2u);
    test_timer_disarm(1u);
    test_timer_disarm(2u);
    test_deterministic();
    test_density();
    test_stacks_grow_under_a_data_bound();
    if (failures != 0) {
        fprintf(stderr, "sched_test: %d check(s) failed\n", failures);
        return 1;
    }
    printf("sched_test: all checks passed\n");
    return 0;
}
