/* ergo_deadline_pop_test.c: std/timeout's PopBefore and PopWithin on the
   compiled tier (ergo_timeline.c's ergo_deadline_pop over ergo_queue.c's
   ergo_queue_pop_or), run by make test-deadline-pop under ThreadSanitizer
   on two workers, hosted (TASK_SRCS). The cases are the interpreter's
   two laws (compiler/nb2/interp/timeline.ergo): DeadlinePopTakesInGosOrder
   (what is there, in Go's order) and PopBeforeWakesAtItsDeadline (a
   parked taker ends at the first of a Push, the fire and a stop); then
   the races testdata/tla/DeadlinePop.tla names: a Push, an End or a stop
   on one worker and the fire (a Manual's Advance) on the other, for one
   parked taker. Exit status 0 when every law holds; a broken law writes
   its name to standard error. */
#include "ergo_rt.h"
#include "fiber.h"

static int failures;

static void say(const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)s, n);
}

#define LAW(name, cond)                                   \
    do {                                                  \
        if (!(cond)) {                                    \
            say("ergo_deadline_pop_test: " name "\n");    \
            failures++;                                   \
        }                                                 \
    } while (0)

typedef int64_t (*BoxedFn)(void *clo, const void *arg, void *out);

/* One parked taker's world: its queue (capacity 1, of int), Manual
   timeline and deadline; the taker's answer (status, value) once it
   ended, and whether it reached its pop. */
typedef struct PopCase {
    void *q;
    void *tl;
    void *dl;
    void *taker;
    int64_t status;
    int64_t value;
    int64_t started;
    int64_t kind;
} PopCase;

/* A closure cell as compiler/nb2/emit lays it out (thunk, boxed entry,
   descriptor), then the case it works on; shared, as a value that
   crosses tasks is. */
typedef struct PopClo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    PopCase *c;
    int64_t index;
} PopClo;

static void *pop_spawn(BoxedFn fn, PopCase *c, int64_t index) {
    PopClo *k = (PopClo *)ergo_rc_alloc(sizeof(PopClo), 0u, ERGO_RC_FLAG_SHARED);
    k->thunk = NULL;
    k->boxed = fn;
    k->desc = NULL;
    k->c = c;
    k->index = index;
    void *t = ergo_task_spawn(k, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(k);
    return t;
}

static void pop_join(void *t) {
    ergo_task_join(t);
    ergo_handle_drop(t);
}

static void pop_world(PopCase *c, int64_t armed, int64_t d) {
    c->q = ergo_queue_new(&ergo_desc_int64, 1);
    c->tl = ergo_timeline_new(0, 0);
    void *al = ergo_timeline_alarms(c->tl);
    c->dl = ergo_deadline_new(al);
    ergo_handle_drop(al);
    if (armed) {
        ergo_deadline_arm(c->dl, d);
    }
    c->taker = NULL;
    c->status = -5;
    c->value = -5;
    c->started = 0;
}

static void pop_world_drop(PopCase *c) {
    ergo_handle_drop(c->dl);
    ergo_handle_drop(c->tl);
    ergo_handle_drop(c->q);
}

/* The taker: PopBefore(q, dl) once, its answer kept in the case; a
   stopped one unwinds in the pop, so the case keeps its -5 and -5. */
static int64_t pop_taker(void *clo, const void *arg, void *out) {
    (void)arg;
    PopCase *c = ((PopClo *)clo)->c;
    __atomic_store_n(&c->started, 1, __ATOMIC_RELEASE);
    int64_t pair[2] = { -7, -7 };
    ergo_deadline_pop(pair, c->dl, c->q, 8u);
    c->status = pair[0];
    c->value = pair[1];
    *(int64_t *)out = 0;
    return 0;
}

/* Starts the taker and waits until it parked in its pop (its fiber's
   state), so no Advance moves the time while it reads it (ergo_alarms_now
   reads it unlocked) and a later Push finds it waiting. */
static void pop_start(PopCase *c) {
    c->taker = pop_spawn(pop_taker, c, 0);
    ErgoFiber *f = (ErgoFiber *)*ergo_task_fiber_word(c->taker);
    for (;;) {
        uint32_t st = atomic_load(&f->state);
        if (__atomic_load_n(&c->started, __ATOMIC_ACQUIRE) != 0 && (st == ERGO_FIBER_PARKED || st == ERGO_FIBER_ENDED)) {
            break;
        }
        ergo_yield();
    }
}

/* ---- DeadlinePopTakesInGosOrder: a value in the queue (pushed, ended or
   not, fired or not), then Closed on an ended, empty queue, then Expired
   when the deadline armed for d has fired (a virtual timeline advanced
   x >= d), taking the fire. The case with none of them parks: it is the
   next law's. */
static int64_t order_ok, order_cases;

static void order_law(void) {
    for (int64_t pushed = 0; pushed < 2; pushed++) {
        for (int64_t ended = 0; ended < 2; ended++) {
            for (int64_t d = 1; d <= 8; d++) {
                for (int64_t x = 0; x < 16; x++) {
                    if (!pushed && !ended && x < d) {
                        continue;
                    }
                    int64_t want = pushed ? 7 : ended ? 1000 : 2000;
                    void *q = ergo_queue_new(&ergo_desc_int64, 1);
                    if (pushed) {
                        (void)ergo_queue_push(q, &(int64_t){ 7 });
                    }
                    if (ended) {
                        ergo_queue_end(q);
                    }
                    void *tl = ergo_vtimeline_new(0, 0);
                    void *al = ergo_timeline_alarms(tl);
                    void *dl = ergo_deadline_new(al);
                    ergo_deadline_arm(dl, d);
                    ergo_timeline_advance(tl, x);
                    int64_t pair[2] = { -7, -7 };
                    ergo_deadline_pop(pair, dl, q, 8u);
                    int64_t got = 1000 * pair[0] + pair[1];
                    /* Expired takes the fire; a value or Closed leaves it. */
                    int64_t armed_after = ergo_deadline_armed(dl);
                    int64_t armed_want = want == 2000 ? 0 : 1;
                    order_cases++;
                    order_ok += got == want && armed_after == armed_want && ergo_timeline_sleepers(tl) == 0;
                    ergo_handle_drop(dl);
                    ergo_handle_drop(al);
                    ergo_handle_drop(tl);
                    ergo_handle_drop(q);
                }
            }
        }
    }
}

/* ---- PopBeforeWakesAtItsDeadline: a task parked in ergo_deadline_pop on
   a Manual ends at the first of the push at g, the fire at d (when armed)
   and a stop at s, the three at distinct instants, as Go's popBefore
   does: the value at g; Expired at d, the 7 pushed later left in the
   queue; stopped at s, having taken nothing, so the 7 is still there. A
   deadline that is not armed waits as Pop does. Once the taker ended,
   its waiter is out of the heap (Sleepers 0) before the time moves on. */
enum { WAKE_SIDE = 4, WAKE_DRIVERS = 8 };

static int64_t wake_ok[WAKE_DRIVERS], wake_cases[WAKE_DRIVERS];

static int64_t wake_case(int64_t a, int64_t b, int64_t s3, int64_t armed) {
    int64_t g = 1 + 3 * a, d = 2 + 3 * b, s = 3 + 3 * s3;
    int64_t fires = armed && d < g && d < s;
    int64_t stopped = s < g && !(armed && d < s);
    PopCase c;
    pop_world(&c, armed, d);
    pop_start(&c);
    int64_t end = g > d ? g : d;
    end = end > s ? end : s;
    int64_t clean = 1;
    int64_t joined = 0;
    /* A waiter left in the heap is a frame that is gone: the time stops
       there, so no Advance follows it. */
    for (int64_t t = 1; t <= end && clean; t++) {
        ergo_timeline_advance(c.tl, 1);
        if (t == g) {
            (void)ergo_queue_push(c.q, &(int64_t){ 7 });
            if (!joined) {
                ergo_task_join(c.taker);
                joined = 1;
                clean &= ergo_timeline_sleepers(c.tl) == 0;
            }
        }
        if (t == s && !joined) {
            ergo_task_stop_join(c.taker);
            joined = 1;
            clean &= ergo_timeline_sleepers(c.tl) == 0;
        }
    }
    int64_t len = ergo_queue_len(c.q);
    int64_t ok;
    if (fires) {
        ok = c.status == 2 && c.value == 0 && len == 1 && ergo_deadline_armed(c.dl) == 0;
    } else if (stopped) {
        ok = c.status == -5 && c.value == -5 && len == 1;
    } else {
        ok = c.status == 0 && c.value == 7 && len == 0;
    }
    ergo_handle_drop(c.taker);
    pop_world_drop(&c);
    return ok && clean;
}

static int64_t wake_driver(void *clo, const void *arg, void *out) {
    (void)arg;
    int64_t me = ((PopClo *)clo)->index;
    int64_t n = 0;
    for (int64_t i = me; i < WAKE_SIDE * WAKE_SIDE * WAKE_SIDE * 2; i += WAKE_DRIVERS) {
        int64_t a = i % WAKE_SIDE, b = (i / WAKE_SIDE) % WAKE_SIDE, s3 = (i / (WAKE_SIDE * WAKE_SIDE)) % WAKE_SIDE;
        int64_t armed = i / (WAKE_SIDE * WAKE_SIDE * WAKE_SIDE);
        wake_ok[me] += wake_case(a, b, s3, armed);
        n++;
    }
    wake_cases[me] = n;
    *(int64_t *)out = 0;
    return 0;
}

/* ---- The races (DeadlinePop.tla): one parked taker, armed for 1 on a
   Manual; the fire (Advance by 1) on one task and a Push, an End or a
   stop on another, started at once on two workers. The taker is released
   once and answers one of the two sides: a value it took is not in the
   queue, a fire it answered leaves the 7 there; a stopped taker took
   nothing, so a push after its end stays in the queue; Expired took the
   fire; and its waiter is out of the heap. */
enum { RACE_PUSH = 0, RACE_END = 1, RACE_STOP = 2, RACE_ROUNDS = 64, RACE_TASKS = 4 };

static int64_t race_fire(void *clo, const void *arg, void *out) {
    (void)arg;
    ergo_timeline_advance(((PopClo *)clo)->c->tl, 1);
    *(int64_t *)out = 0;
    return 0;
}

static int64_t race_other(void *clo, const void *arg, void *out) {
    (void)arg;
    PopCase *c = ((PopClo *)clo)->c;
    if (c->kind == RACE_PUSH) {
        (void)ergo_queue_push(c->q, &(int64_t){ 7 });
    } else if (c->kind == RACE_END) {
        ergo_queue_end(c->q);
    } else {
        ergo_task_stop_join(c->taker);
    }
    *(int64_t *)out = 0;
    return 0;
}

static int64_t race_round(int64_t kind) {
    PopCase c;
    pop_world(&c, 1, 1);
    c.kind = kind;
    pop_start(&c);
    void *f = pop_spawn(race_fire, &c, 0);
    void *o = pop_spawn(race_other, &c, 0);
    pop_join(f);
    pop_join(o);
    ergo_task_join(c.taker);
    int64_t clean = ergo_timeline_sleepers(c.tl) == 0;
    int64_t expired = c.status == 2 && c.value == 0 && ergo_deadline_armed(c.dl) == 0;
    int64_t ok;
    if (kind == RACE_PUSH) {
        int64_t len = ergo_queue_len(c.q);
        ok = (c.status == 0 && c.value == 7 && len == 0) || (expired && len == 1);
    } else if (kind == RACE_END) {
        ok = (c.status == 1 && c.value == 0) || expired;
    } else {
        int64_t in = ergo_queue_offer(c.q, &(int64_t){ 7 });
        ok = ((c.status == -5 && c.value == -5) || expired) && in == 0 && ergo_queue_len(c.q) == 1;
    }
    ergo_handle_drop(c.taker);
    pop_world_drop(&c);
    return ok && clean;
}

static int64_t race_ok[RACE_TASKS];

static int64_t race_task(void *clo, const void *arg, void *out) {
    (void)arg;
    int64_t me = ((PopClo *)clo)->index;
    for (int64_t r = 0; r < RACE_ROUNDS; r++) {
        for (int64_t kind = 0; kind < 3; kind++) {
            race_ok[me] += race_round(kind);
        }
    }
    *(int64_t *)out = 0;
    return 0;
}

static void pop_main(void *arg) {
    (void)arg;
    order_law();
    void *t[WAKE_DRIVERS];
    for (int64_t i = 0; i < WAKE_DRIVERS; i++) {
        t[i] = pop_spawn(wake_driver, NULL, i);
    }
    for (int64_t i = 0; i < WAKE_DRIVERS; i++) {
        pop_join(t[i]);
    }
    /* The races run on a runtime whose cases hold: a broken one could
       leave a gone frame in a heap or on a list that a race then follows. */
    int64_t ok = order_ok == order_cases;
    for (int64_t i = 0; i < WAKE_DRIVERS; i++) {
        ok &= wake_ok[i] == wake_cases[i];
    }
    void *r[RACE_TASKS];
    for (int64_t i = 0; ok && i < RACE_TASKS; i++) {
        r[i] = pop_spawn(race_task, NULL, i);
    }
    for (int64_t i = 0; ok && i < RACE_TASKS; i++) {
        pop_join(r[i]);
    }
    ergo_task_drain();
}

int main(int argc, char **argv, char **envp) {
    ergo_rt_init(argc, argv, envp);
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = 2u;
    LAW("DeadlinePopSchedRuns", ergo_sched_run(&c, pop_main, NULL, NULL) == 0);
    LAW("DeadlinePopTakesInGosOrder", order_cases > 0 && order_ok == order_cases);
    int64_t ok = 0, cases = 0;
    for (int64_t i = 0; i < WAKE_DRIVERS; i++) {
        ok += wake_ok[i];
        cases += wake_cases[i];
    }
    LAW("PopBeforeWakesAtItsDeadline", cases == WAKE_SIDE * WAKE_SIDE * WAKE_SIDE * 2 && ok == cases);
    int64_t rok = 0;
    for (int64_t i = 0; i < RACE_TASKS; i++) {
        rok += race_ok[i];
    }
    LAW("EveryRaceReleasesTheTakerOnce", rok == RACE_TASKS * RACE_ROUNDS * 3);
    return failures != 0;
}

