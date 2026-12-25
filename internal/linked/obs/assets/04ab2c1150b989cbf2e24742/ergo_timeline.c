/* ergo_timeline.c: time.Manual's Timeline (std/time clock.ergo,
   runtime/v1/time.go): a virtual time that moves only by Advance, shared by
   every copy of the Manual, and a testing.VirtualClock's timeline, whose
   time moves on its own when the scheduler settles. A Timeline is a handle
   (mir KHandle, the t row kind timeline): the address of a counted shared
   cell whose payload starts with its drop routine (ergo_handle_drop), then
   the start and the time now, both Unix nanoseconds.

   Wait parks the running fiber on a min-heap of waiters ordered by wake_at
   (ties in the order they began to wait), with the node on the waiter's
   own stack. Advance moves the time one deadline at a time. Before each
   move, and once after the last, it settles: it parks on the scheduler's
   idle timer until no other fiber of the run is ready, running or in an
   operation's wait, so a ready task reaches its wait before the time
   moves. A stopped waiter unlinks its node under the lock
   before leaving, and a Q_TAKEN-like already-due waiter keeps its wake.
   On the single-task runtime (no fiber) a Manual's Wait that would park is
   the would-park defect and a VirtualClock's Wait moves the time by d.
   A VirtualClock's parked waiters settle through the scheduler's idle
   timer (ergo_timer_arm_idle): it fires once no fiber of the run is
   ready, running or in an operation's wait, advances the clock to the
   earliest deadline and wakes every waiter due there. While an Advance
   settles it moves nothing and arms itself again: the Advance's caller
   can still go on. */

#include "ergo_rt.h"
#include "ergo_os.h"

typedef struct ErgoFiber ErgoFiber;
typedef struct ErgoIoOp ErgoIoOp;
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);
__attribute__((weak)) void ergo_park(void);
__attribute__((weak)) void ergo_wake(ErgoFiber *f);
__attribute__((weak)) void ergo_yield(void);
__attribute__((weak)) bool ergo_fiber_stopping(void);
__attribute__((weak)) void ergo_unwind_stop(void);

/* A wait its fiber's stop ended, its waiter out of the heap and no lock
   held: the fiber unwinds here. It returns only with no boundary open. */
__attribute__((noinline, cold)) static void timeline_stopped(void) {
    if (ergo_unwind_stop != NULL) {
        ergo_unwind_stop();
    }
}
__attribute__((weak)) void ergo_timer_arm_idle(ErgoIoOp *op, void (*fire)(ErgoIoOp *op, bool fired));
__attribute__((weak)) bool ergo_timer_disarm_idle(ErgoIoOp *op);
/* ergo_tokens.c's, linked when the program arms a StopAfter alarm. */
__attribute__((weak)) int64_t ergo_task_alarm_settle(void *tl, int64_t now);
__attribute__((weak)) int ergo_task_alarm_next(void *tl, int64_t *at);
/* ergo_task_fiber.c's start-tree walk, linked when the program spawns a
   task; weak so a program with no task still links. */
__attribute__((weak)) int ergo_task_fiber_under(void *task, ErgoFiber *f);

enum { TIMELINE_WAITING = 0, TIMELINE_DUE = 1, TIMELINE_STOPPED = 2 };

/* One parked Wait, on its own fiber's stack; index is its slot in the
   timeline's min-heap, or (uint32_t)-1 once it is not in it. sleep is 1
   for a Wait (a task's sleep, which Asleep sees) and 0 for a PopBefore's
   deadline waiter (whose timer holds no task). */
typedef struct TimelineWaiter {
    ErgoFiber *fiber;
    int64_t wake_at;
    uint64_t seq;
    uint32_t state;
    uint32_t index;
    uint32_t sleep;
} TimelineWaiter;

typedef struct TimelineTimer TimelineTimer;

typedef struct ErgoTimeline {
    ErgoDropFn drop;
    int64_t start;
    int64_t now;
    uint32_t virtual; /* a testing.VirtualClock's */
    uint32_t pad;
    ErgoLock lock;
    TimelineWaiter **waiters;
    uint32_t nwaiters;
    uint32_t waiters_cap;
    uint64_t next_seq;
    TimelineTimer *settle;
} ErgoTimeline;

/* The settle: the scheduler's idle timer, opaque to this file; the first
   bytes hold the ErgoIoOp the scheduler fills. It owns a reference to the
   timeline until it fires, the scheduler drops it at shutdown, or the
   last waiter's stop takes it back (ergo_timer_disarm_idle). */
struct TimelineTimer {
    _Alignas(16) uint8_t op[256];
    ErgoTimeline *tl;
};

void ergo_timeline_drop_payload(void *h) {
    ErgoTimeline *l = (ErgoTimeline *)h;
    if (l->waiters != NULL) {
        ergo_free(l->waiters);
    }
    ergo_lock_destroy(&l->lock);
}

/* NewTimeline(sec, nsec): a timeline reading time.Unix(sec, nsec), with
   Go's UnixNano of it for the start (wrapping as Go's int64 product does). */
static void *timeline_new(int64_t sec, int64_t nsec, uint32_t virtual) {
    ErgoTimeline *l = (ErgoTimeline *)ergo_rc_alloc((uint64_t)sizeof(ErgoTimeline), 0u, ERGO_RC_FLAG_SHARED);
    l->drop = ergo_timeline_drop_payload;
    l->start = (int64_t)((uint64_t)sec * 1000000000u + (uint64_t)nsec);
    l->now = l->start;
    l->virtual = virtual;
    l->pad = 0u;
    ergo_lock_init(&l->lock);
    l->waiters = NULL;
    l->nwaiters = 0u;
    l->waiters_cap = 0u;
    l->next_seq = 0u;
    l->settle = NULL;
    return l;
}

void *ergo_timeline_new(int64_t sec, int64_t nsec) { return timeline_new(sec, nsec, 0u); }

/* NewVirtualTimeline(sec, nsec): a testing.VirtualClock's timeline. */
void *ergo_vtimeline_new(int64_t sec, int64_t nsec) { return timeline_new(sec, nsec, 1u); }

/* Read writes the Reading {Sec, Nsec, Mono} at out, three int64s: the
   time now split by floor division, and the virtual time since the start. */
void ergo_timeline_read(int64_t *out, void *h) {
    ErgoTimeline *l = (ErgoTimeline *)h;
    int64_t ns = l->now;
    int64_t sec = ns / 1000000000;
    int64_t nsec = ns % 1000000000;
    if (nsec < 0) {
        sec = sec - 1;
        nsec = nsec + 1000000000;
    }
    out[0] = sec;
    out[1] = nsec;
    out[2] = (int64_t)((uint64_t)ns - (uint64_t)l->start);
}

static _Noreturn void timeline_defect(const char *text, int64_t n) {
    ergo_exit_defect((const uint8_t *)text, n);
}

#define TIMELINE_DEFECT(lit) timeline_defect((lit), (int64_t)(sizeof(lit) - 1u))

static bool timeline_less(const TimelineWaiter *a, const TimelineWaiter *b) {
    return a->wake_at < b->wake_at || (a->wake_at == b->wake_at && a->seq < b->seq);
}

static void timeline_swap(ErgoTimeline *l, uint32_t a, uint32_t b) {
    TimelineWaiter *w = l->waiters[a];
    l->waiters[a] = l->waiters[b];
    l->waiters[b] = w;
    l->waiters[a]->index = a;
    l->waiters[b]->index = b;
}

static void timeline_up(ErgoTimeline *l, uint32_t i) {
    while (i > 0u) {
        uint32_t p = (i - 1u) / 2u;
        if (!timeline_less(l->waiters[i], l->waiters[p])) {
            break;
        }
        timeline_swap(l, i, p);
        i = p;
    }
}

static void timeline_down(ErgoTimeline *l, uint32_t i) {
    for (;;) {
        uint32_t left = 2u * i + 1u, right = left + 1u, best = i;
        if (left < l->nwaiters && timeline_less(l->waiters[left], l->waiters[best])) {
            best = left;
        }
        if (right < l->nwaiters && timeline_less(l->waiters[right], l->waiters[best])) {
            best = right;
        }
        if (best == i) {
            break;
        }
        timeline_swap(l, i, best);
        i = best;
    }
}

static void timeline_heap_push(ErgoTimeline *l, TimelineWaiter *w) {
    if (l->nwaiters == l->waiters_cap) {
        uint32_t cap = l->waiters_cap == 0u ? 8u : l->waiters_cap * 2u;
        TimelineWaiter **nw = (TimelineWaiter **)ergo_alloc((size_t)cap * sizeof(TimelineWaiter *));
        for (uint32_t i = 0; i < l->nwaiters; i++) {
            nw[i] = l->waiters[i];
        }
        if (l->waiters != NULL) {
            ergo_free(l->waiters);
        }
        l->waiters = nw;
        l->waiters_cap = cap;
    }
    w->index = l->nwaiters;
    l->waiters[l->nwaiters++] = w;
    timeline_up(l, w->index);
}

static TimelineWaiter *timeline_heap_pop(ErgoTimeline *l) {
    TimelineWaiter *top = l->waiters[0];
    l->nwaiters--;
    if (l->nwaiters > 0u) {
        l->waiters[0] = l->waiters[l->nwaiters];
        l->waiters[0]->index = 0u;
        timeline_down(l, 0u);
    }
    top->index = (uint32_t)-1;
    return top;
}

static void timeline_heap_remove(ErgoTimeline *l, TimelineWaiter *w) {
    uint64_t i = w->index;
    if (i >= l->nwaiters || l->waiters[i] != w) {
        w->index = (uint32_t)-1;
        return;
    }
    l->nwaiters--;
    if ((uint32_t)i != l->nwaiters) {
        l->waiters[i] = l->waiters[l->nwaiters];
        l->waiters[i]->index = (uint32_t)i;
        timeline_up(l, (uint32_t)i);
        timeline_down(l, (uint32_t)i);
    }
    w->index = (uint32_t)-1;
}

/* The Advances that settle now, on any timeline of the run. */
static _Atomic uint32_t timeline_advances;

/* Whether an armed StopAfter alarm on l remains, and at *at its time. */
static bool timeline_alarm_next(ErgoTimeline *l, int64_t *at) {
    return ergo_task_alarm_next != NULL && ergo_task_alarm_next(l, at) != 0;
}

/* Whether the settle has a time to move to: a waiter's or an alarm's (l's
   lock held). */
static bool timeline_settle_needed(ErgoTimeline *l) {
    int64_t at = 0;
    return l->nwaiters > 0u || timeline_alarm_next(l, &at);
}

/* Whether l's settle came back from the scheduler, which it does when no
   waiter and no alarm needs it: the caller then clears l->settle and frees
   it (l's lock held). */
static bool timeline_settle_taken(ErgoTimeline *l) {
    return l->settle != NULL && !timeline_settle_needed(l) && ergo_timer_disarm_idle != NULL && ergo_timer_disarm_idle((ErgoIoOp *)(void *)l->settle->op);
}

/* One settle, every fiber of the run waiting: the alarms due now fire,
   after the sleepers of this instant ran to their next wait. When none is
   due the time moves to the earliest deadline, a waiter's or an alarm's
   (rt.Virtual's move): the waiters due there wake; with none, the alarms
   of that instant fire at once, since no fiber runs before them. */
static void timeline_settle_step(ErgoTimeline *l) {
    if (ergo_task_alarm_settle != NULL && ergo_task_alarm_settle(l, l->now) > 0) {
        return;
    }
    ergo_lock(&l->lock);
    bool sleeper = l->nwaiters > 0u;
    int64_t at = sleeper ? l->waiters[0]->wake_at : 0;
    int64_t alarm_at = 0;
    bool alarm = timeline_alarm_next(l, &alarm_at) && (!sleeper || alarm_at < at);
    if (alarm) {
        at = alarm_at;
    }
    if ((sleeper || alarm) && at > l->now) {
        l->now = at;
    }
    while (!alarm && l->nwaiters > 0u && l->waiters[0]->wake_at <= l->now) {
        TimelineWaiter *w = timeline_heap_pop(l);
        w->state = TIMELINE_DUE;
        ergo_wake(w->fiber);
    }
    ergo_unlock(&l->lock);
    if (alarm) {
        ergo_task_alarm_settle(l, at);
    }
}

static void timeline_settle_fire(ErgoIoOp *op, bool fired) {
    TimelineTimer *ts = (TimelineTimer *)(void *)op;
    ErgoTimeline *l = ts->tl;
    if (fired && atomic_load_explicit(&timeline_advances, memory_order_seq_cst) != 0u) {
        ergo_timer_arm_idle(op, timeline_settle_fire);
        return;
    }
    if (fired) {
        timeline_settle_step(l);
    }
    ergo_lock(&l->lock);
    bool again = fired && timeline_settle_needed(l);
    if (!again && l->settle == ts) {
        l->settle = NULL;
    }
    ergo_unlock(&l->lock);
    if (again) {
        ergo_timer_arm_idle(op, timeline_settle_fire);
        return;
    }
    ergo_handle_drop(l);
    ergo_free(ts);
}

static void timeline_arm_settle(ErgoTimeline *l) {
    if (ergo_timer_arm_idle == NULL) {
        return;
    }
    ergo_lock(&l->lock);
    TimelineTimer *ts = NULL;
    if (l->settle == NULL) {
        ts = (TimelineTimer *)ergo_alloc(sizeof(TimelineTimer));
        for (uint64_t i = 0; i < (uint64_t)sizeof(ts->op); i++) {
            ts->op[i] = 0u;
        }
        ts->tl = (ErgoTimeline *)ergo_rc_dup(l);
        l->settle = ts;
    }
    ergo_unlock(&l->lock);
    if (ts != NULL) {
        ergo_timer_arm_idle((ErgoIoOp *)(void *)ts->op, timeline_settle_fire);
    }
}

/* An alarm was armed on the timeline h, listed already, by a fiber: a
   VirtualClock's time moves to it, also when nothing sleeps there. */
void ergo_timeline_alarm_armed(void *h) {
    ErgoTimeline *l = (ErgoTimeline *)h;
    if (l->virtual != 0u) {
        timeline_arm_settle(l);
    }
}

/* An alarm on the timeline h was fired or canceled and is listed no more:
   the settle it alone needed is taken back with its reference. */
void ergo_timeline_alarm_left(void *h) {
    ErgoTimeline *l = (ErgoTimeline *)h;
    TimelineTimer *gone = NULL;
    ergo_lock(&l->lock);
    if (timeline_settle_taken(l)) {
        gone = l->settle;
        l->settle = NULL;
    }
    ergo_unlock(&l->lock);
    if (gone != NULL) {
        ergo_handle_drop(gone->tl);
        ergo_free(gone);
    }
}

/* Wait(d): a d of zero or less returns at once. On a fiber it parks on the
   timeline's min-heap until its deadline is reached by Advance (a
   VirtualClock's scheduler settle) or a stop wakes it; a stopped waiter
   unlinks its node under the lock and unwinds here (ergo_unwind_stop), as
   Go's Sleep raises its interruption: the caller runs no further code. It
   returns only to a fiber with no boundary open. Off a fiber a VirtualClock moves its time by d
   (the single-task runtime's one legal schedule) and a Manual's wait is
   the would-park defect. */
void ergo_timeline_wait(void *h, int64_t d) {
    ErgoTimeline *l = (ErgoTimeline *)h;
    if (d <= 0) {
        return;
    }
    ErgoFiber *f = ergo_fiber_self != NULL ? ergo_fiber_self() : NULL;
    if (f == NULL) {
        if (l->virtual != 0u) {
            l->now = (int64_t)((uint64_t)l->now + (uint64_t)d);
            if (ergo_task_alarm_settle != NULL) {
                ergo_task_alarm_settle(l, l->now);
            }
            return;
        }
        TIMELINE_DEFECT("fatal error: all goroutines are asleep - deadlock! (nb2 interp: Wait on a time.Manual would park; interim limit until tasks)\n");
    }
    ergo_lock(&l->lock);
    if (ergo_fiber_stopping != NULL && ergo_fiber_stopping()) {
        ergo_unlock(&l->lock);
        timeline_stopped();
        return;
    }
    TimelineWaiter w;
    w.fiber = f;
    w.wake_at = (int64_t)((uint64_t)l->now + (uint64_t)d);
    w.seq = l->next_seq++;
    w.state = TIMELINE_WAITING;
    w.index = (uint32_t)-1;
    w.sleep = 1u;
    timeline_heap_push(l, &w);
    ergo_unlock(&l->lock);
    if (l->virtual != 0u) {
        timeline_arm_settle(l);
    }
    for (;;) {
        ergo_lock(&l->lock);
        if (w.state != TIMELINE_WAITING) {
            ergo_unlock(&l->lock);
            return;
        }
        if (ergo_fiber_stopping != NULL && ergo_fiber_stopping()) {
            timeline_heap_remove(l, &w);
            w.state = TIMELINE_STOPPED;
            /* The last waiter gone, the settle has nothing to move: taken
               back, it holds the timeline no longer. */
            TimelineTimer *gone = NULL;
            if (timeline_settle_taken(l)) {
                gone = l->settle;
                l->settle = NULL;
            }
            ergo_unlock(&l->lock);
            if (gone != NULL) {
                ergo_handle_drop(gone->tl);
                ergo_free(gone);
            }
            timeline_stopped();
            return;
        }
        ergo_unlock(&l->lock);
        ergo_park();
    }
}

/* One settle of an Advance, on its caller's stack while it is parked. op
   is the scheduler's idle timer; done is guarded by the timeline's lock. */
typedef struct TimelineAdvance {
    _Alignas(16) uint8_t op[256];
    ErgoTimeline *tl;
    ErgoFiber *fiber;
    uint32_t done;
} TimelineAdvance;

static void timeline_advance_fire(ErgoIoOp *op, bool fired) {
    (void)fired;
    TimelineAdvance *a = (TimelineAdvance *)(void *)op;
    ErgoTimeline *l = a->tl;
    ergo_lock(&l->lock);
    a->done = 1u;
    ergo_wake(a->fiber);
    ergo_unlock(&l->lock);
    ergo_handle_drop(l);
}

/* Parks the running fiber until every other fiber of the run waits: none
   is ready, running or in an operation's wait. A task made ready meanwhile
   holds it off until that task waits again. True when a stop of the
   caller ended it, with the timer on this frame out of the scheduler. Off
   a fiber no other task runs, so there is nothing to wait for. */
static bool timeline_advance_settle(ErgoTimeline *l) {
    ErgoFiber *f = ergo_fiber_self != NULL ? ergo_fiber_self() : NULL;
    if (f == NULL || ergo_timer_arm_idle == NULL) {
        return false;
    }
    TimelineAdvance a;
    for (uint64_t i = 0; i < (uint64_t)sizeof(a.op); i++) {
        a.op[i] = 0u;
    }
    a.tl = (ErgoTimeline *)ergo_rc_dup(l);
    a.fiber = f;
    a.done = 0u;
    bool stopped = false;
    atomic_fetch_add_explicit(&timeline_advances, 1u, memory_order_seq_cst);
    ergo_timer_arm_idle((ErgoIoOp *)(void *)a.op, timeline_advance_fire);
    for (;;) {
        ergo_lock(&l->lock);
        bool done = a.done != 0u;
        ergo_unlock(&l->lock);
        if (done) {
            break;
        }
        if (ergo_fiber_stopping() && ergo_timer_disarm_idle((ErgoIoOp *)(void *)a.op)) {
            ergo_handle_drop(l);
            stopped = true;
            break;
        }
        ergo_park();
    }
    atomic_fetch_sub_explicit(&timeline_advances, 1u, memory_order_seq_cst);
    return stopped;
}

/* Advance(d) moves the time by d (wrapping as Go's int64 sum does), one
   instant a turn, as rt.Virtual.AdvanceSettled. Each turn settles first,
   so a task that is ready and has not reached its wait yet reaches it at
   the time before the move. Then the time moves to the earliest instant
   due by the sum, and every waiter due there wakes, in deadline order; an
   instant with no waiter due fires its task alarms, in arming order, so
   an AfterSettled alarm acts after every other event of its instant. With
   nothing due the time is the sum. The caller parks once a turn: the
   instants due, plus one. A stop of the caller unwinds it here, the
   instants not reached still armed. A negative d is the Go route's
   panic. */
void ergo_timeline_advance(void *h, int64_t d) {
    if (d < 0) {
        TIMELINE_DEFECT("panic: time.Manual: Advance by a negative duration\n");
    }
    ErgoTimeline *l = (ErgoTimeline *)h;
    int64_t target = (int64_t)((uint64_t)l->now + (uint64_t)d);
    for (;;) {
        if (timeline_advance_settle(l)) {
            timeline_stopped();
            return;
        }
        ergo_lock(&l->lock);
        bool have = l->nwaiters > 0u && l->waiters[0]->wake_at <= target;
        int64_t at = have ? l->waiters[0]->wake_at : target;
        int64_t alarm_at = 0;
        if (ergo_task_alarm_next != NULL && ergo_task_alarm_next(l, &alarm_at) && alarm_at <= target && (!have || alarm_at < at)) {
            at = alarm_at;
            have = true;
        }
        if (!have) {
            l->now = target;
            ergo_unlock(&l->lock);
            return;
        }
        if (at > l->now) {
            l->now = at;
        }
        bool woke = false;
        while (l->nwaiters > 0u && l->waiters[0]->wake_at <= l->now) {
            TimelineWaiter *w = timeline_heap_pop(l);
            w->state = TIMELINE_DUE;
            ergo_wake(w->fiber);
            woke = true;
        }
        ergo_unlock(&l->lock);
        if (!woke) {
            ergo_task_alarm_settle(l, l->now);
        }
    }
}

/* Sleepers counts the parked Wait deadlines on the timeline. */
int64_t ergo_timeline_sleepers(void *h) {
    ErgoTimeline *l = (ErgoTimeline *)h;
    ergo_lock(&l->lock);
    int64_t n = (int64_t)l->nwaiters;
    ergo_unlock(&l->lock);
    return n;
}

/* Asleep(task): whether the task cell's task, or a task started below it,
   sleeps on the timeline (runtime/v1/time.go TimeAsleep,
   rt.Virtual.Asleep). Only a Wait's waiter (sleep 1) is a task's sleep: a
   PopBefore's deadline waiter holds no task. A fiber in the start tree
   is below the task when its node or an ancestor's names the task cell's
   fiber (ergo_task_fiber_under, which takes task_joins_mu inside this
   timeline's lock). A task that ended has left the start tree (its
   children went up to its starter), so it is asleep on nothing. */
int64_t ergo_timeline_asleep(void *h, void *task) {
    ErgoTimeline *l = (ErgoTimeline *)h;
    if (task == NULL || ergo_task_fiber_under == NULL) {
        return 0;
    }
    int64_t asleep = 0;
    ergo_lock(&l->lock);
    for (uint32_t i = 0; i < l->nwaiters; i++) {
        TimelineWaiter *w = l->waiters[i];
        if (w->sleep != 0u && ergo_task_fiber_under(task, w->fiber) != 0) {
            asleep = 1;
            break;
        }
    }
    ergo_unlock(&l->lock);
    return asleep;
}

/* ---- std/timeout's Deadline (runtime/v1.Deadline): one re-armable
   deadline on an AlarmClock token. A cell (mir KHandle, the t row kind
   deadline): the token it reads its time from, the fire reading Arm set
   on that token's origin, and whether it is armed. Arm reads the token
   now and adds d (wrapping as Go's int64 sum does); a fire PopBefore
   has not taken keeps it armed, as Go's Armed reports. The cell owns
   its token reference. No alarm is armed on the token: only a PopBefore
   parked on a timeline's deadline puts a waiter in the timeline's heap,
   and Sleepers counts it while it is parked (Go counts an armed
   Deadline). */

typedef struct ErgoDeadline {
    ErgoDropFn drop;
    void *alarms;
    int64_t fire;
    uint32_t armed;
    uint32_t pad;
} ErgoDeadline;

void ergo_deadline_drop_payload(void *h) {
    ErgoDeadline *dl = (ErgoDeadline *)h;
    if (dl->alarms != NULL) {
        ergo_handle_drop(dl->alarms);
    }
}

int64_t ergo_alarms_now(void *h);

/* NewDeadline's cell over the Scheduler's AlarmClock token. */
void *ergo_deadline_new(void *alarms) {
    ErgoDeadline *dl = (ErgoDeadline *)ergo_rc_alloc((uint64_t)sizeof(ErgoDeadline), 0u, ERGO_RC_FLAG_SHARED);
    dl->drop = ergo_deadline_drop_payload;
    dl->alarms = alarms == NULL ? NULL : ergo_rc_dup(alarms);
    dl->fire = 0;
    dl->armed = 0u;
    return dl;
}

/* Arm(d): fire at the token's now plus d, replacing an earlier arm. */
void ergo_deadline_arm(void *h, int64_t d) {
    ErgoDeadline *dl = (ErgoDeadline *)h;
    dl->fire = (int64_t)((uint64_t)ergo_alarms_now(dl->alarms) + (uint64_t)d);
    dl->armed = 1u;
}

/* Armed(): Arm armed it and neither a taken fire nor Stop disarmed it. */
int64_t ergo_deadline_armed(void *h) { return ((ErgoDeadline *)h)->armed != 0u ? 1 : 0; }

/* Stop(): disarm it. */
void ergo_deadline_stop(void *h) { ((ErgoDeadline *)h)->armed = 0u; }

/* TakeFired (PopBefore's): 1 when armed and the fire's reading has
   come, taking the fire (disarming), else 0. */
int64_t ergo_deadline_take_fired(void *h) {
    ErgoDeadline *dl = (ErgoDeadline *)h;
    if (dl->armed != 0u && ergo_alarms_now(dl->alarms) >= dl->fire) {
        dl->armed = 0u;
        return 1;
    }
    return 0;
}

/* The AlarmClock token's head (ergo_tokens.c): drop, its timeline or NULL. */
typedef struct TimelineAlarmsHead {
    ErgoDropFn drop;
    void *tl;
} TimelineAlarmsHead;

/* A parked PopBefore's waiter in the timeline heap, read by the queue's
   watched wait (ergo_queue_pop_or) with the queue's lock held. */
typedef struct TimelinePopWatch {
    ErgoTimeline *l;
    TimelineWaiter *w;
} TimelinePopWatch;

/* 1 once Advance (or a VirtualClock's settle) took the waiter: its fire. */
static int64_t timeline_pop_fired(void *ctx) {
    TimelinePopWatch *pw = (TimelinePopWatch *)ctx;
    ergo_lock(&pw->l->lock);
    int64_t fired = pw->w->state != TIMELINE_WAITING ? 1 : 0;
    ergo_unlock(&pw->l->lock);
    return fired;
}

/* PopBefore(q, dl) (timeout's ergo_deadline_pop), in Go's order
   (runtime/v1 popBefore): a value there, then Closed, then a fire already
   due (taking it), else it waits for the first of a Push, an End, the fire
   and a stop. Armed on a timeline and on a fiber, the wait is a taker on
   the queue (ergo_queue_pop_or) and a waiter in the timeline's heap at the
   fire, which Advance (a VirtualClock's settle) takes and wakes like a
   Wait's; whichever side wins, the waiter leaves the heap under the
   timeline's lock before the frame returns. A stopped taker takes nothing and unwinds here. Unarmed, over
   the host's timers or off a fiber, the wait is Pop's. */
void ergo_deadline_pop(void *out, void *h, void *q, uint64_t t_off) {
    ergo_queue_poll(out, q, t_off);
    if (*(int64_t *)out == 0 || ergo_qended(q) != 0) {
        return;
    }
    if (ergo_deadline_take_fired(h) != 0) {
        *(int64_t *)out = 2;
        return;
    }
    ErgoDeadline *dl = (ErgoDeadline *)h;
    ErgoTimeline *l = dl->alarms == NULL ? NULL : (ErgoTimeline *)((TimelineAlarmsHead *)dl->alarms)->tl;
    ErgoFiber *f = ergo_fiber_self != NULL ? ergo_fiber_self() : NULL;
    if (dl->armed == 0u || l == NULL || f == NULL) {
        ergo_queue_pop(out, q, t_off);
        return;
    }
    TimelineWaiter pw;
    pw.fiber = f;
    pw.index = (uint32_t)-1;
    pw.sleep = 0u;
    ergo_lock(&l->lock);
    pw.wake_at = (int64_t)((uint64_t)l->start + (uint64_t)dl->fire);
    pw.seq = l->next_seq++;
    pw.state = TIMELINE_DUE;
    bool parked = pw.wake_at > l->now;
    if (parked) {
        pw.state = TIMELINE_WAITING;
        timeline_heap_push(l, &pw);
    }
    ergo_unlock(&l->lock);
    if (parked && l->virtual != 0u) {
        timeline_arm_settle(l);
    }
    TimelinePopWatch watch = { l, &pw };
    ergo_queue_pop_or(out, q, t_off, timeline_pop_fired, &watch);
    TimelineTimer *gone = NULL;
    ergo_lock(&l->lock);
    if (pw.state == TIMELINE_WAITING) {
        timeline_heap_remove(l, &pw);
        if (timeline_settle_taken(l)) {
            gone = l->settle;
            l->settle = NULL;
        }
    }
    ergo_unlock(&l->lock);
    if (gone != NULL) {
        ergo_handle_drop(gone->tl);
        ergo_free(gone);
    }
    if (*(int64_t *)out == 2) {
        dl->armed = 0u;
    } else if (*(int64_t *)out == 3) {
        /* Stopped: its waiter is out of the queue and of the heap. */
        *(int64_t *)out = 1;
        timeline_stopped();
    }
}

/* ---- std/machines' firing mark (runtime/v1 MachineFiringOn/Off): the
   runner's mark while it calls a state's After for a firing timer. One
   task runs on this runtime, so one word holds the mark where Go's
   task carries it; no native reader reads it yet (a declared machine's
   Every signal is Go-route IR today). */
static uint32_t ergo_machine_firing;

void ergo_machine_firing_on(void) { ergo_machine_firing = 1u; }
void ergo_machine_firing_off(void) { ergo_machine_firing = 0u; }
int64_t ergo_machine_firing_now(void) { return ergo_machine_firing != 0u ? 1 : 0; }
