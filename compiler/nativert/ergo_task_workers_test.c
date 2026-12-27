/* ergo_task_workers_test.c: the tasks of a Set and of a Transform on four
   workers, run by make test-task-workers-tsan under ThreadSanitizer,
   hosted (TASK_SRCS). Closures, elements and failures start unshared, as
   the compiler makes them, and hold one counted block, so a value that
   crosses to another worker unmarked, or a run record two workers touch
   with no lock, is a report. Without an argument it runs a Set and a
   Transform of 64 whose tasks wait until a second worker has begun one,
   two waits on a Set that fails, and tasks that lock files at once; with
   -a, the end of a run whose fibers all wait (it ends in the scheduler's
   all_asleep, which never returns, so it is a process of its own). Exit
   status 0 when every law holds; a broken law writes its name to standard
   error, and a run still going after HANG_SECONDS ends naming the part
   that hangs. */
#include <signal.h>
#include <stdatomic.h>
#include <stdio.h>
#include <unistd.h>

#include "ergo_rt.h"
#include "fiber.h"
#include "sched.h"

typedef struct ErgoHostLock {
    int64_t n;
    int64_t err;
    bool gate;
    ErgoStr reason;
} ErgoHostLock;
ErgoHostLock ergo_fs_lock(const uint8_t *p, int64_t n, int64_t wait);
void ergo_fs_unlock(int64_t n);

int64_t ergo_time_host_mono(void);

enum { TASKS = 64, WORKERS = 4, TOUCHES = 200, HANG_SECONDS = 120 };

static int failures;
static const char *volatile part = "start";

static void say(const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)s, n);
}

#define LAW(name, cond)                                 \
    do {                                                \
        if (!(cond)) {                                  \
            say("ergo_task_workers_test: " name "\n"); \
            failures++;                                 \
        }                                               \
    } while (0)

static void hang(int sig) {
    (void)sig;
    say("ergo_task_workers_test: hangs in ");
    say(part);
    say("\n");
    _exit(3);
}

/* ---- Which workers ran a task ---- */

static _Thread_local char here;
static _Atomic(void *) worker_at[WORKERS];
static _Atomic int workers_seen;

/* Notes the worker the calling fiber runs on; not inlined, so its thread's
   address is read anew. */
__attribute__((noinline)) static void note_worker(void) {
    void *me = &here;
    for (int i = 0; i < WORKERS; i++) {
        void *none = NULL;
        if (atomic_compare_exchange_strong(&worker_at[i], &none, me)) {
            atomic_fetch_add(&workers_seen, 1);
            return;
        }
        if (none == me) {
            return;
        }
    }
}

/* Before a run: its workers are threads of its own. */
static void forget_workers(void) {
    for (int i = 0; i < WORKERS; i++) {
        atomic_store(&worker_at[i], NULL);
    }
    atomic_store(&workers_seen, 0);
}

/* Notes on every turn: a fiber may be moved after its first note, and
   where all were noted on one worker no other would ever be seen. */
static void await_second_worker(void) {
    note_worker();
    while (atomic_load(&workers_seen) < 2) {
        ergo_yield();
        note_worker();
    }
}

/* ---- Values with one counted block ---- */

static const ErgoTypeRef block_ref = { .offset = 0u, .kind = ERGO_REF_CELL, .elem = NULL };
static const ErgoTypeDesc block_desc = { .size = 8u, .align = 8u, .nrefs = 1u, .refs = &block_ref };

typedef int64_t (*BoxedFn)(void *clo, const void *arg, void *out);

/* A closure cell as compiler/nb2/emit lays it out, its captures the block
   and an index. */
typedef struct Clo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    void *block;
    int64_t index;
} Clo;

/* An unshared closure that owns a reference to block. */
static Clo *clo_new(BoxedFn fn, void *block, int64_t index) {
    Clo *c = (Clo *)ergo_rc_alloc(sizeof(Clo), 0u, 0u);
    c->thunk = NULL;
    c->boxed = fn;
    c->desc = &block_desc;
    c->block = ergo_rc_dup(block);
    c->index = index;
    return c;
}

static void *block_new(int64_t v) {
    int64_t *p = (int64_t *)ergo_rc_alloc(sizeof(int64_t), 0u, 0u);
    *p = v;
    return p;
}

/* References taken and dropped as a task's code does. */
static void touch(void *block) {
    for (int i = 0; i < TOUCHES; i++) {
        ergo_rc_drop(ergo_rc_dup(block), NULL);
    }
}

/* ---- A Set of 64 on one block ---- */

static _Atomic int members_ended;

static int64_t set_member(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    await_second_worker();
    touch(((Clo *)clo)->block);
    atomic_fetch_add(&members_ended, 1);
    return 0;
}

static void set_main(void *arg) {
    (void)arg;
    void *block = block_new(7);
    void *s = ergo_set_new(&ergo_desc_int64, 0, -1);
    int started = 0;
    for (int64_t i = 0; i < TASKS; i++) {
        Clo *c = clo_new(set_member, block, i);
        started += ergo_set_spawn(s, c, 0u) == 0;
        ergo_closure_drop(c);
    }
    ergo_set_join(s);
    int64_t out[2] = {-1, -1};
    ergo_set_wait(out, s, 8u);
    LAW("SetWaitsForEveryMember", started == TASKS && atomic_load(&members_ended) == TASKS && ergo_set_len(s) == 0 && out[0] == 0);
    ergo_task_drain();
    LAW("SetGivesBackEveryReference", ergo_rc_count(block) == 1u);
    ergo_handle_drop(s);
    ergo_rc_drop(block, NULL);
}

/* ---- A Transform of 64 elements that name one block ---- */

static int64_t transform_call(void *clo, const void *arg, void *out) {
    void *x = *(void *const *)arg;
    await_second_worker();
    touch(((Clo *)clo)->block);
    touch(x);
    *(int64_t *)out = *(const int64_t *)x;
    ergo_rc_drop(x, NULL);
    return 0;
}

typedef struct TransformOut {
    int64_t st;
    ErgoSlice s;
    int64_t e;
} TransformOut;

static void transform_main(void *arg) {
    (void)arg;
    void *block = block_new(9);
    void *held = block_new(1);
    ErgoSlice xs = {NULL, 0, 0};
    for (int i = 0; i < TASKS; i++) {
        void *x = ergo_rc_dup(block);
        xs = ergo_slice_append(xs, &block_desc, &x, 1);
    }
    Clo *f = clo_new(transform_call, held, 0);
    TransformOut out;
    __builtin_memset(&out, 0xAA, sizeof out);
    ergo_tasks_transform_spawn(&out, &block_desc, &ergo_desc_int64, &xs, TASKS, f, 8u, 32u, 8u, 0u, -1, &ergo_desc_int64);
    int64_t nines = 0;
    for (int64_t i = 0; out.st == 0 && i < out.s.len; i++) {
        nines += ((int64_t *)out.s.ptr)[i] == 9;
    }
    LAW("TransformGivesEveryValue", nines == TASKS);
    ergo_task_drain();
    LAW("TransformGivesBackEveryReference", ergo_rc_count(block) == 1u + TASKS && ergo_rc_count(held) == 2u);
    if (out.st == 0) {
        ergo_rc_drop(out.s.ptr, NULL);
    }
    ergo_closure_drop(f);
    ergo_rc_drop_elems(xs.ptr, &block_desc);
    LAW("TheSlicesReferencesAreItsOwn", ergo_rc_count(block) == 1u && ergo_rc_count(held) == 1u);
    ergo_rc_drop(held, NULL);
    ergo_rc_drop(block, NULL);
}

/* ---- Two waits on a Set one member fails ---- */

static _Atomic int members_stopped;

/* Member 0 fails with a fresh, unshared text; the others go on until the
   Set stops them. */
static int64_t failing_member(void *clo, const void *arg, void *out) {
    (void)arg;
    if (((Clo *)clo)->index == 0) {
        await_second_worker();
        *(ErgoStr *)out = (ErgoStr){ (const uint8_t *)block_new(5), 8 };
        return 1;
    }
    while (!ergo_fiber_stopping()) {
        note_worker();
        ergo_yield();
    }
    atomic_fetch_add(&members_stopped, 1);
    return 0;
}

static void *failing_set;
static _Atomic int waits_failed;

static int64_t failing_wait(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    struct {
        int64_t st;
        ErgoStr e;
    } w = {-1, {NULL, 0}};
    ergo_set_join(failing_set);
    ergo_set_wait(&w, failing_set, 8u);
    if (w.st == 1 && w.e.len == 8 && *(const int64_t *)w.e.ptr == 5) {
        for (int i = 0; i < TOUCHES; i++) {
            ergo_desc_dup(&ergo_desc_string, &w.e);
            ergo_desc_drop(&ergo_desc_string, &w.e);
        }
        ergo_desc_drop(&ergo_desc_string, &w.e);
        atomic_fetch_add(&waits_failed, 1);
    }
    *(int64_t *)out = 0;
    return 0;
}

static void failing_main(void *arg) {
    (void)arg;
    failing_set = ergo_set_new(&ergo_desc_string, 0, -1);
    void *block = block_new(3);
    int started = 0;
    for (int64_t i = TASKS - 1; i >= 0; i--) {
        Clo *c = clo_new(failing_member, block, i);
        started += ergo_set_spawn(failing_set, c, 0u) == 0;
        ergo_closure_drop(c);
    }
    void *waits[2];
    for (int i = 0; i < 2; i++) {
        Clo *c = clo_new(failing_wait, block, i);
        waits[i] = ergo_task_spawn(c, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
        ergo_closure_drop(c);
    }
    for (int i = 0; i < 2; i++) {
        ergo_task_join(waits[i]);
        ergo_handle_drop(waits[i]);
    }
    ergo_task_drain();
    LAW("AFailureStopsEveryMember", started == TASKS && atomic_load(&members_stopped) == TASKS - 1);
    LAW("EachWaitReadsTheFailure", atomic_load(&waits_failed) == 2);
    LAW("AFailedSetGivesBackEveryReference", ergo_rc_count(block) == 1u);
    ergo_handle_drop(failing_set);
    ergo_rc_drop(block, NULL);
}

/* ---- Files locked at once ---- */

enum { LOCKERS = 8, LOCK_ROUNDS = 24 };

/* Plain words: the lock of each path is their only order. */
static int64_t under_lock[2];
static _Atomic int locks_taken;

static int64_t locker(void *clo, const void *arg, void *out) {
    static const char *const paths[2] = {"task_workers_lock_a", "task_workers_lock_b"};
    (void)arg;
    for (int64_t r = 0; r < LOCK_ROUNDS; r++) {
        int64_t at = (((Clo *)clo)->index + r) % 2;
        ErgoHostLock l = ergo_fs_lock((const uint8_t *)paths[at], 19, 60ll * 1000000000ll);
        if (l.n >= 0) {
            under_lock[at]++;
            atomic_fetch_add(&locks_taken, 1);
            ergo_fs_unlock(l.n);
        }
        ergo_yield();
    }
    *(int64_t *)out = 0;
    return 0;
}

static void locks_main(void *arg) {
    (void)arg;
    void *k[LOCKERS];
    void *block = block_new(0);
    for (int64_t i = 0; i < LOCKERS; i++) {
        Clo *c = clo_new(locker, block, i);
        k[i] = ergo_task_spawn(c, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
        ergo_closure_drop(c);
    }
    for (int64_t i = 0; i < LOCKERS; i++) {
        ergo_task_join(k[i]);
        ergo_handle_drop(k[i]);
    }
    ergo_task_drain();
    LAW("EveryFileLockIsTaken", atomic_load(&locks_taken) == LOCKERS * LOCK_ROUNDS);
    LAW("AFileLockLetsOneTaskIn", under_lock[0] + under_lock[1] == LOCKERS * LOCK_ROUNDS);
    ergo_rc_drop(block, NULL);
}

/* ---- Every fiber waits, on every worker (-a) ---- */

static _Atomic int asleep_calls;
static _Atomic int timer_fired;
static _Atomic int parked;
static _Atomic int woken;
static ErgoFiber *asleep_main_fiber;
static ErgoIoOp asleep_timer;

static void asleep(void) {
    LAW("AllAsleepIsSaidOnce", atomic_fetch_add(&asleep_calls, 1) == 0);
    LAW("AnArmedTimerHoldsItOff", atomic_load(&timer_fired) == 1 && atomic_load(&woken) == 1);
    LAW("EveryFiberWaits", atomic_load(&parked) == TASKS);
    _exit(failures != 0 ? 1 : 0);
}

static void asleep_fire(ErgoIoOp *op, bool fired) {
    (void)op;
    atomic_store(&timer_fired, fired ? 1 : 2);
    ergo_wake(asleep_main_fiber);
}

static void asleep_parks(void *arg) {
    (void)arg;
    await_second_worker();
    atomic_fetch_add(&parked, 1);
    for (;;) {
        ergo_park();
    }
}

static void asleep_main(void *arg) {
    (void)arg;
    asleep_main_fiber = ergo_fiber_self();
    ergo_timer_arm(&asleep_timer, ergo_now() + 50000000u, asleep_fire);
    for (int i = 0; i < TASKS; i++) {
        ergo_detach(ergo_spawn(asleep_parks, NULL));
    }
    while (atomic_load(&timer_fired) == 0) {
        ergo_park();
    }
    atomic_store(&woken, 1);
    for (;;) {
        ergo_park();
    }
}

int main(int argc, char **argv, char **envp) {
    ergo_rt_init(argc, argv, envp);
    (void)signal(SIGALRM, hang);
    (void)alarm(HANG_SECONDS);
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.workers = WORKERS;
    if (argc > 1 && argv[1][0] == '-' && argv[1][1] == 'a') {
        part = "a run whose fibers all wait";
        c.all_asleep = asleep;
        (void)ergo_sched_run(&c, asleep_main, NULL, NULL);
        LAW("FibersThatAllWaitEndTheRun", false);
        return 1;
    }
    part = "a Set of 64";
    LAW("SetSchedRuns", ergo_sched_run(&c, set_main, NULL, NULL) == 0);
    printf("workers that ran a fiber: %d\n", atomic_load(&workers_seen));
    (void)fflush(stdout);
    part = "a Transform of 64";
    forget_workers();
    LAW("TransformSchedRuns", ergo_sched_run(&c, transform_main, NULL, NULL) == 0);
    part = "a Set that fails";
    forget_workers();
    LAW("FailingSchedRuns", ergo_sched_run(&c, failing_main, NULL, NULL) == 0);
    part = "tasks that lock files";
    LAW("LocksSchedRuns", ergo_sched_run(&c, locks_main, NULL, NULL) == 0);
    return failures != 0;
}
