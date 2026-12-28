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

   An armed alarm is on the run's list (task_alarms, in arming order,
   under task_alarms_mu: tasks on every worker reach it), which holds a
   reference to it until it fires or Cancel disarms it, so an Alarm the
   program dropped still fires, as Go's timer does. It fires eagerly, at
   the first point that sees its time pass (ergo_task_alarm_settle): a
   timeline's Advance at each instant, after the sleepers of that instant
   ran to their next wait, a VirtualClock's move, and for the host's
   timers its own timer on the scheduler (task_alarm_timer), which wakes
   the run while every task waits, or a task's end if that comes first;
   Cancel reads it too. An alarm due as it is armed (After's d of zero or
   less) has a timer on either clock, as Go's fires at once. The timer
   holds its own reference to the alarm, which its one call releases:
   when it fires, when a settle or a Cancel took the alarm first
   (ergo_timer_disarm), or at the scheduler's end, which stops no task. A
   counted program ends its alarms before that, once its tasks ended
   (ergo_task_alarm_end), so its count of live blocks meets none. On a
   time.Manual that is exactly Go's: when Advance returns, every alarm due
   by then has fired, in arming order within an instant. A fire on a task
   that has ended stops nothing (Go's result); on one that has not, it
   stops the task's fiber (ergo_fiber_stop), whose ExitOf then gives
   Stopped. A task has ended when its cell's fiber word is NULL (it ran
   inline, or a join took it) or names a fiber that ended; the task whose
   end runs the settle has ended too (its block returned before the stop
   reached it: Done). The word is read, and its fiber stopped, under
   ergo_task_fiber.c's task_joins_mu, which the join clears it under
   (ergo_task_stop_unless_ended), so a fire never stops a fiber a join
   freed for another task's spawn. */

#include "ergo_os.h"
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
    ErgoIoOp timer;             /* its timer on the scheduler, if one is armed */
} ErgoTaskAlarm;

/* The armed alarms, in arming order; each entry holds a reference.
   Tasks on every worker arm, settle and cancel at once: task_alarms_mu
   guards the list and each listed alarm's state and next (the form of
   ergo_task_fiber.c's task_joins_mu). It is innermost: no lock is taken
   while it is held (a timeline's Advance holds its own lock when it calls
   ergo_task_alarm_next), and a fire's stop and a drop of the list's
   reference run after it is released. */
static ErgoTaskAlarm *task_alarms;
static ErgoLock task_alarms_mu = ERGO_LOCK_INIT;

/* ergo_task_fiber.c's: stops the task's fiber unless it has ended,
   reading the cell's fiber word under task_joins_mu, which a join clears
   it under; linked when tasks run on fibers. */
__attribute__((weak)) void ergo_task_stop_unless_ended(void *task);
/* sched.c's, linked when tasks run on fibers. */
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);
__attribute__((weak)) uint64_t ergo_now(void);
__attribute__((weak)) void ergo_timer_arm(ErgoIoOp *op, uint64_t t, void (*fire)(ErgoIoOp *op, bool fired));
__attribute__((weak)) bool ergo_timer_disarm(ErgoIoOp *op);
/* ergo_task_fiber.c's: wakes the fiber ergo_task_drain parked. */
__attribute__((weak)) void ergo_task_drain_wake(void);

/* The alarms' timers whose one call has not returned: each holds a
   reference to its alarm. A disarm from another worker is that worker's
   to finish, so a canceled alarm's timer may still count here. */
static _Atomic int64_t task_alarm_timers;

static void task_alarm_timer(ErgoIoOp *op, bool fired);
/* ergo_timeline.c's: a VirtualClock's settle, armed for an alarm and taken
   back once no alarm needs it. */
__attribute__((weak)) void ergo_timeline_alarm_armed(void *tl);
__attribute__((weak)) void ergo_timeline_alarm_left(void *tl);

void ergo_task_alarm_drop_payload(void *h) {
    ErgoTaskAlarm *a = (ErgoTaskAlarm *)h;
    if (a->alarms != NULL) {
        ergo_handle_drop(a->alarms);
    }
    if (a->task != NULL) {
        ergo_handle_drop(a->task);
    }
}

/* StopAfter(t, d) on the Scheduler's token: a d below zero arms nothing
   (StopAfter's zero or less, fromcheck's timeoutAlarmSpan); one of zero is
   due now (After's zero or less); else the alarm comes due at the token's
   now plus d (wrapping as Go's int64 sum does). The timer is armed before
   the alarm is listed: once it is, another worker's settle may disarm it. */
void *ergo_task_alarm_arm(void *alarms, void *task, int64_t d) {
    ErgoTaskAlarm *a = (ErgoTaskAlarm *)ergo_rc_alloc((uint64_t)sizeof(ErgoTaskAlarm), 0u, ERGO_RC_FLAG_SHARED);
    a->drop = ergo_task_alarm_drop_payload;
    a->alarms = NULL;
    a->task = NULL;
    a->fire = 0;
    a->state = TASK_ALARM_UNARMED;
    a->pad = 0u;
    a->next = NULL;
    a->timer = (ErgoIoOp){0};
    if (d >= 0) {
        a->alarms = ergo_rc_dup(alarms);
        a->task = ergo_rc_dup(task);
        a->fire = (int64_t)((uint64_t)ergo_alarms_now(alarms) + (uint64_t)d);
        a->state = TASK_ALARM_ARMED;
        if ((((ErgoAlarms *)alarms)->tl == NULL || d == 0) && ergo_timer_arm != NULL && ergo_fiber_self != NULL && ergo_fiber_self() != NULL) {
            (void)ergo_rc_dup(a);
            atomic_fetch_add(&task_alarm_timers, 1);
            ergo_timer_arm(&a->timer, ergo_now() + (uint64_t)d, task_alarm_timer);
        }
        ErgoTaskAlarm *listed = (ErgoTaskAlarm *)ergo_rc_dup(a);
        ergo_lock(&task_alarms_mu);
        ErgoTaskAlarm **at = &task_alarms;
        while (*at != NULL) {
            at = &(*at)->next;
        }
        *at = listed;
        ergo_unlock(&task_alarms_mu);
        void *tl = ((ErgoAlarms *)alarms)->tl;
        if (tl != NULL && d > 0 && ergo_timeline_alarm_armed != NULL && ergo_fiber_self != NULL && ergo_fiber_self() != NULL) {
            ergo_timeline_alarm_armed(tl);
        }
    }
    return a;
}

/* task_alarm_unlist_locked takes a off task_alarms (task_alarms_mu
   held); the list's reference passes to the caller, which drops it once
   the lock is released. */
static void task_alarm_unlist_locked(ErgoTaskAlarm *a) {
    for (ErgoTaskAlarm **at = &task_alarms; *at != NULL; at = &(*at)->next) {
        if (*at == a) {
            *at = a->next;
            a->next = NULL;
            return;
        }
    }
}

/* task_alarm_fire acts on an alarm that fired (its state set under the
   lock): it stops its task unless the task has ended (or no scheduler
   runs, where every task ran inline). */
static void task_alarm_fire(ErgoTaskAlarm *a) {
    if (ergo_task_stop_unless_ended != NULL) {
        ergo_task_stop_unless_ended(a->task);
    }
}

/* task_alarm_disarm takes a's timer back, if one is armed, once a settle
   or a Cancel took a off the list; no lock held (its call drops the
   timer's reference); a VirtualClock's settle that only a needed goes back
   with it. */
static void task_alarm_disarm(ErgoTaskAlarm *a) {
    if (ergo_timer_disarm != NULL) {
        (void)ergo_timer_disarm(&a->timer);
    }
    void *tl = ((ErgoAlarms *)a->alarms)->tl;
    if (tl != NULL && ergo_timeline_alarm_left != NULL) {
        ergo_timeline_alarm_left(tl);
    }
}

/* The timeline an alarm's token names, or NULL for the host's timers. */
static void *task_alarm_line(ErgoTaskAlarm *a) { return ((ErgoAlarms *)a->alarms)->tl; }

/* ergo_task_alarm_next: whether an armed alarm on timeline tl (NULL: the
   host's timers) remains, and at *at the earliest fire among them on
   the timeline's own clock (Unix nanoseconds; the host's: its now). */
int ergo_task_alarm_next(void *tl, int64_t *at) {
    int found = 0;
    ergo_lock(&task_alarms_mu);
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
    ergo_unlock(&task_alarms_mu);
    return found;
}

/* ergo_task_alarm_settle(tl, now) fires every armed alarm on timeline tl
   (NULL: the host's timers) due by now (on tl's clock: Unix nanoseconds;
   the host's: its monotonic now), in arming order, and takes it off the
   list. The callers run it after the sleepers of the instant ran to
   their next wait (Advance) or where a task ended. Under the lock the
   due alarms are marked fired and moved, in order, to a chain of this
   call's own; their stops and the list's references follow the
   release. */
int64_t ergo_task_alarm_settle(void *tl, int64_t now) {
    int64_t rel = tl == NULL ? now : (int64_t)((uint64_t)now - (uint64_t)((ErgoTimelineHead *)tl)->start);
    int64_t n = 0;
    ErgoTaskAlarm *due = NULL;
    ErgoTaskAlarm **tail = &due;
    ergo_lock(&task_alarms_mu);
    ErgoTaskAlarm *a = task_alarms;
    while (a != NULL) {
        ErgoTaskAlarm *next = a->next;
        if (task_alarm_line(a) == tl && (int64_t)((uint64_t)rel - (uint64_t)a->fire) >= 0) {
            a->state = TASK_ALARM_FIRED;
            task_alarm_unlist_locked(a);
            *tail = a;
            tail = &a->next;
            n++;
        }
        a = next;
    }
    ergo_unlock(&task_alarms_mu);
    while (due != NULL) {
        ErgoTaskAlarm *next = due->next;
        due->next = NULL;
        task_alarm_disarm(due);
        task_alarm_fire(due);
        ergo_handle_drop(due);
        due = next;
    }
    return n;
}

/* task_alarm_timer is the one call of an alarm's timer, on the thread of
   the worker that armed it, outside any fiber. Fired: on the host's
   timers every alarm due by now fires, in arming order (this one's time
   has passed, whatever the host mono reads); an alarm due as it was armed
   on a timeline fires alone, since the timeline's own settle orders the
   others. Else a settle or a Cancel took the alarm, or the scheduler
   ended: an alarm still armed then is taken off the list and stops no
   task. */
static void task_alarm_timer(ErgoIoOp *op, bool fired) {
    ErgoTaskAlarm *a = (ErgoTaskAlarm *)(void *)((uint8_t *)op - __builtin_offsetof(ErgoTaskAlarm, timer));
    if (fired && task_alarm_line(a) == NULL) {
        int64_t now = ergo_time_host_mono();
        ergo_task_alarm_settle(NULL, (int64_t)((uint64_t)now - (uint64_t)a->fire) < 0 ? a->fire : now);
    } else {
        ergo_lock(&task_alarms_mu);
        int armed = a->state == TASK_ALARM_ARMED;
        if (armed) {
            a->state = fired ? TASK_ALARM_FIRED : TASK_ALARM_CANCELED;
            task_alarm_unlist_locked(a);
        }
        ergo_unlock(&task_alarms_mu);
        if (armed) {
            if (fired) {
                task_alarm_fire(a);
            }
            ergo_handle_drop(a);
        }
    }
    ergo_handle_drop(a);
    if (atomic_fetch_sub(&task_alarm_timers, 1) == 1 && ergo_task_drain_wake != NULL) {
        ergo_task_drain_wake();
    }
}

/* ergo_task_alarm_end: at the program's end, once every task has ended
   (ergo_task_drain), the alarms still armed are canceled in one step, and
   the list's references and the timers' go with them; a timer that fires
   first finds its alarm canceled or its task ended and stops nothing. It
   gives the count of the timers' calls still to come, which only falls
   from here: no task is left to arm another. */
_Atomic int64_t *ergo_task_alarm_end(void) {
    ergo_lock(&task_alarms_mu);
    ErgoTaskAlarm *ended = task_alarms;
    task_alarms = NULL;
    for (ErgoTaskAlarm *a = ended; a != NULL; a = a->next) {
        a->state = TASK_ALARM_CANCELED;
    }
    ergo_unlock(&task_alarms_mu);
    while (ended != NULL) {
        ErgoTaskAlarm *next = ended->next;
        ended->next = NULL;
        task_alarm_disarm(ended);
        ergo_handle_drop(ended);
        ended = next;
    }
    return &task_alarm_timers;
}

/* ergo_task_alarm_settle_ended: at a task's end, the host's alarms due by
   now fire: a worker busy with tasks that end sees the host's time pass
   there before its next look at its timers. */
void ergo_task_alarm_settle_ended(void) {
    int host = 0;
    ergo_lock(&task_alarms_mu);
    for (ErgoTaskAlarm *a = task_alarms; a != NULL; a = a->next) {
        if (task_alarm_line(a) == NULL) {
            host = 1;
            break;
        }
    }
    ergo_unlock(&task_alarms_mu);
    if (host) {
        ergo_task_alarm_settle(NULL, ergo_time_host_mono());
    }
}

/* Cancel(): 1 iff the alarm was still armed, which it no longer is; 0
   once it fired, after a Cancel, and for one that armed nothing. An
   alarm that came due and no settle saw fires here (Go's alarm would
   have fired by now). */
int64_t ergo_task_alarm_cancel(void *h) {
    ErgoTaskAlarm *a = (ErgoTaskAlarm *)h;
    if (a->alarms == NULL) {
        return 0;
    }
    int64_t since = (int64_t)((uint64_t)ergo_alarms_now(a->alarms) - (uint64_t)a->fire);
    ergo_lock(&task_alarms_mu);
    if (a->state != TASK_ALARM_ARMED) {
        ergo_unlock(&task_alarms_mu);
        return 0;
    }
    a->state = since < 0 ? TASK_ALARM_CANCELED : TASK_ALARM_FIRED;
    task_alarm_unlist_locked(a);
    ergo_unlock(&task_alarms_mu);
    task_alarm_disarm(a);
    if (since >= 0) {
        task_alarm_fire(a);
    }
    ergo_handle_drop(a);
    return since < 0 ? 1 : 0;
}
