#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <sched.h>
#include <stdlib.h>
#include <sys/eventfd.h>
#include <unistd.h>

#include "fiber.h"

#if defined(ERGO_ASAN)
#include <sanitizer/asan_interface.h>
#endif
#if defined(ERGO_TSAN)
#include <sanitizer/tsan_interface.h>
#endif

_Thread_local ErgoSchedTLS ergo_sched_tls __attribute__((tls_model("initial-exec")));

/* The thread-local block read after a switch: a fiber may resume on
   another worker's thread, so no address of it is kept across one. */
static __attribute__((noipa)) ErgoSchedTLS *tls_now(void) {
    return &ergo_sched_tls;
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
    DequeArray *a = (DequeArray *)calloc(1, sizeof(DequeArray) + (size_t)cap * sizeof(ErgoFiber *));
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
        free(a);
        a = o;
    }
}

/* The old array stays readable by a thief that loaded it; all are freed
   with the deque. */
static DequeArray *deque_grow(Deque *d, DequeArray *a, int64_t t, int64_t b) {
    DequeArray *n = deque_array((a->mask + 1) * 2);
    if (n == NULL) {
        abort();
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
    int efd;
    _Atomic uint32_t sleeping;
    bool fifo;
    bool alt;
    uint32_t after;
    ErgoFiber *runnext;
    void *sp;
    uint64_t rng;
    ErgoSlotCache cache;
    pthread_t thread;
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
    pthread_mutex_t inj_mu;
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
    __sanitizer_start_switch_fiber(&w->fake_stack, f->slot, w->s->pool.reserve);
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
    f->result.status = ERGO_FIBER_DONE;
    switch_to_worker(f, AFTER_EXIT);
    __builtin_unreachable();
}

/* ---- Queues ---- */

static void inject_push(ErgoSched *s, ErgoFiber *f) {
    pthread_mutex_lock(&s->inj_mu);
    f->next = NULL;
    if (s->inj_tail != NULL) {
        s->inj_tail->next = f;
    } else {
        s->inj_head = f;
    }
    s->inj_tail = f;
    atomic_fetch_add_explicit(&s->inj_len, 1u, memory_order_seq_cst);
    pthread_mutex_unlock(&s->inj_mu);
}

static ErgoFiber *inject_pop(ErgoSched *s) {
    if (atomic_load_explicit(&s->inj_len, memory_order_seq_cst) == 0u) {
        return NULL;
    }
    pthread_mutex_lock(&s->inj_mu);
    ErgoFiber *f = s->inj_head;
    if (f != NULL) {
        s->inj_head = f->next;
        if (s->inj_head == NULL) {
            s->inj_tail = NULL;
        }
        atomic_fetch_sub_explicit(&s->inj_len, 1u, memory_order_seq_cst);
    }
    pthread_mutex_unlock(&s->inj_mu);
    return f;
}

static void efd_signal(ErgoWorker *v) {
    uint64_t one = 1u;
    while (write(v->efd, &one, sizeof one) < 0 && errno == EINTR) {
    }
}

static void efd_wait(ErgoWorker *w) {
    uint64_t got;
    while (read(w->efd, &got, sizeof got) < 0 && errno == EINTR) {
    }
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
        ErgoFiber **r = (ErgoFiber **)realloc(s->ready, cap * sizeof(ErgoFiber *));
        if (r == NULL) {
            abort();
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
    ergo_slot_put(&f->sched->pool, w != NULL ? &w->cache : NULL, f->slot);
}

static ErgoFiber *new_fiber(ErgoSched *s, ErgoWorker *w, ErgoFiberFn fn, void *arg, uint64_t limit) {
    uint8_t *slot = ergo_slot_get(&s->pool, w != NULL ? &w->cache : NULL);
    if (slot == NULL) {
        return NULL;
    }
    ErgoFiber *f = ergo_slot_fiber(&s->pool, slot);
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
    f->tsan_fiber = NULL;
#if defined(ERGO_TSAN)
    f->tsan_fiber = __tsan_create_fiber(0);
#endif
    f->sp = ergo_ctx_init(f);
    atomic_fetch_add_explicit(&s->live, 1, memory_order_relaxed);
    return f;
}

ErgoFiber *ergo_spawn_limited(ErgoFiberFn fn, void *arg, uint64_t limit_steps) {
    ErgoSchedTLS *t = tls_now();
    ErgoWorker *w = t->worker;
    if (w == NULL || t->fiber == NULL) {
        return NULL;
    }
    ErgoSched *s = w->s;
    ErgoFiber *f = new_fiber(s, w, fn, arg, limit_steps);
    if (f == NULL) {
        return NULL;
    }
    w->spawns++;
    emit(s, ERGO_EV_SPAWN, f, t->fiber->id, 0u);
    if (s->det) {
        ready_push(s, f);
        return f;
    }
    deque_push(&w->dq, f);
    notify(s, &w->rng);
    return f;
}

ErgoFiber *ergo_spawn(ErgoFiberFn fn, void *arg) {
    return ergo_spawn_limited(fn, arg, 0u);
}

void ergo_park(void) {
    ErgoFiber *f = tls_now()->fiber;
    if (atomic_exchange_explicit(&f->permit, 0u, memory_order_seq_cst) != 0u) {
        return;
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

ErgoFiberResult ergo_join(ErgoFiber *f) {
    ErgoFiber *self = tls_now()->fiber;
    uintptr_t none = ERGO_JOIN_NONE;
    if (atomic_compare_exchange_strong_explicit(&f->joiner, &none, (uintptr_t)self, memory_order_seq_cst, memory_order_seq_cst)) {
        while (atomic_load_explicit(&f->joiner, memory_order_seq_cst) != (uintptr_t)ERGO_JOIN_ENDED) {
            ergo_park();
        }
    }
    ErgoFiberResult r = f->result;
    free_fiber(tls_now()->worker, f);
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

_Noreturn void ergo_stack_trap(void) {
    ErgoFiber *f = tls_now()->fiber;
    f->result.status = ERGO_FIBER_STACK_OVERFLOW;
    switch_to_worker(f, AFTER_EXIT);
    __builtin_unreachable();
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
                enqueue_local(w, f);
            }
        }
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
        break;
    }
    default:
        break;
    }
}

static void run_fiber(ErgoWorker *w, ErgoFiber *f) {
    ErgoSchedTLS *t = &ergo_sched_tls;
    atomic_store_explicit(&f->state, ERGO_FIBER_RUNNING, memory_order_relaxed);
    f->worker = w;
    t->fiber = f;
    t->steps_remaining = f->steps_saved;
    t->stack_limit = (uintptr_t)f->slot + ERGO_STACK_RED_ZONE;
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
    if (atomic_load_explicit(&s->inj_len, memory_order_seq_cst) != 0u || w->runnext != NULL) {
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
            ErgoFiber *f = take_own(w);
            if (f != NULL) {
                return f;
            }
            atomic_fetch_add_explicit(&s->searching, 1u, memory_order_seq_cst);
        }
        ErgoFiber *f = hunt(w);
        if (f != NULL) {
            if (atomic_fetch_sub_explicit(&s->searching, 1u, memory_order_seq_cst) == 1u) {
                notify(s, &w->rng);
            }
            return f;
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
            /* A notify took the flag and counted this worker searching. */
            efd_wait(w);
            counted = true;
            continue;
        }
        w->sleeps++;
        efd_wait(w);
        if (atomic_load_explicit(&s->stop, memory_order_seq_cst) != 0u) {
            return NULL;
        }
        w->wakeups++;
        counted = true;
    }
}

static ErgoFiber *find_work_det(ErgoWorker *w) {
    ErgoSched *s = w->s;
    for (;;) {
        ErgoFiber *f;
        while ((f = inject_pop(s)) != NULL) {
            ready_push(s, f);
        }
        if (s->nready > 0u) {
            uint32_t i = s->hooks.pick != NULL ? s->hooks.pick(s->hooks.ctx, s->nready)
                                               : (uint32_t)(rng_next(&s->det_rng) % s->nready);
            if (i >= s->nready) {
                i = s->nready - 1u;
            }
            f = s->ready[i];
            for (uint32_t j = i + 1u; j < s->nready; j++) {
                s->ready[j - 1u] = s->ready[j];
            }
            s->nready--;
            return f;
        }
        if (atomic_load_explicit(&s->stop, memory_order_seq_cst) != 0u) {
            return NULL;
        }
        w->sleeps++;
        efd_wait(w);
    }
}

static void worker_loop(ErgoWorker *w) {
    ergo_sched_tls.worker = w;
#if defined(ERGO_TSAN)
    w->tsan_fiber = __tsan_get_current_fiber();
#endif
#if defined(ERGO_ASAN)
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

static void *worker_thread(void *arg) {
    worker_loop((ErgoWorker *)arg);
    return NULL;
}

/* ---- Worker count ---- */

static uint32_t cgroup_cpus(void) {
    int fd = open("/sys/fs/cgroup/cpu.max", O_RDONLY | O_CLOEXEC);
    if (fd < 0) {
        return 0u;
    }
    char buf[64];
    ssize_t n = read(fd, buf, sizeof buf - 1u);
    close(fd);
    if (n <= 0) {
        return 0u;
    }
    buf[n] = '\0';
    if (buf[0] == 'm') {
        return 0u;
    }
    char *end = NULL;
    unsigned long long quota = strtoull(buf, &end, 10);
    unsigned long long period = strtoull(end, NULL, 10);
    if (quota == 0u || period == 0u) {
        return 0u;
    }
    return (uint32_t)((quota + period - 1u) / period);
}

uint32_t ergo_sched_default_workers(void) {
    const char *env = getenv("ERGO_WORKERS");
    if (env != NULL) {
        unsigned long v = strtoul(env, NULL, 10);
        if (v > 0u && v <= 4096u) {
            return (uint32_t)v;
        }
    }
    cpu_set_t set;
    uint32_t n = 1u;
    if (sched_getaffinity(0, sizeof set, &set) == 0) {
        n = (uint32_t)CPU_COUNT(&set);
    }
    uint32_t q = cgroup_cpus();
    if (q != 0u && q < n) {
        n = q;
    }
    return n > 0u ? n : 1u;
}

/* ---- Run ---- */

int ergo_sched_run(const ErgoSchedConfig *cfg, ErgoFiberFn main_fn, void *arg, ErgoSchedStats *out) {
    ErgoSched *s = (ErgoSched *)calloc(1, sizeof(ErgoSched));
    if (s == NULL) {
        return -ENOMEM;
    }
    s->det = cfg->deterministic;
    s->n = s->det ? 1u : (cfg->workers != 0u ? cfg->workers : ergo_sched_default_workers());
    s->quantum = cfg->quantum != 0u ? cfg->quantum : (uint32_t)ERGO_SCHED_QUANTUM;
    s->hooks = cfg->hooks;
    s->det_rng = cfg->seed != 0u ? cfg->seed : 0x9E3779B97F4A7C15ull;
    atomic_init(&s->next_id, 1u);
    pthread_mutex_init(&s->inj_mu, NULL);
    int rc = ergo_stack_pool_init(&s->pool, cfg->stack_reserve != 0u ? cfg->stack_reserve : (size_t)ERGO_STACK_RESERVE);
    if (rc != 0) {
        free(s);
        return rc;
    }
    if (posix_memalign((void **)&s->workers, 64u, s->n * sizeof(ErgoWorker)) != 0) {
        ergo_stack_pool_destroy(&s->pool);
        free(s);
        return -ENOMEM;
    }
    for (uint32_t i = 0; i < s->n; i++) {
        ErgoWorker *w = &s->workers[i];
        *w = (ErgoWorker){0};
        w->s = s;
        w->index = i;
        w->rng = 0x2545F4914F6CDD1Dull * (i + 1u);
        w->efd = eventfd(0, EFD_CLOEXEC);
        if (w->efd < 0 || !deque_init(&w->dq)) {
            abort();
        }
    }
    ErgoFiber *root = new_fiber(s, NULL, main_fn, arg, 0u);
    if (root == NULL) {
        abort();
    }
    ergo_detach(root);
    emit(s, ERGO_EV_SPAWN, root, 0u, 0u);
    inject_push(s, root);
    for (uint32_t i = 1; i < s->n; i++) {
        if (pthread_create(&s->workers[i].thread, NULL, worker_thread, &s->workers[i]) != 0) {
            abort();
        }
    }
    worker_loop(&s->workers[0]);
    for (uint32_t i = 1; i < s->n; i++) {
        pthread_join(s->workers[i].thread, NULL);
    }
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
        ergo_slot_drain(&s->pool, &w->cache);
        deque_destroy(&w->dq);
        close(w->efd);
    }
    st.stack_regions = s->pool.nregions;
    st.stack_slots = s->pool.slots;
    st.fiber_record_bytes = sizeof(ErgoFiber);
    if (out != NULL) {
        *out = st;
    }
    ergo_stack_pool_destroy(&s->pool);
    pthread_mutex_destroy(&s->inj_mu);
    free(s->ready);
    free(s->workers);
    free(s);
    return 0;
}
