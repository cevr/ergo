#ifndef ERGO_FIBER_H
#define ERGO_FIBER_H

/* Internal to the scheduler: the fiber record, the stack pool and the
   context switch (fiber.c), shared with sched.c. */

#include <pthread.h>

#include "sched.h"

#if defined(__SANITIZE_ADDRESS__)
#define ERGO_ASAN 1
#endif
#if defined(__SANITIZE_THREAD__)
#define ERGO_TSAN 1
#endif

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
    void *tsan_fiber;
};

/* Stacks: slots of `reserve` bytes carved from regions mapped with
   MAP_NORESERVE, so the kernel commits a page only when it is touched;
   no guard mapping per stack (the prologue limit compare catches an
   overflow). Regions double from 16 slots up to 4096, so 100,000 slots
   take 31 mappings. A slot given back past a worker's cache releases every
   page but its top one. */
typedef struct ErgoStackPool {
    pthread_mutex_t mu;
    size_t reserve;
    uint8_t *free_list;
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

int ergo_stack_pool_init(ErgoStackPool *p, size_t reserve);
void ergo_stack_pool_destroy(ErgoStackPool *p);
uint8_t *ergo_slot_get(ErgoStackPool *p, ErgoSlotCache *c);
void ergo_slot_put(ErgoStackPool *p, ErgoSlotCache *c, uint8_t *slot);
/* Gives a cache's slots back to the pool. */
void ergo_slot_drain(ErgoStackPool *p, ErgoSlotCache *c);

/* The fiber record of a slot, at its top, 64-byte aligned. */
ErgoFiber *ergo_slot_fiber(const ErgoStackPool *p, uint8_t *slot);

/* Saves the callee-saved registers on the current stack, stores its
   stack pointer in *save and resumes the context whose stack pointer is to. */
void ergo_ctx_switch(void **save, void *to);
/* The first frame of f's context on its stack, below its record: the
   switch to it enters ergo_fiber_main(f). */
void *ergo_ctx_init(ErgoFiber *f);
_Noreturn void ergo_fiber_main(ErgoFiber *f);

#endif /* ERGO_FIBER_H */
