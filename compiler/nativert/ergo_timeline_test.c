/* ergo_timeline_test.c: time.Manual's Advance returns only when every task
   below waits again (ergo_timeline.c), freestanding: run by
   timeline_test.ergo's TestAdvanceReturnsOnlyWhenEveryTaskBelowWaitsAgain,
   linked with every Freestanding() object and free_start.c, no libc, on the
   one worker a program runs on (ergo_task_fiber.c). Each wait is for a
   task's own event. Exit status 0 when every law holds; a broken law
   writes its name to standard error. */
#include "ergo_rt.h"
#include "fiber.h"

void ergo_std_sleep(int64_t d);

static int failures;

static void say(const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)s, n);
}

#define LAW(name, cond)                              \
    do {                                             \
        if (!(cond)) {                               \
            say("ergo_timeline_test: " name "\n"); \
            failures++;                              \
        }                                            \
    } while (0)

/* Every fiber waits and nothing can wake one: a sleeper armed its sleep
   after the time had moved past it. */
static void nothing_wakes(void) {
    say("ergo_timeline_test: AdvanceLeavesNoSleeperBehind\n");
    ergo_sys_exit(1);
}

/* The waits and yields of one fiber, counted from the events of a
   deterministic run (counting), the only run that reports them. */
static bool counting;
static uint64_t seen_fiber, seen_parks, seen_yields;

static void seen_event(void *ctx, const ErgoSchedEvent *ev) {
    (void)ctx;
    if (ev->fiber != seen_fiber) {
        return;
    }
    if (ev->kind == ERGO_EV_PARK) {
        seen_parks++;
    } else if (ev->kind == ERGO_EV_YIELD) {
        seen_yields++;
    }
}

static void advance_counted(void *line, int64_t d) {
    seen_parks = 0;
    seen_yields = 0;
    seen_fiber = ergo_fiber_id(ergo_fiber_self());
    ergo_timeline_advance(line, d);
    seen_fiber = 0;
}

/* The virtual time since the timeline's start. */
static int64_t passed(void *line) {
    int64_t r[3];
    ergo_timeline_read(r, line);
    return r[2];
}

static void *line;
static int64_t woke[8];

enum { READY = 5 };

typedef struct Sleeper {
    int64_t index;
    int64_t yields;
    int64_t host;
    int64_t d;
} Sleeper;

/* Runs a while (yields), or waits on the host's clock, then sleeps d on
   the line and records the line's time where it wakes. */
static void sleeper(void *arg) {
    Sleeper *s = (Sleeper *)arg;
    for (int64_t i = 0; i < s->yields; i++) {
        ergo_yield();
    }
    ergo_std_sleep(s->host);
    ergo_timeline_wait(line, s->d);
    woke[s->index] = passed(line);
}

/* Tasks started and not run yet are asleep, at the time before the move,
   once an Advance returns; the next one wakes them all at their deadline.
   The caller parks once an instant due and once at the end, for any number
   of ready tasks, and never yields. */
static void ready_law(void) {
    static Sleeper s[READY];
    ErgoFiber *f[READY];
    line = ergo_timeline_new(0, 0);
    for (int64_t i = 0; i < READY; i++) {
        s[i] = (Sleeper){i, 0, 0, 5};
        woke[i] = -1;
        f[i] = ergo_spawn(sleeper, &s[i]);
    }
    advance_counted(line, 0);
    LAW("ReadyTaskReachesItsSleepFirst", ergo_timeline_sleepers(line) == READY && passed(line) == 0);
    LAW("AdvanceWithNothingDueParksOnce", !counting || (seen_parks == 1 && seen_yields == 0));
    advance_counted(line, 7);
    bool all = passed(line) == 7;
    for (int64_t i = 0; i < READY; i++) {
        all = all && woke[i] == 5;
    }
    LAW("AdvanceWakesEachAtItsDeadline", all);
    LAW("AdvanceParksOncePerInstantAndOnceMore", !counting || (seen_parks == 2 && seen_yields == 0));
    for (int64_t i = 0; i < READY; i++) {
        ergo_join(f[i]);
    }
    ergo_handle_drop(line);
}

static ErgoFiber *held;
static int64_t released;

/* Parked until another task releases it, then runs a while and sleeps. */
static void held_sleeper(void *arg) {
    while (released == 0) {
        ergo_park();
    }
    sleeper(arg);
}

static void releaser(void *arg) {
    (void)arg;
    ergo_yield();
    released = 1;
    ergo_wake(held);
}

/* A task woken during the settle holds it off until it waits again, though
   it runs a while first; so does a task in a host's wait. */
static void woken_law(void) {
    static Sleeper a = {0, 6, 0, 5};
    static Sleeper b = {1, 0, 1000000, 3};
    line = ergo_timeline_new(0, 0);
    released = 0;
    woke[0] = woke[1] = -1;
    held = ergo_spawn(held_sleeper, &a);
    ergo_timeline_advance(line, 0);
    ErgoFiber *r = ergo_spawn(releaser, NULL);
    ergo_timeline_advance(line, 5);
    LAW("WakeDuringTheSettleHoldsItOff", woke[0] == 5);
    ErgoFiber *h = ergo_spawn(sleeper, &b);
    ergo_timeline_advance(line, 3);
    LAW("HostWaitHoldsTheSettleOff", woke[1] == 8);
    /* Their deadlines, missed, are reached here, so a broken law ends. */
    ergo_timeline_advance(line, 20);
    ergo_join(held);
    ergo_join(r);
    ergo_join(h);
    ergo_handle_drop(line);
}

static void *vclock;

static void clock_sleeper(void *arg) {
    (void)arg;
    ergo_timeline_wait(vclock, 9);
}

/* A VirtualClock's time stands still while an Advance of a Manual settles,
   and moves on its own once every task waits, the Advance over. */
static void virtual_law(void) {
    static Sleeper s = {0, 2, 0, 5};
    vclock = ergo_vtimeline_new(0, 0);
    line = ergo_timeline_new(0, 0);
    ErgoFiber *v = ergo_spawn(clock_sleeper, NULL);
    ErgoFiber *f = ergo_spawn(sleeper, &s);
    ergo_timeline_advance(line, 5);
    LAW("VirtualClockWaitsForTheAdvance", passed(vclock) == 0 && passed(line) == 5);
    ergo_join(v);
    LAW("VirtualClockMovesAfterTheAdvance", passed(vclock) == 9);
    ergo_join(f);
    ergo_handle_drop(line);
    ergo_handle_drop(vclock);
}

/* A closure cell as compiler/nb2/emit lays it out. */
typedef struct Clo {
    void *thunk;
    int64_t (*boxed)(void *clo, const void *arg, void *out);
    const ErgoTypeDesc *desc;
} Clo;

static int64_t went_on;

static int64_t advancer(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    ergo_timeline_advance(line, 5);
    went_on = 1;
    *(int64_t *)out = 0;
    return 0;
}

/* A task stopped while its Advance settles ends there: no code after it
   runs, the time has not moved, the sleep due stays armed, and the timer
   on its stack is out of the scheduler, with its hold on the line: later
   Advances of the same line settle as before. */
static void stopped_law(void) {
    static Sleeper s = {0, 0, 0, 5};
    line = ergo_timeline_new(0, 0);
    went_on = 0;
    woke[0] = -1;
    ErgoFiber *f = ergo_spawn(sleeper, &s);
    Clo *c = (Clo *)ergo_rc_alloc(sizeof(Clo), 0u, 0u);
    c->thunk = NULL;
    c->boxed = advancer;
    c->desc = NULL;
    void *t = ergo_task_spawn(c, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(c);
    /* This fiber runs on, so the task's Advance cannot settle. */
    while (ergo_timeline_sleepers(line) == 0) {
        ergo_yield();
    }
    ergo_yield();
    ergo_task_stop_join(t);
    LAW("StoppedAdvanceEndsThere", went_on == 0);
    LAW("StoppedAdvanceMovesNothing", passed(line) == 0 && ergo_timeline_sleepers(line) == 1);
    ergo_handle_drop(t);
    ergo_timeline_advance(line, 5);
    LAW("AdvanceAfterAStoppedOne", woke[0] == 5 && passed(line) == 5);
    ergo_join(f);
    ergo_handle_drop(line);
}

static void counted_laws(void *arg) {
    (void)arg;
    ready_law();
}

static void laws(void *arg) {
    (void)arg;
    uint64_t live = ergo_alloc_stats().live_blocks;
    ready_law();
    woken_law();
    stopped_law();
    virtual_law();
    LAW("NoBlockOutlivesTheTimelines", ergo_alloc_stats().live_blocks == live);
}

int main(void) {
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = 1u;
    c.all_asleep = nothing_wakes;
    LAW("SchedRuns", ergo_sched_run(&c, laws, NULL, NULL) == 0);
    counting = true;
    for (uint64_t seed = 1; seed <= 8; seed++) {
        ErgoSchedConfig d;
        __builtin_memset(&d, 0, sizeof d);
        d.deterministic = true;
        d.seed = seed;
        d.hooks.event = seen_event;
        LAW("CountedSchedRuns", ergo_sched_run(&d, counted_laws, NULL, NULL) == 0);
    }
    return failures != 0;
}
