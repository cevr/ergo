#define _GNU_SOURCE
#include <pthread.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>

#include "actor.h"
#include "fiber.h"

/* Actors (actor.h; the protocol is models/mailbox, machine Design). The
   mailbox is Vyukov's multi-producer single-consumer queue: a sender
   exchanges the tail and then links the old tail to its node; the runner
   alone moves the head. A gate counts the senders inside it and carries
   the closed bit, so a closing runner waits for them and drops what they
   queued. The status word decides who runs: Idle, Scheduled or Dead. */

enum { ST_IDLE = 0, ST_SCHEDULED = 1, ST_DEAD = 2 };
enum { REQ_NONE = 0, REQ_HALT = 1, REQ_KILL = 2 };
#define GATE_CLOSED 0x80000000u

typedef struct Node {
    _Atomic(struct Node *) next;
    void *msg;
} Node;

typedef struct HChunk {
    struct HChunk *next;
    size_t size;
} HChunk;

/* A parked fiber another fiber wakes once: the waker wakes it and marks it
   done under lk, so the parked one cannot return (and free w) while the
   waker still touches it. */
typedef struct Waiter {
    struct Waiter *next;
    ErgoFiber *f;
    _Atomic uint32_t lk;
    uint32_t done;
} Waiter;

struct ErgoActorMonitor {
    struct ErgoActorMonitor *next;
    ErgoActorNotify notify;
    void *ctx;
};

struct ErgoActorLink {
    _Atomic uint32_t refs;
    _Atomic uint32_t unlinked;
    ErgoActor *a;
    ErgoActor *b;
};

struct ErgoActor {
    _Atomic uint32_t status;
    _Atomic uint32_t stopreq;
    _Atomic uint32_t gate;
    uint32_t capacity;
    /* The mailbox header. */
    _Atomic(Node *) tail;
    Node *head;
    Node stub;
    _Atomic uint32_t count;
    _Atomic uint32_t waiters_n;
    ErgoActorStep step;
    ErgoActorDrop drop;
    uint64_t state[2];
    _Atomic uint32_t refs;
    _Atomic uint32_t lock;
    ErgoActorMonitor *monitors;
    Waiter *waiters;
    uint32_t exit_kind;
    uint32_t reason;
    void *exit_value;
    /* The heap header. */
    HChunk *chunks;
    uint8_t *cur;
    uint8_t *end;
    uint64_t used;
    uint64_t limit;
    uint64_t id;
    /* The ready list of activated actors the drainers take from. */
    ErgoActor *rnext;
    uint64_t _pad;
};

_Static_assert(sizeof(struct ErgoActor) == ERGO_ACTOR_RECORD_BYTES, "the actor record is 192 bytes");
_Static_assert(offsetof(struct ErgoActor, tail) == 16, "ErgoActor.tail offset");
_Static_assert(offsetof(struct ErgoActor, state) == 72, "ErgoActor.state offset");
_Static_assert(offsetof(struct ErgoActor, chunks) == 128, "ErgoActor.chunks offset");

/* ---- the pools: fixed classes, a cache per thread, counted ---- */

enum { CLS_NODE = 0, CLS_SMALL = 1, CLS_REC = 2, NCLS = 3 };
enum { CTR_HEAP = NCLS, CTR_STACKS, CTR_ACTIVATIONS, CTR_ACTORS, NCTR };
static const uint32_t cls_size[NCLS] = {16u, 48u, ERGO_ACTOR_RECORD_BYTES};
_Static_assert(sizeof(Node) <= 16, "a node fits its class");
_Static_assert(sizeof(struct ErgoActorMonitor) <= 48 && sizeof(struct ErgoActorLink) <= 48, "small class");

enum { SLAB_BYTES = 64u * 1024u, CACHE_MAX = 64u, CACHE_MOVE = 32u };

typedef struct Free {
    struct Free *next;
} Free;

typedef struct PoolTLS {
    Free *free[NCLS];
    uint32_t n[NCLS];
    /* Written by the owner thread only, read by stats. */
    _Atomic int64_t ctr[NCTR];
    struct PoolTLS *next;
    struct PoolTLS *prev;
} PoolTLS;

static struct {
    pthread_mutex_t mu;
    Free *free[NCLS];
    uint8_t *cur[NCLS];
    uint8_t *end[NCLS];
    uint64_t mapped;
    PoolTLS *threads;
    int64_t retired[NCTR];
    pthread_key_t key;
} g_pool = {.mu = PTHREAD_MUTEX_INITIALIZER};

static pthread_once_t g_once = PTHREAD_ONCE_INIT;
static _Thread_local PoolTLS *tls_pool;
static _Atomic uint64_t g_ids;

static void pool_give(PoolTLS *t, uint32_t c, uint32_t keep) {
    while (t->n[c] > keep) {
        Free *f = t->free[c];
        t->free[c] = f->next;
        t->n[c]--;
        f->next = g_pool.free[c];
        g_pool.free[c] = f;
    }
}

static void thread_gone(void *p) {
    PoolTLS *t = (PoolTLS *)p;
    pthread_mutex_lock(&g_pool.mu);
    for (uint32_t c = 0; c < NCLS; c++) {
        pool_give(t, c, 0u);
    }
    for (uint32_t i = 0; i < NCTR; i++) {
        g_pool.retired[i] += atomic_load_explicit(&t->ctr[i], memory_order_relaxed);
    }
    if (t->prev != NULL) {
        t->prev->next = t->next;
    } else {
        g_pool.threads = t->next;
    }
    if (t->next != NULL) {
        t->next->prev = t->prev;
    }
    pthread_mutex_unlock(&g_pool.mu);
    free(t);
}

static void pool_once(void) {
    (void)pthread_key_create(&g_pool.key, thread_gone);
}

static PoolTLS *pool_tls(void) {
    PoolTLS *t = tls_pool;
    if (t != NULL) {
        return t;
    }
    pthread_once(&g_once, pool_once);
    t = (PoolTLS *)calloc(1u, sizeof *t);
    if (t == NULL) {
        abort();
    }
    pthread_mutex_lock(&g_pool.mu);
    t->next = g_pool.threads;
    if (t->next != NULL) {
        t->next->prev = t;
    }
    g_pool.threads = t;
    pthread_mutex_unlock(&g_pool.mu);
    (void)pthread_setspecific(g_pool.key, t);
    tls_pool = t;
    return t;
}

static void ctr_add(PoolTLS *t, uint32_t i, int64_t d) {
    atomic_store_explicit(&t->ctr[i], atomic_load_explicit(&t->ctr[i], memory_order_relaxed) + d, memory_order_relaxed);
}

#ifndef ERGO_ASAN
static void pool_refill(PoolTLS *t, uint32_t c) {
    size_t sz = cls_size[c];
    pthread_mutex_lock(&g_pool.mu);
    while (t->n[c] < CACHE_MOVE) {
        Free *f = g_pool.free[c];
        if (f != NULL) {
            g_pool.free[c] = f->next;
        } else {
            if (g_pool.cur[c] == NULL || g_pool.cur[c] + sz > g_pool.end[c]) {
                void *m = mmap(NULL, SLAB_BYTES, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
                if (m == MAP_FAILED) {
                    abort();
                }
                g_pool.cur[c] = (uint8_t *)m;
                g_pool.end[c] = (uint8_t *)m + SLAB_BYTES;
                g_pool.mapped += SLAB_BYTES;
            }
            f = (Free *)g_pool.cur[c];
            g_pool.cur[c] += sz;
        }
        f->next = t->free[c];
        t->free[c] = f;
        t->n[c]++;
    }
    pthread_mutex_unlock(&g_pool.mu);
}
#endif

static void *pool_get(uint32_t c) {
    PoolTLS *t = pool_tls();
    ctr_add(t, c, (int64_t)cls_size[c]);
#ifdef ERGO_ASAN
    /* ASan sees each block on its own, so a use after free is caught. */
    void *p = calloc(1u, cls_size[c]);
    if (p == NULL) {
        abort();
    }
    return p;
#else
    if (t->free[c] == NULL) {
        pool_refill(t, c);
    }
    Free *f = t->free[c];
    t->free[c] = f->next;
    t->n[c]--;
    return f;
#endif
}

static void pool_put(uint32_t c, void *p) {
    PoolTLS *t = pool_tls();
    ctr_add(t, c, -(int64_t)cls_size[c]);
#ifdef ERGO_ASAN
    free(p);
#else
    Free *f = (Free *)p;
    f->next = t->free[c];
    t->free[c] = f;
    if (++t->n[c] > CACHE_MAX) {
        pthread_mutex_lock(&g_pool.mu);
        pool_give(t, c, CACHE_MAX - CACHE_MOVE);
        pthread_mutex_unlock(&g_pool.mu);
    }
#endif
}

ErgoActorStats ergo_actor_stats(void) {
    int64_t s[NCTR];
    pthread_mutex_lock(&g_pool.mu);
    memcpy(s, g_pool.retired, sizeof s);
    for (PoolTLS *t = g_pool.threads; t != NULL; t = t->next) {
        for (uint32_t i = 0; i < NCTR; i++) {
            s[i] += atomic_load_explicit(&t->ctr[i], memory_order_relaxed);
        }
    }
    uint64_t mapped = g_pool.mapped;
    pthread_mutex_unlock(&g_pool.mu);
    ErgoActorStats o;
    o.actors_live = (uint64_t)s[CTR_ACTORS];
    o.record_bytes = (uint64_t)s[CLS_REC];
    o.node_bytes = (uint64_t)s[CLS_NODE];
    o.monitor_bytes = (uint64_t)s[CLS_SMALL];
    o.heap_bytes = (uint64_t)s[CTR_HEAP];
    o.pool_mapped = mapped;
    o.stacks_held = (uint64_t)s[CTR_STACKS];
    o.activations = (uint64_t)s[CTR_ACTIVATIONS];
    return o;
}

/* ---- locks and waiters ---- */

static inline void cpu_relax(void) {
#if defined(__x86_64__)
    __builtin_ia32_pause();
#elif defined(__aarch64__)
    __asm__ __volatile__("yield");
#endif
}

static void spin_lock(_Atomic uint32_t *l) {
    while (atomic_exchange_explicit(l, 1u, memory_order_acquire) != 0u) {
        while (atomic_load_explicit(l, memory_order_relaxed) != 0u) {
            cpu_relax();
        }
    }
}

static void spin_unlock(_Atomic uint32_t *l) {
    atomic_store_explicit(l, 0u, memory_order_release);
}

static void waiter_park(Waiter *w) {
    for (;;) {
        spin_lock(&w->lk);
        uint32_t d = w->done;
        spin_unlock(&w->lk);
        if (d != 0u) {
            return;
        }
        ergo_park();
    }
}

static void waiter_wake(Waiter *w) {
    ErgoFiber *f = w->f;
    spin_lock(&w->lk);
    if (f != ergo_fiber_self()) {
        ergo_wake(f);
    }
    w->done = 1u;
    spin_unlock(&w->lk);
}

/* ---- the record ---- */

/* Activated actors wait in one ready list, and drainer fibers run them:
   an actor holds a stack only while a drainer runs it, so a broadcast to
   1,000,000 idle actors takes no more stacks than its senders keep busy.
   free counts the drainers that are not running an actor (spawned, or
   between actors); an activation that finds none starts one, and so does
   a drainer whose step parks while actors wait (drainer_parks). */
static struct {
    _Atomic uint32_t lk;
    uint32_t free;
    ErgoActor *head;
    ErgoActor *tail;
} g_ready;

typedef struct Drainer {
    ErgoActor *cur;
} Drainer;

static void drainer(void *arg);
static void drainer_parks(ErgoFiber *f);

ErgoActor *ergo_actor_spawn(const ErgoActorSpec *spec, uint64_t s0, uint64_t s1) {
    atomic_store_explicit(&ergo_sched_park_hook, drainer_parks, memory_order_relaxed);
    ErgoActor *a = (ErgoActor *)pool_get(CLS_REC);
    memset(a, 0, sizeof *a);
    a->capacity = spec->capacity;
    atomic_init(&a->tail, &a->stub);
    a->head = &a->stub;
    a->step = spec->step;
    a->drop = spec->drop;
    a->state[0] = s0;
    a->state[1] = s1;
    a->limit = spec->limit_bytes;
    /* The handle and the actor's own life until it ends. */
    atomic_init(&a->refs, 2u);
    a->id = atomic_fetch_add_explicit(&g_ids, 1u, memory_order_relaxed) + 1u;
    ctr_add(pool_tls(), CTR_ACTORS, 1);
    return a;
}

void ergo_actor_retain(ErgoActor *a) {
    atomic_fetch_add_explicit(&a->refs, 1u, memory_order_relaxed);
}

void ergo_actor_release(ErgoActor *a) {
    if (atomic_fetch_sub_explicit(&a->refs, 1u, memory_order_acq_rel) == 1u) {
        pool_put(CLS_REC, a);
    }
}

uint64_t ergo_actor_id(const ErgoActor *a) {
    return a->id;
}

ErgoActor *ergo_actor_self(void) {
    ErgoFiber *f = ergo_fiber_self();
    if (f == NULL || f->fn != drainer || f->arg == NULL) {
        return NULL;
    }
    return ((Drainer *)f->arg)->cur;
}

static void spawn_drainer(void) {
    ctr_add(pool_tls(), CTR_STACKS, 1);
    ErgoFiber *f = ergo_spawn(drainer, NULL);
    if (f == NULL) {
        abort();
    }
    ergo_detach(f);
}

/* A drainer whose actor's step parks (an Ask, a wait, a full mailbox) is
   busy until it wakes: if actors wait and no drainer is free, one more
   starts, so a parked step never holds up the actors behind it. */
static void drainer_parks(ErgoFiber *f) {
    if (f->fn != drainer || f->arg == NULL || ((Drainer *)f->arg)->cur == NULL) {
        return;
    }
    spin_lock(&g_ready.lk);
    bool spawn = g_ready.head != NULL && g_ready.free == 0u;
    if (spawn) {
        g_ready.free++;
    }
    spin_unlock(&g_ready.lk);
    if (spawn) {
        spawn_drainer();
    }
}

/* The winner of Idle to Scheduled puts the actor on the ready list; the
   activation holds a reference until its drainer is done with it, so an
   old run that looks again never reads a freed record. */
static void activate(ErgoActor *a) {
    uint32_t e = ST_IDLE;
    if (atomic_load_explicit(&a->status, memory_order_seq_cst) != ST_IDLE) {
        return;
    }
    if (!atomic_compare_exchange_strong_explicit(&a->status, &e, ST_SCHEDULED, memory_order_seq_cst, memory_order_relaxed)) {
        return;
    }
    PoolTLS *t = pool_tls();
    ctr_add(t, CTR_ACTIVATIONS, 1);
    ergo_actor_retain(a);
    a->rnext = NULL;
    spin_lock(&g_ready.lk);
    if (g_ready.tail != NULL) {
        g_ready.tail->rnext = a;
    } else {
        g_ready.head = a;
    }
    g_ready.tail = a;
    bool spawn = g_ready.free == 0u;
    if (spawn) {
        g_ready.free++;
    }
    spin_unlock(&g_ready.lk);
    if (spawn) {
        spawn_drainer();
    }
}

static void wake_all_senders(ErgoActor *a) {
    if (a->capacity == 0u) {
        return;
    }
    spin_lock(&a->lock);
    Waiter *w = a->waiters;
    a->waiters = NULL;
    while (w != NULL) {
        Waiter *n = w->next;
        atomic_fetch_sub_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
        waiter_wake(w);
        w = n;
    }
    spin_unlock(&a->lock);
}

static void request(ErgoActor *a, uint32_t kind) {
    uint32_t e = REQ_NONE;
    if (!atomic_compare_exchange_strong_explicit(&a->stopreq, &e, kind, memory_order_seq_cst, memory_order_relaxed)) {
        return;
    }
    /* Admission closes at once: a later send fails Stopped (Actor.Stop). */
    atomic_fetch_or_explicit(&a->gate, GATE_CLOSED, memory_order_seq_cst);
    wake_all_senders(a);
    activate(a);
}

void ergo_actor_stop(ErgoActor *a) {
    request(a, REQ_HALT);
}

/* ---- the mailbox ---- */

/* A bounded mailbox: a sender reserves a slot first, and parks in FIFO
   order while none is free. Its count++ and the runner's count-- are each
   followed by a look at the other side (waiters_n, count): one of the two
   sees the other. */
static bool reserve(ErgoActor *a) {
    for (;;) {
        uint32_t c = atomic_load_explicit(&a->count, memory_order_seq_cst);
        while (c < a->capacity) {
            if (atomic_compare_exchange_weak_explicit(&a->count, &c, c + 1u, memory_order_seq_cst, memory_order_relaxed)) {
                return true;
            }
        }
        if ((atomic_load_explicit(&a->gate, memory_order_seq_cst) & GATE_CLOSED) != 0u) {
            return false;
        }
        Waiter w;
        memset(&w, 0, sizeof w);
        w.f = ergo_fiber_self();
        spin_lock(&a->lock);
        Waiter **p = &a->waiters;
        while (*p != NULL) {
            p = &(*p)->next;
        }
        *p = &w;
        atomic_fetch_add_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
        spin_unlock(&a->lock);
        if (atomic_load_explicit(&a->count, memory_order_seq_cst) < a->capacity ||
            (atomic_load_explicit(&a->gate, memory_order_seq_cst) & GATE_CLOSED) != 0u) {
            bool mine = false;
            spin_lock(&a->lock);
            for (p = &a->waiters; *p != NULL; p = &(*p)->next) {
                if (*p == &w) {
                    *p = w.next;
                    mine = true;
                    atomic_fetch_sub_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
                    break;
                }
            }
            spin_unlock(&a->lock);
            if (mine) {
                continue;
            }
        }
        waiter_park(&w);
    }
}

static void release_slot(ErgoActor *a) {
    atomic_fetch_sub_explicit(&a->count, 1u, memory_order_seq_cst);
    if (atomic_load_explicit(&a->waiters_n, memory_order_seq_cst) == 0u) {
        return;
    }
    spin_lock(&a->lock);
    Waiter *w = a->waiters;
    if (w != NULL) {
        a->waiters = w->next;
        atomic_fetch_sub_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
        waiter_wake(w);
    }
    spin_unlock(&a->lock);
}

uint32_t ergo_actor_send(ErgoActor *a, void *msg) {
    if (a->capacity != 0u && !reserve(a)) {
        return ERGO_SEND_STOPPED;
    }
    uint32_t g = atomic_fetch_add_explicit(&a->gate, 1u, memory_order_seq_cst);
    if ((g & GATE_CLOSED) != 0u) {
        atomic_fetch_sub_explicit(&a->gate, 1u, memory_order_release);
        if (a->capacity != 0u) {
            release_slot(a);
        }
        return ERGO_SEND_STOPPED;
    }
    Node *n = (Node *)pool_get(CLS_NODE);
    atomic_store_explicit(&n->next, NULL, memory_order_relaxed);
    n->msg = msg;
    Node *prev = atomic_exchange_explicit(&a->tail, n, memory_order_acq_rel);
    /* The send's linearization point: the runner sees n from here on. */
    atomic_store_explicit(&prev->next, n, memory_order_seq_cst);
    atomic_fetch_sub_explicit(&a->gate, 1u, memory_order_release);
    activate(a);
    return ERGO_SEND_OK;
}

/* The runner only. A sender between its exchange and its link reads as
   empty: it activates the actor after the link. */
static bool take(ErgoActor *a, void **m) {
    Node *h = a->head;
    Node *n = atomic_load_explicit(&h->next, memory_order_acquire);
    if (n == NULL) {
        return false;
    }
    *m = n->msg;
    a->head = n;
    if (h != &a->stub) {
        pool_put(CLS_NODE, h);
    }
    if (a->capacity != 0u) {
        release_slot(a);
    }
    return true;
}

/* ---- the heap ---- */

void *ergo_actor_take_bytes(size_t size) {
    ErgoActor *a = ergo_actor_self();
    if (a == NULL) {
        return NULL;
    }
    size = (size + 15u) & ~(size_t)15u;
    if (a->limit != 0u && a->used + size > a->limit) {
        return NULL;
    }
    if (a->cur == NULL || (size_t)(a->end - a->cur) < size) {
        size_t cs = a->chunks == NULL ? (size_t)ERGO_ACTOR_FIRST_CHUNK : a->chunks->size * 2u;
        if (cs > 65536u) {
            cs = 65536u;
        }
        if (cs < size + sizeof(HChunk)) {
            cs = size + sizeof(HChunk);
        }
        HChunk *c = (HChunk *)malloc(cs);
        if (c == NULL) {
            return NULL;
        }
        c->next = a->chunks;
        c->size = cs;
        a->chunks = c;
        a->cur = (uint8_t *)(c + 1);
        a->end = (uint8_t *)c + cs;
        ctr_add(pool_tls(), CTR_HEAP, (int64_t)cs);
    }
    void *p = a->cur;
    a->cur += size;
    a->used += size;
    return p;
}

static void heap_free(ErgoActor *a) {
    int64_t n = 0;
    for (HChunk *c = a->chunks; c != NULL;) {
        HChunk *next = c->next;
        n += (int64_t)c->size;
        free(c);
        c = next;
    }
    a->chunks = NULL;
    a->cur = a->end = NULL;
    if (n != 0) {
        ctr_add(pool_tls(), CTR_HEAP, -n);
    }
}

/* ---- the end ---- */

static void end(ErgoActor *a, uint32_t kind, void *value, uint32_t reason) {
    atomic_fetch_or_explicit(&a->gate, GATE_CLOSED, memory_order_seq_cst);
    wake_all_senders(a);
    while ((atomic_load_explicit(&a->gate, memory_order_acquire) & ~GATE_CLOSED) != 0u) {
        ergo_yield();
    }
    void *m = NULL;
    while (take(a, &m)) {
        if (a->drop != NULL) {
            a->drop(m);
        }
    }
    if (a->head != &a->stub) {
        pool_put(CLS_NODE, a->head);
        a->head = &a->stub;
        atomic_store_explicit(&a->tail, &a->stub, memory_order_relaxed);
    }
    heap_free(a);
    /* Dead and the monitors taken in one step under the lock; a monitor
       takes the same lock, so it is told by this end or at once. */
    spin_lock(&a->lock);
    a->exit_kind = kind;
    a->reason = reason;
    a->exit_value = value;
    atomic_store_explicit(&a->status, ST_DEAD, memory_order_seq_cst);
    ErgoActorMonitor *ms = a->monitors;
    a->monitors = NULL;
    spin_unlock(&a->lock);
    ErgoActorMonitor *order = NULL;
    while (ms != NULL) {
        ErgoActorMonitor *n = ms->next;
        ms->next = order;
        order = ms;
        ms = n;
    }
    while (order != NULL) {
        ErgoActorMonitor *n = order->next;
        order->notify(order->ctx, a, kind, value);
        pool_put(CLS_SMALL, order);
        order = n;
    }
    PoolTLS *t = pool_tls();
    ctr_add(t, CTR_ACTORS, -1);
    ergo_actor_release(a);
}

/* Runs a until its mailbox is empty or it ends. */
static void run_actor(ErgoActor *a) {
    for (;;) {
        uint32_t n = 0u;
        for (;;) {
            uint32_t req = atomic_load_explicit(&a->stopreq, memory_order_acquire);
            if (req != REQ_NONE) {
                end(a, req == REQ_KILL ? ERGO_EXIT_DEFECTED : ERGO_EXIT_HALTED, NULL, req == REQ_KILL ? ERGO_REASON_LINKED : ERGO_REASON_NONE);
                return;
            }
            void *m = NULL;
            if (!take(a, &m)) {
                if (atomic_load_explicit(&a->tail, memory_order_seq_cst) != a->head) {
                    /* A sender between its exchange and its link. */
                    ergo_yield();
                    continue;
                }
                break;
            }
            void *o = NULL;
            uint32_t r = a->step(a, a->state, m, &o);
            if (r != ERGO_STEP_CONTINUE) {
                end(a, r, o, ERGO_REASON_NONE);
                return;
            }
            if (++n == ERGO_ACTOR_BATCH) {
                n = 0u;
                ergo_yield();
            }
        }
        /* The inbox looked empty: Idle, then one more look (models/mailbox,
           SetIdle and Recheck). The look reads the tail only: once Idle is
           stored, a new run may own the head and free its node. A sender
           whose exchange comes after this look sees Idle after its link. */
        Node *h = a->head;
        atomic_store_explicit(&a->status, ST_IDLE, memory_order_seq_cst);
        if (atomic_load_explicit(&a->tail, memory_order_seq_cst) == h &&
            atomic_load_explicit(&a->stopreq, memory_order_seq_cst) == REQ_NONE) {
            break;
        }
        uint32_t e = ST_IDLE;
        if (!atomic_compare_exchange_strong_explicit(&a->status, &e, ST_SCHEDULED, memory_order_seq_cst, memory_order_relaxed)) {
            break;
        }
    }
}

static void drainer(void *arg) {
    (void)arg;
    Drainer d = {NULL};
    ergo_fiber_self()->arg = &d;
    bool first = true;
    for (;;) {
        spin_lock(&g_ready.lk);
        if (!first) {
            g_ready.free++;
        }
        first = false;
        ErgoActor *a = g_ready.head;
        g_ready.free--;
        if (a == NULL) {
            spin_unlock(&g_ready.lk);
            break;
        }
        g_ready.head = a->rnext;
        if (g_ready.head == NULL) {
            g_ready.tail = NULL;
        }
        spin_unlock(&g_ready.lk);
        d.cur = a;
        run_actor(a);
        d.cur = NULL;
        ergo_actor_release(a);
    }
    ergo_fiber_self()->arg = NULL;
    ctr_add(pool_tls(), CTR_STACKS, -1);
}

/* ---- exits, monitors and links ---- */

uint32_t ergo_actor_exit_of(ErgoActor *a, void **value, uint32_t *reason) {
    spin_lock(&a->lock);
    uint32_t k = a->exit_kind;
    if (value != NULL) {
        *value = a->exit_value;
    }
    if (reason != NULL) {
        *reason = a->reason;
    }
    spin_unlock(&a->lock);
    return k;
}

void ergo_actor_state(ErgoActor *a, uint64_t out[2]) {
    out[0] = a->state[0];
    out[1] = a->state[1];
}

ErgoActorMonitor *ergo_actor_monitor(ErgoActor *a, ErgoActorNotify notify, void *ctx) {
    ErgoActorMonitor *m = (ErgoActorMonitor *)pool_get(CLS_SMALL);
    m->notify = notify;
    m->ctx = ctx;
    spin_lock(&a->lock);
    if (atomic_load_explicit(&a->status, memory_order_relaxed) == ST_DEAD) {
        uint32_t k = a->exit_kind;
        void *v = a->exit_value;
        spin_unlock(&a->lock);
        pool_put(CLS_SMALL, m);
        notify(ctx, a, k, v);
        return NULL;
    }
    m->next = a->monitors;
    a->monitors = m;
    spin_unlock(&a->lock);
    return m;
}

bool ergo_actor_demonitor(ErgoActor *a, ErgoActorMonitor *m) {
    if (m == NULL) {
        return false;
    }
    bool found = false;
    spin_lock(&a->lock);
    for (ErgoActorMonitor **p = &a->monitors; *p != NULL; p = &(*p)->next) {
        if (*p == m) {
            *p = m->next;
            found = true;
            break;
        }
    }
    spin_unlock(&a->lock);
    if (found) {
        pool_put(CLS_SMALL, m);
    }
    return found;
}

typedef struct WaitCtx {
    Waiter w;
    uint32_t kind;
    void *value;
} WaitCtx;

static void wait_notify(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)ended;
    WaitCtx *c = (WaitCtx *)ctx;
    c->kind = kind;
    c->value = value;
    waiter_wake(&c->w);
}

uint32_t ergo_actor_wait(ErgoActor *a, void **value) {
    WaitCtx c;
    memset(&c, 0, sizeof c);
    c.w.f = ergo_fiber_self();
    (void)ergo_actor_monitor(a, wait_notify, &c);
    waiter_park(&c.w);
    if (value != NULL) {
        *value = c.value;
    }
    return c.kind;
}

static void link_put(ErgoActorLink *l) {
    if (atomic_fetch_sub_explicit(&l->refs, 1u, memory_order_acq_rel) == 1u) {
        if (l->a != NULL) {
            ergo_actor_release(l->a);
            ergo_actor_release(l->b);
        }
        pool_put(CLS_SMALL, l);
    }
}

static void link_notify(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)value;
    ErgoActorLink *l = (ErgoActorLink *)ctx;
    ErgoActor *peer = ended == l->a ? l->b : l->a;
    if (atomic_load_explicit(&l->unlinked, memory_order_acquire) == 0u &&
        (kind == ERGO_EXIT_FAILED || kind == ERGO_EXIT_DEFECTED)) {
        request(peer, REQ_KILL);
    }
    link_put(l);
}

ErgoActorLink *ergo_actor_link(ErgoActor *a, ErgoActor *b) {
    ErgoActorLink *l = (ErgoActorLink *)pool_get(CLS_SMALL);
    atomic_init(&l->unlinked, 0u);
    l->a = NULL;
    l->b = NULL;
    if (a == b) {
        atomic_init(&l->refs, 1u);
        return l;
    }
    ergo_actor_retain(a);
    ergo_actor_retain(b);
    l->a = a;
    l->b = b;
    atomic_init(&l->refs, 3u);
    (void)ergo_actor_monitor(a, link_notify, l);
    (void)ergo_actor_monitor(b, link_notify, l);
    return l;
}

void ergo_actor_unlink(ErgoActorLink *l) {
    atomic_store_explicit(&l->unlinked, 1u, memory_order_release);
    link_put(l);
}
