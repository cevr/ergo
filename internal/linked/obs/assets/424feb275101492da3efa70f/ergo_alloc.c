#include "ergo_rt.h"
#include "ergo_os.h"

#if defined(__SANITIZE_ADDRESS__)
#include <sanitizer/asan_interface.h>
#define ALLOC_POISON(p, n) ASAN_POISON_MEMORY_REGION((p), (n))
#define ALLOC_UNPOISON(p, n) ASAN_UNPOISON_MEMORY_REGION((p), (n))
#else
#define ALLOC_POISON(p, n) ((void)(p), (void)(n))
#define ALLOC_UNPOISON(p, n) ((void)(p), (void)(n))
#endif

/* Thread-safe (NB-5A r7), in the form of mimalloc's pages: each thread
   allocates from the heap in its thread block, which owns the chunks it
   carved, so the fast paths touch only that thread's memory with no
   atomic instruction. A block freed by another thread is pushed on its
   chunk's remote list (a CAS); the first such push puts the chunk on its
   owner's pending stack, and the owner splices the remote blocks back into
   the chunk's free list when a class runs out (collect). A heap outlives
   its thread: the block goes back to a pool with its chunks (ergo_os.h). */

#define ALLOC_PAGE ((size_t)4096u)
#define CHUNK_SIZE ((size_t)1u << 16)
#define CHUNK_HDR ((size_t)64u)
#define SEGMENT_SIZE (CHUNK_SIZE * 64u)
#define SMALL_MAX ((size_t)16384u)
#define CLASS_COUNT ((uint32_t)ERGO_ALLOC_CLASSES)
#define LARGE_CLASS 0xFFFFFFFFu

typedef struct Block {
    struct Block *next;
} Block;

typedef struct ErgoAllocChunk {
    struct ErgoAllocChunk *next;
    struct ErgoAllocChunk *prev;
    Block *free;
    /* The thread block whose heap carved it; fixed while it holds blocks. */
    ErgoThreadBlock *owner;
    _Atomic(Block *) remote;
    union {
        /* The owner's pending stack, while queued. */
        struct ErgoAllocChunk *pending_next;
        /* A large block's mapping. */
        size_t map_len;
    } u;
    uint32_t cls;
    uint16_t live;
    uint16_t cap;
    uint16_t carved;
    uint8_t listed;
    /* 1 while a spare chunk's pages are given back (ergo_alloc_give_back);
       its next carving touches them in again. */
    uint8_t bare;
    /* 1 while on the owner's pending stack. */
    _Atomic uint32_t queued;
} Chunk;

_Static_assert(sizeof(Chunk) == CHUNK_HDR, "the chunk header is CHUNK_HDR");
_Static_assert((CHUNK_SIZE - CHUNK_HDR) / 16u <= 0xFFFFu, "a chunk's block count fits 16 bits");

#define HEAP(f) ERGO_TB_FIELD(heap.f)

/* Classes: 16..128 by 16, then four steps per doubling up to 16 KiB. */
static uint32_t class_of(size_t n) {
    if (n <= 128u) {
        return (uint32_t)((n + 15u) / 16u) - 1u;
    }
    uint64_t m = (uint64_t)n - 1u;
    uint32_t b = 63u - (uint32_t)__builtin_clzll(m);
    uint32_t q = (uint32_t)(m >> (b - 2u));
    return 8u + (b - 7u) * 4u + (q - 4u);
}

static size_t class_size(uint32_t c) {
    if (c < 8u) {
        return ((size_t)c + 1u) * 16u;
    }
    uint32_t b = 7u + (c - 8u) / 4u;
    uint32_t q = 4u + (c - 8u) % 4u;
    return ((size_t)q + 1u) << (b - 2u);
}

static void *map_aligned(ErgoHeap *h, size_t len) {
    size_t over = len + CHUNK_SIZE;
    uint8_t *raw = (uint8_t *)ergo_sys_mmap(over);
    if (raw == NULL) {
        return NULL;
    }
    uintptr_t base = ((uintptr_t)raw + CHUNK_SIZE - 1u) & ~(uintptr_t)(CHUNK_SIZE - 1u);
    size_t head = (size_t)(base - (uintptr_t)raw);
    size_t tail = over - head - len;
    if (head != 0u) {
        (void)ergo_sys_munmap(raw, head);
    }
    if (tail != 0u) {
        (void)ergo_sys_munmap((uint8_t *)base + len, tail);
    }
    h->stats.mapped_bytes += len;
    return (void *)base;
}

static void avail_push(ErgoHeap *h, Chunk *c) {
    c->prev = NULL;
    c->next = h->avail[c->cls];
    if (c->next != NULL) {
        c->next->prev = c;
    }
    h->avail[c->cls] = c;
    c->listed = 1u;
}

static void avail_remove(ErgoHeap *h, Chunk *c) {
    if (c->prev != NULL) {
        c->prev->next = c->next;
    } else {
        h->avail[c->cls] = c->next;
    }
    if (c->next != NULL) {
        c->next->prev = c->prev;
    }
    c->next = NULL;
    c->prev = NULL;
    c->listed = 0u;
}

/* A chunk with no live block goes to spare, unless it is its class's only
   one (so a class that allocates and frees one block keeps its chunk). */
static void maybe_spare(ErgoHeap *h, Chunk *c) {
    if (c->live == 0u && (c->prev != NULL || c->next != NULL)) {
        avail_remove(h, c);
        c->next = h->spare;
        h->spare = c;
    }
}

static Chunk *chunk_take(ErgoHeap *h, ErgoThreadBlock *me, uint32_t cls) {
    Chunk *c = h->spare;
    if (c != NULL) {
        h->spare = c->next;
    } else {
        if (h->seg_next == h->seg_end) {
            uint8_t *seg = (uint8_t *)map_aligned(h, SEGMENT_SIZE);
            if (seg == NULL) {
                return NULL;
            }
            h->seg_next = seg;
            h->seg_end = seg + SEGMENT_SIZE;
        }
        c = (Chunk *)h->seg_next;
        h->seg_next += CHUNK_SIZE;
        ALLOC_POISON((uint8_t *)c + CHUNK_HDR, CHUNK_SIZE - CHUNK_HDR);
        c->owner = me;
        atomic_init(&c->remote, NULL);
        atomic_init(&c->queued, 0u);
    }
    c->next = NULL;
    c->prev = NULL;
    c->free = NULL;
    c->cls = cls;
    c->live = 0u;
    c->cap = (uint16_t)((CHUNK_SIZE - CHUNK_HDR) / class_size(cls));
    c->carved = 0u;
    c->listed = 0u;
    c->bare = 0u;
    c->u.pending_next = NULL;
    return c;
}

/* The owner takes back what other threads freed into its chunks. */
static void collect(ErgoHeap *h) {
    Chunk *c = atomic_exchange_explicit(&h->pending, NULL, memory_order_seq_cst);
    while (c != NULL) {
        Chunk *next = c->u.pending_next;
        /* Cleared before the remote list is taken: a push after the take
           finds 0 and queues the chunk again. */
        atomic_store_explicit(&c->queued, 0u, memory_order_seq_cst);
        Block *b = atomic_exchange_explicit(&c->remote, NULL, memory_order_seq_cst);
        while (b != NULL) {
            ALLOC_UNPOISON(b, sizeof(Block));
            Block *n = b->next;
            b->next = c->free;
            c->free = b;
            ALLOC_POISON(b, class_size(c->cls));
            c->live--;
            b = n;
        }
        if (c->listed == 0u) {
            avail_push(h, c);
        }
        maybe_spare(h, c);
        c = next;
    }
}

static void *alloc_large(size_t size) {
    if (size > SIZE_MAX / 2u) {
        return NULL;
    }
    ErgoHeap *h = &ergo_tb()->heap;
    size_t len = (size + CHUNK_HDR + ALLOC_PAGE - 1u) & ~(ALLOC_PAGE - 1u);
    Chunk *c = (Chunk *)map_aligned(h, len);
    if (c == NULL) {
        return NULL;
    }
    c->next = NULL;
    c->prev = NULL;
    c->free = NULL;
    c->owner = NULL;
    atomic_init(&c->remote, NULL);
    c->u.map_len = len;
    c->cls = LARGE_CLASS;
    c->live = 1u;
    c->cap = 1u;
    c->carved = 1u;
    c->listed = 0u;
    c->bare = 0u;
    atomic_init(&c->queued, 0u);
    h->stats.live_blocks++;
    h->stats.live_bytes += len - CHUNK_HDR;
    h->stats.allocs++;
    return (uint8_t *)c + CHUNK_HDR;
}

/* avail[cls] is empty: take back remote frees, else a fresh chunk. */
static __attribute__((noinline)) Chunk *refill(uint32_t cls) {
    ErgoThreadBlock *me = ergo_tb();
    ErgoHeap *h = &me->heap;
    if (atomic_load_explicit(&h->pending, memory_order_relaxed) != NULL) {
        collect(h);
        if (h->avail[cls] != NULL) {
            return h->avail[cls];
        }
    }
    Chunk *c = chunk_take(h, me, cls);
    if (c != NULL) {
        avail_push(h, c);
    }
    return c;
}

void *ergo_alloc(size_t size) {
    if (size > SMALL_MAX) {
        return alloc_large(size);
    }
    uint32_t cls = class_of(size == 0u ? 1u : size);
    Chunk *c = HEAP(avail[cls]);
    if (c == NULL) {
        c = refill(cls);
        if (c == NULL) {
            return NULL;
        }
    }
    size_t bs = class_size(cls);
    void *p;
    if (c->free != NULL) {
        Block *b = c->free;
        ALLOC_UNPOISON(b, sizeof(Block));
        c->free = b->next;
        p = b;
    } else {
        p = (uint8_t *)c + CHUNK_HDR + (size_t)c->carved * bs;
        c->carved++;
    }
    c->live++;
    if (c->live == c->cap) {
        avail_remove(&ergo_tb()->heap, c);
    }
    ALLOC_UNPOISON(p, size);
    HEAP(stats.live_blocks)++;
    HEAP(stats.live_bytes) += bs;
    HEAP(stats.allocs)++;
    return p;
}

/* Another thread's chunk: the block goes to its remote list, and the chunk
   to its owner's pending stack unless it is there. */
static __attribute__((noinline)) void free_remote(Chunk *c, Block *b) {
    size_t bs = class_size(c->cls);
    ALLOC_UNPOISON(b, sizeof(Block));
    Block *top = atomic_load_explicit(&c->remote, memory_order_relaxed);
    do {
        b->next = top;
    } while (!atomic_compare_exchange_weak_explicit(&c->remote, &top, b, memory_order_seq_cst, memory_order_relaxed));
    ALLOC_POISON(b, bs);
    if (atomic_exchange_explicit(&c->queued, 1u, memory_order_seq_cst) == 0u) {
        ErgoHeap *oh = &c->owner->heap;
        Chunk *ptop = atomic_load_explicit(&oh->pending, memory_order_relaxed);
        do {
            c->u.pending_next = ptop;
        } while (!atomic_compare_exchange_weak_explicit(&oh->pending, &ptop, c, memory_order_seq_cst, memory_order_relaxed));
    }
}

void ergo_free(void *p) {
    if (p == NULL) {
        return;
    }
    Chunk *c = (Chunk *)((uintptr_t)p & ~(uintptr_t)(CHUNK_SIZE - 1u));
    HEAP(stats.live_blocks)--;
    HEAP(stats.frees)++;
    if (c->cls == LARGE_CLASS) {
        size_t len = c->u.map_len;
        HEAP(stats.live_bytes) -= len - CHUNK_HDR;
        HEAP(stats.mapped_bytes) -= len;
        (void)ergo_sys_munmap(c, len);
        return;
    }
    size_t bs = class_size(c->cls);
    HEAP(stats.live_bytes) -= bs;
    if (c->owner != ERGO_TB_FIELD(self)) {
        free_remote(c, (Block *)p);
        return;
    }
    Block *b = (Block *)p;
    ALLOC_UNPOISON(b, sizeof(Block));
    b->next = c->free;
    c->free = b;
    ALLOC_POISON(b, bs);
    c->live--;
    if (c->listed == 0u) {
        avail_push(&ergo_tb()->heap, c);
    }
    if (c->live == 0u && (c->prev != NULL || c->next != NULL)) {
        maybe_spare(&ergo_tb()->heap, c);
    }
}

size_t ergo_alloc_usable(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    const Chunk *c = (const Chunk *)((uintptr_t)p & ~(uintptr_t)(CHUNK_SIZE - 1u));
    if (c->cls == LARGE_CLASS) {
        return c->u.map_len - CHUNK_HDR;
    }
    return class_size(c->cls);
}

/* A spare chunk's pages past the first, which holds its header: what a
   give-back returns and the reading counts. */
#define CHUNK_GIVEN (CHUNK_SIZE - ALLOC_PAGE)

/* Only the owner reads its pending stack and the remote lists on it while
   others push: a push links a node above the top it read, so every node
   below the top this load sees stays put until the owner's own collect. */
int64_t ergo_alloc_reading(void) {
    ErgoHeap *h = &ergo_tb()->heap;
    uint64_t n = 0u;
    for (Chunk *c = h->spare; c != NULL; c = c->next) {
        if (c->bare == 0u) {
            n += CHUNK_GIVEN;
        }
    }
    for (Chunk *c = atomic_load_explicit(&h->pending, memory_order_acquire); c != NULL; c = c->u.pending_next) {
        size_t bs = class_size(c->cls);
        Block *b = atomic_load_explicit(&c->remote, memory_order_acquire);
        while (b != NULL) {
            ALLOC_UNPOISON(b, sizeof(Block));
            Block *next = b->next;
            ALLOC_POISON(b, sizeof(Block));
            n += bs;
            b = next;
        }
    }
    return (int64_t)n;
}

void ergo_alloc_give_back(void) {
    ErgoHeap *h = &ergo_tb()->heap;
    if (atomic_load_explicit(&h->pending, memory_order_relaxed) != NULL) {
        collect(h);
    }
    for (Chunk *c = h->spare; c != NULL; c = c->next) {
        if (c->bare == 0u) {
            (void)ergo_sys_give_pages((uint8_t *)c + ALLOC_PAGE, CHUNK_GIVEN);
            c->bare = 1u;
        }
    }
}

/* The sum over every thread's heap: exact when the other threads are not
   allocating (a test reads it after they joined). A heap's own counts may
   go below zero when its blocks are freed elsewhere; the sum does not. */
ErgoAllocStats ergo_alloc_stats(void) {
    ErgoAllocStats s = {0, 0, 0, 0, 0};
    (void)ergo_tb();
    for (ErgoThreadBlock *b = ergo_tb_all(); b != NULL; b = b->all_next) {
        s.live_blocks += b->heap.stats.live_blocks;
        s.live_bytes += b->heap.stats.live_bytes;
        s.allocs += b->heap.stats.allocs;
        s.frees += b->heap.stats.frees;
        s.mapped_bytes += b->heap.stats.mapped_bytes;
    }
    return s;
}
