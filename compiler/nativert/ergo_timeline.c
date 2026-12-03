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
} ErgoTimeline;

/* A timeline holds no counted value: dropping its cell frees nothing more. */
void ergo_timeline_drop_payload(void *h) { (void)h; }

/* NewTimeline(sec, nsec): a timeline reading time.Unix(sec, nsec), with
   Go's UnixNano of it for the start (wrapping as Go's int64 product does). */
void *ergo_timeline_new(int64_t sec, int64_t nsec) {
    ErgoTimeline *l = (ErgoTimeline *)ergo_rc_alloc((uint64_t)sizeof(ErgoTimeline), 0u, ERGO_RC_FLAG_SHARED);
    l->drop = ergo_timeline_drop_payload;
    l->start = (int64_t)((uint64_t)sec * 1000000000u + (uint64_t)nsec);
    l->now = l->start;
    return l;
}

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
    (void)h;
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
