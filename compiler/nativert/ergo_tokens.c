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
   folder()): only the runner makes one, so no row here makes one and a
   native program holds one only where a runner gives it; Name is its
   absolute path. */

#include "ergo_rt.h"

ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

typedef struct ErgoAlarms {
    ErgoDropFn drop;
    int64_t time;
} ErgoAlarms;

/* An AlarmClock's cell owns no block. */
void ergo_alarms_drop_payload(void *h) { (void)h; }

static void *alarms_new(int64_t time) {
    ErgoAlarms *a = (ErgoAlarms *)ergo_rc_alloc((uint64_t)sizeof(ErgoAlarms), 0u, ERGO_RC_FLAG_SHARED);
    a->drop = ergo_alarms_drop_payload;
    a->time = time;
    return a;
}

/* HostAlarms(): the host's timers. */
void *ergo_alarms_host(void) { return alarms_new(0); }

/* Timeline.Alarms(): the timeline as the runtime's waits use it. */
void *ergo_timeline_alarms(void *tl) {
    (void)tl;
    return alarms_new(1);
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

/* TestDirectory.Name(): the folder's absolute path, as a string of its
   own. */
ErgoStr ergo_testdir_name(void *h) {
    ErgoTestDir *d = (ErgoTestDir *)h;
    return ergo_host_text(d->dir, d->len);
}
