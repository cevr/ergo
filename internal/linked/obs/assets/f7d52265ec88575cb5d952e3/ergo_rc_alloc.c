/* ergo_rc_alloc.c: making and resizing reference-counted blocks, and the
   readers of a block's size. Apart from ergo_rc.c (dup, drop, share), so a
   program that only drops what it was given links none of this. */

#include "ergo_rc_check.h"

/* ergo_alloc.c: sets *fresh true only when the returned block is a brand-new
   kernel mapping (already zero); false for small-class and cached large blocks. */
void *ergo_alloc_fresh(size_t size, bool *fresh);

/* The header's two forms (ergo_rt.h). A small block (payload under 4 GiB)
   keeps its size in payload_size and its capacity in the flags' upper
   bits. A wide one (ERGO_RC_FLAG_WIDE, set only when it was allocated
   with a payload of 4 GiB or more) holds ERGO_RC_WIDE_SIZE in
   payload_size and two words right before its header: its capacity, then
   its size. Only the cold paths look at them, so a small block costs what
   it did before the wide form (Lean 4's small and big objects). */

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
    bool fresh = false;
    if (n <= (uint64_t)ERGO_RC_WIDE_SIZE) {
        uint8_t *base = (uint8_t *)ergo_alloc_fresh(RC_PREFIX + sizeof(ErgoRCHeader) + (size_t)n, &fresh);
        if (base == NULL) {
            return NULL;
        }
        hdr = (ErgoRCHeader *)(base + RC_PREFIX);
        if (!fresh) {
            __builtin_memset(hdr, 0, sizeof(ErgoRCHeader) + (size_t)n);
        }
        hdr->flags = masked | ERGO_RC_FLAG_CAP_SHIFTED | (((uint32_t)n >> ERGO_RC_CAP_PAGE_SHIFT) << ERGO_RC_CAP_SHIFT);
        hdr->payload_size = (uint32_t)n;
    } else {
        uint8_t *base = (uint8_t *)ergo_alloc_fresh(RC_PREFIX + 2u * sizeof(ErgoRCHeader) + (size_t)n, &fresh);
        if (base == NULL) {
            return NULL;
        }
        hdr = (ErgoRCHeader *)(base + RC_PREFIX + sizeof(ErgoRCHeader));
        if (!fresh) {
            __builtin_memset(hdr, 0, sizeof(ErgoRCHeader) + (size_t)n);
        }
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
    bool fresh = false;
    uint8_t *base = (uint8_t *)ergo_alloc_fresh(RC_PREFIX + total, &fresh);
    if (base == NULL) {
        return NULL;
    }
    ErgoRCHeader *hdr = (ErgoRCHeader *)(base + RC_PREFIX);
    if (!fresh) {
        __builtin_memset(hdr, 0, total);
    }
    atomic_init(&hdr->rc, 1u);
    hdr->flags = (flags & ERGO_RC_USER_FLAGS_MASK) | ((uint32_t)payload_size << ERGO_RC_CAP_SHIFT);
    hdr->payload_size = (uint32_t)payload_size;
    hdr->type_tag = type_tag;
#if defined(ERGO_RC_CHECK) && !defined(__APPLE__)
    rc_own(hdr, rc_fiber());
#endif
    return (void *)(hdr + 1);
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
