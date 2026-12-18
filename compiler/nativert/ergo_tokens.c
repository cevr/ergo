/* ergo_tokens.c: the prelude's runtime-made values Ergo code only passes
   on, on the native backend: an AlarmClock (the t row kind alarms;
   runtime/v1.AlarmClock) and a TestDirectory (the t row kind testdir;
   runtime/v1.TestDirectory). Each is a handle (mir KHandle): the address
   of a counted shared cell whose payload starts with its drop routine
   (ergo_handle_drop).

   An AlarmClock names the time a Scheduler's runtime waits arm their
   alarms on: the host's timers (ergo_alarms_host, Scheduler.Alarms of
   LiveScheduler) or a time.Manual's timeline (ergo_timeline_alarms). No
   Ergo operation reads one (its one operation is the unexported
   runtimeOnly); the runtime reads its now (ergo_alarms_now) for a
   Deadline and for std/task's Alarm (below), and no wait arms an alarm on
   it (a wait that would park is the task runtime's "would park" defect).
   So the cell keeps only which time it names: the host's timers, or a
   timeline.

   A TestDirectory is the test runner's folder (prelude.TestAmbient's
   folder()): only the runner makes one (ergo_testdir_open, which the
   native test runner's case folder calls), so no row makes one and a
   native program holds one only where a runner gives it; Name is its
   absolute path. */

#include "ergo_rt.h"

ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

typedef struct ErgoAlarms {
    ErgoDropFn drop;
    void *tl; /* the timeline cell, or NULL for the host's timers */
} ErgoAlarms;

/* The timeline cell's head (ergo_timeline.c): drop, start, now. */
typedef struct ErgoTimelineHead {
    ErgoDropFn drop;
    int64_t start;
    int64_t now;
} ErgoTimelineHead;

int64_t ergo_time_host_mono(void);

/* An AlarmClock's cell owns its timeline reference, if any. */
void ergo_alarms_drop_payload(void *h) {
    ErgoAlarms *a = (ErgoAlarms *)h;
    if (a->tl != NULL) {
        ergo_handle_drop(a->tl);
    }
}

static void *alarms_new(void *tl) {
    ErgoAlarms *a = (ErgoAlarms *)ergo_rc_alloc((uint64_t)sizeof(ErgoAlarms), 0u, ERGO_RC_FLAG_SHARED);
    a->drop = ergo_alarms_drop_payload;
    a->tl = tl == NULL ? NULL : ergo_rc_dup(tl);
    return a;
}

/* HostAlarms(): the host's timers. */
void *ergo_alarms_host(void) { return alarms_new(NULL); }

/* Timeline.Alarms(): the timeline as the runtime's waits use it. */
void *ergo_timeline_alarms(void *tl) { return alarms_new(tl); }

/* ergo_alarms_now(alarms): the monotonic reading of the time the token
   names, nanoseconds on the token's own origin (a timeline's start, the
   host mono's first read): readings compare and subtract within one
   token, as the Go route's AlarmClock.Now readings do. */
int64_t ergo_alarms_now(void *h) {
    ErgoAlarms *a = (ErgoAlarms *)h;
    if (a->tl == NULL) {
        return ergo_time_host_mono();
    }
    ErgoTimelineHead *t = (ErgoTimelineHead *)a->tl;
    return (int64_t)((uint64_t)t->now - (uint64_t)t->start);
}

typedef struct ErgoTestDir {
    ErgoDropFn drop;
    const uint8_t *dir;
    int64_t len;
} ErgoTestDir;

/* Dropping a TestDirectory's cell drops the path block it owns. */
void ergo_testdir_drop_payload(void *h) {
    ErgoTestDir *d = (ErgoTestDir *)h;
    ergo_rc_drop((void *)d->dir, NULL);
}

/* ergo_testdir_open(path): a TestDirectory naming the folder at path, as
   the test runner makes one for a case (runtime/v1.OpenTestDirectory).
   The cell owns a counted copy of path's bytes, so a path that is a
   static literal (the native runner's) is never dropped as a block. */
void *ergo_testdir_open(ErgoStr path) {
    ErgoStr own = ergo_host_text(path.ptr, path.len);
    ErgoTestDir *d = (ErgoTestDir *)ergo_rc_alloc((uint64_t)sizeof(ErgoTestDir), 0u, ERGO_RC_FLAG_SHARED);
    d->drop = ergo_testdir_drop_payload;
    d->dir = own.ptr;
    d->len = own.len;
    return d;
}

/* TestDirectory.Name(): the folder's absolute path, as a string of its
   own. */
ErgoStr ergo_testdir_name(void *h) {
    ErgoTestDir *d = (ErgoTestDir *)h;
    return ergo_host_text(d->dir, d->len);
}

/* ---- std/task's Alarm (runtime/v1.TaskAlarm, the t row kind
   taskalarm): what StopAfter armed, one alarm on an AlarmClock token that
   stops a task once d has passed, acting after every other event of its
   instant (AlarmClock.AfterSettled; docs/spec/runtime.md, Tasks 14). A
   cell (mir KHandle): the token and the task it holds a reference to, the
   fire reading on the token's origin, and its state: unarmed (a d of zero
   or less), armed, fired or canceled.

   An armed alarm is on the run's list (task_alarms, in arming order; one
   worker, plain words), which holds a reference to it until it fires or
   Cancel disarms it, so an Alarm the program dropped still fires, as Go's
   timer does. It fires eagerly, at the first point that sees its time
   pass (ergo_task_alarm_settle): a timeline's Advance at each instant,
   after the sleepers of that instant ran to their next wait, a
   VirtualClock's move, and a task's end (the host's timers: its now read
   there); Cancel reads it too. On a time.Manual that is exactly Go's:
   when Advance returns, every alarm due by then has fired, in arming
   order within an instant. A fire on a task that has ended stops nothing
   (Go's result); on one that has not, it stops the task's fiber
   (ergo_fiber_stop), whose ExitOf then gives Stopped. A task has ended
   when its cell's fiber word is NULL (it ran inline, or a join took it)
   or names a fiber that ended; the task whose end runs the settle has
   ended too (its block returned before the stop reached it: Done). */

#include "fiber.h"

enum { TASK_ALARM_UNARMED = 0, TASK_ALARM_ARMED = 1, TASK_ALARM_FIRED = 2, TASK_ALARM_CANCELED = 3 };

typedef struct ErgoTaskAlarm {
    ErgoDropFn drop;
    void *alarms; /* the token, or NULL when unarmed */
    void *task;   /* the task cell, or NULL when unarmed */
    int64_t fire;
    uint32_t state;
    uint32_t pad;
    struct ErgoTaskAlarm *next; /* the next armed alarm on task_alarms */
} ErgoTaskAlarm;

/* The armed alarms, in arming order; each entry holds a reference. */
static ErgoTaskAlarm *task_alarms;

__attribute__((weak)) void ergo_fiber_stop(ErgoFiber *f);
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);

/* The task cell's head (ergo_task.c's ErgoTask): its fiber word only. */
typedef struct ErgoTaskHead {
    ErgoDropFn drop;
    const void *t;
    const void *e;
    int64_t tag;
    uint32_t taken;
    uint32_t pad;
    void *fiber;
} ErgoTaskHead;

void ergo_task_alarm_drop_payload(void *h) {
    ErgoTaskAlarm *a = (ErgoTaskAlarm *)h;
    if (a->alarms != NULL) {
        ergo_handle_drop(a->alarms);
    }
    if (a->task != NULL) {
        ergo_handle_drop(a->task);
    }
}

/* StopAfter(t, d) on the Scheduler's token: a d of zero or less arms
   nothing; else the alarm comes due at the token's now plus d (wrapping
   as Go's int64 sum does). */
void *ergo_task_alarm_arm(void *alarms, void *task, int64_t d) {
    ErgoTaskAlarm *a = (ErgoTaskAlarm *)ergo_rc_alloc((uint64_t)sizeof(ErgoTaskAlarm), 0u, ERGO_RC_FLAG_SHARED);
    a->drop = ergo_task_alarm_drop_payload;
    a->alarms = NULL;
    a->task = NULL;
    a->fire = 0;
    a->state = TASK_ALARM_UNARMED;
    a->pad = 0u;
    a->next = NULL;
    if (d > 0) {
        a->alarms = ergo_rc_dup(alarms);
        a->task = ergo_rc_dup(task);
        a->fire = (int64_t)((uint64_t)ergo_alarms_now(alarms) + (uint64_t)d);
        a->state = TASK_ALARM_ARMED;
        ErgoTaskAlarm **at = &task_alarms;
        while (*at != NULL) {
            at = &(*at)->next;
        }
        *at = (ErgoTaskAlarm *)ergo_rc_dup(a);
    }
    return a;
}

static int task_alarm_task_ended(void *task) {
    ErgoFiber *f = (ErgoFiber *)((ErgoTaskHead *)task)->fiber;
    if (f == NULL || atomic_load(&f->state) == ERGO_FIBER_ENDED) {
        return 1;
    }
    return ergo_fiber_self != NULL && ergo_fiber_self() == f;
}

/* task_alarm_unlist takes a off task_alarms and drops the list's
   reference; a is still held by its caller. */
static void task_alarm_unlist(ErgoTaskAlarm *a) {
    for (ErgoTaskAlarm **at = &task_alarms; *at != NULL; at = &(*at)->next) {
        if (*at == a) {
            *at = a->next;
            a->next = NULL;
            ergo_handle_drop(a);
            return;
        }
    }
}

/* task_alarm_fire fires the armed alarm a: it stops its task unless the
   task has ended (or no scheduler runs, where every task ran inline). */
static void task_alarm_fire(ErgoTaskAlarm *a) {
    a->state = TASK_ALARM_FIRED;
    if (!task_alarm_task_ended(a->task) && ergo_fiber_stop != NULL) {
        ergo_fiber_stop((ErgoFiber *)((ErgoTaskHead *)a->task)->fiber);
    }
}

/* The timeline an alarm's token names, or NULL for the host's timers. */
static void *task_alarm_line(ErgoTaskAlarm *a) { return ((ErgoAlarms *)a->alarms)->tl; }

/* ergo_task_alarm_next: whether an armed alarm on timeline tl (NULL: the
   host's timers) remains, and at *at the earliest fire among them on
   the timeline's own clock (Unix nanoseconds; the host's: its now). */
int ergo_task_alarm_next(void *tl, int64_t *at) {
    int found = 0;
    for (ErgoTaskAlarm *a = task_alarms; a != NULL; a = a->next) {
        if (task_alarm_line(a) != tl) {
            continue;
        }
        int64_t t = tl == NULL ? a->fire : (int64_t)((uint64_t)a->fire + (uint64_t)((ErgoTimelineHead *)tl)->start);
        if (!found || t < *at) {
            *at = t;
            found = 1;
        }
    }
    return found;
}

/* ergo_task_alarm_settle(tl, now) fires every armed alarm on timeline tl
   (NULL: the host's timers) due by now (on tl's clock: Unix nanoseconds;
   the host's: its monotonic now), in arming order, and takes it off the
   list. The callers run it after the sleepers of the instant ran to
   their next wait (Advance) or where a task ended. */
int64_t ergo_task_alarm_settle(void *tl, int64_t now) {
    int64_t rel = tl == NULL ? now : (int64_t)((uint64_t)now - (uint64_t)((ErgoTimelineHead *)tl)->start);
    int64_t n = 0;
    ErgoTaskAlarm *a = task_alarms;
    while (a != NULL) {
        ErgoTaskAlarm *next = a->next;
        if (task_alarm_line(a) == tl && (int64_t)((uint64_t)rel - (uint64_t)a->fire) >= 0) {
            task_alarm_fire(a);
            task_alarm_unlist(a);
            n++;
        }
        a = next;
    }
    return n;
}

/* ergo_task_alarm_settle_ended: at a task's end, the host's alarms due by
   now fire (no timer callback runs on this runtime, so a task's end is a
   point that sees the host's time pass). */
void ergo_task_alarm_settle_ended(void) {
    for (ErgoTaskAlarm *a = task_alarms; a != NULL; a = a->next) {
        if (task_alarm_line(a) == NULL) {
            ergo_task_alarm_settle(NULL, ergo_alarms_now(a->alarms));
            return;
        }
    }
}

/* Cancel(): 1 iff the alarm was still armed, which it no longer is; 0
   once it fired, after a Cancel, and for one that armed nothing. An
   alarm that came due and no settle saw fires here (Go's alarm would
   have fired by now). */
int64_t ergo_task_alarm_cancel(void *h) {
    ErgoTaskAlarm *a = (ErgoTaskAlarm *)h;
    if (a->state != TASK_ALARM_ARMED) {
        return 0;
    }
    int64_t since = (int64_t)((uint64_t)ergo_alarms_now(a->alarms) - (uint64_t)a->fire);
    if (since < 0) {
        a->state = TASK_ALARM_CANCELED;
        task_alarm_unlist(a);
        return 1;
    }
    task_alarm_fire(a);
    task_alarm_unlist(a);
    return 0;
}
