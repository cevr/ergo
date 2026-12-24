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

/* Capacity 4: a Done among queued sends ends the actor there, and the
   sends behind it were admitted (a rendezvous would refuse them). */
static const ErgoActorSpec ask_spec = {.step = ask_step, .drop = ask_drop, .capacity = 4u};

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

/* ---- children of an entry (rule 13) ----

   A parent's entry work starts ch_n children (a child of depth 1 starts
   one grandchild in its own work). Monitors record the order in which
   they end. Messages: CH_ENTER re-enters the parent; to a child, CH_DIE
   defects, CH_FAIL fails, CH_HOLD sleeps 1 ms then defects (so it defects
   while its parent stops it), any other value tells itself. */

enum { CH_ENTER = -5, CH_DIE = -1, CH_FAIL = -2, CH_HOLD = -4, CH_MAX = 8 };
#define CH_OUT ((intptr_t)1 << 20)

static int ch_n;
static _Atomic int ch_ready;
static _Atomic int ch_late;
static _Atomic(ErgoActor *) ch_kids[CH_MAX];
static _Atomic(ErgoActor *) ch_grand[CH_MAX];
static _Atomic int ch_order[2 * CH_MAX];
static _Atomic int ch_ended;
static _Atomic int ch_holding;
static ErgoActorSpec ch_parent_spec;
static ErgoActorSpec ch_kid_spec;
static ErgoActorSpec ch_grand_spec;

static uint32_t ch_kid_step(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    intptr_t e = (intptr_t)msg;
    if (e == CH_DIE) {
        return ERGO_STEP_DEFECTED;
    }
    if (e == CH_FAIL) {
        return ERGO_STEP_FAILED;
    }
    if (e == CH_HOLD) {
        atomic_store(&ch_holding, 1);
        (void)ergo_sleep(1000000u);
        return ERGO_STEP_DEFECTED;
    }
    s[0] += (uint64_t)e;
    *out = (void *)(e + CH_OUT);
    return ERGO_STEP_CONTINUE;
}

static void *ch_up(const void *out) {
    return (void *)(1000 + ((intptr_t)out - CH_OUT));
}

static uint32_t ch_parent_step(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    (void)out;
    intptr_t e = (intptr_t)msg;
    if (e == CH_ENTER) {
        s[1]++;
        return ERGO_STEP_ENTERED;
    }
    s[0] += (uint64_t)(e - 1000);
    return ERGO_STEP_CONTINUE;
}

static void *ch_work_of(const uint64_t s[2]) {
    return (void *)(uintptr_t)(s[1] + 1u);
}

/* Records who ended, by the index ctx carries (grandchildren CH_MAX+i). */
static void ch_note(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)ended;
    (void)kind;
    (void)value;
    atomic_store(&ch_order[atomic_fetch_add(&ch_ended, 1)], (int)(intptr_t)ctx);
}

static uint32_t ch_grand_work(ErgoActorWork *w, void *env) {
    ErgoActor *g = ergo_actor_child(w, &ch_kid_spec, 0u, 0u, ch_up);
    int i = (int)(uintptr_t)env - 1;
    CHECK(g != NULL);
    (void)ergo_actor_monitor(g, ch_note, (void *)(intptr_t)(CH_MAX + i));
    ErgoActor *old = atomic_exchange(&ch_grand[i], g);
    if (old != NULL) {
        ergo_actor_release(old);
    }
    atomic_fetch_add(&ch_ready, 1);
    return 0u;
}

static void *ch_grand_of(const uint64_t s[2]) {
    return (void *)(uintptr_t)(s[1] + 1u);
}

static uint32_t ch_work(ErgoActorWork *w, void *env) {
    (void)env;
    for (int i = 0; i < ch_n; i++) {
        /* A child of depth 1 starts one grandchild: its state[1] is i. */
        ErgoActor *c = ergo_actor_child(w, &ch_grand_spec, 0u, (uint64_t)i, ch_up);
        CHECK(c != NULL);
        (void)ergo_actor_monitor(c, ch_note, (void *)(intptr_t)i);
        ErgoActor *old = atomic_exchange(&ch_kids[i], c);
        if (old != NULL) {
            ergo_actor_release(old);
        }
    }
    atomic_fetch_add(&ch_ready, 1);
    /* A start after the entry ended starts nothing. */
    while (!ergo_fiber_stopping()) {
        (void)ergo_sleep(1000000u);
    }
    if (ergo_actor_child(w, &ch_kid_spec, 0u, 0u, ch_up) == NULL) {
        atomic_fetch_add(&ch_late, 1);
    }
    return 0u;
}

static ErgoActor *ch_take(_Atomic(ErgoActor *) *slot) {
    ErgoActor *c = atomic_exchange(slot, NULL);
    return c;
}

static void ch_clear(void) {
    for (int i = 0; i < CH_MAX; i++) {
        ErgoActor *c = ch_take(&ch_kids[i]);
        if (c != NULL) {
            ergo_actor_release(c);
        }
        c = ch_take(&ch_grand[i]);
        if (c != NULL) {
            ergo_actor_release(c);
        }
    }
    atomic_store(&ch_ended, 0);
    atomic_store(&ch_ready, 0);
    atomic_store(&ch_late, 0);
    atomic_store(&ch_holding, 0);
}

static ErgoActor *ch_start(uint32_t cap) {
    ch_kid_spec = (ErgoActorSpec){.step = ch_kid_step, .capacity = cap};
    ch_grand_spec = (ErgoActorSpec){.step = ch_kid_step, .capacity = cap, .work_of = ch_grand_of, .work_run = ch_grand_work};
    ch_parent_spec = (ErgoActorSpec){.step = ch_parent_step, .capacity = cap, .work_of = ch_work_of, .work_run = ch_work};
    ch_clear();
    ErgoActor *p = ergo_actor_spawn(&ch_parent_spec, 0u, 0u);
    await_eq(&ch_ready, ch_n + 1);
    return p;
}

static void children_main(void *arg) {
    uint32_t cap = (uint32_t)(uintptr_t)arg;
    ch_n = 3;
    uint64_t s[2];
    void *o = NULL;

    /* Outputs, then a re-entry: the children stop, the last started
       first, each one's grandchild before it, and only then the new entry
       opens; the old children's start in the ended entry gave nothing. */
    ErgoActor *p = ch_start(cap);
    ErgoActor *k1 = atomic_load(&ch_kids[1]);
    ergo_actor_retain(k1);
    CHECK(ergo_actor_ask(k1, (void *)(intptr_t)5, &o) == ERGO_SEND_OK);
    CHECK(ergo_actor_live_state(p, s) == ERGO_SEND_OK && s[0] == 5u);
    CHECK(ergo_actor_ask(p, (void *)(intptr_t)CH_ENTER, &o) == ERGO_SEND_OK);
    CHECK(atomic_load(&ch_ended) == 2 * ch_n);
    static const int want[] = {CH_MAX + 2, 2, CH_MAX + 1, 1, CH_MAX + 0, 0};
    for (int i = 0; i < 2 * ch_n; i++) {
        CHECK(atomic_load(&ch_order[i]) == want[i]);
    }
    CHECK(atomic_load(&ch_late) == 1);
    CHECK(ergo_actor_wait(k1, NULL) == ERGO_EXIT_HALTED);
    CHECK(ergo_actor_send(k1, (void *)(intptr_t)1) == ERGO_SEND_STOPPED);
    ergo_actor_release(k1);
    /* The new entry's children. */
    await_eq(&ch_ready, 2 * (ch_n + 1));

    /* A child's failure ends only the child. */
    ErgoActor *k0 = atomic_load(&ch_kids[0]);
    ergo_actor_retain(k0);
    CHECK(ergo_actor_send(k0, (void *)(intptr_t)CH_FAIL) == ERGO_SEND_OK);
    CHECK(ergo_actor_wait(k0, NULL) == ERGO_EXIT_FAILED);
    ergo_actor_release(k0);
    CHECK(ergo_actor_live_state(p, s) == ERGO_SEND_OK && s[1] == 1u);

    /* A grandchild's defect ends its parent, and so the root. */
    ErgoActor *g2 = atomic_load(&ch_grand[2]);
    ergo_actor_retain(g2);
    CHECK(ergo_actor_send(g2, (void *)(intptr_t)CH_DIE) == ERGO_SEND_OK);
    uint32_t reason = 0u;
    CHECK(ergo_actor_wait(p, NULL) == ERGO_EXIT_DEFECTED);
    CHECK(ergo_actor_exit_of(p, NULL, &reason) == ERGO_EXIT_DEFECTED && reason == ERGO_REASON_CHILD);
    CHECK(ergo_actor_exit_of(atomic_load(&ch_kids[2]), NULL, &reason) == ERGO_EXIT_DEFECTED && reason == ERGO_REASON_CHILD);
    CHECK(ergo_actor_exit_of(atomic_load(&ch_kids[1]), NULL, NULL) == ERGO_EXIT_HALTED);
    ergo_actor_release(g2);
    ergo_actor_release(p);

    /* A child that defects while its parent stops it: the defect reaches
       no mailbox, and the parent's stop raises it. */
    p = ch_start(cap);
    k1 = atomic_load(&ch_kids[1]);
    CHECK(ergo_actor_send(k1, (void *)(intptr_t)CH_HOLD) == ERGO_SEND_OK);
    await_eq(&ch_holding, 1);
    ergo_actor_stop(p);
    CHECK(ergo_actor_wait(p, NULL) == ERGO_EXIT_DEFECTED);
    CHECK(ergo_actor_exit_of(p, NULL, &reason) == ERGO_EXIT_DEFECTED);
    CHECK(ergo_actor_exit_of(k1, NULL, NULL) == ERGO_EXIT_DEFECTED);
    ergo_actor_release(p);
    ch_clear();
}

static void test_children(void) {
    for (uint64_t seed = 1; seed <= 30u; seed++) {
        for (uint32_t cap = 0; cap <= 1u; cap++) {
            ErgoSchedConfig c = det(seed);
            CHECK(ergo_sched_run(&c, children_main, (void *)(uintptr_t)cap, NULL) == 0);
        }
    }
    ErgoSchedConfig c = config(4u);
    for (int i = 0; i < 10; i++) {
        CHECK(ergo_sched_run(&c, children_main, (void *)(uintptr_t)(i & 1), NULL) == 0);
    }
    check_drained("children");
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

/* The same parents with one child each: the entry's work starts it and
   returns. The parent then holds its work record and its child's (48 B
   each) and no stack; the child is a plain actor with its link up. */
static _Atomic uint32_t dense_started;
static double dense_parent_bytes;
static double dense_child_bytes;

static uint32_t dense_kid_work(ErgoActorWork *w, void *env) {
    (void)env;
    static const ErgoActorSpec kid = {.step = sv_step};
    ErgoActor *c = ergo_actor_child(w, &kid, 0u, 0u, ch_up);
    CHECK(c != NULL);
    ergo_actor_release(c);
    atomic_fetch_add(&dense_started, 1u);
    return 0u;
}

static void *dense_kid_of(const uint64_t state[2]) {
    (void)state;
    return (void *)(uintptr_t)1u;
}

static void dense_kids_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {
        .step = sv_step, .after = dense_after, .work_of = dense_kid_of, .work_run = dense_kid_work, .fresh = sv_fresh, .decide = dense_decide};
    ErgoActorStats s0 = ergo_actor_stats();
    atomic_store(&dense_started, 0u);
    for (uint32_t i = 0; i < dense_n; i++) {
        dense_as[i] = ergo_actor_supervise(&spec, i, 0u, NULL);
        /* A work holds a stack while it runs: a thousand at a time. */
        while (i + 1u - atomic_load(&dense_started) >= 1000u) {
            (void)ergo_sleep(1000000u);
        }
    }
    /* Each work starts its child and returns; then none holds a stack. */
    while (atomic_load(&dense_started) != dense_n || ergo_actor_stats().stacks_held != s0.stacks_held) {
        (void)ergo_sleep(1000000u);
    }
    ErgoActorStats s1 = ergo_actor_stats();
    uint64_t counted = (s1.record_bytes - s0.record_bytes) + (s1.monitor_bytes - s0.monitor_bytes) + (s1.extra_bytes - s0.extra_bytes);
    /* A child is a record and its extension (its link up). */
    dense_child_bytes = (double)(ERGO_ACTOR_RECORD_BYTES + 48);
    dense_parent_bytes = (double)counted / dense_n - dense_child_bytes;
    CHECK(dense_parent_bytes <= 512.0);
    CHECK(s1.actors_live - s0.actors_live == 2u * dense_n);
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
    printf("actor_test: %u idle actors with an armed After, a Work and supervision: %.1f counted bytes each\n", n, dense_bytes);
    CHECK(ergo_sched_run(&c, dense_kids_main, NULL, NULL) == 0);
    free(dense_as);
    printf("actor_test: %u such actors whose work started a child and returned: %.1f counted bytes each, and %.1f for each child\n", n,
           dense_parent_bytes, dense_child_bytes);
    check_drained("dense");
}

/* ---- a supervisor's exits and stops (models/supervise/fate.ergo) ----

   A child's exit reaches its supervisor however full the supervisor's
   mailbox is, exactly once, and a child that is slow to stop holds up no
   other child's restart. Each wait here is a latch: an actor whose end is
   the event (ergo_actor_wait parks for it), so a run that stalls leaves
   every fiber parked. In the deterministic mode a watch fiber sleeps on
   the virtual clock, which moves only when nothing is ready: it wakes at
   the run's first stall, and a phase still running then is a stall it
   names before it aborts the test (a hang would only time out). */

enum { C_HOLD = -4 };

static ErgoSup *fate_sup;
static ErgoActor *fate_gate, *fate_entered, *fate_slow, *fate_starts_latch;
static uint64_t fate_slow_id;
static _Atomic int fate_starts, fate_target, fate_done;
static const char *_Atomic fate_stage;
static _Atomic uint32_t fate_shut;

static ErgoActor *latch(void) {
    return ergo_actor_spawn(&child_spec, 0u, 0u);
}

static void latch_open(ErgoActor *l) {
    (void)ergo_actor_send(l, (void *)(intptr_t)C_DONE);
}

/* The slow child: its C_HOLD step says it began, then parks until the
   test opens the gate. */
static uint32_t slow_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    if ((intptr_t)msg == C_HOLD) {
        latch_open(fate_entered);
        (void)ergo_actor_wait(fate_gate, NULL);
        return ERGO_STEP_CONTINUE;
    }
    return child_step(self, state, msg, out);
}

/* Capacity 1: a send while its C_HOLD step holds is queued, not a
   rendezvous that waits for that step (fate_await_stopping). */
static const ErgoActorSpec slow_spec = {.step = slow_step, .capacity = 1u};

static ErgoActor *slow_start(void *env) {
    (void)env;
    ErgoActor *a = ergo_actor_spawn(&slow_spec, 0u, 0u);
    ergo_actor_retain(a);
    fate_slow = a;
    return a;
}

/* child_start, counted: the latch opens at the target's start. */
static ErgoActor *counted_start(void *env) {
    ErgoActor *a = child_start(env);
    if (atomic_fetch_add(&fate_starts, 1) + 1 == atomic_load(&fate_target)) {
        latch_open(fate_starts_latch);
    }
    return a;
}

/* A child that has ended before its supervisor monitors it, at its first
   start: the monitor reports at once, on the supervisor's own fiber. */
static ErgoActor *dead_start(void *env) {
    Slot *s = (Slot *)env;
    if (atomic_load(&s->starts) == 0) {
        atomic_fetch_add(&s->starts, 1);
        ErgoActor *a = ergo_actor_spawn(&child_spec, 0u, 0u);
        CHECK(ergo_actor_send(a, (void *)(intptr_t)C_DIE) == ERGO_SEND_OK);
        (void)ergo_actor_wait(a, NULL);
        ergo_actor_retain(a);
        s->cur = a;
        if (atomic_fetch_add(&fate_starts, 1) + 1 == atomic_load(&fate_target)) {
            latch_open(fate_starts_latch);
        }
        return a;
    }
    ErgoActor *old = atomic_exchange(&s->cur, NULL);
    if (old != NULL) {
        ergo_actor_release(old);
    }
    return counted_start(env);
}

static void fate_watch(void *arg) {
    (void)arg;
    (void)ergo_sleep(1000000000ull);
    if (atomic_load(&fate_done) == 0) {
        fprintf(stderr, "actor_test: %s stalled: every fiber parked\n", atomic_load(&fate_stage));
        fflush(stdout);
        fflush(stderr);
        ergo_os_abort();
    }
}

static void fate_stopper(void *arg) {
    (void)arg;
    CHECK(ergo_sup_stop_child(fate_sup, fate_slow_id) == ERGO_SEND_OK);
}

static void fate_shutter(void *arg) {
    (void)arg;
    atomic_store(&fate_shut, ergo_sup_shutdown(fate_sup));
}

/* Starts the supervisor with the slow child and n counted children, sends
   the slow child its C_HOLD and waits until its step has begun. */
static Slot *fate_begin(const char *stage, uint32_t n, uint64_t *ids) {
    atomic_store(&fate_stage, stage);
    atomic_store(&fate_starts, 0);
    atomic_store(&fate_target, (int)(2u * n));
    fate_gate = latch();
    fate_entered = latch();
    fate_starts_latch = latch();
    ErgoSupPolicy p = {.strategy = ERGO_ONE_FOR_ONE, .max = 4u * n + 8u, .period_ns = 60000000000ull};
    fate_sup = ergo_sup_start(&p);
    Slot *slots = (Slot *)calloc(n, sizeof(Slot));
    for (uint32_t i = 0; i < n; i++) {
        CHECK(ergo_sup_add(fate_sup, "c", ERGO_PERMANENT, counted_start, &slots[i], &ids[i]) == ERGO_SEND_OK);
    }
    CHECK(ergo_sup_add(fate_sup, "slow", ERGO_PERMANENT, slow_start, NULL, &fate_slow_id) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(fate_slow, (void *)(intptr_t)C_HOLD) == ERGO_SEND_OK);
    (void)ergo_actor_wait(fate_entered, NULL);
    return slots;
}

/* Waits until the supervisor has asked the slow child to stop: its
   admission closes then. */
static void fate_await_stopping(void) {
    while (ergo_actor_send(fate_slow, (void *)1) == ERGO_SEND_OK) {
        ergo_yield();
    }
}

static void fate_kill_all(Slot *slots, uint32_t n) {
    for (uint32_t i = 0; i < n; i++) {
        CHECK(ergo_actor_send(atomic_load(&slots[i].cur), (void *)(intptr_t)C_DIE) == ERGO_SEND_OK);
    }
}

static void fate_end(Slot *slots, uint32_t n) {
    CHECK(ergo_actor_exit_of(fate_slow, NULL, NULL) == ERGO_EXIT_HALTED);
    ergo_sup_release(fate_sup);
    for (uint32_t i = 0; i < n; i++) {
        slot_free(&slots[i]);
    }
    free(slots);
    ergo_actor_release(fate_slow);
    ErgoActor *ls[3] = {fate_gate, fate_entered, fate_starts_latch};
    for (int i = 0; i < 3; i++) {
        ergo_actor_stop(ls[i]);
        (void)ergo_actor_wait(ls[i], NULL);
        ergo_actor_release(ls[i]);
    }
}

/* A: the supervisor stops the slow child while more children end than its
   old mailbox held (1024): each ended child is restarted exactly once. */
static void fate_a_main(void *det) {
    enum { N = 1100 };
    atomic_store(&fate_done, 0);
    ErgoFiber *watch = det != NULL ? ergo_spawn(fate_watch, NULL) : NULL;
    static uint64_t ids[N];
    Slot *slots = fate_begin("phase A (a stop while 1100 exits arrive)", N, ids);
    ErgoFiber *stopper = ergo_spawn(fate_stopper, NULL);
    fate_await_stopping();
    fate_kill_all(slots, N);
    latch_open(fate_gate);
    (void)ergo_actor_wait(fate_starts_latch, NULL);
    ergo_join(stopper);
    for (uint32_t i = 0; i < N; i++) {
        CHECK(ergo_sup_restarts_of(fate_sup, ids[i]) == 1u);
    }
    CHECK(ergo_sup_shutdown(fate_sup) == 0u);
    fate_end(slots, N);
    atomic_store(&fate_done, 1);
    if (watch != NULL) {
        ergo_join(watch);
    }
}

/* B: a sibling's crash while the slow child stops is restarted before the
   slow child ends. */
static void fate_b_main(void *det) {
    atomic_store(&fate_done, 0);
    ErgoFiber *watch = det != NULL ? ergo_spawn(fate_watch, NULL) : NULL;
    uint64_t ids[1];
    Slot *slots = fate_begin("phase B (a sibling's restart while a child stops)", 1u, ids);
    ErgoFiber *stopper = ergo_spawn(fate_stopper, NULL);
    fate_await_stopping();
    fate_kill_all(slots, 1u);
    (void)ergo_actor_wait(fate_starts_latch, NULL);
    CHECK(ergo_actor_exit_of(fate_slow, NULL, NULL) == ERGO_EXIT_NONE);
    latch_open(fate_gate);
    ergo_join(stopper);
    CHECK(ergo_sup_restarts_of(fate_sup, ids[0]) == 1u);
    CHECK(ergo_sup_shutdown(fate_sup) == 0u);
    fate_end(slots, 1u);
    atomic_store(&fate_done, 1);
    if (watch != NULL) {
        ergo_join(watch);
    }
}

/* C: a child that ended before its monitor is restarted once. */
static void fate_c_main(void *det) {
    atomic_store(&fate_done, 0);
    atomic_store(&fate_stage, "phase C (a child ended before its monitor)");
    ErgoFiber *watch = det != NULL ? ergo_spawn(fate_watch, NULL) : NULL;
    atomic_store(&fate_starts, 0);
    atomic_store(&fate_target, 2);
    fate_starts_latch = latch();
    ErgoSupPolicy p = {.strategy = ERGO_ONE_FOR_ONE, .max = 3u, .period_ns = 60000000000ull};
    fate_sup = ergo_sup_start(&p);
    Slot slot;
    memset(&slot, 0, sizeof slot);
    uint64_t id;
    CHECK(ergo_sup_add(fate_sup, "dead", ERGO_PERMANENT, dead_start, &slot, &id) == ERGO_SEND_OK);
    (void)ergo_actor_wait(fate_starts_latch, NULL);
    CHECK(ergo_sup_restarts_of(fate_sup, id) == 1u);
    CHECK(ergo_sup_shutdown(fate_sup) == 0u);
    ergo_sup_release(fate_sup);
    slot_free(&slot);
    ergo_actor_stop(fate_starts_latch);
    (void)ergo_actor_wait(fate_starts_latch, NULL);
    ergo_actor_release(fate_starts_latch);
    atomic_store(&fate_done, 1);
    if (watch != NULL) {
        ergo_join(watch);
    }
}

/* D: a shutdown stops the slow child (the last started) first while the
   others' exits arrive, more than the old mailbox held; it ends. */
static void fate_d_main(void *det) {
    enum { N = 1100 };
    atomic_store(&fate_done, 0);
    ErgoFiber *watch = det != NULL ? ergo_spawn(fate_watch, NULL) : NULL;
    static uint64_t ids[N];
    Slot *slots = fate_begin("phase D (a shutdown while 1100 exits arrive)", N, ids);
    atomic_store(&fate_shut, 99u);
    ErgoFiber *shutter = ergo_spawn(fate_shutter, NULL);
    fate_await_stopping();
    fate_kill_all(slots, N);
    latch_open(fate_gate);
    ergo_join(shutter);
    CHECK(atomic_load(&fate_shut) == 0u);
    for (uint32_t i = 0; i < N; i++) {
        CHECK(ergo_actor_exit_of(atomic_load(&slots[i].cur), NULL, NULL) != ERGO_EXIT_NONE);
    }
    fate_end(slots, N);
    atomic_store(&fate_done, 1);
    if (watch != NULL) {
        ergo_join(watch);
    }
}

static void test_sup_exit_and_stop(void) {
    ErgoFiberFn phases[4] = {fate_a_main, fate_b_main, fate_c_main, fate_d_main};
    for (int k = 0; k < 4; k++) {
        for (uint64_t seed = 1; seed <= 4u; seed++) {
            ErgoSchedConfig c = det(seed);
            CHECK(ergo_sched_run(&c, phases[k], (void *)1, NULL) == 0);
        }
        ErgoSchedConfig c = config(4u);
        for (int i = 0; i < 3; i++) {
            CHECK(ergo_sched_run(&c, phases[k], NULL, NULL) == 0);
        }
    }
    check_drained("supervisor exits and stops");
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
    test_sup_exit_and_stop();
    printf("actor_test: a supervisor takes every exit once and no stop holds up a restart\n");
    test_children();
    printf("actor_test: an entry's children stop last first, before its next entry; a child's defect ends its parent\n");
#ifdef ERGO_TSAN
    test_dense(100000u);
#else
    test_dense(1000000u);
#endif
}

/* ---- --play2: the second player of testdata/actor-events ----

   The script families whose one driver plays in order, so the lines are
   the recorded ones, line for line: the surface, supervision (rule 16), a
   supervisor and the children of an entry (rule 13). Each line is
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

/* Family 3, children of an entry (rule 13): player2.ergo.txt's kids. A
   child's output o travels as o + C3_OUT, so an output of 0 is not NULL. */
#define C3_OUT ((intptr_t)1 << 20)

static uint32_t c3_kid_step(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    intptr_t e = (intptr_t)msg;
    if (e == -1) {
        /* The Go route's child enters a state whose timer is not positive. */
        return ERGO_STEP_DEFECTED;
    }
    if (e == -2) {
        return ERGO_STEP_FAILED;
    }
    if (e == -3) {
        *out = (void *)((intptr_t)s[0] + C3_OUT);
        return ERGO_STEP_FINISHED;
    }
    s[0] += (uint64_t)e;
    *out = (void *)(e + C3_OUT);
    return ERGO_STEP_CONTINUE;
}

static void *c3_up(const void *out) {
    return (void *)(1000 + ((intptr_t)out - C3_OUT));
}

static ErgoActorSpec c3_kid;
static ErgoActorSpec c3_parent;
static _Atomic(ErgoActor *) c3_slot[4];
static _Atomic int64_t c3_ready;
static int c3_n;

static uint32_t c3_parent_step(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    (void)out;
    intptr_t e = (intptr_t)msg;
    if (e == -5) {
        s[1]++;
        return ERGO_STEP_ENTERED;
    }
    s[0] += (uint64_t)(e - 1000);
    return ERGO_STEP_CONTINUE;
}

static void *c3_work_of(const uint64_t s[2]) {
    return (void *)(uintptr_t)(s[1] + 1u);
}

static uint32_t c3_work(ErgoActorWork *w, void *env) {
    for (int i = 0; i < c3_n; i++) {
        ErgoActor *c = ergo_actor_child(w, &c3_kid, 0u, 0u, c3_up);
        if (c == NULL) {
            return 0u;
        }
        ErgoActor *old = atomic_exchange(&c3_slot[i], c);
        if (old != NULL) {
            ergo_actor_release(old);
        }
    }
    atomic_store(&c3_ready, (int64_t)(uintptr_t)env);
    return 0u;
}

static void c3_wait_ready(int64_t gen) {
    for (int t = 0; t < 100000; t++) {
        if (atomic_load(&c3_ready) > gen) {
            return;
        }
        (void)ergo_sleep(1000000u);
    }
    line(8, gen, 0, 0);
}

static void play_kids(void) {
    c3_n = (int)pl_x[3];
    c3_kid = (ErgoActorSpec){.step = c3_kid_step, .capacity = (uint32_t)pl_x[2]};
    c3_parent = (ErgoActorSpec){.step = c3_parent_step, .capacity = (uint32_t)pl_x[1], .work_of = c3_work_of, .work_run = c3_work};
    ErgoActor *a = ergo_actor_spawn(&c3_parent, 0u, 0u);
    c3_wait_ready(0);
    int n = (int)pl_x[4];
    bool ended = false;
    uint64_t s[2];
    for (int i = 0; i < n && !ended; i++) {
        int op = (int)pl_x[5 + 2 * i];
        int v = (int)pl_x[6 + 2 * i];
        if (op == 3) {
            ErgoActor *old[4];
            for (int j = 0; j < c3_n; j++) {
                old[j] = atomic_load(&c3_slot[j]);
                ergo_actor_retain(old[j]);
            }
            (void)ergo_actor_live_state(a, s);
            int64_t g = (int64_t)s[1];
            void *o = NULL;
            uint32_t r = ergo_actor_ask(a, (void *)(intptr_t)(-5), &o);
            if (r != ERGO_SEND_OK) {
                line(9, -1, r == ERGO_SEND_FAILED ? 1 : 0, 0);
            }
            for (int j = 0; j < c3_n; j++) {
                line(12, j, ergo_actor_wait(old[j], NULL), 0);
                if (ergo_actor_send(old[j], (void *)(intptr_t)1) != ERGO_SEND_OK) {
                    line(15, j, 0, 0);
                }
                ergo_actor_release(old[j]);
            }
            c3_wait_ready(g + 1);
        } else if (op == 5) {
            (void)ergo_actor_live_state(a, s);
            line(2, (int64_t)s[0], (int64_t)s[1], 0);
        } else {
            int k = v;
            intptr_t e = -3;
            if (op == 0) {
                k = v / 8;
                e = v % 8 + 1;
            }
            ErgoActor *c = atomic_load(&c3_slot[k]);
            ergo_actor_retain(c);
            if (op == 0 || op == 1) {
                void *o = NULL;
                uint32_t r = ergo_actor_ask(c, (void *)e, &o);
                if (r != ERGO_SEND_OK) {
                    line(9, k, r == ERGO_SEND_FAILED ? 1 : 0, 0);
                }
                line(1, k, e, 0);
            } else {
                if (ergo_actor_send(c, (void *)(intptr_t)(op == 2 ? -2 : -1)) != ERGO_SEND_OK) {
                    line(9, k, 2, 0);
                }
                line(13, k, ergo_actor_wait(c, NULL), 0);
                if (op == 4) {
                    line(3, ergo_actor_wait(a, NULL), 0, 0);
                    ended = true;
                }
            }
            ergo_actor_release(c);
        }
    }
    if (!ended) {
        ergo_actor_stop(a);
        line(3, ergo_actor_wait(a, NULL), 0, 0);
    }
    for (int j = 0; j < c3_n; j++) {
        ErgoActor *c = atomic_exchange(&c3_slot[j], NULL);
        line(12, j, ergo_actor_wait(c, NULL), 0);
        ergo_actor_release(c);
    }
    ergo_actor_release(a);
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
    case 3:
        play_kids();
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

/* ---- --bench: the surface's costs, for docs/receipts/native-actors.md ---- */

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

/* ---- --conform-sup and --conform-shut: traces for `ergo conform` ----

   A seeded run logs, as JSON lines, the signals of a model in
   models/supervise where they happen: supervise.ergo's Design for a
   supervised actor whose restarts' fresh states may defect (a crash
   during a restart), and shutdown.ergo's Shutdown for a supervisor that
   ends while two adders start children. make test-actor-conform checks each
   trace against its model: the lines a run may log are the model's. Runs
   are deterministic (one worker, seeded), so a trace replays. */

static uint64_t cf_rng;

static uint32_t cf_next(uint32_t n) {
    cf_rng = cf_rng * 6364136223846793005ull + 1442695040888963407ull;
    return (uint32_t)((cf_rng >> 33) % n);
}

/* The supervised actor: msg 1 commits, 2 defects. */
static _Atomic int cf_settled;
static int cf_fresh_fail[8];
static _Atomic int cf_fresh_calls;
static _Atomic int cf_decides;

static uint32_t cf_step(ErgoActor *self, uint64_t *s, void *msg, void **out) {
    (void)self;
    (void)out;
    if ((intptr_t)msg == 2) {
        printf("{\"signal\":\"Crash\",\"args\":{\"inStep\":true}}\n");
        return ERGO_STEP_DEFECTED;
    }
    s[0]++;
    printf("{\"signal\":\"StepOk\"}\n");
    return ERGO_STEP_CONTINUE;
}

static uint32_t cf_fresh(ErgoActor *self, uint64_t s[2]) {
    (void)self;
    int i = atomic_fetch_add(&cf_fresh_calls, 1);
    s[0] = 0u;
    if (i < 8 && cf_fresh_fail[i]) {
        printf("{\"signal\":\"Fresh\",\"args\":{\"ok\":false}}\n");
        return ERGO_STEP_DEFECTED;
    }
    printf("{\"signal\":\"Fresh\",\"args\":{\"ok\":true}}\n");
    atomic_store(&cf_settled, 1);
    return 0u;
}

/* tasks.Restart{Limit: 2}, the model's budget. */
static int64_t cf_decide(void *ctx, ErgoActor *self) {
    (void)ctx;
    (void)self;
    return atomic_fetch_add(&cf_decides, 1) < 2 ? 0 : -1;
}

static const char *cf_exit_tag(uint32_t k) {
    switch (k) {
    case ERGO_EXIT_FINISHED:
        return "ExitDone";
    case ERGO_EXIT_HALTED:
        return "ExitHalted";
    case ERGO_EXIT_DEFECTED:
        return "ExitDefect";
    default:
        return "NotEnded";
    }
}

static void cf_sup_main(void *arg) {
    (void)arg;
    static const ErgoActorSpec spec = {.step = cf_step, .fresh = cf_fresh, .decide = cf_decide};
    for (int i = 0; i < 8; i++) {
        cf_fresh_fail[i] = cf_next(3u) == 0u;
    }
    ErgoActor *a = ergo_actor_supervise(&spec, 0u, 0u, NULL);
    uint64_t st[2];
    bool ended = false;
    /* The model's scope: five admitted envelopes. */
    for (int n = 0; n < 5 && !ended; n++) {
        uint32_t op = cf_next(4u);
        if (op == 0u) {
            printf("{\"signal\":\"Admit\",\"args\":{\"ask\":false}}\n");
            CHECK(ergo_actor_send(a, (void *)(intptr_t)1) == ERGO_SEND_OK);
        } else if (op == 1u) {
            printf("{\"signal\":\"Admit\",\"args\":{\"ask\":true}}\n");
            CHECK(ergo_actor_ask(a, (void *)(intptr_t)1, NULL) == ERGO_SEND_OK);
        } else {
            /* A crash: nothing is admitted until the restart settles. */
            atomic_store(&cf_settled, 0);
            printf("{\"signal\":\"Admit\",\"args\":{\"ask\":true}}\n");
            CHECK(ergo_actor_ask(a, (void *)(intptr_t)2, NULL) == ERGO_SEND_STOPPED);
            while (atomic_load(&cf_settled) == 0 && ergo_actor_exit_of(a, NULL, NULL) == ERGO_EXIT_NONE) {
                (void)ergo_sleep(1000u);
            }
            ended = ergo_actor_exit_of(a, NULL, NULL) != ERGO_EXIT_NONE;
        }
    }
    if (!ended) {
        /* A State read (no signal of the model) lets the queue run out. */
        (void)ergo_actor_live_state(a, st);
        if (cf_next(2u) == 0u) {
            printf("{\"signal\":\"Stop\"}\n");
            ergo_actor_stop(a);
            uint32_t k = ergo_actor_wait(a, NULL);
            printf("{\"signal\":\"StopEnds\",\"state\":{\"_tag\":\"Live\",\"w\":{\"running\":false,\"restarts\":%u,\"exit\":{\"_tag\":\"%s\"}}}}\n",
                   ergo_actor_restarts(a), cf_exit_tag(k));
        } else {
            printf("{\"signal\":\"Drain\"}\n");
            uint32_t k = ergo_actor_drain(a, NULL);
            printf("{\"signal\":\"Drained\",\"state\":{\"_tag\":\"Live\",\"w\":{\"running\":false,\"restarts\":%u,\"exit\":{\"_tag\":\"%s\"}}}}\n",
                   ergo_actor_restarts(a), cf_exit_tag(k));
        }
    } else {
        /* The end by the defect: the state the last line reached. */
        printf("{\"state\":{\"_tag\":\"Live\",\"w\":{\"running\":false,\"restarts\":%u,\"exit\":{\"_tag\":\"%s\"}}}}\n", ergo_actor_restarts(a),
               cf_exit_tag(ergo_actor_wait(a, NULL)));
    }
    ergo_actor_release(a);
}

/* The supervisor that ends while two adders start children. */
static ErgoSup *cf_sup;
static int cf_who[2] = {0, 1};

static const char *cf_ad(int i) {
    return i == 0 ? "A0" : "A1";
}

static void cf_child_end(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)ended;
    (void)kind;
    (void)value;
    printf("{\"signal\":\"ChildEnd\",\"args\":{\"a\":{\"_tag\":\"%s\"}}}\n", cf_ad(*(int *)ctx));
}

static ErgoActor *cf_start(void *env) {
    static const ErgoActorSpec kid = {.step = sv_step};
    printf("{\"signal\":\"Start\",\"args\":{\"a\":{\"_tag\":\"%s\"}}}\n", cf_ad(*(int *)env));
    ErgoActor *c = ergo_actor_spawn(&kid, 0u, 0u);
    (void)ergo_actor_monitor(c, cf_child_end, env);
    return c;
}

static void cf_adder(void *arg) {
    int i = *(int *)arg;
    /* Seeded yields place the add among the others. */
    for (uint32_t k = cf_next(4u); k > 0u; k--) {
        ergo_yield();
    }
    printf("{\"signal\":\"Begin\",\"args\":{\"a\":{\"_tag\":\"%s\"}}}\n", cf_ad(i));
    uint64_t id = 0;
    uint32_t r = ergo_sup_add(cf_sup, "k", ERGO_PERMANENT, cf_start, arg, &id);
    printf("{\"signal\":\"Answer\",\"args\":{\"a\":{\"_tag\":\"%s\"},\"ok\":%s}}\n", cf_ad(i), r == ERGO_SEND_OK ? "true" : "false");
}

static void cf_shut_main(void *arg) {
    (void)arg;
    ErgoSupPolicy p = {.strategy = ERGO_ONE_FOR_ONE, .max = 3u, .period_ns = 60000000000ull};
    cf_sup = ergo_sup_start(&p);
    ErgoFiber *f0 = ergo_spawn(cf_adder, &cf_who[0]);
    ErgoFiber *f1 = ergo_spawn(cf_adder, &cf_who[1]);
    for (uint32_t k = cf_next(6u); k > 0u; k--) {
        ergo_yield();
    }
    printf("{\"signal\":\"ShutBegin\"}\n");
    CHECK(ergo_sup_shutdown(cf_sup) == 0u);
    printf("{\"signal\":\"ShutDone\"}\n");
    (void)ergo_join(f0);
    (void)ergo_join(f1);
    ergo_sup_release(cf_sup);
}

int run_conform(const char *mode, uint64_t seed) {
    cf_rng = seed * 0x9e3779b97f4a7c15ull + 1u;
    atomic_store(&cf_fresh_calls, 0);
    atomic_store(&cf_decides, 0);
    ErgoSchedConfig c = det(seed);
    bool sup = strcmp(mode, "--conform-sup") == 0;
    CHECK(ergo_sched_run(&c, sup ? cf_sup_main : cf_shut_main, NULL, NULL) == 0);
    fflush(stdout);
    return atomic_load(&failures) != 0;
}
