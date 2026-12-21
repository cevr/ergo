/* ergo_os.h's runtime blocks (ergo_os_alloc and its kin): the blocks the
   scheduler, its reactors and the scope, actor and supervision layers take
   for themselves. Their own translation unit, apart from ergo_thread.c, so
   a program that spawns no fiber links none of them: ergo_thread.c, which
   every program links for the thread block and ergo_rt_init, references
   none of these symbols. Freestanding: over ergo_alloc. Hosted: libc. */
#if !defined(ERGO_FREESTANDING)
#define _GNU_SOURCE
#endif

#include "ergo_os.h"

#if defined(ERGO_FREESTANDING)

/* The runtime's own blocks (the scheduler's, its reactors', the actor,
   scope and supervision layers') come from ergo_alloc but are not program
   values: each is moved, as it is taken and as it is given back, from the
   running thread's program count (ErgoHeap.stats.live_blocks, which
   ergo_alloc_stats sums and a counted program's exit check reads) to
   os_live, so a program run under the scheduler counts only its own
   blocks, and the runtime's leaks stay visible in ergo_os_live_blocks. A
   heap's count may go below zero and the sum not, as for a block freed on
   another thread. */
static _Atomic int64_t os_live;

static void *os_take(void *p) {
    if (p != NULL) {
        ergo_tb()->heap.stats.live_blocks--;
        atomic_fetch_add_explicit(&os_live, 1, memory_order_relaxed);
    }
    return p;
}

static void os_give(void *p) {
    if (p != NULL) {
        ergo_tb()->heap.stats.live_blocks++;
        atomic_fetch_sub_explicit(&os_live, 1, memory_order_relaxed);
    }
}

int64_t ergo_os_live_blocks(void) {
    return atomic_load_explicit(&os_live, memory_order_relaxed);
}

void *ergo_os_alloc(size_t n) {
    return os_take(ergo_alloc(n));
}

void *ergo_os_calloc(size_t n, size_t size) {
    if (size != 0u && n > SIZE_MAX / size) {
        return NULL;
    }
    void *p = os_take(ergo_alloc(n * size));
    if (p != NULL) {
        __builtin_memset(p, 0, n * size);
    }
    return p;
}

void *ergo_os_realloc(void *p, size_t n) {
    if (p == NULL) {
        return os_take(ergo_alloc(n));
    }
    size_t have = ergo_alloc_usable(p);
    if (n <= have) {
        return p;
    }
    void *q = os_take(ergo_alloc(n));
    if (q != NULL) {
        __builtin_memcpy(q, p, have);
        os_give(p);
        ergo_free(p);
    }
    return q;
}

void ergo_os_free(void *p) {
    os_give(p);
    ergo_free(p);
}

void *ergo_os_alloc64(size_t n) {
    /* Classes from 256 bytes are multiples of 64 and chunks start 64 bytes
       into a 64 KiB boundary; a large block 64 bytes into a mapping. */
    void *p = os_take(ergo_alloc(n < 256u ? 256u : n));
    if (p != NULL && ((uintptr_t)p & 63u) != 0u) {
        ergo_os_abort();
    }
    return p;
}

#else

#include <stdlib.h>

void *ergo_os_alloc(size_t n) {
    return malloc(n);
}

/* Hosted, the runtime's blocks are malloc's, never in ergo_alloc_stats. */
int64_t ergo_os_live_blocks(void) {
    return 0;
}

void *ergo_os_calloc(size_t n, size_t size) {
    return calloc(n, size);
}

void *ergo_os_realloc(void *p, size_t n) {
    return realloc(p, n);
}

void ergo_os_free(void *p) {
    free(p);
}

void *ergo_os_alloc64(size_t n) {
    void *p = NULL;
    return posix_memalign(&p, 64u, n) == 0 ? p : NULL;
}

#endif
