/* ergo_ref.c: sync.Ref[T], one value of T that tasks share (std/sync,
   runtime/v1/sync.go). A Ref is a handle (mir KHandle): the address of a
   counted cell (ergo_rc_alloc) whose every copy is the same cell, so the
   cell carries ERGO_RC_FLAG_SHARED. Its payload is the hold (its word and
   the line of its waiters, under a short lock), the poisoned bit, T's
   descriptor and then T's bytes at REF_VAL.

   A use of the Ref holds it: Get and Set for their copy, Update and
   Modify while their function runs. That function is the program's: it
   gives way at its quantum and may wait, so another task finds the Ref
   held. That task waits in line, oldest first, on its own fiber's stack,
   and parks (ref_wait), so its worker runs the holder on; the holder's
   release gives the Ref to the line's first and wakes it (ref_pass). No
   lock is held across the function: r->lock guards the line alone. A stop
   does not take a waiter out of the line (Go's Lock is not interruptible):
   it runs its operation and takes the stop at its next point. A wait that
   nothing can end is the run's deadlock: the scheduler's all-asleep report
   on a fiber, the same report here off one. testdata/tla/RefWait.tla is
   the model.

   T crosses by address: the runtime knows T only by its descriptor, so a
   value going in (init, Set's v) is read at a pointer and borrowed (the
   cell dups what it keeps), and a value coming out (Get's) is written at
   a pointer and owned by the caller (dup'd). Update and Modify call an
   Ergo closure with the Ref held, through ergo_call_closure1: f takes
   the held value over (the cell gives it up) and the cell keeps what f
   returns. What the cell holds is marked shared (ergo_desc_share): any
   task may Get it.

   A stop is not a defect (REF-MASK): f runs with the caller's environment
   and its lowerings check a stop at their interruption points, so Update
   and Modify mask the running fiber across the hold and f; a stop requested
   meanwhile stays pending and is observed at the caller's next point
   after the operation. A defect in f poisons the cell: the bit is set
   before f runs and cleared only on normal return; a C exit cleanup
   closure registered through ergo_on_exit releases the Ref (and frees
   any heap pair in Modify) so a sibling or supervisor never deadlocks, leaving
   r->poisoned = 1. Every later operation of a poisoned cell raises the
   exact text of Go's refPoisoned (runtime/v1/sync.go). */

#include "ergo_rt.h"
#include "ergo_os.h"

typedef struct ErgoFiber ErgoFiber;
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);
__attribute__((weak)) void ergo_mask(void);
__attribute__((weak)) void ergo_unmask(void);
__attribute__((weak)) void ergo_park(void);
__attribute__((weak)) void ergo_wake(ErgoFiber *f);

/* The hold's word: free, held with no one waiting, held with a line. It
   is REF_LINE exactly while the line is not empty; only a task that holds
   r->lock makes it REF_LINE or changes it from REF_LINE. */
enum { REF_FREE = 0, REF_HELD = 1, REF_LINE = 2 };

/* A task waiting for the Ref, on its fiber's stack. granted is 1 once a
   release gave it the Ref (and took it out of the line). */
typedef struct RefWaiter {
    ErgoFiber *fiber;
    struct RefWaiter *next;
    uint32_t granted;
} RefWaiter;

/* Every handle cell's payload starts with the routine that drops what the
   cell holds, so one call drops any handle (ergo_handle_drop). */
typedef struct ErgoRef {
    ErgoDropFn drop;
    ErgoLock lock;
    _Atomic uint32_t hold;
    uint32_t poisoned;
    const ErgoTypeDesc *desc;
    RefWaiter *first;
    RefWaiter *last;
} ErgoRef;

/* The byte of the payload T's value starts at: past the fields, 16-aligned. */
#define REF_VAL ((sizeof(ErgoRef) + 15u) & ~(size_t)15u)

static uint8_t *ref_val(ErgoRef *r) { return (uint8_t *)r + REF_VAL; }

static void ref_copy(uint8_t *to, const uint8_t *from, uint64_t n) {
    for (uint64_t i = 0; i < n; i++) {
        to[i] = from[i];
    }
}

/* runtime/v1/sync.go's refPoisoned, with the Go route's panic prefix. */
static const char ref_poisoned_text[] = "panic: sync.Ref is poisoned: a defect in an earlier Update or Modify may have left its value half written\n";

_Noreturn static void ref_poisoned_raise(void) {
    ergo_exit_defect((const uint8_t *)ref_poisoned_text, (int64_t)(sizeof(ref_poisoned_text) - 1u));
}

/* Masks the running fiber for an Update or Modify; 1 when it masked.
   Off a fiber (the single-task runtime's tests) there is nothing to mask. */
static uint32_t ref_mask_begin(void) {
    if (ergo_mask != NULL && ergo_fiber_self != NULL && ergo_fiber_self() != NULL) {
        ergo_mask();
        return 1u;
    }
    return 0u;
}

static void ref_mask_end(uint32_t masked) {
    if (masked != 0u && ergo_unmask != NULL) {
        ergo_unmask();
    }
}

/* The Ref is held and nothing runs beside this caller (no fiber): its
   holder is the caller's own Update or Modify. Go's fatal error, as the
   scheduler's all_asleep reports it: after the held output, and no exit
   action runs. */
_Noreturn __attribute__((noinline, cold)) static void ref_deadlock(void) {
    static const char text[] = "fatal error: all goroutines are asleep - deadlock!\n";
    (void)ergo_write(2, (const uint8_t *)text, (int64_t)(sizeof(text) - 1u));
    ergo_sys_exit(2);
}

/* Takes the Ref when a release freed it meanwhile (1), else says that a
   task waits (0). r->lock is held. */
static int ref_take_or_line(ErgoRef *r) {
    for (;;) {
        uint32_t w = REF_FREE;
        if (atomic_compare_exchange_strong_explicit(&r->hold, &w, REF_HELD, memory_order_acquire, memory_order_relaxed)) {
            return 1;
        }
        if (w == REF_LINE || atomic_compare_exchange_strong_explicit(&r->hold, &w, REF_LINE, memory_order_relaxed, memory_order_relaxed)) {
            return 0;
        }
    }
}

/* Another use holds the Ref: joins the line's end and parks the fiber
   until a release grants the Ref. A wake may be an older one or a stop's,
   so granted is read again, under the lock: the releaser wakes under it,
   so this frame outlives that wake. */
__attribute__((noinline, cold)) static void ref_wait(ErgoRef *r, uint32_t locks) {
    ErgoFiber *f = ergo_fiber_self != NULL ? ergo_fiber_self() : NULL;
    if (f == NULL) {
        if (locks == 0u) {
            ref_poisoned_raise();
        }
        ref_deadlock();
    }
    ergo_lock(&r->lock);
    if (ref_take_or_line(r)) {
        ergo_unlock(&r->lock);
        return;
    }
    RefWaiter me = { f, NULL, 0u };
    if (r->last != NULL) {
        r->last->next = &me;
    } else {
        r->first = &me;
    }
    r->last = &me;
    while (me.granted == 0u) {
        ergo_unlock(&r->lock);
        ergo_park();
        ergo_lock(&r->lock);
    }
    ergo_unlock(&r->lock);
}

/* Holds r. locks is 0 for a Get or Set: off a fiber Go's take no lock (no
   task was started: rt.Alone, runtime/v1/sync.go), so inside the Ref's own
   Update or Modify they read the poison its call set and raise it. */
static inline void ref_hold(ErgoRef *r, uint32_t locks) {
    uint32_t w = REF_FREE;
    if (!atomic_compare_exchange_strong_explicit(&r->hold, &w, REF_HELD, memory_order_acquire, memory_order_relaxed)) {
        ref_wait(r, locks);
    }
}

/* Gives the held Ref to the line's first and wakes it: the Ref is never
   free in between, so no later use goes ahead of the line. */
__attribute__((noinline, cold)) static void ref_pass(ErgoRef *r) {
    ergo_lock(&r->lock);
    RefWaiter *w = r->first;
    r->first = w->next;
    if (r->first == NULL) {
        r->last = NULL;
        atomic_store_explicit(&r->hold, REF_HELD, memory_order_relaxed);
    }
    w->granted = 1u;
    ergo_wake(w->fiber);
    ergo_unlock(&r->lock);
}

static inline void ref_release(ErgoRef *r) {
    uint32_t w = REF_HELD;
    if (!atomic_compare_exchange_strong_explicit(&r->hold, &w, REF_FREE, memory_order_release, memory_order_relaxed)) {
        ref_pass(r);
    }
}

/* A stack guard registered as an ErgoExits action: on normal leave it
   runs once (the cell cleared poisoned just before leave), and on a
   defect's unwinding it runs with poisoned still 1. Either way it releases
   the Ref, the Modify pair and the mask, so no operation of the cell can
   deadlock after a defect in f. */
typedef struct RefGuard {
    ErgoRef *ref;
    uint8_t *pair;
    uint32_t masked;
} RefGuard;

typedef struct RefGuardClosure {
    void *thunk;
    int64_t (*boxed)(void *clo, const void *arg, void *out);
    const void *desc;
    RefGuard *guard;
} RefGuardClosure;

typedef struct RefGuardCell {
    ErgoRCHeader hdr;
    RefGuardClosure clo;
} RefGuardCell;

static int64_t ref_guard_run(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    RefGuard *g = ((RefGuardClosure *)clo)->guard;
    ref_mask_end(g->masked);
    if (g->pair != NULL) {
        ergo_free(g->pair);
    }
    ref_release(g->ref);
    return 0;
}

static void ref_guard_begin(RefGuardCell *cell, RefGuard *g, ErgoRef *r, uint8_t *pair, uint32_t masked) {
    g->ref = r;
    g->pair = pair;
    g->masked = masked;
    cell->hdr = (ErgoRCHeader)ERGO_RC_STATIC_HEADER(sizeof(RefGuardClosure), 0u);
    cell->clo.thunk = NULL;
    cell->clo.boxed = ref_guard_run;
    cell->clo.desc = NULL;
    cell->clo.guard = g;
    ergo_exit_enter();
    ergo_on_exit(&cell->clo);
}

/* Holds r and raises Go's poisoned defect when a defect poisoned it. */
static ErgoRef *ref_enter(void *ref, uint32_t locks, uint32_t masked) {
    ErgoRef *r = (ErgoRef *)ref;
    ref_hold(r, locks);
    if (r->poisoned != 0u) {
        ref_release(r);
        ref_mask_end(masked);
        ref_poisoned_raise();
    }
    return r;
}

void *ergo_ref_new(const ErgoTypeDesc *desc, const void *init) {
    ErgoRef *r = (ErgoRef *)ergo_rc_alloc((uint64_t)REF_VAL + desc->size, 0u, ERGO_RC_FLAG_SHARED);
    r->drop = ergo_ref_drop_payload;
    ergo_lock_init(&r->lock);
    atomic_init(&r->hold, REF_FREE);
    r->first = NULL;
    r->last = NULL;
    r->poisoned = 0u;
    r->desc = desc;
    ref_copy(ref_val(r), (const uint8_t *)init, desc->size);
    ergo_desc_dup(desc, ref_val(r));
    (void)ergo_desc_share(desc, ref_val(r));
    return r;
}

void ergo_ref_get(void *out, void *ref) {
    ErgoRef *r = ref_enter(ref, 0u, 0u);
    ref_copy((uint8_t *)out, ref_val(r), r->desc->size);
    ergo_desc_dup(r->desc, out);
    ref_release(r);
}

void ergo_ref_set(void *ref, const void *v) {
    ErgoRef *r = ref_enter(ref, 0u, 0u);
    ergo_desc_drop(r->desc, ref_val(r));
    ref_copy(ref_val(r), (const uint8_t *)v, r->desc->size);
    ergo_desc_dup(r->desc, ref_val(r));
    (void)ergo_desc_share(r->desc, ref_val(r));
    ref_release(r);
}

void ergo_ref_update(void *ref, void *clo) {
    uint32_t masked = ref_mask_begin();
    ErgoRef *r = ref_enter(ref, 1u, masked);
    RefGuard g;
    RefGuardCell cell;
    ref_guard_begin(&cell, &g, r, NULL, masked);
    r->poisoned = 1u;
    ergo_call_closure1(clo, ref_val(r), ref_val(r));
    (void)ergo_desc_share(r->desc, ref_val(r));
    r->poisoned = 0u;
    ergo_exit_leave();
}

/* Inline result-pair buffer in ergo_ref_modify's C frame: keeps pairs up
   to 1024 bytes off the heap (covering every concrete sync.Modify pair in
   std/ and compiler/, measured max 576 B) while keeping the frame growth
   under 2% of ERGO_STACK_MARGIN (64 KiB) and under one 4 KiB guard page.
   Larger pairs fall back to ergo_alloc and are freed in ref_guard_run. */
enum { ERGO_REF_MODIFY_INLINE_MAX = 1024u };

void ergo_ref_modify(void *out, void *ref, void *clo, uint64_t r_size, uint64_t t_off, uint64_t pair_size) {
    uint32_t masked = ref_mask_begin();
    ErgoRef *r = ref_enter(ref, 1u, masked);
    _Alignas(16) uint8_t inline_pair[ERGO_REF_MODIFY_INLINE_MAX];
    uint8_t *heap_pair = NULL;
    uint8_t *pair = inline_pair;
    if (pair_size > (uint64_t)sizeof(inline_pair)) {
        heap_pair = (uint8_t *)ergo_alloc((size_t)pair_size);
        pair = heap_pair;
    }
    RefGuard g;
    RefGuardCell cell;
    ref_guard_begin(&cell, &g, r, heap_pair, masked);
    r->poisoned = 1u;
    ergo_call_closure1(clo, ref_val(r), pair);
    ref_copy(ref_val(r), pair + t_off, r->desc->size);
    (void)ergo_desc_share(r->desc, ref_val(r));
    r->poisoned = 0u;
    ref_copy((uint8_t *)out, pair, r_size);
    ergo_exit_leave();
}

void ergo_ref_drop_payload(void *ref) {
    ErgoRef *r = (ErgoRef *)ref;
    ergo_desc_drop(r->desc, ref_val(r));
    ergo_lock_destroy(&r->lock);
}

/* A closure is a cell (compiler/nb2/emit/call.ergo, its layout constants
   cloThunk, cloBoxed, cloDesc, cloCaps): word 0 its thunk, word 1
   (cloBoxed) its boxed entry, made for a closure of at most one own
   parameter: it takes the closure, the address of the argument (unused
   with none) and the address the value or failure is written at, and
   returns the failure tag (0 the value, i+1 failure i of the closure's
   failure set). */
typedef int64_t (*ErgoBoxedFn)(void *clo, const void *arg, void *out);

int64_t ergo_call_closure(void *clo, const void *arg, void *out) {
    ErgoBoxedFn f = ((ErgoBoxedFn *)clo)[1];
    return f(clo, arg, out);
}

void ergo_call_closure1(void *clo, const void *arg, void *out) { (void)ergo_call_closure(clo, arg, out); }
