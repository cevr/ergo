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

int main(int argc, char **argv, char **envp) {
    ergo_rt_init(argc, argv, envp);
    /* The host mono's origin is made at its first read with no order
       between workers (ergo_os.c, mono0): read it here, before the
       workers start, so a report names the alarms' list. */
    (void)ergo_time_host_mono();
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = 2u;
    LAW("AlarmsSchedRuns", ergo_sched_run(&c, alarms_main, NULL, NULL) == 0);
    /* Go's Cancel: true only for the alarm still armed (the hour-out
       one); the due ones fired at the Advance, at the leaf's end or at
       the Cancel itself. */
    LAW("EveryCancelAnswersAsGo", alarms_rounds_ok == ALARMS_TASKS * ALARMS_ROUNDS);
    LAW("AnAlarmStopsItsTask", alarms_target_stopped == 1);
    return failures != 0;
}
