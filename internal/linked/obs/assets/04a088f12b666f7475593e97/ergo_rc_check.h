/* ergo_rc_check.h: what ergo_rc.c (count) and ergo_rc_alloc.c (making a
   block) share of a block's layout: a wide block's two words, and the
   checked build's owner record before them. Private to those two files. */
#ifndef ERGO_RC_CHECK_H
#define ERGO_RC_CHECK_H

#include "ergo_rt.h"

/* A wide block's capacity and size words, right before its header. */
static inline uint64_t *rc_wide_words(const ErgoRCHeader *hdr) {
    return ((uint64_t *)(uintptr_t)hdr) - 2;
}

#if defined(ERGO_RC_CHECK) && !defined(__APPLE__)
/* The checked build (-DERGO_RC_CHECK; the ASan twins): a cell that is not
   shared is one fiber's. Each heap cell carries, in 32 bytes before its
   header (before a wide block's two words), the fiber that owns it (its
   record, id and scheduler); a dup or
   drop of a cell that is not shared, on another fiber, while its owner
   has not ended, traps with a message naming the cell. Fibers move
   between workers, so two fibers that both run may count it at once: it
   must be shared before it crosses (a capture, a message). After its
   owner ended, the cell moved (a task's result, read by its joiner after
   the join): the fiber that touches it takes it. A count of 1 proves no
   move (a borrowed reference touches it too); the owner's end does.
   Outside a fiber (before or after ergo_sched_run, or a program with no
   scheduler) nothing is checked, nor a cell allocated there; on macOS neither (no weak undefined
   symbols). Release builds have none of it. */
#include "fiber.h"

#pragma weak ergo_fiber_current

enum { RC_PREFIX = 32u };

typedef struct RcOwner {
    _Atomic(ErgoFiber *) fiber;
    uint64_t id;
    ErgoSched *sched;
    uint64_t pad;
} RcOwner;

static inline ErgoFiber *rc_fiber(void) {
    return ergo_fiber_current != NULL ? ergo_fiber_current() : NULL;
}

/* Before the wide words, when the block has them (ergo_rt.h). */
static inline RcOwner *rc_owner(ErgoRCHeader *hdr) {
    if ((hdr->flags & ERGO_RC_FLAG_WIDE) != 0) {
        return (RcOwner *)((uint8_t *)rc_wide_words(hdr) - RC_PREFIX);
    }
    return (RcOwner *)((uint8_t *)hdr - RC_PREFIX);
}

static inline void rc_own(ErgoRCHeader *hdr, ErgoFiber *f) {
    RcOwner *o = rc_owner(hdr);
    o->id = f != NULL ? f->id : 0u;
    o->sched = f != NULL ? f->sched : NULL;
    atomic_store_explicit(&o->fiber, f, memory_order_relaxed);
}

/* The owner runs still: same scheduler run (its stacks are mapped), the
   same fiber in its record (not a later one in the slot), not ended. */
static inline bool rc_owner_runs(const RcOwner *o, ErgoFiber *owner, ErgoFiber *me) {
    return o->sched == me->sched && owner->id == o->id &&
           atomic_load_explicit(&owner->state, memory_order_acquire) != ERGO_FIBER_ENDED;
}

static inline void rc_hex(char *b, uint64_t v) {
    for (int i = 0; i < 16; i++) {
        uint32_t d = (uint32_t)(v >> (60 - 4 * i)) & 15u;
        b[i] = (char)(d < 10u ? '0' + d : 'a' + d - 10u);
    }
}

static inline void rc_check(ErgoRCHeader *hdr, const char *op) {
    ErgoFiber *me = rc_fiber();
    if (me == NULL) {
        return;
    }
    RcOwner *o = rc_owner(hdr);
    ErgoFiber *owner = atomic_load_explicit(&o->fiber, memory_order_relaxed);
    if (owner == NULL || owner == me) {
        return;
    }
    if (!rc_owner_runs(o, owner, me)) {
        rc_own(hdr, me);
        return;
    }
    char m[160];
    int n = 0;
    const char *a = "ergo_rc: cell 0x";
    while (*a != '\0') {
        m[n++] = *a++;
    }
    rc_hex(m + n, (uint64_t)(uintptr_t)(hdr + 1));
    n += 16;
    a = " type ";
    while (*a != '\0') {
        m[n++] = *a++;
    }
    rc_hex(m + n, hdr->type_tag);
    n += 16;
    m[n++] = ' ';
    while (*op != '\0') {
        m[n++] = *op++;
    }
    a = " on another fiber than its owner, and not shared (ERGO_RC_FLAG_SHARED)\n";
    while (*a != '\0') {
        m[n++] = *a++;
    }
    (void)ergo_sys_write(2, m, (size_t)n);
    __builtin_trap();
}
#define RC_CHECK(hdr, op) rc_check((hdr), (op))
#define RC_BASE(hdr) ((void *)rc_owner(hdr))
#else
enum { RC_PREFIX = 0u };
#define RC_CHECK(hdr, op) ((void)0)
#define RC_BASE(hdr) ((void *)(hdr))
#endif

#endif
