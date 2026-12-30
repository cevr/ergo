#ifndef ERGO_FIBER_H
#define ERGO_FIBER_H

/* Internal to the scheduler: the fiber record, the stack pool and the
   context switch (fiber.c), shared with sched.c. */


#include "sched.h"

/* GCC names the sanitizers by macro; clang (macOS's cc) by __has_feature,
   and some clang releases define no __SANITIZE_THREAD__: without this the
   macOS TSan build told TSan of no fiber switch, so every fiber ran on its
   worker's TSan state and that shadow stack overflowed (NB-5A r6). */
#if defined(__SANITIZE_ADDRESS__)
#define ERGO_ASAN 1
#endif
#if defined(__has_feature)
#if __has_feature(address_sanitizer) && !defined(ERGO_ASAN)
#define ERGO_ASAN 1
#endif
#endif
/* ERGO_TSAN is ergo_rt.h's (ergo_rc.c reads it too). */

typedef struct ErgoSched ErgoSched;

enum {
    ERGO_FIBER_QUEUED = 0,
    ERGO_FIBER_RUNNING = 1,
    ERGO_FIBER_PARKED = 2,
    ERGO_FIBER_ENDED = 3
};

/* ErgoFiber.joiner: no joiner yet, detached, ended; else the joining fiber. */
enum {
    ERGO_JOIN_NONE = 0,
    ERGO_JOIN_DETACHED = 1,
    ERGO_JOIN_ENDED = 2
};

/* The words of the record that the scope layer owns (scope.c's task). */
enum { ERGO_FIBER_EXT_WORDS = 48 };

/* The record sits at the top of its stack slot, so a fiber parked at depth
   1 commits one page. */
struct ErgoFiber {
    void *sp;
    ErgoFiberFn fn;
    void *arg;
    ErgoSched *sched;
    ErgoWorker *worker;
    ErgoFiber *next;
    _Atomic uint32_t state;
    _Atomic uint32_t permit;
    _Atomic uintptr_t joiner;
    uint64_t id;
    int64_t steps_saved;
    int64_t granted;
    uint64_t steps_used;
    uint64_t steps_limit;
    ErgoFiberResult result;
    uint8_t *slot;
    /* The low end of the slot's readable and writable part: the stack
       limit sits the margin above it, and ergo_fiber_stack_grow lowers it
       toward slot. The slot itself on a pool that does not grow. */
    uint8_t *stack_lo;
    void *tsan_fiber;
    /* The reactor: the wait a stop cancels (models/sched, IoDesign). */
    _Atomic uint32_t stop;
    _Atomic uint32_t wait_state;
    struct ErgoIoOp *wait_op;
    ErgoWorker *wait_owner;
    ErgoFiber *stop_next;
    /* Masked regions the fiber is in (I2): a stop is recorded and not
       observed, and its wait is not cancelled. Written by the fiber. */
    _Atomic uint32_t mask;
    uint32_t _mask_pad;
    /* The task record of the scope layer (scope.c), in the first page. */
    uint64_t ext[ERGO_FIBER_EXT_WORDS];
};

/* Stacks: slots of `reserve` bytes carved from regions mapped with
   MAP_NORESERVE, so the kernel commits a page only when it is touched;
   no guard mapping per stack (the prologue limit compare catches an
   overflow). Regions double from 16 slots up to 4096, so 100,000 slots
   take 31 mappings. A slot given back past a worker's cache releases every
   page but its top one.

   A pool whose commit is below its reserve grows its stacks in place, as
   Go's goroutines grow: its regions are reserved untouchable (PROT_NONE,
   outside RLIMIT_DATA), a slot's top commit bytes are made writable when
   it is first taken, and ergo_fiber_stack_grow doubles a running fiber's
   writable part toward its slot's low end; a slot given back loses what
   it grew. So under a data bound a live task costs what its stack holds,
   not its reserve. Regions are taken slot by slot (bump), so a slot is
   touched only when a fiber first takes it. */
typedef struct ErgoStackPool {
    ErgoLock mu;
    size_t reserve;
    /* The writable top of a slot when it is taken: reserve when the pool
       does not grow. */
    size_t commit;
    uint8_t *free_list;
    /* The next slot of the newest region no fiber has taken, and how many
       of them are left. */
    uint8_t *bump;
    uint64_t bump_left;
    uint8_t *regions[64];
    size_t region_bytes[64];
    uint32_t nregions;
    uint64_t slots;
} ErgoStackPool;

enum {
    ERGO_SLOT_CACHE = 32,
    ERGO_REGION_FIRST_SLOTS = 16,
    ERGO_REGION_MAX_SLOTS = 4096
};

typedef struct ErgoSlotCache {
    uint8_t *slots[ERGO_SLOT_CACHE];
    uint32_t n;
} ErgoSlotCache;

/* commit 0: reserve (the pool does not grow); else a power of two of at
   least 64 KiB, at most reserve. */
int ergo_stack_pool_init(ErgoStackPool *p, size_t reserve, size_t commit);
void ergo_stack_pool_destroy(ErgoStackPool *p);
/* A slot whose top commit bytes are writable; NULL when none can be. */
uint8_t *ergo_slot_get(ErgoStackPool *p, ErgoSlotCache *c);
/* Gives back slot, writable from lo up (its fiber's stack_lo). */
void ergo_slot_put(ErgoStackPool *p, ErgoSlotCache *c, uint8_t *slot, uint8_t *lo);
/* Gives a cache's slots back to the pool. */
void ergo_slot_drain(ErgoStackPool *p, ErgoSlotCache *c);

/* The fiber record of a slot, at its top, 64-byte aligned. */
ErgoFiber *ergo_slot_fiber(const ErgoStackPool *p, uint8_t *slot);
/* The fiber record of a stack the pool does not own (low end, size), at
   its top as a slot's is. */
ErgoFiber *ergo_region_fiber(uint8_t *low, size_t size);

/* Saves the callee-saved registers on the current stack, stores its
   stack pointer in *save and resumes the context whose stack pointer is to. */
void ergo_ctx_switch(void **save, void *to);
/* The first frame of f's context on its stack, below its record: the
   switch to it enters ergo_fiber_main(f). */
void *ergo_ctx_init(ErgoFiber *f);
_Noreturn void ergo_fiber_main(ErgoFiber *f);

/* ---- The reactor (NB-5A r2) ---- */

/* ErgoFiber.wait_state (models/sched, IoDesign): no wait; waiting (a stop
   may claim it); claimed by a stop whose request is in the owner's inbox;
   drained (the cancel is in the kernel). */
enum {
    ERGO_WAIT_NONE = 0,
    ERGO_WAIT_ON = 1,
    ERGO_WAIT_CLAIMED = 2,
    ERGO_WAIT_DRAINED = 3
};

typedef enum ErgoOpKind {
    ERGO_OP_READ = 1,
    ERGO_OP_WRITE,
    ERGO_OP_ACCEPT,
    ERGO_OP_CONNECT,
    ERGO_OP_CLOSE,
    ERGO_OP_OPENAT,
    ERGO_OP_STATX,
    ERGO_OP_FSYNC,
    ERGO_OP_SENDMSG,
    ERGO_OP_RECVMSG,
    ERGO_OP_TIMEOUT,
    ERGO_OP_POLL,
    ERGO_OP_SLEEP,
    /* A timer that holds no fiber (ergo_timer_arm): fire runs on the
       worker's thread. */
    ERGO_OP_TIMER_FN
} ErgoOpKind;

/* One operation, on its fiber's stack while the fiber waits on it. */
typedef struct ErgoIoOp {
    uint32_t kind;
    int32_t fd;
    uint32_t len;
    int32_t flags;
    uint32_t mode;
    void *buf;
    const void *addr;
    void *addr2;
    uint64_t off;
    int64_t ts[2];
    ErgoFiber *fiber;
    ErgoWorker *owner;
    int64_t res;
    bool completed;
    bool cancel_sent;
    _Atomic uint32_t woken;
    uint32_t heap_index;
    struct ErgoIoOp *next;
    /* ERGO_OP_TIMER_FN only. timer_state (testdata/tla/TimerDisarm): it
       leaves armed once, claimed by the fire or by one disarm. */
    void (*fire)(struct ErgoIoOp *op, bool fired);
    _Atomic uint32_t timer_state;
} ErgoIoOp;

/* ErgoIoOp.timer_state: never armed; in its worker's heap; claimed by its
   fire (or ended with the scheduler); claimed by a disarm. */
enum {
    ERGO_TIMER_NONE = 0,
    ERGO_TIMER_ARMED = 1,
    ERGO_TIMER_FIRED = 2,
    ERGO_TIMER_DISARMED = 3
};

/* A reactor: the kernel half of a worker's waits, behind one interface
   (io_linux_uring.c, io_darwin_kqueue.c, io_fake.c for the deterministic
   mode). Every call but kick runs on the owning worker's thread; a
   completion calls ergo_op_complete there. */
typedef struct ErgoReactorOps {
    const char *name;
    /* 0, or a negated errno: the reactor cannot run here. */
    int (*init)(ErgoWorker *w, void **state);
    void (*destroy)(void *state);
    /* Queues op; its completion comes later, through poll or wait. */
    void (*submit)(void *state, ErgoIoOp *op);
    /* Asks the kernel to end op; its completion still comes. */
    void (*cancel)(void *state, ErgoIoOp *op);
    /* Submits what is queued when force or enough is, and reaps every
       completion; true when one was reaped. */
    bool (*poll)(void *state, bool force);
    /* A completion waits to be reaped (no system call). */
    bool (*ready)(void *state);
    /* Submits and sleeps until a completion, a kick or timeout_ns
       (negative: no timeout), then reaps. */
    void (*wait)(void *state, int64_t timeout_ns);
    /* Ends the owner's wait; from any thread. */
    void (*kick)(void *state);
    /* System calls this reactor made, for the receipt. */
    uint64_t (*syscalls)(void *state);
} ErgoReactorOps;

extern const ErgoReactorOps ergo_reactor_uring;
extern const ErgoReactorOps ergo_reactor_kqueue;
extern const ErgoReactorOps ergo_reactor_fake;
/* Linux without io_uring: every operation ERGO_IO_UNSUPPORTED. */
extern const ErgoReactorOps ergo_reactor_none;

/* A fiber made and not yet started: the caller fills its ext area, then
   starts it (scope.c). */
ErgoFiber *ergo_fiber_create(ErgoFiberFn fn, void *arg);
void ergo_fiber_start(ErgoFiber *f);

/* The platform's reactor. */
const ErgoReactorOps *ergo_reactor_native(void);

/* Called by a reactor, on the owner's thread, with the kernel's result. */
void ergo_op_complete(ErgoWorker *w, ErgoIoOp *op, int64_t res);

/* The fake reactor's ops not yet completed, and the completion of the
   i-th (deterministic mode): the hook's scripted result, or -ECANCELED
   when its cancel was sent. */
uint32_t ergo_fake_pending(void *state);
ErgoIoOp *ergo_fake_take(void *state, uint32_t i);

#endif /* ERGO_FIBER_H */
