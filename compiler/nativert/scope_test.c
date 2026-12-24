#define _GNU_SOURCE
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <unistd.h>

#include "fiber.h"
#include "scope.h"

/* The frame scopes' tests (make -C compiler/nativert test-scope, and its
   ASan and TSan builds), against scope.h: the release order of a frame's
   tasks and exit actions, a stop's cascade through a child blocked in the
   ring (I1), masks (I2), the refused late fork, join-all and race by the
   Go route's rules (rt MapSpan, RaceSpan), a scope of 1,000,000 short
   tasks whose memory is reused, and in the deterministic mode every
   schedule of the scenario models/scopes checks (machines Design and
   JoinAll), against the model's laws. No test waits on real time.

   Modes for the agreement and the receipt (docs/receipts/native-scopes.md):
   --script TEXT [SEED] plays a scope script (testdata/scope-events) in the
   deterministic mode and prints its events; --bench N ROUNDS forks and
   joins N children ROUNDS times in one scope on one worker. */

static int failures = 0;

#define CHECK(cond)                                                                                \
    do {                                                                                           \
        if (!(cond)) {                                                                             \
            fprintf(stderr, "scope_test: %s:%d: check failed: %s\n", __FILE__, __LINE__, #cond);  \
            failures++;                                                                            \
        }                                                                                          \
    } while (0)

static ErgoSchedConfig config(uint32_t workers) {
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = workers;
    return c;
}

/* ---- the event line ---- */

enum { LOG_MAX = 4096u };
static _Atomic uint32_t log_n;
static uint32_t log_ev[LOG_MAX];

static void ev(uint32_t e) {
    uint32_t i = atomic_fetch_add(&log_n, 1u);
    if (i < LOG_MAX) {
        log_ev[i] = e;
    }
}

static void log_reset(void) {
    atomic_store(&log_n, 0u);
}

/* The position of e's k-th occurrence, or -1. */
static int at(uint32_t e, uint32_t k) {
    uint32_t n = atomic_load(&log_n);
    for (uint32_t i = 0; i < n && i < LOG_MAX; i++) {
        if (log_ev[i] == e) {
            if (k == 0u) {
                return (int)i;
            }
            k--;
        }
    }
    return -1;
}

static uint32_t count(uint32_t e) {
    uint32_t c = 0u, n = atomic_load(&log_n);
    for (uint32_t i = 0; i < n && i < LOG_MAX; i++) {
        c += log_ev[i] == e;
    }
    return c;
}

/* ---- the scenario of models/scopes: R forks C1 (which forks G), an exit
   action E, C2; C1 and G wait in the ring; C2 fails or waits ---- */

enum { EV_G_END = 1, EV_C1_END, EV_C2_END, EV_E, EV_R_END, EV_C1_SCOPE };

typedef struct Scn {
    bool real_io;     /* wait on a socket read, else a sleep on the clock */
    bool join;        /* JoinAll: R joins C1 and C2 with ergo_tasks_all */
    bool c2_fail;
    int64_t stop_at;  /* main stops R after this many virtual ns; -1 never */
    int fds[3][2];
    uint32_t r_status;
    uint64_t r_failure;
} Scn;

static Scn *scn;

/* One wait in the ring; ERGO_RAISED (the interruption) when a stop cut it. */
static uint32_t ring_wait(int who, uint64_t ns) {
    if (scn->real_io) {
        uint8_t b[8];
        ErgoIoResult r = ergo_io_read(scn->fds[who][0], b, sizeof b, -1);
        if (r.status == ERGO_IO_CANCELED) {
            return ergo_check();
        }
        return ERGO_OK;
    }
    ErgoIoResult r = ergo_sleep(ns);
    if (r.status == ERGO_IO_CANCELED) {
        return ergo_check();
    }
    return ERGO_OK;
}

static uint32_t g_body(void *env, uint64_t *v, uint64_t *f) {
    (void)env, (void)f;
    uint32_t st = ring_wait(0, 1000u);
    ev(EV_G_END);
    *v = 3u;
    return st;
}

static uint32_t c1_body(void *env, uint64_t *v, uint64_t *f) {
    (void)env;
    ErgoScope s;
    ergo_scope_open(&s, false);
    ErgoTask *g = ergo_sched_go(&s, "G", g_body, NULL);
    CHECK(g != NULL);
    uint32_t st = ring_wait(1, 2000u);
    st = ergo_scope_end(&s, st, f);
    ev(EV_C1_SCOPE);
    ev(EV_C1_END);
    *v = 1u;
    return st;
}

static uint32_t c2_body(void *env, uint64_t *v, uint64_t *f) {
    (void)env;
    uint32_t st = ERGO_OK;
    if (scn->c2_fail) {
        *f = 7u;
        st = ERGO_FAILED;
    } else {
        st = ring_wait(2, 1500u);
    }
    ev(EV_C2_END);
    *v = 2u;
    return st;
}

static uint32_t e_action(void *env) {
    (void)env;
    ev(EV_E);
    return ERGO_OK;
}

static uint32_t pair_body(void *env, uint32_t i, uint64_t *v, uint64_t *f) {
    return i == 0u ? c1_body(env, v, f) : c2_body(env, v, f);
}

static uint32_t r_body(void *env, uint64_t *v, uint64_t *f) {
    (void)env;
    ErgoScope s;
    ergo_scope_open(&s, false);
    uint32_t st = ERGO_OK;
    if (scn->join) {
        ergo_scope_on_exit(&s, e_action, NULL);
        uint64_t vals[2] = { 0u, 0u };
        st = ergo_tasks_all("join", 2u, 2u, pair_body, NULL, vals, f);
        if (st == ERGO_OK) {
            CHECK(vals[0] == 1u && vals[1] == 2u);
        }
    } else {
        CHECK(ergo_sched_go(&s, "C1", c1_body, NULL) != NULL);
        ergo_scope_on_exit(&s, e_action, NULL);
        CHECK(ergo_sched_go(&s, "C2", c2_body, NULL) != NULL);
    }
    st = ergo_scope_end(&s, st, f);
    ev(EV_R_END);
    *v = 9u;
    return st;
}

static void scn_main(void *arg) {
    (void)arg;
    ErgoScope s;
    ergo_scope_open(&s, false);
    ErgoTask *r = ergo_sched_go(&s, "R", r_body, NULL);
    if (scn->stop_at >= 0) {
        if (scn->stop_at > 0) {
            ergo_sleep((uint64_t)scn->stop_at);
        }
        scn->r_status = ergo_task_stop(r);
    } else {
        uint64_t v = 0u;
        scn->r_failure = 0u;
        scn->r_status = ergo_task_wait(r, &v, &scn->r_failure);
    }
    if (scn->r_status == ERGO_RAISED) {
        ErgoCause c = ergo_raised_take();
        ergo_cause_free(&c);
    }
    uint64_t none = 0u;
    CHECK(ergo_scope_end(&s, ERGO_OK, &none) == ERGO_OK);
}

/* a came before b, when both happened. */
static bool before(uint32_t a, uint32_t b) {
    int i = at(a, 0), j = at(b, 0);
    return i < 0 || j < 0 || i < j;
}

/* The laws of models/scopes on one run's events. A join whose caller was
   stopped first starts no child; every other task runs once. */
static void scn_laws(const Scn *c) {
    uint32_t want = c->join && c->stop_at >= 0 ? count(EV_C1_END) : 1u;
    CHECK(count(EV_R_END) == 1u && count(EV_C1_END) == want && count(EV_G_END) == want && count(EV_C1_SCOPE) == want);
    CHECK(c->join && c->stop_at >= 0 ? count(EV_C2_END) <= 1u : count(EV_C2_END) == 1u);
    /* NoOutlive: a scope's end returns after its tasks ended. */
    CHECK(before(EV_G_END, EV_C1_SCOPE));
    CHECK(before(EV_C1_END, EV_R_END) && before(EV_C2_END, EV_R_END));
    /* FinalizerOnce: once, after C2 (registered after it) was drained and
       before C1's release; a stopped C1 may end before that. */
    CHECK(count(EV_E) == 1u && before(EV_E, EV_R_END));
    if (!c->join) {
        CHECK(before(EV_C2_END, EV_E));
        CHECK(c->stop_at >= 0 || before(EV_E, EV_C1_END));
    } else {
        CHECK(before(EV_C1_END, EV_E) && before(EV_C2_END, EV_E));
    }
    /* FirstFailureWins: an unstopped join of a failing C2 fails with its
       failure; a wait of R that was not stopped is its exit. */
    if (c->stop_at < 0) {
        if (c->join && c->c2_fail) {
            CHECK(c->r_status == ERGO_FAILED && c->r_failure == 7u);
        } else {
            CHECK(c->r_status == ERGO_OK);
        }
    } else {
        CHECK(c->r_status == ERGO_OK);
    }
}

static void scn_real(uint32_t workers, bool join, bool c2_fail) {
    Scn c;
    memset(&c, 0, sizeof c);
    c.real_io = true;
    c.join = join;
    c.c2_fail = c2_fail;
    c.stop_at = -1;
    for (int i = 0; i < 3; i++) {
        CHECK(socketpair(AF_UNIX, SOCK_STREAM, 0, c.fds[i]) == 0);
    }
    /* Close mode: R's end stops every task in the ring (the I1 path);
       join mode with a failing C2: the join stops C1, whose end stops G. */
    scn = &c;
    log_reset();
    ErgoSchedConfig cfg = config(workers);
    CHECK(ergo_sched_run(&cfg, scn_main, NULL, NULL) == 0);
    scn_laws(&c);
    for (int i = 0; i < 3; i++) {
        close(c.fds[i][0]);
        close(c.fds[i][1]);
    }
}

/* ---- every schedule in the deterministic mode ---- */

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

enum { SCHEDULE_CAP = 4000u };

static uint32_t scn_explore(bool join, bool c2_fail, int64_t stop_at) {
    static Explore e;
    memset(&e, 0, sizeof e);
    Scn c;
    uint32_t runs = 0u;
    do {
        memset(&c, 0, sizeof c);
        c.join = join;
        c.c2_fail = c2_fail;
        c.stop_at = stop_at;
        scn = &c;
        log_reset();
        e.depth = 0u;
        ErgoSchedConfig cfg = config(1u);
        cfg.deterministic = true;
        cfg.seed = 1u;
        cfg.hooks.pick = explore_pick;
        cfg.hooks.ctx = &e;
        CHECK(ergo_sched_run(&cfg, scn_main, NULL, NULL) == 0);
        CHECK(!e.overflow);
        scn_laws(&c);
        runs++;
    } while (runs < SCHEDULE_CAP && explore_next(&e));
    return runs;
}

static void test_model_schedules(void) {
    static const int64_t stops[] = { -1, 0, 500, 1200, 1700, 2500 };
    uint32_t total = 0u;
    for (int j = 0; j < 2; j++) {
        for (int f = 0; f < 2; f++) {
            for (unsigned k = 0; k < sizeof stops / sizeof stops[0]; k++) {
                total += scn_explore(j != 0, f != 0, stops[k]);
            }
        }
    }
    printf("scope_test: %u schedules of the models/scopes scenario\n", total);
}

/* ---- masks (I2) and the refused late fork ---- */

static uint32_t mask_body(void *env, uint64_t *v, uint64_t *f) {
    (void)env, (void)f;
    ergo_mask();
    ErgoIoResult r = ergo_sleep(1000u); /* the stop does not cut it */
    CHECK(r.status == ERGO_IO_OK);
    CHECK(ergo_check() == ERGO_OK);
    ergo_unmask();
    *v = 1u;
    return ergo_check(); /* the pending stop, now observed */
}

static ErgoScope *late_scope;

static uint32_t nothing(void *env, uint64_t *v, uint64_t *f) {
    (void)env, (void)f;
    *v = 0u;
    return ERGO_OK;
}

/* An exit action's own fork: shielded from the ending task's stop, and
   drained when the action ends. */
static uint32_t shielded_sleeper(void *env, uint64_t *v, uint64_t *f) {
    (void)env, (void)f;
    ErgoIoResult r = ergo_sleep(800u);
    CHECK(r.status == ERGO_IO_OK);
    ev(EV_G_END);
    *v = 0u;
    return ERGO_OK;
}

static uint32_t forking_action(void *env) {
    ErgoScope *s = (ErgoScope *)env;
    ErgoTask *t = ergo_sched_go(s, "in-action", shielded_sleeper, NULL);
    CHECK(t != NULL);
    uint64_t v = 0u, f = 0u;
    /* Masked: an uninterruptible wait, and no stop reached the child. */
    CHECK(ergo_task_wait(t, &v, &f) == ERGO_OK);
    return ERGO_OK;
}

static uint32_t stopped_with_action(void *env, uint64_t *v, uint64_t *f) {
    (void)env;
    ErgoScope s;
    ergo_scope_open(&s, false);
    ergo_scope_on_exit(&s, forking_action, &s);
    ergo_sleep(1000000u);
    *v = 0u;
    uint32_t st = ergo_scope_end(&s, ergo_check(), f);
    ev(EV_E);
    return st;
}

static void mask_main(void *arg) {
    (void)arg;
    ErgoScope s;
    ergo_scope_open(&s, false);
    ErgoTask *m = ergo_sched_go(&s, "mask", mask_body, NULL);
    ergo_sleep(10u);
    CHECK(ergo_task_stop(m) == ERGO_OK);

    /* A fork on a scope that has ended: a defect, no task (law R9). */
    ErgoScope ended;
    ergo_scope_open(&ended, false);
    uint64_t none = 0u;
    CHECK(ergo_scope_end(&ended, ERGO_OK, &none) == ERGO_OK);
    late_scope = &ended;
    CHECK(ergo_sched_go(late_scope, "late", nothing, NULL) == NULL);
    ErgoCause c = ergo_raised_take();
    CHECK(ergo_cause_defects(&c) == 1u && c.interrupted == 0u);
    ergo_cause_free(&c);

    log_reset();
    ErgoTask *a = ergo_sched_go(&s, "action", stopped_with_action, NULL);
    ergo_sleep(10u);
    CHECK(ergo_task_stop(a) == ERGO_OK);
    CHECK(at(EV_G_END, 0) >= 0 && at(EV_G_END, 0) < at(EV_E, 0));
    CHECK(ergo_scope_end(&s, ERGO_OK, &none) == ERGO_OK);
}

static void test_masks(void) {
    ErgoSchedConfig c = config(1u);
    c.deterministic = true;
    c.seed = 3u;
    CHECK(ergo_sched_run(&c, mask_main, NULL, NULL) == 0);
}

/* ---- join-all and race (rt MapSpan, RaceSpan) on the virtual clock ---- */

static uint32_t stepped(void *env, uint32_t i, uint64_t *v, uint64_t *f) {
    const uint32_t *plan = (const uint32_t *)env; /* plan[0]: the failing index or 99; plan[1]: race */
    uint64_t ns = plan[1] != 0u ? (i == 2u || i == 5u ? 10u : 1000u + i) : 10u * (i + 1u);
    ErgoIoResult r = ergo_sleep(ns);
    if (r.status == ERGO_IO_CANCELED) {
        ev(100u + i);
        return ergo_check();
    }
    if (i == plan[0]) {
        *f = 40u + i;
        return ERGO_FAILED;
    }
    *v = 10u * i;
    return ERGO_OK;
}

static void groups_main(void *arg) {
    (void)arg;
    uint64_t vals[8], fail = 0u, v = 0u;
    uint32_t plan[2] = { 99u, 0u };
    memset(vals, 0, sizeof vals);
    CHECK(ergo_tasks_all("all", 8u, 3u, stepped, plan, vals, &fail) == ERGO_OK);
    for (uint32_t i = 0; i < 8u; i++) {
        CHECK(vals[i] == 10u * i);
    }
    /* Index 3 fails first: the running ones (4 and 5, limit 3) are
       stopped, none starts after, the exit is its failure. */
    log_reset();
    plan[0] = 3u;
    CHECK(ergo_tasks_all("all", 8u, 3u, stepped, plan, vals, &fail) == ERGO_FAILED && fail == 43u);
    CHECK(count(104u) == 1u && count(105u) == 1u && count(106u) == 0u && count(107u) == 0u);
    /* Race: 2 and 5 end at the same instant; the lowest index wins and
       the rest are stopped. */
    log_reset();
    plan[0] = 99u;
    plan[1] = 1u;
    CHECK(ergo_tasks_race("race", 8u, stepped, plan, &v, &fail) == ERGO_OK && v == 20u);
    CHECK(count(100u) == 1u && count(102u) == 0u && count(107u) == 1u);
    /* A join of no calls, a race of none. */
    CHECK(ergo_tasks_all("none", 0u, 1u, stepped, plan, vals, &fail) == ERGO_OK);
    CHECK(ergo_tasks_race("none", 0u, stepped, plan, &v, &fail) == ERGO_RAISED);
    ErgoCause c = ergo_raised_take();
    CHECK(ergo_cause_defects(&c) == 1u);
    ergo_cause_free(&c);
}

static void test_groups(void) {
    for (uint64_t seed = 1; seed <= 6; seed++) {
        ErgoSchedConfig c = config(1u);
        c.deterministic = true;
        c.seed = seed;
        CHECK(ergo_sched_run(&c, groups_main, NULL, NULL) == 0);
    }
}

/* ---- 1,000,000 short tasks in one scope ---- */

/* TSan keeps a shadow per fiber it saw: about a tenth of the tasks there
   (a multiple of BATCH). */
#if defined(ERGO_TSAN)
enum { MILLION = 102400u, BATCH = 64u };
#else
enum { MILLION = 1000000u, BATCH = 64u };
#endif

static uint32_t short_body(void *env, uint64_t *v, uint64_t *f) {
    (void)f;
    *v = (uint64_t)(uintptr_t)env;
    return ERGO_OK;
}

static uint32_t short_index(void *env, uint32_t i, uint64_t *v, uint64_t *f) {
    (void)env, (void)f;
    *v = i;
    return ERGO_OK;
}

static uint64_t million_sum;

static void million_main(void *arg) {
    uint64_t *values = (uint64_t *)arg;
    ErgoScope s;
    ergo_scope_open(&s, false);
    uint64_t sum = 0u, fail = 0u;
    ErgoTask *hs[BATCH];
    for (uint32_t i = 0; i < MILLION; i += BATCH) {
        for (uint32_t j = 0; j < BATCH; j++) {
            hs[j] = ergo_sched_go(&s, "short", short_body, (void *)(uintptr_t)(i + j));
        }
        for (uint32_t j = 0; j < BATCH; j++) {
            uint64_t v = 0u;
            CHECK(ergo_task_wait(hs[j], &v, &fail) == ERGO_OK);
            sum += v;
        }
    }
    CHECK(s.n == 0u);
    CHECK(ergo_scope_end(&s, ERGO_OK, &fail) == ERGO_OK);
    CHECK(ergo_tasks_all("map", MILLION, 256u, short_index, NULL, values, &fail) == ERGO_OK);
    for (uint32_t i = 0; i < MILLION; i++) {
        sum += values[i];
    }
    million_sum = sum;
}

static void test_million(uint32_t workers) {
    uint64_t *values = (uint64_t *)calloc(MILLION, sizeof(uint64_t));
    ErgoScopeStats before = ergo_scope_stats();
    ErgoSchedConfig c = config(workers);
    ErgoSchedStats st;
    CHECK(ergo_sched_run(&c, million_main, values, &st) == 0);
    ErgoScopeStats after = ergo_scope_stats();
    uint64_t want = (uint64_t)MILLION * (MILLION - 1u);
    CHECK(million_sum == want);
    /* A fork allocates nothing; the map's group is one allocation; the
       slots are the live tasks' (a batch, the map's limit), reused. */
    CHECK(after.entry_allocs == before.entry_allocs);
    CHECK(after.group_allocs == before.group_allocs + 1u);
    CHECK(after.defect_allocs == before.defect_allocs);
    CHECK(st.spawns >= 2u * MILLION);
    CHECK(st.stack_slots <= 4096u);
    printf("scope_test: %u short tasks on %u workers: %llu stack slots carved\n", 2u * MILLION, st.workers, (unsigned long long)st.stack_slots);
    free(values);
}

/* ---- scripts (testdata/scope-events): a fork tree with sleeps on the
   virtual clock, exit actions, waits, stops, failures and defects ---- */

enum { SCRIPT_TASKS = 16u, SCRIPT_OPS = 32u, MS = 1000000u };
enum { OP_FORK = 1, OP_EXIT = 2, OP_SLEEP = 3, OP_WAIT = 4, OP_STOP = 5, OP_VALUE = 6, OP_FAIL = 7, OP_DIE = 8 };
enum { S_BEGIN = 1, S_SLEPT = 2, S_WAITED = 3, S_STOPPED = 4, S_EXIT = 5, S_END = 6, S_MAIN = 7 };

typedef struct Script {
    uint32_t n;
    uint32_t len[SCRIPT_TASKS];
    uint32_t op[SCRIPT_TASKS][SCRIPT_OPS];
} Script;

static Script script;

static bool script_parse(const char *text) {
    memset(&script, 0, sizeof script);
    script.n = 1u;
    const char *p = text;
    while (*p != '\0') {
        if (*p == '/') {
            if (++script.n > SCRIPT_TASKS) {
                return false;
            }
            p++;
            continue;
        }
        if (*p == ',') {
            p++;
            continue;
        }
        char *end = NULL;
        unsigned long v = strtoul(p, &end, 10);
        if (end == p) {
            return false;
        }
        uint32_t t = script.n - 1u;
        if (script.len[t] >= SCRIPT_OPS) {
            return false;
        }
        script.op[t][script.len[t]++] = (uint32_t)v;
        p = end;
    }
    return true;
}

/* The script's events in the order they happened, for script_orders. */
typedef struct ScriptEvent {
    uint32_t task, code, arg;
} ScriptEvent;

enum { SCRIPT_EVENTS = SCRIPT_TASKS * SCRIPT_OPS * 2u };
static ScriptEvent script_events[SCRIPT_EVENTS];
static uint32_t script_nevents;

static void say(uint32_t task, uint32_t code, uint64_t arg) {
    CHECK(script_nevents < SCRIPT_EVENTS);
    if (script_nevents < SCRIPT_EVENTS) {
        script_events[script_nevents++] = (ScriptEvent){task, code, (uint32_t)arg};
    }
    printf("%llu %u %u %llu\n", (unsigned long long)(ergo_now() / MS), task, code, (unsigned long long)arg);
}

/* emit is an interruption point, as the Go route's (a capability call). */
static uint32_t emit(uint32_t task, uint32_t code, uint64_t arg) {
    uint32_t st = ergo_check();
    if (st == ERGO_OK) {
        say(task, code, arg);
    }
    return st;
}

static uint32_t say_action(void *env) {
    uint64_t x = (uint64_t)(uintptr_t)env;
    say((uint32_t)(x >> 32), S_EXIT, x & 0xffffffffu);
    return ERGO_OK;
}

static uint64_t exit_code(uint32_t kind, uint64_t v, uint64_t f) {
    switch (kind) {
    case ERGO_EXIT_DONE:
        return 100u + v;
    case ERGO_EXIT_FAILED:
        return 200u + f;
    case ERGO_EXIT_DEFECTED:
        return 300u;
    default:
        return 400u;
    }
}

static uint32_t script_task(void *env, uint64_t *v, uint64_t *f) {
    uint32_t id = (uint32_t)(uintptr_t)env;
    ErgoScope s;
    ergo_scope_open(&s, false);
    ErgoTask *hs[SCRIPT_TASKS];
    memset(hs, 0, sizeof hs);
    uint32_t st = emit(id, S_BEGIN, 0u);
    uint32_t end = OP_VALUE;
    uint32_t end_arg = 0u;
    for (uint32_t i = 0; st == ERGO_OK && i < script.len[id]; i++) {
        uint32_t k = script.op[id][i] / 10000u, a = script.op[id][i] % 10000u;
        switch (k) {
        case OP_FORK:
            hs[a] = ergo_sched_go(&s, "script", script_task, (void *)(uintptr_t)a);
            break;
        case OP_EXIT:
            ergo_scope_on_exit(&s, say_action, (void *)(uintptr_t)(((uint64_t)id << 32) | a));
            break;
        case OP_SLEEP:
            if ((st = ergo_check()) == ERGO_OK) {
                if (ergo_sleep((uint64_t)a * MS).status == ERGO_IO_CANCELED) {
                    st = ergo_check();
                } else {
                    st = emit(id, S_SLEPT, a);
                }
            }
            break;
        case OP_WAIT: {
            uint64_t cv = 0u, cf = 0u;
            if ((st = ergo_check()) == ERGO_OK) {
                uint32_t kind = 0u;
                st = ergo_task_exit_of(hs[a], &kind, &cv, &cf);
                hs[a] = NULL;
                if (st == ERGO_OK) {
                    st = emit(id, S_WAITED, a * 1000u + exit_code(kind, cv, cf));
                }
            }
            break;
        }
        case OP_STOP:
            st = ergo_task_stop(hs[a]);
            hs[a] = NULL;
            if (st == ERGO_OK) {
                st = emit(id, S_STOPPED, a);
            }
            break;
        default:
            end = k;
            end_arg = a;
            break;
        }
    }
    if (st == ERGO_OK) {
        st = emit(id, S_END, 0u);
    }
    if (st == ERGO_OK) {
        if (end == OP_FAIL) {
            *f = end_arg;
            st = ERGO_FAILED;
        } else if (end == OP_DIE) {
            st = ergo_defect("script: die");
        } else {
            *v = end_arg;
        }
    }
    return ergo_scope_end(&s, st, f);
}

static void script_main(void *arg) {
    (void)arg;
    ErgoScope s;
    ergo_scope_open(&s, false);
    ErgoTask *r = ergo_sched_go(&s, "root", script_task, (void *)(uintptr_t)0u);
    uint64_t v = 0u, f = 0u;
    uint32_t kind = 0u;
    CHECK(ergo_task_exit_of(r, &kind, &v, &f) == ERGO_OK);
    say(99u, S_MAIN, exit_code(kind, v, f));
    uint64_t none = 0u;
    ergo_scope_end(&s, ERGO_OK, &none);
}

/* The position of the last event of task k's subtree, or -1. A task's
   parent has a lower number, so the walk up ends. */
static int64_t script_last(const uint32_t *parent, uint32_t k) {
    int64_t at = -1;
    for (uint32_t i = 0; i < script_nevents; i++) {
        uint32_t t = script_events[i].task;
        while (t != k && t != 0u && t < script.n) {
            t = parent[t];
        }
        if (t == k) {
            at = i;
        }
    }
    return at;
}

/* The position of the event of task t's exit action at op j, or -1. Exit
   actions run last in, first out, so of the actions with one argument the
   first registered is the last event. */
static int64_t script_exit_at(uint32_t t, uint32_t j) {
    uint32_t before = 0u;
    for (uint32_t i = 0; i < j; i++) {
        before += script.op[t][i] == script.op[t][j];
    }
    for (uint32_t i = script_nevents; i > 0u; i--) {
        ScriptEvent e = script_events[i - 1u];
        if (e.task == t && e.code == S_EXIT && e.arg == script.op[t][j] % 10000u && before-- == 0u) {
            return i - 1u;
        }
    }
    return -1;
}

/* The orders the scope rules define across tasks, which a record of each
   task's own events does not hold: a Wait or a Stop of a task follows every
   event of its subtree, and an exit action follows every event of a task
   forked after it. */
static void script_orders(void) {
    uint32_t parent[SCRIPT_TASKS] = {0};
    for (uint32_t t = 0; t < script.n; t++) {
        for (uint32_t i = 0; i < script.len[t]; i++) {
            if (script.op[t][i] / 10000u == OP_FORK) {
                parent[script.op[t][i] % 10000u] = t;
            }
        }
    }
    for (uint32_t i = 0; i < script_nevents; i++) {
        ScriptEvent e = script_events[i];
        if (e.code == S_WAITED || e.code == S_STOPPED) {
            CHECK(script_last(parent, e.code == S_WAITED ? e.arg / 1000u : e.arg) < (int64_t)i);
        }
    }
    for (uint32_t t = 0; t < script.n; t++) {
        for (uint32_t j = 0; j < script.len[t]; j++) {
            int64_t ran = script.op[t][j] / 10000u == OP_EXIT ? script_exit_at(t, j) : -1;
            for (uint32_t i = j + 1u; ran >= 0 && i < script.len[t]; i++) {
                if (script.op[t][i] / 10000u == OP_FORK) {
                    CHECK(script_last(parent, script.op[t][i] % 10000u) < ran);
                }
            }
        }
    }
}

static int run_script(const char *text, uint64_t seed) {
    if (!script_parse(text)) {
        fprintf(stderr, "scope_test: a malformed script\n");
        return 2;
    }
    ErgoSchedConfig c = config(1u);
    c.deterministic = true;
    c.seed = seed;
    CHECK(ergo_sched_run(&c, script_main, NULL, NULL) == 0);
    script_orders();
    fflush(stdout);
    return failures != 0;
}

/* ---- the receipt's fork+join ---- */

static uint32_t bench_n, bench_rounds;

static void bench_main(void *arg) {
    (void)arg;
    ErgoTask *hs[64];
    uint64_t f = 0u, sum = 0u;
    for (uint32_t r = 0; r < bench_rounds; r++) {
        ErgoScope s;
        ergo_scope_open(&s, false);
        for (uint32_t j = 0; j < bench_n; j++) {
            hs[j] = ergo_sched_go(&s, "b", short_body, (void *)(uintptr_t)j);
        }
        for (uint32_t j = 0; j < bench_n; j++) {
            uint64_t v = 0u;
            ergo_task_wait(hs[j], &v, &f);
            sum += v;
        }
        ergo_scope_end(&s, ERGO_OK, &f);
    }
    CHECK(sum == (uint64_t)bench_rounds * bench_n * (bench_n - 1u) / 2u);
}

int main(int argc, char **argv) {
    if (argc >= 3 && strcmp(argv[1], "--script") == 0) {
        return run_script(argv[2], argc >= 4 ? strtoull(argv[3], NULL, 10) : 1u);
    }
    if (argc == 4 && strcmp(argv[1], "--bench") == 0) {
        bench_n = (uint32_t)strtoul(argv[2], NULL, 10);
        bench_rounds = (uint32_t)strtoul(argv[3], NULL, 10);
        if (bench_n == 0u || bench_n > 64u) {
            return 2;
        }
        ErgoSchedConfig c = config(1u);
        CHECK(ergo_sched_run(&c, bench_main, NULL, NULL) == 0);
        return failures != 0;
    }
    scn_real(1u, false, false);
    scn_real(4u, false, false);
    scn_real(1u, true, true);
    scn_real(4u, true, true);
    test_masks();
    test_groups();
    test_model_schedules();
    test_million(1u);
    test_million(4u);
    if (failures != 0) {
        fprintf(stderr, "scope_test: %d check(s) failed\n", failures);
        return 1;
    }
    printf("scope_test: all checks passed\n");
    return 0;
}
