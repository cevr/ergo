#include "ergo_rt.h"

#if defined(__SANITIZE_ADDRESS__)
#include <sanitizer/asan_interface.h>
#define ALLOC_POISON(p, n) ASAN_POISON_MEMORY_REGION((p), (n))
#define ALLOC_UNPOISON(p, n) ASAN_UNPOISON_MEMORY_REGION((p), (n))
#else
#define ALLOC_POISON(p, n) ((void)(p), (void)(n))
#define ALLOC_UNPOISON(p, n) ((void)(p), (void)(n))
#endif

#define ALLOC_PAGE ((size_t)4096u)
#define CHUNK_SIZE ((size_t)1u << 16)
#define CHUNK_HDR ((size_t)64u)
#define SEGMENT_SIZE (CHUNK_SIZE * 64u)
#define SMALL_MAX ((size_t)16384u)
#define CLASS_COUNT 36u
#define LARGE_CLASS 0xFFFFFFFFu

typedef struct Block {
    struct Block *next;
} Block;

typedef struct Chunk {
    struct Chunk *next;
    struct Chunk *prev;
    Block *free;
    uint32_t cls;
    uint32_t live;
    uint32_t cap;
    uint32_t carved;
    uint32_t listed;
    uint32_t pad;
    size_t map_len;
} Chunk;

_Static_assert(sizeof(Chunk) <= 64u, "the chunk header fits CHUNK_HDR");

static struct {
    Chunk *avail[CLASS_COUNT];
    Chunk *spare;
    uint8_t *seg_next;
    uint8_t *seg_end;
    ErgoAllocStats stats;
} g_alloc;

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

static void *map_aligned(size_t len) {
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
    g_alloc.stats.mapped_bytes += len;
    return (void *)base;
}

static Chunk *chunk_take(uint32_t cls) {
    Chunk *c = g_alloc.spare;
    if (c != NULL) {
        g_alloc.spare = c->next;
    } else {
        if (g_alloc.seg_next == g_alloc.seg_end) {
            uint8_t *seg = (uint8_t *)map_aligned(SEGMENT_SIZE);
            if (seg == NULL) {
                return NULL;
            }
            g_alloc.seg_next = seg;
            g_alloc.seg_end = seg + SEGMENT_SIZE;
        }
        c = (Chunk *)g_alloc.seg_next;
        g_alloc.seg_next += CHUNK_SIZE;
        ALLOC_POISON((uint8_t *)c + CHUNK_HDR, CHUNK_SIZE - CHUNK_HDR);
    }
    c->next = NULL;
    c->prev = NULL;
    c->free = NULL;
    c->cls = cls;
    c->live = 0u;
    c->cap = (uint32_t)((CHUNK_SIZE - CHUNK_HDR) / class_size(cls));
    c->carved = 0u;
    c->listed = 0u;
    c->pad = 0u;
    c->map_len = 0u;
    return c;
}

static void avail_push(Chunk *c) {
    c->prev = NULL;
    c->next = g_alloc.avail[c->cls];
    if (c->next != NULL) {
        c->next->prev = c;
    }
    g_alloc.avail[c->cls] = c;
    c->listed = 1u;
}

static void avail_remove(Chunk *c) {
    if (c->prev != NULL) {
        c->prev->next = c->next;
    } else {
        g_alloc.avail[c->cls] = c->next;
    }
    if (c->next != NULL) {
        c->next->prev = c->prev;
    }
    c->next = NULL;
    c->prev = NULL;
    c->listed = 0u;
}

static void *alloc_large(size_t size) {
    if (size > SIZE_MAX / 2u) {
        return NULL;
    }
    size_t len = (size + CHUNK_HDR + ALLOC_PAGE - 1u) & ~(ALLOC_PAGE - 1u);
    Chunk *c = (Chunk *)map_aligned(len);
    if (c == NULL) {
        return NULL;
    }
    c->next = NULL;
    c->prev = NULL;
    c->free = NULL;
    c->cls = LARGE_CLASS;
    c->live = 1u;
    c->cap = 1u;
    c->carved = 1u;
    c->listed = 0u;
    c->pad = 0u;
    c->map_len = len;
    g_alloc.stats.live_blocks++;
    g_alloc.stats.live_bytes += len - CHUNK_HDR;
    g_alloc.stats.allocs++;
    return (uint8_t *)c + CHUNK_HDR;
}

void *ergo_alloc(size_t size) {
    if (size > SMALL_MAX) {
        return alloc_large(size);
    }
    uint32_t cls = class_of(size == 0u ? 1u : size);
    Chunk *c = g_alloc.avail[cls];
    if (c == NULL) {
        c = chunk_take(cls);
        if (c == NULL) {
            return NULL;
        }
        avail_push(c);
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
        avail_remove(c);
    }
    ALLOC_UNPOISON(p, size);
    g_alloc.stats.live_blocks++;
    g_alloc.stats.live_bytes += bs;
    g_alloc.stats.allocs++;
    return p;
}

void ergo_free(void *p) {
    if (p == NULL) {
        return;
    }
    Chunk *c = (Chunk *)((uintptr_t)p & ~(uintptr_t)(CHUNK_SIZE - 1u));
    g_alloc.stats.live_blocks--;
    g_alloc.stats.frees++;
    if (c->cls == LARGE_CLASS) {
        size_t len = c->map_len;
        g_alloc.stats.live_bytes -= len - CHUNK_HDR;
        g_alloc.stats.mapped_bytes -= len;
        (void)ergo_sys_munmap(c, len);
        return;
    }
    size_t bs = class_size(c->cls);
    g_alloc.stats.live_bytes -= bs;
    Block *b = (Block *)p;
    ALLOC_UNPOISON(b, sizeof(Block));
    b->next = c->free;
    c->free = b;
    ALLOC_POISON(b, bs);
    c->live--;
    if (c->listed == 0u) {
        avail_push(c);
    }
    if (c->live == 0u && (c->prev != NULL || c->next != NULL)) {
        avail_remove(c);
        c->next = g_alloc.spare;
        g_alloc.spare = c;
    }
}

size_t ergo_alloc_usable(const void *p) {
    if (p == NULL) {
        return 0u;
    }
    const Chunk *c = (const Chunk *)((uintptr_t)p & ~(uintptr_t)(CHUNK_SIZE - 1u));
    if (c->cls == LARGE_CLASS) {
        return c->map_len - CHUNK_HDR;
    }
    return class_size(c->cls);
}

ErgoAllocStats ergo_alloc_stats(void) {
    return g_alloc.stats;
}
