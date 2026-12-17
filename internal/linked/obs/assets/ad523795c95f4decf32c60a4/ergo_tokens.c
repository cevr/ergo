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
   runtimeOnly), and the native runtime has no wait that arms an alarm yet:
   it runs tasks inline, with no scheduler (a wait that would park is the
   task runtime's "would park" defect). So the cell keeps only which time
   it names: 0 for the host, 1 for a timeline.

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
