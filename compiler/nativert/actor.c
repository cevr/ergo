#include "actor.h"
#include "fiber.h"
#if defined(ERGO_ASAN)
#include <sanitizer/asan_interface.h>
#endif

#if !defined(__APPLE__)
#pragma weak ergo_arena_create
#pragma weak ergo_arena_alloc
#pragma weak ergo_arena_mark
#pragma weak ergo_arena_reset
#pragma weak ergo_arena_destroy
#endif

/* Actors (actor.h; the protocol is models/mailbox, machines Design and
   Admission). The mailbox is Vyukov's multi-producer single-consumer
   queue: a sender exchanges the tail and then links the old tail to its
   node; the runner alone moves the head. A gate counts the senders inside
   it and carries the closed bit, so a closing runner waits for them and
   drops what they queued. The status word decides who runs: Idle,
   Scheduled or Dead. */

enum { ST_IDLE = 0, ST_SCHEDULED = 1, ST_DEAD = 2 };
enum { REQ_NONE = 0, REQ_HALT = 1, REQ_KILL = 2 };
enum { F_SUPERVISED = 1u };
#define GATE_CLOSED 0x80000000u

/* What a mailbox node carries (the Go route's envelope kinds). A timer's
   and a work's signal carry their entry's epoch: one of an ended entry is
   stale and dropped (rule 6). */
enum { K_SEND = 0, K_ASK = 1, K_STATE = 2, K_TIMER = 3, K_WORK = 4, K_DEFECT = 5, K_FEED = 6, K_ENTRY_DEFECT = 7 };
/* A rendezvous (capacity 0): the node carries a Rdv, not the message. */
#define K_RDV 0x10u
/* An actor record's flag: its mailbox is a rendezvous. */
#define F_RDV 2u
/* An actor record's flag: it stepped a signal (hasLatest). The runner sets
   it while senders read the flags word, so every read is atomic. */
#define F_LATEST 4u
/* An actor record's flag, the runner's: the open entry's exit action ran
   (Go's owed, cleared), so the end that follows does not run it again. */
#define F_LEFT 8u

typedef struct Node {
    _Atomic(struct Node *) next;
    void *msg;
    uint32_t kind;
    uint32_t epoch;
} Node;

typedef struct HChunk {
    struct HChunk *next;
    size_t size;
} HChunk;

/* A parked fiber another fiber wakes once: the waker wakes it and marks it
   done under lk, so the parked one cannot return (and free w) while the
   waker still touches it. granted: a bounded mailbox's slot was handed to
   it. */
typedef struct Waiter {
    struct Waiter *next;
    ErgoFiber *f;
    _Atomic uint32_t lk;
    uint32_t done;
    uint32_t granted;
    /* A child's output: its entry's end turns it away (cut_kid_waiters). */
    uint32_t kid;
} Waiter;

/* A send to a rendezvous mailbox, parked until the runner takes it. It
   lives in the small class, not on the sender's stack: a sender that is
   stopped while parked marks it gone under w.lk and returns Stopped with
   its message, and the runner frees it when it reaches the node. */
typedef struct Rdv {
    Waiter w;
    void *msg;
    uint32_t gone;
} Rdv;

/* An Ask's or a State read's reply, on the asker's stack. */
typedef struct Reply {
    Waiter w;
    void *msg;
    void *answer;
    uint64_t state[2];
    uint32_t status;
} Reply;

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

/* A source of Feed: queued, then started on a fiber of its own. */
typedef struct Feed {
    struct Feed *next;
    ErgoFiber *f;
    ErgoActorSource run;
    void *env;
    ErgoActorDrop drop;
    ErgoActor *a;
} Feed;

/* An entry's work, on a detached fiber, so a work that returned holds no
   stack while its entry lasts (a work that starts children and returns).
   Under lk: over, result (a defect, with W_PUSHED when it reached the
   mailbox) and joiner, the runner waiting for the end; f is valid while
   over is 0. */
struct ErgoActorWork {
    ErgoActor *a;
    void *env;
    ErgoFiber *f;
    uint32_t epoch;
    uint32_t result;
    _Atomic uint32_t lk;
    uint32_t over;
    Waiter *joiner;
};

#define W_PUSHED 0x100u

/* A child of an entry (rule 13), in its parent's list, the last started
   first. child is NULL while its start runs. lost: its defect did not
   reach the parent's mailbox, so the parent's stop of it raises it. */
typedef struct Kid {
    struct Kid *next;
    _Atomic(ErgoActor *) child;
    ErgoActor *parent;
    ErgoActorToParent to_parent;
    uint32_t epoch;
    _Atomic uint32_t lost;
    uint64_t _pad;
} Kid;

/* The open entry's children have stopped: no child starts until the next
   entry opens. */
#define KIDS_CLOSED ((Kid *)(uintptr_t)1)

/* What an actor with a work, a source, a supervisor or children holds
   beyond its record, taken at the first need (a step's commit or decision
   too). late: a source's defect that came when admission had closed. A
   supervised actor is never a child, so decide_ctx and up share a word.
   kids is under the lock. last: what the actor observed, taken at its
   first step's commit or decision, or its first stale signal. */
typedef struct Ext {
    Feed *feeds;
    ErgoActorWork *work;
    union {
        void *decide_ctx;
        Kid *up;
    };
    _Atomic uint32_t late;
    _Atomic uint32_t restarts;
    struct Last *last;
    Kid *kids;
} Ext;

/* The last decision's value (latest; one reference, kept when the spec
   has dup_out), under the actor's lock; the commits (version, G5); the
   stale signals dropped (Dropped, G3). Its own class, so extra_bytes
   counts it. */
typedef struct Last {
    void *latest;
    _Atomic uint64_t version;
    _Atomic uint64_t stale;
} Last;

/* An armed timer, which holds no fiber (ergo_timer_arm). */
typedef struct TimerRec {
    ErgoIoOp op;
    ErgoActor *a;
    void *signal;
    uint32_t epoch;
    uint32_t _pad;
} TimerRec;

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
    const ErgoActorSpec *spec;
    uint64_t state[2];
    _Atomic uint32_t refs;
    _Atomic uint32_t lock;
    ErgoActorMonitor *monitors;
    /* The parked senders: the tail of a circular list, first come first. */
    Waiter *waiters;
    uint32_t exit_kind;
    uint32_t reason;
    void *exit_value;
    /* The heap header. */
    HChunk *chunks;
    uint8_t *cur;
    uint8_t *end;
    uint64_t used;
    uint64_t id;
    /* The ready list of activated actors the drainers take from. */
    ErgoActor *rnext;
    Ext *ext;
    /* The open entry: a timer's or a work's signal of another is stale. */
    _Atomic uint32_t epoch;
    uint32_t flags;
};

_Static_assert(sizeof(struct ErgoActor) == ERGO_ACTOR_RECORD_BYTES, "the actor record is 192 bytes");
_Static_assert(offsetof(struct ErgoActor, tail) == 16, "ErgoActor.tail offset");
_Static_assert(offsetof(struct ErgoActor, state) == 72, "ErgoActor.state offset");
_Static_assert(offsetof(struct ErgoActor, chunks) == 128, "ErgoActor.chunks offset");

/* ---- the pools: fixed classes, a cache per thread, counted ---- */

enum { CLS_NODE = 0, CLS_SMALL = 1, CLS_REC = 2, CLS_TIMER = 3, CLS_LAST = 4, NCLS = 5 };
enum { CTR_HEAP = NCLS, CTR_STACKS, CTR_ACTIVATIONS, CTR_ACTORS, NCTR };
#define TIMER_CLASS ((uint32_t)((sizeof(TimerRec) + 15u) & ~(size_t)15u))
static const uint32_t cls_size[NCLS] = {24u, 48u, ERGO_ACTOR_RECORD_BYTES, TIMER_CLASS, 48u};
_Static_assert(sizeof(Node) <= 24, "a node fits its class");
_Static_assert(sizeof(struct ErgoActorMonitor) <= 48 && sizeof(struct ErgoActorLink) <= 48, "small class");
_Static_assert(sizeof(Feed) <= 48 && sizeof(Rdv) <= 48 && sizeof(struct ErgoActorWork) <= 48 && sizeof(Ext) <= 48 && sizeof(Kid) <= 48, "small class");
/* compiler/nativeabi/actor.ergo, ActorExtBytes, ActorLastBytes and ActorTimerBytes. */
_Static_assert(sizeof(Last) <= 48u, "the last decision's record is 48 bytes");
_Static_assert(TIMER_CLASS == 160u, "an armed timer is 160 bytes");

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
    ErgoLock mu;
    Free *free[NCLS];
    uint8_t *cur[NCLS];
    uint8_t *end[NCLS];
    uint64_t mapped;
    PoolTLS *threads;
    int64_t retired[NCTR];
#if !defined(ERGO_FREESTANDING)
    pthread_key_t key;
#endif
} g_pool = {.mu = ERGO_LOCK_INIT};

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

#if defined(ERGO_FREESTANDING)
/* Freestanding: the thread block holds the pool, and a block outlives its
   thread (ergo_os.h), so the next thread on it takes the pool as it is. */
static PoolTLS *pool_new(void) {
    PoolTLS *t = (PoolTLS *)ergo_os_calloc(1u, sizeof *t);
    if (t == NULL) {
        ergo_os_abort();
    }
    ergo_lock(&g_pool.mu);
    t->next = g_pool.threads;
    if (t->next != NULL) {
        t->next->prev = t;
    }
    g_pool.threads = t;
    ergo_unlock(&g_pool.mu);
    return t;
}

static PoolTLS *pool_tls(void) {
    PoolTLS *t = (PoolTLS *)ERGO_TB_FIELD(actor_pool);
    if (t == NULL) {
        t = pool_new();
        ERGO_TB_FIELD(actor_pool) = t;
    }
    return t;
}
#else
static pthread_once_t g_once = PTHREAD_ONCE_INIT;
static _Thread_local PoolTLS *tls_pool;

static void thread_gone(void *p) {
    PoolTLS *t = (PoolTLS *)p;
    ergo_lock(&g_pool.mu);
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
    ergo_unlock(&g_pool.mu);
    ergo_os_free(t);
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
    t = (PoolTLS *)ergo_os_calloc(1u, sizeof *t);
    if (t == NULL) {
        ergo_os_abort();
    }
    ergo_lock(&g_pool.mu);
    t->next = g_pool.threads;
    if (t->next != NULL) {
        t->next->prev = t;
    }
    g_pool.threads = t;
    ergo_unlock(&g_pool.mu);
    (void)pthread_setspecific(g_pool.key, t);
    tls_pool = t;
    return t;
}
#endif

static void ctr_add(PoolTLS *t, uint32_t i, int64_t d) {
    atomic_store_explicit(&t->ctr[i], atomic_load_explicit(&t->ctr[i], memory_order_relaxed) + d, memory_order_relaxed);
}

#ifndef ERGO_ASAN
static void pool_refill(PoolTLS *t, uint32_t c) {
    size_t sz = cls_size[c];
    ergo_lock(&g_pool.mu);
    while (t->n[c] < CACHE_MOVE) {
        Free *f = g_pool.free[c];
        if (f != NULL) {
            g_pool.free[c] = f->next;
        } else {
            if (g_pool.cur[c] == NULL || g_pool.cur[c] + sz > g_pool.end[c]) {
                void *m = ergo_os_map(SLAB_BYTES, false);
                if (m == NULL) {
                    ergo_os_abort();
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
    ergo_unlock(&g_pool.mu);
}
#endif

static void *pool_get(uint32_t c) {
    PoolTLS *t = pool_tls();
    ctr_add(t, c, (int64_t)cls_size[c]);
#ifdef ERGO_ASAN
    /* ASan sees each block on its own, so a use after free is caught. */
    void *p = ergo_os_calloc(1u, cls_size[c]);
    if (p == NULL) {
        ergo_os_abort();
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

static void *pool_zget(uint32_t c) {
    void *p = pool_get(c);
    memset(p, 0, cls_size[c]);
    return p;
}

static void pool_put(uint32_t c, void *p) {
    PoolTLS *t = pool_tls();
    ctr_add(t, c, -(int64_t)cls_size[c]);
#ifdef ERGO_ASAN
    ergo_os_free(p);
#else
    Free *f = (Free *)p;
    f->next = t->free[c];
    t->free[c] = f;
    if (++t->n[c] > CACHE_MAX) {
        ergo_lock(&g_pool.mu);
        pool_give(t, c, CACHE_MAX - CACHE_MOVE);
        ergo_unlock(&g_pool.mu);
    }
#endif
}

ErgoActorStats ergo_actor_stats(void) {
    int64_t s[NCTR];
    ergo_lock(&g_pool.mu);
    memcpy(s, g_pool.retired, sizeof s);
    for (PoolTLS *t = g_pool.threads; t != NULL; t = t->next) {
        for (uint32_t i = 0; i < NCTR; i++) {
            s[i] += atomic_load_explicit(&t->ctr[i], memory_order_relaxed);
        }
    }
    uint64_t mapped = g_pool.mapped;
    ergo_unlock(&g_pool.mu);
    ErgoActorStats o;
    o.actors_live = (uint64_t)s[CTR_ACTORS];
    o.record_bytes = (uint64_t)s[CLS_REC];
    o.node_bytes = (uint64_t)s[CLS_NODE];
    o.monitor_bytes = (uint64_t)s[CLS_SMALL];
    o.heap_bytes = (uint64_t)s[CTR_HEAP];
    o.pool_mapped = mapped;
    o.stacks_held = (uint64_t)s[CTR_STACKS];
    o.activations = (uint64_t)s[CTR_ACTIVATIONS];
    o.extra_bytes = (uint64_t)s[CLS_TIMER] + (uint64_t)s[CLS_LAST];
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

static bool waiter_done(Waiter *w) {
    spin_lock(&w->lk);
    uint32_t d = w->done;
    spin_unlock(&w->lk);
    return d != 0u;
}

static void waiter_park(Waiter *w) {
    while (!waiter_done(w)) {
        ergo_park();
    }
}

/* As waiter_park, but a stopped fiber (a work or a source the runner
   stops) gives up: false. */
static bool waiter_park_stoppable(Waiter *w) {
    for (;;) {
        if (waiter_done(w)) {
            return true;
        }
        if (ergo_fiber_stopping()) {
            return false;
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
    ErgoArena *turn_arena;
    ErgoArenaMark turn_mark;
    ErgoArenaChunk *turn_last_chunk;
    size_t turn_chunks;
    size_t turn_chunk_depth;
    bool turn_active;
} Drainer;

static void drainer(void *arg);
static void drainer_parks(ErgoFiber *f);
static void *open_entry(ErgoActor *a);
static uint32_t push_reserved(ErgoActor *a, uint32_t kind, void *msg, uint32_t epoch);

/* The runner's; ergo_actor_dropped reads the pointer from any fiber. */
static Ext *ext_of(ErgoActor *a) {
    if (a->ext == NULL) {
        __atomic_store_n(&a->ext, (Ext *)pool_zget(CLS_SMALL), __ATOMIC_RELEASE);
    }
    return a->ext;
}

/* On the runner. */
static Last *last_of(ErgoActor *a) {
    Ext *x = ext_of(a);
    if (x->last == NULL) {
        __atomic_store_n(&x->last, (Last *)pool_zget(CLS_LAST), __ATOMIC_RELEASE);
    }
    return x->last;
}

/* Any fiber: NULL until the runner took it. */
static Last *last_read(const ErgoActor *a) {
    Ext *x = __atomic_load_n(&a->ext, __ATOMIC_ACQUIRE);
    return x == NULL ? NULL : __atomic_load_n(&x->last, __ATOMIC_ACQUIRE);
}

static ErgoActor *spawn(const ErgoActorSpec *spec, uint64_t s0, uint64_t s1, uint32_t flags, void *ctx, Kid *up) {
    atomic_store_explicit(&ergo_sched_park_hook, drainer_parks, memory_order_relaxed);
    ErgoActor *a = (ErgoActor *)pool_get(CLS_REC);
    memset(a, 0, sizeof *a);
    /* Capacity 0 is a rendezvous, unless the spec asks for no bound. */
    bool unbounded = (spec->flags & ERGO_ACTOR_UNBOUNDED) != 0u;
    a->capacity = unbounded ? 0u : spec->capacity;
    if (!unbounded && spec->capacity == 0u) {
        flags |= F_RDV;
    }
    atomic_init(&a->tail, &a->stub);
    a->head = &a->stub;
    a->spec = spec;
    a->state[0] = s0;
    a->state[1] = s1;
    a->flags = flags;
    /* The handle and the actor's own life until it ends. */
    atomic_init(&a->refs, 2u);
    a->id = atomic_fetch_add_explicit(&g_ids, 1u, memory_order_relaxed) + 1u;
    ctr_add(pool_tls(), CTR_ACTORS, 1);
    if ((flags & F_SUPERVISED) != 0u) {
        ext_of(a)->decide_ctx = ctx;
    } else if (up != NULL) {
        /* Before the first entry opens: its work may make the child step. */
        ext_of(a)->up = up;
    }
    void *defect = open_entry(a);
    if (defect != NULL) {
        /* The first entry's After defected: the actor's first message ends
           it (crash), before anything sent to it. A bounded mailbox holds
           the slot the runner's take frees. */
        if (a->capacity != 0u) {
            atomic_fetch_add_explicit(&a->count, 1u, memory_order_seq_cst);
        }
        (void)push_reserved(a, K_ENTRY_DEFECT, defect, 0u);
    }
    return a;
}

ErgoActor *ergo_actor_spawn(const ErgoActorSpec *spec, uint64_t s0, uint64_t s1) {
    return spawn(spec, s0, s1, 0u, NULL, NULL);
}

ErgoActor *ergo_actor_supervise(const ErgoActorSpec *spec, uint64_t s0, uint64_t s1, void *decide_ctx) {
    return spawn(spec, s0, s1, spec->decide != NULL ? F_SUPERVISED : 0u, decide_ctx, NULL);
}

void ergo_actor_retain(ErgoActor *a) {
    atomic_fetch_add_explicit(&a->refs, 1u, memory_order_relaxed);
}

void ergo_actor_release(ErgoActor *a) {
    if (atomic_fetch_sub_explicit(&a->refs, 1u, memory_order_acq_rel) == 1u) {
        const ErgoActorSpec *sp = a->spec;
        /* The last state and the last decision are the record's (G4, G5). */
        if (sp->drop_state != NULL) {
            sp->drop_state(a->state[0]);
        }
        /* A Finished or Failed end's value is the record's too (actor.h,
           drop_out): the readers borrowed it until now. */
        if ((a->exit_kind == ERGO_EXIT_FINISHED || a->exit_kind == ERGO_EXIT_FAILED) && a->exit_value != NULL &&
            sp->drop_out != NULL) {
            sp->drop_out(a->exit_value);
        }
        if (a->ext != NULL) {
            Last *l = a->ext->last;
            if (l != NULL) {
                if (l->latest != NULL && sp->drop_out != NULL) {
                    sp->drop_out(l->latest);
                }
                pool_put(CLS_LAST, l);
            }
            pool_put(CLS_SMALL, a->ext);
        }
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

uint32_t ergo_actor_restarts(ErgoActor *a) {
    return a->ext != NULL ? atomic_load_explicit(&a->ext->restarts, memory_order_relaxed) : 0u;
}

uint32_t ergo_actor_senders_waiting(const ErgoActor *a) {
    return atomic_load_explicit(&a->waiters_n, memory_order_seq_cst);
}

static uint32_t flags_of(const ErgoActor *a) {
    return __atomic_load_n(&a->flags, __ATOMIC_ACQUIRE);
}

bool ergo_actor_has_latest(ErgoActor *a) {
    return (flags_of(a) & F_LATEST) != 0u;
}

void *ergo_actor_latest(ErgoActor *a) {
    Last *x = last_read(a);
    if (x == NULL) {
        return NULL;
    }
    spin_lock(&a->lock);
    void *v = x->latest;
    if (v != NULL) {
        a->spec->dup_out(v);
    }
    spin_unlock(&a->lock);
    return v;
}

uint64_t ergo_actor_version(ErgoActor *a) {
    Last *x = last_read(a);
    return 1u + (x == NULL ? 0u : atomic_load_explicit(&x->version, memory_order_relaxed));
}

uint64_t ergo_actor_dropped(const ErgoActor *a) {
    Last *x = last_read(a);
    return x == NULL ? 0u : atomic_load_explicit(&x->stale, memory_order_relaxed);
}

static ErgoFiber *spawn_counted(ErgoFiberFn fn, void *arg) {
    ctr_add(pool_tls(), CTR_STACKS, 1);
    ErgoFiber *f = ergo_spawn(fn, arg);
    if (f == NULL) {
        ergo_os_abort();
    }
    return f;
}

static void spawn_drainer(void) {
    ergo_detach(spawn_counted(drainer, NULL));
}

/* ---- per-drainer turn arena ---- */

enum { DRAINER_ARENA_INIT_CAP = 4096u };

typedef struct DrainerArenaChunk {
    struct DrainerArenaChunk *prev;
    struct DrainerArenaChunk *next;
    size_t cap;
    size_t used;
} DrainerArenaChunk;

typedef struct DrainerArena {
    DrainerArenaChunk *head;
    DrainerArenaChunk *current;
    size_t default_cap;
    size_t used;
    size_t chunks;
} DrainerArena;

static bool drainer_arena_has_rt(void) {
#if !defined(__APPLE__)
    return ergo_arena_create != NULL && ergo_arena_alloc != NULL &&
           ergo_arena_mark != NULL && ergo_arena_reset != NULL &&
           ergo_arena_destroy != NULL;
#else
    return false;
#endif
}

static size_t drainer_arena_fb_hdr_size(void) {
    size_t a = _Alignof(max_align_t);
    return (sizeof(DrainerArenaChunk) + (a - 1u)) & ~(a - 1u);
}

static uint8_t *drainer_arena_fb_data(DrainerArenaChunk *c) {
    return ((uint8_t *)c) + drainer_arena_fb_hdr_size();
}

static void drainer_arena_fb_poison(void *p, size_t n) {
#if defined(ERGO_ASAN)
    if (n > 0u) {
        ASAN_POISON_MEMORY_REGION(p, n);
    }
#else
    (void)p;
    (void)n;
#endif
}

static void drainer_arena_fb_unpoison(void *p, size_t n) {
#if defined(ERGO_ASAN)
    if (n > 0u) {
        ASAN_UNPOISON_MEMORY_REGION(p, n);
    }
#else
    (void)p;
    (void)n;
#endif
}

static DrainerArenaChunk *drainer_arena_fb_alloc_chunk(DrainerArena *a, size_t cap) {
    size_t hdr = drainer_arena_fb_hdr_size();
    if (cap > SIZE_MAX - hdr) {
        return NULL;
    }
    DrainerArenaChunk *c = (DrainerArenaChunk *)ergo_os_alloc(hdr + cap);
    if (c == NULL) {
        return NULL;
    }
    c->prev = NULL;
    c->next = NULL;
    c->cap = cap;
    c->used = 0u;
    a->chunks++;
    drainer_arena_fb_poison(drainer_arena_fb_data(c), cap);
    return c;
}

static bool drainer_arena_fb_is_pow2(size_t x) {
    return x != 0u && (x & (x - 1u)) == 0u;
}

static bool drainer_arena_fb_try_bump(DrainerArena *a, DrainerArenaChunk *c, size_t size, size_t align, void **out_ptr) {
    uintptr_t base = (uintptr_t)drainer_arena_fb_data(c);
    uintptr_t cur = base + (uintptr_t)c->used;
    uintptr_t mask = (uintptr_t)(align - 1u);
    if (cur > UINTPTR_MAX - mask) {
        return false;
    }
    uintptr_t aligned = (cur + mask) & ~mask;
    size_t pad = (size_t)(aligned - cur);
    if (pad > SIZE_MAX - size) {
        return false;
    }
    size_t needed = pad + size;
    if (needed > c->cap - c->used) {
        return false;
    }
    c->used += needed;
    a->used += needed;
    drainer_arena_fb_unpoison((void *)aligned, size);
    *out_ptr = (void *)aligned;
    return true;
}

static DrainerArena *drainer_arena_fb_create(size_t initial_cap) {
    DrainerArena *a = (DrainerArena *)ergo_os_calloc(1u, sizeof(DrainerArena));
    if (a == NULL) {
        return NULL;
    }
    a->default_cap = initial_cap > 0u ? initial_cap : (size_t)DRAINER_ARENA_INIT_CAP;
    if (initial_cap > 0u) {
        DrainerArenaChunk *c = drainer_arena_fb_alloc_chunk(a, initial_cap);
        if (c == NULL) {
            ergo_os_free(a);
            return NULL;
        }
        a->head = c;
        a->current = c;
    }
    return a;
}

static void *drainer_arena_fb_alloc(DrainerArena *a, size_t size, size_t align) {
    if (a == NULL) {
        return NULL;
    }
    if (align == 0u) {
        align = 1u;
    }
    if (!drainer_arena_fb_is_pow2(align)) {
        return NULL;
    }
    void *ptr = NULL;
    if (a->current != NULL && drainer_arena_fb_try_bump(a, a->current, size, align, &ptr)) {
        return ptr;
    }
    while (a->current != NULL && a->current->next != NULL) {
        DrainerArenaChunk *reuse = a->current->next;
        reuse->used = 0u;
        if (drainer_arena_fb_try_bump(a, reuse, size, align, &ptr)) {
            a->current = reuse;
            return ptr;
        }
        DrainerArenaChunk *after = reuse->next;
        a->current->next = after;
        if (after != NULL) {
            after->prev = a->current;
        }
        drainer_arena_fb_unpoison(drainer_arena_fb_data(reuse), reuse->cap);
        ergo_os_free(reuse);
    }
    if (a->current == NULL && a->head != NULL) {
        a->head->used = 0u;
        if (drainer_arena_fb_try_bump(a, a->head, size, align, &ptr)) {
            a->current = a->head;
            return ptr;
        }
    }
    size_t worst_pad = (align > _Alignof(max_align_t)) ? (align - 1u) : 0u;
    if (size > SIZE_MAX - worst_pad) {
        return NULL;
    }
    size_t min_cap = size + worst_pad;
    size_t next_cap = a->current != NULL ? a->current->cap : a->default_cap;
    if (next_cap < a->default_cap) {
        next_cap = a->default_cap;
    }
    while (next_cap < min_cap && next_cap <= SIZE_MAX / 2u) {
        next_cap *= 2u;
    }
    if (next_cap < min_cap) {
        next_cap = min_cap;
    }
    DrainerArenaChunk *fresh = drainer_arena_fb_alloc_chunk(a, next_cap);
    if (fresh == NULL) {
        return NULL;
    }
    if (a->head == NULL) {
        a->head = fresh;
        a->current = fresh;
    } else if (a->current == NULL) {
        fresh->next = a->head;
        a->head->prev = fresh;
        a->head = fresh;
        a->current = fresh;
    } else {
        DrainerArenaChunk *after = a->current->next;
        fresh->prev = a->current;
        fresh->next = after;
        a->current->next = fresh;
        if (after != NULL) {
            after->prev = fresh;
        }
        a->current = fresh;
    }
    if (!drainer_arena_fb_try_bump(a, fresh, size, align, &ptr)) {
        return NULL;
    }
    return ptr;
}

static ErgoArenaMark drainer_arena_fb_mark(const DrainerArena *a) {
    ErgoArenaMark mark;
    mark.chunk = NULL;
    mark.offset = 0u;
    mark.total_used = 0u;
    if (a == NULL) {
        return mark;
    }
    mark.chunk = (ErgoArenaChunk *)a->current;
    mark.offset = a->current != NULL ? a->current->used : 0u;
    mark.total_used = a->used;
    return mark;
}

static void drainer_arena_fb_reset(DrainerArena *a, ErgoArenaMark mark) {
    if (a == NULL) {
        return;
    }
    if (mark.chunk == NULL) {
        a->current = a->head;
        if (a->current != NULL) {
            a->current->used = 0u;
        }
        a->used = 0u;
    } else {
        a->current = (DrainerArenaChunk *)mark.chunk;
        a->current->used = mark.offset;
        a->used = mark.total_used;
    }
    if (a->current != NULL) {
        drainer_arena_fb_poison(drainer_arena_fb_data(a->current) + a->current->used,
                                a->current->cap - a->current->used);
        for (DrainerArenaChunk *c = a->current->next; c != NULL; c = c->next) {
            c->used = 0u;
            drainer_arena_fb_poison(drainer_arena_fb_data(c), c->cap);
        }
    }
}

static void drainer_arena_fb_destroy(DrainerArena *a) {
    if (a == NULL) {
        return;
    }
    DrainerArenaChunk *c = a->head;
    while (c != NULL) {
        DrainerArenaChunk *next = c->next;
        drainer_arena_fb_unpoison(drainer_arena_fb_data(c), c->cap);
        ergo_os_free(c);
        c = next;
    }
    ergo_os_free(a);
}

static Drainer *drainer_arena_self(void) {
    ErgoFiber *f = ergo_fiber_self();
    if (f == NULL || f->fn != drainer || f->arg == NULL) {
        return NULL;
    }
    return (Drainer *)f->arg;
}

static ErgoArena *drainer_arena_ensure(Drainer *d) {
    if (d->turn_arena != NULL) {
        return d->turn_arena;
    }
    if (drainer_arena_has_rt()) {
        d->turn_arena = ergo_arena_create(DRAINER_ARENA_INIT_CAP);
        if (d->turn_arena == NULL) {
            return NULL;
        }
        d->turn_mark = ergo_arena_mark(d->turn_arena);
        d->turn_last_chunk = d->turn_mark.chunk;
        d->turn_chunks = d->turn_mark.chunk != NULL ? 1u : 0u;
        d->turn_chunk_depth = d->turn_chunks;
    } else {
        DrainerArena *fb = drainer_arena_fb_create(DRAINER_ARENA_INIT_CAP);
        if (fb == NULL) {
            return NULL;
        }
        d->turn_arena = (ErgoArena *)fb;
        d->turn_mark = drainer_arena_fb_mark(fb);
        d->turn_last_chunk = d->turn_mark.chunk;
        d->turn_chunks = fb->chunks;
        d->turn_chunk_depth = d->turn_chunks;
    }
    return d->turn_arena;
}

static void drainer_arena_sync_chunks(Drainer *d) {
    if (d == NULL || d->turn_arena == NULL) {
        return;
    }
    if (drainer_arena_has_rt()) {
        ErgoArenaMark now = ergo_arena_mark(d->turn_arena);
        if (now.chunk != NULL && now.chunk != d->turn_last_chunk) {
            d->turn_last_chunk = now.chunk;
            d->turn_chunk_depth++;
            if (d->turn_chunk_depth > d->turn_chunks) {
                d->turn_chunks = d->turn_chunk_depth;
            }
        }
    } else {
        d->turn_chunks = ((const DrainerArena *)d->turn_arena)->chunks;
    }
}

static void drainer_arena_reset(Drainer *d) {
    if (d == NULL || d->turn_arena == NULL) {
        return;
    }
    if (drainer_arena_has_rt()) {
        ergo_arena_reset(d->turn_arena, d->turn_mark);
    } else {
        drainer_arena_fb_reset((DrainerArena *)d->turn_arena, d->turn_mark);
    }
    d->turn_last_chunk = d->turn_mark.chunk;
    d->turn_chunk_depth = d->turn_mark.chunk != NULL ? 1u : 0u;
}

static void drainer_arena_destroy(Drainer *d) {
    if (d == NULL || d->turn_arena == NULL) {
        return;
    }
    if (drainer_arena_has_rt()) {
        ergo_arena_destroy(d->turn_arena);
    } else {
        drainer_arena_fb_destroy((DrainerArena *)d->turn_arena);
    }
    d->turn_arena = NULL;
    d->turn_last_chunk = NULL;
    d->turn_chunks = 0u;
    d->turn_chunk_depth = 0u;
    d->turn_active = false;
}

ErgoArena *ergo_actor_turn_arena(void) {
    Drainer *d = drainer_arena_self();
    if (d == NULL || !d->turn_active) {
        return NULL;
    }
    return drainer_arena_ensure(d);
}

void *ergo_actor_turn_alloc(size_t size, size_t align) {
    Drainer *d = drainer_arena_self();
    if (d == NULL || !d->turn_active) {
        return NULL;
    }
    if (drainer_arena_ensure(d) == NULL) {
        return NULL;
    }
    void *p;
    if (drainer_arena_has_rt()) {
        p = ergo_arena_alloc(d->turn_arena, size, align);
    } else {
        p = drainer_arena_fb_alloc((DrainerArena *)d->turn_arena, size, align);
    }
    if (p != NULL) {
        drainer_arena_sync_chunks(d);
    }
    return p;
}

size_t ergo_actor_turn_arena_chunks(void) {
    Drainer *d = drainer_arena_self();
    if (d == NULL || !d->turn_active) {
        return 0u;
    }
    drainer_arena_sync_chunks(d);
    return d->turn_chunks;
}

/* A drainer whose actor's step parks (an Ask, a wait, a full mailbox) is
   busy until it wakes: if actors wait and no drainer is free, one more
   starts, so a parked step never holds up the actors behind it. Each
   drainer owns its turn_arena on its fiber stack, so a parked step keeps
   its turn scratch intact while any replacement drainer gets its own. */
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

/* ---- the bounded mailbox's waiters (models/mailbox, Admission) ---- */

static void waiters_append(ErgoActor *a, Waiter *w) {
    Waiter *t = a->waiters;
    if (t == NULL) {
        w->next = w;
    } else {
        w->next = t->next;
        t->next = w;
    }
    a->waiters = w;
}

static Waiter *waiters_pop(ErgoActor *a) {
    Waiter *t = a->waiters;
    Waiter *h = t->next;
    if (h == t) {
        a->waiters = NULL;
    } else {
        t->next = h->next;
    }
    atomic_fetch_sub_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
    return h;
}

static bool waiters_remove(ErgoActor *a, Waiter *w) {
    Waiter *t = a->waiters;
    if (t == NULL) {
        return false;
    }
    Waiter *p = t;
    do {
        if (p->next == w) {
            if (w == p) {
                a->waiters = NULL;
            } else {
                p->next = w->next;
                if (t == w) {
                    a->waiters = p;
                }
            }
            atomic_fetch_sub_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
            return true;
        }
        p = p->next;
    } while (p != t);
    return false;
}

/* Under the lock: the head waiter gets the slot. */
static void grant_head(ErgoActor *a) {
    Waiter *h = waiters_pop(a);
    h->granted = 1u;
    waiter_wake(h);
}

static void wake_all_senders(ErgoActor *a) {
    if (a->capacity == 0u) {
        return;
    }
    spin_lock(&a->lock);
    while (a->waiters != NULL) {
        waiter_wake(waiters_pop(a));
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

static bool take_free_slot(ErgoActor *a) {
    uint32_t c = atomic_load_explicit(&a->count, memory_order_seq_cst);
    while (c < a->capacity) {
        if (atomic_compare_exchange_weak_explicit(&a->count, &c, c + 1u, memory_order_seq_cst, memory_order_relaxed)) {
            return true;
        }
    }
    return false;
}

/* A sender reserves a slot first. While nobody waits it takes a free one
   by compare-and-swap; else it takes the lock, announces itself in the
   waiter count before it reads the slot count (so a runner that frees a
   slot after the read sees the announcement), takes a free slot only when
   no one is queued, and otherwise joins the queue's tail and parks until
   the runner hands it a slot: first come, first served. A child's output
   (k) does not wait once its entry's children stop: the parent's runner,
   which frees the slots, then waits for the child's end. */
static bool reserve(ErgoActor *a, const Kid *k) {
    if (atomic_load_explicit(&a->waiters_n, memory_order_seq_cst) == 0u && take_free_slot(a)) {
        return true;
    }
    Waiter w;
    memset(&w, 0, sizeof w);
    w.f = ergo_fiber_self();
    w.kid = k != NULL;
    spin_lock(&a->lock);
    if ((atomic_load_explicit(&a->gate, memory_order_seq_cst) & GATE_CLOSED) != 0u ||
        (k != NULL && (a->ext->kids == KIDS_CLOSED || atomic_load_explicit(&a->epoch, memory_order_relaxed) != k->epoch))) {
        spin_unlock(&a->lock);
        return false;
    }
    atomic_fetch_add_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
    if (a->waiters == NULL && take_free_slot(a)) {
        atomic_fetch_sub_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
        spin_unlock(&a->lock);
        return true;
    }
    waiters_append(a, &w);
    spin_unlock(&a->lock);
    if (!waiter_park_stoppable(&w)) {
        spin_lock(&a->lock);
        bool queued = waiters_remove(a, &w);
        spin_unlock(&a->lock);
        if (!queued) {
            /* Woken meanwhile: its waker still holds w until done. */
            waiter_park(&w);
            if (w.granted != 0u) {
                /* The slot passes on. */
                spin_lock(&a->lock);
                if (a->waiters != NULL) {
                    grant_head(a);
                } else {
                    atomic_fetch_sub_explicit(&a->count, 1u, memory_order_seq_cst);
                }
                spin_unlock(&a->lock);
            }
        }
        return false;
    }
    return w.granted != 0u;
}

/* A slot for a sender that cannot park (a timer's fire): free, with nobody
   queued. */
static bool try_reserve(ErgoActor *a) {
    spin_lock(&a->lock);
    bool ok = a->waiters == NULL && take_free_slot(a);
    spin_unlock(&a->lock);
    return ok;
}

/* The runner frees a slot at each take. With nobody waiting it lowers the
   count and looks again, handing the slot to a sender that queued in
   between; with somebody waiting the slot passes to the queue's head and
   the count stays, so no later sender's swap can take it. */
static void release_slot(ErgoActor *a) {
    if (atomic_load_explicit(&a->waiters_n, memory_order_seq_cst) == 0u) {
        atomic_fetch_sub_explicit(&a->count, 1u, memory_order_seq_cst);
        if (atomic_load_explicit(&a->waiters_n, memory_order_seq_cst) == 0u) {
            return;
        }
        spin_lock(&a->lock);
        while (a->waiters != NULL && take_free_slot(a)) {
            grant_head(a);
        }
        spin_unlock(&a->lock);
        return;
    }
    spin_lock(&a->lock);
    if (a->waiters != NULL) {
        grant_head(a);
    } else {
        atomic_fetch_sub_explicit(&a->count, 1u, memory_order_seq_cst);
    }
    spin_unlock(&a->lock);
}

/* ---- the mailbox ---- */

static uint32_t push_reserved(ErgoActor *a, uint32_t kind, void *msg, uint32_t epoch) {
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
    n->kind = kind;
    n->epoch = epoch;
    Node *prev = atomic_exchange_explicit(&a->tail, n, memory_order_acq_rel);
    /* The send's linearization point: the runner sees n from here on. */
    atomic_store_explicit(&prev->next, n, memory_order_seq_cst);
    atomic_fetch_sub_explicit(&a->gate, 1u, memory_order_release);
    activate(a);
    return ERGO_SEND_OK;
}

/* A send to a rendezvous mailbox (models/mailbox Admission at capacity
   0; runtime/v1 mailbox.go): the node goes in at once, carrying a Rdv,
   and the sender parks until the runner takes it (OK) or admission's
   close turns it away (Stopped, the message still the sender's). A
   sender stopped while parked gives up the same way unless the take came
   first. It counts among the senders waiting until the runner reaches
   its node (the runner lowers the count: once the take is seen, the
   actor may be gone, so the sender touches only v). */
static uint32_t rdv_push(ErgoActor *a, uint32_t kind, void *msg, uint32_t epoch) {
    Rdv *v = (Rdv *)pool_zget(CLS_SMALL);
    v->w.f = ergo_fiber_self();
    v->msg = msg;
    atomic_fetch_add_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
    uint32_t r = ERGO_SEND_STOPPED;
    if (push_reserved(a, kind | K_RDV, v, epoch) != ERGO_SEND_OK) {
        atomic_fetch_sub_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
        pool_put(CLS_SMALL, v);
    } else if (!waiter_park_stoppable(&v->w)) {
        spin_lock(&v->w.lk);
        bool taken = v->w.done != 0u;
        if (!taken) {
            v->gone = 1u;
        }
        spin_unlock(&v->w.lk);
        if (taken) {
            r = v->w.granted != 0u ? ERGO_SEND_OK : ERGO_SEND_STOPPED;
            pool_put(CLS_SMALL, v);
        }
    } else {
        r = v->w.granted != 0u ? ERGO_SEND_OK : ERGO_SEND_STOPPED;
        pool_put(CLS_SMALL, v);
    }
    return r;
}

/* The runner reached a rendezvous node: nd becomes the plain node of the
   message and its sender learns OK (take) or Stopped (!take). false: the
   message is not the runner's (turned away, or its sender gave up). */
static bool rdv_settle(ErgoActor *a, Node *nd, bool take) {
    Rdv *v = (Rdv *)nd->msg;
    atomic_fetch_sub_explicit(&a->waiters_n, 1u, memory_order_seq_cst);
    spin_lock(&v->w.lk);
    if (v->gone != 0u) {
        spin_unlock(&v->w.lk);
        pool_put(CLS_SMALL, v);
        return false;
    }
    nd->msg = v->msg;
    nd->kind &= ~K_RDV;
    v->w.granted = take ? 1u : 0u;
    if (v->w.f != ergo_fiber_self()) {
        ergo_wake(v->w.f);
    }
    v->w.done = 1u;
    /* The last touch of v: its sender frees it once it reads done. */
    spin_unlock(&v->w.lk);
    return take;
}

static uint32_t push(ErgoActor *a, uint32_t kind, void *msg, uint32_t epoch) {
    if ((flags_of(a) & F_RDV) != 0u && (kind == K_SEND || kind == K_WORK)) {
        return rdv_push(a, kind, msg, epoch);
    }
    if (a->capacity != 0u && !reserve(a, NULL)) {
        return ERGO_SEND_STOPPED;
    }
    return push_reserved(a, kind, msg, epoch);
}

/* A child's signal to its parent, tagged with the child's entry. */
static uint32_t kid_push(const Kid *k, uint32_t kind, void *msg) {
    ErgoActor *p = k->parent;
    if (p->capacity != 0u && !reserve(p, k)) {
        return ERGO_SEND_STOPPED;
    }
    return push_reserved(p, kind, msg, k->epoch);
}

/* Under a's lock: the children's outputs waiting for room are turned
   away; they are of an entry that ended. */
static void cut_kid_waiters(ErgoActor *a) {
    for (;;) {
        Waiter *t = a->waiters;
        Waiter *found = NULL;
        if (t != NULL) {
            Waiter *p = t;
            do {
                if (p->kid != 0u) {
                    found = p;
                    break;
                }
                p = p->next;
            } while (p != t);
        }
        if (found == NULL) {
            return;
        }
        (void)waiters_remove(a, found);
        waiter_wake(found);
    }
}

uint32_t ergo_actor_send(ErgoActor *a, void *msg) {
    return push(a, K_SEND, msg, 0u);
}

/* The runner only. A sender between its exchange and its link reads as
   empty: it activates the actor after the link. */
static bool take(ErgoActor *a, Node *out) {
    Node *h = a->head;
    Node *n = atomic_load_explicit(&h->next, memory_order_acquire);
    if (n == NULL) {
        return false;
    }
    out->msg = n->msg;
    out->kind = n->kind;
    out->epoch = n->epoch;
    a->head = n;
    if (h != &a->stub) {
        pool_put(CLS_NODE, h);
    }
    if (a->capacity != 0u) {
        release_slot(a);
    }
    return true;
}

static void drop_msg(ErgoActor *a, void *m) {
    if (a->spec->drop != NULL) {
        a->spec->drop(m);
    }
}

static void answer(Reply *r, uint32_t status, void *value) {
    r->status = status;
    r->answer = value;
    waiter_wake(&r->w);
}

/* A State read's answer, on the runner: the state words, with the S
   retained for the reader, so the next commit's release leaves it its
   own (G4). */
static void answer_state(ErgoActor *a, Reply *r, uint32_t status) {
    r->state[0] = a->state[0];
    r->state[1] = a->state[1];
    if (a->spec->dup_state != NULL) {
        a->spec->dup_state(a->state[0]);
    }
    answer(r, status, NULL);
}

/* A step's or a restart's state, after it ran: the S it replaced is
   released (the runtime owns state[0]), and a commit is counted (G5). */
static void commit_state(ErgoActor *a, uint64_t old, bool commit) {
    if (a->state[0] != old && a->spec->drop_state != NULL) {
        a->spec->drop_state(old);
    }
    if (commit) {
        atomic_fetch_add_explicit(&last_of(a)->version, 1u, memory_order_relaxed);
    }
}

/* A stepped signal's decision (rule 12): hasLatest, and its value kept as
   latest with a reference of the actor's own when the spec has dup_out. */
static void keep_latest(ErgoActor *a, void *o) {
    const ErgoActorSpec *sp = a->spec;
    if ((flags_of(a) & F_LATEST) == 0u) {
        __atomic_fetch_or(&a->flags, F_LATEST, __ATOMIC_RELEASE);
    }
    if (sp->dup_out == NULL) {
        return;
    }
    if (o != NULL) {
        sp->dup_out(o);
    }
    Last *x = last_of(a);
    spin_lock(&a->lock);
    void *old = x->latest;
    x->latest = o;
    spin_unlock(&a->lock);
    if (old != NULL && sp->drop_out != NULL) {
        sp->drop_out(old);
    }
}

uint32_t ergo_actor_ask(ErgoActor *a, void *msg, void **out) {
    Reply r;
    memset(&r, 0, sizeof r);
    r.w.f = ergo_fiber_self();
    r.msg = msg;
    if (push(a, K_ASK, &r, 0u) != ERGO_SEND_OK) {
        drop_msg(a, msg);
        return ERGO_SEND_STOPPED;
    }
    waiter_park(&r.w);
    if (out != NULL) {
        *out = r.answer;
    }
    return r.status;
}

uint32_t ergo_actor_live_state(ErgoActor *a, uint64_t out[2]) {
    Reply r;
    memset(&r, 0, sizeof r);
    r.w.f = ergo_fiber_self();
    if (push(a, K_STATE, &r, 0u) != ERGO_SEND_OK) {
        (void)ergo_actor_wait(a, NULL);
        ergo_actor_state(a, out);
        if (a->spec->dup_state != NULL) {
            a->spec->dup_state(out[0]);
        }
        return ERGO_SEND_STOPPED;
    }
    waiter_park(&r.w);
    out[0] = r.state[0];
    out[1] = r.state[1];
    return r.status;
}

uint32_t ergo_actor_feed(ErgoActor *a, ErgoActorSource run, void *env, ErgoActorDrop drop_env) {
    Feed *f = (Feed *)pool_zget(CLS_SMALL);
    f->run = run;
    f->env = env;
    f->drop = drop_env;
    f->a = a;
    if (push(a, K_FEED, f, 0u) != ERGO_SEND_OK) {
        pool_put(CLS_SMALL, f);
        return ERGO_SEND_STOPPED;
    }
    return ERGO_SEND_OK;
}

/* ---- timers, works and sources ---- */

static void timer_done(TimerRec *t, bool delivered) {
    ErgoActor *a = t->a;
    if (!delivered && t->signal != NULL) {
        drop_msg(a, t->signal);
    }
    ergo_actor_release(a);
    pool_put(CLS_TIMER, t);
}

/* A timer whose mailbox was full waits for room as a sender does. */
static void timer_push(void *arg) {
    TimerRec *t = (TimerRec *)arg;
    timer_done(t, push(t->a, K_TIMER, t->signal, t->epoch) == ERGO_SEND_OK);
    ctr_add(pool_tls(), CTR_STACKS, -1);
}

static void timer_fire(ErgoIoOp *op, bool fired) {
    TimerRec *t = (TimerRec *)op;
    ErgoActor *a = t->a;
    if (!fired || atomic_load_explicit(&a->status, memory_order_acquire) == ST_DEAD ||
        atomic_load_explicit(&a->epoch, memory_order_acquire) != t->epoch) {
        timer_done(t, false);
        return;
    }
    if (a->capacity != 0u && !try_reserve(a)) {
        ergo_detach(spawn_counted(timer_push, t));
        return;
    }
    timer_done(t, push_reserved(a, K_TIMER, t->signal, t->epoch) == ERGO_SEND_OK);
}

static void arm_timer(ErgoActor *a, int64_t delay, void *signal) {
    TimerRec *t = (TimerRec *)pool_zget(CLS_TIMER);
    ergo_actor_retain(a);
    t->a = a;
    t->signal = signal;
    t->epoch = atomic_load_explicit(&a->epoch, memory_order_relaxed);
    ergo_timer_arm(&t->op, ergo_now() + (uint64_t)delay, timer_fire);
}

static void work_main(void *arg) {
    ErgoActorWork *w = (ErgoActorWork *)arg;
    uint32_t res = w->a->spec->work_run(w, w->env);
    if (res == ERGO_STEP_DEFECTED && push(w->a, K_DEFECT, (void *)(uintptr_t)ERGO_REASON_WORK, 0u) == ERGO_SEND_OK) {
        res |= W_PUSHED;
    }
    ctr_add(pool_tls(), CTR_STACKS, -1);
    /* The last touch of w: after the unlock the runner may free it. */
    spin_lock(&w->lk);
    w->result = res;
    w->over = 1u;
    if (w->joiner != NULL) {
        waiter_wake(w->joiner);
    }
    spin_unlock(&w->lk);
}

uint32_t ergo_actor_work_send(ErgoActorWork *w, void *msg) {
    if (ergo_fiber_stopping()) {
        return ERGO_SEND_STOPPED;
    }
    return push(w->a, K_WORK, msg, w->epoch);
}

ErgoActor *ergo_actor_work_actor(ErgoActorWork *w) {
    return w->a;
}

/* Opens the entry of the committed state: arms its timer, starts its work.
   Not NULL: the After's defect (ERGO_TIMER_DEFECT); nothing opened. */
static void *open_entry(ErgoActor *a) {
    const ErgoActorSpec *sp = a->spec;
    if (sp->leave != NULL) {
        __atomic_fetch_and(&a->flags, ~F_LEFT, __ATOMIC_RELEASE);
    }
    if (a->ext != NULL) {
        spin_lock(&a->lock);
        if (a->ext->kids == KIDS_CLOSED) {
            a->ext->kids = NULL;
        }
        spin_unlock(&a->lock);
    }
    if (sp->after != NULL) {
        void *sig = NULL;
        int64_t d = sp->after(a->state, &sig);
        if (d == ERGO_TIMER_DEFECT) {
            return sig;
        }
        if (d >= 0) {
            arm_timer(a, d, sig);
        }
    }
    if (sp->work_of != NULL) {
        void *env = sp->work_of(a->state);
        if (env != NULL) {
            ErgoActorWork *w = (ErgoActorWork *)pool_zget(CLS_SMALL);
            w->a = a;
            w->env = env;
            w->epoch = atomic_load_explicit(&a->epoch, memory_order_relaxed);
            ext_of(a)->work = w;
            /* f is read under lk only, so the store needs it too: the
               work may end before this returns. */
            ErgoFiber *f = spawn_counted(work_main, w);
            spin_lock(&w->lk);
            w->f = f;
            spin_unlock(&w->lk);
            ergo_detach(f);
        }
    }
    return NULL;
}

/* The open entry's exit action, unless it ran (rule 18; Go's leaveEntry). */
static void leave_entry(ErgoActor *a) {
    if (a->spec->leave == NULL || (flags_of(a) & F_LEFT) != 0u) {
        return;
    }
    __atomic_fetch_or(&a->flags, F_LEFT, __ATOMIC_RELEASE);
    a->spec->leave(a, a->state);
}

/* Stops the open entry's work and waits for its end (rule 5): true when it
   defected and its defect did not reach the mailbox (the runner's then). */
static bool stop_work(ErgoActor *a) {
    if (a->ext == NULL || a->ext->work == NULL) {
        return false;
    }
    ErgoActorWork *w = a->ext->work;
    a->ext->work = NULL;
    spin_lock(&w->lk);
    if (w->over == 0u) {
        Waiter j;
        memset(&j, 0, sizeof j);
        j.f = ergo_fiber_self();
        w->joiner = &j;
        ergo_fiber_stop(w->f);
        spin_unlock(&w->lk);
        waiter_park(&j);
        /* Its waker unlocks after the wake. */
        spin_lock(&w->lk);
    }
    spin_unlock(&w->lk);
    bool lost = w->result == ERGO_STEP_DEFECTED;
    pool_put(CLS_SMALL, w);
    return lost;
}

/* Stops the open entry's children (rule 13), the last started first, and
   waits for each end; each child stops its own children first, in its
   end. No child starts until the next entry opens, and the outputs that
   wait for room are turned away. true: a child's defect did not reach the
   mailbox, so it is the runner's. */
static bool stop_kids(ErgoActor *a) {
    Ext *x = a->ext;
    if (x == NULL) {
        return false;
    }
    spin_lock(&a->lock);
    Kid *k = x->kids;
    x->kids = KIDS_CLOSED;
    if (k != NULL && k != KIDS_CLOSED) {
        cut_kid_waiters(a);
    }
    spin_unlock(&a->lock);
    if (k == KIDS_CLOSED) {
        return false;
    }
    bool lost = false;
    while (k != NULL) {
        Kid *n = k->next;
        ErgoActor *c;
        while ((c = atomic_load_explicit(&k->child, memory_order_acquire)) == NULL) {
            /* Its start runs on the work's fiber. */
            ergo_yield();
        }
        ergo_actor_stop(c);
        (void)ergo_actor_wait(c, NULL);
        c->ext->up = NULL;
        if (atomic_load_explicit(&k->lost, memory_order_acquire) != 0u) {
            lost = true;
        }
        ergo_actor_release(c);
        pool_put(CLS_SMALL, k);
        k = n;
    }
    return lost;
}

ErgoActor *ergo_actor_child(ErgoActorWork *w, const ErgoActorSpec *spec, uint64_t s0, uint64_t s1, ErgoActorToParent to_parent) {
    ErgoActor *p = w->a;
    if (ergo_fiber_stopping()) {
        return NULL;
    }
    Kid *k = (Kid *)pool_zget(CLS_SMALL);
    k->parent = p;
    k->to_parent = to_parent;
    k->epoch = w->epoch;
    spin_lock(&p->lock);
    bool open = p->ext->kids != KIDS_CLOSED && atomic_load_explicit(&p->epoch, memory_order_relaxed) == w->epoch;
    if (open) {
        k->next = p->ext->kids;
        p->ext->kids = k;
    }
    spin_unlock(&p->lock);
    if (!open) {
        pool_put(CLS_SMALL, k);
        return NULL;
    }
    ErgoActor *c = spawn(spec, s0, s1, 0u, NULL, k);
    /* The entry's reference. */
    ergo_actor_retain(c);
    atomic_store_explicit(&k->child, c, memory_order_release);
    return c;
}

/* A child's output, to its parent as a signal of the child's entry. */
static Kid *up_of(const ErgoActor *a) {
    return (flags_of(a) & F_SUPERVISED) == 0u && a->ext != NULL ? a->ext->up : NULL;
}

static void deliver(Kid *k, const void *out) {
    void *m = k->to_parent(out);
    if (m != NULL && kid_push(k, K_WORK, m) != ERGO_SEND_OK) {
        drop_msg(k->parent, m);
    }
}

static void feed_main(void *arg) {
    Feed *f = (Feed *)arg;
    if (f->run(f->a, f->env) == ERGO_STEP_DEFECTED &&
        push(f->a, K_DEFECT, (void *)(uintptr_t)ERGO_REASON_WORK, 0u) != ERGO_SEND_OK) {
        atomic_store_explicit(&f->a->ext->late, 1u, memory_order_release);
    }
    f->env = NULL;
    ctr_add(pool_tls(), CTR_STACKS, -1);
}

static void start_feed(ErgoActor *a, Feed *f) {
    Ext *x = ext_of(a);
    f->next = x->feeds;
    x->feeds = f;
    f->f = spawn_counted(feed_main, f);
}

/* The sources last (rule 14): admission is closed, so each one's next send
   fails Stopped; the stop cancels a wait it is in. */
static void stop_feeds(ErgoActor *a) {
    Feed *f = a->ext->feeds;
    a->ext->feeds = NULL;
    while (f != NULL) {
        Feed *n = f->next;
        ergo_fiber_stop(f->f);
        (void)ergo_join(f->f);
        pool_put(CLS_SMALL, f);
        f = n;
    }
}

/* ---- the heap ---- */

void *ergo_actor_take_bytes(size_t size) {
    ErgoActor *a = ergo_actor_self();
    if (a == NULL) {
        return NULL;
    }
    size = (size + 15u) & ~(size_t)15u;
    uint64_t limit = a->spec->limit_bytes;
    if (limit != 0u && a->used + size > limit) {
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
        HChunk *c = (HChunk *)ergo_os_alloc(cs);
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
        ergo_os_free(c);
        c = next;
    }
    a->chunks = NULL;
    a->cur = a->end = NULL;
    a->used = 0u;
    if (n != 0) {
        ctr_add(pool_tls(), CTR_HEAP, -n);
    }
}

/* ---- the end ---- */

static bool normal_exit(uint32_t kind) {
    return kind == ERGO_EXIT_FINISHED || kind == ERGO_EXIT_HALTED;
}

static void finish(ErgoActor *a, uint32_t kind, void *value, uint32_t reason) {
    atomic_fetch_or_explicit(&a->gate, GATE_CLOSED, memory_order_seq_cst);
    wake_all_senders(a);
    while ((atomic_load_explicit(&a->gate, memory_order_acquire) & ~GATE_CLOSED) != 0u) {
        ergo_yield();
    }
    Ext *x = a->ext;
    if (x != NULL) {
        /* The children, the work, then the sources (rules 13, 5 and 14):
           a defect of any of them that did not reach the mailbox is the
           exit's. */
        if (stop_kids(a) && normal_exit(kind)) {
            kind = ERGO_EXIT_DEFECTED;
            reason = ERGO_REASON_CHILD;
        }
        if (stop_work(a) && normal_exit(kind)) {
            kind = ERGO_EXIT_DEFECTED;
            reason = ERGO_REASON_WORK;
        }
    }
    /* Go's order (finish; testdata/tla/ActorCloEnd.tla): the exit action,
       the sources, the end's actions, then the queue, then the end. */
    leave_entry(a);
    if (x != NULL) {
        stop_feeds(a);
        if (atomic_load_explicit(&x->late, memory_order_acquire) != 0u && normal_exit(kind)) {
            kind = ERGO_EXIT_DEFECTED;
            reason = ERGO_REASON_WORK;
        }
    }
    if (a->spec->ending != NULL) {
        a->spec->ending(a, a->state);
    }
    /* What is queued: a send's, a timer's and a work's signal are dropped,
       an Ask is answered Stopped, a State read gets the last state and
       Stopped, a source never starts, and a defect is never dropped. */
    Node nd;
    while (take(a, &nd)) {
        if ((nd.kind & K_RDV) != 0u) {
            /* A rendezvous send never taken: Stopped, its message its own. */
            (void)rdv_settle(a, &nd, false);
            continue;
        }
        switch (nd.kind) {
        case K_ASK: {
            Reply *r = (Reply *)nd.msg;
            drop_msg(a, r->msg);
            answer(r, ERGO_SEND_STOPPED, NULL);
            break;
        }
        case K_STATE: {
            Reply *r = (Reply *)nd.msg;
            answer_state(a, r, ERGO_SEND_STOPPED);
            break;
        }
        case K_FEED: {
            Feed *f = (Feed *)nd.msg;
            if (f->drop != NULL) {
                f->drop(f->env);
            }
            pool_put(CLS_SMALL, f);
            break;
        }
        case K_DEFECT:
            if (normal_exit(kind)) {
                kind = ERGO_EXIT_DEFECTED;
                reason = (uint32_t)(uintptr_t)nd.msg;
            }
            break;
        case K_ENTRY_DEFECT:
            if (normal_exit(kind)) {
                kind = ERGO_EXIT_DEFECTED;
                value = nd.msg;
                reason = ERGO_REASON_NONE;
            }
            break;
        default:
            drop_msg(a, nd.msg);
            break;
        }
    }
    if (a->head != &a->stub) {
        pool_put(CLS_NODE, a->head);
        a->head = &a->stub;
        atomic_store_explicit(&a->tail, &a->stub, memory_order_relaxed);
    }
    heap_free(a);
    Kid *up = up_of(a);
    if (up != NULL && kind == ERGO_EXIT_DEFECTED &&
        kid_push(up, K_DEFECT, (void *)(uintptr_t)ERGO_REASON_CHILD) != ERGO_SEND_OK) {
        /* The parent is stopping it: the parent's stop raises it. */
        atomic_store_explicit(&up->lost, 1u, memory_order_release);
    }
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

/* A defect: the end, or a supervised actor's restart (rule 16). true when
   the actor ended. The crashed incarnation's work stops (its defect is
   the crash's), its queued Asks are answered Stopped, its queued State
   reads get its last state, its queued sources start and its other
   signals are dropped; the epoch moves on; after decide's wait the fresh
   state's first entry opens. A defect of fresh is a crash too. */
static bool crash(ErgoActor *a, void *value, uint32_t reason) {
    for (;;) {
        if ((flags_of(a) & F_SUPERVISED) == 0u || atomic_load_explicit(&a->stopreq, memory_order_acquire) != REQ_NONE ||
            (atomic_load_explicit(&a->gate, memory_order_acquire) & GATE_CLOSED) != 0u) {
            finish(a, ERGO_EXIT_DEFECTED, value, reason);
            return true;
        }
        int64_t wait = a->spec->decide(a->ext->decide_ctx, a);
        if (wait < 0) {
            finish(a, ERGO_EXIT_DEFECTED, value, reason);
            return true;
        }
        /* The incarnation's children, then its work: their defects are
           the crash's. */
        (void)stop_kids(a);
        (void)stop_work(a);
        leave_entry(a);
        /* What was queued before the crash: an envelope admitted after this
           look is the next incarnation's. */
        Node *last = atomic_load_explicit(&a->tail, memory_order_seq_cst);
        Node nd;
        while (a->head != last) {
            if (!take(a, &nd)) {
                /* A sender between its exchange and its link. */
                ergo_yield();
                continue;
            }
            switch (nd.kind) {
            case K_ASK: {
                Reply *r = (Reply *)nd.msg;
                drop_msg(a, r->msg);
                answer(r, ERGO_SEND_STOPPED, NULL);
                break;
            }
            case K_STATE: {
                Reply *r = (Reply *)nd.msg;
                answer_state(a, r, ERGO_SEND_OK);
                break;
            }
            case K_FEED:
                start_feed(a, (Feed *)nd.msg);
                break;
            case K_DEFECT:
            case K_ENTRY_DEFECT:
                break;
            default:
                if ((nd.kind & K_RDV) != 0u) {
                    /* A rendezvous send was never taken: it waits on for
                       the next incarnation, behind what came after the
                       crash, as a waiting Push of Go's mailbox does. */
                    if (push_reserved(a, nd.kind, nd.msg, nd.epoch) != ERGO_SEND_OK) {
                        (void)rdv_settle(a, &nd, false);
                    }
                    break;
                }
                drop_msg(a, nd.msg);
                break;
            }
        }
        heap_free(a);
        atomic_store_explicit(&a->epoch, atomic_load_explicit(&a->epoch, memory_order_relaxed) + 1u, memory_order_release);
        if (wait > 0) {
            (void)ergo_sleep((uint64_t)wait);
            if (atomic_load_explicit(&a->stopreq, memory_order_acquire) != REQ_NONE ||
                (atomic_load_explicit(&a->gate, memory_order_acquire) & GATE_CLOSED) != 0u) {
                finish(a, ERGO_EXIT_HALTED, NULL, ERGO_REASON_NONE);
                return true;
            }
        }
        atomic_fetch_add_explicit(&a->ext->restarts, 1u, memory_order_relaxed);
        uint64_t s_old = a->state[0];
        uint32_t fresh_bad = a->spec->fresh != NULL ? a->spec->fresh(a, a->state) : 0u;
        /* The fresh state is published, as Go's restart does. */
        commit_state(a, s_old, fresh_bad == 0u);
        if (fresh_bad != 0u) {
            value = NULL;
            reason = ERGO_REASON_FRESH;
            continue;
        }
        void *defect = open_entry(a);
        if (defect != NULL) {
            value = defect;
            reason = ERGO_REASON_NONE;
            continue;
        }
        return false;
    }
}

/* A new entry (Enter, Emit): the old one's children stop, then its work
   (rule 13), its timer goes stale with the epoch, and the new one opens.
   Not ERGO_REASON_NONE: a defect of a child or of the work that reached no
   mailbox, the actor's own. *defect: the new entry's After defected. */
static uint32_t enter(ErgoActor *a, void **defect) {
    bool lost = stop_kids(a);
    if (stop_work(a)) {
        return ERGO_REASON_WORK;
    }
    if (lost) {
        return ERGO_REASON_CHILD;
    }
    atomic_store_explicit(&a->epoch, atomic_load_explicit(&a->epoch, memory_order_relaxed) + 1u, memory_order_release);
    *defect = open_entry(a);
    return ERGO_REASON_NONE;
}

/* Steps one node; true when the actor ended. */
static bool handle(ErgoActor *a, Node *nd) {
    const ErgoActorSpec *sp = a->spec;
    Reply *r = NULL;
    if ((nd->kind & K_RDV) != 0u &&
        !rdv_settle(a, nd, (atomic_load_explicit(&a->gate, memory_order_acquire) & GATE_CLOSED) == 0u)) {
        /* Turned away by admission's close (a Drain), or given up. */
        return false;
    }
    void *m = nd->msg;
    switch (nd->kind) {
    case K_STATE:
        r = (Reply *)m;
        answer_state(a, r, ERGO_SEND_OK);
        return false;
    case K_FEED:
        start_feed(a, (Feed *)m);
        return false;
    case K_DEFECT:
        return crash(a, NULL, (uint32_t)(uintptr_t)m);
    case K_ENTRY_DEFECT:
        return crash(a, m, ERGO_REASON_NONE);
    case K_TIMER:
    case K_WORK:
        if (nd->epoch != atomic_load_explicit(&a->epoch, memory_order_relaxed)) {
            drop_msg(a, m);
            atomic_fetch_add_explicit(&last_of(a)->stale, 1u, memory_order_relaxed);
            return false;
        }
        break;
    case K_ASK:
        r = (Reply *)m;
        m = r->msg;
        break;
    default:
        break;
    }
    Drainer *d = drainer_arena_self();
    if (d != NULL) {
        d->turn_active = true;
    }
    void *o = NULL;
    uint64_t s_old = a->state[0];
    uint32_t st = sp->step(a, a->state, m, &o);
    commit_state(a, s_old, st == ERGO_STEP_CONTINUE || st == ERGO_STEP_ENTERED);
    if (d != NULL) {
        d->turn_active = false;
        if (d->turn_arena != NULL) {
            drainer_arena_reset(d);
        }
    }
    bool decided = st == ERGO_STEP_CONTINUE || st == ERGO_STEP_KEPT || st == ERGO_STEP_ENTERED || st == ERGO_STEP_FINISHED;
    if (o != NULL && decided) {
        /* A child's output goes to its parent first (rule 15). */
        Kid *k = up_of(a);
        if (k != NULL) {
            deliver(k, o);
        }
    }
    if (decided) {
        /* Before the answer and the entry's change, as Go sets latest. */
        keep_latest(a, o);
    }
    switch (st) {
    case ERGO_STEP_CONTINUE:
    case ERGO_STEP_KEPT:
    case ERGO_STEP_ENTERED: {
        void *defect = NULL;
        if (st == ERGO_STEP_ENTERED && sp->leave != NULL) {
            /* The step ran the exit action of the entry it left. */
            __atomic_fetch_or(&a->flags, F_LEFT, __ATOMIC_RELEASE);
        }
        uint32_t why = st == ERGO_STEP_ENTERED ? enter(a, &defect) : ERGO_REASON_NONE;
        if (why != ERGO_REASON_NONE || defect != NULL) {
            if (o != NULL && sp->drop_out != NULL) {
                sp->drop_out(o);
            }
            if (r != NULL) {
                answer(r, ERGO_SEND_STOPPED, NULL);
            }
            return crash(a, defect, why);
        }
        if (r != NULL) {
            answer(r, ERGO_SEND_OK, o);
        } else if (o != NULL && sp->drop_out != NULL) {
            sp->drop_out(o);
        }
        return false;
    }
    case ERGO_STEP_FINISHED:
        /* Admission closes before the answer (rule 8): a caller that has
           the Done can no longer have a Send admitted and then dropped. */
        atomic_fetch_or_explicit(&a->gate, GATE_CLOSED, memory_order_seq_cst);
        if (r != NULL) {
            /* The asker's own reference, taken before answer can wake it:
               the record keeps the exit's (actor.h). */
            if (o != NULL && sp->dup_out != NULL) {
                sp->dup_out(o);
            }
            answer(r, ERGO_SEND_OK, o);
        }
        finish(a, ERGO_EXIT_FINISHED, o, ERGO_REASON_NONE);
        return true;
    case ERGO_STEP_FAILED:
        if (r != NULL) {
            answer(r, ERGO_SEND_FAILED, o);
            return false;
        }
        finish(a, ERGO_EXIT_FAILED, o, ERGO_REASON_NONE);
        return true;
    default:
        if (r != NULL) {
            answer(r, ERGO_SEND_STOPPED, NULL);
        }
        return crash(a, o, ERGO_REASON_NONE);
    }
}

/* Runs a until its mailbox is empty or it ends. */
static void run_actor(ErgoActor *a) {
    for (;;) {
        uint32_t n = 0u;
        for (;;) {
            uint32_t req = atomic_load_explicit(&a->stopreq, memory_order_acquire);
            if (req != REQ_NONE) {
                finish(a, req == REQ_KILL ? ERGO_EXIT_DEFECTED : ERGO_EXIT_HALTED, NULL, req == REQ_KILL ? ERGO_REASON_LINKED : ERGO_REASON_NONE);
                return;
            }
            Node nd;
            if (!take(a, &nd)) {
                if (atomic_load_explicit(&a->tail, memory_order_seq_cst) != a->head) {
                    /* A sender between its exchange and its link. */
                    ergo_yield();
                    continue;
                }
                uint32_t g = atomic_load_explicit(&a->gate, memory_order_seq_cst);
                if ((g & GATE_CLOSED) != 0u) {
                    /* A Drain: once the senders inside the gate are done and
                       nothing is queued, the actor ends. */
                    if ((g & ~GATE_CLOSED) != 0u) {
                        ergo_yield();
                        continue;
                    }
                    if (atomic_load_explicit(&a->tail, memory_order_seq_cst) == a->head) {
                        finish(a, ERGO_EXIT_HALTED, NULL, ERGO_REASON_NONE);
                        return;
                    }
                    continue;
                }
                break;
            }
            if (handle(a, &nd)) {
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
           whose exchange comes after this look sees Idle after its link. A
           Drain that closed the gate meanwhile takes the actor back too. */
        Node *h = a->head;
        atomic_store_explicit(&a->status, ST_IDLE, memory_order_seq_cst);
        if (atomic_load_explicit(&a->tail, memory_order_seq_cst) == h &&
            atomic_load_explicit(&a->stopreq, memory_order_seq_cst) == REQ_NONE &&
            (atomic_load_explicit(&a->gate, memory_order_seq_cst) & GATE_CLOSED) == 0u) {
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
    Drainer d;
    memset(&d, 0, sizeof d);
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
    drainer_arena_destroy(&d);
    ergo_fiber_self()->arg = NULL;
    ctr_add(pool_tls(), CTR_STACKS, -1);
}

uint32_t ergo_actor_drain(ErgoActor *a, void **value) {
    atomic_fetch_or_explicit(&a->gate, GATE_CLOSED, memory_order_seq_cst);
    wake_all_senders(a);
    activate(a);
    return ergo_actor_wait(a, value);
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

/* actor.Actor's handle on the native route (std/native.externs: the t row
   runtime/v1.Actor, kind actor; docs/specs/native-backend/actor-rows.md,
   rows 2, 2a, 2d and 3). A handle is a counted cell whose payload starts
   with its drop routine (ergo_handle_drop) and holds one reference to the
   actor: copies of the handle share the cell, and its last drop releases
   the actor (ergo_actor_release). */
typedef struct ActorHandle {
    ErgoDropFn drop;
    ErgoActor *actor;
} ActorHandle;

enum { ACTOR_HANDLE_TAG = 0x414354u };

static void actor_handle_drop(void *p) { ergo_actor_release(((ActorHandle *)p)->actor); }

static ErgoActor *actor_of_handle(void *h) { return ((ActorHandle *)h)->actor; }

/* start (MachineSupervise): an actor of the machine site's spec with the
   first state's words, supervised when the site restarts (decide_ctx is
   then decide's environment, spec->decide its trampoline), as its handle. */
void *ergo_actor_h_start(const ErgoActorSpec *spec, uint64_t s0, uint64_t s1, void *decide_ctx) {
    ActorHandle *h = (ActorHandle *)ergo_rc_alloc(sizeof(ActorHandle), ACTOR_HANDLE_TAG, ERGO_RC_FLAG_SHARED);
    h->drop = actor_handle_drop;
    h->actor = decide_ctx != NULL ? ergo_actor_supervise(spec, s0, s1, decide_ctx) : ergo_actor_spawn(spec, s0, s1);
    return h;
}

/* a.Send(e): ERGO_SEND_OK once msg is queued, ERGO_SEND_STOPPED when the
   actor ended or its stop was asked (msg is then the caller's to drop). */
uint32_t ergo_actor_h_send(void *h, void *msg) { return ergo_actor_send(actor_of_handle(h), msg); }

/* a.Stop(): closes admission, asks the end and parks until it: OK, or
   ERGO_SEND_FAILED with *failure the step failure that ended the actor
   (Go's Actor.Stop result). */
uint32_t ergo_actor_h_stop(void *h, void **failure) {
    ErgoActor *a = actor_of_handle(h);
    ergo_actor_stop(a);
    *failure = NULL;
    if (ergo_actor_wait(a, failure) == ERGO_EXIT_FAILED) {
        return ERGO_SEND_FAILED;
    }
    *failure = NULL;
    return ERGO_SEND_OK;
}

/* halt(a) (ActorHalt): Stop without its result. */
void ergo_actor_h_halt(void *h) {
    ErgoActor *a = actor_of_handle(h);
    ergo_actor_stop(a);
    (void)ergo_actor_wait(a, NULL);
}
