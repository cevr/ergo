/* ergo_timeline.c: time.Manual's Timeline (std/time clock.ergo,
   runtime/v1/time.go): a virtual time that moves only by Advance, shared by
   every copy of the Manual. A Timeline is a handle (mir KHandle, the t row
   kind timeline): the address of a counted shared cell whose payload
   starts with its drop routine (ergo_handle_drop), then the start and the
   time now, both Unix nanoseconds.

   NewTimeline and Read are here. Wait, Advance, Sleepers and Alarms park
   and wake tasks on the timeline; they have no row until the task
   runtime's settle does (nb2 refuses them by name). */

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
