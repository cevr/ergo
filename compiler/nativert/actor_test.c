#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include "actor_test.h"
#include "ergo_rt.h"
#include "fiber.h"

/* The actors' tests (make -C compiler/nativert test-actor, and its ASan
   and TSan builds), against actor.h: in the deterministic mode every
   schedule of the scenario models/mailbox checks, against its laws
   (exactly once, per-sender order, nothing to a dead actor, one report
   per monitor); 1,000,000 idle actors against the 512-byte budget; a ring
   of 10,000 actors passing a token; a fan-in of 1,000 senders, unbounded
   and bounded, with per-sender order; and exit and monitor storms. No test
   waits on real time.

   Modes for the agreement and the receipt (docs/receipts/native-actors.md):
   --script TEXT SEED plays an actor script (testdata/actor-events) in the
   deterministic mode; --bench hop|stream|spawn N runs N hops through a
   ring, N messages into one running actor, or N spawn+exits, on one
   worker; --density N prints the counted and resident bytes of N idle
   actors. */

_Atomic int failures;

void check_drained(const char *what) {
    ErgoActorStats s = ergo_actor_stats();
    if (s.actors_live != 0u || s.record_bytes != 0u || s.node_bytes != 0u || s.monitor_bytes != 0u ||
        s.heap_bytes != 0u || s.stacks_held != 0u || s.extra_bytes != 0u) {
        fprintf(stderr, "actor_test: %s left actors=%llu records=%llu nodes=%llu monitors=%llu heap=%llu stacks=%llu extra=%llu\n", what,
                (unsigned long long)s.actors_live, (unsigned long long)s.record_bytes, (unsigned long long)s.node_bytes,
                (unsigned long long)s.monitor_bytes, (unsigned long long)s.heap_bytes, (unsigned long long)s.stacks_held, (unsigned long long)s.extra_bytes);
        atomic_fetch_add(&failures, 1);
    }
}

static uint32_t finish_now(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)msg;
    state[0]++;
    *out = NULL;
    return ERGO_STEP_FINISHED;
}

/* ---- the model's scenario, every schedule ---- */

/* models/mailbox: two senders of two messages (message s*2+i), an actor
   that ends after K = 3 deliveries or a stop, one watcher. */
enum { MB_K = 3, MB_MSGS = 4 };

typedef struct Mb {
    ErgoActor *a;
    bool stop;
    int out[MB_MSGS];
    int delivered[16];
    int ndelivered;
    int dropped[16];
    int ndropped;
    int notified;
    uint32_t kind;
    bool dead_delivery;
} Mb;

static Mb *mb;

static uint32_t mb_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    int v = (int)(intptr_t)msg;
    if (ergo_actor_exit_of(mb->a, NULL, NULL) != ERGO_EXIT_NONE) {
        mb->dead_delivery = true;
    }
    mb->delivered[mb->ndelivered++] = v;
    state[0]++;
    *out = NULL;
    return state[0] >= MB_K ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static void mb_drop(void *msg) {
    mb->dropped[mb->ndropped++] = (int)(intptr_t)msg;
}

static void mb_sender(void *arg) {
    int s = (int)(intptr_t)arg;
    for (int i = 0; i < 2; i++) {
        int id = s * 2 + i;
        mb->out[id] = (int)ergo_actor_send(mb->a, (void *)(intptr_t)id);
        ergo_yield();
    }
}

static void mb_stopper(void *arg) {
    (void)arg;
    ergo_actor_stop(mb->a);
}

static void mb_notify(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)ctx;
    (void)ended;
    (void)value;
    mb->notified++;
    mb->kind = kind;
}

static void mb_watcher(void *arg) {
    (void)arg;
    (void)ergo_actor_monitor(mb->a, mb_notify, NULL);
}

static uint32_t mb_capacity;

static void mb_main(void *arg) {
    (void)arg;
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = mb_step, .drop = mb_drop, .capacity = mb_capacity};
    mb->a = ergo_actor_spawn(&spec, 0u, 0u);
    ErgoFiber *f[4];
    f[0] = ergo_spawn(mb_sender, (void *)(intptr_t)0);
    f[1] = ergo_spawn(mb_sender, (void *)(intptr_t)1);
    f[2] = ergo_spawn(mb_watcher, NULL);
    f[3] = mb->stop ? ergo_spawn(mb_stopper, NULL) : NULL;
    for (int i = 0; i < 4; i++) {
        if (f[i] != NULL) {
            ergo_join(f[i]);
        }
    }
    uint32_t k = ergo_actor_wait(mb->a, NULL);
    CHECK(k == ERGO_EXIT_FINISHED || k == ERGO_EXIT_HALTED);
    CHECK(ergo_actor_send(mb->a, (void *)(intptr_t)99) == ERGO_SEND_STOPPED);
    ergo_actor_release(mb->a);
}

static bool in(const int *xs, int n, int v) {
    for (int i = 0; i < n; i++) {
        if (xs[i] == v) {
            return true;
        }
    }
    return false;
}

static void mb_laws(const Mb *c) {
    /* NoDuplicate */
    int all[32], n = 0;
    for (int i = 0; i < c->ndelivered; i++) {
        all[n++] = c->delivered[i];
    }
    for (int i = 0; i < c->ndropped; i++) {
        all[n++] = c->dropped[i];
    }
    for (int i = 0; i < n; i++) {
        for (int j = i + 1; j < n; j++) {
            CHECK(all[i] != all[j]);
        }
    }
    /* PerSenderOrder */
    int last[2] = {-1, -1};
    for (int i = 0; i < c->ndelivered; i++) {
        int s = c->delivered[i] / 2;
        CHECK(c->delivered[i] > last[s]);
        last[s] = c->delivered[i];
    }
    /* NoDeadDelivery and Settles: an accepted message is delivered or
       dropped, a refused one neither. */
    CHECK(!c->dead_delivery);
    CHECK(c->ndelivered <= MB_K);
    for (int id = 0; id < MB_MSGS; id++) {
        bool seen = in(c->delivered, c->ndelivered, id) || in(c->dropped, c->ndropped, id);
        CHECK(seen == (c->out[id] == ERGO_SEND_OK));
    }
    /* MonitorOnce and MonitorReported */
    CHECK(c->notified == 1);
}

typedef struct Explore {
    uint32_t choice[256];
    uint32_t width[256];
    uint32_t len;
    uint32_t depth;
    bool overflow;
} Explore;

static uint32_t explore_pick(void *ctx, uint32_t n) {
    Explore *e = (Explore *)ctx;
    uint32_t d = e->depth++;
    if (d >= 256u) {
        e->overflow = true;
        return 0u;
    }
    if (d >= e->len) {
        e->choice[d] = 0u;
        e->len = d + 1u;
    }
    e->width[d] = n;
    return e->choice[d] < n ? e->choice[d] : n - 1u;
}

static bool explore_next(Explore *e) {
    e->len = e->depth < e->len ? e->depth : e->len;
    while (e->len > 0u) {
        uint32_t d = e->len - 1u;
        if (e->choice[d] + 1u < e->width[d]) {
            e->choice[d]++;
            e->depth = 0u;
            return true;
        }
        e->len--;
    }
    return false;
}

enum { SCHEDULE_CAP = 400000u };

static uint32_t mb_explore(bool stop, uint32_t capacity, bool *complete) {
    static Explore e;
    memset(&e, 0, sizeof e);
    Mb c;
    uint32_t runs = 0u;
    mb_capacity = capacity;
    bool more = true;
    do {
        memset(&c, 0, sizeof c);
        c.stop = stop;
        mb = &c;
        e.depth = 0u;
        ErgoSchedConfig cfg = config(1u);
        cfg.deterministic = true;
        cfg.seed = 1u;
        cfg.hooks.pick = explore_pick;
        cfg.hooks.ctx = &e;
        CHECK(ergo_sched_run(&cfg, mb_main, NULL, NULL) == 0);
        CHECK(!e.overflow);
        mb_laws(&c);
        runs++;
        more = explore_next(&e);
    } while (runs < SCHEDULE_CAP && more);
    *complete = !more;
    return runs;
}

__attribute__((unused)) static void test_model_schedules(void) {
    uint32_t total = 0u;
    for (int stop = 0; stop < 2; stop++) {
        for (uint32_t cap = 0u; cap < 2u; cap++) {
            bool complete = false;
            uint32_t n = mb_explore(stop != 0, cap, &complete);
            CHECK(complete);
            CHECK(n > 1u);
            total += n;
        }
    }
    check_drained("model schedules");
    printf("actor_test: %u deterministic schedules of models/mailbox\n", total);
}

/* ---- 1,000,000 idle actors ---- */

static uint64_t rss_bytes(void) {
    FILE *f = fopen("/proc/self/statm", "r");
    if (f == NULL) {
        return 0u;
    }
    unsigned long size = 0, res = 0;
    if (fscanf(f, "%lu %lu", &size, &res) != 2) {
        res = 0;
    }
    fclose(f);
    return (uint64_t)res * (uint64_t)sysconf(_SC_PAGESIZE);
}

static uint32_t density_n;
static ErgoActor **density_as;
static _Atomic uint64_t density_steps;
static double density_counted, density_mapped, density_rss;
static uint64_t density_stacks;

static uint32_t count_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    state[0] += (uint64_t)(uintptr_t)msg;
    atomic_fetch_add_explicit(&density_steps, 1u, memory_order_relaxed);
    *out = NULL;
    return ERGO_STEP_FINISHED;
}

static void density_main(void *arg) {
    (void)arg;
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = count_step};
    ErgoActorStats s0 = ergo_actor_stats();
    uint64_t r0 = rss_bytes();
    for (uint32_t i = 0; i < density_n; i++) {
        /* Each holds one int. */
        density_as[i] = ergo_actor_spawn(&spec, i, 0u);
    }
    uint64_t r1 = rss_bytes();
    ErgoActorStats s1 = ergo_actor_stats();
    uint64_t counted = (s1.record_bytes + s1.node_bytes + s1.heap_bytes + s1.monitor_bytes) -
                       (s0.record_bytes + s0.node_bytes + s0.heap_bytes + s0.monitor_bytes);
    density_counted = (double)counted / density_n;
    density_mapped = (double)(s1.pool_mapped - s0.pool_mapped) / density_n;
    density_rss = (double)(r1 - r0) / density_n;
    density_stacks = s1.stacks_held;
    for (uint32_t i = 0; i < density_n; i++) {
        CHECK(ergo_actor_send(density_as[i], (void *)(uintptr_t)1u) == ERGO_SEND_OK);
        if ((i & 1023u) == 1023u) {
            ergo_yield();
        }
    }
    for (uint32_t i = 0; i < density_n; i++) {
        void *v = NULL;
        CHECK(ergo_actor_wait(density_as[i], &v) == ERGO_EXIT_FINISHED);
        uint64_t st[2];
        ergo_actor_state(density_as[i], st);
        CHECK(st[0] == (uint64_t)i + 1u);
        ergo_actor_release(density_as[i]);
    }
}

static void run_density(uint32_t n, uint32_t workers) {
    density_n = n;
    density_as = (ErgoActor **)calloc(n, sizeof *density_as);
    memset(density_as, 0, n * sizeof *density_as);
    atomic_store(&density_steps, 0u);
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, density_main, NULL, NULL) == 0);
    CHECK(atomic_load(&density_steps) == n);
    free(density_as);
}

static void test_million(uint32_t n, uint32_t workers) {
    run_density(n, workers);
    /* The budget (owner, wf10): 512 bytes an idle actor, its mailbox and
       heap headers in it; no idle actor holds a stack. */
    CHECK(density_counted <= 512.0);
    CHECK(density_mapped <= 512.0);
    CHECK(density_stacks == 0u);
#if !defined(ERGO_ASAN) && !defined(ERGO_TSAN)
    CHECK(density_rss <= 512.0);
#endif
    check_drained("million");
    printf("actor_test: %u idle actors on %u worker(s): %.1f counted, %.1f mapped, %.1f resident bytes each, %llu stacks\n", n,
           workers, density_counted, density_mapped, density_rss, (unsigned long long)density_stacks);
}

/* ---- a ring of 10,000 actors passing a token ---- */

static ErgoActor *ring_sink;
static ErgoActor **ring_as;
static uint32_t ring_n;

static uint32_t ring_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    uintptr_t t = (uintptr_t)msg;
    *out = NULL;
    state[1]++;
    ErgoActor *next = t == 0u ? ring_sink : ring_as[(state[0] + 1u) % ring_n];
    CHECK(ergo_actor_send(next, (void *)(t == 0u ? 0u : t - 1u)) == ERGO_SEND_OK);
    return ERGO_STEP_CONTINUE;
}

static uint64_t ring_hops;

static void ring_main(void *arg) {
    (void)arg;
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = ring_step};
    static ErgoActorSpec sink;
    sink = (ErgoActorSpec){.step = finish_now};
    ring_sink = ergo_actor_spawn(&sink, 0u, 0u);
    ErgoActor **as = (ErgoActor **)calloc(ring_n, sizeof *as);
    ring_as = as;
    for (uint32_t i = 0; i < ring_n; i++) {
        /* A ring actor's first state word is its place. */
        as[i] = ergo_actor_spawn(&spec, i, 0u);
    }
    CHECK(ergo_actor_send(as[0], (void *)(uintptr_t)ring_hops) == ERGO_SEND_OK);
    CHECK(ergo_actor_wait(ring_sink, NULL) == ERGO_EXIT_FINISHED);
    uint64_t steps = 0u;
    for (uint32_t i = 0; i < ring_n; i++) {
        ergo_actor_stop(as[i]);
        CHECK(ergo_actor_wait(as[i], NULL) == ERGO_EXIT_HALTED);
        uint64_t st[2];
        ergo_actor_state(as[i], st);
        steps += st[1];
        ergo_actor_release(as[i]);
    }
    CHECK(steps == ring_hops + 1u);
    ergo_actor_release(ring_sink);
    free(as);
}

static void test_ring(uint32_t workers) {
    ring_n = 10000u;
    ring_hops = 100000u;
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, ring_main, NULL, NULL) == 0);
    check_drained("ring");
}

/* ---- a fan-in of 1,000 senders ---- */

enum { FAN_SENDERS = 1000u, FAN_EACH = 100u };

static ErgoActor *fan_rx;
static int64_t fan_last[FAN_SENDERS];

static uint32_t fan_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    uintptr_t v = (uintptr_t)msg;
    uint32_t s = (uint32_t)(v >> 20), q = (uint32_t)(v & 0xFFFFFu);
    /* Per-sender order: each sender's messages in the order it sent. */
    CHECK((int64_t)q == fan_last[s] + 1);
    fan_last[s] = q;
    *out = NULL;
    return ++state[0] == (uint64_t)FAN_SENDERS * FAN_EACH ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static void fan_sender(void *arg) {
    uintptr_t s = (uintptr_t)arg;
    for (uintptr_t q = 0; q < FAN_EACH; q++) {
        CHECK(ergo_actor_send(fan_rx, (void *)((s << 20) | q)) == ERGO_SEND_OK);
        if ((q % 10u) == 9u) {
            ergo_yield();
        }
    }
}

static uint32_t fan_capacity;
static uint32_t fan_flags;

static void fan_main(void *arg) {
    (void)arg;
    for (uint32_t s = 0; s < FAN_SENDERS; s++) {
        fan_last[s] = -1;
    }
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = fan_step, .capacity = fan_capacity, .flags = fan_flags};
    fan_rx = ergo_actor_spawn(&spec, 0u, 0u);
    ErgoFiber **fs = (ErgoFiber **)calloc(FAN_SENDERS, sizeof *fs);
    for (uintptr_t s = 0; s < FAN_SENDERS; s++) {
        fs[s] = ergo_spawn(fan_sender, (void *)s);
    }
    for (uint32_t s = 0; s < FAN_SENDERS; s++) {
        ergo_join(fs[s]);
    }
    CHECK(ergo_actor_wait(fan_rx, NULL) == ERGO_EXIT_FINISHED);
    for (uint32_t s = 0; s < FAN_SENDERS; s++) {
        CHECK(fan_last[s] == (int64_t)FAN_EACH - 1);
    }
    CHECK(ergo_actor_send(fan_rx, (void *)1u) == ERGO_SEND_STOPPED);
    ergo_actor_release(fan_rx);
    free(fs);
}

/* capacity 0 with flags ERGO_ACTOR_UNBOUNDED: the unbounded mailbox; 0
   alone: the rendezvous. */
static void test_fan_in(uint32_t workers, uint32_t capacity, uint32_t flags) {
    fan_capacity = capacity;
    fan_flags = flags;
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, fan_main, NULL, NULL) == 0);
    check_drained("fan-in");
}

/* ---- admission and timers (AR-2: G1, G2, G3) ---- */

/* G1: at capacity 0 a send returns only once the runner took its message
   (Go's rendezvous, models/mailbox Admission). On one worker the runner,
   once it took the message, steps it before the woken sender runs again,
   so the step's count is what the sender sees; an unbounded mailbox
   returns before the runner ran at all. A send the runner never takes
   (the actor stopped) is Stopped and its message stays the sender's. */
static _Atomic uint32_t rv_steps;
static uint32_t rv_seen[3];

static uint32_t rv_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)msg;
    *out = NULL;
    state[0]++;
    atomic_fetch_add(&rv_steps, 1u);
    return ERGO_STEP_CONTINUE;
}

static void rv_drop(void *msg) {
    (void)msg;
    CHECK(false);
}

static void rv_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = rv_step, .drop = rv_drop};
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    for (uint32_t i = 0; i < 2u; i++) {
        CHECK(ergo_actor_send(a, (void *)(uintptr_t)(i + 1u)) == ERGO_SEND_OK);
        rv_seen[i] = atomic_load(&rv_steps);
    }
    ergo_actor_stop(a);
    rv_seen[2] = ergo_actor_send(a, (void *)3u);
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_release(a);
}

static void test_rendezvous(void) {
    atomic_store(&rv_steps, 0u);
    ErgoSchedConfig c = config(1u);
    CHECK(ergo_sched_run(&c, rv_main, NULL, NULL) == 0);
    check_drained("rendezvous");
    bool held = rv_seen[0] == 1u && rv_seen[1] == 2u && rv_seen[2] == ERGO_SEND_STOPPED;
    CHECK(held);
    if (held) {
        printf("capacity0_send_waits_for_the_take=1\n");
    }
}

/* G2: an After that answers ERGO_TIMER_DEFECT ends the actor Defected with
   its defect, both for the first entry (at the spawn) and for an entry a
   step entered, and opens no work. */
static int ad_defect;
static _Atomic uint32_t ad_works;

static int64_t ad_after(const uint64_t state[2], void **signal) {
    if (state[0] == 0u) {
        return ERGO_NO_TIMER;
    }
    *signal = &ad_defect;
    return ERGO_TIMER_DEFECT;
}

static void *ad_work_of(const uint64_t state[2]) {
    return state[0] == 0u ? NULL : &ad_defect;
}

static uint32_t ad_work(ErgoActorWork *w, void *env) {
    (void)w;
    (void)env;
    atomic_fetch_add(&ad_works, 1u);
    return 0u;
}

static uint32_t ad_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)msg;
    *out = NULL;
    state[0] = 1u;
    return ERGO_STEP_ENTERED;
}

/* A State read queued behind the defect is answered Stopped; an actor
   that went on (the defect ignored) is stopped, so the case never hangs. */
static bool ad_holds(ErgoActor *a) {
    uint64_t st[2] = {0u, 0u};
    if (ergo_actor_live_state(a, st) != ERGO_SEND_STOPPED) {
        CHECK(false);
        ergo_actor_stop(a);
        (void)ergo_actor_wait(a, NULL);
        return false;
    }
    void *v = NULL;
    uint32_t reason = 99u;
    bool ok = ergo_actor_wait(a, NULL) == ERGO_EXIT_DEFECTED && ergo_actor_exit_of(a, &v, &reason) == ERGO_EXIT_DEFECTED &&
              v == &ad_defect && reason == ERGO_REASON_NONE;
    CHECK(ok);
    return ok;
}

static bool ad_held;

static void ad_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {
        .step = ad_step, .capacity = 4u, .after = ad_after, .work_of = ad_work_of, .work_run = ad_work};
    ErgoActor *first = ergo_actor_spawn(&spec, 1u, 0u);
    bool ok = ad_holds(first);
    ergo_actor_release(first);
    ErgoActor *entered = ergo_actor_spawn(&spec, 0u, 0u);
    CHECK(ergo_actor_send(entered, NULL) == ERGO_SEND_OK);
    ok = ad_holds(entered) && ok;
    ergo_actor_release(entered);
    ad_held = ok && atomic_load(&ad_works) == 0u;
}

static void test_after_defect(void) {
    ad_held = false;
    ErgoSchedConfig c = config(1u);
    CHECK(ergo_sched_run(&c, ad_main, NULL, NULL) == 0);
    check_drained("after-defect");
    CHECK(ad_held);
    if (ad_held) {
        printf("after_defect_ends_defected=1\n");
    }
}

/* G3: ergo_actor_dropped counts the stale signals. The first entry's work
   sends two signals without yielding (one worker); the first one's step
   enters a new entry, so the second is of an ended entry and dropped. An
   actor that never held a work or a timer reads 0. */
static _Atomic uint32_t dr_drops;
static int dr_env;

static void *dr_work_of(const uint64_t state[2]) {
    return state[0] == 0u ? &dr_env : NULL;
}

static uint32_t dr_work(ErgoActorWork *w, void *env) {
    (void)env;
    CHECK(ergo_actor_work_send(w, (void *)1u) == ERGO_SEND_OK);
    CHECK(ergo_actor_work_send(w, (void *)2u) == ERGO_SEND_OK);
    return 0u;
}

static uint32_t dr_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    *out = NULL;
    if ((uintptr_t)msg == 1u) {
        state[0] = 1u;
        return ERGO_STEP_ENTERED;
    }
    return ERGO_STEP_FINISHED;
}

static void dr_drop(void *msg) {
    CHECK((uintptr_t)msg == 2u);
    atomic_fetch_add(&dr_drops, 1u);
}

static bool dr_held;

static void dr_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {
        .step = dr_step, .drop = dr_drop, .capacity = 4u, .work_of = dr_work_of, .work_run = dr_work};
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    static const ErgoActorSpec plain = {.step = dr_step, .capacity = 4u};
    ErgoActor *b = ergo_actor_spawn(&plain, 1u, 0u);
    bool none = ergo_actor_dropped(b) == 0u;
    CHECK(ergo_actor_send(b, (void *)3u) == ERGO_SEND_OK);
    CHECK(ergo_actor_wait(b, NULL) == ERGO_EXIT_FINISHED);
    none = none && ergo_actor_dropped(b) == 0u;
    /* Once the first signal's step entered, the second one was queued. */
    uint64_t st[2] = {0u, 0u};
    while (st[0] == 0u) {
        CHECK(ergo_actor_live_state(a, st) == ERGO_SEND_OK);
        if (st[0] == 0u) {
            ergo_yield();
        }
    }
    CHECK(ergo_actor_send(a, (void *)3u) == ERGO_SEND_OK);
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_FINISHED);
    dr_held = none && atomic_load(&dr_drops) == 1u && ergo_actor_dropped(a) == 1u;
    ergo_actor_release(a);
    ergo_actor_release(b);
}

static void test_dropped(void) {
    dr_held = false;
    ErgoSchedConfig c = config(1u);
    CHECK(ergo_sched_run(&c, dr_main, NULL, NULL) == 0);
    check_drained("dropped");
    CHECK(dr_held);
    if (dr_held) {
        printf("dropped_reads_stale=1\n");
    }
}

/* ---- owned state reads and the last decision (G4, G5) ---- */

/* A live-state read, then two steps that replace the S box: the reader
   still owns its box (one reference, its value), since K_STATE retained
   it and each commit released only the S it replaced. sr_live counts the
   boxes alive: the reader's and the actor's state after the steps, none
   once both are dropped (the record's free drops the last state). */
static _Atomic int sr_live;

static void sr_freed(void *payload) {
    (void)payload;
    atomic_fetch_sub(&sr_live, 1);
}

static uint64_t sr_box(uint64_t v) {
    uint64_t *b = (uint64_t *)ergo_rc_alloc(sizeof(uint64_t), 0u, 0u);
    *b = v;
    (void)ergo_rc_share(b);
    atomic_fetch_add(&sr_live, 1);
    return (uint64_t)(uintptr_t)b;
}

static void sr_dup(uint64_t s) {
    (void)ergo_rc_dup((void *)(uintptr_t)s);
}

static void sr_drop(uint64_t s) {
    ergo_rc_drop((void *)(uintptr_t)s, sr_freed);
}

static uint32_t sr_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    *out = NULL;
    state[0] = sr_box(*(uint64_t *)(uintptr_t)state[0] + (uint64_t)(uintptr_t)msg);
    return ERGO_STEP_CONTINUE;
}

static bool sr_held;

static void sr_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = sr_step, .capacity = 4u, .dup_state = sr_dup, .drop_state = sr_drop};
    ErgoActor *a = ergo_actor_spawn(&spec, sr_box(10u), 0u);
    CHECK(ergo_actor_send(a, (void *)1u) == ERGO_SEND_OK);
    uint64_t mine[2] = {0u, 0u};
    CHECK(ergo_actor_live_state(a, mine) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)2u) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)3u) == ERGO_SEND_OK);
    /* Behind the two steps. */
    uint64_t now[2] = {0u, 0u};
    CHECK(ergo_actor_live_state(a, now) == ERGO_SEND_OK);
    bool held = atomic_load(&sr_live) == 2 && *(uint64_t *)(uintptr_t)now[0] == 16u;
    held = held && ergo_rc_count((void *)(uintptr_t)mine[0]) == 1u && *(uint64_t *)(uintptr_t)mine[0] == 11u;
    sr_drop(now[0]);
    if (held) {
        sr_drop(mine[0]);
    }
    ergo_actor_stop(a);
    (void)ergo_actor_wait(a, NULL);
    ergo_actor_release(a);
    sr_held = held && atomic_load(&sr_live) == 0;
}

static void test_state_read_owned(void) {
    ErgoSchedConfig c = config(1u);
    CHECK(ergo_sched_run(&c, sr_main, NULL, NULL) == 0);
    check_drained("state_read_owned");
    CHECK(sr_held);
    if (sr_held) {
        printf("live_state_read_survives_two_steps=1\n");
    }
}

/* Each Ask's decision is a box; the actor keeps the last one as latest
   (a Reject or an Ignore too) and counts its commits: a Stay and an Enter
   move the version, an Ignore does not (Go's publish). ld_live counts the
   decision boxes alive. */
enum { LD_STAY = 1, LD_IGNORE = 2, LD_ENTER = 3 };
static _Atomic int ld_live;

static void ld_freed(void *payload) {
    (void)payload;
    atomic_fetch_sub(&ld_live, 1);
}

static void ld_dup(void *o) {
    (void)ergo_rc_dup(o);
}

static void ld_drop(void *o) {
    ergo_rc_drop(o, ld_freed);
}

static uint32_t ld_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    uint64_t *d = (uint64_t *)ergo_rc_alloc(sizeof(uint64_t), 0u, 0u);
    *d = (uint64_t)(uintptr_t)msg;
    (void)ergo_rc_share(d);
    atomic_fetch_add(&ld_live, 1);
    *out = d;
    switch ((uintptr_t)msg) {
    case LD_STAY:
        state[0]++;
        return ERGO_STEP_CONTINUE;
    case LD_IGNORE:
        return ERGO_STEP_KEPT;
    default:
        state[0]++;
        return ERGO_STEP_ENTERED;
    }
}

/* Asks msg; true when the answer and latest are its decision and the
   version is want. */
static bool ld_ask(ErgoActor *a, uintptr_t msg, uint64_t want) {
    void *ans = NULL;
    bool ok = ergo_actor_ask(a, (void *)msg, &ans) == ERGO_SEND_OK && ans != NULL && *(uint64_t *)ans == msg;
    void *l = ergo_actor_latest(a);
    ok = ok && l != NULL && *(uint64_t *)l == msg && ergo_actor_has_latest(a) && ergo_actor_version(a) == want;
    if (ans != NULL) {
        ld_drop(ans);
    }
    if (l != NULL) {
        ld_drop(l);
    }
    return ok;
}

static bool ld_held;

static void ld_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = ld_step, .capacity = 4u, .drop_out = ld_drop, .dup_out = ld_dup};
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    bool held = !ergo_actor_has_latest(a) && ergo_actor_latest(a) == NULL && ergo_actor_version(a) == 1u;
    held = held && ld_ask(a, LD_STAY, 2u);
    held = held && ld_ask(a, LD_IGNORE, 2u);
    held = held && ld_ask(a, LD_ENTER, 3u);
    held = held && ld_ask(a, LD_STAY, 4u);
    /* Only latest's box is left. */
    held = held && atomic_load(&ld_live) == 1;
    ergo_actor_stop(a);
    (void)ergo_actor_wait(a, NULL);
    ergo_actor_release(a);
    ld_held = held && atomic_load(&ld_live) == 0;
}

static void test_latest_and_version(void) {
    ErgoSchedConfig c = config(1u);
    CHECK(ergo_sched_run(&c, ld_main, NULL, NULL) == 0);
    check_drained("latest_and_version");
    CHECK(ld_held);
    if (ld_held) {
        printf("latest_decision_and_version_count_commits=1\n");
    }
}

/* A Finished and a Failed end's value is the record's: it lives while a
   reader borrows it, and the record's release drops it once (drop_out).
   A finishing Ask's answer is the asker's own reference when the spec has
   dup_out. ev_live counts the value boxes alive. */
enum { EV_FINISH = 1, EV_FAIL = 2 };
static _Atomic int ev_live;

static void ev_freed(void *payload) {
    (void)payload;
    atomic_fetch_sub(&ev_live, 1);
}

static void ev_dup(void *o) {
    (void)ergo_rc_dup(o);
}

static void ev_drop(void *o) {
    ergo_rc_drop(o, ev_freed);
}

static uint32_t ev_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)state;
    uint64_t *d = (uint64_t *)ergo_rc_alloc(sizeof(uint64_t), 0u, 0u);
    *d = 40u + (uint64_t)(uintptr_t)msg;
    (void)ergo_rc_share(d);
    atomic_fetch_add(&ev_live, 1);
    *out = d;
    return (uintptr_t)msg == EV_FINISH ? ERGO_STEP_FINISHED : ERGO_STEP_FAILED;
}

static bool ev_released, ev_owned;

/* An end by a Send of msg: the exit value is the record's until its release. */
static bool ev_end(const ErgoActorSpec *spec, uintptr_t msg, uint32_t kind) {
    ErgoActor *a = ergo_actor_spawn(spec, 0u, 0u);
    CHECK(ergo_actor_send(a, (void *)msg) == ERGO_SEND_OK);
    void *v = NULL;
    bool ok = ergo_actor_wait(a, &v) == kind && v != NULL && *(uint64_t *)v == 40u + msg;
    ok = ok && atomic_load(&ev_live) == 1;
    ergo_actor_release(a);
    return ok && atomic_load(&ev_live) == 0;
}

static void ev_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = ev_step, .capacity = 4u, .drop_out = ev_drop};
    ev_released = ev_end(&spec, EV_FINISH, ERGO_EXIT_FINISHED) && ev_end(&spec, EV_FAIL, ERGO_EXIT_FAILED);
    static const ErgoActorSpec owned = {.step = ev_step, .capacity = 4u, .drop_out = ev_drop, .dup_out = ev_dup};
    ErgoActor *a = ergo_actor_spawn(&owned, 0u, 0u);
    void *ans = NULL;
    bool ok = ergo_actor_ask(a, (void *)EV_FINISH, &ans) == ERGO_SEND_OK && ans != NULL;
    /* The asker's, the record's exit and the record's latest. */
    ok = ok && ergo_rc_count(ans) == 3u;
    if (ans != NULL) {
        ev_drop(ans);
    }
    void *v = NULL;
    ok = ok && ergo_actor_wait(a, &v) == ERGO_EXIT_FINISHED && v != NULL && *(uint64_t *)v == 40u + EV_FINISH;
    ok = ok && atomic_load(&ev_live) == 1;
    ergo_actor_release(a);
    ev_owned = ok && atomic_load(&ev_live) == 0;
}

static void test_exit_value(void) {
    ErgoSchedConfig c = config(1u);
    CHECK(ergo_sched_run(&c, ev_main, NULL, NULL) == 0);
    check_drained("exit_value");
    CHECK(ev_released);
    CHECK(ev_owned);
    if (ev_released) {
        printf("exit_value_is_dropped_at_the_records_release=1\n");
    }
    if (ev_owned) {
        printf("finishing_ask_answer_is_the_askers_own_reference=1\n");
    }
}

/* ---- exit and monitor storms ---- */

/* Groups of 10: actor 0 fails at its message, actors 1..9 are linked to it
   and end Defected (linked); every actor has three monitors, the third
   removed before the end on even actors, and one more added after it. */
enum { STORM_N = 10000u, STORM_GROUP = 10u };

static _Atomic uint32_t storm_told[STORM_N * 4u];
static _Atomic uint32_t storm_kind[STORM_N * 4u];
static ErgoActor *storm_as[STORM_N];
static _Atomic uint32_t storm_total;

static uint32_t fail_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)state;
    *out = msg;
    return ERGO_STEP_FAILED;
}

static uint32_t keep_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)msg;
    (void)out;
    state[0]++;
    return ERGO_STEP_CONTINUE;
}

static void storm_notify(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)value;
    uintptr_t slot = (uintptr_t)ctx;
    CHECK(storm_as[slot / 4u] == ended);
    atomic_store(&storm_kind[slot], kind);
    atomic_fetch_add(&storm_told[slot], 1u);
    atomic_fetch_add(&storm_total, 1u);
}

static void storm_trigger(void *arg) {
    uintptr_t g = (uintptr_t)arg;
    CHECK(ergo_actor_send(storm_as[g * STORM_GROUP], (void *)(g + 1u)) == ERGO_SEND_OK);
}

static void storm_main(void *arg) {
    (void)arg;
    static ErgoActorSpec failer;
    failer = (ErgoActorSpec){.step = fail_step};
    static ErgoActorSpec keeper;
    keeper = (ErgoActorSpec){.step = keep_step};
    static ErgoActorMonitor *third[STORM_N];
    static ErgoActorLink *links[STORM_N];
    for (uint32_t i = 0; i < STORM_N; i++) {
        storm_as[i] = ergo_actor_spawn(i % STORM_GROUP == 0u ? &failer : &keeper, 0u, 0u);
        for (uint32_t j = 0; j < 3u; j++) {
            ErgoActorMonitor *m = ergo_actor_monitor(storm_as[i], storm_notify, (void *)(uintptr_t)(i * 4u + j));
            CHECK(m != NULL);
            if (j == 2u) {
                third[i] = m;
            }
        }
        links[i] = i % STORM_GROUP == 0u ? NULL : ergo_actor_link(storm_as[i - i % STORM_GROUP], storm_as[i]);
    }
    for (uint32_t i = 0; i < STORM_N; i += 2u) {
        CHECK(ergo_actor_demonitor(storm_as[i], third[i]));
    }
    /* Keepers get mail while their group fails. */
    for (uint32_t i = 0; i < STORM_N; i++) {
        if (i % STORM_GROUP != 0u) {
            CHECK(ergo_actor_send(storm_as[i], (void *)1u) == ERGO_SEND_OK);
        }
    }
    ErgoFiber *fs[STORM_N / STORM_GROUP];
    for (uintptr_t g = 0; g < STORM_N / STORM_GROUP; g++) {
        fs[g] = ergo_spawn(storm_trigger, (void *)g);
    }
    for (uint32_t g = 0; g < STORM_N / STORM_GROUP; g++) {
        ergo_join(fs[g]);
    }
    for (uint32_t i = 0; i < STORM_N; i++) {
        void *v = NULL;
        uint32_t k = ergo_actor_wait(storm_as[i], &v);
        uint32_t reason = 9u;
        CHECK(ergo_actor_exit_of(storm_as[i], NULL, &reason) == k);
        if (i % STORM_GROUP == 0u) {
            CHECK(k == ERGO_EXIT_FAILED);
            CHECK((uintptr_t)v == i / STORM_GROUP + 1u);
        } else {
            CHECK(k == ERGO_EXIT_DEFECTED);
            CHECK(reason == ERGO_REASON_LINKED);
        }
        /* A monitor after the end is told at once. */
        CHECK(ergo_actor_monitor(storm_as[i], storm_notify, (void *)(uintptr_t)(i * 4u + 3u)) == NULL);
        CHECK(ergo_actor_send(storm_as[i], (void *)1u) == ERGO_SEND_STOPPED);
        CHECK(!ergo_actor_demonitor(storm_as[i], third[i]));
    }
    /* A wait returns once the actor is dead; its other monitors may still
       be being told, on the fiber that ended it: wait for the last report. */
    while (atomic_load(&storm_total) < STORM_N * 4u - STORM_N / 2u) {
        ergo_yield();
    }
    for (uint32_t i = 0; i < STORM_N; i++) {
        for (uint32_t j = 0; j < 4u; j++) {
            uint32_t want = (j == 2u && i % 2u == 0u) ? 0u : 1u;
            CHECK(atomic_load(&storm_told[i * 4u + j]) == want);
            if (want == 1u) {
                CHECK(atomic_load(&storm_kind[i * 4u + j]) == (i % STORM_GROUP == 0u ? ERGO_EXIT_FAILED : ERGO_EXIT_DEFECTED));
            }
        }
        if (links[i] != NULL) {
            ergo_actor_unlink(links[i]);
        }
    }
    for (uint32_t i = 0; i < STORM_N; i++) {
        ergo_actor_release(storm_as[i]);
    }
}

/* An exit storm: actors that finish after K while eight senders keep
   sending: every accepted message is stepped or dropped, once. */
enum { XS_ACTORS = 200u, XS_K = 50u, XS_SENDERS = 8u, XS_EACH = 100u };

static ErgoActor *xs_as[XS_ACTORS];
static _Atomic uint32_t xs_ok[XS_ACTORS], xs_stepped[XS_ACTORS], xs_dropped[XS_ACTORS];

static uint32_t xs_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    atomic_fetch_add(&xs_stepped[(uintptr_t)msg], 1u);
    *out = NULL;
    return ++state[0] == XS_K ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static void xs_drop(void *msg) {
    atomic_fetch_add(&xs_dropped[(uintptr_t)msg], 1u);
}

static void xs_sender(void *arg) {
    (void)arg;
    for (uint32_t r = 0; r < XS_EACH; r++) {
        for (uintptr_t i = 0; i < XS_ACTORS; i++) {
            if (ergo_actor_send(xs_as[i], (void *)i) == ERGO_SEND_OK) {
                atomic_fetch_add(&xs_ok[i], 1u);
            }
        }
        ergo_yield();
    }
}

static void xs_main(void *arg) {
    (void)arg;
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = xs_step, .drop = xs_drop};
    for (uint32_t i = 0; i < XS_ACTORS; i++) {
        xs_as[i] = ergo_actor_spawn(&spec, 0u, 0u);
        atomic_store(&xs_ok[i], 0u);
        atomic_store(&xs_stepped[i], 0u);
        atomic_store(&xs_dropped[i], 0u);
    }
    ErgoFiber *fs[XS_SENDERS];
    for (uint32_t s = 0; s < XS_SENDERS; s++) {
        fs[s] = ergo_spawn(xs_sender, NULL);
    }
    for (uint32_t s = 0; s < XS_SENDERS; s++) {
        ergo_join(fs[s]);
    }
    for (uint32_t i = 0; i < XS_ACTORS; i++) {
        CHECK(ergo_actor_wait(xs_as[i], NULL) == ERGO_EXIT_FINISHED);
        CHECK(atomic_load(&xs_stepped[i]) == XS_K);
        CHECK(atomic_load(&xs_ok[i]) == atomic_load(&xs_stepped[i]) + atomic_load(&xs_dropped[i]));
        ergo_actor_release(xs_as[i]);
    }
}

static void test_storms(uint32_t workers) {
    memset((void *)storm_told, 0, sizeof storm_told);
    atomic_store(&storm_total, 0u);
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, storm_main, NULL, NULL) == 0);
    c = config(workers);
    CHECK(ergo_sched_run(&c, xs_main, NULL, NULL) == 0);
    check_drained("storms");
}

/* ---- the actor's heap ---- */

static _Atomic uint32_t heap_ok;

static uint32_t heap_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)msg;
    (void)out;
    CHECK(ergo_actor_self() == self);
    uint8_t *p = (uint8_t *)ergo_actor_take_bytes(100u);
    CHECK(p != NULL);
    memset(p, 7, 100u);
    uint8_t *q = (uint8_t *)ergo_actor_take_bytes(5000u);
    CHECK(q != NULL);
    memset(q, 8, 5000u);
    /* Past limit_bytes: refused. */
    CHECK(ergo_actor_take_bytes(1u << 20) == NULL);
    state[0]++;
    atomic_fetch_add(&heap_ok, 1u);
    return state[0] == 3u ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static void heap_main(void *arg) {
    (void)arg;
    CHECK(ergo_actor_self() == NULL);
    CHECK(ergo_actor_take_bytes(8u) == NULL);
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = heap_step, .limit_bytes = 64u * 1024u};
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    for (int i = 0; i < 3; i++) {
        CHECK(ergo_actor_send(a, NULL) == ERGO_SEND_OK);
    }
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_FINISHED);
    ergo_actor_release(a);
}

static void test_heap(void) {
    ErgoSchedConfig c = config(2u);
    CHECK(ergo_sched_run(&c, heap_main, NULL, NULL) == 0);
    CHECK(atomic_load(&heap_ok) == 3u);
    /* The heap is freed whole at the end. */
    check_drained("heap");
}

/* ---- per-drainer turn arena ---- */

enum { TURN_ARENA_TURNS = 10000u, TURN_ARENA_ALLOC_BYTES = 1024u };

static size_t turn_10k_chunks;
static uint64_t turn_10k_turns;
static void *turn_10k_first_ptr;
static ErgoArena *turn_10k_first_arena;

static uint32_t turn_10k_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)msg;
    *out = NULL;
    CHECK(ergo_actor_self() == self);
    ErgoArena *arena = ergo_actor_turn_arena();
    CHECK(arena != NULL);
    if (state[0] == 0u) {
        CHECK(ergo_actor_turn_alloc(16u, 3u) == NULL);
    }
    uint8_t *p = (uint8_t *)ergo_actor_turn_alloc(TURN_ARENA_ALLOC_BYTES, 16u);
    CHECK(p != NULL);
    CHECK(((uintptr_t)p & 15u) == 0u);
    uint8_t pat = (uint8_t)((state[0] + 1u) & 0xffu);
    if (p != NULL) {
        memset(p, pat, TURN_ARENA_ALLOC_BYTES);
        CHECK(p[0] == pat && p[TURN_ARENA_ALLOC_BYTES - 1u] == pat);
    }
    if (state[0] == 0u) {
        turn_10k_first_ptr = p;
        turn_10k_first_arena = arena;
    } else {
        CHECK(arena == turn_10k_first_arena);
        CHECK(p == turn_10k_first_ptr);
    }
    state[0]++;
    if (state[0] == TURN_ARENA_TURNS) {
        turn_10k_chunks = ergo_actor_turn_arena_chunks();
        turn_10k_turns = state[0];
        return ERGO_STEP_FINISHED;
    }
    return ERGO_STEP_CONTINUE;
}

static void turn_10k_main(void *arg) {
    (void)arg;
    CHECK(ergo_actor_turn_arena() == NULL);
    CHECK(ergo_actor_turn_alloc(64u, 16u) == NULL);
    CHECK(ergo_actor_turn_arena_chunks() == 0u);
    static ErgoActorSpec spec;
    /* Every send queued before the first turn: one drainer runs all the
       turns over one arena. A rendezvous empties the mailbox at each take,
       so a later turn may run on another drainer and its arena. */
    spec = (ErgoActorSpec){.step = turn_10k_step, .capacity = TURN_ARENA_TURNS};
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    for (uint32_t i = 0; i < TURN_ARENA_TURNS; i++) {
        CHECK(ergo_actor_send(a, (void *)(uintptr_t)i) == ERGO_SEND_OK);
    }
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_FINISHED);
    ergo_actor_release(a);
}

typedef struct TurnParkAsk {
    uint64_t turn;
    ErgoArena *caller_arena;
} TurnParkAsk;

static ErgoActor *turn_park_callee;
static _Atomic uint32_t turn_park_done;

static uint32_t turn_park_callee_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    TurnParkAsk *req = (TurnParkAsk *)msg;
    ErgoArena *my_arena = ergo_actor_turn_arena();
    CHECK(my_arena != NULL);
    CHECK(my_arena != req->caller_arena);
    uint8_t *scratch = (uint8_t *)ergo_actor_turn_alloc(1536u, 32u);
    CHECK(scratch != NULL);
    CHECK(((uintptr_t)scratch & 31u) == 0u);
    if (scratch != NULL) {
        memset(scratch, 0x5bu, 1536u);
        CHECK(scratch[0] == 0x5bu && scratch[1535] == 0x5bu);
    }
    CHECK(ergo_actor_turn_arena_chunks() == 1u);
    state[0]++;
    *out = (void *)(uintptr_t)(req->turn + 1u);
    return ERGO_STEP_CONTINUE;
}

static uint32_t turn_park_caller_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    *out = NULL;
    uint64_t turn = (uint64_t)(uintptr_t)msg;
    ErgoArena *before = ergo_actor_turn_arena();
    CHECK(before != NULL);
    uint8_t *buf1 = (uint8_t *)ergo_actor_turn_alloc(768u, 16u);
    CHECK(buf1 != NULL);
    uint8_t pat = (uint8_t)(0xa0u ^ (turn & 0x3fu));
    if (buf1 != NULL) {
        memset(buf1, pat, 768u);
    }
    TurnParkAsk req = {.turn = turn, .caller_arena = before};
    void *ans = NULL;
    CHECK(ergo_actor_ask(turn_park_callee, &req, &ans) == ERGO_SEND_OK);
    CHECK(ans == (void *)(uintptr_t)(turn + 1u));
    CHECK(ergo_actor_turn_arena() == before);
    if (buf1 != NULL) {
        for (size_t i = 0; i < 768u; i++) {
            if (buf1[i] != pat) {
                CHECK(buf1[i] == pat);
                break;
            }
        }
    }
    uint8_t *buf2 = (uint8_t *)ergo_actor_turn_alloc(512u, 16u);
    CHECK(buf2 != NULL);
    if (buf2 != NULL) {
        memset(buf2, (uint8_t)~pat, 512u);
        CHECK(buf2[0] == (uint8_t)~pat && buf2[511] == (uint8_t)~pat);
    }
    if (buf1 != NULL) {
        CHECK(buf1[0] == pat && buf1[767] == pat);
    }
    CHECK(ergo_actor_turn_arena_chunks() == 1u);
    state[0]++;
    atomic_fetch_add(&turn_park_done, 1u);
    return state[0] == 16u ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static void turn_park_main(void *arg) {
    (void)arg;
    static ErgoActorSpec callee_spec;
    static ErgoActorSpec caller_spec;
    callee_spec = (ErgoActorSpec){.step = turn_park_callee_step};
    caller_spec = (ErgoActorSpec){.step = turn_park_caller_step};
    turn_park_callee = ergo_actor_spawn(&callee_spec, 0u, 0u);
    ErgoActor *caller = ergo_actor_spawn(&caller_spec, 0u, 0u);
    for (uint32_t i = 0; i < 16u; i++) {
        CHECK(ergo_actor_send(caller, (void *)(uintptr_t)i) == ERGO_SEND_OK);
    }
    CHECK(ergo_actor_wait(caller, NULL) == ERGO_EXIT_FINISHED);
    ergo_actor_stop(turn_park_callee);
    CHECK(ergo_actor_wait(turn_park_callee, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_release(caller);
    ergo_actor_release(turn_park_callee);
    turn_park_callee = NULL;
}

static void test_turn_arena(void) {
    turn_10k_chunks = 0u;
    turn_10k_turns = 0u;
    turn_10k_first_ptr = NULL;
    turn_10k_first_arena = NULL;
    ErgoSchedConfig c1 = config(1u);
    CHECK(ergo_sched_run(&c1, turn_10k_main, NULL, NULL) == 0);
    CHECK(turn_10k_turns == TURN_ARENA_TURNS);
    CHECK(turn_10k_chunks == 1u);
    printf("turn_arena_chunks=%zu turns=%llu\n", turn_10k_chunks, (unsigned long long)turn_10k_turns);
    check_drained("turn_arena_10k");

    atomic_store(&turn_park_done, 0u);
    CHECK(ergo_sched_run(&c1, turn_park_main, NULL, NULL) == 0);
    CHECK(atomic_load(&turn_park_done) == 16u);
    check_drained("turn_arena_park_1w");

    atomic_store(&turn_park_done, 0u);
    ErgoSchedConfig c4 = config(4u);
    CHECK(ergo_sched_run(&c4, turn_park_main, NULL, NULL) == 0);
    CHECK(atomic_load(&turn_park_done) == 16u);
    check_drained("turn_arena_park_4w");
}

/* ---- --script: an actor script of testdata/actor-events ---- */

enum { SC_MAX = 16u, SC_SENDS = 64u };

typedef struct Script {
    int nactors;
    int mode[SC_MAX];
    int capacity;
    int nsenders;
    int nsend[SC_MAX];
    int send[SC_MAX][SC_SENDS];
    int nlinks;
    int link[SC_MAX][2];
    int nearly;
    int early[SC_MAX];
    int nlate;
    int late[SC_MAX];
} Script;

static Script sc;
static bool sc_quiet;

#define say(...)                   \
    do {                           \
        if (!sc_quiet) {           \
            printf(__VA_ARGS__);   \
        }                          \
    } while (0)
static int sc_stepped[SC_MAX];
static ErgoActor *sc_as[SC_MAX];
static ErgoActor *sc_watcher;

/* "c:CAP|a:M,M|s:T.T,T|l:F-S|e:A,A|z:A": the capacity, each actor's mode
   (K > 0 finishes after K messages, 0 runs until a stop or a link, -K
   fails at its K-th, sent by the driver), each sender's targets, the
   links, the monitors before the sends and after the ends. */
static int ints(const char *p, char sep, int *out, int max) {
    int n = 0;
    while (*p != '\0' && *p != '|' && *p != ',' && n < max) {
        out[n++] = (int)strtol(p, (char **)&p, 10);
        if (*p == sep) {
            p++;
        }
    }
    return n;
}

static bool script_parse(const char *t) {
    memset(&sc, 0, sizeof sc);
    while (*t != '\0') {
        char k = t[0];
        if (t[1] != ':') {
            return false;
        }
        t += 2;
        if (k == 'c') {
            sc.capacity = (int)strtol(t, (char **)&t, 10);
        } else if (k == 'a') {
            sc.nactors = ints(t, ',', sc.mode, SC_MAX);
            while (*t != '\0' && *t != '|') {
                t++;
            }
        } else if (k == 's' || k == 'l') {
            while (*t != '\0' && *t != '|') {
                if (k == 's') {
                    int i = sc.nsenders++;
                    sc.nsend[i] = ints(t, '.', sc.send[i], SC_SENDS);
                } else {
                    int i = sc.nlinks++;
                    sc.link[i][0] = (int)strtol(t, (char **)&t, 10);
                    t++;
                    sc.link[i][1] = (int)strtol(t, (char **)&t, 10);
                }
                while (*t != '\0' && *t != '|' && *t != ',') {
                    t++;
                }
                if (*t == ',') {
                    t++;
                }
            }
        } else if (k == 'e' || k == 'z') {
            int *n = k == 'e' ? &sc.nearly : &sc.nlate;
            int *xs = k == 'e' ? sc.early : sc.late;
            *n = ints(t, ',', xs, SC_MAX);
            while (*t != '\0' && *t != '|') {
                t++;
            }
        } else {
            return false;
        }
        if (*t == '|') {
            t++;
        }
    }
    return sc.nactors > 0;
}

static uint32_t sc_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    intptr_t v = (intptr_t)msg;
    int id = (int)state[1];
    *out = NULL;
    if (v < 0) {
        return ERGO_STEP_FAILED;
    }
    say("d %d %d %d\n", id, (int)(v / 1000), (int)(v % 1000));
    sc_stepped[id]++;
    state[0]++;
    return sc.mode[id] > 0 && (int)state[0] == sc.mode[id] ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static uint32_t sc_watch_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    intptr_t v = (intptr_t)msg;
    *out = NULL;
    say("m %d %d\n", (int)(v / 10), (int)(v % 10));
    state[0]++;
    return (int)state[0] == sc.nearly + sc.nlate ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static void sc_notify(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)ended;
    (void)value;
    intptr_t id = (intptr_t)ctx;
    (void)ergo_actor_send(sc_watcher, (void *)(id * 10 + (intptr_t)kind));
}

static void sc_sender(void *arg) {
    int s = (int)(intptr_t)arg;
    for (int j = 0; j < sc.nsend[s]; j++) {
        CHECK(ergo_actor_send(sc_as[sc.send[s][j]], (void *)(intptr_t)(s * 1000 + j)) == ERGO_SEND_OK);
        ergo_yield();
    }
}

static void sc_exit(int i) {
    uint32_t reason = 0u;
    uint32_t k = ergo_actor_wait(sc_as[i], NULL);
    (void)ergo_actor_exit_of(sc_as[i], NULL, &reason);
    say("x %d %u %u\n", i, k, reason);
}

static bool sc_linked(int i) {
    for (int l = 0; l < sc.nlinks; l++) {
        if (sc.link[l][1] == i) {
            return true;
        }
    }
    return false;
}

static void sc_main(void *arg) {
    (void)arg;
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = sc_step, .capacity = (uint32_t)sc.capacity};
    static ErgoActorSpec wspec;
    wspec = (ErgoActorSpec){.step = sc_watch_step, .capacity = (uint32_t)sc.capacity};
    for (int i = 0; i < sc.nactors; i++) {
        sc_as[i] = ergo_actor_spawn(&spec, 0u, (uint64_t)i);
    }
    sc_watcher = sc.nearly + sc.nlate > 0 ? ergo_actor_spawn(&wspec, 0u, 0u) : NULL;
    ErgoActorLink *ls[SC_MAX];
    for (int l = 0; l < sc.nlinks; l++) {
        ls[l] = ergo_actor_link(sc_as[sc.link[l][0]], sc_as[sc.link[l][1]]);
    }
    for (int j = 0; j < sc.nearly; j++) {
        (void)ergo_actor_monitor(sc_as[sc.early[j]], sc_notify, (void *)(intptr_t)sc.early[j]);
    }
    ErgoFiber *fs[SC_MAX];
    for (int s = 0; s < sc.nsenders; s++) {
        fs[s] = ergo_spawn(sc_sender, (void *)(intptr_t)s);
    }
    for (int s = 0; s < sc.nsenders; s++) {
        ergo_join(fs[s]);
    }
    /* What each actor stepped before a fail, a link or a stop ends it (the
       Go route's State waits for every admitted message). */
    for (int i = 0; i < sc.nactors; i++) {
        if (sc.mode[i] <= 0) {
            int quota = 0;
            for (int s = 0; s < sc.nsenders; s++) {
                for (int j = 0; j < sc.nsend[s]; j++) {
                    quota += sc.send[s][j] == i;
                }
            }
            while (sc_stepped[i] < quota) {
                ergo_yield();
            }
            say("q %d %d\n", i, sc_stepped[i]);
        }
    }
    for (int i = 0; i < sc.nactors; i++) {
        if (sc.mode[i] < 0) {
            CHECK(ergo_actor_send(sc_as[i], (void *)(intptr_t)-1) == ERGO_SEND_OK);
            sc_exit(i);
        }
    }
    for (int i = 0; i < sc.nactors; i++) {
        if (sc.mode[i] == 0 && sc_linked(i)) {
            sc_exit(i);
        }
    }
    for (int i = 0; i < sc.nactors; i++) {
        if (sc.mode[i] == 0 && !sc_linked(i)) {
            ergo_actor_stop(sc_as[i]);
            sc_exit(i);
        }
    }
    for (int i = 0; i < sc.nactors; i++) {
        if (sc.mode[i] > 0) {
            sc_exit(i);
        }
    }
    for (int j = 0; j < sc.nlate; j++) {
        (void)ergo_actor_monitor(sc_as[sc.late[j]], sc_notify, (void *)(intptr_t)sc.late[j]);
    }
    if (sc_watcher != NULL) {
        CHECK(ergo_actor_wait(sc_watcher, NULL) == ERGO_EXIT_FINISHED);
        ergo_actor_release(sc_watcher);
    }
    for (int i = 0; i < sc.nactors; i++) {
        say("s %d %u\n", i, ergo_actor_send(sc_as[i], (void *)(intptr_t)7));
    }
    for (int l = 0; l < sc.nlinks; l++) {
        ergo_actor_unlink(ls[l]);
    }
    for (int i = 0; i < sc.nactors; i++) {
        ergo_actor_release(sc_as[i]);
    }
}

static int run_script(const char *text, uint64_t seed) {
    memset(sc_stepped, 0, sizeof sc_stepped);
    if (!script_parse(text)) {
        fprintf(stderr, "actor_test: bad script %s\n", text);
        return 2;
    }
    ErgoSchedConfig c = config(1u);
    c.deterministic = true;
    c.seed = seed;
    CHECK(ergo_sched_run(&c, sc_main, NULL, NULL) == 0);
    fflush(stdout);
    check_drained("script");
    return atomic_load(&failures) != 0;
}

/* The bug the agreement found (seed 2): an actor's end parks its drainer
   on a full watcher, the drainer started for the watcher takes another
   ending actor and parks too, and the watcher waits for a drainer forever;
   a drainer that parks while actors wait now starts another. */
static void test_parked_drainers(void) {
    sc_quiet = true;
    for (uint64_t seed = 1; seed <= 8; seed++) {
        CHECK(run_script("c:1|a:4,4,3|s:0.2.0.1.0.1.2.1.1.0.2|l:|e:0,1,2|z:0", seed) == 0);
    }
    sc_quiet = false;
}

/* ---- --bench ---- */

static uint64_t bench_n;

static uint32_t stream_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    *out = NULL;
    state[0] += (uintptr_t)msg;
    return ++state[1] == bench_n ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static void stream_main(void *arg) {
    (void)arg;
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = stream_step};
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    for (uint64_t i = 0; i < bench_n; i++) {
        (void)ergo_actor_send(a, (void *)1u);
        if ((i & 63u) == 63u) {
            ergo_yield();
        }
    }
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_FINISHED);
    ergo_actor_release(a);
}

static void spawn_main(void *arg) {
    (void)arg;
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = finish_now};
    for (uint64_t i = 0; i < bench_n; i++) {
        ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
        (void)ergo_actor_send(a, NULL);
        CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_FINISHED);
        ergo_actor_release(a);
    }
}

static int run_bench(const char *what, uint64_t n) {
    bench_n = n;
    ErgoSchedConfig c = config(1u);
    if (strcmp(what, "hop") == 0) {
        ring_n = 1000u;
        ring_hops = n;
        CHECK(ergo_sched_run(&c, ring_main, NULL, NULL) == 0);
    } else if (strcmp(what, "stream") == 0) {
        CHECK(ergo_sched_run(&c, stream_main, NULL, NULL) == 0);
    } else if (strcmp(what, "spawn") == 0) {
        CHECK(ergo_sched_run(&c, spawn_main, NULL, NULL) == 0);
    } else {
        return surface_bench(what, n);
    }
    return atomic_load(&failures) != 0;
}

int main(int argc, char **argv) {
    setvbuf(stdout, NULL, _IOFBF, 1 << 16);
    if (argc >= 3 && strcmp(argv[1], "--script") == 0) {
        return run_script(argv[2], argc >= 4 ? strtoull(argv[3], NULL, 10) : 1u);
    }
    if (argc == 2 && strcmp(argv[1], "--surface") == 0) {
        setvbuf(stdout, NULL, _IOLBF, 0);
        surface_tests();
        return atomic_load(&failures) != 0;
    }
    if (argc >= 2 && strcmp(argv[1], "--play2") == 0) {
        return run_play(argc, argv);
    }
    if (argc == 3 && (strcmp(argv[1], "--conform-sup") == 0 || strcmp(argv[1], "--conform-shut") == 0)) {
        return run_conform(argv[1], strtoull(argv[2], NULL, 10));
    }
    if (argc == 4 && strcmp(argv[1], "--bench") == 0) {
        return run_bench(argv[2], strtoull(argv[3], NULL, 10));
    }
    if (argc == 3 && strcmp(argv[1], "--density") == 0) {
        run_density((uint32_t)strtoul(argv[2], NULL, 10), 1u);
        printf("%.1f %.1f %.1f\n", density_counted, density_mapped, density_rss);
        return atomic_load(&failures) != 0;
    }
    setvbuf(stdout, NULL, _IOLBF, 0);
#ifndef ERGO_TSAN
    /* One worker: no thread to race. TSan holds about 1 GiB over 425,000
       scheduler runs, past the bound. */
    test_model_schedules();
#endif
    test_heap();
    test_turn_arena();
    test_parked_drainers();
    test_ring(1u);
    test_ring(4u);
    test_fan_in(1u, 0u, ERGO_ACTOR_UNBOUNDED);
    test_fan_in(4u, 0u, ERGO_ACTOR_UNBOUNDED);
    test_fan_in(4u, 0u, 0u);
    test_fan_in(4u, 8u, 0u);
    test_rendezvous();
    test_after_defect();
    test_dropped();
    test_state_read_owned();
    test_latest_and_version();
    test_exit_value();
    test_storms(1u);
    test_storms(4u);
    uint32_t million = 1000000u;
#ifdef ERGO_TSAN
    /* TSan keeps about 4 KiB of sync state per actor: 1,000,000 pass the
       2 GiB bound. */
    million = 100000u;
#endif
    test_million(1000u, 1u);
    test_million(10000u, 4u);
    test_million(million, 1u);
    test_million(million, 4u);
    surface_tests();
    if (atomic_load(&failures) != 0) {
        fprintf(stderr, "actor_test: %d check(s) failed\n", atomic_load(&failures));
        return 1;
    }
    printf("actor_test: all checks passed\n");
    return 0;
}
