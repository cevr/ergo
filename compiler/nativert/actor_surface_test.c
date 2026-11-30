#define _GNU_SOURCE
#include <stdlib.h>
#include <string.h>

#include "actor_test.h"
#include "fiber.h"

/* The actors' surface beyond a send (NB-5A r5): the fair bounded mailbox,
   Ask, a live State, Drain, an entry's timer (After) and work (Work),
   Feed, supervision (rule 16) and supervisors (std actor's
   DynamicSupervisor). Every wait for an effect sleeps on the scheduler's
   clock, which is virtual in the deterministic mode: no test waits on
   real time. */

static ErgoSchedConfig det(uint64_t seed) {
    ErgoSchedConfig c = config(1u);
    c.deterministic = true;
    c.seed = seed;
    return c;
}

/* Waits on the scheduler's clock until *p == want (or a bound of looks,
   which only names a hung test). */
static void await_eq(_Atomic int *p, int want) {
    for (int i = 0; i < 1000000 && atomic_load(p) != want; i++) {
        (void)ergo_sleep(1000u);
    }
    CHECK(atomic_load(p) == want);
}

/* ---- the fair bounded mailbox (models/mailbox, Admission) ---- */

enum { F_HOLD = 1, F_X = 2, F_A = 3, F_B = 4 };
static _Atomic int fair_held, fair_released, fair_order[8], fair_n;
static ErgoActor *fair_a;
static ErgoFiber *_Atomic fair_fb;

static void fair_send(void *arg);

static uint32_t fair_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)state;
    (void)out;
    int m = (int)(intptr_t)msg;
    if (m == F_HOLD) {
        atomic_store(&fair_held, 1);
        while (atomic_load(&fair_released) == 0) {
            ergo_yield();
        }
    }
    if (m == F_X) {
        /* X's slot is free now, and A waits for it: B's send comes after. */
        atomic_store(&fair_fb, ergo_spawn(fair_send, (void *)F_B));
    }
    fair_order[atomic_fetch_add(&fair_n, 1)] = m;
    return ERGO_STEP_CONTINUE;
}

static void fair_send(void *arg) {
    CHECK(ergo_actor_send(fair_a, arg) == ERGO_SEND_OK);
}

/* A is parked on the full mailbox before B begins its send, which the
   step of X starts once X's slot is free: A is stepped first, whichever
   way A's wake and B's send interleave (a sender woken to retry for the
   slot loses it to B in some of them). */
static void fair_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = fair_step, .capacity = 1u};
    atomic_store(&fair_held, 0);
    atomic_store(&fair_released, 0);
    atomic_store(&fair_n, 0);
    fair_a = ergo_actor_spawn(&spec, 0u, 0u);
    CHECK(ergo_actor_send(fair_a, (void *)F_HOLD) == ERGO_SEND_OK);
    while (atomic_load(&fair_held) == 0) {
        ergo_yield();
    }
    CHECK(ergo_actor_send(fair_a, (void *)F_X) == ERGO_SEND_OK);
    ErgoFiber *fa = ergo_spawn(fair_send, (void *)F_A);
    while (ergo_actor_senders_waiting(fair_a) == 0u) {
        ergo_yield();
    }
    atomic_store(&fair_released, 1);
    ergo_join(fa);
    while (atomic_load(&fair_n) < 4) {
        ergo_yield();
    }
    ergo_join(atomic_load(&fair_fb));
    CHECK(fair_order[2] == F_A && fair_order[3] == F_B);
    ergo_actor_stop(fair_a);
    (void)ergo_actor_wait(fair_a, NULL);
    ergo_actor_release(fair_a);
}

static void test_fair(void) {
    for (uint64_t seed = 1; seed <= 400u; seed++) {
        ErgoSchedConfig c = det(seed);
        CHECK(ergo_sched_run(&c, fair_main, NULL, NULL) == 0);
    }
    ErgoSchedConfig c = config(4u);
    for (int i = 0; i < 50; i++) {
        CHECK(ergo_sched_run(&c, fair_main, NULL, NULL) == 0);
    }
    check_drained("fair");
}

/* ---- Ask, State and Drain ---- */

enum { A_FAIL = -1, A_DONE = -2, A_HOLD = -3 };
static _Atomic int ask_released;

static uint32_t ask_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    intptr_t m = (intptr_t)msg;
    if (m == A_FAIL) {
        *out = (void *)77;
        return ERGO_STEP_FAILED;
    }
    if (m == A_DONE) {
        *out = (void *)99;
        return ERGO_STEP_FINISHED;
    }
    if (m == A_HOLD) {
        while (atomic_load(&ask_released) == 0) {
            (void)ergo_sleep(1000u);
        }
        return ERGO_STEP_CONTINUE;
    }
    state[0] += (uint64_t)m;
    *out = (void *)(uintptr_t)state[0];
    return ERGO_STEP_CONTINUE;
}

static _Atomic int ask_dropped;

static void ask_drop(void *msg) {
    (void)msg;
    atomic_fetch_add(&ask_dropped, 1);
}

static const ErgoActorSpec ask_spec = {.step = ask_step, .drop = ask_drop};

static ErgoActor *ask_late_a;
static _Atomic int ask_late_status = -1;

static void ask_late(void *arg) {
    (void)arg;
    void *v = NULL;
    atomic_store(&ask_late_status, (int)ergo_actor_ask(ask_late_a, (void *)5, &v));
}

static void ask_main(void *arg) {
    (void)arg;
    ErgoActor *a = ergo_actor_spawn(&ask_spec, 0u, 0u);
    void *v = NULL;
    CHECK(ergo_actor_ask(a, (void *)5, &v) == ERGO_SEND_OK && (uintptr_t)v == 5u);
    CHECK(ergo_actor_ask(a, (void *)3, &v) == ERGO_SEND_OK && (uintptr_t)v == 8u);
    /* A failed step is the asker's failure; the actor goes on. */
    CHECK(ergo_actor_ask(a, (void *)A_FAIL, &v) == ERGO_SEND_FAILED && (uintptr_t)v == 77u);
    CHECK(ergo_actor_send(a, (void *)2) == ERGO_SEND_OK);
    uint64_t st[2] = {0, 0};
    CHECK(ergo_actor_live_state(a, st) == ERGO_SEND_OK && st[0] == 10u);
    CHECK(ergo_actor_ask(a, (void *)A_DONE, &v) == ERGO_SEND_OK && (uintptr_t)v == 99u);
    CHECK(ergo_actor_exit_of(a, &v, NULL) == ERGO_EXIT_FINISHED && (uintptr_t)v == 99u);
    atomic_store(&ask_dropped, 0);
    CHECK(ergo_actor_ask(a, (void *)1, &v) == ERGO_SEND_STOPPED);
    CHECK(atomic_load(&ask_dropped) == 1);
    CHECK(ergo_actor_live_state(a, st) == ERGO_SEND_STOPPED && st[0] == 10u);
    ergo_actor_release(a);

    /* An Ask queued behind a step when a stop comes is answered Stopped. */
    atomic_store(&ask_released, 0);
    a = ergo_actor_spawn(&ask_spec, 0u, 0u);
    ask_late_a = a;
    CHECK(ergo_actor_send(a, (void *)A_HOLD) == ERGO_SEND_OK);
    ErgoFiber *f = ergo_spawn(ask_late, NULL);
    while (atomic_load(&ask_late_status) == -1 && ergo_actor_exit_of(a, NULL, NULL) == ERGO_EXIT_NONE) {
        (void)ergo_sleep(1000u);
        if (ergo_actor_senders_waiting(a) == 0u) {
            break;
        }
    }
    (void)ergo_sleep(5000u);
    ergo_actor_stop(a);
    atomic_store(&ask_released, 1);
    ergo_join(f);
    CHECK(atomic_load(&ask_late_status) == ERGO_SEND_STOPPED);
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_release(a);
    atomic_store(&ask_late_status, -1);

    /* Drain steps what was queued before it, then ends Halted. */
    a = ergo_actor_spawn(&ask_spec, 0u, 0u);
    for (int i = 1; i <= 50; i++) {
        CHECK(ergo_actor_send(a, (void *)(intptr_t)i) == ERGO_SEND_OK);
    }
    CHECK(ergo_actor_drain(a, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_state(a, st);
    CHECK(st[0] == 1275u);
    CHECK(ergo_actor_send(a, (void *)1) == ERGO_SEND_STOPPED);
    ergo_actor_release(a);
    /* A Done among them ends it there; an idle one ends at once. */
    a = ergo_actor_spawn(&ask_spec, 0u, 0u);
    CHECK(ergo_actor_send(a, (void *)1) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)A_DONE) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)1) == ERGO_SEND_OK);
    CHECK(ergo_actor_drain(a, NULL) == ERGO_EXIT_FINISHED);
    ergo_actor_state(a, st);
    CHECK(st[0] == 1u);
    ergo_actor_release(a);
    a = ergo_actor_spawn(&ask_spec, 0u, 0u);
    CHECK(ergo_actor_drain(a, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_release(a);
}

/* Many askers on four workers: each one's answers grow. */
static ErgoActor *askers_a;

static void asker(void *arg) {
    (void)arg;
    uintptr_t last = 0u;
    for (int i = 0; i < 2000; i++) {
        void *v = NULL;
        CHECK(ergo_actor_ask(askers_a, (void *)1, &v) == ERGO_SEND_OK);
        CHECK((uintptr_t)v > last);
        last = (uintptr_t)v;
    }
}

static void askers_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = ask_step, .capacity = 4u};
    askers_a = ergo_actor_spawn(&spec, 0u, 0u);
    ErgoFiber *fs[8];
    for (int i = 0; i < 8; i++) {
        fs[i] = ergo_spawn(asker, NULL);
    }
    for (int i = 0; i < 8; i++) {
        ergo_join(fs[i]);
    }
    uint64_t st[2];
    CHECK(ergo_actor_live_state(askers_a, st) == ERGO_SEND_OK && st[0] == 16000u);
    CHECK(ergo_actor_drain(askers_a, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_release(askers_a);
}

static void test_ask(void) {
    for (uint64_t seed = 1; seed <= 20u; seed++) {
        ErgoSchedConfig c = det(seed);
        CHECK(ergo_sched_run(&c, ask_main, NULL, NULL) == 0);
    }
    ErgoSchedConfig c = config(4u);
    CHECK(ergo_sched_run(&c, ask_main, NULL, NULL) == 0);
    CHECK(ergo_sched_run(&c, askers_main, NULL, NULL) == 0);
    check_drained("ask");
}

/* ---- an entry's timer (After) and work (Work) ---- */

enum { T_ENTER1 = 1, T_ENTER0 = 2, T_STAY = 3, T_TICK = 4, T_WORK = 5, T_ENTER3 = 6, T_ENTER4 = 7 };
static _Atomic int timer_fired, work_seen;

/* state[0]: the entry (1 arms a timer of 1,000 ns and starts a work of 5
   sends; 3 starts a work that defects; 4 a work that sends until it is
   stopped). */
static uint32_t entry_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)out;
    switch ((int)(intptr_t)msg) {
    case T_ENTER1:
        state[0] = 1u;
        return ERGO_STEP_ENTERED;
    case T_ENTER0:
        state[0] = 0u;
        return ERGO_STEP_ENTERED;
    case T_ENTER3:
        state[0] = 3u;
        return ERGO_STEP_ENTERED;
    case T_ENTER4:
        state[0] = 4u;
        return ERGO_STEP_ENTERED;
    case T_TICK:
        atomic_fetch_add(&timer_fired, 1);
        state[0] = 2u;
        return ERGO_STEP_ENTERED;
    case T_WORK:
        atomic_fetch_add(&work_seen, 1);
        state[1]++;
        return ERGO_STEP_CONTINUE;
    default:
        return ERGO_STEP_CONTINUE;
    }
}

static int64_t entry_after(const uint64_t state[2], void **signal) {
    if (state[0] != 1u) {
        return ERGO_NO_TIMER;
    }
    *signal = (void *)(intptr_t)T_TICK;
    return 1000;
}

static void *entry_work_of(const uint64_t state[2]) {
    return state[0] == 1u || state[0] == 3u || state[0] == 4u ? (void *)(uintptr_t)state[0] : NULL;
}

static uint32_t entry_work(ErgoActorWork *w, void *env) {
    uintptr_t k = (uintptr_t)env;
    if (k == 3u) {
        return ERGO_STEP_DEFECTED;
    }
    for (int i = 0; k == 4u || i < 5; i++) {
        if (ergo_actor_work_send(w, (void *)(intptr_t)T_WORK) != ERGO_SEND_OK) {
            break;
        }
        (void)ergo_sleep(100u);
    }
    return 0u;
}

static const ErgoActorSpec entry_spec = {
    .step = entry_step, .after = entry_after, .work_of = entry_work_of, .work_run = entry_work};
static const ErgoActorSpec entry_bounded = {
    .step = entry_step, .capacity = 1u, .after = entry_after, .work_of = entry_work_of, .work_run = entry_work};

static bool entry_det;

static void entry_main(void *arg) {
    const ErgoActorSpec *spec = (const ErgoActorSpec *)arg;
    atomic_store(&timer_fired, 0);
    atomic_store(&work_seen, 0);
    ErgoActor *a = ergo_actor_spawn(spec, 0u, 0u);
    uint64_t st[2];
    /* The timer fires in its entry, and the work's 5 sends are stepped. */
    CHECK(ergo_actor_send(a, (void *)T_ENTER1) == ERGO_SEND_OK);
    await_eq(&timer_fired, 1);
    CHECK(ergo_actor_live_state(a, st) == ERGO_SEND_OK && st[0] == 2u);
    (void)ergo_sleep(100000u);
    CHECK(atomic_load(&timer_fired) == 1);
    /* A new entry before the deadline: the old timer is stale. On real
       time the 1,000 ns may pass between the two sends, so only the
       deterministic mode (whose clock stands while a fiber runs) checks. */
    atomic_store(&timer_fired, 0);
    CHECK(ergo_actor_send(a, (void *)T_ENTER1) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)T_ENTER0) == ERGO_SEND_OK);
    CHECK(ergo_actor_live_state(a, st) == ERGO_SEND_OK);
    (void)ergo_sleep(100000u);
    CHECK(!entry_det || (atomic_load(&timer_fired) == 0 && st[0] == 0u));
    atomic_store(&timer_fired, 0);
    /* A Stay keeps the entry, its timer and its work. */
    CHECK(ergo_actor_send(a, (void *)T_ENTER1) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)T_STAY) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)T_STAY) == ERGO_SEND_OK);
    await_eq(&timer_fired, 1);
    /* A work sending until it is stopped: once the next entry opens, no
       signal of it is stepped. */
    CHECK(ergo_actor_send(a, (void *)T_ENTER4) == ERGO_SEND_OK);
    (void)ergo_sleep(5000u);
    CHECK(ergo_actor_send(a, (void *)T_ENTER0) == ERGO_SEND_OK);
    CHECK(ergo_actor_live_state(a, st) == ERGO_SEND_OK && st[0] == 0u);
    int seen = atomic_load(&work_seen);
    (void)ergo_sleep(100000u);
    CHECK(atomic_load(&work_seen) == seen);
    /* A stop with a work running ends it Halted. */
    CHECK(ergo_actor_send(a, (void *)T_ENTER4) == ERGO_SEND_OK);
    (void)ergo_sleep(3000u);
    ergo_actor_stop(a);
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_release(a);
    /* A work's defect ends the actor Defected. */
    a = ergo_actor_spawn(spec, 0u, 0u);
    CHECK(ergo_actor_send(a, (void *)T_ENTER3) == ERGO_SEND_OK);
    uint32_t reason = 0u;
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_DEFECTED);
    (void)ergo_actor_exit_of(a, NULL, &reason);
    CHECK(reason == ERGO_REASON_WORK);
    ergo_actor_release(a);
}

static void test_entries(void) {
    entry_det = true;
    for (uint64_t seed = 1; seed <= 20u; seed++) {
        ErgoSchedConfig c = det(seed);
        CHECK(ergo_sched_run(&c, entry_main, (void *)&entry_spec, NULL) == 0);
        CHECK(ergo_sched_run(&c, entry_main, (void *)&entry_bounded, NULL) == 0);
    }
    entry_det = false;
    ErgoSchedConfig c = config(4u);
    CHECK(ergo_sched_run(&c, entry_main, (void *)&entry_spec, NULL) == 0);
    CHECK(ergo_sched_run(&c, entry_main, (void *)&entry_bounded, NULL) == 0);
    check_drained("entries");
}

/* ---- Feed ---- */

enum { FEED_N = 200 };
static _Atomic int feed_last;

static uint32_t feed_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)out;
    intptr_t m = (intptr_t)msg;
    if (m > 0) {
        /* One source's order is kept. */
        CHECK(m == (intptr_t)state[0] + 1);
        state[0] = (uint64_t)m;
        atomic_store(&feed_last, (int)m);
    }
    return ERGO_STEP_CONTINUE;
}

static uint32_t feed_source(ErgoActor *a, void *env) {
    intptr_t n = (intptr_t)env;
    if (n < 0) {
        return ERGO_STEP_DEFECTED;
    }
    for (intptr_t i = 1; n == 0 || i <= n; i++) {
        if (ergo_actor_send(a, (void *)i) != ERGO_SEND_OK) {
            break;
        }
    }
    return 0u;
}

static _Atomic int feed_envs_dropped;

static void feed_drop_env(void *env) {
    (void)env;
    atomic_fetch_add(&feed_envs_dropped, 1);
}

static void feed_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = feed_step, .capacity = 8u};
    atomic_store(&feed_last, 0);
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    CHECK(ergo_actor_feed(a, feed_source, (void *)(intptr_t)FEED_N, feed_drop_env) == ERGO_SEND_OK);
    await_eq(&feed_last, FEED_N);
    ergo_actor_stop(a);
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_HALTED);
    CHECK(ergo_actor_feed(a, feed_source, (void *)1, feed_drop_env) == ERGO_SEND_STOPPED);
    ergo_actor_release(a);
    /* A source that runs until the end ends with the actor. It never
       sleeps, so the deterministic clock stands: the driver yields. */
    atomic_store(&feed_last, 0);
    a = ergo_actor_spawn(&spec, 0u, 0u);
    CHECK(ergo_actor_feed(a, feed_source, (void *)0, feed_drop_env) == ERGO_SEND_OK);
    while (atomic_load(&feed_last) < 50) {
        ergo_yield();
    }
    ergo_actor_stop(a);
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_release(a);
    /* A source's defect ends the actor Defected. */
    a = ergo_actor_spawn(&spec, 0u, 0u);
    CHECK(ergo_actor_feed(a, feed_source, (void *)-1, feed_drop_env) == ERGO_SEND_OK);
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_DEFECTED);
    ergo_actor_release(a);
}

static void test_feed(void) {
    for (uint64_t seed = 1; seed <= 20u; seed++) {
        ErgoSchedConfig c = det(seed);
        CHECK(ergo_sched_run(&c, feed_main, NULL, NULL) == 0);
    }
    ErgoSchedConfig c = config(4u);
    CHECK(ergo_sched_run(&c, feed_main, NULL, NULL) == 0);
    check_drained("feed");
}

/* ---- supervision (rule 16) ---- */

enum { S_DIE = -1, S_HOLD = -2 };

typedef struct Decider {
    _Atomic int calls;
    int limit;
    int64_t wait;
    _Atomic int fresh_fails;
} Decider;

static uint32_t sv_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    intptr_t m = (intptr_t)msg;
    if (m == S_DIE) {
        return ERGO_STEP_DEFECTED;
    }
    state[0] += (uint64_t)m;
    *out = (void *)(uintptr_t)state[0];
    return ERGO_STEP_CONTINUE;
}

static Decider *sv_decider;

static int64_t sv_decide(void *ctx, ErgoActor *self) {
    (void)self;
    Decider *d = (Decider *)ctx;
    return atomic_fetch_add(&d->calls, 1) < d->limit ? d->wait : -1;
}

/* The fresh state: 0, and in state[1] one more incarnation; it defects
   while fresh_fails is above 0 (a crash during the restart). */
static uint32_t sv_fresh(ErgoActor *self, uint64_t state[2]) {
    (void)self;
    if (atomic_load(&sv_decider->fresh_fails) > 0) {
        atomic_fetch_sub(&sv_decider->fresh_fails, 1);
        return 1u;
    }
    state[0] = 0u;
    state[1]++;
    return 0u;
}

static const ErgoActorSpec sv_spec = {.step = sv_step, .fresh = sv_fresh, .decide = sv_decide};

static void sv_main(void *arg) {
    int64_t wait = (int64_t)(intptr_t)arg;
    Decider d = {.limit = 3, .wait = wait};
    sv_decider = &d;
    ErgoActor *a = ergo_actor_supervise(&sv_spec, 0u, 0u, &d);
    uint64_t st[2];
    void *v = NULL;
    CHECK(ergo_actor_send(a, (void *)4) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)S_DIE) == ERGO_SEND_OK);
    /* What was queued behind the crash is dropped with it: ask after. */
    while (ergo_actor_restarts(a) == 0u) {
        (void)ergo_sleep(100u);
    }
    CHECK(ergo_actor_ask(a, (void *)1, &v) == ERGO_SEND_OK && (uintptr_t)v == 1u);
    CHECK(ergo_actor_restarts(a) == 1u && ergo_actor_live_state(a, st) == ERGO_SEND_OK && st[1] == 1u);
    /* An Ask whose step defects is answered Stopped; the actor restarts. */
    CHECK(ergo_actor_ask(a, (void *)S_DIE, &v) == ERGO_SEND_STOPPED);
    CHECK(ergo_actor_live_state(a, st) == ERGO_SEND_OK && st[0] == 0u && st[1] == 2u);
    /* A crash during the restart is one more crash for decide. */
    atomic_store(&d.fresh_fails, 1);
    CHECK(ergo_actor_send(a, (void *)S_DIE) == ERGO_SEND_OK);
    uint32_t reason = 0u;
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_DEFECTED);
    (void)ergo_actor_exit_of(a, NULL, &reason);
    /* decide said yes three times (the third restart's fresh defected),
       then no. */
    CHECK(atomic_load(&d.calls) == 4 && ergo_actor_restarts(a) == 3u && reason == ERGO_REASON_FRESH);
    ergo_actor_release(a);
    /* A stop during the backoff ends it Halted. */
    if (wait > 0) {
        Decider d2 = {.limit = 3, .wait = wait * 100};
        sv_decider = &d2;
        a = ergo_actor_supervise(&sv_spec, 0u, 0u, &d2);
        CHECK(ergo_actor_send(a, (void *)S_DIE) == ERGO_SEND_OK);
        while (atomic_load(&d2.calls) == 0) {
            (void)ergo_sleep(100u);
        }
        ergo_actor_stop(a);
        CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_HALTED);
        CHECK(ergo_actor_restarts(a) == 0u);
        ergo_actor_release(a);
    }
}

static void test_supervise(void) {
    for (uint64_t seed = 1; seed <= 20u; seed++) {
        ErgoSchedConfig c = det(seed);
        CHECK(ergo_sched_run(&c, sv_main, (void *)0, NULL) == 0);
        CHECK(ergo_sched_run(&c, sv_main, (void *)(intptr_t)1000, NULL) == 0);
    }
    ErgoSchedConfig c = config(4u);
    CHECK(ergo_sched_run(&c, sv_main, (void *)0, NULL) == 0);
    check_drained("supervise");
}

/* ---- supervisors ---- */

enum { C_DIE = -1, C_FAIL = -2, C_DONE = -3 };

typedef struct Slot {
    _Atomic int starts;
    int fail_at;
    _Atomic(ErgoActor *) cur;
} Slot;

static uint32_t child_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)out;
    switch ((intptr_t)msg) {
    case C_DIE:
        return ERGO_STEP_DEFECTED;
    case C_FAIL:
        return ERGO_STEP_FAILED;
    case C_DONE:
        return ERGO_STEP_FINISHED;
    default:
        state[0]++;
        return ERGO_STEP_CONTINUE;
    }
}

static const ErgoActorSpec child_spec = {.step = child_step};

/* The registry the driver sends through: each start puts its actor in the
   slot (one more reference). */
static ErgoActor *child_start(void *env) {
    Slot *s = (Slot *)env;
    int n = atomic_fetch_add(&s->starts, 1) + 1;
    if (s->fail_at != 0 && n == s->fail_at) {
        return NULL;
    }
    ErgoActor *a = ergo_actor_spawn(&child_spec, 0u, 0u);
    ergo_actor_retain(a);
    ErgoActor *old = atomic_exchange(&s->cur, a);
    if (old != NULL) {
        ergo_actor_release(old);
    }
    return a;
}

static void slot_free(Slot *s) {
    ErgoActor *a = atomic_exchange(&s->cur, NULL);
    if (a != NULL) {
        ergo_actor_release(a);
    }
}

/* Ends the slot's child with msg, and waits until the supervisor has
   answered its exit: a restart, a removal, or its own end. */
static void child_end(ErgoSup *sup, Slot *s, uint64_t id, intptr_t msg) {
    uint32_t before = ergo_sup_restarts_of(sup, id);
    ErgoActor *a = atomic_load(&s->cur);
    ergo_actor_retain(a);
    CHECK(ergo_actor_send(a, (void *)msg) == ERGO_SEND_OK);
    (void)ergo_actor_wait(a, NULL);
    ergo_actor_release(a);
    for (int i = 0; i < 1000000; i++) {
        if (ergo_actor_exit_of(ergo_sup_actor(sup), NULL, NULL) != ERGO_EXIT_NONE) {
            return;
        }
        if (ergo_sup_restarts_of(sup, id) > before) {
            return;
        }
        uint64_t ids[16];
        uint32_t n = ergo_sup_children(sup, ids, 16u);
        bool there = false;
        for (uint32_t k = 0; k < n && k < 16u; k++) {
            there = there || ids[k] == id;
        }
        if (!there) {
            return;
        }
        (void)ergo_sleep(1000u);
    }
    CHECK(false);
}

static int64_t sup_backoff(void *ctx, uint32_t n, uint64_t since) {
    (void)ctx;
    (void)n;
    (void)since;
    return 5000;
}

static void sup_main(void *arg) {
    uint32_t strategy = (uint32_t)(uintptr_t)arg;
    ErgoSupPolicy p = {.strategy = strategy, .max = 3u, .period_ns = 60000000000ull};
    ErgoSup *sup = ergo_sup_start(&p);
    Slot slots[4];
    memset(slots, 0, sizeof slots);
    uint64_t id[4];
    const uint32_t modes[4] = {ERGO_PERMANENT, ERGO_PERMANENT, ERGO_TRANSIENT, ERGO_TEMPORARY};
    for (int i = 0; i < 4; i++) {
        CHECK(ergo_sup_add(sup, "c", modes[i], child_start, &slots[i], &id[i]) == ERGO_SEND_OK);
    }
    /* A crash of child 1 restarts what the strategy says; a Temporary
       sibling it restarts is dropped. */
    child_end(sup, &slots[1], id[1], C_DIE);
    uint64_t ids[8];
    uint32_t n = ergo_sup_children(sup, ids, 8u);
    switch (strategy) {
    case ERGO_ONE_FOR_ONE:
        CHECK(n == 4u && atomic_load(&slots[0].starts) == 1 && atomic_load(&slots[1].starts) == 2 && atomic_load(&slots[3].starts) == 1);
        break;
    case ERGO_REST_FOR_ONE:
        CHECK(n == 3u && atomic_load(&slots[0].starts) == 1 && atomic_load(&slots[1].starts) == 2 && atomic_load(&slots[2].starts) == 2);
        break;
    default:
        CHECK(n == 3u && atomic_load(&slots[0].starts) == 2 && atomic_load(&slots[1].starts) == 2 && atomic_load(&slots[2].starts) == 2);
        break;
    }
    CHECK(ergo_sup_restarts_of(sup, id[1]) == 1u);
    /* A Transient child's normal exit removes it; an abnormal one restarts. */
    child_end(sup, &slots[2], id[2], C_FAIL);
    child_end(sup, &slots[2], id[2], C_DONE);
    n = ergo_sup_children(sup, ids, 8u);
    for (uint32_t k = 0; k < n; k++) {
        CHECK(ids[k] != id[2]);
    }
    /* Stopping a child removes it with no restart. */
    CHECK(ergo_sup_stop_child(sup, id[0]) == ERGO_SEND_OK);
    n = ergo_sup_children(sup, ids, 8u);
    CHECK(n == (strategy == ERGO_ONE_FOR_ONE ? 2u : 1u) && ids[0] == id[1]);
    /* The third restart in the period is the last the intensity allows
       (tasks.Decide); the fourth crash gives up. */
    uint32_t r1 = ergo_sup_restarts_of(sup, id[1]);
    child_end(sup, &slots[1], id[1], C_DIE);
    CHECK(ergo_sup_restarts_of(sup, id[1]) == r1 + 1u);
    child_end(sup, &slots[1], id[1], C_DIE);
    CHECK(ergo_sup_shutdown(sup) == ERGO_SUP_GAVE_UP);
    ErgoActor *last = atomic_load(&slots[1].cur);
    CHECK(ergo_actor_exit_of(last, NULL, NULL) != ERGO_EXIT_NONE);
    ergo_sup_release(sup);
    for (int i = 0; i < 4; i++) {
        slot_free(&slots[i]);
    }

    /* A start's defect during a restart ends the supervisor Defected. */
    sup = ergo_sup_start(&p);
    memset(slots, 0, sizeof slots);
    slots[0].fail_at = 2;
    CHECK(ergo_sup_add(sup, "c", ERGO_PERMANENT, child_start, &slots[0], &id[0]) == ERGO_SEND_OK);
    child_end(sup, &slots[0], id[0], C_DIE);
    CHECK(ergo_actor_wait(ergo_sup_actor(sup), NULL) == ERGO_EXIT_DEFECTED);
    CHECK(ergo_sup_add(sup, "c", ERGO_PERMANENT, child_start, &slots[1], &id[1]) == ERGO_SEND_STOPPED);
    CHECK(ergo_sup_shutdown(sup) == ERGO_EXIT_DEFECTED);
    ergo_sup_release(sup);
    slot_free(&slots[0]);

    /* A backoff waits on the clock, then restarts. */
    ErgoSupPolicy pb = {.strategy = strategy, .max = 3u, .period_ns = 60000000000ull, .backoff = sup_backoff};
    sup = ergo_sup_start(&pb);
    memset(slots, 0, sizeof slots);
    CHECK(ergo_sup_add(sup, "c", ERGO_PERMANENT, child_start, &slots[0], &id[0]) == ERGO_SEND_OK);
    child_end(sup, &slots[0], id[0], C_DIE);
    CHECK(ergo_sup_restarts_of(sup, id[0]) == 1u && atomic_load(&slots[0].starts) == 2);
    CHECK(ergo_sup_shutdown(sup) == 0u);
    CHECK(ergo_actor_exit_of(atomic_load(&slots[0].cur), NULL, NULL) == ERGO_EXIT_HALTED);
    ergo_sup_release(sup);
    slot_free(&slots[0]);
}

/* A supervisor that ends while children start: every Add is a child that
   the Shutdown stops, or Stopped. */
static ErgoSup *race_sup;
static Slot race_slots[4][6];
static _Atomic int race_ok;

static void race_adder(void *arg) {
    int k = (int)(intptr_t)arg;
    for (int j = 0; j < 6; j++) {
        uint64_t id;
        if (ergo_sup_add(race_sup, "r", ERGO_PERMANENT, child_start, &race_slots[k][j], &id) == ERGO_SEND_OK) {
            atomic_fetch_add(&race_ok, 1);
        }
        ergo_yield();
    }
}

static void race_main(void *arg) {
    (void)arg;
    ErgoSupPolicy p = {.strategy = ERGO_ONE_FOR_ONE, .max = 3u, .period_ns = 60000000000ull};
    race_sup = ergo_sup_start(&p);
    memset(race_slots, 0, sizeof race_slots);
    atomic_store(&race_ok, 0);
    ErgoFiber *fs[4];
    for (int k = 0; k < 4; k++) {
        fs[k] = ergo_spawn(race_adder, (void *)(intptr_t)k);
    }
    ergo_yield();
    CHECK(ergo_sup_shutdown(race_sup) == 0u);
    for (int k = 0; k < 4; k++) {
        ergo_join(fs[k]);
    }
    int started = 0;
    for (int k = 0; k < 4; k++) {
        for (int j = 0; j < 6; j++) {
            ErgoActor *a = atomic_load(&race_slots[k][j].cur);
            if (a != NULL) {
                started++;
                CHECK(ergo_actor_exit_of(a, NULL, NULL) == ERGO_EXIT_HALTED);
            }
            slot_free(&race_slots[k][j]);
        }
    }
    CHECK(started == atomic_load(&race_ok));
    ergo_sup_release(race_sup);
}

static void test_supervisors(void) {
    for (uint32_t s = 0; s < 3u; s++) {
        for (uint64_t seed = 1; seed <= 10u; seed++) {
            ErgoSchedConfig c = det(seed);
            CHECK(ergo_sched_run(&c, sup_main, (void *)(uintptr_t)s, NULL) == 0);
        }
        ErgoSchedConfig c = config(4u);
        CHECK(ergo_sched_run(&c, sup_main, (void *)(uintptr_t)s, NULL) == 0);
    }
    for (uint64_t seed = 1; seed <= 50u; seed++) {
        ErgoSchedConfig c = det(seed);
        CHECK(ergo_sched_run(&c, race_main, NULL, NULL) == 0);
    }
    ErgoSchedConfig c = config(4u);
    for (int i = 0; i < 20; i++) {
        CHECK(ergo_sched_run(&c, race_main, NULL, NULL) == 0);
    }
    check_drained("supervisors");
}

/* ---- density with everything present ---- */

/* Each actor has a machine with an After (armed: an hour), a Work (none
   in its state) and supervision: what an idle actor holds then. */
static uint32_t dense_n;
static ErgoActor **dense_as;
static double dense_bytes;

static int64_t dense_after(const uint64_t state[2], void **signal) {
    (void)state;
    *signal = NULL;
    return 3600ll * 1000000000ll;
}

static void *dense_work_of(const uint64_t state[2]) {
    (void)state;
    return NULL;
}

static int64_t dense_decide(void *ctx, ErgoActor *self) {
    (void)ctx;
    (void)self;
    return -1;
}

static void dense_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {
        .step = sv_step, .after = dense_after, .work_of = dense_work_of, .work_run = entry_work, .fresh = sv_fresh, .decide = dense_decide};
    ErgoActorStats s0 = ergo_actor_stats();
    for (uint32_t i = 0; i < dense_n; i++) {
        dense_as[i] = ergo_actor_supervise(&spec, i, 0u, NULL);
    }
    ErgoActorStats s1 = ergo_actor_stats();
    uint64_t counted = (s1.record_bytes - s0.record_bytes) + (s1.monitor_bytes - s0.monitor_bytes) + (s1.extra_bytes - s0.extra_bytes);
    dense_bytes = (double)counted / dense_n;
    CHECK(dense_bytes <= 512.0);
    CHECK(s1.stacks_held == s0.stacks_held);
    for (uint32_t i = 0; i < dense_n; i++) {
        ergo_actor_stop(dense_as[i]);
        CHECK(ergo_actor_wait(dense_as[i], NULL) == ERGO_EXIT_HALTED);
        ergo_actor_release(dense_as[i]);
    }
}

static void test_dense(uint32_t n) {
    dense_n = n;
    dense_as = (ErgoActor **)calloc(n, sizeof(ErgoActor *));
    ErgoSchedConfig c = config(1u);
    CHECK(ergo_sched_run(&c, dense_main, NULL, NULL) == 0);
    free(dense_as);
    printf("actor_test: %u idle actors with an armed After, a Work and supervision: %.1f counted bytes each\n", n, dense_bytes);
    check_drained("dense");
}

void surface_tests(void) {
    test_fair();
    printf("actor_test: the bounded mailbox serves its waiting senders in order\n");
    test_ask();
    printf("actor_test: Ask, State and Drain\n");
    test_entries();
    printf("actor_test: an entry's After and Work\n");
    test_feed();
    printf("actor_test: Feed\n");
    test_supervise();
    printf("actor_test: supervision restarts, gives up, and a fresh state's defect is a crash\n");
    test_supervisors();
    printf("actor_test: supervisors: strategies, intensity, backoff, a shutdown while children start\n");
#ifdef ERGO_TSAN
    test_dense(100000u);
#else
    test_dense(1000000u);
#endif
}

/* ---- --play2: the agreement's second player (scripts/actoragree) ----

   The same script families as player2.ergo.txt, line for line: the
   surface, supervision (rule 16) and a supervisor. Each line is
   "C A B D". */

static int pl_n;
static int64_t *pl_x;

static void line(int c, int64_t a, int64_t b, int64_t d) {
    printf("%d %lld %lld %lld\n", c, (long long)a, (long long)b, (long long)d);
}

/* The surface's machine: state[0] the sum, state[1] the mode, works and
   target (8 bits each). */
#define P_MODE(s) ((int)((s)[1] & 0xffu))
#define P_WORKS(s) ((int)(((s)[1] >> 8) & 0xffu))
#define P_TARGET(s) ((int)(((s)[1] >> 16) & 0xffu))
#define P_SET(s, mode, works, target) ((s)[1] = (uint64_t)(mode) | ((uint64_t)(works) << 8) | ((uint64_t)(target) << 16))

static uint32_t p_step(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    intptr_t e = (intptr_t)msg;
    if (e == 0) {
        return ERGO_STEP_FAILED;
    }
    if (e == 1000) {
        P_SET(s, 1, P_WORKS(s), P_TARGET(s));
        return ERGO_STEP_ENTERED;
    }
    if (e == 1002) {
        P_SET(s, 0, P_WORKS(s), P_TARGET(s));
        return ERGO_STEP_ENTERED;
    }
    if (e >= 1010 && e < 1020) {
        P_SET(s, 2, 0, e - 1010);
        return ERGO_STEP_ENTERED;
    }
    if (e == 2000) {
        s[0] += 100u;
        P_SET(s, 0, P_WORKS(s), P_TARGET(s));
        return ERGO_STEP_ENTERED;
    }
    if (e == 3000) {
        s[0] += 7u;
        P_SET(s, P_MODE(s), P_WORKS(s) + 1, P_TARGET(s));
        return ERGO_STEP_CONTINUE;
    }
    s[0] += (uint64_t)e;
    *out = (void *)(e * 2);
    return ERGO_STEP_CONTINUE;
}

static int64_t p_after(const uint64_t s[2], void **signal) {
    if (P_MODE(s) != 1) {
        return ERGO_NO_TIMER;
    }
    *signal = (void *)(intptr_t)2000;
    return 1000000000;
}

static void *p_work_of(const uint64_t s[2]) {
    return P_MODE(s) == 2 ? (void *)(uintptr_t)(P_TARGET(s) + 1) : NULL;
}

static uint32_t p_work(ErgoActorWork *w, void *env) {
    int n = (int)(uintptr_t)env - 1;
    for (int i = 0; i < n; i++) {
        if (ergo_actor_work_send(w, (void *)(intptr_t)3000) != ERGO_SEND_OK) {
            break;
        }
    }
    return 0u;
}

static uint32_t p_source(ErgoActor *a, void *env) {
    intptr_t n = (intptr_t)env;
    for (intptr_t i = 1; i <= n; i++) {
        if (ergo_actor_send(a, (void *)i) != ERGO_SEND_OK) {
            break;
        }
    }
    return 0u;
}

static void p_show(const uint64_t s[2]) {
    line(2, (int64_t)s[0], P_MODE(s), P_WORKS(s));
}

static void p_wait_sum(ErgoActor *a, int64_t want) {
    uint64_t s[2];
    for (int i = 0; i < 100000; i++) {
        if (ergo_actor_live_state(a, s) != ERGO_SEND_OK) {
            line(8, 0, 0, 0);
            return;
        }
        if ((int64_t)s[0] >= want) {
            p_show(s);
            return;
        }
        (void)ergo_sleep(1000000u);
    }
    line(8, 0, 0, 0);
}

static ErgoActorSpec p_spec;

static void play_surface(void) {
    p_spec = (ErgoActorSpec){.step = p_step, .capacity = (uint32_t)pl_x[1], .after = p_after, .work_of = p_work_of, .work_run = p_work};
    ErgoActor *a = ergo_actor_spawn(&p_spec, 0u, 0u);
    int n = (int)pl_x[2];
    int64_t sum = 0;
    uint64_t s[2];
    for (int i = 0; i < n; i++) {
        int op = (int)pl_x[3 + 2 * i];
        int64_t v = pl_x[4 + 2 * i];
        switch (op) {
        case 0:
            if (ergo_actor_send(a, (void *)(intptr_t)v) != ERGO_SEND_OK) {
                line(9, 0, 0, 0);
            }
            sum += v;
            break;
        case 1: {
            void *o = NULL;
            uint32_t r = ergo_actor_ask(a, (void *)(intptr_t)v, &o);
            if (r == ERGO_SEND_STOPPED) {
                line(9, 1, 0, 0);
            } else if (r == ERGO_SEND_FAILED) {
                line(1, -1, 0, 0);
            } else {
                line(1, (int64_t)(intptr_t)o, 0, 0);
                sum += v;
            }
            break;
        }
        case 2:
            (void)ergo_actor_live_state(a, s);
            p_show(s);
            break;
        case 3:
            (void)ergo_actor_send(a, (void *)(intptr_t)1000);
            sum += 100;
            p_wait_sum(a, sum);
            break;
        case 4:
            (void)ergo_actor_send(a, (void *)(intptr_t)1000);
            (void)ergo_actor_send(a, (void *)(intptr_t)1002);
            (void)ergo_sleep(5000000000ull);
            (void)ergo_actor_live_state(a, s);
            p_show(s);
            break;
        case 5:
            (void)ergo_actor_send(a, (void *)(intptr_t)(1010 + v));
            sum += 7 * v;
            p_wait_sum(a, sum);
            break;
        case 6:
            (void)ergo_actor_feed(a, p_source, (void *)(intptr_t)v, NULL);
            sum += v * (v + 1) / 2;
            p_wait_sum(a, sum);
            break;
        case 7:
            for (int64_t k = 0; k < v; k++) {
                (void)ergo_actor_send(a, (void *)(intptr_t)1);
            }
            (void)ergo_actor_drain(a, NULL);
            break;
        default:
            ergo_actor_stop(a);
            (void)ergo_actor_wait(a, NULL);
            break;
        }
    }
    line(3, ergo_actor_wait(a, NULL), 0, 0);
    (void)ergo_actor_live_state(a, s);
    p_show(s);
    line(4, ergo_actor_send(a, (void *)(intptr_t)1) == ERGO_SEND_STOPPED ? 1 : 0, 0, 0);
    ergo_actor_release(a);
}

/* Supervision: 99 is a defect; any other e adds e and answers e*2. */
static uint32_t v_step(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    intptr_t e = (intptr_t)msg;
    if (e == 99) {
        return ERGO_STEP_DEFECTED;
    }
    s[0] += (uint64_t)e;
    *out = (void *)(e * 2);
    return ERGO_STEP_CONTINUE;
}

static uint32_t v_fresh(ErgoActor *self, uint64_t s[2]) {
    (void)self;
    s[0] = 0u;
    return 0u;
}

typedef struct VLimit {
    int limit;
    int calls;
} VLimit;

/* tasks.Restart{Limit}: a restart while fewer than Limit were made. */
static int64_t v_decide(void *ctx, ErgoActor *self) {
    (void)self;
    VLimit *l = (VLimit *)ctx;
    return l->calls++ < l->limit ? 0 : -1;
}

static ErgoActorSpec v_spec;

static void play_superv(void) {
    VLimit lim = {.limit = (int)pl_x[1]};
    v_spec = (ErgoActorSpec){.step = v_step, .capacity = (uint32_t)pl_x[2], .fresh = v_fresh, .decide = v_decide};
    ErgoActor *a = ergo_actor_supervise(&v_spec, 0u, 0u, &lim);
    int n = (int)pl_x[3];
    int dies = 0;
    uint64_t s[2];
    for (int i = 0; i < n; i++) {
        int op = (int)pl_x[4 + 2 * i];
        int64_t v = pl_x[5 + 2 * i];
        if (op == 0) {
            if (ergo_actor_send(a, (void *)(intptr_t)v) != ERGO_SEND_OK) {
                line(9, 0, 0, 0);
            }
        } else if (op == 1) {
            void *o = NULL;
            if (ergo_actor_ask(a, (void *)(intptr_t)v, &o) != ERGO_SEND_OK) {
                line(9, 1, 0, 0);
            } else {
                line(1, (int64_t)(intptr_t)o, 0, 0);
            }
        } else if (op == 2) {
            (void)ergo_actor_live_state(a, s);
            line(2, (int64_t)s[0], 0, 0);
        } else {
            if (ergo_actor_send(a, (void *)(intptr_t)99) != ERGO_SEND_OK) {
                line(9, 0, 0, 0);
            }
            dies++;
            if (dies > lim.limit) {
                (void)ergo_actor_wait(a, NULL);
            } else {
                bool ok = false;
                for (int k = 0; k < 100000 && !ok; k++) {
                    ok = (int)ergo_actor_restarts(a) >= dies;
                    if (!ok) {
                        (void)ergo_sleep(1000000u);
                    }
                }
                if (!ok) {
                    line(8, 0, 0, 0);
                }
            }
            line(5, ergo_actor_restarts(a), 0, 0);
        }
    }
    if (dies <= lim.limit) {
        ergo_actor_stop(a);
    }
    line(3, ergo_actor_wait(a, NULL), 0, 0);
    (void)ergo_actor_live_state(a, s);
    line(2, (int64_t)s[0], 0, 0);
    ergo_actor_release(a);
}

static bool has_id(const uint64_t *ids, uint32_t n, uint64_t id) {
    for (uint32_t i = 0; i < n; i++) {
        if (ids[i] == id) {
            return true;
        }
    }
    return false;
}

static void play_dyn(void) {
    ErgoSupPolicy p = {.strategy = (uint32_t)pl_x[1], .max = (uint32_t)pl_x[2], .period_ns = 60000000000ull};
    ErgoSup *sup = ergo_sup_start(&p);
    int nk = (int)pl_x[3];
    Slot *slots = (Slot *)calloc((size_t)nk, sizeof(Slot));
    uint64_t *ids = (uint64_t *)calloc((size_t)nk, sizeof(uint64_t));
    uint64_t now[64];
    for (int k = 0; k < nk; k++) {
        if (ergo_sup_add(sup, "k", (uint32_t)pl_x[4 + k], child_start, &slots[k], &ids[k]) != ERGO_SEND_OK) {
            line(9, k, 0, 0);
        }
    }
    int at = 4 + nk;
    int n = (int)pl_x[at];
    for (int i = 0; i < n; i++) {
        int op = (int)pl_x[at + 1 + 2 * i];
        int k = (int)pl_x[at + 2 + 2 * i];
        int j2 = 0;
        if (op == 4) {
            j2 = k % 8;
            k /= 8;
        }
        int want = (int)pl_x[at + 1 + 2 * n + i];
        uint32_t before = ergo_sup_restarts_of(sup, ids[k]);
        uint32_t before2 = op == 4 ? ergo_sup_restarts_of(sup, ids[j2]) : 0u;
        if (op == 4) {
            /* Both children are taken before either defect. */
            ErgoActor *c1 = atomic_load(&slots[k].cur);
            ErgoActor *c2 = atomic_load(&slots[j2].cur);
            if (c1 != NULL && c2 != NULL) {
                ergo_actor_retain(c1);
                ergo_actor_retain(c2);
                if (ergo_actor_send(c1, (void *)(intptr_t)(-1)) != ERGO_SEND_OK) {
                    line(9, k, 1, 0);
                }
                (void)ergo_actor_send(c2, (void *)(intptr_t)(-1));
                (void)ergo_actor_wait(c1, NULL);
                (void)ergo_actor_wait(c2, NULL);
                ergo_actor_release(c1);
                ergo_actor_release(c2);
            }
        } else if (op == 3) {
            if (ergo_sup_stop_child(sup, ids[k]) != ERGO_SEND_OK) {
                line(9, k, 0, 0);
            }
        } else {
            ErgoActor *c = atomic_load(&slots[k].cur);
            if (c != NULL) {
                ergo_actor_retain(c);
                if (ergo_actor_send(c, (void *)(intptr_t)(-1 - op)) != ERGO_SEND_OK) {
                    line(9, k, 1, 0);
                }
                (void)ergo_actor_wait(c, NULL);
                ergo_actor_release(c);
            }
        }
        bool ok = false;
        for (int t = 0; t < 100000 && !ok; t++) {
            uint32_t m = ergo_sup_children(sup, now, 64u);
            ok = (want == 1 && ergo_sup_restarts_of(sup, ids[k]) > before) ||
                 (want == 4 && ergo_sup_restarts_of(sup, ids[k]) > before && ergo_sup_restarts_of(sup, ids[j2]) > before2) ||
                 (want == 2 && !has_id(now, m, ids[k])) ||
                 (want == 3 && m == 0u);
            if (!ok) {
                (void)ergo_sleep(1000000u);
            }
        }
        if (!ok) {
            line(8, k, 0, 0);
        }
        if (want == 3) {
            break;
        }
        uint32_t m = ergo_sup_children(sup, now, 64u);
        for (int j = 0; j < nk; j++) {
            if (has_id(now, m, ids[j])) {
                line(6, j, ergo_sup_restarts_of(sup, ids[j]), atomic_load(&slots[j].starts));
            }
        }
        line(7, m, 0, 0);
    }
    line(10, ergo_sup_shutdown(sup) == ERGO_SUP_GAVE_UP ? 1 : 0, 0, 0);
    for (int j = 0; j < nk; j++) {
        ErgoActor *c = atomic_load(&slots[j].cur);
        if (c != NULL) {
            line(11, j, ergo_actor_wait(c, NULL), atomic_load(&slots[j].starts));
        }
        slot_free(&slots[j]);
    }
    ergo_sup_release(sup);
    free(slots);
    free(ids);
}

static void play_main(void *arg) {
    (void)arg;
    switch (pl_x[0]) {
    case 0:
        play_surface();
        break;
    case 1:
        play_superv();
        break;
    default:
        play_dyn();
        break;
    }
}

/* --play2 SEED INTS...: plays one script in the deterministic mode. */
int run_play(int argc, char **argv) {
    if (argc < 4) {
        return 2;
    }
    uint64_t seed = strtoull(argv[2], NULL, 10);
    pl_n = argc - 3;
    pl_x = (int64_t *)calloc((size_t)pl_n, sizeof(int64_t));
    for (int i = 0; i < pl_n; i++) {
        pl_x[i] = strtoll(argv[3 + i], NULL, 10);
    }
    ErgoSchedConfig c = det(seed);
    int rc = ergo_sched_run(&c, play_main, NULL, NULL);
    free(pl_x);
    fflush(stdout);
    return rc != 0 || atomic_load(&failures) != 0;
}

/* ---- --bench: the surface's costs, against bench.ergo.txt's modes ---- */

static uint64_t bn;

static uint32_t b_tally(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    (void)out;
    if ((intptr_t)msg == 1 && s[1] == 1u) {
        return ERGO_STEP_DEFECTED;
    }
    s[0]++;
    return ERGO_STEP_CONTINUE;
}

static const ErgoActorSpec b_spec = {.step = b_tally, .capacity = 64u};
static const ErgoActorSpec b_one = {.step = b_tally, .capacity = 1u};

static void b_ask(void *arg) {
    (void)arg;
    ErgoActor *a = ergo_actor_spawn(&b_spec, 0u, 0u);
    for (uint64_t i = 0; i < bn; i++) {
        (void)ergo_actor_ask(a, (void *)1, NULL);
    }
    ergo_actor_stop(a);
    (void)ergo_actor_wait(a, NULL);
    ergo_actor_release(a);
}

static void b_state(void *arg) {
    (void)arg;
    ErgoActor *a = ergo_actor_spawn(&b_spec, 0u, 0u);
    uint64_t s[2], t = 0;
    for (uint64_t i = 0; i < bn; i++) {
        (void)ergo_actor_live_state(a, s);
        t += s[0];
    }
    CHECK(t == 0u);
    ergo_actor_stop(a);
    (void)ergo_actor_wait(a, NULL);
    ergo_actor_release(a);
}

static void b_drain(void *arg) {
    (void)arg;
    for (uint64_t i = 0; i < bn; i++) {
        ErgoActor *a = ergo_actor_spawn(&b_one, 0u, 0u);
        (void)ergo_actor_send(a, (void *)0);
        (void)ergo_actor_drain(a, NULL);
        ergo_actor_release(a);
    }
}

static uint32_t b_tick(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    (void)msg;
    (void)out;
    if (++s[0] == bn) {
        return ERGO_STEP_FINISHED;
    }
    return ERGO_STEP_ENTERED;
}

static int64_t b_after(const uint64_t s[2], void **signal) {
    (void)s;
    *signal = (void *)1;
    return 1;
}

static void b_timer(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = b_tick, .capacity = 1u, .after = b_after};
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    CHECK(ergo_actor_wait(a, NULL) == ERGO_EXIT_FINISHED);
    ergo_actor_release(a);
}

/* state[1] 1: a 1 is a defect (the restart and sup modes). */
static uint32_t b_fresh(ErgoActor *self, uint64_t s[2]) {
    (void)self;
    s[0] = 0u;
    s[1] = 1u;
    return 0u;
}

static int64_t b_decide(void *ctx, ErgoActor *self) {
    (void)ctx;
    (void)self;
    return ergo_actor_restarts(self) < bn ? 0 : -1;
}

static void b_restart(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = b_tally, .capacity = 64u, .fresh = b_fresh, .decide = b_decide};
    ErgoActor *a = ergo_actor_supervise(&spec, 0u, 1u, NULL);
    for (uint64_t i = 0; i < bn; i++) {
        (void)ergo_actor_ask(a, (void *)1, NULL);
    }
    (void)ergo_actor_ask(a, (void *)0, NULL);
    CHECK(ergo_actor_restarts(a) == bn);
    ergo_actor_stop(a);
    (void)ergo_actor_wait(a, NULL);
    ergo_actor_release(a);
}

static const ErgoActorSpec b_kid = {.step = b_tally, .capacity = 8u};

static ErgoActor *b_kid_start(void *env) {
    ErgoActor *a = ergo_actor_spawn(&b_kid, 0u, 1u);
    ergo_actor_retain(a);
    ErgoActor *old = atomic_exchange((_Atomic(ErgoActor *) *)env, a);
    if (old != NULL) {
        ergo_actor_release(old);
    }
    return a;
}

static void b_sup(void *arg) {
    (void)arg;
    ErgoSupPolicy p = {.strategy = ERGO_ONE_FOR_ONE, .max = (uint32_t)bn + 1u, .period_ns = 1000000000000000ull};
    ErgoSup *sup = ergo_sup_start(&p);
    _Atomic(ErgoActor *) cur = NULL;
    uint64_t id = 0;
    CHECK(ergo_sup_add(sup, "k", ERGO_PERMANENT, b_kid_start, (void *)&cur, &id) == ERGO_SEND_OK);
    for (uint64_t i = 0; i < bn; i++) {
        (void)ergo_actor_send(atomic_load(&cur), (void *)1);
        for (int k = 0; k < 1000000 && ergo_sup_restarts_of(sup, id) <= i; k++) {
            (void)ergo_sleep(1u);
        }
    }
    CHECK(ergo_sup_restarts_of(sup, id) == bn);
    CHECK(ergo_sup_shutdown(sup) == 0u);
    ergo_sup_release(sup);
    ErgoActor *last = atomic_exchange(&cur, NULL);
    if (last != NULL) {
        ergo_actor_release(last);
    }
}

int surface_bench(const char *what, uint64_t n) {
    static const struct {
        const char *name;
        ErgoFiberFn fn;
    } modes[] = {{"ask", b_ask}, {"state", b_state}, {"drain", b_drain}, {"timer", b_timer}, {"restart", b_restart}, {"sup", b_sup}};
    bn = n;
    for (size_t i = 0; i < sizeof modes / sizeof modes[0]; i++) {
        if (strcmp(what, modes[i].name) == 0) {
            ErgoSchedConfig c = config(1u);
            CHECK(ergo_sched_run(&c, modes[i].fn, NULL, NULL) == 0);
            return atomic_load(&failures) != 0;
        }
    }
    return 2;
}
