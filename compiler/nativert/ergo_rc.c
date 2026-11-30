#include "ergo_rt.h"

/* The header's two forms (ergo_rt.h). A small block (payload under 4 GiB)
   keeps its size in payload_size and its capacity in the flags' upper
   bits. A wide one (ERGO_RC_FLAG_WIDE, set only when it was allocated
   with a payload of 4 GiB or more) holds ERGO_RC_WIDE_SIZE in
   payload_size and two words right before its header: its capacity, then
   its size. Only the cold paths look at them, so a small block costs what
   it did before the wide form (Lean 4's small and big objects). */

static uint64_t *rc_wide_words(const ErgoRCHeader *hdr) {
    return ((uint64_t *)(uintptr_t)hdr) - 2;
}

static uint32_t rc_header_cap(const ErgoRCHeader *hdr) {
    if ((hdr->flags & ERGO_RC_FLAG_STATIC) != 0 && (hdr->flags >> ERGO_RC_CAP_SHIFT) == 0u) {
        return hdr->payload_size;
    }
    uint32_t raw = hdr->flags >> ERGO_RC_CAP_SHIFT;
    if ((hdr->flags & ERGO_RC_FLAG_CAP_SHIFTED) != 0) {
        return raw << ERGO_RC_CAP_PAGE_SHIFT;
    }
    return raw;
}

static ErgoRCHeader *rc_hdr_mut(void *p) {
    return ((ErgoRCHeader *)p) - 1;
}

static const ErgoRCHeader *rc_hdr_const(const void *p) {
    return ((const ErgoRCHeader *)p) - 1;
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

static ErgoFiber *rc_fiber(void) {
    return ergo_fiber_current != NULL ? ergo_fiber_current() : NULL;
}

/* Before the wide words, when the block has them (ergo_rt.h). */
static RcOwner *rc_owner(ErgoRCHeader *hdr) {
    if ((hdr->flags & ERGO_RC_FLAG_WIDE) != 0) {
        return (RcOwner *)((uint8_t *)rc_wide_words(hdr) - RC_PREFIX);
    }
    return (RcOwner *)((uint8_t *)hdr - RC_PREFIX);
}

static void rc_own(ErgoRCHeader *hdr, ErgoFiber *f) {
    RcOwner *o = rc_owner(hdr);
    o->id = f != NULL ? f->id : 0u;
    o->sched = f != NULL ? f->sched : NULL;
    atomic_store_explicit(&o->fiber, f, memory_order_relaxed);
}

/* The owner runs still: same scheduler run (its stacks are mapped), the
   same fiber in its record (not a later one in the slot), not ended. */
static bool rc_owner_runs(const RcOwner *o, ErgoFiber *owner, ErgoFiber *me) {
    return o->sched == me->sched && owner->id == o->id &&
           atomic_load_explicit(&owner->state, memory_order_acquire) != ERGO_FIBER_ENDED;
}

static void rc_hex(char *b, uint64_t v) {
    for (int i = 0; i < 16; i++) {
        uint32_t d = (uint32_t)(v >> (60 - 4 * i)) & 15u;
        b[i] = (char)(d < 10u ? '0' + d : 'a' + d - 10u);
    }
}

static void rc_check(ErgoRCHeader *hdr, const char *op) {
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

/* A payload above ERGO_RC_CAP_MAX_EXACT: always the allocator's large
   path, whose memory is a fresh mapping and already zero, so only the
   header is written (a 4 GiB block touches its first page alone). A size
   the address space cannot hold is NULL, the caller's out-of-memory
   defect, never a size that wrapped. */
static __attribute__((noinline, cold)) void *rc_alloc_big(uint64_t n, uint32_t type_tag, uint32_t flags) {
    uint32_t masked = flags & ERGO_RC_USER_FLAGS_MASK;
    if (n > (uint64_t)INT64_MAX - 2u * sizeof(ErgoRCHeader) - RC_PREFIX) {
        return NULL;
    }
    ErgoRCHeader *hdr;
    if (n <= (uint64_t)ERGO_RC_WIDE_SIZE) {
        uint8_t *base = (uint8_t *)ergo_alloc(RC_PREFIX + sizeof(ErgoRCHeader) + (size_t)n);
        hdr = base == NULL ? NULL : (ErgoRCHeader *)(base + RC_PREFIX);
        if (hdr == NULL) {
            return NULL;
        }
        hdr->flags = masked | ERGO_RC_FLAG_CAP_SHIFTED | (((uint32_t)n >> ERGO_RC_CAP_PAGE_SHIFT) << ERGO_RC_CAP_SHIFT);
        hdr->payload_size = (uint32_t)n;
    } else {
        uint8_t *base = (uint8_t *)ergo_alloc(RC_PREFIX + 2u * sizeof(ErgoRCHeader) + (size_t)n);
        if (base == NULL) {
            return NULL;
        }
        hdr = (ErgoRCHeader *)(base + RC_PREFIX + sizeof(ErgoRCHeader));
        rc_wide_words(hdr)[0] = n;
        rc_wide_words(hdr)[1] = n;
        hdr->flags = masked | ERGO_RC_FLAG_WIDE;
        hdr->payload_size = ERGO_RC_WIDE_SIZE;
    }
    atomic_init(&hdr->rc, 1u);
#if defined(ERGO_RC_CHECK) && !defined(__APPLE__)
    rc_own(hdr, rc_fiber());
#endif
    hdr->type_tag = type_tag;
    return (void *)(hdr + 1);
}

void *ergo_rc_alloc(uint64_t payload_size, uint32_t type_tag, uint32_t flags) {
    if (payload_size > ERGO_RC_CAP_MAX_EXACT) {
        return rc_alloc_big(payload_size, type_tag, flags);
    }
    size_t total = sizeof(ErgoRCHeader) + (size_t)payload_size;
    uint8_t *base = (uint8_t *)ergo_alloc(RC_PREFIX + total);
    if (base == NULL) {
        return NULL;
    }
    ErgoRCHeader *hdr = (ErgoRCHeader *)(base + RC_PREFIX);
    __builtin_memset(hdr, 0, total);
    atomic_init(&hdr->rc, 1u);
    hdr->flags = (flags & ERGO_RC_USER_FLAGS_MASK) | ((uint32_t)payload_size << ERGO_RC_CAP_SHIFT);
    hdr->payload_size = (uint32_t)payload_size;
    hdr->type_tag = type_tag;
#if defined(ERGO_RC_CHECK) && !defined(__APPLE__)
    rc_own(hdr, rc_fiber());
#endif
    return (void *)(hdr + 1);
}

uint32_t ergo_rc_share(void *p) {
    if (p == NULL) {
        return 0u;
    }
    ErgoRCHeader *hdr = rc_hdr_mut(p);
    if ((hdr->flags & (ERGO_RC_FLAG_SHARED | ERGO_RC_FLAG_STATIC)) != 0) {
        return 0u;
    }
    hdr->flags |= ERGO_RC_FLAG_SHARED;
    return 1u;
}

void *ergo_rc_dup(void *p) {
    if (p == NULL) {
        return NULL;
    }
    ErgoRCHeader *hdr = rc_hdr_mut(p);
    if ((hdr->flags & ERGO_RC_FLAG_STATIC) != 0) {
        return p;
    }
    if ((hdr->flags & ERGO_RC_FLAG_SHARED) != 0) {
        atomic_fetch_add_explicit(&hdr->rc, 1u, memory_order_relaxed);
    } else {
        RC_CHECK(hdr, "dup");
        uint32_t cur = atomic_load_explicit(&hdr->rc, memory_order_relaxed);
        atomic_store_explicit(&hdr->rc, cur + 1u, memory_order_relaxed);
    }
    return p;
}

void ergo_rc_drop(void *p, ErgoDropFn drop_fn) {
    if (p == NULL) {
        return;
    }
    ErgoRCHeader *hdr = rc_hdr_mut(p);
    if ((hdr->flags & ERGO_RC_FLAG_STATIC) != 0) {
        return;
    }
    bool free_now = false;
    if ((hdr->flags & ERGO_RC_FLAG_SHARED) != 0) {
        uint32_t prev = atomic_fetch_sub_explicit(&hdr->rc, 1u, memory_order_release);
        if (prev == 1u) {
            atomic_thread_fence(memory_order_acquire);
            free_now = true;
        }
    } else {
        RC_CHECK(hdr, "drop");
        uint32_t cur = atomic_load_explicit(&hdr->rc, memory_order_relaxed);
        if (cur <= 1u) {
            free_now = true;
        } else {
            atomic_store_explicit(&hdr->rc, cur - 1u, memory_order_relaxed);
        }
    }
    if (free_now) {
        if (drop_fn != NULL) {
            drop_fn(p);
        }
        ergo_free(RC_BASE(hdr));
    }
}

uint32_t ergo_rc_count(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    const ErgoRCHeader *hdr = rc_hdr_const(p);
    ErgoRCHeader *mhdr = (ErgoRCHeader *)(uintptr_t)hdr;
    if ((hdr->flags & ERGO_RC_FLAG_SHARED) != 0) {
        return atomic_load_explicit(&mhdr->rc, memory_order_acquire);
    }
    return atomic_load_explicit(&mhdr->rc, memory_order_relaxed);
}

bool ergo_rc_is_unique(const void *p) {
    if (p == NULL) {
        return false;
    }
    const ErgoRCHeader *hdr = rc_hdr_const(p);
    if ((hdr->flags & ERGO_RC_FLAG_STATIC) != 0) {
        return false;
    }
    return ergo_rc_count(p) == 1u;
}

/* The block's small-form capacity did not hold new_size, or it is shared
   or static: a unique wide block whose capacity word holds it is reused,
   anything else dropped for a fresh one. */
static __attribute__((noinline, cold)) void *rc_reuse_slow(void *old_ptr, uint64_t new_size, uint32_t new_type_tag, ErgoDropFn drop_old) {
    ErgoRCHeader *hdr = rc_hdr_mut(old_ptr);
    uint32_t user_flags = hdr->flags & ERGO_RC_USER_FLAGS_MASK;
    bool is_static = (user_flags & ERGO_RC_FLAG_STATIC) != 0;
    if (!is_static && (hdr->flags & ERGO_RC_FLAG_WIDE) != 0 && ergo_rc_count(old_ptr) == 1u &&
        rc_wide_words(hdr)[0] >= new_size) {
        if (drop_old != NULL) {
            drop_old(old_ptr);
        }
        rc_wide_words(hdr)[1] = new_size;
        hdr->payload_size = new_size < (uint64_t)ERGO_RC_WIDE_SIZE ? (uint32_t)new_size : ERGO_RC_WIDE_SIZE;
        hdr->type_tag = new_type_tag;
        return old_ptr;
    }
    ergo_rc_drop(old_ptr, drop_old);
    return ergo_rc_alloc(new_size, new_type_tag, is_static ? 0u : (user_flags & ERGO_RC_FLAG_SHARED));
}

void *ergo_rc_reuse_or_alloc(void *old_ptr, uint64_t new_size, uint32_t new_type_tag, ErgoDropFn drop_old) {
    if (old_ptr == NULL) {
        return ergo_rc_alloc(new_size, new_type_tag, 0u);
    }
    ErgoRCHeader *hdr = rc_hdr_mut(old_ptr);
    uint32_t user_flags = hdr->flags & ERGO_RC_USER_FLAGS_MASK;
    if ((user_flags & ERGO_RC_FLAG_STATIC) == 0) {
        uint32_t rc = ((user_flags & ERGO_RC_FLAG_SHARED) != 0)
            ? atomic_load_explicit(&hdr->rc, memory_order_acquire)
            : atomic_load_explicit(&hdr->rc, memory_order_relaxed);
        uint32_t cap = rc_header_cap(hdr);
        if (rc == 1u && cap >= new_size) {
            if (drop_old != NULL) {
                drop_old(old_ptr);
            }
            hdr->payload_size = (uint32_t)new_size;
            hdr->type_tag = new_type_tag;
            return old_ptr;
        }
    }
    return rc_reuse_slow(old_ptr, new_size, new_type_tag, drop_old);
}

uint32_t ergo_rc_type_tag(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    return rc_hdr_const(p)->type_tag;
}

uint64_t ergo_rc_payload_size(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    const ErgoRCHeader *hdr = rc_hdr_const(p);
    if (hdr->payload_size == ERGO_RC_WIDE_SIZE && (hdr->flags & ERGO_RC_FLAG_WIDE) != 0) {
        return rc_wide_words(hdr)[1];
    }
    return hdr->payload_size;
}

uint64_t ergo_rc_capacity(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    const ErgoRCHeader *hdr = rc_hdr_const(p);
    if ((hdr->flags & ERGO_RC_FLAG_WIDE) != 0) {
        return rc_wide_words(hdr)[0];
    }
    return rc_header_cap(hdr);
}

uint32_t ergo_rc_flags(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    return rc_hdr_const(p)->flags & ERGO_RC_USER_FLAGS_MASK;
}
