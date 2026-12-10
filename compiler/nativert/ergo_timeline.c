/* ergo_timeline.c: time.Manual's Timeline (std/time clock.ergo,
   runtime/v1/time.go): a virtual time that moves only by Advance, shared by
   every copy of the Manual. A Timeline is a handle (mir KHandle, the t row
   kind timeline): the address of a counted shared cell whose payload
   starts with its drop routine (ergo_handle_drop), then the start and the
   time now, both Unix nanoseconds.

   NewTimeline, Read, Wait, Advance and Sleepers are here; Alarms has no
   row yet. Wait, Advance and Sleepers run on the single-task runtime
   (ergo_task.c): a task runs inline to completion where it is started,
   so no task is ever asleep on a timeline. INTERIM LIMIT (not a
   difference from Go on purpose): a Wait that would park is a defect, as
   a queue's is (ergo_queue.c); every other call gives the Go route's
   answer. */

#include "ergo_rt.h"

typedef struct ErgoTimeline {
    ErgoDropFn drop;
    int64_t start;
    int64_t now;
    uint32_t virtual; /* a testing.VirtualClock's: Wait moves time by d */
} ErgoTimeline;

/* A timeline holds no counted value: dropping its cell frees nothing more. */
void ergo_timeline_drop_payload(void *h) { (void)h; }

/* NewTimeline(sec, nsec): a timeline reading time.Unix(sec, nsec), with
   Go's UnixNano of it for the start (wrapping as Go's int64 product does). */
static void *timeline_new(int64_t sec, int64_t nsec, uint32_t virtual) {
    ErgoTimeline *l = (ErgoTimeline *)ergo_rc_alloc((uint64_t)sizeof(ErgoTimeline), 0u, ERGO_RC_FLAG_SHARED);
    l->drop = ergo_timeline_drop_payload;
    l->start = (int64_t)((uint64_t)sec * 1000000000u + (uint64_t)nsec);
    l->now = l->start;
    l->virtual = virtual;
    return l;
}

void *ergo_timeline_new(int64_t sec, int64_t nsec) { return timeline_new(sec, nsec, 0u); }

/* NewVirtualTimeline(sec, nsec): a testing.VirtualClock's timeline. Its
   time moves on its own when every task of its domain waits; on the
   single-task runtime the waiting task is the only one, so Wait moves
   the time by d (one legal schedule of the Go route's), where a
   Manual's Wait would park. */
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

/* Wait(d): a d of zero or less returns at once. A d above zero would park
   the one task until an Advance no other task is left to make. */
void ergo_timeline_wait(void *h, int64_t d) {
    ErgoTimeline *l = (ErgoTimeline *)h;
    if (d > 0 && l->virtual != 0u) {
        l->now = (int64_t)((uint64_t)l->now + (uint64_t)d);
        return;
    }
    if (d > 0) {
        TIMELINE_DEFECT("fatal error: all goroutines are asleep - deadlock! (nb2 interp: Wait on a time.Manual would park; interim limit until tasks)\n");
    }
}

/* Advance(d) moves the time by d (wrapping as Go's int64 sum does). No
   sleeper is there to wake (Wait above), so it returns at once. A
   negative d is the Go route's panic. */
void ergo_timeline_advance(void *h, int64_t d) {
    if (d < 0) {
        TIMELINE_DEFECT("panic: time.Manual: Advance by a negative duration\n");
    }
    ErgoTimeline *l = (ErgoTimeline *)h;
    l->now = (int64_t)((uint64_t)l->now + (uint64_t)d);
}

/* Sleepers counts the deadlines armed on the timeline: a parked Wait's or
   an alarm's. Neither can be armed here (Wait never parks; Alarms has no
   row), so the count is 0 as a fact of this runtime, not a stub. */
int64_t ergo_timeline_sleepers(void *h) {
    (void)h;
    return 0;
}

/* ---- std/timeout's Deadline (runtime/v1.Deadline): one re-armable
   deadline on an AlarmClock token. A cell (mir KHandle, the t row kind
   deadline): the token it reads its time from, the fire reading Arm set
   on that token's origin, and whether it is armed. Arm reads the token
   now and adds d (wrapping as Go's int64 sum does); a fire PopBefore
   has not taken keeps it armed, as Go's Armed reports. The cell owns
   its token reference. No alarm is armed on the token: on this runtime
   nothing parks on the deadline, so Sleepers counts no alarm for it
   (the count is 0 as above). */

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
        ergo_rc_drop(dl->alarms, NULL);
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

/* ---- std/machines' firing mark (runtime/v1 MachineFiringOn/Off): the
   runner's mark while it calls a state's After for a firing timer. One
   task runs on this runtime, so one word holds the mark where Go's
   task carries it; no native reader reads it yet (a declared machine's
   Every signal is Go-route IR today). */
static uint32_t ergo_machine_firing;

void ergo_machine_firing_on(void) { ergo_machine_firing = 1u; }
void ergo_machine_firing_off(void) { ergo_machine_firing = 0u; }
int64_t ergo_machine_firing_now(void) { return ergo_machine_firing != 0u ? 1 : 0; }
