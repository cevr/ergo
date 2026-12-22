/* ergo_script_test.c: the laws of the native scriptop runtime
   (ergo_script.c): testing.Op[A, F] and testing.Unanswered, hosted under
   ASan/UBSan and freestanding with no libc. Exit status 0 when every law
   holds; a broken law writes its name to standard error. */

#include "ergo_rt.h"
#include "sched.h"

typedef struct ScriptCallRes {
    bool has;
    void *f;
} ScriptCallRes;

_Static_assert(sizeof(ScriptCallRes) == 16u, "ScriptCallRes must be 16 bytes");
_Static_assert(offsetof(ScriptCallRes, has) == 0u, "ScriptCallRes.has offset");
_Static_assert(offsetof(ScriptCallRes, f) == 8u, "ScriptCallRes.f offset");

void *ergo_script_new_op(const ErgoTypeDesc *desc, ErgoStr script, ErgoStr op);
ScriptCallRes ergo_script_call(void *h, const void *a);
void ergo_script_answer(void *h, void *f);
ErgoSlice ergo_script_calls(void *h);
void ergo_script_hold(void *h);
void ergo_script_release(void *h, void *f);
ErgoSlice ergo_script_held(void *h);
ErgoSlice ergo_script_unread(void *h);
void ergo_script_wait_call(void *h);
ErgoStr ergo_script_unanswered(void);

static int failures;

static void say(const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)s, n);
}

#define CHECK(name, cond)                             \
    do {                                              \
        if (!(cond)) {                                \
            say("ergo_script_test: " name "\n");      \
            failures++;                               \
        }                                             \
    } while (0)

static ErgoStr script_str_new(const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    uint8_t *p = (uint8_t *)ergo_rc_alloc((uint64_t)(n == 0 ? 1 : n), 0u, 0u);
    for (int64_t i = 0; i < n; i++) {
        p[i] = (uint8_t)s[i];
    }
    ErgoStr r;
    r.ptr = p;
    r.len = n;
    return r;
}

static void script_str_drop(ErgoStr s) {
    if (s.ptr != NULL) {
        ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL);
    }
}

static bool script_str_eq(ErgoStr s, const char *lit) {
    int64_t n = 0;
    while (lit[n] != '\0') {
        n++;
    }
    if (s.len != n) {
        return false;
    }
    for (int64_t i = 0; i < n; i++) {
        if (s.ptr[i] != (uint8_t)lit[i]) {
            return false;
        }
    }
    return true;
}

static void script_unanswered_drop(ErgoStr s) {
    script_str_drop(s);
}

typedef int64_t (*BoxedFn)(void *clo, const void *arg, void *out);

/* A closure cell as compiler/nb2/emit lays it out (thunk, boxed entry,
   captures descriptor), then the test's own label. */
typedef struct Clo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    int64_t label;
} Clo;

static int64_t script_clo_boxed(void *clo, const void *arg, void *out) {
    (void)arg;
    *(int64_t *)out = ((Clo *)clo)->label;
    return 0;
}

static Clo *script_clo_new(int64_t label) {
    Clo *c = (Clo *)ergo_rc_alloc(sizeof(Clo), 0u, 0u);
    c->thunk = NULL;
    c->boxed = script_clo_boxed;
    c->desc = NULL;
    c->label = label;
    return c;
}

static void script_drop_int_slice(ErgoSlice s) {
    ergo_rc_drop_elems(s.ptr, &ergo_desc_int64);
}

static void script_drop_str_slice(ErgoSlice s) {
    ergo_rc_drop_elems(s.ptr, &ergo_desc_string);
}

/* Answers last, Calls and Unread mark and copy every call, Release with
   no held call queues the next calls (FIFO), and Unanswered reports the
   touched operations in first-touch order with Go's text. */
static void law_early_and_answer(void) {
    uint64_t live0 = ergo_alloc_stats().live_blocks;
    Clo *g1 = script_clo_new(1);
    Clo *g2 = script_clo_new(2);
    Clo *g3 = script_clo_new(3);
    Clo *g4 = script_clo_new(4);
    ErgoStr sname = script_str_new("Script[store]");
    ErgoStr oget = script_str_new("Get");
    ErgoStr oput = script_str_new("Put");
    ErgoStr arg = script_str_new("x");
    void *opA = ergo_script_new_op(&ergo_desc_string, sname, oget);
    void *opB = ergo_script_new_op(&ergo_desc_int64, sname, oput);
    script_str_drop(sname);
    script_str_drop(oget);
    script_str_drop(oput);
    CHECK("NewOpShared", (ergo_rc_flags(opA) & ERGO_RC_FLAG_SHARED) != 0u);

    /* opB is touched first by Hold, opA second by its early Release. */
    ergo_script_hold(opB);
    ergo_script_release(opA, g1);
    ergo_script_release(opB, g2);
    ergo_script_release(opA, g3);
    ErgoStr u = ergo_script_unanswered();
    CHECK("UnansweredEarlyOrder", script_str_eq(u, "Script[store]: Put was released with no held call; Script[store]: Get was released 2 times with no held call"));
    script_unanswered_drop(u);

    /* No hold: the call records but takes neither the missing answer nor
       an early release. */
    ScriptCallRes r = ergo_script_call(opA, &arg);
    CHECK("NoAnswerNoHold", !r.has && r.f == NULL);
    /* WaitCall returns at once on an unread call. */
    ergo_script_wait_call(opA);
    /* Calls marks read; a later WaitCall needs a new call, so this one is
       only tested where a call is unread. */
    u = ergo_script_unanswered();
    CHECK("UnansweredStillEarly", script_str_eq(u, "Script[store]: Put was released with no held call; Script[store]: Get was released 2 times with no held call"));
    script_unanswered_drop(u);

    ergo_script_hold(opA);
    r = ergo_script_call(opA, &arg);
    CHECK("EarlyReleaseFirst", r.has && r.f == (void *)g1);
    if (r.f != NULL) {
        ergo_closure_drop(r.f);
    }
    r = ergo_script_call(opA, &arg);
    CHECK("EarlyReleaseSecond", r.has && r.f == (void *)g3);
    if (r.f != NULL) {
        ergo_closure_drop(r.f);
    }

    ergo_script_answer(opA, g4);
    CHECK("AnswerDropsOld", ergo_rc_count(g4) == 2u);
    r = ergo_script_call(opA, &arg);
    CHECK("AnswerAfterHold", r.has && r.f == (void *)g4);
    if (r.f != NULL) {
        ergo_closure_drop(r.f);
    }
    ergo_script_answer(opA, g1);
    CHECK("AnswerReplacesOld", ergo_rc_count(g4) == 1u && ergo_rc_count(g1) == 2u);

    /* A copy of the handle is the same op. */
    void *opA2 = ergo_rc_dup(opA);
    CHECK("HandleCopyShares", ergo_rc_count(opA) == 2u);
    ErgoSlice unread = ergo_script_unread(opA2);
    CHECK("UnreadCount", unread.len == 4 && unread.cap == 4 && unread.ptr != NULL);
    if (unread.ptr != NULL) {
        for (int64_t i = 0; i < unread.len; i++) {
            CHECK("UnreadValue", script_str_eq(((ErgoStr *)unread.ptr)[i], "x"));
        }
    }
    script_drop_str_slice(unread);
    ErgoSlice calls = ergo_script_calls(opA);
    CHECK("CallsCount", calls.len == 4);
    /* Calls holds its own references: dropping the caller's string now
       leaves the returned copy and the op's stored calls intact. */
    script_str_drop(arg);
    if (calls.ptr != NULL) {
        for (int64_t i = 0; i < calls.len; i++) {
            CHECK("CallsValue", script_str_eq(((ErgoStr *)calls.ptr)[i], "x"));
        }
    }
    script_drop_str_slice(calls);
    unread = ergo_script_unread(opA2);
    CHECK("UnreadMarkedRead", unread.len == 0 && unread.cap == 0 && unread.ptr == NULL);
    script_drop_str_slice(unread);
    ErgoSlice held = ergo_script_held(opA);
    CHECK("HeldEmpty", held.len == 0 && held.cap == 0 && held.ptr == NULL);
    script_drop_str_slice(held);

    u = ergo_script_unanswered();
    CHECK("UnansweredOneEarly", script_str_eq(u, "Script[store]: Put was released with no held call"));
    script_unanswered_drop(u);

    ergo_handle_drop(opA2);
    ergo_handle_drop(opB);
    ergo_handle_drop(opA);
    u = ergo_script_unanswered();
    CHECK("UnansweredEmpty", script_str_eq(u, ""));
    script_unanswered_drop(u);
    ergo_closure_drop(g1);
    ergo_closure_drop(g2);
    ergo_closure_drop(g3);
    ergo_closure_drop(g4);
    CHECK("NoLeakEarlyAndAnswer", ergo_alloc_stats().live_blocks == live0);
}

typedef struct Job {
    void *op;
    int64_t arg;
    int has;
    void *got_ptr;
    int64_t got_label;
    int64_t finished;
} Job;

static void script_job_body(void *p) {
    Job *j = (Job *)p;
    ScriptCallRes r = ergo_script_call(j->op, &j->arg);
    j->has = r.has ? 1 : 0;
    j->got_ptr = r.f;
    if (r.has && r.f != NULL) {
        j->got_label = ((Clo *)r.f)->label;
        ergo_closure_drop(r.f);
    } else {
        j->got_label = -1;
    }
    j->finished = 1;
}

/* Inside a deterministic scheduler: a held call parks, WaitCall parks
   until a call is recorded, and Release answers the oldest held call
   first (FIFO), with Unanswered naming the held calls in between. */
static void script_sched_main(void *arg) {
    (void)arg;
    ErgoStr sname = script_str_new("Script[probe]");
    ErgoStr oget = script_str_new("Get");
    void *op = ergo_script_new_op(&ergo_desc_int64, sname, oget);
    script_str_drop(sname);
    script_str_drop(oget);
    void *op2 = ergo_rc_dup(op);
    Clo *f1 = script_clo_new(11);
    Clo *f2 = script_clo_new(22);
    ergo_script_hold(op);

    Job j1;
    j1.op = op2;
    j1.arg = 101;
    j1.has = 0;
    j1.got_ptr = NULL;
    j1.got_label = -1;
    j1.finished = 0;
    Job j2;
    j2.op = op;
    j2.arg = 202;
    j2.has = 0;
    j2.got_ptr = NULL;
    j2.got_label = -1;
    j2.finished = 0;

    ErgoFiber *fb1 = ergo_spawn(script_job_body, &j1);
    ergo_script_wait_call(op2);
    CHECK("HeldCallParks", j1.finished == 0);
    ErgoSlice calls = ergo_script_calls(op);
    CHECK("FirstCallRecorded", calls.len == 1 && calls.ptr != NULL && ((int64_t *)calls.ptr)[0] == 101);
    script_drop_int_slice(calls);
    ErgoSlice held = ergo_script_held(op2);
    CHECK("HeldFirst", held.len == 1 && held.ptr != NULL && ((int64_t *)held.ptr)[0] == 101);
    script_drop_int_slice(held);
    ErgoStr u = ergo_script_unanswered();
    CHECK("UnansweredOneHeld", script_str_eq(u, "Script[probe]: Get has a held call that no Release answered"));
    script_unanswered_drop(u);

    ErgoFiber *fb2 = ergo_spawn(script_job_body, &j2);
    ergo_script_wait_call(op);
    CHECK("SecondCallParks", j2.finished == 0);
    calls = ergo_script_calls(op);
    CHECK("CallsOldestFirst", calls.len == 2 && calls.ptr != NULL && ((int64_t *)calls.ptr)[0] == 101 && ((int64_t *)calls.ptr)[1] == 202);
    script_drop_int_slice(calls);
    held = ergo_script_held(op);
    CHECK("HeldOldestFirst", held.len == 2 && held.ptr != NULL && ((int64_t *)held.ptr)[0] == 101 && ((int64_t *)held.ptr)[1] == 202);
    script_drop_int_slice(held);
    u = ergo_script_unanswered();
    CHECK("UnansweredTwoHeld", script_str_eq(u, "Script[probe]: Get has 2 held calls that no Release answered"));
    script_unanswered_drop(u);

    ergo_script_release(op2, f1);
    held = ergo_script_held(op);
    CHECK("HeldAfterFirstRelease", held.len == 1 && held.ptr != NULL && ((int64_t *)held.ptr)[0] == 202);
    script_drop_int_slice(held);
    u = ergo_script_unanswered();
    CHECK("UnansweredOneHeldLeft", script_str_eq(u, "Script[probe]: Get has a held call that no Release answered"));
    script_unanswered_drop(u);

    ergo_script_release(op, f2);
    held = ergo_script_held(op);
    CHECK("HeldEmptyAfterRelease", held.len == 0 && held.cap == 0 && held.ptr == NULL);
    script_drop_int_slice(held);
    u = ergo_script_unanswered();
    CHECK("UnansweredEmptyAfterRelease", script_str_eq(u, ""));
    script_unanswered_drop(u);

    ErgoFiberResult r1 = ergo_join(fb1);
    ErgoFiberResult r2 = ergo_join(fb2);
    CHECK("ReleaseAnswersOldestFirst", j1.has == 1 && j1.got_label == 11 && j1.got_ptr == (void *)f1 && j2.has == 1 && j2.got_label == 22 && j2.got_ptr == (void *)f2);
    CHECK("HeldFibersEnded", r1.status == ERGO_FIBER_DONE && r2.status == ERGO_FIBER_DONE);
    ergo_handle_drop(op2);
    ergo_handle_drop(op);
    ergo_closure_drop(f1);
    ergo_closure_drop(f2);

    /* WaitCall parks with no unread call and wakes when a call (with no
       hold) is recorded. */
    ErgoStr oscript = script_str_new("Script[probe]");
    ErgoStr osize = script_str_new("Size");
    void *op3 = ergo_script_new_op(&ergo_desc_int64, oscript, osize);
    script_str_drop(oscript);
    script_str_drop(osize);
    Job j3;
    j3.op = op3;
    j3.arg = 7;
    j3.has = 0;
    j3.got_ptr = NULL;
    j3.got_label = -1;
    j3.finished = 0;
    ErgoFiber *fb3 = ergo_spawn(script_job_body, &j3);
    ergo_script_wait_call(op3);
    calls = ergo_script_calls(op3);
    CHECK("WaitCallWakesOnCall", calls.len == 1 && calls.ptr != NULL && ((int64_t *)calls.ptr)[0] == 7);
    script_drop_int_slice(calls);
    ErgoFiberResult r3 = ergo_join(fb3);
    CHECK("WaitCallFiberEnded", r3.status == ERGO_FIBER_DONE && j3.finished == 1 && !j3.has);
    ergo_handle_drop(op3);
}

/* ergo_task.c reads the running fiber's stop only in a program with task
   fibers, which it knows by this name; ergo_task_fiber.c's own wins where
   that unit is linked. */
__attribute__((weak)) void ergo_transform_fiber_main(void *arg);
__attribute__((weak)) void ergo_transform_fiber_main(void *arg) { (void)arg; }

/* A caller a stop ends: its fiber runs script_stop_wait as a task's body
   (ergo_task_go opens the boundary the stop unwinds to), after its stop
   when early, else before it. after says that code after the wait ran. */
typedef struct StopWait {
    void *op;
    int wait_call; /* waits in WaitCall, not in a held call */
    int early;
    int after;
    int64_t status;
    ErgoStr a; /* the call's argument, dropped by the fiber: a C frame has no live slots */
} StopWait;

typedef struct StopWaitClo {
    Clo head;
    StopWait *w;
} StopWaitClo;

static int64_t script_stop_wait(void *clo, const void *arg, void *out) {
    (void)arg;
    StopWait *w = ((StopWaitClo *)clo)->w;
    while (w->early != 0 && !ergo_fiber_stopping()) {
        ergo_yield();
    }
    if (w->wait_call != 0) {
        ergo_script_wait_call(w->op);
        w->after = 1;
        *(int64_t *)out = 0;
        return 0;
    }
    ScriptCallRes r = ergo_script_call(w->op, &w->a);
    if (r.f != NULL) {
        ergo_closure_drop(r.f);
    }
    w->after = 1;
    *(int64_t *)out = 0;
    return 0;
}

static void script_stop_fiber(void *p) {
    StopWait *w = (StopWait *)p;
    StopWaitClo *c = (StopWaitClo *)ergo_rc_alloc(sizeof(StopWaitClo), 0u, 0u);
    c->head.thunk = NULL;
    c->head.boxed = script_stop_wait;
    c->head.desc = NULL;
    c->head.label = 0;
    c->w = w;
    w->a = script_str_new("left");
    void *t = ergo_task_go(c, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(c);
    struct {
        int64_t st;
        int64_t e;
    } ex = { 7, 7 };
    ergo_task_exit_contained(&ex, t, 8u);
    w->status = ex.st;
    ergo_handle_drop(t);
    script_str_drop(w->a);
}

typedef struct StrJob {
    void *op;
    int64_t label;
} StrJob;

static void script_str_job(void *p) {
    StrJob *j = (StrJob *)p;
    ErgoStr a = script_str_new("next");
    ScriptCallRes r = ergo_script_call(j->op, &a);
    script_str_drop(a);
    if (r.f != NULL) {
        j->label = ((Clo *)r.f)->label;
        ergo_closure_drop(r.f);
    }
}

/* The string arguments the slice holds are want, oldest first; drops it. */
static bool script_strs_are(ErgoSlice s, const char *const *want, int64_t n) {
    bool same = s.len == n;
    for (int64_t i = 0; same && i < n; i++) {
        same = script_str_eq(((ErgoStr *)s.ptr)[i], want[i]);
    }
    script_drop_str_slice(s);
    return same;
}

/* A stop of a held caller ends its task at the call (no code after it
   runs) and not the hold: the call stays in Held until a Release takes
   it, which answers no one and keeps nothing of its answer, and the
   Release after that answers the next held call (runtime/v1/script.go).
   An op dropped with such a call frees it. */
static void script_stop_held_main(void *arg) {
    static const char *const both[] = { "left", "next" };
    ErgoStr sname = script_str_new("Script[probe]");
    ErgoStr oget = script_str_new("Get");
    void *op = ergo_script_new_op(&ergo_desc_string, sname, oget);
    script_str_drop(sname);
    script_str_drop(oget);
    Clo *f1 = script_clo_new(1);
    Clo *f2 = script_clo_new(2);
    ergo_script_hold(op);
    StopWait w = { op, 0, *(const int *)arg, 0, 7, { NULL, 0 } };
    ErgoFiber *stopped = ergo_spawn(script_stop_fiber, &w);
    if (w.early == 0) {
        ergo_script_wait_call(op);
    } else {
        ergo_yield();
    }
    ergo_fiber_stop(stopped);
    (void)ergo_join(stopped);
    CHECK("StoppedHeldCallEndsItsTaskThere", w.after == 0 && w.status == 3);
    CHECK("StoppedCallStaysHeld", script_strs_are(ergo_script_calls(op), both, 1) && script_strs_are(ergo_script_held(op), both, 1));

    StrJob j = { op, -1 };
    ErgoFiber *next = ergo_spawn(script_str_job, &j);
    ergo_script_wait_call(op);
    CHECK("NextCallIsHeldBehindIt", script_strs_are(ergo_script_held(op), both, 2));
    ergo_script_release(op, f1);
    CHECK("ReleaseOfAStoppedCallAnswersNoOne", ergo_rc_count(f1) == 1u && script_strs_are(ergo_script_held(op), both + 1, 1));
    ergo_script_release(op, f2);
    (void)ergo_join(next);
    CHECK("NextReleaseAnswersTheNextCall", j.label == 2);

    StopWait again = { op, 0, 1, 0, 7, { NULL, 0 } };
    ErgoFiber *kept = ergo_spawn(script_stop_fiber, &again);
    ergo_fiber_stop(kept);
    (void)ergo_join(kept);
    CHECK("StoppedCallIsHeldAtTheEnd", script_strs_are(ergo_script_held(op), both, 1));
    ergo_handle_drop(op);
    ergo_closure_drop(f1);
    ergo_closure_drop(f2);
}

/* A stop of a task in WaitCall ends it there, and a later call wakes no
   waiter it left. */
static void script_stop_wait_call_main(void *arg) {
    ErgoStr sname = script_str_new("Script[probe]");
    ErgoStr oget = script_str_new("Get");
    void *op = ergo_script_new_op(&ergo_desc_string, sname, oget);
    script_str_drop(sname);
    script_str_drop(oget);
    StopWait w = { op, 1, *(const int *)arg, 0, 7, { NULL, 0 } };
    ErgoFiber *stopped = ergo_spawn(script_stop_fiber, &w);
    for (int i = 0; i < 4; i++) {
        ergo_yield();
    }
    ergo_fiber_stop(stopped);
    (void)ergo_join(stopped);
    CHECK("StoppedWaitCallEndsItsTaskThere", w.after == 0 && w.status == 3);
    StrJob j = { op, -1 };
    script_str_job(&j);
    CHECK("CallAfterAStoppedWaitCall", script_strs_are(ergo_script_calls(op), (const char *const[]){ "next" }, 1) && j.label == -1);
    ergo_handle_drop(op);
}

int main(int argc, char **argv, char **envp) {
    (void)argc;
    (void)argv;
    (void)envp;
    law_early_and_answer();
    uint64_t live0 = ergo_alloc_stats().live_blocks;
    for (uint64_t seed = 1u; seed <= 4u; seed++) {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.deterministic = true;
        c.seed = seed;
        CHECK("SchedRuns", ergo_sched_run(&c, script_sched_main, NULL, NULL) == 0);
        CHECK("NoLeakSched", ergo_alloc_stats().live_blocks == live0);
        int early = seed % 2u == 0u;
        CHECK("StopHeldSchedRuns", ergo_sched_run(&c, script_stop_held_main, &early, NULL) == 0);
        CHECK("NoLeakStopHeld", ergo_alloc_stats().live_blocks == live0);
        CHECK("StopWaitCallSchedRuns", ergo_sched_run(&c, script_stop_wait_call_main, &early, NULL) == 0);
        CHECK("NoLeakStopWaitCall", ergo_alloc_stats().live_blocks == live0);
    }
    if (failures != 0) {
        say("ergo_script_test: law failed\n");
        return 1;
    }
    say("ergo_script_test: all laws hold\n");
    return 0;
}
