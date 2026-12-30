/* ergo_task_alarms_test.c: std/task's StopAfter alarms (ergo_tokens.c,
   task_alarms) on two workers, run by make test-task-alarms-tsan under
   ThreadSanitizer, hosted (TASK_SRCS). Tasks on both workers arm alarms
   on the host's timers and on their own time.Manual timeline, move the
   timeline (its settle fires the due alarms), spawn leaves whose ends
   settle the host's alarms, and cancel, so the run's one list of armed alarms
   is linked, unlinked and walked on two threads at once; TSan reports a
   plain word two workers touch with no order between them. Exit status
   0 when every law holds; a broken law writes its name to standard
   error. */
#include "ergo_rt.h"
#include "fiber.h"

int64_t ergo_time_host_mono(void);

static int failures;

static void say(const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)s, n);
}

#define LAW(name, cond)                                  \
    do {                                                 \
        if (!(cond)) {                                   \
            say("ergo_task_alarms_test: " name "\n");  \
            failures++;                                  \
        }                                                \
    } while (0)

typedef int64_t (*BoxedFn)(void *clo, const void *arg, void *out);

/* A closure cell as compiler/nb2/emit lays it out (thunk, boxed entry,
   descriptor), then the test's index; shared, as a value that crosses
   tasks is. */
typedef struct AlarmsClo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    int64_t index;
} AlarmsClo;

enum { ALARMS_TASKS = 8, ALARMS_ROUNDS = 64 };

static void *alarms_spawn(BoxedFn fn, int64_t index) {
    AlarmsClo *c = (AlarmsClo *)ergo_rc_alloc(sizeof(AlarmsClo), 0u, ERGO_RC_FLAG_SHARED);
    c->thunk = NULL;
    c->boxed = fn;
    c->desc = NULL;
    c->index = index;
    void *k = ergo_task_spawn(c, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(c);
    return k;
}

/* A leaf: yields once and ends; its end settles the host's alarms. */
static int64_t alarms_leaf(void *clo, const void *arg, void *out) {
    (void)arg;
    ergo_yield();
    *(int64_t *)out = ((AlarmsClo *)clo)->index;
    return 0;
}

/* The tasks' one target: runs until an alarm stops it. Every alarm names
   it and only alarms_main joins it, after every arming task ended, so a
   fire reads its fiber word with no join writing it (a join that clears
   the word while another worker's fire reads it is ergo_task_fiber.c's,
   not the list's). */
static int64_t alarms_target(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    while (!ergo_fiber_stopping()) {
        ergo_yield();
    }
    *(int64_t *)out = 0;
    return 0;
}

static void *alarms_target_task;

/* Each round three alarms on the target: one on the host's timers due at
   once (a task's end or the Cancel fires it), one on this task's
   timeline that the Advance fires, one on the host's timers an hour out
   that the Cancel disarms; and a leaf whose end settles the host's
   alarms. Gives the rounds whose Cancels answered as Go's. */
static int64_t alarms_arming(void *clo, const void *arg, void *out) {
    (void)arg;
    int64_t me = ((AlarmsClo *)clo)->index;
    void *host = ergo_alarms_host();
    void *tl = ergo_timeline_new(0, 0);
    void *line = ergo_timeline_alarms(tl);
    void *k = alarms_target_task;
    int64_t ok = 0;
    for (int64_t r = 0; r < ALARMS_ROUNDS; r++) {
        void *leaf = alarms_spawn(alarms_leaf, me);
        void *soon = ergo_task_alarm_arm(host, k, 1);
        void *moved = ergo_task_alarm_arm(line, k, 10);
        void *late = ergo_task_alarm_arm(host, k, 3600ll * 1000000000ll);
        ergo_yield();
        ergo_timeline_advance(tl, 10);
        int64_t late_armed = ergo_task_alarm_cancel(late);
        ergo_task_join(leaf);
        int64_t soon_armed = ergo_task_alarm_cancel(soon);
        int64_t moved_armed = ergo_task_alarm_cancel(moved);
        ok += late_armed == 1 && soon_armed == 0 && moved_armed == 0;
        ergo_handle_drop(soon);
        ergo_handle_drop(moved);
        ergo_handle_drop(late);
        ergo_handle_drop(leaf);
    }
    ergo_handle_drop(line);
    ergo_handle_drop(tl);
    ergo_handle_drop(host);
    *(int64_t *)out = ok;
    return 0;
}

/* ---- The join shape (make test-task-alarms-join-tsan: the binary's
   -j): alarms name tasks their owners join while the alarms fire. Each
   arming task spawns, each round, a target of its own (it yields a few
   times and ends, or ends at a stop) and a leaf, arms three alarms due
   at once on the host's timers naming the target, and joins the target:
   the leaves' ends on the other worker settle the host's alarms, so a
   fire reads a target's fiber word while its owner's join clears it and
   frees the fiber, whose slot the next spawn takes. No task but a target
   is ever named, so a leaf that sees a stop was stopped by a fire that
   read a stale word (StopReachesOnlyItsTarget). */
static _Atomic int64_t alarms_bystander_stops;

/* A leaf that counts a stop it saw: no alarm names it. */
static int64_t alarms_join_leaf(void *clo, const void *arg, void *out) {
    (void)arg;
    ergo_yield();
    if (ergo_fiber_stopping()) {
        atomic_fetch_add(&alarms_bystander_stops, 1);
    }
    *(int64_t *)out = ((AlarmsClo *)clo)->index;
    return 0;
}

/* A target: a few yields, then its end; a stop ends it sooner. */
static int64_t alarms_join_target(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    for (int i = 0; i < 3 && !ergo_fiber_stopping(); i++) {
        ergo_yield();
    }
    *(int64_t *)out = 0;
    return 0;
}

static int64_t alarms_join_arming(void *clo, const void *arg, void *out) {
    (void)arg;
    int64_t me = ((AlarmsClo *)clo)->index;
    void *host = ergo_alarms_host();
    for (int64_t r = 0; r < 4 * ALARMS_ROUNDS; r++) {
        void *target = alarms_spawn(alarms_join_target, me);
        void *leaf = alarms_spawn(alarms_join_leaf, me);
        void *soon[3];
        for (int i = 0; i < 3; i++) {
            soon[i] = ergo_task_alarm_arm(host, target, 1);
        }
        ergo_task_join(target);
        ergo_task_join(leaf);
        for (int i = 0; i < 3; i++) {
            (void)ergo_task_alarm_cancel(soon[i]);
            ergo_handle_drop(soon[i]);
        }
        ergo_handle_drop(target);
        ergo_handle_drop(leaf);
    }
    ergo_handle_drop(host);
    *(int64_t *)out = 1;
    return 0;
}

static int64_t alarms_join_ended;

static void alarms_join_main(void *arg) {
    (void)arg;
    void *tk[ALARMS_TASKS];
    for (int64_t i = 0; i < ALARMS_TASKS; i++) {
        tk[i] = alarms_spawn(alarms_join_arming, i);
    }
    int64_t n = 0;
    for (int64_t i = 0; i < ALARMS_TASKS; i++) {
        ergo_task_join(tk[i]);
        int64_t v = 0;
        ergo_task_value(&v, tk[i]);
        ergo_handle_drop(tk[i]);
        n += v;
    }
    ergo_task_drain();
    alarms_join_ended = n;
}

/* ---- The drain (one, two and four workers): tasks that end at once arm
   alarms on a task that has ended, on whichever worker runs them, and
   drop them: one an hour ahead, one on a timeline that never moves, and
   one whose deadline sweeps over the drain that follows. When the drain
   returns no alarm, listed or held by a timer another worker has yet to
   disarm, holds a block, and a fire inside it left the ended task's
   value alone. */
enum { ALARMS_DRAIN_ROUNDS = 256 };

static int64_t alarms_drain_kept_none;
static int64_t alarms_drain_values;
static void *alarms_drain_host;
static void *alarms_drain_line;

static int64_t alarms_drain_arming(void *clo, const void *arg, void *out) {
    (void)arg;
    int64_t r = ((AlarmsClo *)clo)->index;
    void *k = alarms_target_task;
    ergo_handle_drop(ergo_task_alarm_arm(alarms_drain_host, k, 3600ll * 1000000000ll));
    ergo_handle_drop(ergo_task_alarm_arm(alarms_drain_line, k, 10));
    ergo_handle_drop(ergo_task_alarm_arm(alarms_drain_host, k, 1 + r * 500));
    *(int64_t *)out = r;
    return 0;
}

static void alarms_drain_main(void *arg) {
    (void)arg;
    alarms_drain_kept_none = 0;
    alarms_drain_values = 0;
    alarms_drain_host = ergo_alarms_host();
    void *tl = ergo_timeline_new(0, 0);
    alarms_drain_line = ergo_timeline_alarms(tl);
    for (int64_t r = 0; r < ALARMS_DRAIN_ROUNDS; r++) {
        uint64_t live = ergo_alloc_stats().live_blocks;
        alarms_target_task = alarms_spawn(alarms_leaf, r);
        ergo_task_join(alarms_target_task);
        void *tk[4];
        for (int64_t i = 0; i < 4; i++) {
            tk[i] = alarms_spawn(alarms_drain_arming, r);
        }
        for (int64_t i = 0; i < 4; i++) {
            ergo_task_join(tk[i]);
            ergo_handle_drop(tk[i]);
        }
        ergo_task_drain();
        int64_t v = -1;
        ergo_task_value(&v, alarms_target_task);
        alarms_drain_values += v == r;
        ergo_handle_drop(alarms_target_task);
        alarms_drain_kept_none += ergo_alloc_stats().live_blocks == live;
    }
    ergo_handle_drop(alarms_drain_line);
    ergo_handle_drop(tl);
    ergo_handle_drop(alarms_drain_host);
}

static int64_t alarms_rounds_ok;
static int64_t alarms_target_stopped;

static void alarms_main(void *arg) {
    (void)arg;
    alarms_target_task = alarms_spawn(alarms_target, -1);
    void *tk[ALARMS_TASKS];
    for (int64_t i = 0; i < ALARMS_TASKS; i++) {
        tk[i] = alarms_spawn(alarms_arming, i);
    }
    int64_t ok = 0;
    for (int64_t i = 0; i < ALARMS_TASKS; i++) {
        ergo_task_join(tk[i]);
        int64_t v = -1;
        ergo_task_value(&v, tk[i]);
        ergo_handle_drop(tk[i]);
        ok += v;
    }
    /* The first alarm due stopped the target, so this join returns. */
    ergo_task_join(alarms_target_task);
    alarms_target_stopped = 1;
    ergo_handle_drop(alarms_target_task);
    ergo_task_drain();
    alarms_rounds_ok = ok;
}

/* ---- A deadline while every task waits (one worker, as a program nb2
   builds): the target parks, so only its alarm's own timer can wake the
   run. With no timer every fiber is parked with nothing ahead, and the
   scheduler says so (alarms_asleep names the step). */
static const char *alarms_step = "";

static void alarms_asleep(void) {
    say("ergo_task_alarms_test: every task waits past its deadline: ");
    say(alarms_step);
    say("\n");
    ergo_sys_exit(1);
}

static int64_t alarms_parked(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    while (!ergo_fiber_stopping()) {
        ergo_park();
    }
    *(int64_t *)out = 0;
    return 0;
}

static void alarms_deadline(const char *step, void *token, int64_t d) {
    alarms_step = step;
    void *k = alarms_spawn(alarms_parked, 0);
    void *a = ergo_task_alarm_arm(token, k, d);
    ergo_task_join(k);
    LAW("AFiredAlarmIsNotCanceled", ergo_task_alarm_cancel(a) == 0);
    ergo_handle_drop(a);
    ergo_handle_drop(k);
}

/* Wait on a task a stop ended that was not the waiter's: the stop is
   raised in the waiter, whose own task then ends stopped, and nothing
   after the Wait runs. The stop is an alarm's, or a third task's stop of
   the task that started the target. */
static void *alarms_wait_target;
static int64_t alarms_wait_went_on;

static int64_t alarms_waiter(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    struct { int64_t status; int64_t e; } x;
    ergo_task_join(alarms_wait_target);
    ergo_task_exit(&x, alarms_wait_target, 8u);
    alarms_wait_went_on += 1;
    *(int64_t *)out = 7;
    return 0;
}

static int64_t alarms_starter(void *clo, const void *arg, void *out) {
    alarms_wait_target = alarms_spawn(alarms_parked, 0);
    return alarms_parked(clo, arg, out);
}

/* A frame whose exit action, the first of two to run, raises that stop. */
static int64_t alarms_exit_ran;
static int64_t alarms_exit_went_on;

static int64_t alarms_exit_plain(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    alarms_exit_ran += 1;
    return 0;
}

static int64_t alarms_exit_frame(void *clo, const void *arg, void *out) {
    static const BoxedFn actions[2] = {alarms_exit_plain, alarms_waiter};
    (void)clo;
    (void)arg;
    ergo_exit_enter();
    for (int i = 0; i < 2; i++) {
        AlarmsClo *c = (AlarmsClo *)ergo_rc_alloc(sizeof(AlarmsClo), 0u, ERGO_RC_FLAG_SHARED);
        c->thunk = NULL;
        c->boxed = actions[i];
        c->desc = NULL;
        c->index = i;
        ergo_on_exit(c);
        ergo_closure_drop(c);
    }
    ergo_exit_leave();
    alarms_exit_went_on += 1;
    *(int64_t *)out = 7;
    return 0;
}

static int64_t alarms_exit_status(void *k) {
    struct { int64_t status; int64_t e; } x;
    ergo_task_join(k);
    ergo_task_exit_contained(&x, k, 8u);
    return x.status;
}

static void alarms_wait_laws(void *host) {
    alarms_step = "a Wait on a task its alarm stops";
    alarms_wait_target = alarms_spawn(alarms_parked, 0);
    void *a = ergo_task_alarm_arm(host, alarms_wait_target, 1000000);
    void *w = alarms_spawn(alarms_waiter, 0);
    LAW("AWaitRaisesTheAlarmsStop", alarms_exit_status(w) == 3 && alarms_wait_went_on == 0);
    ergo_handle_drop(a);
    ergo_handle_drop(w);
    ergo_handle_drop(alarms_wait_target);
    alarms_step = "a Wait on a task its starter's stop ends";
    alarms_wait_target = NULL;
    void *s = alarms_spawn(alarms_starter, 0);
    while (alarms_wait_target == NULL) {
        ergo_yield();
    }
    w = alarms_spawn(alarms_waiter, 0);
    ergo_yield();
    ergo_task_stop_join(s);
    LAW("AWaitRaisesAnyStop", alarms_exit_status(w) == 3 && alarms_wait_went_on == 0);
    ergo_handle_drop(w);
    w = alarms_spawn(alarms_exit_frame, 0);
    LAW("AStopRaisedInAnExitActionEndsItsTask", alarms_exit_status(w) == 3 && alarms_exit_ran == 1 && alarms_wait_went_on == 0 && alarms_exit_went_on == 0);
    ergo_handle_drop(s);
    ergo_handle_drop(w);
    ergo_handle_drop(alarms_wait_target);
}

static void *alarms_kept;

static void alarms_deadline_main(void *arg) {
    (void)arg;
    void *host = ergo_alarms_host();
    void *tl = ergo_timeline_new(0, 0);
    void *line = ergo_timeline_alarms(tl);
    alarms_deadline("the host's clock, 1ms", host, 1000000);
    alarms_deadline("the host's clock, due now", host, 0);
    alarms_deadline("a timeline, due now", line, 0);
    alarms_wait_laws(host);
    /* The timer's reference goes with the alarm: a Cancel's and a
       settle's alarm is freed at its last drop, its deadline ahead. */
    void *k = alarms_spawn(alarms_leaf, 0);
    ergo_task_join(k);
    uint64_t live = ergo_alloc_stats().live_blocks;
    void *a = ergo_task_alarm_arm(host, k, 3600ll * 1000000000ll);
    LAW("AnAlarmAheadIsCanceled", ergo_task_alarm_cancel(a) == 1);
    ergo_handle_drop(a);
    LAW("CancelTakesTheTimerBack", ergo_alloc_stats().live_blocks == live);
    a = ergo_task_alarm_arm(host, k, 3600ll * 1000000000ll);
    ergo_handle_drop(a);
    LAW("ASettleFiresIt", ergo_task_alarm_settle(NULL, ergo_time_host_mono() + 7200ll * 1000000000ll) == 1);
    LAW("ASettleTakesTheTimerBack", ergo_alloc_stats().live_blocks == live);
    /* One left armed, its handle kept past the scheduler's end. */
    alarms_kept = ergo_task_alarm_arm(host, k, 3600ll * 1000000000ll);
    ergo_handle_drop(k);
    ergo_handle_drop(line);
    ergo_handle_drop(tl);
    ergo_handle_drop(host);
}

/* An alarm's stop from another worker while the owner starts its join, the
   two moved against each other over every pair of delays: the stop reaches
   the target whichever comes first (testdata/tla/TaskAlarms.tla,
   FireReachesUntilJoined). One it misses leaves every fiber parked; the
   deadline only ends that hang and names it (all_asleep is seen with one
   worker only). */
void ergo_task_stop_unless_ended(void *h);

enum { ALARMS_MEET_SWEEP = 128 };

static _Atomic uint32_t alarms_meet_ready;
static _Atomic uint32_t alarms_meet_go;
static uint32_t alarms_meet_spin;
static void *alarms_meet_task;

static void alarms_spin(uint32_t n) {
    for (volatile uint32_t i = 0; i < n; i++) {
    }
}

static void alarms_meet_missed(ErgoIoOp *op, bool fired) {
    (void)op;
    if (fired) {
        alarms_asleep();
    }
}

static void alarms_meet_stopper(void *arg) {
    (void)arg;
    atomic_store(&alarms_meet_ready, 1u);
    while (atomic_load(&alarms_meet_go) == 0u) {
    }
    alarms_spin(alarms_meet_spin);
    ergo_task_stop_unless_ended(alarms_meet_task);
}

static void alarms_meet_main(void *arg) {
    (void)arg;
    static ErgoIoOp hung;
    alarms_step = "a stop as its join starts";
    ergo_timer_arm(&hung, ergo_now() + 60ull * 1000000000ull, alarms_meet_missed);
    for (uint32_t r = 0; r < ALARMS_MEET_SWEEP * ALARMS_MEET_SWEEP; r++) {
        void *k = alarms_spawn(alarms_parked, 0);
        alarms_meet_task = k;
        alarms_meet_spin = r % ALARMS_MEET_SWEEP;
        atomic_store(&alarms_meet_ready, 0u);
        atomic_store(&alarms_meet_go, 0u);
        ErgoFiber *s = ergo_spawn(alarms_meet_stopper, NULL);
        while (atomic_load(&alarms_meet_ready) == 0u) {
        }
        atomic_store(&alarms_meet_go, 1u);
        alarms_spin(r / ALARMS_MEET_SWEEP);
        ergo_task_join(k);
        ergo_join(s);
        ergo_handle_drop(k);
    }
    LAW("NoRoundWaitsForEver", ergo_timer_disarm(&hung));
}

/* The scheduler's end takes the alarm off the run's list: no later run's
   settle meets it, and only the kept handle holds it. */
static void alarms_end_laws(void) {
    int64_t at = 0;
    LAW("TheEndLeavesNoArmedAlarm", ergo_task_alarm_next(NULL, &at) == 0);
    LAW("AnAlarmEndedWithTheRunIsNotCanceled", ergo_task_alarm_cancel(alarms_kept) == 0);
    uint64_t live = ergo_alloc_stats().live_blocks;
    ergo_handle_drop(alarms_kept);
    LAW("TheEndDropsTheTimersReference", ergo_alloc_stats().live_blocks < live);
}

int main(int argc, char **argv, char **envp) {
    ergo_rt_init(argc, argv, envp);
    /* The host mono's origin is made at its first read with no order
       between workers (ergo_os.c, mono0): read it here, before the
       workers start, so a report names the alarms' list. */
    (void)ergo_time_host_mono();
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = 2u;
    if (argc > 1 && argv[1][0] == '-' && argv[1][1] == 'j') {
        LAW("AlarmsJoinSchedRuns", ergo_sched_run(&c, alarms_join_main, NULL, NULL) == 0);
        LAW("EveryArmingTaskEnds", alarms_join_ended == ALARMS_TASKS);
        LAW("StopReachesOnlyItsTarget", atomic_load(&alarms_bystander_stops) == 0);
        return failures != 0;
    }
    LAW("AlarmsSchedRuns", ergo_sched_run(&c, alarms_main, NULL, NULL) == 0);
    /* Go's Cancel: true only for the alarm still armed (the hour-out
       one); the due ones fired at the Advance, at the leaf's end or at
       the Cancel itself. */
    LAW("EveryCancelAnswersAsGo", alarms_rounds_ok == ALARMS_TASKS * ALARMS_ROUNDS);
    LAW("AnAlarmStopsItsTask", alarms_target_stopped == 1);
    LAW("MeetSchedRuns", ergo_sched_run(&c, alarms_meet_main, NULL, NULL) == 0);
    for (uint32_t w = 1u; w <= 4u; w *= 2u) {
        c.workers = w;
        LAW("DrainSchedRuns", ergo_sched_run(&c, alarms_drain_main, NULL, NULL) == 0);
        LAW("TheDrainLeavesNoAlarmBlock", alarms_drain_kept_none == ALARMS_DRAIN_ROUNDS);
        LAW("AFireInsideTheDrainStopsNothing", alarms_drain_values == ALARMS_DRAIN_ROUNDS);
    }
    c.workers = 1u;
    c.all_asleep = alarms_asleep;
    LAW("DeadlineSchedRuns", ergo_sched_run(&c, alarms_deadline_main, NULL, NULL) == 0);
    alarms_end_laws();
    return failures != 0;
}
