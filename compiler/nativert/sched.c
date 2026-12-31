#if !defined(ERGO_FREESTANDING)
#define _GNU_SOURCE
#endif

#include "fiber.h"

#if defined(ERGO_ASAN)
#include <sanitizer/asan_interface.h>
#endif
#if defined(ERGO_TSAN)
#include <sanitizer/tsan_interface.h>
#endif

#if !defined(ERGO_FREESTANDING)
_Thread_local ErgoSchedTLS ergo_sched_tls __attribute__((tls_model("initial-exec")));
#endif

/* The thread-local block read after a switch: a fiber may resume on
   another worker's thread, so no address of it is kept across one. The
   call must stay a call the compiler knows nothing about, or it would
   reuse the address it computed before the switch: GCC's noipa says so;
   clang has no noipa, and noinline with an empty asm that clobbers memory
   keeps it from inferring the call pure. */
#if defined(__clang__)
#define ERGO_OPAQUE __attribute__((noinline))
#else
#define ERGO_OPAQUE __attribute__((noipa))
#endif

static ERGO_OPAQUE ErgoSchedTLS *tls_now(void) {
    __asm__ __volatile__("" ::: "memory");
    return ERGO_SCHED_TLS_PTR();
}

/* ---- Chase-Lev deque (Le, Pop, Cohen, Zappa Nardelli, PPoPP 2013), with
   seq_cst accesses where the paper fences, so ThreadSanitizer sees every
   ordering. The owner pushes and takes at the bottom; thieves, and the
   owner after a yield, take at the top by a compare-and-swap. ---- */

typedef struct DequeArray {
    int64_t mask;
    struct DequeArray *older;
    _Atomic(ErgoFiber *) buf[];
} DequeArray;

typedef struct Deque {
    _Atomic int64_t top;
    char pad0[56];
    _Atomic int64_t bottom;
    _Atomic(DequeArray *) array;
    char pad1[48];
} Deque;

enum { DEQUE_FIRST = 256 };

static DequeArray *deque_array(int64_t cap) {
    DequeArray *a = (DequeArray *)ergo_os_calloc(1, sizeof(DequeArray) + (size_t)cap * sizeof(ErgoFiber *));
    if (a != NULL) {
        a->mask = cap - 1;
    }
    return a;
}

static bool deque_init(Deque *d) {
    atomic_init(&d->top, 0);
    atomic_init(&d->bottom, 0);
    DequeArray *a = deque_array(DEQUE_FIRST);
    atomic_init(&d->array, a);
    return a != NULL;
}

static void deque_destroy(Deque *d) {
    DequeArray *a = atomic_load_explicit(&d->array, memory_order_relaxed);
    while (a != NULL) {
        DequeArray *o = a->older;
        ergo_os_free(a);
        a = o;
    }
}

/* The old array stays readable by a thief that loaded it; all are freed
   with the deque. */
static DequeArray *deque_grow(Deque *d, DequeArray *a, int64_t t, int64_t b) {
    DequeArray *n = deque_array((a->mask + 1) * 2);
    if (n == NULL) {
        ergo_os_abort();
    }
    for (int64_t i = t; i < b; i++) {
        atomic_store_explicit(&n->buf[i & n->mask], atomic_load_explicit(&a->buf[i & a->mask], memory_order_relaxed), memory_order_relaxed);
    }
    n->older = a;
    atomic_store_explicit(&d->array, n, memory_order_release);
    return n;
}

static void deque_push(Deque *d, ErgoFiber *f) {
    int64_t b = atomic_load_explicit(&d->bottom, memory_order_relaxed);
    int64_t t = atomic_load_explicit(&d->top, memory_order_acquire);
    DequeArray *a = atomic_load_explicit(&d->array, memory_order_relaxed);
    if (b - t > a->mask) {
        a = deque_grow(d, a, t, b);
    }
    atomic_store_explicit(&a->buf[b & a->mask], f, memory_order_relaxed);
    atomic_store_explicit(&d->bottom, b + 1, memory_order_release);
}

static ErgoFiber *deque_take(Deque *d) {
    int64_t b = atomic_load_explicit(&d->bottom, memory_order_relaxed) - 1;
    DequeArray *a = atomic_load_explicit(&d->array, memory_order_relaxed);
    atomic_store_explicit(&d->bottom, b, memory_order_seq_cst);
    int64_t t = atomic_load_explicit(&d->top, memory_order_seq_cst);
    if (t > b) {
        atomic_store_explicit(&d->bottom, b + 1, memory_order_relaxed);
        return NULL;
    }
    ErgoFiber *f = atomic_load_explicit(&a->buf[b & a->mask], memory_order_relaxed);
    if (t == b) {
        if (!atomic_compare_exchange_strong_explicit(&d->top, &t, t + 1, memory_order_seq_cst, memory_order_relaxed)) {
            f = NULL;
        }
        atomic_store_explicit(&d->bottom, b + 1, memory_order_relaxed);
    }
    return f;
}

/* STEAL_RETRY: the compare-and-swap lost to another take; the deque may
   still hold work. */
#define STEAL_RETRY ((ErgoFiber *)(uintptr_t)1u)

static ErgoFiber *deque_steal(Deque *d) {
    int64_t t = atomic_load_explicit(&d->top, memory_order_seq_cst);
    int64_t b = atomic_load_explicit(&d->bottom, memory_order_seq_cst);
    if (t >= b) {
        return NULL;
    }
    DequeArray *a = atomic_load_explicit(&d->array, memory_order_acquire);
    ErgoFiber *f = atomic_load_explicit(&a->buf[t & a->mask], memory_order_relaxed);
    if (!atomic_compare_exchange_strong_explicit(&d->top, &t, t + 1, memory_order_seq_cst, memory_order_relaxed)) {
        return STEAL_RETRY;
    }
    return f;
}

static bool deque_nonempty(Deque *d) {
    int64_t t = atomic_load_explicit(&d->top, memory_order_seq_cst);
    int64_t b = atomic_load_explicit(&d->bottom, memory_order_seq_cst);
    return b > t;
}

/* ---- Workers and the scheduler ---- */

enum { AFTER_PARK = 1, AFTER_YIELD = 2, AFTER_EXIT = 3 };

struct ErgoWorker {
    Deque dq;
    ErgoSched *s;
    uint32_t index;
    const ErgoReactorOps *rx;
    void *rxs;
    ErgoIoOp **heap;
    uint32_t nheap;
    uint32_t heap_cap;
    ErgoLock inbox_mu;
    ErgoFiber *inbox;
    /* This worker's timers that other workers disarmed (ergo_timer_disarm),
       under inbox_mu; inbox_len counts them too. */
    ErgoIoOp *disarms;
    _Atomic uint32_t inbox_len;
    uint64_t io_ops;
    uint64_t timers;
    uint64_t inflight;
    _Atomic uint32_t sleeping;
    bool fifo;
    bool alt;
    uint32_t after;
    ErgoFiber *runnext;
    void *sp;
    uint64_t rng;
    ErgoSlotCache cache;
    ErgoThread thread;
    void *tsan_fiber;
    const void *stack_bottom;
    size_t stack_size;
    void *fake_stack;
    uint64_t switches;
    uint64_t steals;
    uint64_t sleeps;
    uint64_t wakeups;
    uint64_t yields;
    uint64_t spawns;
    char pad[64];
};

struct ErgoSched {
    ErgoWorker *workers;
    uint32_t n;
    uint32_t quantum;
    _Atomic uint32_t searching;
    _Atomic uint32_t sleepers;
    _Atomic int64_t live;
    _Atomic uint32_t stop;
    _Atomic uint64_t next_id;
    ErgoLock inj_mu;
    ErgoFiber *inj_head;
    ErgoFiber *inj_tail;
    _Atomic uint64_t inj_len;
    ErgoStackPool pool;
    bool det;
    ErgoSchedHooks hooks;
    uint64_t det_rng;
    ErgoFiber **ready;
    uint32_t nready;
    uint32_t ready_cap;
    uint64_t vnow;
    uint64_t tick_ns;
    uint32_t pin;
    /* ErgoSchedConfig's root_stack (never pooled) and its size, and the
       margin of every fiber's limit above its stack's low end. */
    uint8_t *root_stack;
    size_t root_size;
    size_t margin;
    void (*all_asleep)(void);
    /* The fake reactor whose wait refuses to sleep with nothing to wake
       it (ErgoSchedConfig.fake_reactor). */
    ErgoReactorOps idle_rx;
    /* The fibers of the run that are ready, running, or in an operation's
       wait (wait_op): 0 is quiescence, when no fiber of the run can go on
       until a timer moves it. The idle timers (ergo_timer_arm_idle), in
       the order they were armed, wait for it under idle_mu; nidle counts
       them. The low half of busy counts the fibers; its high half counts
       what may wake one later (ERGO_WAKE_ARMED each): an armed callback
       timer, an idle timer, a signal watch (ergo_sched_hold). One word, so
       one load reads both: 0 with a fiber live means nothing can go on,
       and asleep_said picks the one worker that says it
       (testdata/tla/AllAsleep.tla). holds counts the watches in it, and
       unheld says that Main returned and they count no more; both under
       idle_mu. */
    _Atomic int64_t busy;
    _Atomic uint32_t asleep_said;
    uint32_t holds;
    bool unheld;
    ErgoLock idle_mu;
    ErgoIoOp *idle_head;
    ErgoIoOp *idle_tail;
    _Atomic uint32_t nidle;
};

static uint64_t rng_next(uint64_t *s) {
    uint64_t x = *s;
    x ^= x << 13;
    x ^= x >> 7;
    x ^= x << 17;
    *s = x;
    return x;
}

static void emit(ErgoSched *s, uint32_t kind, const ErgoFiber *f, uint64_t other, uint32_t status) {
    if (!s->det || s->hooks.event == NULL) {
        return;
    }
    ErgoSchedEvent ev = { kind, status, f != NULL ? f->id : 0u, other };
    s->hooks.event(s->hooks.ctx, &ev);
}

/* ---- Context switches, told to the sanitizers ---- */

static void switch_to_fiber(ErgoWorker *w, ErgoFiber *f) {
#if defined(ERGO_ASAN)
    __sanitizer_start_switch_fiber(&w->fake_stack, f->slot, f->slot == w->s->root_stack ? w->s->root_size : w->s->pool.reserve);
#endif
#if defined(ERGO_TSAN)
    __tsan_switch_to_fiber(f->tsan_fiber, 0);
#endif
    ergo_ctx_switch(&w->sp, f->sp);
#if defined(ERGO_ASAN)
    __sanitizer_finish_switch_fiber(w->fake_stack, NULL, NULL);
#endif
}

/* Leaves the running fiber for its worker, which acts on `after` on its
   own stack; returns when the fiber runs again, on any worker. */
static void switch_to_worker(ErgoFiber *f, uint32_t after) {
    ErgoSchedTLS *t = tls_now();
    ErgoWorker *w = f->worker;
    f->steps_saved = t->steps_remaining;
    w->after = after;
#if defined(ERGO_ASAN)
    void *fake = NULL;
    __sanitizer_start_switch_fiber(after == AFTER_EXIT ? NULL : &fake, w->stack_bottom, w->stack_size);
#endif
#if defined(ERGO_TSAN)
    __tsan_switch_to_fiber(w->tsan_fiber, 0);
#endif
    ergo_ctx_switch(&f->sp, w->sp);
#if defined(ERGO_ASAN)
    __sanitizer_finish_switch_fiber(fake, NULL, NULL);
#endif
}

_Noreturn void ergo_fiber_main(ErgoFiber *f) {
#if defined(ERGO_ASAN)
    __sanitizer_finish_switch_fiber(NULL, NULL, NULL);
#endif
    f->fn(f->arg);
    f->result.status = atomic_load_explicit(&f->stop, memory_order_relaxed) != 0u ? ERGO_FIBER_STOPPED : ERGO_FIBER_DONE;
    switch_to_worker(f, AFTER_EXIT);
    __builtin_unreachable();
}

/* ---- Queues ---- */

static void inject_push(ErgoSched *s, ErgoFiber *f) {
    ergo_lock(&s->inj_mu);
    f->next = NULL;
    if (s->inj_tail != NULL) {
        s->inj_tail->next = f;
    } else {
        s->inj_head = f;
    }
    s->inj_tail = f;
    atomic_fetch_add_explicit(&s->inj_len, 1u, memory_order_seq_cst);
    ergo_unlock(&s->inj_mu);
}

static ErgoFiber *inject_pop(ErgoSched *s) {
    if (atomic_load_explicit(&s->inj_len, memory_order_seq_cst) == 0u) {
        return NULL;
    }
    ergo_lock(&s->inj_mu);
    ErgoFiber *f = s->inj_head;
    if (f != NULL) {
        s->inj_head = f->next;
        if (s->inj_head == NULL) {
            s->inj_tail = NULL;
        }
        atomic_fetch_sub_explicit(&s->inj_len, 1u, memory_order_seq_cst);
    }
    ergo_unlock(&s->inj_mu);
    return f;
}

static void efd_signal(ErgoWorker *v) {
    v->rx->kick(v->rxs);
}

/* The notify of models/sched: a searching worker will find the work;
   else one sleeper's flag is taken, it is counted searching and its
   eventfd is written. The fetch_add of 0 orders the caller's push before
   the read of the count. */
static void notify(ErgoSched *s, uint64_t *rng) {
    if (s->det) {
        return;
    }
    if (atomic_fetch_add_explicit(&s->searching, 0u, memory_order_seq_cst) != 0u) {
        return;
    }
    if (atomic_load_explicit(&s->sleepers, memory_order_seq_cst) == 0u) {
        return;
    }
    uint32_t start = (uint32_t)(rng_next(rng) % s->n);
    for (uint32_t k = 0; k < s->n; k++) {
        ErgoWorker *v = &s->workers[(start + k) % s->n];
        if (atomic_load_explicit(&v->sleeping, memory_order_relaxed) != 0u &&
            atomic_exchange_explicit(&v->sleeping, 0u, memory_order_seq_cst) != 0u) {
            atomic_fetch_sub_explicit(&s->sleepers, 1u, memory_order_seq_cst);
            atomic_fetch_add_explicit(&s->searching, 1u, memory_order_seq_cst);
            efd_signal(v);
            return;
        }
    }
}

static void ready_push(ErgoSched *s, ErgoFiber *f) {
    if (s->nready == s->ready_cap) {
        uint32_t cap = s->ready_cap == 0u ? 64u : s->ready_cap * 2u;
        ErgoFiber **r = (ErgoFiber **)ergo_os_realloc(s->ready, cap * sizeof(ErgoFiber *));
        if (r == NULL) {
            ergo_os_abort();
        }
        s->ready = r;
        s->ready_cap = cap;
    }
    s->ready[s->nready++] = f;
}

/* A woken fiber, on its waker's worker: runnext, which no thief takes;
   a fiber it displaces goes to the deque, with a notify. */
static void enqueue_local(ErgoWorker *w, ErgoFiber *f) {
    ErgoSched *s = w->s;
    if (s->det) {
        ready_push(s, f);
        return;
    }
    ErgoFiber *old = w->runnext;
    w->runnext = f;
    if (old != NULL) {
        deque_push(&w->dq, old);
        notify(s, &w->rng);
    }
}

static void make_ready(ErgoFiber *f) {
    ErgoWorker *w = tls_now()->worker;
    if (w != NULL && w->s == f->sched) {
        enqueue_local(w, f);
        return;
    }
    ErgoSched *s = f->sched;
    inject_push(s, f);
    uint64_t r = (uint64_t)(uintptr_t)f | 1u;
    notify(s, &r);
    if (s->det) {
        efd_signal(&s->workers[0]);
    }
}

/* ---- Fibers ---- */

static void free_fiber(ErgoWorker *w, ErgoFiber *f) {
#if defined(ERGO_TSAN)
    __tsan_destroy_fiber(f->tsan_fiber);
#endif
    if (f->slot != f->sched->root_stack) {
        ergo_slot_put(&f->sched->pool, w != NULL ? &w->cache : NULL, f->slot, f->stack_lo);
    }
}

/* A fiber on a pooled slot, or on stack (stack_size bytes) when it is not
   NULL: the root's region (ErgoSchedConfig.root_stack). */
static ErgoFiber *new_fiber(ErgoSched *s, ErgoWorker *w, ErgoFiberFn fn, void *arg, uint64_t limit, uint8_t *stack, size_t stack_size) {
    uint8_t *slot = stack != NULL ? stack : ergo_slot_get(&s->pool, w != NULL ? &w->cache : NULL);
    if (slot == NULL) {
        return NULL;
    }
    ErgoFiber *f = stack != NULL ? ergo_region_fiber(stack, stack_size) : ergo_slot_fiber(&s->pool, slot);
    f->fn = fn;
    f->arg = arg;
    f->sched = s;
    f->worker = NULL;
    f->next = NULL;
    atomic_init(&f->state, ERGO_FIBER_QUEUED);
    atomic_init(&f->permit, 0u);
    atomic_init(&f->joiner, (uintptr_t)ERGO_JOIN_NONE);
    f->id = atomic_fetch_add_explicit(&s->next_id, 1u, memory_order_relaxed);
    f->steps_limit = limit;
    f->granted = (int64_t)s->quantum;
    if (limit != 0u && limit < (uint64_t)f->granted) {
        f->granted = (int64_t)limit;
    }
    f->steps_saved = f->granted;
    f->steps_used = 0u;
    f->result.status = ERGO_FIBER_DONE;
    f->result._pad = 0u;
    f->result.limit = 0u;
    f->slot = slot;
    f->stack_lo = stack != NULL ? stack : slot + (s->pool.reserve - s->pool.commit);
    f->tsan_fiber = NULL;
    atomic_init(&f->stop, 0u);
    atomic_init(&f->wait_state, ERGO_WAIT_NONE);
    f->wait_op = NULL;
    f->wait_owner = NULL;
    f->stop_next = NULL;
    atomic_init(&f->mask, 0u);
    f->ext[0] = 0u;
#if defined(ERGO_TSAN)
    f->tsan_fiber = __tsan_create_fiber(0);
#endif
    f->sp = ergo_ctx_init(f);
    atomic_fetch_add_explicit(&s->live, 1, memory_order_relaxed);
    return f;
}

static ErgoFiber *create_limited(ErgoFiberFn fn, void *arg, uint64_t limit_steps) {
    ErgoSchedTLS *t = tls_now();
    ErgoWorker *w = t->worker;
    /* A fiber or the worker itself (a timer's fire, ergo_timer_arm). */
    if (w == NULL) {
        return NULL;
    }
    return new_fiber(w->s, w, fn, arg, limit_steps, NULL, 0u);
}

ErgoFiber *ergo_fiber_create(ErgoFiberFn fn, void *arg) {
    return create_limited(fn, arg, 0u);
}

/* busy moves by d: a fiber of s became ready (1) or stopped being ready,
   running or in an operation's wait (-1). A source of a later wake moves
   it by ERGO_WAKE_ARMED: counted before it can wake a fiber, taken back
   once its wake is counted, so busy never reads 0 between the two. */
#define ERGO_WAKE_ARMED ((int64_t)1 << 32)

static void busy_add(ErgoSched *s, int64_t d) {
    atomic_fetch_add_explicit(&s->busy, d, memory_order_seq_cst);
}

void ergo_fiber_start(ErgoFiber *f) {
    ErgoSchedTLS *t = tls_now();
    ErgoWorker *w = t->worker;
    ErgoSched *s = w->s;
    busy_add(s, 1);
    w->spawns++;
    emit(s, ERGO_EV_SPAWN, f, t->fiber != NULL ? t->fiber->id : 0u, 0u);
    if (s->det) {
        ready_push(s, f);
        return;
    }
    deque_push(&w->dq, f);
    notify(s, &w->rng);
}

ErgoFiber *ergo_spawn_limited(ErgoFiberFn fn, void *arg, uint64_t limit_steps) {
    ErgoFiber *f = create_limited(fn, arg, limit_steps);
    if (f != NULL) {
        ergo_fiber_start(f);
    }
    return f;
}

ErgoFiber *ergo_spawn(ErgoFiberFn fn, void *arg) {
    return ergo_spawn_limited(fn, arg, 0u);
}

_Atomic(void (*)(ErgoFiber *f)) ergo_sched_park_hook;

/* Standard output's flush point (ergo_io.c), weak: a program that prints
   nothing links no buffer. */
__attribute__((weak)) void ergo_stdout_flush(void);

void ergo_park(void) {
    ErgoFiber *f = tls_now()->fiber;
    if (atomic_exchange_explicit(&f->permit, 0u, memory_order_seq_cst) != 0u) {
        return;
    }
    /* The fiber waits: what was printed is written first. A wake that
       lands meanwhile leaves its permit, which the switch below sees. */
    if (ergo_stdout_flush != NULL) {
        ergo_stdout_flush();
    }
    void (*hook)(ErgoFiber *) = atomic_load_explicit(&ergo_sched_park_hook, memory_order_relaxed);
    if (hook != NULL) {
        hook(f);
    }
    emit(f->sched, ERGO_EV_PARK, f, 0u, 0u);
    switch_to_worker(f, AFTER_PARK);
}

void ergo_wake(ErgoFiber *f) {
    ErgoFiber *self = tls_now()->fiber;
    emit(f->sched, ERGO_EV_WAKE, f, self != NULL ? self->id : 0u, 0u);
    if (atomic_exchange_explicit(&f->permit, 1u, memory_order_seq_cst) != 0u) {
        return;
    }
    uint32_t parked = ERGO_FIBER_PARKED;
    if (atomic_compare_exchange_strong_explicit(&f->state, &parked, ERGO_FIBER_QUEUED, memory_order_seq_cst, memory_order_relaxed)) {
        atomic_store_explicit(&f->permit, 0u, memory_order_seq_cst);
        busy_add(f->sched, 1);
        make_ready(f);
    }
}

void ergo_yield(void) {
    ErgoFiber *f = tls_now()->fiber;
    if (f == NULL) {
        return;
    }
    emit(f->sched, ERGO_EV_YIELD, f, 0u, 0u);
    switch_to_worker(f, AFTER_YIELD);
}

ErgoFiberResult ergo_join_wait(ErgoFiber *f) {
    ErgoFiber *self = tls_now()->fiber;
    uintptr_t none = ERGO_JOIN_NONE;
    if (atomic_compare_exchange_strong_explicit(&f->joiner, &none, (uintptr_t)self, memory_order_seq_cst, memory_order_seq_cst)) {
        while (atomic_load_explicit(&f->joiner, memory_order_seq_cst) != (uintptr_t)ERGO_JOIN_ENDED) {
            ergo_park();
        }
    }
    return f->result;
}

void ergo_join_release(ErgoFiber *f) {
    free_fiber(tls_now()->worker, f);
}

ErgoFiberResult ergo_join(ErgoFiber *f) {
    ErgoFiberResult r = ergo_join_wait(f);
    ergo_join_release(f);
    return r;
}

void ergo_detach(ErgoFiber *f) {
    uintptr_t prev = atomic_exchange_explicit(&f->joiner, (uintptr_t)ERGO_JOIN_DETACHED, memory_order_seq_cst);
    if (prev == (uintptr_t)ERGO_JOIN_ENDED) {
        free_fiber(tls_now()->worker, f);
    }
}

ErgoFiber *ergo_fiber_self(void) {
    return tls_now()->fiber;
}

uint64_t ergo_fiber_id(const ErgoFiber *f) {
    return f->id;
}

uint64_t ergo_fiber_steps_used(void) {
    ErgoSchedTLS *t = tls_now();
    ErgoFiber *f = t->fiber;
    if (f == NULL) {
        return 0u;
    }
    int64_t left = t->steps_remaining < 0 ? -1 : t->steps_remaining;
    return f->steps_used + (uint64_t)(f->granted - left);
}

/* ---- Reduction counting ----
   A grant of g reductions sets steps_remaining to g: after k reductions it
   is g - k, so the reduction that makes it -1 is the grant's (g+1)-th.
   That one adds g to the reductions used, ends a fiber whose Limits.Steps
   it passes with OverSteps{Limit}, and otherwise yields (its quantum ran
   out) and resumes with a new grant of which it is the first. */
void ergo_steps_slow(void) {
    ErgoSchedTLS *t = tls_now();
    ErgoFiber *f = t->fiber;
    if (f == NULL) {
        t->steps_remaining = INT64_MAX;
        return;
    }
    f->steps_used += (uint64_t)f->granted;
    if (f->steps_limit != 0u && f->steps_used >= f->steps_limit) {
        f->steps_used = f->steps_limit;
        f->granted = 0;
        t->steps_remaining = 0;
        f->result.status = ERGO_FIBER_OVER_STEPS;
        f->result.limit = f->steps_limit;
        switch_to_worker(f, AFTER_EXIT);
        __builtin_unreachable();
    }
    int64_t g = (int64_t)f->sched->quantum;
    if (f->steps_limit != 0u && f->steps_limit - f->steps_used < (uint64_t)g) {
        g = (int64_t)(f->steps_limit - f->steps_used);
    }
    f->granted = g;
    t->steps_remaining = g - 1;
    f->worker->yields++;
    emit(f->sched, ERGO_EV_YIELD, f, 0u, 0u);
    switch_to_worker(f, AFTER_YIELD);
}

int ergo_fiber_stack_grow(void) {
    ErgoSchedTLS *t = tls_now();
    ErgoFiber *f = t->fiber;
    if (f == NULL || f->slot == f->sched->root_stack) {
        return -1;
    }
    uintptr_t slot = (uintptr_t)f->slot;
    uintptr_t lo = (uintptr_t)f->stack_lo;
    if (lo <= slot) {
        return -1;
    }
    uintptr_t have = slot + f->sched->pool.reserve - lo;
    uintptr_t nlo = lo - slot < have ? slot : lo - have;
    if (ergo_os_protect((void *)nlo, (size_t)(lo - nlo), true) != 0) {
        return -2;
    }
    f->stack_lo = (uint8_t *)nlo;
    t->stack_limit = nlo + f->sched->margin;
    return 0;
}

_Noreturn void ergo_stack_trap(void) {
    ErgoFiber *f = tls_now()->fiber;
    f->result.status = ERGO_FIBER_STACK_OVERFLOW;
    switch_to_worker(f, AFTER_EXIT);
    __builtin_unreachable();
}

/* ---- Timers: one min-heap of deadlines per worker ---- */

static uint64_t clock_now(ErgoSched *s) {
    if (s->det) {
        return s->vnow;
    }
    return ergo_os_mono_ns();
}

uint64_t ergo_now(void) {
    ErgoSchedTLS *t = tls_now();
    if (t->worker == NULL) {
        return ergo_os_mono_ns();
    }
    return clock_now(t->worker->s);
}

static void heap_swap(ErgoWorker *w, uint32_t a, uint32_t b) {
    ErgoIoOp *x = w->heap[a];
    w->heap[a] = w->heap[b];
    w->heap[b] = x;
    w->heap[a]->heap_index = a;
    w->heap[b]->heap_index = b;
}

static void heap_up(ErgoWorker *w, uint32_t i) {
    while (i > 0u) {
        uint32_t p = (i - 1u) / 2u;
        if (w->heap[p]->off <= w->heap[i]->off) {
            break;
        }
        heap_swap(w, i, p);
        i = p;
    }
}

static void heap_down(ErgoWorker *w, uint32_t i) {
    for (;;) {
        uint32_t l = 2u * i + 1u, r = l + 1u, m = i;
        if (l < w->nheap && w->heap[l]->off < w->heap[m]->off) {
            m = l;
        }
        if (r < w->nheap && w->heap[r]->off < w->heap[m]->off) {
            m = r;
        }
        if (m == i) {
            return;
        }
        heap_swap(w, i, m);
        i = m;
    }
}

static void heap_push(ErgoWorker *w, ErgoIoOp *op) {
    if (w->nheap == w->heap_cap) {
        uint32_t cap = w->heap_cap == 0u ? 64u : w->heap_cap * 2u;
        ErgoIoOp **h = (ErgoIoOp **)ergo_os_realloc(w->heap, cap * sizeof(ErgoIoOp *));
        if (h == NULL) {
            ergo_os_abort();
        }
        w->heap = h;
        w->heap_cap = cap;
    }
    op->heap_index = w->nheap;
    w->heap[w->nheap++] = op;
    heap_up(w, op->heap_index);
}

/* heap_index of a timer out of the heap whose queued disarm ends it. */
#define HEAP_OUT ((uint32_t)-1)

static void heap_remove(ErgoWorker *w, ErgoIoOp *op) {
    uint32_t i = op->heap_index;
    w->nheap--;
    if (i != w->nheap) {
        heap_swap(w, i, w->nheap);
        heap_down(w, i);
        heap_up(w, i);
    }
}

/* Fires every timer due at now; true when one fired. */
static bool fire_timers(ErgoWorker *w, uint64_t now) {
    bool any = false;
    while (w->nheap > 0u && w->heap[0]->off <= now) {
        ErgoIoOp *op = w->heap[0];
        heap_remove(w, op);
        if (op->kind == ERGO_OP_TIMER_FN) {
            w->inflight--;
            uint32_t armed = ERGO_TIMER_ARMED;
            if (atomic_compare_exchange_strong_explicit(&op->timer_state, &armed, ERGO_TIMER_FIRED, memory_order_acq_rel, memory_order_acquire)) {
                emit(w->s, ERGO_EV_IO, NULL, 0u, op->kind);
                op->fire(op, true);
                busy_add(w->s, -ERGO_WAKE_ARMED);
            } else {
                /* Another worker's disarm claimed it: its request, in the
                   inbox or on its way there, ends the timer. */
                op->heap_index = HEAP_OUT;
            }
        } else {
            ergo_op_complete(w, op, 0);
        }
        any = true;
    }
    return any;
}

/* The sleep's timeout: to the earliest timer, or none. */
static int64_t timer_timeout(ErgoWorker *w) {
    if (w->nheap == 0u) {
        return -1;
    }
    uint64_t now = clock_now(w->s);
    uint64_t d = w->heap[0]->off;
    return d <= now ? 0 : (int64_t)(d - now);
}

/* ---- Waits, completions and stops (models/sched, IoDesign) ---- */

/* woken: 1 while the waker still touches the fiber, 2 once it is done. A
   fiber that a stop woke early sees 1 and waits for 2, so it never ends
   (and its slot is never reused) under its waker's ergo_wake. */
static void wake_op(ErgoIoOp *op) {
    atomic_store_explicit(&op->woken, 1u, memory_order_release);
    ergo_wake(op->fiber);
    atomic_store_explicit(&op->woken, 2u, memory_order_release);
}

/* A completion, on the owner's thread: it wakes the fiber unless a stop
   claimed the wait and its request is not drained yet; then the drain
   wakes it. */
void ergo_op_complete(ErgoWorker *w, ErgoIoOp *op, int64_t res) {
    w->inflight--;
    ErgoFiber *f = op->fiber;
    op->res = res;
    op->completed = true;
    emit(f->sched, ERGO_EV_IO, f, (uint64_t)res, op->kind);
    uint32_t on = ERGO_WAIT_ON;
    if (atomic_compare_exchange_strong_explicit(&f->wait_state, &on, ERGO_WAIT_NONE, memory_order_seq_cst, memory_order_seq_cst)) {
        wake_op(op);
        return;
    }
    if (on == ERGO_WAIT_DRAINED) {
        atomic_store_explicit(&f->wait_state, ERGO_WAIT_NONE, memory_order_seq_cst);
        wake_op(op);
    }
}

static void drain_one(ErgoWorker *w, ErgoFiber *f) {
    ErgoIoOp *op = f->wait_op;
    if (op->completed) {
        atomic_store_explicit(&f->wait_state, ERGO_WAIT_NONE, memory_order_seq_cst);
        wake_op(op);
        return;
    }
    atomic_store_explicit(&f->wait_state, ERGO_WAIT_DRAINED, memory_order_seq_cst);
    op->cancel_sent = true;
    if (op->kind == ERGO_OP_SLEEP) {
        heap_remove(w, op);
        ergo_op_complete(w, op, -ECANCELED);
        return;
    }
    w->rx->cancel(w->rxs, op);
}

/* Ends the disarmed timers other workers queued, on their owner's thread
   (at the scheduler's end, once every thread is joined). */
static void end_disarms(ErgoWorker *w, ErgoIoOp *op) {
    while (op != NULL) {
        ErgoIoOp *next = op->next;
        op->next = NULL;
        if (op->heap_index != HEAP_OUT) {
            heap_remove(w, op);
            w->inflight--;
        }
        op->fire(op, false);
        busy_add(w->s, -ERGO_WAKE_ARMED);
        op = next;
    }
}

static bool drain_inbox(ErgoWorker *w) {
    if (atomic_load_explicit(&w->inbox_len, memory_order_seq_cst) == 0u) {
        return false;
    }
    ergo_lock(&w->inbox_mu);
    ErgoFiber *list = w->inbox;
    w->inbox = NULL;
    ErgoIoOp *disarms = w->disarms;
    w->disarms = NULL;
    atomic_store_explicit(&w->inbox_len, 0u, memory_order_seq_cst);
    ergo_unlock(&w->inbox_mu);
    end_disarms(w, disarms);
    while (list != NULL) {
        ErgoFiber *f = list;
        list = f->stop_next;
        drain_one(w, f);
    }
    return true;
}

static bool own_first(ErgoWorker *w) {
    if (atomic_load_explicit(&w->inbox_len, memory_order_seq_cst) != 0u || w->rx->ready(w->rxs)) {
        return true;
    }
    return w->nheap > 0u && w->heap[0]->off <= clock_now(w->s);
}

/* The worker's own reactor round: its inbox, its due timers, its
   completions; force submits what is queued. True when it woke a fiber
   or drained a request. */
static bool reactor_round(ErgoWorker *w, bool force) {
    /* Nothing of its own in flight: no completion can come but a kick,
       which the forced round before a sleep takes. */
    if (!force && w->inflight == 0u && atomic_load_explicit(&w->inbox_len, memory_order_relaxed) == 0u) {
        return false;
    }
    bool any = drain_inbox(w);
    if (w->nheap > 0u && !w->s->det) {
        any = fire_timers(w, clock_now(w->s)) || any;
    }
    return w->rx->poll(w->rxs, force) || any;
}

void ergo_fiber_stop(ErgoFiber *f) {
    if (atomic_exchange_explicit(&f->stop, 1u, memory_order_seq_cst) != 0u) {
        return;
    }
    emit(f->sched, ERGO_EV_STOP, f, 0u, 0u);
    if (atomic_load_explicit(&f->mask, memory_order_seq_cst) != 0u) {
        /* Masked (I2): its waits are uninterruptible; it observes the
           stop when it unmasks. */
        return;
    }
    uint32_t on = ERGO_WAIT_ON;
    if (atomic_compare_exchange_strong_explicit(&f->wait_state, &on, ERGO_WAIT_CLAIMED, memory_order_seq_cst, memory_order_seq_cst)) {
        ErgoWorker *o = f->wait_owner;
        ergo_lock(&o->inbox_mu);
        f->stop_next = o->inbox;
        o->inbox = f;
        atomic_fetch_add_explicit(&o->inbox_len, 1u, memory_order_seq_cst);
        ergo_unlock(&o->inbox_mu);
        o->rx->kick(o->rxs);
        return;
    }
    /* Not in a wait: a fiber parked by its own loop sees the stop. */
    ergo_wake(f);
}

ERGO_OPAQUE ErgoFiber *ergo_fiber_current(void) {
    __asm__ __volatile__("" ::: "memory");
    return tls_now()->fiber;
}

bool ergo_fiber_stopping(void) {
    ErgoFiber *f = tls_now()->fiber;
    return f != NULL && atomic_load_explicit(&f->stop, memory_order_seq_cst) != 0u && atomic_load_explicit(&f->mask, memory_order_relaxed) == 0u;
}

void ergo_mask(void) {
    ErgoFiber *f = tls_now()->fiber;
    atomic_store_explicit(&f->mask, atomic_load_explicit(&f->mask, memory_order_relaxed) + 1u, memory_order_seq_cst);
}

void ergo_unmask(void) {
    ErgoFiber *f = tls_now()->fiber;
    atomic_store_explicit(&f->mask, atomic_load_explicit(&f->mask, memory_order_relaxed) - 1u, memory_order_seq_cst);
}

static ErgoIoResult wait_op(ErgoIoOp *op) {
    ErgoFiber *f = tls_now()->fiber;
    ErgoIoResult r = { -EINVAL, ERGO_IO_UNSUPPORTED, 0u };
    if (f == NULL) {
        return r;
    }
    ErgoWorker *w = f->worker;
    op->fiber = f;
    op->owner = w;
    op->res = 0;
    op->completed = false;
    op->cancel_sent = false;
    atomic_init(&op->woken, 0u);
    op->next = NULL;
    f->wait_op = op;
    f->wait_owner = w;
    atomic_store_explicit(&f->wait_state, ERGO_WAIT_ON, memory_order_seq_cst);
    if (atomic_load_explicit(&f->stop, memory_order_seq_cst) != 0u && atomic_load_explicit(&f->mask, memory_order_relaxed) == 0u) {
        uint32_t on = ERGO_WAIT_ON;
        if (atomic_compare_exchange_strong_explicit(&f->wait_state, &on, ERGO_WAIT_NONE, memory_order_seq_cst, memory_order_seq_cst)) {
            r.res = -ECANCELED;
            r.status = ERGO_IO_CANCELED;
            return r;
        }
        /* A stop claimed the wait: its request reaches this worker after
           the operation is queued, and cancels it. */
    }
    w->io_ops++;
    w->inflight++;
    if (op->kind == ERGO_OP_SLEEP) {
        w->timers++;
        heap_push(w, op);
    } else {
        w->rx->submit(w->rxs, op);
    }
    /* A fiber in an operation's wait keeps the run busy: an idle timer
       (a virtual clock's settle) waits for the operation, as Go's
       virtual clock waits for a task on a wait it does not see. */
    busy_add(f->sched, 1);
    for (;;) {
        uint32_t k = atomic_load_explicit(&op->woken, memory_order_acquire);
        if (k == 2u) {
            break;
        }
        if (k == 1u) {
            ergo_yield();
        } else {
            ergo_park();
        }
    }
    busy_add(f->sched, -1);
    r.res = op->res;
    r.status = ERGO_IO_OK;
    if (op->cancel_sent) {
        /* A stop claimed the wait: the result is the cancel's, or the
           operation's own when it completed first. */
        r.status = ERGO_IO_CANCELED;
    } else if (op->res == -ENOSYS) {
        r.status = ERGO_IO_UNSUPPORTED;
    }
    return r;
}

static ErgoIoResult io_call(uint32_t kind, int32_t fd, void *buf, uint32_t len, int64_t off) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = kind;
    op.fd = fd;
    op.buf = buf;
    op.len = len;
    op.off = (uint64_t)off;
    return wait_op(&op);
}

ErgoIoResult ergo_io_read(int32_t fd, void *buf, uint32_t len, int64_t off) {
    return io_call(ERGO_OP_READ, fd, buf, len, off);
}

ErgoIoResult ergo_io_write(int32_t fd, const void *buf, uint32_t len, int64_t off) {
    return io_call(ERGO_OP_WRITE, fd, (void *)(uintptr_t)buf, len, off);
}

ErgoIoResult ergo_io_accept(int32_t fd, void *addr, void *addrlen, int32_t flags) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_ACCEPT;
    op.fd = fd;
    op.buf = addr;
    op.addr2 = addrlen;
    op.flags = flags;
    return wait_op(&op);
}

ErgoIoResult ergo_io_connect(int32_t fd, const void *addr, uint32_t addrlen) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_CONNECT;
    op.fd = fd;
    op.addr = addr;
    op.len = addrlen;
    return wait_op(&op);
}

ErgoIoResult ergo_io_close(int32_t fd) {
    return io_call(ERGO_OP_CLOSE, fd, NULL, 0u, 0);
}

ErgoIoResult ergo_io_openat(int32_t dirfd, const char *path, int32_t flags, uint32_t mode) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_OPENAT;
    op.fd = dirfd;
    op.addr = path;
    op.flags = flags;
    op.mode = mode;
    return wait_op(&op);
}

ErgoIoResult ergo_io_statx(int32_t dirfd, const char *path, int32_t flags, uint32_t mask, void *statxbuf) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_STATX;
    op.fd = dirfd;
    op.addr = path;
    op.flags = flags;
    op.mode = mask;
    op.buf = statxbuf;
    return wait_op(&op);
}

ErgoIoResult ergo_io_fsync(int32_t fd) {
    return io_call(ERGO_OP_FSYNC, fd, NULL, 0u, 0);
}

ErgoIoResult ergo_io_sendmsg(int32_t fd, const void *msg, int32_t flags) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_SENDMSG;
    op.fd = fd;
    op.addr = msg;
    op.flags = flags;
    return wait_op(&op);
}

ErgoIoResult ergo_io_recvmsg(int32_t fd, void *msg, int32_t flags) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_RECVMSG;
    op.fd = fd;
    op.buf = msg;
    op.flags = flags;
    return wait_op(&op);
}

ErgoIoResult ergo_io_poll(int32_t fd, uint32_t events) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_POLL;
    op.fd = fd;
    op.len = events; /* what the fake reactor answers */
    return wait_op(&op);
}

ErgoIoResult ergo_io_timeout(uint64_t ns) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_TIMEOUT;
    op.ts[0] = (int64_t)(ns / 1000000000u);
    op.ts[1] = (int64_t)(ns % 1000000000u);
    ErgoIoResult r = wait_op(&op);
    if (r.res == -ETIME) {
        r.res = 0;
    }
    return r;
}

ErgoIoResult ergo_sleep_until(uint64_t t) {
    ErgoIoOp op;
    __builtin_memset(&op, 0, sizeof op);
    op.kind = ERGO_OP_SLEEP;
    op.off = t;
    return wait_op(&op);
}

ErgoIoResult ergo_sleep(uint64_t ns) {
    return ergo_sleep_until(ergo_now() + ns);
}

void ergo_timer_arm(ErgoIoOp *op, uint64_t t, void (*fire)(ErgoIoOp *op, bool fired)) {
    ErgoWorker *w = tls_now()->worker;
    op->kind = ERGO_OP_TIMER_FN;
    op->off = t;
    op->fire = fire;
    op->fiber = NULL;
    op->owner = w;
    op->next = NULL;
    w->inflight++;
    w->timers++;
    busy_add(w->s, ERGO_WAKE_ARMED);
    heap_push(w, op);
    atomic_store_explicit(&op->timer_state, ERGO_TIMER_ARMED, memory_order_release);
}

bool ergo_timer_disarm(ErgoIoOp *op) {
    uint32_t armed = ERGO_TIMER_ARMED;
    if (!atomic_compare_exchange_strong_explicit(&op->timer_state, &armed, ERGO_TIMER_DISARMED, memory_order_acq_rel, memory_order_acquire)) {
        return false;
    }
    ErgoWorker *o = op->owner;
    if (tls_now()->worker == o) {
        heap_remove(o, op);
        o->inflight--;
        op->fire(op, false);
        busy_add(o->s, -ERGO_WAKE_ARMED);
        return true;
    }
    ergo_lock(&o->inbox_mu);
    op->next = o->disarms;
    o->disarms = op;
    atomic_fetch_add_explicit(&o->inbox_len, 1u, memory_order_seq_cst);
    ergo_unlock(&o->inbox_mu);
    o->rx->kick(o->rxs);
    return true;
}

void ergo_timer_arm_idle(ErgoIoOp *op, void (*fire)(ErgoIoOp *op, bool fired)) {
    ErgoSched *s = tls_now()->worker->s;
    if (s->det) {
        /* The deterministic finder fires a due timer only when no fiber
           is ready and no operation pending: an ordinary timer is idle. */
        ergo_timer_arm(op, ergo_now() + 1u, fire);
        return;
    }
    op->kind = ERGO_OP_TIMER_FN;
    op->off = 0u;
    op->fire = fire;
    op->fiber = NULL;
    op->owner = NULL;
    op->next = NULL;
    ergo_lock(&s->idle_mu);
    if (s->idle_tail != NULL) {
        s->idle_tail->next = op;
    } else {
        s->idle_head = op;
    }
    s->idle_tail = op;
    busy_add(s, ERGO_WAKE_ARMED);
    atomic_fetch_add_explicit(&s->nidle, 1u, memory_order_seq_cst);
    ergo_unlock(&s->idle_mu);
}

bool ergo_timer_disarm_idle(ErgoIoOp *op) {
    ErgoWorker *w = tls_now()->worker;
    if (w == NULL || w->s->det) {
        return false;
    }
    ErgoSched *s = w->s;
    bool found = false;
    ergo_lock(&s->idle_mu);
    ErgoIoOp *prev = NULL;
    for (ErgoIoOp *o = s->idle_head; o != NULL; prev = o, o = o->next) {
        if (o != op) {
            continue;
        }
        if (prev != NULL) {
            prev->next = o->next;
        } else {
            s->idle_head = o->next;
        }
        if (s->idle_tail == o) {
            s->idle_tail = prev;
        }
        o->next = NULL;
        atomic_fetch_sub_explicit(&s->nidle, 1u, memory_order_seq_cst);
        busy_add(s, -ERGO_WAKE_ARMED);
        found = true;
        break;
    }
    ergo_unlock(&s->idle_mu);
    return found;
}

/* Fires the idle timers, in the order they were armed, when the run is
   quiescent (no fiber of it ready, running or in an operation's wait, on
   any worker); true when it fired one. The worker whose fiber ends the
   last busy stretch passes here before it sleeps, so a quiescence is
   seen by some worker however many there are. */
static bool fire_idle(ErgoWorker *w) {
    ErgoSched *s = w->s;
    if (atomic_load_explicit(&s->nidle, memory_order_seq_cst) == 0u || (uint32_t)atomic_load_explicit(&s->busy, memory_order_seq_cst) != 0u) {
        return false;
    }
    ergo_lock(&s->idle_mu);
    ErgoIoOp *op = s->idle_head;
    s->idle_head = NULL;
    s->idle_tail = NULL;
    atomic_store_explicit(&s->nidle, 0u, memory_order_seq_cst);
    ergo_unlock(&s->idle_mu);
    bool any = op != NULL;
    while (op != NULL) {
        ErgoIoOp *next = op->next;
        op->next = NULL;
        op->fire(op, true);
        busy_add(s, -ERGO_WAKE_ARMED);
        op = next;
    }
    return any;
}

/* A signal watch (ergo_os.c, ergo_signal_watch): its thread is no
   worker's and may wake a fiber at any time, so while the watch is on the
   run is not asleep. The scheduler it is counted in, for
   ergo_sched_unhold; NULL off a worker, or once Main returned. */
void *ergo_sched_hold(void);
void ergo_sched_unhold(void *sched);
void ergo_sched_unheld(void);

void *ergo_sched_hold(void) {
    ErgoWorker *w = tls_now()->worker;
    if (w == NULL) {
        return NULL;
    }
    ErgoSched *s = w->s;
    ergo_lock(&s->idle_mu);
    bool held = !s->unheld;
    if (held) {
        s->holds++;
        busy_add(s, ERGO_WAKE_ARMED);
    }
    ergo_unlock(&s->idle_mu);
    return held ? s : NULL;
}

/* Gives back one ergo_sched_hold of s, from a fiber of s; anywhere else
   that run is over and nothing is counted. */
void ergo_sched_unhold(void *sched) {
    ErgoWorker *w = tls_now()->worker;
    if (sched == NULL || w == NULL || (void *)w->s != sched) {
        return;
    }
    ErgoSched *s = w->s;
    ergo_lock(&s->idle_mu);
    if (!s->unheld) {
        s->holds--;
        busy_add(s, -ERGO_WAKE_ARMED);
    }
    ergo_unlock(&s->idle_mu);
}

/* Main returned: no watch keeps the run any longer (Go ends with main).
   Called on Main's fiber, which is still counted. */
void ergo_sched_unheld(void) {
    ErgoSched *s = tls_now()->worker->s;
    ergo_lock(&s->idle_mu);
    s->unheld = true;
    busy_add(s, -ERGO_WAKE_ARMED * (int64_t)s->holds);
    s->holds = 0u;
    ergo_unlock(&s->idle_mu);
}

/* ---- The worker loop ---- */

static void stop_all(ErgoSched *s) {
    atomic_store_explicit(&s->stop, 1u, memory_order_seq_cst);
    for (uint32_t i = 0; i < s->n; i++) {
        efd_signal(&s->workers[i]);
    }
}

static void after_switch(ErgoWorker *w, ErgoFiber *f) {
    ErgoSched *s = w->s;
    switch (w->after) {
    case AFTER_PARK: {
        atomic_store_explicit(&f->state, ERGO_FIBER_PARKED, memory_order_seq_cst);
        if (atomic_exchange_explicit(&f->permit, 0u, memory_order_seq_cst) != 0u) {
            uint32_t parked = ERGO_FIBER_PARKED;
            if (atomic_compare_exchange_strong_explicit(&f->state, &parked, ERGO_FIBER_QUEUED, memory_order_seq_cst, memory_order_relaxed)) {
                /* Running to ready: busy as it was. */
                enqueue_local(w, f);
                break;
            }
        }
        /* Taken off busy only once it is parked, so busy never reads 0
           while the fiber could still go on; a waker that already made it
           ready counted it again. */
        busy_add(s, -1);
        break;
    }
    case AFTER_YIELD:
        atomic_store_explicit(&f->state, ERGO_FIBER_QUEUED, memory_order_relaxed);
        if (s->det) {
            ready_push(s, f);
            break;
        }
        if (w->runnext != NULL) {
            deque_push(&w->dq, w->runnext);
            w->runnext = NULL;
            notify(s, &w->rng);
        }
        deque_push(&w->dq, f);
        w->fifo = true;
        w->alt = !w->alt;
        break;
    case AFTER_EXIT: {
        atomic_store_explicit(&f->state, ERGO_FIBER_ENDED, memory_order_relaxed);
        emit(s, ERGO_EV_EXIT, f, 0u, f->result.status);
        uintptr_t prev = atomic_exchange_explicit(&f->joiner, (uintptr_t)ERGO_JOIN_ENDED, memory_order_seq_cst);
        if (prev == (uintptr_t)ERGO_JOIN_DETACHED) {
            free_fiber(w, f);
        } else if (prev > (uintptr_t)ERGO_JOIN_ENDED) {
            ergo_wake((ErgoFiber *)prev);
        }
        if (atomic_fetch_sub_explicit(&s->live, 1, memory_order_seq_cst) == 1) {
            stop_all(s);
        }
        /* After the joiner's wake and after live: the last fiber's end
           must not read as fibers that all wait (AllAsleep.tla). */
        busy_add(s, -1);
        break;
    }
    default:
        break;
    }
}

static void run_fiber(ErgoWorker *w, ErgoFiber *f) {
    ErgoSchedTLS *t = ERGO_SCHED_TLS_PTR();
    atomic_store_explicit(&f->state, ERGO_FIBER_RUNNING, memory_order_relaxed);
    f->worker = w;
    t->fiber = f;
    t->steps_remaining = f->steps_saved;
    t->stack_limit = (uintptr_t)f->stack_lo + w->s->margin;
    w->switches++;
    emit(w->s, ERGO_EV_RUN, f, w->index, 0u);
    switch_to_fiber(w, f);
    t->fiber = NULL;
    t->steps_remaining = 0;
    t->stack_limit = 0u;
    after_switch(w, f);
}

static ErgoFiber *take_own(ErgoWorker *w) {
    ErgoSched *s = w->s;
    ErgoFiber *f;
    if (!w->fifo) {
        if (w->runnext != NULL) {
            f = w->runnext;
            w->runnext = NULL;
            return f;
        }
        f = deque_take(&w->dq);
        return f != NULL ? f : inject_pop(s);
    }
    w->fifo = false;
    if (w->alt) {
        f = inject_pop(s);
        if (f == NULL) {
            do {
                f = deque_steal(&w->dq);
            } while (f == STEAL_RETRY);
        }
    } else {
        do {
            f = deque_steal(&w->dq);
        } while (f == STEAL_RETRY);
        if (f == NULL) {
            f = inject_pop(s);
        }
    }
    if (f == NULL && w->runnext != NULL) {
        f = w->runnext;
        w->runnext = NULL;
    }
    return f;
}

/* Counted searching: the inject queue, then a steal from each other
   worker from a random start, until a pass finds every deque empty. */
static ErgoFiber *hunt(ErgoWorker *w) {
    ErgoSched *s = w->s;
    for (;;) {
        ErgoFiber *f = inject_pop(s);
        if (f != NULL) {
            return f;
        }
        bool retry = false;
        uint32_t start = (uint32_t)(rng_next(&w->rng) % s->n);
        for (uint32_t k = 0; k < s->n; k++) {
            ErgoWorker *v = &s->workers[(start + k) % s->n];
            if (v == w) {
                continue;
            }
            f = deque_steal(&v->dq);
            if (f == STEAL_RETRY) {
                retry = true;
            } else if (f != NULL) {
                w->steals++;
                return f;
            }
        }
        if (!retry) {
            return NULL;
        }
    }
}

static bool any_work(ErgoWorker *w) {
    ErgoSched *s = w->s;
    if (atomic_load_explicit(&s->inj_len, memory_order_seq_cst) != 0u || w->runnext != NULL || own_first(w)) {
        return true;
    }
    for (uint32_t i = 0; i < s->n; i++) {
        if (deque_nonempty(&s->workers[i].dq)) {
            return true;
        }
    }
    return false;
}

static ErgoFiber *find_work(ErgoWorker *w) {
    ErgoSched *s = w->s;
    bool counted = false;
    for (;;) {
        if (!counted) {
            if (w->inflight != 0u || atomic_load_explicit(&w->inbox_len, memory_order_relaxed) != 0u) {
                reactor_round(w, false);
            }
            ErgoFiber *f = take_own(w);
            if (f != NULL) {
                return f;
            }
            if (reactor_round(w, true)) {
                continue;
            }
            atomic_fetch_add_explicit(&s->searching, 1u, memory_order_seq_cst);
        } else if (reactor_round(w, true)) {
            /* A hunter that reaps or drains leaves the hunt and takes its
               own sources again (models/sched: a hunter takes no runnext). */
            if (atomic_fetch_sub_explicit(&s->searching, 1u, memory_order_seq_cst) == 1u) {
                notify(s, &w->rng);
            }
            counted = false;
            continue;
        }
        ErgoFiber *f = hunt(w);
        if (f != NULL) {
            if (atomic_fetch_sub_explicit(&s->searching, 1u, memory_order_seq_cst) == 1u) {
                notify(s, &w->rng);
            }
            return f;
        }
        /* Nothing to run here or to steal: a quiescent run fires its idle
           timers, whose wakes are this worker's to run. */
        if (fire_idle(w)) {
            if (atomic_fetch_sub_explicit(&s->searching, 1u, memory_order_seq_cst) == 1u) {
                notify(s, &w->rng);
            }
            counted = false;
            continue;
        }
        /* Announce, then recheck: the order that keeps a wake from being
           lost (models/sched, fault LostWake). */
        atomic_store_explicit(&w->sleeping, 1u, memory_order_seq_cst);
        atomic_fetch_add_explicit(&s->sleepers, 1u, memory_order_seq_cst);
        atomic_fetch_sub_explicit(&s->searching, 1u, memory_order_seq_cst);
        if (atomic_load_explicit(&s->stop, memory_order_seq_cst) != 0u) {
            return NULL;
        }
        if (any_work(w)) {
            if (atomic_exchange_explicit(&w->sleeping, 0u, memory_order_seq_cst) != 0u) {
                atomic_fetch_sub_explicit(&s->sleepers, 1u, memory_order_seq_cst);
                counted = false;
                continue;
            }
            /* A notify took the flag and counted this worker searching;
               its token is a completion the next round reaps. */
            counted = true;
            continue;
        }
        /* busy 0 and fibers live: on every worker no fiber is ready,
           running or in an operation's wait, no timer or signal watch can
           wake one, and no wake is on its way. Whichever worker brought
           busy to 0 passes here before it sleeps, so some worker sees it,
           and the exchange lets one say it. Go's end is fatal: nothing
           runs after the report, so its return is a defect. */
        if (s->all_asleep != NULL && atomic_load_explicit(&s->busy, memory_order_seq_cst) == 0 && atomic_load_explicit(&s->live, memory_order_seq_cst) > 0 && atomic_exchange_explicit(&s->asleep_said, 1u, memory_order_seq_cst) == 0u) {
            s->all_asleep();
            static const char returned[] = "ergo: the all-asleep report returned\n";
            (void)ergo_os_write(2, returned, sizeof returned - 1u);
            ergo_os_abort();
        }
        w->sleeps++;
        w->rx->wait(w->rxs, timer_timeout(w));
        if (atomic_load_explicit(&s->stop, memory_order_seq_cst) != 0u) {
            return NULL;
        }
        w->wakeups++;
        /* The ring ended the sleep (a completion, a kick, a timer), or a
           notify did: a worker that still holds its flag takes it back
           and is not counted searching. */
        if (atomic_exchange_explicit(&w->sleeping, 0u, memory_order_seq_cst) != 0u) {
            atomic_fetch_sub_explicit(&s->sleepers, 1u, memory_order_seq_cst);
            counted = false;
        } else {
            counted = true;
        }
    }
}

/* The deterministic mode: one worker, the fake reactor and the virtual
   clock. The pick chooses among the ready fibers and the pending
   operations; with neither, the clock moves to the first tick at or after
   the earliest timer and fires what is due. */
static ErgoFiber *find_work_det(ErgoWorker *w) {
    ErgoSched *s = w->s;
    for (;;) {
        ErgoFiber *f;
        drain_inbox(w);
        while ((f = inject_pop(s)) != NULL) {
            ready_push(s, f);
        }
        uint32_t pending = ergo_fake_pending(w->rxs);
        uint32_t n = s->nready + pending;
        if (n > 0u) {
            uint32_t i = s->hooks.pick != NULL ? s->hooks.pick(s->hooks.ctx, n) : (uint32_t)(rng_next(&s->det_rng) % n);
            if (i >= n) {
                i = n - 1u;
            }
            if (i >= s->nready) {
                ErgoIoOp *op = ergo_fake_take(w->rxs, i - s->nready);
                int64_t res = op->len;
                if (op->cancel_sent) {
                    res = -ECANCELED;
                } else if (s->hooks.complete != NULL) {
                    ErgoIoDesc d = { op->kind, op->fd, op->buf, op->len, 0u, op->fiber->id };
                    res = s->hooks.complete(s->hooks.ctx, &d);
                }
                ergo_op_complete(w, op, res);
                continue;
            }
            f = s->ready[i];
            for (uint32_t j = i + 1u; j < s->nready; j++) {
                s->ready[j - 1u] = s->ready[j];
            }
            s->nready--;
            return f;
        }
        if (w->nheap > 0u) {
            uint64_t t = w->heap[0]->off;
            if (t > s->vnow) {
                uint64_t tick = s->tick_ns;
                s->vnow = tick == 0u ? t : ((t + tick - 1u) / tick) * tick;
            }
            emit(s, ERGO_EV_TICK, NULL, s->vnow, 0u);
            fire_timers(w, s->vnow);
            continue;
        }
        if (atomic_load_explicit(&s->stop, memory_order_seq_cst) != 0u) {
            return NULL;
        }
        w->sleeps++;
        w->rx->wait(w->rxs, -1);
    }
}

/* The fake reactor's wait under the native finder (fake_reactor): with no
   operation armed and no timer nothing can end it, since no outside waker
   runs there, so it ends the run where it would sleep for ever. */
static void fake_idle_wait(void *state, int64_t timeout_ns) {
    if (timeout_ns < 0 && ergo_fake_pending(state) == 0u) {
        static const char idle[] = "ergo: slept with nothing to wake it\n";
        (void)ergo_os_write(2, idle, sizeof idle - 1u);
        ergo_os_abort();
    }
    ergo_reactor_fake.wait(state, timeout_ns);
}

static void worker_loop(ErgoWorker *w) {
    ergo_sched_tls.worker = w;
    if (w->s->pin == ERGO_PIN_CORES) {
        (void)ergo_os_pin(w->index);
    }
#if defined(ERGO_TSAN)
    w->tsan_fiber = __tsan_get_current_fiber();
#endif
#if defined(ERGO_ASAN) && defined(__linux__)
    pthread_attr_t attr;
    void *lo = NULL;
    size_t size = 0u;
    if (pthread_getattr_np(pthread_self(), &attr) == 0) {
        pthread_attr_getstack(&attr, &lo, &size);
        pthread_attr_destroy(&attr);
    }
    w->stack_bottom = lo;
    w->stack_size = size;
#endif
    for (;;) {
        ErgoFiber *f = w->s->det ? find_work_det(w) : find_work(w);
        if (f == NULL) {
            break;
        }
        run_fiber(w, f);
    }
    ergo_sched_tls.worker = NULL;
}

static void worker_thread(void *arg) {
    worker_loop((ErgoWorker *)arg);
}

/* ---- Worker count ---- */

/* The decimal number at *p, which moves past it. */
static uint64_t parse_u64(const char **p) {
    uint64_t v = 0u;
    while (**p >= '0' && **p <= '9') {
        v = v * 10u + (uint64_t)(**p - '0');
        (*p)++;
    }
    return v;
}

#if defined(__linux__)
static uint32_t cgroup_cpus(void) {
    int64_t fd = ergo_os_open_read("/sys/fs/cgroup/cpu.max");
    if (fd < 0) {
        return 0u;
    }
    char buf[64];
    int64_t n = ergo_os_read((int32_t)fd, buf, sizeof buf - 1u);
    (void)ergo_os_close((int32_t)fd);
    if (n <= 0) {
        return 0u;
    }
    buf[n] = '\0';
    if (buf[0] == 'm') {
        return 0u;
    }
    const char *p = buf;
    uint64_t quota = parse_u64(&p);
    while (*p == ' ') {
        p++;
    }
    uint64_t period = parse_u64(&p);
    if (quota == 0u || period == 0u) {
        return 0u;
    }
    return (uint32_t)((quota + period - 1u) / period);
}
#endif

uint32_t ergo_sched_default_workers(void) {
    const char *env = ergo_os_env("ERGO_WORKERS");
    if (env != NULL) {
        uint64_t v = parse_u64(&env);
        if (v > 0u && v <= 4096u) {
            return (uint32_t)v;
        }
    }
    uint32_t n = ergo_os_cpus();
#if defined(__linux__)
    uint32_t q = cgroup_cpus();
    if (q != 0u && q < n) {
        n = q;
    }
#endif
    return n > 0u ? n : 1u;
}

/* ---- Run ---- */

int ergo_sched_run(const ErgoSchedConfig *cfg, ErgoFiberFn main_fn, void *arg, ErgoSchedStats *out) {
#if !defined(__linux__)
    if (cfg->pin == ERGO_PIN_CORES) {
        /* macOS has no hard CPU affinity. */
        return -ENOTSUP;
    }
#endif
    ErgoSched *s = (ErgoSched *)ergo_os_calloc(1, sizeof(ErgoSched));
    if (s == NULL) {
        return -ENOMEM;
    }
    s->det = cfg->deterministic;
    s->n = s->det ? 1u : (cfg->workers != 0u ? cfg->workers : ergo_sched_default_workers());
    s->quantum = cfg->quantum != 0u ? cfg->quantum : (uint32_t)ERGO_SCHED_QUANTUM;
    s->hooks = cfg->hooks;
    s->det_rng = cfg->seed != 0u ? cfg->seed : 0x9E3779B97F4A7C15ull;
    s->tick_ns = cfg->tick_ns;
    s->pin = cfg->pin;
    s->root_stack = cfg->root_stack;
    s->root_size = cfg->root_stack_size;
    s->margin = cfg->stack_margin != 0u ? cfg->stack_margin : (size_t)ERGO_STACK_RED_ZONE;
    s->all_asleep = cfg->all_asleep;
    atomic_init(&s->next_id, 1u);
    atomic_init(&s->busy, 0);
    atomic_init(&s->nidle, 0u);
    atomic_init(&s->asleep_said, 0u);
    s->idle_head = NULL;
    s->idle_tail = NULL;
    ergo_lock_init(&s->inj_mu);
    ergo_lock_init(&s->idle_mu);
    int rc = ergo_stack_pool_init(&s->pool, cfg->stack_reserve != 0u ? cfg->stack_reserve : (size_t)ERGO_STACK_RESERVE, cfg->stack_commit);
    if (rc != 0) {
        ergo_os_free(s);
        return rc;
    }
    s->workers = (ErgoWorker *)ergo_os_alloc64(s->n * sizeof(ErgoWorker));
    if (s->workers == NULL) {
        ergo_stack_pool_destroy(&s->pool);
        ergo_os_free(s);
        return -ENOMEM;
    }
    s->idle_rx = ergo_reactor_fake;
    s->idle_rx.wait = fake_idle_wait;
    const ErgoReactorOps *rx = s->det ? &ergo_reactor_fake : cfg->fake_reactor ? &s->idle_rx : ergo_reactor_native();
    for (uint32_t i = 0; i < s->n; i++) {
        ErgoWorker *w = &s->workers[i];
        *w = (ErgoWorker){0};
        w->s = s;
        w->index = i;
        w->rng = 0x2545F4914F6CDD1Dull * (i + 1u);
        w->rx = rx;
        ergo_lock_init(&w->inbox_mu);
        int e = rx->init(w, &w->rxs);
#if defined(__linux__)
        if (e != 0 && rx == &ergo_reactor_uring) {
            /* No io_uring here: operations are ERGO_IO_UNSUPPORTED. */
            w->rx = &ergo_reactor_none;
            e = w->rx->init(w, &w->rxs);
        }
#endif
        if (e != 0 || !deque_init(&w->dq)) {
            ergo_os_abort();
        }
    }
    /* The calling thread is worker 0: its words a lowered prologue reads
       (%fs:8 steps_remaining, %fs:16 stack_limit; its fiber and worker) are
       the caller's again when the run ends, so code that called the
       scheduler keeps its own stack limit and grant. */
    ErgoSchedTLS outer = *ERGO_SCHED_TLS_PTR();
    ErgoFiber *root = new_fiber(s, NULL, main_fn, arg, 0u, cfg->root_stack, cfg->root_stack_size);
    if (root == NULL) {
        ergo_os_abort();
    }
    ergo_detach(root);
    emit(s, ERGO_EV_SPAWN, root, 0u, 0u);
    busy_add(s, 1);
    inject_push(s, root);
    for (uint32_t i = 1; i < s->n; i++) {
        if (ergo_thread_start(&s->workers[i].thread, worker_thread, &s->workers[i]) != 0) {
            ergo_os_abort();
        }
    }
    worker_loop(&s->workers[0]);
    for (uint32_t i = 1; i < s->n; i++) {
        ergo_thread_join(&s->workers[i].thread);
    }
    *tls_now() = outer;
    ErgoSchedStats st = {0};
    st.workers = s->n;
    for (uint32_t i = 0; i < s->n; i++) {
        ErgoWorker *w = &s->workers[i];
        st.spawns += w->spawns;
        st.switches += w->switches;
        st.steals += w->steals;
        st.sleeps += w->sleeps;
        st.wakeups += w->wakeups;
        st.yields += w->yields;
        st.io_ops += w->io_ops;
        st.timers += w->timers;
        st.syscalls += w->rx->syscalls(w->rxs);
        ergo_slot_drain(&s->pool, &w->cache);
        deque_destroy(&w->dq);
        w->rx->destroy(w->rxs);
        /* Timers that hold no fiber and never fired, the queued disarms'
           first: their owners free them. */
        end_disarms(w, w->disarms);
        w->disarms = NULL;
        for (uint32_t i = 0; i < w->nheap; i++) {
            if (w->heap[i]->kind == ERGO_OP_TIMER_FN) {
                atomic_store_explicit(&w->heap[i]->timer_state, ERGO_TIMER_FIRED, memory_order_release);
                w->heap[i]->fire(w->heap[i], false);
            }
        }
        ergo_os_free(w->heap);
        ergo_lock_destroy(&w->inbox_mu);
    }
    st.stack_regions = s->pool.nregions;
    st.stack_slots = s->pool.slots;
    st.fiber_record_bytes = sizeof(ErgoFiber);
    if (out != NULL) {
        *out = st;
    }
    /* Idle timers that never fired: their owners free them. */
    for (ErgoIoOp *op = s->idle_head; op != NULL;) {
        ErgoIoOp *next = op->next;
        op->next = NULL;
        op->fire(op, false);
        op = next;
    }
    ergo_stack_pool_destroy(&s->pool);
    ergo_lock_destroy(&s->inj_mu);
    ergo_lock_destroy(&s->idle_mu);
    ergo_os_free(s->ready);
    ergo_os_free(s->workers);
    ergo_os_free(s);
    return 0;
}
