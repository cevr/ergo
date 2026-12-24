/* ergo_task_fiber_test.c: the laws of a task on its own fiber
   (ergo_task_fiber.c) and of the defect boundaries of its run and of a
   Set member's (ergo_task.c), freestanding: run by prebuilt_test.ergo's
   FreestandingCTests, linked with every Freestanding() object and
   free_start.c, no libc. Exit status 0 when every law holds; a broken law
   writes its name to standard error. */
#include "ergo_rt.h"
#include "ergo_unwind.h"
#include "fiber.h"

void ergo_std_sleep(int64_t d);
void *ergo_tasks_set_policy(const ErgoTypeDesc *fail, int64_t kind, int64_t limit, void *decide, int64_t poff);
int64_t ergo_timeline_asleep(void *h, void *task);
int ergo_task_fiber_under(void *task, ErgoFiber *f);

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

/* Transform's calls on fibers (ergo_tasks_transform_spawn), started
   outside a scheduler, so on one of its own: each call counts itself
   running and yields twice, so the others go on, and gives its element
   doubled. */
static int64_t tr_running;
static int64_t tr_most;

static int64_t overlapping_call(void *clo, const void *arg, void *out) {
    (void)clo;
    tr_running++;
    if (tr_running > tr_most) {
        tr_most = tr_running;
    }
    ergo_yield();
    ergo_yield();
    tr_running--;
    *(int64_t *)out = *(const int64_t *)arg * 2;
    return 0;
}

/* Every call fails with a counted string: the first failure stops the
   other call, which ends with its own failure all the same (it has no
   point to see the stop at), and Transform drops that one by E's
   descriptor. */
static int64_t string_fails(void *clo, const void *arg, void *out) {
    (void)clo;
    uint8_t *p = (uint8_t *)ergo_rc_alloc(1u, 0u, 0u);
    p[0] = (uint8_t)('0' + *(const int64_t *)arg);
    ErgoStr s;
    s.ptr = p;
    s.len = 1;
    *(ErgoStr *)out = s;
    return 1;
}

typedef struct TransformStrOut {
    int64_t st;
    ErgoSlice s;
    ErgoStr e;
} TransformStrOut;

static void transform_spawn_laws(void) {
    int64_t four[4] = {1, 2, 3, 4};
    ErgoSlice xs = ergo_slice_append((ErgoSlice){NULL, 0, 0}, &ergo_desc_int64, four, 4);
    Clo *f = clo_new(overlapping_call, 0, NULL, NULL);
    TransformOut out;
    __builtin_memset(&out, 0xAA, sizeof out);
    tr_running = 0;
    tr_most = 0;
    ergo_tasks_transform_spawn(&out, &ergo_desc_int64, &ergo_desc_int64, &xs, 2, f, 8u, 32u, 8u, 0u, -1, &ergo_desc_int64);
    LAW("TransformRunsItsLimitAtOnce", tr_most == 2 && tr_running == 0);
    LAW("TransformKeepsTheOrderOfXs", out.st == 0 && out.e == 0 && out.s.len == 4 && ((int64_t *)out.s.ptr)[0] == 2 && ((int64_t *)out.s.ptr)[3] == 8);
    ergo_rc_drop(out.s.ptr, NULL);
    ergo_closure_drop(f);

    uint64_t live = ergo_alloc_stats().live_blocks;
    Clo *g = clo_new(string_fails, 0, NULL, NULL);
    TransformStrOut so;
    __builtin_memset(&so, 0xAA, sizeof so);
    ergo_tasks_transform_spawn(&so, &ergo_desc_int64, &ergo_desc_int64, &xs, 2, g, 8u, 32u, sizeof(ErgoStr), 0u, -1, &ergo_desc_string);
    LAW("TransformGivesItsFirstFailure", so.st == 1 && so.e.len == 1 && so.s.ptr == NULL && so.s.len == 0);
    ergo_desc_drop(&ergo_desc_string, &so.e);
    ergo_closure_drop(g);
    LAW("TransformDropsALaterFailure", ergo_alloc_stats().live_blocks == live);
    ergo_rc_drop(xs.ptr, NULL);
}

/* A testing.VirtualClock's sleeper stopped while it waits, after the
   clock's settle moved it once: the last waiter gone, the settle (an idle
   timer, ergo_timer_arm_idle) is taken back with its reference to the
   clock, so the clock's last drop frees it while the run still goes on,
   as a counted program's leak check at Main's end needs. */
static void *vclock;
static ErgoFiber *vsleeper;

static void vclock_sleeper(void *arg) {
    (void)arg;
    ergo_timeline_wait(vclock, 3600LL * 1000000000LL);
}

static void vclock_stopper(void *arg) {
    (void)arg;
    ergo_timeline_wait(vclock, 1000000000LL);
    ergo_fiber_stop(vsleeper);
}

static void vclock_main(void *arg) {
    (void)arg;
    uint64_t live = ergo_alloc_stats().live_blocks;
    vclock = ergo_vtimeline_new(0, 0);
    vsleeper = ergo_spawn(vclock_sleeper, NULL);
    ErgoFiber *s = ergo_spawn(vclock_stopper, NULL);
    ergo_join(vsleeper);
    ergo_join(s);
    LAW("StoppedSleeperLeavesTheClock", ergo_timeline_sleepers(vclock) == 0);
    ergo_handle_drop(vclock);
    LAW("StoppedLastSleeperFreesTheClock", ergo_alloc_stats().live_blocks == live);

    /* The same for an alarm: the last one canceled, the settle it armed
       holds the clock no longer, while the run still goes on. */
    static int64_t ran[4];
    static int64_t nran;
    Clo *b = clo_new(body, 0, ran, &nran);
    void *t = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    ergo_task_join(t);
    live = ergo_alloc_stats().live_blocks;
    void *clock = ergo_vtimeline_new(0, 0);
    void *alarms = ergo_timeline_alarms(clock);
    void *alarm = ergo_task_alarm_arm(alarms, t, 1);
    int64_t canceled = ergo_task_alarm_cancel(alarm);
    ergo_handle_drop(alarm);
    ergo_handle_drop(alarms);
    ergo_handle_drop(clock);
    LAW("CanceledLastAlarmFreesTheClock", canceled == 1 && ergo_alloc_stats().live_blocks == live);
    ergo_handle_drop(t);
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

/* Task.Stop of a task parked in a Pop of a queue nothing pushes to
   (ergo_task_stop_join): the task is woken with the stop, its exit
   action runs on its own fiber before the Stop returns, the fiber is
   joined and the task's end is Stopped; a second Stop returns at once. */
static void *stop_q;
static int64_t stop_log[4];
static int64_t stop_len;

static int64_t stop_body(void *clo, const void *arg, void *out) {
    (void)arg;
    Clo *c = (Clo *)clo;
    task_fiber[c->index] = ergo_fiber_self();
    ergo_exit_enter();
    Clo *a = clo_new(action, c->index, c->log, c->len);
    ergo_on_exit(a);
    ergo_closure_drop(a);
    QOut o = { 7, 7 };
    ergo_queue_pop(&o, stop_q, 8u);
    ergo_exit_leave();
    *(int64_t *)out = o.v;
    return 0;
}

/* The way out of a Stop that does not stop (a broken law, not a wait
   of the test): a fiber that yields up to 256 turns and, when the Stop
   has not returned by then, pushes the value the parked Pop waits for,
   so the task ends Done and the law that wants Stopped names the break. */
static int stop_returned;

static void stop_rescuer(void *arg) {
    (void)arg;
    for (int i = 0; i < 256 && !stop_returned; i++) {
        ergo_yield();
    }
    if (!stop_returned) {
        int64_t v = 9;
        (void)ergo_queue_push(stop_q, &v);
    }
}

/* A task that starts a child parked as stop_body is and joins it. */
static int64_t stop_parent_body(void *clo, const void *arg, void *out) {
    (void)arg;
    Clo *c = (Clo *)clo;
    task_fiber[c->index] = ergo_fiber_self();
    ergo_exit_enter();
    Clo *a = clo_new(action, c->index, c->log, c->len);
    ergo_on_exit(a);
    ergo_closure_drop(a);
    Clo *b = clo_new(stop_body, c->index + 1, c->log, c->len);
    void *child = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    ergo_task_join(child);
    ergo_handle_drop(child);
    ergo_exit_leave();
    *(int64_t *)out = 0;
    return 0;
}

static void stop_main(void *arg) {
    (void)arg;
    main_fiber = ergo_fiber_self();
    stop_q = ergo_queue_new(&ergo_desc_int64, 1);
    stop_len = 0;
    Clo *b = clo_new(stop_body, 3, stop_log, &stop_len);
    void *tk = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    ergo_yield();
    stop_returned = 0;
    ErgoFiber *rescue = ergo_spawn(stop_rescuer, NULL);
    ergo_task_stop_join(tk);
    stop_returned = 1;
    (void)ergo_join(rescue);
    LAW("StopWakesAParkedTaskAndRunsItsExitAction", stop_len == 1 && stop_log[0] == 3 && *ergo_task_fiber_word(tk) == NULL);
    ExitOut ex = {7, 7};
    ergo_task_exit(&ex, tk, 8u);
    LAW("StoppedTaskEndsStopped", ex.st == 3);
    ergo_task_stop_join(tk);
    LAW("SecondStopReturnsAtOnce", stop_len == 1);
    ergo_handle_drop(tk);
    /* A task parked in a join of its own child: the stop reaches the
       child, both exit actions run before the Stop returns. */
    stop_len = 0;
    Clo *p = clo_new(stop_parent_body, 5, stop_log, &stop_len);
    tk = ergo_task_spawn(p, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(p);
    ergo_yield();
    ergo_yield();
    stop_returned = 0;
    rescue = ergo_spawn(stop_rescuer, NULL);
    ergo_task_stop_join(tk);
    stop_returned = 1;
    (void)ergo_join(rescue);
    LAW("StopReachesTheChildItsTargetJoins", stop_len == 2 && stop_log[0] == 6 && stop_log[1] == 5);
    ergo_handle_drop(tk);
    ergo_handle_drop(stop_q);
}

/* ---- A stop reaches the tasks its target started (runtime/rt/task.go:
   96, :106, :285; ergo_task_fiber.c's start tree) ----
   Main stops task T after k of its turns while T starts n Set members
   one at a time (a yield between two), each parked in a Pop nothing
   pushes to. With grand each member starts a grandchild, parked so, and
   its exit action joins it; T's exit action joins the Set. With orphan
   T first starts a task that starts one parked so and ends: the
   grandchild goes up to T, and T's action joins it. With shield T starts
   Y masked (a Ref's Update), and T's action starts X, which starts X2:
   none of the three may be stopped, each says so when it ends. With self
   T stops itself before its last member starts, which is then born
   stopped. A body's first step is its first interruption point (an
   emitted body's): a body stopped then runs none of the rest. The run
   ends (a rescuer ends the Pops when a Stop has not returned after 1024
   of its turns: a deadlock is a broken law, not a hung test) and every
   body that ran had its exit action run: R == 1 + RAN + RANG + RANO
   (the interpreter's FiberStopReachesItsChildren states it as
   1 + RAN*(grand?2:1) + orphan, where no grandchild is born stopped);
   no body below T took a step after T's stop was taken. */
void ergo_mask(void);
void ergo_unmask(void);

enum { ST_MEMBERS = 3 };
static void *st_q;
static void *st_set;
static void *st_t;
static ErgoFiber *st_tf;
static void *st_g[ST_MEMBERS];
static void *st_o2;
static void *st_x;
static void *st_y;
static int64_t st_n, st_grand, st_shield, st_self, st_orphan;
static int64_t st_r, st_ran, st_rang, st_rano, st_r2, st_early, st_rescued, st_returned, st_action_ran;

/* A body's first step: its stop, if one is owed, unwinds it here; else
   T's stop must not have been taken yet. */
static void st_enter(void) {
    if (ergo_fiber_stopping()) {
        ergo_unwind_stop();
    }
    if (atomic_load(&st_tf->stop) != 0u) {
        st_early++;
    }
}

static void st_park(void) {
    QOut o = { 7, 7 };
    ergo_queue_pop(&o, st_q, 8u);
}

static int64_t st_count(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    st_r++;
    return 0;
}

static void st_on_exit(BoxedFn fn, int64_t index) {
    Clo *a = clo_new(fn, index, NULL, NULL);
    ergo_on_exit(a);
    ergo_closure_drop(a);
}

static void *st_spawn(BoxedFn fn, int64_t index) {
    Clo *b = clo_new(fn, index, NULL, NULL);
    void *k = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    return k;
}

static void st_join(void **k) {
    if (*k != NULL) {
        ergo_task_join(*k);
        ergo_handle_drop(*k);
        *k = NULL;
    }
}

/* A grandchild (index 0: a member's, 1: the orphan). */
static int64_t st_grand_body(void *clo, const void *arg, void *out) {
    (void)arg;
    st_enter();
    if (((Clo *)clo)->index == 0) {
        st_rang++;
    } else {
        st_rano++;
    }
    ergo_exit_enter();
    st_on_exit(st_count, 0);
    st_park();
    ergo_exit_leave();
    *(int64_t *)out = 0;
    return 0;
}

static int64_t st_member_action(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    st_r++;
    st_join(&st_g[((Clo *)clo)->index]);
    return 0;
}

static int64_t st_member(void *clo, const void *arg, void *out) {
    (void)arg;
    int64_t i = ((Clo *)clo)->index;
    st_enter();
    st_ran++;
    ergo_exit_enter();
    st_on_exit(st_member_action, i);
    if (st_grand != 0) {
        st_g[i] = st_spawn(st_grand_body, 0);
    }
    st_park();
    ergo_exit_leave();
    *(int64_t *)out = 0;
    return 0;
}

/* The orphan's parent: starts the grandchild and ends. */
static int64_t st_orphan_parent(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    st_enter();
    st_o2 = st_spawn(st_grand_body, 1);
    *(int64_t *)out = 0;
    return 0;
}

/* A shielded task's end: whether its stop was taken. */
static void st_shielded_end(void) {
    if (atomic_load(&ergo_fiber_self()->stop) != 0u) {
        st_r2++;
    }
}

static int64_t st_shielded_leaf(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    ergo_yield();
    ergo_yield();
    st_shielded_end();
    *(int64_t *)out = 0;
    return 0;
}

static int64_t st_shielded_parent(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    void *x2 = st_spawn(st_shielded_leaf, 0);
    st_join(&x2);
    st_shielded_end();
    *(int64_t *)out = 0;
    return 0;
}

/* Y: started masked before the stop, it waits for T's action. */
static int64_t st_shielded_waiter(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    while (st_action_ran == 0) {
        ergo_yield();
    }
    st_shielded_end();
    *(int64_t *)out = 0;
    return 0;
}

static int64_t st_t_action(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    st_r++;
    st_action_ran = 1;
    if (st_shield != 0) {
        st_x = st_spawn(st_shielded_parent, 0);
    }
    ergo_set_join(st_set);
    st_join(&st_o2);
    st_join(&st_x);
    st_join(&st_y);
    return 0;
}

static int64_t st_t_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    st_tf = ergo_fiber_self();
    ergo_exit_enter();
    st_on_exit(st_t_action, 0);
    if (st_shield != 0) {
        ergo_mask();
        st_y = st_spawn(st_shielded_waiter, 0);
        ergo_unmask();
    }
    if (st_orphan != 0) {
        void *o = st_spawn(st_orphan_parent, 0);
        st_join(&o);
    }
    for (int64_t i = 0; i < st_n; i++) {
        if (st_self != 0 && i == st_n - 1) {
            ergo_task_stop_join(st_t);
        }
        Clo *b = clo_new(st_member, i, NULL, NULL);
        (void)ergo_set_spawn(st_set, b, 0u);
        ergo_closure_drop(b);
        ergo_yield();
    }
    st_park();
    ergo_exit_leave();
    *(int64_t *)out = 0;
    return 0;
}

static void st_rescuer(void *arg) {
    (void)arg;
    for (int i = 0; i < 1024 && st_returned == 0; i++) {
        ergo_yield();
    }
    if (st_returned == 0) {
        st_rescued = 1;
        ergo_queue_end(st_q);
    }
}

static void st_main(void *arg) {
    int64_t k = *(const int64_t *)arg;
    st_q = ergo_queue_new(&ergo_desc_int64, 1);
    st_set = ergo_set_new(&ergo_desc_int64, 0, -1);
    st_t = st_spawn(st_t_body, 0);
    for (int64_t i = 0; i < k; i++) {
        ergo_yield();
    }
    ErgoFiber *rescue = ergo_spawn(st_rescuer, NULL);
    ergo_task_stop_join(st_t);
    st_returned = 1;
    (void)ergo_join(rescue);
    ergo_set_join(st_set);
    ergo_handle_drop(st_t);
    ergo_handle_drop(st_set);
    ergo_handle_drop(st_q);
}

static void stop_tree_laws(void) {
    int64_t broken_end = 0, broken_count = 0, broken_early = 0, broken_shield = 0, broken_self = 0;
    uint64_t seed = 0;
    for (int64_t c = 0; c < 3 * 2 * 5 * 8; c++) {
        st_n = 1 + c % 3;
        st_grand = (c / 3) % 2;
        int64_t k = (c / 6) % 5;
        st_shield = (c / 30) % 2;
        st_self = (c / 60) % 2;
        st_orphan = (c / 120) % 2;
        st_r = st_ran = st_rang = st_rano = st_r2 = st_early = st_rescued = st_returned = st_action_ran = 0;
        st_o2 = st_x = st_y = NULL;
        st_tf = NULL;
        for (int64_t i = 0; i < ST_MEMBERS; i++) {
            st_g[i] = NULL;
        }
        ErgoSchedConfig cfg;
        __builtin_memset(&cfg, 0, sizeof cfg);
        cfg.deterministic = true;
        cfg.seed = ++seed;
        broken_end += ergo_sched_run(&cfg, st_main, &k, NULL) != 0 || st_rescued != 0;
        broken_count += st_r != 1 + st_ran + st_rang + st_rano;
        broken_early += st_early != 0;
        broken_shield += st_r2 != 0;
        broken_self += st_self != 0 && st_ran > st_n - 1;
    }
    LAW("StopOfATaskEndsWithoutADeadlock", broken_end == 0);
    LAW("StopRunsTheExitActionOfEveryTaskBelowThatRan", broken_count == 0);
    LAW("NoTaskBelowStepsAfterItsStartersStop", broken_early == 0);
    LAW("StopDoesNotReachAShieldedTask", broken_shield == 0);
    LAW("TaskStartedAfterItsStartersStopIsBornStopped", broken_self == 0);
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

/* Contained defects (ergo_task.c's boundaries). A task body defects
   after deferring three actions, the middle one defecting too: the task
   ends Defected (ExitOf's status 2) and its joiner goes on, every action
   ran (a defect inside one never cuts the others), and the first defect
   is kept with the second counted in it. */
static int64_t dlog[16];
static int64_t dlen;

static int64_t log_action(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    Clo *c = (Clo *)clo;
    c->log[(*c->len)++] = c->index;
    return 0;
}

static int64_t defect_action(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    Clo *c = (Clo *)clo;
    c->log[(*c->len)++] = c->index;
    static const uint8_t text[] = "panic: second\n";
    ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
}

static void defer_action(BoxedFn fn, int64_t index) {
    Clo *a = clo_new(fn, index, dlog, &dlen);
    ergo_on_exit(a);
    ergo_closure_drop(a);
}

static int64_t defecting_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    ergo_exit_enter();
    defer_action(log_action, 1);
    defer_action(defect_action, 2);
    defer_action(log_action, 3);
    ergo_yield();
    static const uint8_t text[] = "panic: first\n";
    ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
}

/* Whether s holds want; s (a fresh string of the caller's) is dropped. */
static bool str_is(ErgoStr s, const char *want) {
    int64_t n = 0;
    while (want[n] != '\0') {
        n++;
    }
    bool same = s.len == n;
    for (int64_t i = 0; same && i < n; i++) {
        same = s.ptr[i] == (uint8_t)want[i];
    }
    if (s.ptr != NULL) {
        ergo_rc_drop((void *)s.ptr, NULL);
    }
    return same;
}

/* Whether the Defect handle d's Text is want. */
static bool defect_msg_is(void *d, const char *want) { return d != NULL && str_is(ergo_defect_text(d), want); }

/* A handle an exit action drops: a body a defect cuts leaves it to the
   unwinding. */
static void *held_handle;

static int64_t drop_held_action(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    ergo_handle_drop(held_handle);
    held_handle = NULL;
    return 0;
}

static void defer_drop_held(void *h) {
    held_handle = h;
    Clo *a = clo_new(drop_held_action, 0, NULL, NULL);
    ergo_on_exit(a);
    ergo_closure_drop(a);
}

/* Wait (ergo_task_exit) on a defected task raises its defect in the
   joiner, here a task of its own, which ends Defected with it. */
static int64_t waiting_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    ergo_exit_enter();
    Clo *b = clo_new(defecting_body, 0, NULL, NULL);
    void *inner = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    defer_drop_held(inner);
    ergo_task_join(inner);
    ExitOut ex = {7, 7};
    ergo_task_exit(&ex, inner, 8u);
    ergo_exit_leave();
    *(int64_t *)out = 0;
    return 0;
}

/* die payload: DefectHas and DefectAs read the cell's nominal payload. */
static int64_t die_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    int64_t code = 42;
    static const uint8_t text[] = "die at t.ergo:3:5: 42";
    ergo_die_raise(text, (int64_t)(sizeof(text) - 1u), &ergo_desc_int64, &code, (const uint8_t *)"main.Code", 9, (const uint8_t *)"t.ergo:3:5", 10);
}

static void defect_main(void *arg) {
    (void)arg;
    dlen = 0;
    Clo *b = clo_new(defecting_body, 0, NULL, NULL);
    void *k = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    ergo_task_join(k);
    ExitOut ex = {7, 7};
    ergo_task_exit_contained(&ex, k, 8u);
    LAW("ContainedDefectEndsTheTaskDefected", ex.st == 2 && ex.e == 0);
    LAW("SecondaryDefectRunsTheRemainingActions", dlen == 3 && dlog[0] == 3 && dlog[1] == 2 && dlog[2] == 1);
    void *d = ergo_task_defect(k);
    LAW("FirstDefectIsKeptAndTheSecondCounts", defect_msg_is(d, "first") && ergo_defect_count(d) == 2);
    ergo_handle_drop(k);

    dlen = 0;
    Clo *w = clo_new(waiting_body, 0, NULL, NULL);
    void *wk = ergo_task_spawn(w, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(w);
    ergo_task_join(wk);
    ergo_task_exit_contained(&ex, wk, 8u);
    void *wd = ergo_task_defect(wk);
    LAW("WaitRaisesTheChildsDefect", ex.st == 2 && defect_msg_is(wd, "first") && held_handle == NULL);
    ergo_defect_drop(wd);
    ergo_handle_drop(wk);

    Clo *db = clo_new(die_body, 0, NULL, NULL);
    void *dk = ergo_task_spawn(db, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(db);
    ergo_task_join(dk);
    void *dd = ergo_task_defect(dk);
    int64_t got = -1;
    int64_t has = ergo_defect_has(dd, &ergo_desc_int64, (const uint8_t *)"main.Code", 9);
    int64_t other = ergo_defect_has(dd, &ergo_desc_int64, (const uint8_t *)"main.Other", 10);
    int64_t as = ergo_defect_as(&got, dd, &ergo_desc_int64, (const uint8_t *)"main.Code", 9);
    LAW("DefectAsReadsTheDiePayload", has == 1 && other == 0 && as == 1 && got == 42);
    /* Defect's reads as runtime/v1's Defect gives them: the die's text
       and site, a foreign defect's text and "" for its position, the
       occurrences in the order the defects arose, and every reason the
       foreign task's exit recorded (its body's and its action's). */
    int64_t occ_first = ergo_defect_occurrence(d);
    int64_t occ_die = ergo_defect_occurrence(dd);
    LAW("DefectCellAnswersTextPositionOccurrenceAndCauses",
        defect_msg_is(dd, "die at t.ergo:3:5: 42") && str_is(ergo_defect_position(dd), "t.ergo:3:5") &&
        defect_msg_is(d, "first") && str_is(ergo_defect_position(d), "") &&
        occ_first > 0 && occ_die > occ_first &&
        ergo_defect_cause_count(d) == 2 && ergo_defect_cause_count(dd) == 1);
    ergo_defect_drop(d);
    ergo_defect_drop(dd);
    ergo_handle_drop(dk);
}

/* A die joined through Wait at Main's top ends the process as the Go
   route's panic does: status 2 and the report "panic: " + the die's text
   on standard error, though die hands ergo_die_raise the bare text. */
static int32_t die_pipe[2];
static const char die_report[] = "panic: die at t.ergo:3:5: 42\n";

static void die_wait_main(void *arg) {
    (void)arg;
    Clo *db = clo_new(die_body, 0, NULL, NULL);
    void *dk = ergo_task_spawn(db, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(db);
    ergo_task_join(dk);
    ExitOut ex = {7, 7};
    ergo_task_exit(&ex, dk, 8u);
}

/* 0 when the child ends so, else -1. */
static int die_wait_child_reports_as_go(void) {
#if defined(__x86_64__)
    if (ergo_os_pipe(die_pipe) != 0) {
        return -1;
    }
    int64_t pid = ergo_sys_call6(57, 0, 0, 0, 0, 0, 0);
    if (pid == 0) {
        (void)ergo_sys_call6(33, die_pipe[1], 2, 0, 0, 0, 0);
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.workers = 1u;
        (void)ergo_sched_run(&c, die_wait_main, NULL, NULL);
        ergo_sys_exit(1);
    }
    (void)ergo_os_close(die_pipe[1]);
    char b[128];
    int64_t n = 0;
    for (;;) {
        int64_t r = ergo_os_read(die_pipe[0], b + n, (size_t)((int64_t)sizeof b - n));
        if (r <= 0 || n + r >= (int64_t)sizeof b) {
            n += r > 0 ? r : 0;
            break;
        }
        n += r;
    }
    (void)ergo_os_close(die_pipe[0]);
    int32_t st = -1;
    int64_t got = pid > 0 ? ergo_sys_call6(61, pid, (int64_t)(intptr_t)&st, 0, 0, 0, 0) : -1;
    if (got != pid || (st & 0x7f) != 0 || ((st >> 8) & 0xff) != 2 || n != (int64_t)(sizeof die_report - 1u)) {
        return -1;
    }
    for (int64_t i = 0; i < n; i++) {
        if (b[i] != die_report[i]) {
            return -1;
        }
    }
    return 0;
#else
    return 0;
#endif
}

/* A Set under Restart: member A defects on every run; its decide closure
   restarts it once (wait 0) and then gives up (-1), which ends the Set:
   the sibling B, asleep for an hour, is stopped (its sleep wakes at once
   on the scheduler's clock and unwinds it to its member boundary, running
   its exit action), and the Set's Wait
   raises A's defect in the owner, a task of its own. */
static int64_t restart_runs;
static int64_t decide_calls;
static int64_t sibling_went_on;
static uint64_t sibling_slept_at;

static int64_t restarting_member(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    restart_runs++;
    static const uint8_t text[] = "panic: member\n";
    ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
}

static int64_t decide_once(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    decide_calls++;
    *(int64_t *)out = decide_calls == 1 ? 0 : -1;
    return 0;
}

static int64_t sleeping_member(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    ergo_exit_enter();
    defer_action(log_action, 9);
    sibling_slept_at = ergo_now() + 1u;
    ergo_std_sleep(3600LL * 1000000000LL);
    sibling_went_on = 1;
    ergo_exit_leave();
    return 0;
}

static int64_t set_owner_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    ergo_exit_enter();
    Clo *decide = clo_new(decide_once, 0, NULL, NULL);
    void *s = ergo_tasks_set_policy(&ergo_desc_int64, 2, 1, decide, -1);
    ergo_closure_drop(decide);
    defer_drop_held(s);
    Clo *sb = clo_new(sleeping_member, 0, NULL, NULL);
    Clo *ab = clo_new(restarting_member, 0, NULL, NULL);
    LAW("RestartSetAdmits", ergo_set_spawn(s, sb, 0u) == 0 && ergo_set_spawn(s, ab, 0u) == 0);
    ergo_closure_drop(sb);
    ergo_closure_drop(ab);
    ergo_set_join(s);
    ExitOut ex = {7, 7};
    ergo_set_wait(&ex, s, 8u);
    ergo_exit_leave();
    *(int64_t *)out = 0;
    return 0;
}

static void set_restart_main(void *arg) {
    (void)arg;
    restart_runs = 0;
    decide_calls = 0;
    sibling_went_on = 0;
    sibling_slept_at = 0;
    dlen = 0;
    Clo *o = clo_new(set_owner_body, 0, NULL, NULL);
    void *k = ergo_task_spawn(o, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(o);
    ergo_task_join(k);
    ExitOut ex = {7, 7};
    ergo_task_exit_contained(&ex, k, 8u);
    void *d = ergo_task_defect(k);
    LAW("RestartRunsAgainUntilDecideGivesUp", restart_runs == 2 && decide_calls == 2);
    LAW("SetWaitRaisesItsMembersDefect", ex.st == 2 && defect_msg_is(d, "member") && held_handle == NULL);
    LAW("GiveUpStopsTheSiblings", sibling_slept_at != 0 && ergo_now() + 1u - sibling_slept_at < 3600ull * 1000000000ull);
    LAW("StoppedMemberUnwindsToItsBoundary", sibling_went_on == 0 && dlen == 1 && dlog[0] == 9);
    ergo_defect_drop(d);
    ergo_handle_drop(k);
}

/* ---- A stopped wait gives its caller nothing (runtime.md I1) ----
   Task T waits in one of the runtime's waits and Main stops it there.
   What stands after the wait (iw_after) never runs, whichever wait it is
   and whether the stop came while it waited or before it (iw_early: T
   yields until it is stopped, then waits). T's exit action runs once and
   to its end though it waits itself, by a sleep and by a Pop a helper
   answers once the action began (a stop never ends a masked wait, I2). T
   ends Stopped, or Defected when the task or Set it waited for ends with
   a defect. No element moved: a stopped Pop leaves the queue without its
   taker, a stopped Push leaves its value out. A Wait of an empty Set does
   not park, so a stop does not end it (IW_SET_EMPTY; Go's Set.Wait). */
enum { IW_LINE, IW_SLEEP, IW_POP, IW_PUSH, IW_BEFORE, IW_WAIT, IW_EXIT, IW_SET, IW_WAIT_DEFECT, IW_EXIT_DEFECT, IW_SET_DEFECT, IW_SET_EMPTY, IW_KINDS };

static const char *const iw_law[IW_KINDS] = {
    "ergo_task_fiber_test: StoppedWaitGivesNothing timeline wait\n",
    "ergo_task_fiber_test: StoppedWaitGivesNothing sleep\n",
    "ergo_task_fiber_test: StoppedWaitGivesNothing Pop\n",
    "ergo_task_fiber_test: StoppedWaitGivesNothing Push\n",
    "ergo_task_fiber_test: StoppedWaitGivesNothing PopBefore\n",
    "ergo_task_fiber_test: StoppedWaitGivesNothing Wait\n",
    "ergo_task_fiber_test: StoppedWaitGivesNothing ExitOf\n",
    "ergo_task_fiber_test: StoppedWaitGivesNothing Set.Wait\n",
    "ergo_task_fiber_test: StoppedWaitKeepsTheDefect Wait\n",
    "ergo_task_fiber_test: StoppedWaitKeepsTheDefect ExitOf\n",
    "ergo_task_fiber_test: StoppedWaitKeepsTheDefect Set.Wait\n",
    "ergo_task_fiber_test: SetWaitThatDidNotParkReturns\n",
};

static void *iw_line, *iw_alarms, *iw_deadline, *iw_q, *iw_never, *iw_answer, *iw_child, *iw_set;
static int64_t iw_kind, iw_early, iw_after, iw_acting, iw_acted, iw_answered;

static int64_t iw_action(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    iw_acting = 1;
    ergo_std_sleep(5);
    QOut o = { 7, 7 };
    ergo_queue_pop(&o, iw_answer, 8u);
    iw_answered = o.v;
    iw_acted++;
    return 0;
}

/* What T waits for: parked until its stop, which its exit action answers
   with a defect in the kinds that keep one. */
static int64_t iw_child_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    ergo_exit_enter();
    if (iw_kind >= IW_WAIT_DEFECT) {
        defer_action(defect_action, 2);
    }
    QOut o = { 7, 7 };
    ergo_queue_pop(&o, iw_never, 8u);
    ergo_exit_leave();
    *(int64_t *)out = 0;
    return 0;
}

static void iw_wait(void) {
    int64_t two = 2;
    QOut o = { 7, 7 };
    ExitOut ex = { 7, 7 };
    switch (iw_kind) {
    case IW_LINE:
        ergo_timeline_wait(iw_line, 9);
        break;
    case IW_SLEEP:
        ergo_std_sleep(3600LL * 1000000000LL);
        break;
    case IW_POP:
        ergo_queue_pop(&o, iw_q, 8u);
        break;
    case IW_PUSH:
        (void)ergo_queue_push(iw_q, &two);
        break;
    case IW_BEFORE:
        ergo_deadline_pop(&o, iw_deadline, iw_q, 8u);
        break;
    case IW_WAIT:
    case IW_WAIT_DEFECT:
        ergo_task_join(iw_child);
        ergo_task_exit(&ex, iw_child, 8u);
        break;
    case IW_EXIT:
    case IW_EXIT_DEFECT:
        ergo_task_join(iw_child);
        ergo_task_exit_contained(&ex, iw_child, 8u);
        break;
    default:
        ergo_set_join(iw_set);
        ergo_set_wait(&ex, iw_set, 8u);
        break;
    }
}

static int64_t iw_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    ergo_exit_enter();
    defer_action(iw_action, 0);
    Clo *b = clo_new(iw_child_body, 0, NULL, NULL);
    if (iw_kind == IW_WAIT || iw_kind == IW_EXIT || iw_kind == IW_WAIT_DEFECT || iw_kind == IW_EXIT_DEFECT) {
        iw_child = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    } else if (iw_kind == IW_SET || iw_kind == IW_SET_DEFECT) {
        (void)ergo_set_spawn(iw_set, b, 0u);
    }
    ergo_closure_drop(b);
    while (iw_early != 0 && !ergo_fiber_stopping()) {
        ergo_yield();
    }
    iw_wait();
    iw_after = 1;
    ergo_exit_leave();
    *(int64_t *)out = 0;
    return 0;
}

static void iw_helper(void *arg) {
    (void)arg;
    while (iw_acting == 0) {
        ergo_yield();
    }
    int64_t v = 9;
    (void)ergo_queue_push(iw_answer, &v);
}

static void iw_main(void *arg) {
    (void)arg;
    int64_t one = 1;
    iw_after = iw_acting = iw_acted = iw_answered = dlen = 0;
    iw_child = NULL;
    iw_line = ergo_timeline_new(0, 0);
    iw_alarms = ergo_timeline_alarms(iw_line);
    iw_deadline = ergo_deadline_new(iw_alarms);
    ergo_deadline_arm(iw_deadline, 9);
    iw_q = ergo_queue_new(&ergo_desc_int64, 1);
    iw_never = ergo_queue_new(&ergo_desc_int64, 1);
    iw_answer = ergo_queue_new(&ergo_desc_int64, 1);
    iw_set = ergo_set_new(&ergo_desc_int64, 0, -1);
    if (iw_kind == IW_PUSH) {
        (void)ergo_queue_push(iw_q, &one);
    }
    Clo *b = clo_new(iw_body, 0, NULL, NULL);
    void *t = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    ErgoFiber *helper = ergo_spawn(iw_helper, NULL);
    for (int64_t i = 0; i < 8; i++) {
        ergo_yield();
    }
    ergo_task_stop_join(t);
    (void)ergo_join(helper);
    ExitOut ex = { 7, 7 };
    ergo_task_exit_contained(&ex, t, 8u);
    /* The queue as a wait that moved nothing leaves it. */
    QOut first = { 7, 7 }, second = { 7, 7 };
    if (iw_kind != IW_PUSH) {
        (void)ergo_queue_offer(iw_q, &one);
    }
    ergo_queue_poll(&first, iw_q, 8u);
    ergo_queue_poll(&second, iw_q, 8u);
    bool keeps = iw_kind == IW_WAIT_DEFECT || iw_kind == IW_EXIT_DEFECT || iw_kind == IW_SET_DEFECT;
    bool ok = iw_after == (iw_kind == IW_SET_EMPTY ? 1 : 0) && iw_acted == 1 && iw_answered == 9 &&
              first.st == 0 && first.v == 1 && second.st == 1 && ergo_timeline_sleepers(iw_line) == 0 &&
              (iw_kind == IW_SET_EMPTY || ex.st == (keeps ? 2 : 3));
    if (keeps) {
        void *d = ergo_task_defect(t);
        ok = ok && defect_msg_is(d, "second");
        ergo_defect_drop(d);
    }
    if (!ok) {
        say(iw_law[iw_kind]);
        failures++;
    }
    if (iw_child != NULL) {
        ergo_handle_drop(iw_child);
    }
    ergo_handle_drop(t);
    ergo_handle_drop(iw_set);
    ergo_handle_drop(iw_answer);
    ergo_handle_drop(iw_never);
    ergo_handle_drop(iw_q);
    ergo_handle_drop(iw_deadline);
    ergo_handle_drop(iw_alarms);
    ergo_handle_drop(iw_line);
}

static void interrupted_wait_laws(void) {
    for (int64_t c = 0; c < IW_KINDS * 2 * 4; c++) {
        iw_kind = c % IW_KINDS;
        /* A Set whose stopped member ends first is one a Wait does not
           park on. */
        iw_early = iw_kind != IW_SET && (c / IW_KINDS) % 2 != 0;
        ErgoSchedConfig cfg;
        __builtin_memset(&cfg, 0, sizeof cfg);
        cfg.deterministic = true;
        cfg.seed = 1u + (uint64_t)c;
        LAW("InterruptedWaitSchedRuns", ergo_sched_run(&cfg, iw_main, NULL, NULL) == 0);
    }
}

/* ---- On four workers: joins, stops and the drain at once ----
   Every worker spawns, joins and stops tasks together: a push, an unlink
   and a walk of the joins in flight, the live count and the drainer run
   on several threads at once (testdata/tla/TaskJoins.tla). Its cells are
   shared (atomic counts), as nb2 makes a value that crosses tasks.
   make test-task-tsan runs it under ThreadSanitizer, which reports a
   plain word two workers touch with no order between them. */
enum { WORKER_TASKS = 16, WORKER_ROUNDS = 24 };

static Clo *worker_clo(BoxedFn fn, int64_t index) {
    Clo *c = (Clo *)ergo_rc_alloc(sizeof(Clo), 0u, ERGO_RC_FLAG_SHARED);
    c->thunk = NULL;
    c->boxed = fn;
    c->desc = NULL;
    c->index = index;
    c->log = NULL;
    c->len = NULL;
    return c;
}

static void *worker_spawn(BoxedFn fn, int64_t index) {
    Clo *c = worker_clo(fn, index);
    void *k = ergo_task_spawn(c, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(c);
    return k;
}

/* A leaf: yields once, gives its index. */
static int64_t worker_leaf(void *clo, const void *arg, void *out) {
    (void)arg;
    ergo_yield();
    *(int64_t *)out = ((Clo *)clo)->index;
    return 0;
}

/* Runs until it is stopped: reached only through its parent's join. */
static int64_t worker_spinner(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    while (!ergo_fiber_stopping()) {
        ergo_yield();
    }
    *(int64_t *)out = 0;
    return 0;
}

/* Parks in a join of a spinner: a stop of it reaches the spinner only
   through the list of joins in flight. */
static int64_t worker_parent(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    void *k = worker_spawn(worker_spinner, 0);
    ergo_task_join(k);
    ergo_handle_drop(k);
    *(int64_t *)out = 0;
    return 0;
}

/* Spawns and joins a leaf each round, and every fourth round stops a
   parent parked in its own join; gives the sum of its leaves' values. */
static int64_t worker_joiner(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    int64_t sum = 0;
    for (int64_t r = 0; r < WORKER_ROUNDS; r++) {
        void *k = worker_spawn(worker_leaf, r);
        ergo_yield();
        ergo_task_join(k);
        int64_t v = -1;
        ergo_task_value(&v, k);
        ergo_handle_drop(k);
        sum += v;
        if (r % 4 == 3) {
            void *p = worker_spawn(worker_parent, r);
            ergo_yield();
            ergo_task_stop_join(p);
            ergo_handle_drop(p);
        }
    }
    *(int64_t *)out = sum;
    return 0;
}

/* ---- Asleep's start-tree walk: self, below, and a fiber above ---- 
   A chain of three tasks waits on one Manual timeline; ergo_task_fiber_under
   sees a task's own waiter and those below it, and not its ancestor's
   fiber; ergo_timeline_asleep sees each task's own sleep. */
static void *under_tl;
static void *under_gate;
static void *under_sib_gate;
static _Atomic(void *) under_task[3];

static int64_t under_sib_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    int64_t v = 0;
    ergo_queue_pop(&v, under_sib_gate, 0u);
    *(int64_t *)out = 0;
    return 0;
}

static int64_t under_chain_body(void *clo, const void *arg, void *out) {
    (void)arg;
    int64_t level = ((Clo *)clo)->index;
    if (level < 2) {
        void *k = worker_spawn(under_chain_body, level + 1);
        atomic_store_explicit(&under_task[level + 1], k, memory_order_release);
    }
    if (level == 0) {
        /* A's own fiber waits on another thing, so Asleep(A) must see C
           and D below it, not A's own sleep. */
        int64_t v = 0;
        ergo_queue_pop(&v, under_gate, 0u);
    } else {
        ergo_timeline_wait(under_tl, 3600LL * 1000000000LL);
    }
    *(int64_t *)out = 0;
    return 0;
}

static void under_chain_main(void *arg) {
    (void)arg;
    under_tl = ergo_timeline_new(0, 0);
    under_gate = ergo_queue_new(&ergo_desc_int64, 1);
    under_sib_gate = ergo_queue_new(&ergo_desc_int64, 1);
    for (int64_t i = 0; i < 3; i++) {
        atomic_store_explicit(&under_task[i], NULL, memory_order_relaxed);
    }
    void *h0 = worker_spawn(under_chain_body, 0);
    atomic_store_explicit(&under_task[0], h0, memory_order_release);
    void *hs = worker_spawn(under_sib_body, 0);
    while (ergo_timeline_sleepers(under_tl) < 2) {
        ergo_yield();
    }
    void *h1 = atomic_load_explicit(&under_task[1], memory_order_acquire);
    void *h2 = atomic_load_explicit(&under_task[2], memory_order_acquire);
    ErgoFiber *f0 = (ErgoFiber *)*ergo_task_fiber_word(h0);
    ErgoFiber *f1 = (ErgoFiber *)*ergo_task_fiber_word(h1);
    ErgoFiber *f2 = (ErgoFiber *)*ergo_task_fiber_word(h2);
    LAW("UnderSeesSelf", ergo_task_fiber_under(h0, f0) == 1);
    LAW("UnderSeesBelow", ergo_task_fiber_under(h0, f2) == 1);
    LAW("UnderDoesNotSeeAbove", ergo_task_fiber_under(h1, f0) == 0);
    LAW("UnderSeesMiddleSelf", ergo_task_fiber_under(h1, f1) == 1);
    LAW("UnderSeesMiddleBelow", ergo_task_fiber_under(h1, f2) == 1);
    LAW("UnderLeafDoesNotSeeAbove", ergo_task_fiber_under(h2, f1) == 0);
    LAW("UnderSeesLeafSelf", ergo_task_fiber_under(h2, f2) == 1);
    LAW("TimelineAsleepSeesRoot", ergo_timeline_asleep(under_tl, h0) == 1);
    LAW("TimelineAsleepSeesMiddle", ergo_timeline_asleep(under_tl, h1) == 1);
    LAW("TimelineAsleepSeesLeaf", ergo_timeline_asleep(under_tl, h2) == 1);
    LAW("TimelineAsleepIgnoresSiblingsSleepers", ergo_timeline_asleep(under_tl, hs) == 0);
    ergo_task_stop_join(h0);
    ergo_task_stop_join(hs);
    ergo_task_drain();
    ergo_handle_drop(h0);
    ergo_handle_drop(h1);
    ergo_handle_drop(h2);
    ergo_handle_drop(hs);
    ergo_handle_drop(under_sib_gate);
    ergo_handle_drop(under_gate);
    ergo_handle_drop(under_tl);
}

static void under_chain_laws(void) {
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = 1u;
    LAW("UnderChainSchedRuns", ergo_sched_run(&c, under_chain_main, NULL, NULL) == 0);
}

/* ---- Asking Asleep while tasks start and end on other workers ----
   A parent starts and stops children, some sleeping on the timeline and
   some ending at once, while asker tasks read ergo_timeline_asleep of the
   parent handle on other workers; TSan reports a plain word touched
   without order. */
enum { CONC_ASKS = 6, CONC_ROUNDS = 24 };
static _Atomic(void *) conc_tl;
static _Atomic(void *) conc_parent;
static _Atomic int conc_done;
static _Atomic int64_t conc_errors;

static int64_t conc_sleep_child(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    void *tl = atomic_load_explicit(&conc_tl, memory_order_acquire);
    ergo_timeline_wait(tl, 3600LL * 1000000000LL);
    *(int64_t *)out = 0;
    return 0;
}

static int64_t conc_parent_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    for (int64_t r = 0; r < CONC_ROUNDS; r++) {
        void *c = worker_spawn(conc_sleep_child, r);
        ergo_yield();
        ergo_task_stop_join(c);
        ergo_handle_drop(c);
        void *l = worker_spawn(worker_leaf, r);
        ergo_yield();
        ergo_task_join(l);
        int64_t v = -1;
        ergo_task_value(&v, l);
        if (v != r) {
            atomic_fetch_add_explicit(&conc_errors, 1, memory_order_relaxed);
        }
        ergo_handle_drop(l);
    }
    atomic_store_explicit(&conc_done, 1, memory_order_release);
    *(int64_t *)out = 0;
    return 0;
}

static int64_t conc_asker_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    void *tl = atomic_load_explicit(&conc_tl, memory_order_acquire);
    void *p = atomic_load_explicit(&conc_parent, memory_order_acquire);
    while (atomic_load_explicit(&conc_done, memory_order_acquire) == 0) {
        int64_t r = ergo_timeline_asleep(tl, p);
        if (r != 0 && r != 1) {
            atomic_fetch_add_explicit(&conc_errors, 1, memory_order_relaxed);
        }
        ergo_yield();
    }
    *(int64_t *)out = 0;
    return 0;
}

static int64_t conc_ok;

static void conc_main(void *arg) {
    (void)arg;
    void *tl = ergo_timeline_new(0, 0);
    atomic_store_explicit(&conc_tl, tl, memory_order_release);
    atomic_store_explicit(&conc_done, 0, memory_order_relaxed);
    atomic_store_explicit(&conc_errors, 0, memory_order_relaxed);
    void *p = worker_spawn(conc_parent_body, 0);
    atomic_store_explicit(&conc_parent, p, memory_order_release);
    void *asks[CONC_ASKS];
    for (int64_t i = 0; i < CONC_ASKS; i++) {
        asks[i] = worker_spawn(conc_asker_body, i);
    }
    ergo_task_join(p);
    int64_t pv = -1;
    ergo_task_value(&pv, p);
    ergo_handle_drop(p);
    for (int64_t i = 0; i < CONC_ASKS; i++) {
        ergo_task_join(asks[i]);
        int64_t av = -1;
        ergo_task_value(&av, asks[i]);
        ergo_handle_drop(asks[i]);
    }
    ergo_task_drain();
    conc_ok = atomic_load_explicit(&conc_errors, memory_order_relaxed) == 0 && pv == 0 && ergo_timeline_sleepers(tl) == 0;
    ergo_handle_drop(tl);
}

static void conc_laws(void) {
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = 4u;
    conc_ok = -1;
    LAW("AsleepConcurrentSchedRuns", ergo_sched_run(&c, conc_main, NULL, NULL) == 0);
    LAW("AsleepAsksWhileTasksStartAndEnd", conc_ok == 1);
}

/* ---- Each task fiber's own context head, on one worker ----
   Two tasks each set a head naming themselves, yield while the other sets
   its own, and read their own back: a head is the running fiber's, in
   the hosted runtime as in the freestanding one (ergo_task.c,
   exits_now). */
typedef struct OwnHead {
    ErgoDropFn drop;
    int64_t who;
} OwnHead;

static void own_head_drop(void *h) { (void)h; }

static int64_t own_head_ok[2];

static int64_t own_head_body(void *clo, const void *arg, void *out) {
    (void)arg;
    int64_t i = ((Clo *)clo)->index;
    OwnHead *h = (OwnHead *)ergo_rc_alloc(sizeof(OwnHead), 0u, ERGO_RC_FLAG_SHARED);
    h->drop = own_head_drop;
    h->who = i;
    ergo_task_ctx_set(h);
    ergo_handle_drop(h);
    ergo_yield();
    ergo_yield();
    OwnHead *g = (OwnHead *)ergo_task_ctx_get();
    own_head_ok[i] = g != NULL && g->who == i;
    ergo_task_ctx_set(NULL);
    *(int64_t *)out = 0;
    return 0;
}

static void own_head_main(void *arg) {
    (void)arg;
    void *a = worker_spawn(own_head_body, 0);
    void *b = worker_spawn(own_head_body, 1);
    ergo_task_join(a);
    ergo_task_join(b);
    ergo_handle_drop(a);
    ergo_handle_drop(b);
}

static void own_head_laws(void) {
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = 1u;
    own_head_ok[0] = 0;
    own_head_ok[1] = 0;
    LAW("OwnHeadSchedRuns", ergo_sched_run(&c, own_head_main, NULL, NULL) == 0);
    LAW("EachTaskReadsItsOwnHead", own_head_ok[0] == 1 && own_head_ok[1] == 1);
}

/* ---- One sync.Ref that fibers on every worker use ----
   Each function runs past its quantum, so it gives way while it holds the
   Ref (ergo_ref.c, testdata/tla/RefWait.tla): the others, and the main
   fiber too, wait for the hold and get it, and every write is kept. */
enum { HELD_REF_FIBERS = 16 };

static void *held_ref;
static _Atomic uint32_t held_ref_taken;
static int64_t held_ref_sum;

static int64_t held_ref_step(void *clo, const void *arg, void *out) {
    (void)clo;
    int64_t v = *(const int64_t *)arg;
    atomic_store_explicit(&held_ref_taken, 1u, memory_order_release);
    for (int i = 0; i < 2 * ERGO_SCHED_QUANTUM; i++) {
        ergo_step();
    }
    *(int64_t *)out = v + 1;
    return 0;
}

static int64_t held_ref_body(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    Clo c;
    __builtin_memset(&c, 0, sizeof c);
    c.boxed = held_ref_step;
    ergo_ref_update(held_ref, &c);
    *(int64_t *)out = 0;
    return 0;
}

static void held_ref_main(void *arg) {
    (void)arg;
    void *tk[HELD_REF_FIBERS];
    for (int64_t i = 0; i < HELD_REF_FIBERS; i++) {
        tk[i] = worker_spawn(held_ref_body, i);
    }
    /* On one worker a task that took the Ref gave way inside its
       function, so main finds it held. */
    while (atomic_load_explicit(&held_ref_taken, memory_order_acquire) == 0u) {
        ergo_yield();
    }
    int64_t none = 0;
    (void)held_ref_body(NULL, NULL, &none);
    for (int i = 0; i < HELD_REF_FIBERS; i++) {
        ergo_task_join(tk[i]);
        ergo_handle_drop(tk[i]);
    }
    ergo_task_drain();
    ergo_ref_get(&held_ref_sum, held_ref);
}

static void held_ref_laws(void) {
    for (uint32_t workers = 1u; workers <= 8u; workers *= 2u) {
        int64_t zero = 0;
        held_ref = ergo_ref_new(&ergo_desc_int64, &zero);
        held_ref_sum = -1;
        atomic_store_explicit(&held_ref_taken, 0u, memory_order_relaxed);
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.workers = workers;
        LAW("HeldRefWorkersSchedRuns", ergo_sched_run(&c, held_ref_main, NULL, NULL) == 0);
        LAW("HeldRefKeepsEveryWorkersWrite", held_ref_sum == HELD_REF_FIBERS + 1);
        ergo_handle_drop(held_ref);
    }
}

static int64_t worker_sums_ok;

static void workers_main(void *arg) {
    (void)arg;
    void *tk[WORKER_TASKS];
    for (int64_t i = 0; i < WORKER_TASKS; i++) {
        tk[i] = worker_spawn(worker_joiner, i);
    }
    int64_t ok = 0;
    for (int64_t i = 0; i < WORKER_TASKS; i++) {
        ergo_task_join(tk[i]);
        int64_t v = -1;
        ergo_task_value(&v, tk[i]);
        ergo_handle_drop(tk[i]);
        ok += v == WORKER_ROUNDS * (WORKER_ROUNDS - 1) / 2;
    }
    ergo_task_drain();
    worker_sums_ok = ok;
}

static void workers_laws(void) {
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = 4u;
    worker_sums_ok = 0;
    LAW("WorkersSchedRuns", ergo_sched_run(&c, workers_main, NULL, NULL) == 0);
    LAW("WorkersJoinEveryTask", worker_sums_ok == WORKER_TASKS);
    conc_laws();
    held_ref_laws();
}

int main(int argc, char **argv, char **envp) {
    (void)envp;
#if !defined(ERGO_FREESTANDING)
    ergo_rt_init(argc, argv, envp);
#endif
    /* make test-task-tsan: the hosted runtime's laws of a task's own
       head and the workers' laws, under TSan. */
    if (argc > 1 && argv[1][0] == '-' && argv[1][1] == 'w') {
        own_head_laws();
        workers_laws();
        return failures != 0;
    }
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
    transform_spawn_laws();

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
        LAW("StopSchedRuns", ergo_sched_run(&c, stop_main, NULL, NULL) == 0);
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
        LAW("VirtualClockSchedRuns", ergo_sched_run(&c, vclock_main, NULL, NULL) == 0);
    }
    for (uint64_t seed = 1; seed <= 8; seed++) {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.deterministic = true;
        c.seed = seed;
        LAW("DefectSchedRuns", ergo_sched_run(&c, defect_main, NULL, NULL) == 0);
        LAW("SetRestartSchedRuns", ergo_sched_run(&c, set_restart_main, NULL, NULL) == 0);
    }
    stop_tree_laws();
    interrupted_wait_laws();
    /* The fiber's end dropped the body, its run record and its reference
       to the cell; the joins and handle drops the rest. */
    LAW("NoBlockOutlivesTheTasks", ergo_alloc_stats().live_blocks == live);
    LAW("AllAsleepEndsAsGo", asleep_child_ends_as_go() == 0);
    LAW("DieJoinedThroughWaitEndsAsGosPanic", die_wait_child_reports_as_go() == 0);
    under_chain_laws();
    own_head_laws();
    workers_laws();
    return failures != 0;
}
