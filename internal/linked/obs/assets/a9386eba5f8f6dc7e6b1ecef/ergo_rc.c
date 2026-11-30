/* ergo_rc.c: a reference-counted block's count: dup, drop, share and
   their readers. Making and resizing a block, and its size, are
   ergo_rc_alloc.c's. */

#include "ergo_rc_check.h"

static ErgoRCHeader *rc_hdr_mut(void *p) {
    return ((ErgoRCHeader *)p) - 1;
}

static const ErgoRCHeader *rc_hdr_const(const void *p) {
    return ((const ErgoRCHeader *)p) - 1;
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

/* A wide block's header sits 16 bytes into its mapping; ergo_free takes
   it there (ergo_rt.h, the allocator). */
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

uint32_t ergo_rc_type_tag(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    return rc_hdr_const(p)->type_tag;
}

uint32_t ergo_rc_flags(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    return rc_hdr_const(p)->flags & ERGO_RC_USER_FLAGS_MASK;
}
