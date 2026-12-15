/* ergo_task_fiber_test.c: the laws of a task on its own fiber
   (ergo_task_fiber.c), freestanding: run by prebuilt_test.ergo's
   FreestandingCTests, linked with every Freestanding() object and
   free_start.c, no libc. Exit status 0 when every law holds; a broken law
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

#define LAW(name, cond)                         \
    do {                                        \
        if (!(cond)) {                          \
            say("ergo_task_fiber_test: " name "\n"); \
            failures++;                         \
        }                                       \
    } while (0)

typedef int64_t (*BoxedFn)(void *clo, const void *arg, void *out);

/* A closure cell as compiler/nb2/emit lays it out (thunk, boxed entry,
   descriptor), then the test's own words. */
typedef struct Clo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    int64_t index;
    int64_t *log;
    int64_t *len;
} Clo;

static Clo *clo_new(BoxedFn fn, int64_t index, int64_t *log, int64_t *len) {
    Clo *c = (Clo *)ergo_rc_alloc(sizeof(Clo), 0u, 0u);
    c->thunk = NULL;
    c->boxed = fn;
    c->desc = NULL;
    c->index = index;
    c->log = log;
    c->len = len;
    return c;
}

static ErgoFiber *main_fiber;
/* The fiber each task's body runs on. */
static ErgoFiber *task_fiber[64];

/* An exit action: logs its task's index, or -2000 when it runs on a
   fiber other than its task's. */
static int64_t action(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    Clo *c = (Clo *)clo;
    c->log[(*c->len)++] = ergo_fiber_self() == task_fiber[c->index] ? c->index : -2000;
    return 0;
}

/* A task's body: on a fiber of its own, it opens an exit frame, defers an
   action, yields (the deterministic scheduler runs the others), leaves,
   and gives index squared, or fails with the index when it is odd. */
static int64_t body(void *clo, const void *arg, void *out) {
    (void)arg;
    Clo *c = (Clo *)clo;
    ErgoFiber *self = ergo_fiber_self();
    if (self == NULL || self == main_fiber) {
        c->log[(*c->len)++] = -1000;
    }
    task_fiber[c->index] = self;
    ergo_exit_enter();
    Clo *a = clo_new(action, c->index, c->log, c->len);
    ergo_on_exit(a);
    ergo_closure_drop(a);
    ergo_yield();
    ergo_yield();
    ergo_exit_leave();
    if (c->index % 2 == 1) {
        *(int64_t *)out = c->index;
        return 1;
    }
    *(int64_t *)out = c->index * c->index;
    return 0;
}

enum { TASKS = 16 };

/* Transform's f: the element, or a failure carrying it when it is 1. */
static int64_t one_fails(void *clo, const void *arg, void *out) {
    (void)clo;
    int64_t x = *(const int64_t *)arg;
    *(int64_t *)out = x;
    return x == 1 ? 1 : 0;
}

typedef struct TransformOut {
    int64_t st;
    ErgoSlice s;
    int64_t e;
} TransformOut;

/* Transform over xs into out, stale bytes there first: the counted caller
   drops the whole triple, so the part Transform does not give must be
   zero. */
static void transform_into(TransformOut *out, int64_t a, int64_t b) {
    int64_t two[2] = {a, b};
    ErgoSlice xs = ergo_slice_append((ErgoSlice){NULL, 0, 0}, &ergo_desc_int64, two, 2);
    Clo *f = clo_new(one_fails, 0, NULL, NULL);
    __builtin_memset(out, 0xAA, sizeof *out);
    ergo_tasks_transform(out, &ergo_desc_int64, &ergo_desc_int64, &xs, 2, f, 8u, 32u, 8u, 0u, -1);
    ergo_closure_drop(f);
    ergo_rc_drop(xs.ptr, NULL);
}

static int64_t run_log[4 * TASKS];
static int64_t run_len;

typedef struct ExitOut {
    int64_t st;
    int64_t e;
} ExitOut;

static void tasks_main(void *arg) {
    (void)arg;
    main_fiber = ergo_fiber_self();
    void *tk[TASKS];
    for (int64_t i = 0; i < TASKS; i++) {
        Clo *b = clo_new(body, i, run_log, &run_len);
        tk[i] = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
        ergo_closure_drop(b);
        LAW("SpawnedTaskRunsOnAFiber", *ergo_task_fiber_word(tk[i]) != NULL);
    }
    for (int64_t i = 0; i < TASKS; i++) {
        ergo_task_join(tk[i]);
        ergo_task_join(tk[i]);
        LAW("JoinTakesTheFiber", *ergo_task_fiber_word(tk[i]) == NULL);
        ExitOut ex = {7, 7};
        ergo_task_exit(&ex, tk[i], 8u);
        if (i % 2 == 1) {
            LAW("JoinedTaskFailure", ex.st == 1 && ex.e == i);
        } else {
            LAW("JoinedTaskDone", ex.st == 0 && ex.e == 0);
            int64_t v = -1;
            ergo_task_value(&v, tk[i]);
            LAW("JoinedTaskValue", v == i * i);
        }
        ergo_handle_drop(tk[i]);
    }
}

static int64_t set_log[4 * TASKS];
static int64_t set_len;

/* A Set's members (indices TASKS to 2 * TASKS - 1, the odd ones failing)
   started under the scheduler: each is counted running when its Go
   returns, and the join returns when none runs, every member's exit
   action having run on its own fiber. */
static void set_main(void *arg) {
    (void)arg;
    main_fiber = ergo_fiber_self();
    void *s = ergo_set_new(&ergo_desc_int64, 0, -1);
    for (int64_t i = 0; i < TASKS; i++) {
        Clo *b = clo_new(body, TASKS + i, set_log, &set_len);
        int64_t st = ergo_set_spawn(s, b, 0u);
        ergo_closure_drop(b);
        LAW("SetMemberRunsOnAFiber", st == 0 && ergo_set_len(s) == i + 1 && set_len == 0);
    }
    ergo_set_join(s);
    LAW("SetJoinWaitsForEveryMember", ergo_set_len(s) == 0 && set_len == TASKS);
    for (int64_t i = 0; i < set_len && i < 4 * TASKS; i++) {
        LAW("SetMemberOnItsFiber", set_log[i] >= TASKS);
    }
    ExitOut ex = {7, 7};
    ergo_set_wait(&ex, s, 8u);
    LAW("SetKeepsItsFirstFailure", ex.st == 1 && ex.e % 2 == 1);
    Clo *late = clo_new(body, TASKS, set_log, &set_len);
    LAW("FailedSetIsClosed", ergo_set_spawn(s, late, 0u) == 1);
    ergo_closure_drop(late);
    ergo_set_join(s);
    ergo_handle_drop(s);
}

/* Queues on fibers (ergo_queue.c): Pushes that wait on a queue of
   capacity 0 are taken in the order they began to wait, each Push
   returning when a Pop has its value (Len stays 0); End fails a waiting
   Push and a waiting Pop Closed. A fiber takes its ticket and Pushes with
   no yield between, so the tickets are the order of the waits. */
typedef struct QOut {
    int64_t st;
    int64_t v;
} QOut;

static void *park_q;
static int64_t park_tickets;
static int64_t park_ticket_of[8];
static int64_t park_status[8];

static void park_pusher(void *arg) {
    int64_t i = (int64_t)(intptr_t)arg;
    park_ticket_of[i] = park_tickets++;
    park_status[i] = ergo_queue_push(park_q, &i);
}

static void park_popper(void *arg) {
    int64_t i = (int64_t)(intptr_t)arg;
    park_tickets++;
    QOut o = { 7, 7 };
    ergo_queue_pop(&o, park_q, 8u);
    park_status[i] = o.st * 10 + o.v;
}

static void park_main(void *arg) {
    (void)arg;
    park_q = ergo_queue_new(&ergo_desc_int64, 0);
    park_tickets = 0;
    ErgoFiber *f[5];
    for (int64_t i = 0; i < 3; i++) {
        f[i] = ergo_spawn(park_pusher, (void *)(intptr_t)i);
    }
    while (park_tickets < 3) {
        ergo_yield();
    }
    LAW("RendezvousHoldsNothing", ergo_queue_len(park_q) == 0);
    for (int64_t k = 0; k < 3; k++) {
        QOut o = { 7, 7 };
        ergo_queue_pop(&o, park_q, 8u);
        LAW("WaitingPushesAreTakenFirstInFirstOut", o.st == 0 && o.v >= 0 && o.v < 3 && park_ticket_of[o.v] == k);
    }
    for (int64_t i = 0; i < 3; i++) {
        (void)ergo_join(f[i]);
        LAW("TakenPushSucceeds", park_status[i] == 0);
    }
    f[3] = ergo_spawn(park_pusher, (void *)(intptr_t)3);
    while (park_tickets < 4) {
        ergo_yield();
    }
    ergo_queue_end(park_q);
    (void)ergo_join(f[3]);
    LAW("EndFailsAWaitingPushClosed", park_status[3] == 1);
    ergo_handle_drop(park_q);
    park_q = ergo_queue_new(&ergo_desc_int64, 1);
    f[4] = ergo_spawn(park_popper, (void *)(intptr_t)4);
    while (park_tickets < 5) {
        ergo_yield();
    }
    ergo_queue_end(park_q);
    (void)ergo_join(f[4]);
    LAW("EndFailsAWaitingPopClosed", park_status[4] == 10);
    ergo_handle_drop(park_q);
    park_q = ergo_queue_new(&ergo_desc_int64, 1);
    int64_t first = 100;
    (void)ergo_queue_push(park_q, &first);
    f[0] = ergo_spawn(park_pusher, (void *)(intptr_t)5);
    while (park_tickets < 6) {
        ergo_yield();
    }
    QOut o = { 7, 7 };
    ergo_queue_pop(&o, park_q, 8u);
    LAW("APopMovesTheOldestWaitingPushIn", o.st == 0 && o.v == 100 && ergo_queue_len(park_q) == 1);
    ergo_queue_pop(&o, park_q, 8u);
    (void)ergo_join(f[0]);
    LAW("TheMovedPushSucceeds", park_status[5] == 0 && o.st == 0 && o.v == 5);
    ergo_handle_drop(park_q);
}

/* The all-asleep end, as a program meets it, in a child process: the
   report does not return (Go's end is fatal), so the law reads the
   child's status and line. The child's scheduler sleeps on the fake
   reactor, which ends the run where it would sleep for ever: a report
   that never comes fails the law at once. */
static void *asleep_q;
static int32_t asleep_pipe[2];
static const char asleep_line[] = "fatal error: all goroutines are asleep - deadlock!\n";

static void asleep_report(void) {
    (void)ergo_os_write(asleep_pipe[1], asleep_line, sizeof asleep_line - 1u);
    ergo_sys_exit(2);
}

static void asleep_popper(void *arg) {
    (void)arg;
    QOut o = { 7, 7 };
    ergo_queue_pop(&o, asleep_q, 8u);
}

static void asleep_main(void *arg) {
    (void)arg;
    asleep_q = ergo_queue_new(&ergo_desc_int64, 1);
    (void)ergo_join(ergo_spawn(asleep_popper, NULL));
}

/* Main joins a popper of an empty queue: every fiber waits and nothing
   can wake one. Status 2 and Go's line, else -1. */
static int asleep_child_ends_as_go(void) {
#if defined(__x86_64__)
    if (ergo_os_pipe(asleep_pipe) != 0) {
        return -1;
    }
    int64_t pid = ergo_sys_call6(57, 0, 0, 0, 0, 0, 0);
    if (pid == 0) {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.workers = 1u;
        c.fake_reactor = true;
        c.all_asleep = asleep_report;
        (void)ergo_sched_run(&c, asleep_main, NULL, NULL);
        ergo_sys_exit(1);
    }
    (void)ergo_os_close(asleep_pipe[1]);
    int32_t st = -1;
    int64_t got = pid > 0 ? ergo_sys_call6(61, pid, (int64_t)(intptr_t)&st, 0, 0, 0, 0) : -1;
    char b[128];
    int64_t n = ergo_os_read(asleep_pipe[0], b, sizeof b);
    (void)ergo_os_close(asleep_pipe[0]);
    if (got != pid || (st & 0x7f) != 0 || ((st >> 8) & 0xff) != 2 || n != (int64_t)(sizeof asleep_line - 1u)) {
        return -1;
    }
    for (int64_t i = 0; i < n; i++) {
        if (b[i] != asleep_line[i]) {
            return -1;
        }
    }
    return 0;
#else
    return 0;
#endif
}

static _Atomic uint32_t sleep_started;
static _Atomic uint32_t sleep_returned;
static _Atomic uint32_t sleep_saw_stopping;

static void sleep_hour_fiber(void *arg) {
    (void)arg;
    atomic_store_explicit(&sleep_started, 1u, memory_order_release);
    ergo_std_sleep(3600LL * 1000000000LL);
    atomic_store_explicit(&sleep_saw_stopping, ergo_fiber_stopping() ? 1u : 0u, memory_order_release);
    atomic_store_explicit(&sleep_returned, 1u, memory_order_release);
}

static void sleep_hour_stop_check(bool det) {
    atomic_store_explicit(&sleep_started, 0u, memory_order_relaxed);
    atomic_store_explicit(&sleep_returned, 0u, memory_order_relaxed);
    atomic_store_explicit(&sleep_saw_stopping, 0u, memory_order_relaxed);
    uint64_t before = ergo_now();
    ErgoFiber *sf = ergo_spawn(sleep_hour_fiber, NULL);
    while (atomic_load_explicit(&sleep_started, memory_order_acquire) == 0u ||
           atomic_load_explicit(&sf->state, memory_order_acquire) != ERGO_FIBER_PARKED) {
        ergo_yield();
    }
    LAW("SleepHourParksBeforeReturn", atomic_load_explicit(&sleep_returned, memory_order_acquire) == 0u);
    ergo_fiber_stop(sf);
    ErgoFiberResult sr = ergo_join(sf);
    LAW("StoppedHourSleepWakesStopped", sr.status == ERGO_FIBER_STOPPED &&
        atomic_load_explicit(&sleep_returned, memory_order_acquire) == 1u &&
        atomic_load_explicit(&sleep_saw_stopping, memory_order_acquire) == 1u &&
        (!det || ergo_now() == before));
}

static void sleep_det_main(void *arg) {
    (void)arg;
    uint64_t t0 = ergo_now();
    ergo_std_sleep(0);
    LAW("SleepZeroDoesNotAdvanceClock", ergo_now() == t0);
    ergo_std_sleep(-1);
    LAW("SleepNegativeDoesNotAdvanceClock", ergo_now() == t0);
    ergo_std_sleep(1000000);
    LAW("SleepOneMsAdvancesSchedulerClock", ergo_now() == t0 + 1000000ull);
    if (ergo_now() != t0 + 1000000ull) {
        return;
    }
    sleep_hour_stop_check(true);
}

static void sleep_real_main(void *arg) {
    (void)arg;
    ergo_std_sleep(0);
    ergo_std_sleep(-1);
    ergo_std_sleep(1000000);
    sleep_hour_stop_check(false);
}

int main(int argc, char **argv, char **envp) {
    (void)argc;
    (void)argv;
    (void)envp;
    /* Outside a scheduler a task runs inline, where it is spawned. */
    int64_t inline_log[4];
    int64_t inline_len = 0;
    Clo *b = clo_new(body, 2, inline_log, &inline_len);
    void *k = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    LAW("InlineOutsideTheScheduler", *ergo_task_fiber_word(k) == NULL && inline_len == 2 && inline_log[0] == -1000 && inline_log[1] == 2);
    ergo_task_join(k);
    int64_t v = -1;
    ergo_task_value(&v, k);
    LAW("InlineValue", v == 4);
    ergo_handle_drop(k);

    TransformOut tr;
    transform_into(&tr, 0, 1);
    LAW("TransformFailureGivesNoSlice", tr.st == 1 && tr.e == 1 && tr.s.ptr == NULL && tr.s.len == 0 && tr.s.cap == 0);
    transform_into(&tr, 0, 2);
    LAW("TransformValueGivesNoFailure", tr.st == 0 && tr.s.len == 2 && tr.e == 0);
    ergo_rc_drop(tr.s.ptr, NULL);

    uint64_t live = ergo_alloc_stats().live_blocks;
    for (uint64_t seed = 1; seed <= 8; seed++) {
        run_len = 0;
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.deterministic = true;
        c.seed = seed;
        LAW("SchedRuns", ergo_sched_run(&c, tasks_main, NULL, NULL) == 0);
        /* Every task's exit action ran once, on that task's own exit
           stack: with the tasks interleaved at their yields, one stack
           shared by all would run another task's action at a leave. */
        int64_t seen[TASKS];
        for (int64_t i = 0; i < TASKS; i++) {
            seen[i] = 0;
        }
        LAW("EveryActionOnce", run_len == TASKS);
        for (int64_t i = 0; i < run_len && i < 4 * TASKS; i++) {
            LAW("BodyOnItsFiber", run_log[i] >= 0);
            if (run_log[i] >= 0 && run_log[i] < TASKS) {
                seen[run_log[i]]++;
            }
        }
        for (int64_t i = 0; i < TASKS; i++) {
            LAW("ActionOfItsOwnTask", seen[i] == 1);
        }
    }
    for (uint64_t seed = 1; seed <= 8; seed++) {
        set_len = 0;
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.deterministic = true;
        c.seed = seed;
        LAW("SetSchedRuns", ergo_sched_run(&c, set_main, NULL, NULL) == 0);
    }
    for (uint64_t seed = 1; seed <= 8; seed++) {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.deterministic = true;
        c.seed = seed;
        LAW("QueueSchedRuns", ergo_sched_run(&c, park_main, NULL, NULL) == 0);
    }
    ergo_std_sleep(0);
    ergo_std_sleep(-1);
    for (uint64_t seed = 1; seed <= 8; seed++) {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.deterministic = true;
        c.seed = seed;
        LAW("SleepDetSchedRuns", ergo_sched_run(&c, sleep_det_main, NULL, NULL) == 0);
    }
    if (failures == 0) {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.workers = 1u;
        LAW("SleepRealSchedRuns", ergo_sched_run(&c, sleep_real_main, NULL, NULL) == 0);
    }
    /* The fiber's end dropped the body, its run record and its reference
       to the cell; the joins and handle drops the rest. */
    LAW("NoBlockOutlivesTheTasks", ergo_alloc_stats().live_blocks == live);
    LAW("AllAsleepEndsAsGo", asleep_child_ends_as_go() == 0);
    return failures != 0;
}
