#ifndef ERGO_SCHED_H
#define ERGO_SCHED_H

/* The M:N fiber scheduler (NB-5A): fibers on pooled contiguous stacks,
   per-worker Chase-Lev deques with work stealing, workers that sleep on an
   eventfd, reduction counting with quantum yield and exact Limits.Steps.
   Hosted (libc, pthreads) or freestanding (ergo_os.h). Its protocol is the Ergo model
   models/sched; the ABI the lowering uses is compiler/nativeabi/sched.ergo. */

#include "ergo_os.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef struct ErgoFiber ErgoFiber;
typedef struct ErgoWorker ErgoWorker;
typedef void (*ErgoFiberFn)(void *arg);

/* The thread-local block a lowered prologue and back-edge read. The pair
   at every counted site is
       subq $1, %fs:ergo_sched_tls@tpoff     (steps_remaining)
       js   .Lslow                           .Lslow: call ergo_steps_trap
   and the stack check of a non-leaf prologue is
       cmpq %fs:ergo_sched_tls@tpoff+8, %rsp (stack_limit; frame size F
       jb   .Lover                            subtracted first when F > the red zone)
   steps_remaining counts the reductions left in the grant; the reduction
   that takes it below zero calls the slow path. Outside a fiber it is 0
   and the slow path makes it INT64_MAX. */
/* ErgoSchedTLS is ergo_os.h's. Freestanding, it is the thread block's,
   at %fs:8 (TPIDR_EL0 + 8 on arm64): a prologue reads %fs:8 and
   %fs:16 there in place of the @tpoff forms (compiler/nativeabi/thread.ergo).
   Hosted, it is the initial-exec thread-local above. */
#if defined(ERGO_FREESTANDING)
#define ergo_sched_tls ERGO_TB_FIELD(sched)
#define ERGO_SCHED_TLS_PTR() (&ergo_tb()->sched)
/* steps_remaining as an operand of an amd64 asm template. */
#define ERGO_STEPS_OPERAND "%%fs:8"
#else
extern _Thread_local ErgoSchedTLS ergo_sched_tls __attribute__((tls_model("initial-exec")));
#define ERGO_SCHED_TLS_PTR() (&ergo_sched_tls)
#define ERGO_STEPS_OPERAND "%%fs:ergo_sched_tls@tpoff"
#endif

enum {
    /* Reductions in one slice before a fiber yields. */
    ERGO_SCHED_QUANTUM = 2000,
    /* Address space of one fiber stack, PROVISIONAL until NB-5D measures. */
    ERGO_STACK_RESERVE = 256u * 1024u,
    /* Bytes below stack_limit the slow paths may use; a frame larger than
       this subtracts its size before the compare. */
    ERGO_STACK_RED_ZONE = 4096u,
    /* The fiber's end: normal, Limits.Steps (OverSteps{Limit}), past its reserve. */
    ERGO_FIBER_DONE = 0,
    ERGO_FIBER_OVER_STEPS = ERGO_STATUS_OVER_STEPS,
    ERGO_FIBER_STACK_OVERFLOW = 5,
    /* The fiber returned after a stop (I1): it unwound. */
    ERGO_FIBER_STOPPED = 6
};

typedef struct ErgoFiberResult {
    uint32_t status;
    uint32_t _pad;
    uint64_t limit;
} ErgoFiberResult;

/* What the deterministic mode reports, in order, for --explore. */
typedef enum ErgoSchedEventKind {
    ERGO_EV_SPAWN = 1,
    ERGO_EV_RUN = 2,
    ERGO_EV_PARK = 3,
    ERGO_EV_WAKE = 4,
    ERGO_EV_YIELD = 5,
    ERGO_EV_EXIT = 6,
    ERGO_EV_IO = 7,
    ERGO_EV_TICK = 8,
    ERGO_EV_STOP = 9
} ErgoSchedEventKind;

typedef struct ErgoSchedEvent {
    uint32_t kind;
    uint32_t status;
    uint64_t fiber;
    uint64_t other;
} ErgoSchedEvent;

/* The --explore hook: pick chooses which of n ready fibers runs next
   (0 <= result < n); event sees every scheduling event. A NULL pick is
   the seeded pick of ErgoSchedConfig.seed. */
/* The deterministic mode's pick also chooses among the fake reactor's
   pending operations: an index past the ready fibers completes the
   operation it names, with complete's result (a read's script fills
   buf). A NULL complete gives every operation its length. */
typedef struct ErgoIoDesc {
    uint32_t kind;
    int32_t fd;
    void *buf;
    uint32_t len;
    uint32_t _pad;
    uint64_t fiber;
} ErgoIoDesc;

typedef struct ErgoSchedHooks {
    uint32_t (*pick)(void *ctx, uint32_t n);
    void (*event)(void *ctx, const ErgoSchedEvent *ev);
    int64_t (*complete)(void *ctx, const ErgoIoDesc *op);
    void *ctx;
} ErgoSchedHooks;

typedef struct ErgoSchedConfig {
    /* 0: ERGO_WORKERS from the environment, else the cores this process
       may run on (its affinity mask and cgroup CPU quota). */
    uint32_t workers;
    /* 0: ERGO_SCHED_QUANTUM. */
    uint32_t quantum;
    /* 0: ERGO_STACK_RESERVE. A power of two of at least 64 KiB. */
    size_t stack_reserve;
    /* 0: a slot is writable whole. Else the writable top of a fresh slot,
       a power of two of at least 64 KiB, which ergo_fiber_stack_grow
       doubles in place up to stack_reserve (fiber.h's pool). */
    size_t stack_commit;
    /* One worker and a seeded choice of the next fiber: the event
       sequence is the same for the same seed and program. */
    bool deterministic;
    uint64_t seed;
    ErgoSchedHooks hooks;
    /* The virtual clock's tick in the deterministic mode: when nothing
       is ready the clock moves to the first tick at or after the
       earliest timer (0: to the timer itself). */
    uint64_t tick_ns;
    /* ERGO_PIN_NONE (the default, and the tests'), or ERGO_PIN_CORES:
       worker i runs on the i-th CPU of the process's affinity mask. */
    uint32_t pin;
    /* The root fiber's stack, a region the caller mapped: its low end and
       size (NULL: a pooled slot, as every other fiber's). The root's record
       sits at its top and the region never goes to the pool. */
    uint8_t *root_stack;
    size_t root_stack_size;
    /* The bytes above a fiber stack's low end where its limit sits (0:
       ERGO_STACK_RED_ZONE, the frozen lowering's red zone; nb2's code calls
       runtime C below its limit, so its programs give ergo_stack.c's
       margin). */
    size_t stack_margin;
    /* Called once, on one worker, when every fiber on every worker waits
       and nothing can wake one (no fiber ready, no operation in flight,
       no timer armed, no signal watched): Go's
       "all goroutines are asleep" end. It does not return; a return is a
       defect, which aborts. NULL: the worker sleeps on, as before (the C
       tests, the frozen lowering). */
    void (*all_asleep)(void);
    /* A test's run of the native finder's sleep on the fake reactor (not
       the deterministic mode): a wait that nothing can end (no operation
       armed, no timer) writes "slept with nothing to wake it" and aborts,
       where the worker would sleep for ever. No outside waker may run. */
    bool fake_reactor;
} ErgoSchedConfig;

enum { ERGO_PIN_NONE = 0, ERGO_PIN_CORES = 1 };

typedef struct ErgoSchedStats {
    uint32_t workers;
    uint64_t spawns;
    uint64_t switches;
    uint64_t steals;
    uint64_t sleeps;
    uint64_t wakeups;
    uint64_t yields;
    uint64_t stack_regions;
    uint64_t stack_slots;
    uint64_t fiber_record_bytes;
    uint64_t io_ops;
    uint64_t syscalls;
    uint64_t timers;
} ErgoSchedStats;

/* Runs main as the first fiber and returns when every fiber has ended;
   0, or a negated errno when the workers cannot be made. */
int ergo_sched_run(const ErgoSchedConfig *cfg, ErgoFiberFn main, void *arg, ErgoSchedStats *out);

/* The worker count a config of workers 0 resolves to. */
uint32_t ergo_sched_default_workers(void);

/* Called on a fiber, or in a timer's fire (ergo_timer_arm). A spawned
   fiber is joined once or detached. */
ErgoFiber *ergo_spawn(ErgoFiberFn fn, void *arg);
/* The same, under Limits.Steps: its limit_steps-th reduction is its last. */
ErgoFiber *ergo_spawn_limited(ErgoFiberFn fn, void *arg, uint64_t limit_steps);
ErgoFiberResult ergo_join(ErgoFiber *f);
/* ergo_join in two steps: the wait for f's end and its result, then f's
   slot back to the pool; f stays readable between them. */
ErgoFiberResult ergo_join_wait(ErgoFiber *f);
void ergo_join_release(ErgoFiber *f);
void ergo_detach(ErgoFiber *f);
/* Parks until a wake; a wake that came first is kept (one permit). */
void ergo_park(void);
/* Wakes f, from a fiber or from any other thread. */
void ergo_wake(ErgoFiber *f);
/* Called on a fiber that is about to park (its permit was empty): the
   actor layer starts another drainer when a running actor blocks while
   others wait for one (actor.c). NULL until an actor is spawned. */
extern _Atomic(void (*)(ErgoFiber *f)) ergo_sched_park_hook;
void ergo_yield(void);
ErgoFiber *ergo_fiber_self(void);
/* Doubles the running fiber's writable stack in place, toward its slot's
   low end, and lowers its stack limit to match: 0; -1 when the fiber's
   stack is whole already (its slot's low end, Main's region, no fiber:
   an overflow); -2 when the kernel refuses the pages (RLIMIT_DATA). */
int ergo_fiber_stack_grow(void);
uint64_t ergo_fiber_id(const ErgoFiber *f);
/* Reductions the running fiber has used. */
uint64_t ergo_fiber_steps_used(void);

/* ---- I/O and timers (the reactor: io_uring on Linux, kqueue on macOS) ----
   Each call runs on a fiber, which parks until the operation's completion
   is reaped on its worker; res is the kernel's (a negated errno on
   failure). A stop that finds the fiber waiting cancels the operation;
   the wait ends once the kernel is done with it, so its buffer is not
   touched after the call returns: status ERGO_IO_CANCELED (res -ECANCELED,
   or the operation's own when it completed before the cancel reached the
   kernel), or ERGO_IO_OK when it completed before the stop's request was
   drained. A stopped fiber starts no operation (ERGO_IO_CANCELED at once).
   ERGO_IO_UNSUPPORTED: no reactor on this host. */
enum { ERGO_IO_OK = 0, ERGO_IO_CANCELED = 1, ERGO_IO_UNSUPPORTED = 2 };

typedef struct ErgoIoResult {
    int64_t res;
    uint32_t status;
    uint32_t _pad;
} ErgoIoResult;

/* off -1: the file's position (pipes and sockets). */
ErgoIoResult ergo_io_read(int32_t fd, void *buf, uint32_t len, int64_t off);
ErgoIoResult ergo_io_write(int32_t fd, const void *buf, uint32_t len, int64_t off);
/* addr and addrlen as accept4's (struct sockaddr *, socklen_t *), may be NULL. */
ErgoIoResult ergo_io_accept(int32_t fd, void *addr, void *addrlen, int32_t flags);
ErgoIoResult ergo_io_connect(int32_t fd, const void *addr, uint32_t addrlen);
ErgoIoResult ergo_io_close(int32_t fd);
ErgoIoResult ergo_io_openat(int32_t dirfd, const char *path, int32_t flags, uint32_t mode);
/* statxbuf a struct statx (Linux); on macOS a struct stat, mask unused. */
ErgoIoResult ergo_io_statx(int32_t dirfd, const char *path, int32_t flags, uint32_t mask, void *statxbuf);
ErgoIoResult ergo_io_fsync(int32_t fd);
/* msg a struct msghdr: SCM_RIGHTS passes descriptors. */
ErgoIoResult ergo_io_sendmsg(int32_t fd, const void *msg, int32_t flags);
ErgoIoResult ergo_io_recvmsg(int32_t fd, void *msg, int32_t flags);
/* The kernel's own timeout operation; res 0 when it expires. */
ErgoIoResult ergo_io_timeout(uint64_t ns);
/* Waits until fd (an epoll descriptor too) has one of events (poll(2)'s
   bits), an error or a hangup: res is the bits it has. Linux only:
   the macOS reactor has no such operation. */
ErgoIoResult ergo_io_poll(int32_t fd, uint32_t events);

/* The scheduler's clock: CLOCK_MONOTONIC in nanoseconds, the virtual
   clock in the deterministic mode. */
uint64_t ergo_now(void);
/* Parks until ergo_now() >= t: the worker's timer heap; status
   ERGO_IO_CANCELED when the fiber is stopped first. */
ErgoIoResult ergo_sleep_until(uint64_t t);
ErgoIoResult ergo_sleep(uint64_t ns);
/* A timer that holds no fiber (an actor's After, NB-5A r5): called on a
   fiber or from another timer's fire, it runs fire(op, true) on this
   worker's thread, outside any fiber, once ergo_now() >= t; fire must not
   park, but may spawn. A timer still pending when the scheduler ends, and
   one that was disarmed, gets fire(op, false) instead: fire is called
   once. Until then the timer counts as work ahead, so a run whose every
   fiber waits is no deadlock yet. op is the caller's memory, untouched by
   the scheduler after fire is called. */
struct ErgoIoOp;
void ergo_timer_arm(struct ErgoIoOp *op, uint64_t t, void (*fire)(struct ErgoIoOp *op, bool fired));
/* Takes back a timer ergo_timer_arm armed, from a fiber or a timer's
   fire: true when it had not fired, and then fire(op, true) is never
   called; false when it fired, was disarmed, or was never armed. On the
   worker that armed it fire(op, false) has run when this returns true;
   on another it runs later, on the arming worker's thread, whose heap no
   other thread touches. The caller holds op's memory over the call. */
bool ergo_timer_disarm(struct ErgoIoOp *op);
/* An idle timer (a testing.VirtualClock's settle): as ergo_timer_arm's,
   but it fires at quiescence, once no fiber of the run is ready, running
   or in an operation's wait on any worker, never while one could go on;
   the worker that sees it runs fire(op, true), outside any fiber. In the
   deterministic mode it is a timer due one tick on, which that finder
   fires only with no fiber ready and no operation pending. */
void ergo_timer_arm_idle(struct ErgoIoOp *op, void (*fire)(struct ErgoIoOp *op, bool fired));
/* Takes an idle timer that has not fired off the run, from a fiber: true
   when it did (fire is then never called), false when it is not armed
   there (it fires, or fired; and always in the deterministic mode). */
bool ergo_timer_disarm_idle(struct ErgoIoOp *op);

/* I1: marks f stopped and cancels the wait it is in, if any (its wait
   returns ERGO_IO_CANCELED); f unwinds and ends with ERGO_FIBER_STOPPED. */
void ergo_fiber_stop(ErgoFiber *f);
/* The running fiber, read afresh (a fiber migrates between threads). */
ErgoFiber *ergo_fiber_current(void);
/* An unmasked stop of the running fiber. */
bool ergo_fiber_stopping(void);
/* I2: a masked fiber records a stop and does not observe it; its waits
   are not cancelled. Masks nest. */
void ergo_mask(void);
void ergo_unmask(void);

/* The slow path of the reduction counter (C ABI; clobbers the caller-saved
   registers), and ergo_steps_trap, its entry for lowered code, which keeps
   every general and SSE register. */
void ergo_steps_slow(void);
void ergo_steps_trap(void);
/* The stack check's target: the fiber ends with StackOverflow. */
_Noreturn void ergo_stack_trap(void);

/* One counted reduction from C, as the lowered pair does it. On x86_64 it
   is the pair itself (initial-exec, so it also links into a shared
   library), so no address of the thread-local block outlives a yield that
   moves the fiber to another thread; the call skips the red zone. */
static inline void ergo_step(void) {
#if defined(__x86_64__) && defined(ERGO_FREESTANDING)
    __asm__ volatile(
        "subq $1, " ERGO_STEPS_OPERAND "\n\t"
        "jns 1f\n\t"
        "leaq -128(%%rsp), %%rsp\n\t"
        "call ergo_steps_trap\n\t"
        "leaq 128(%%rsp), %%rsp\n"
        "1:"
        :
        :
        : "memory", "cc");
#elif defined(__x86_64__) && defined(__linux__)
    uint64_t off;
    __asm__ volatile(
        "movq ergo_sched_tls@gottpoff(%%rip), %0\n\t"
        "subq $1, %%fs:(%0)\n\t"
        "jns 1f\n\t"
        "leaq -128(%%rsp), %%rsp\n\t"
        "call ergo_steps_trap\n\t"
        "leaq 128(%%rsp), %%rsp\n"
        "1:"
        : "=&r"(off)
        :
        : "memory", "cc");
#else
    if (--ergo_sched_tls.steps_remaining < 0) {
        ergo_steps_slow();
    }
#endif
}

#ifdef __cplusplus
}
#endif

#endif /* ERGO_SCHED_H */
