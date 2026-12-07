/* Frame scopes and tasks (NB-5A r3; scope.h). The protocol is
   models/scopes; the rules are the Go route's, cited at each step:
   runtime/v1 task.go (Scope, Task), runtime/rt handle.go (start, finish,
   WaitBy, StopBy), task.go (interrupt) and tasks.go (MapSpan, RaceSpan).

   A task is a fiber whose first page holds its record (ErgoFiber.ext), so
   a fork allocates nothing beyond the fiber's pooled slot, and a joined
   task's slot goes back to its worker's cache: memory grows with the live
   tasks, not with the forks. The task tree is linked under each parent's
   lock, ancestor first (rt Task.mu): a stop walks it down, a finishing
   task hands its running children to its parent. */

#include "fiber.h"
#include "scope.h"

enum { ENTRY_TASK = 1u, ENTRY_ACTION = 2u };
enum { TASK_LIVE = 0x5441534bu };
/* flags: the owner's; shield: set at the fork, read by a stop's walk;
   ends: the child's, written before its exit is published (done). */
enum { T_CONSUMED = 1u };
enum { T_OWN = 1u, T_VALUE = 2u };

typedef struct ErgoGroup {
    _Atomic uint32_t n_end;
    uint32_t n;
    _Atomic int32_t *order;
    _Atomic(ErgoFiber *) waiter;
} ErgoGroup;

struct ErgoTask {
    uint32_t magic;
    uint32_t flags;
    uint32_t shield;
    _Atomic uint32_t done;
    _Atomic uint32_t lock;
    ErgoFiber *fiber;
    ErgoTask *parent;
    ErgoTask *kids;
    ErgoTask *prev;
    ErgoTask *next;
    ErgoEntry entry;
    ErgoScope *owner;
    ErgoTaskFn fn;
    ErgoIndexFn ifn;
    void *env;
    uint32_t index;
    uint32_t ends;
    const char *span;
    uint64_t value;
    ErgoCause exit;
    ErgoCause raised;
    _Atomic(ErgoFiber *) waiter;
    ErgoGroup *group;
};

_Static_assert(sizeof(ErgoTask) <= sizeof(((ErgoFiber *)0)->ext), "the task record fits the fiber's ext area");

static _Atomic uint64_t entry_allocs;
static _Atomic uint64_t group_allocs;
static _Atomic uint64_t defect_allocs;

ErgoScopeStats ergo_scope_stats(void) {
    ErgoScopeStats s;
    s.entry_allocs = atomic_load_explicit(&entry_allocs, memory_order_relaxed);
    s.group_allocs = atomic_load_explicit(&group_allocs, memory_order_relaxed);
    s.defect_allocs = atomic_load_explicit(&defect_allocs, memory_order_relaxed);
    return s;
}

/* ---- Causes (rt Cause) ---- */

static bool cause_empty(const ErgoCause *c) {
    return c->failures == 0u && c->interrupted == 0u && c->first == NULL;
}

static void cause_join(ErgoCause *dst, ErgoCause *src) {
    if (src->failures != 0u) {
        if (dst->failures == 0u) {
            dst->failure = src->failure;
        }
        dst->failures += src->failures;
    }
    if (src->interrupted != 0u) {
        dst->interrupted = 1u;
    }
    if (src->first != NULL) {
        if (dst->last != NULL) {
            dst->last->next = src->first;
        } else {
            dst->first = src->first;
        }
        dst->last = src->last;
    }
    *src = (ErgoCause){0};
}

/* The defects of c alone: an abandoned typed failure and the expected
   interruption are dropped (laws R3, R6; rt defectsOf). */
static ErgoCause defects_of(ErgoCause *c) {
    ErgoCause d = {0};
    d.first = c->first;
    d.last = c->last;
    *c = (ErgoCause){0};
    return d;
}

static void cause_defect(ErgoCause *c, const char *reason, uint64_t task) {
    ErgoDefect *d = (ErgoDefect *)ergo_os_alloc(sizeof(ErgoDefect));
    if (d == NULL) {
        ergo_os_abort();
    }
    atomic_fetch_add_explicit(&defect_allocs, 1u, memory_order_relaxed);
    d->next = NULL;
    d->reason = reason;
    d->task = task;
    if (c->last != NULL) {
        c->last->next = d;
    } else {
        c->first = d;
    }
    c->last = d;
}

void ergo_cause_free(ErgoCause *c) {
    ErgoDefect *d = c->first;
    while (d != NULL) {
        ErgoDefect *n = d->next;
        ergo_os_free(d);
        d = n;
    }
    *c = (ErgoCause){0};
}

uint32_t ergo_cause_defects(const ErgoCause *c) {
    uint32_t n = 0u;
    for (const ErgoDefect *d = c->first; d != NULL; d = d->next) {
        n++;
    }
    return n;
}

/* ---- The running task ---- */

static void task_init(ErgoTask *t, ErgoFiber *f) {
    t->magic = TASK_LIVE;
    t->flags = 0u;
    t->shield = 0u;
    atomic_init(&t->done, 0u);
    atomic_init(&t->lock, 0u);
    t->fiber = f;
    t->parent = NULL;
    t->kids = NULL;
    t->prev = NULL;
    t->next = NULL;
    t->owner = NULL;
    t->fn = NULL;
    t->ifn = NULL;
    t->env = NULL;
    t->index = 0u;
    t->ends = 0u;
    t->span = NULL;
    t->value = 0u;
    t->exit = (ErgoCause){0};
    t->raised = (ErgoCause){0};
    atomic_init(&t->waiter, NULL);
    t->group = NULL;
}

ErgoTask *ergo_task_self(void) {
    ErgoFiber *f = ergo_fiber_current();
    ErgoTask *t = (ErgoTask *)(void *)f->ext;
    if (t->magic != TASK_LIVE) {
        /* A fiber started outside a scope (the run's root): a root task. */
        task_init(t, f);
    }
    return t;
}

uint64_t ergo_task_id(const ErgoTask *t) {
    return t->fiber->id;
}

static bool stop_requested(const ErgoTask *t) {
    return atomic_load_explicit(&t->fiber->stop, memory_order_seq_cst) != 0u;
}

uint32_t ergo_check(void) {
    if (!ergo_fiber_stopping()) {
        return ERGO_OK;
    }
    ergo_task_self()->raised.interrupted = 1u;
    return ERGO_RAISED;
}

uint32_t ergo_defect(const char *reason) {
    ErgoTask *t = ergo_task_self();
    cause_defect(&t->raised, reason, t->fiber->id);
    return ERGO_RAISED;
}

ErgoCause ergo_raised_take(void) {
    ErgoTask *t = ergo_task_self();
    ErgoCause c = t->raised;
    t->raised = (ErgoCause){0};
    return c;
}

/* The exit of a boundary in canonical form: nothing, a lone typed
   failure, or the cause raised in the running task. */
static uint32_t settle(ErgoCause *c, uint64_t *failure) {
    if (cause_empty(c)) {
        return ERGO_OK;
    }
    if (c->failures == 1u && c->interrupted == 0u && c->first == NULL) {
        *failure = c->failure;
        *c = (ErgoCause){0};
        return ERGO_FAILED;
    }
    cause_join(&ergo_task_self()->raised, c);
    return ERGO_RAISED;
}

/* ---- The tree (rt Task.interrupt, finish) ---- */

static void lock(ErgoTask *t) {
    while (atomic_exchange_explicit(&t->lock, 1u, memory_order_acquire) != 0u) {
        while (atomic_load_explicit(&t->lock, memory_order_relaxed) != 0u) {
#if defined(__x86_64__)
            __builtin_ia32_pause();
#elif defined(__aarch64__)
            __asm__ __volatile__("yield");
#endif
        }
    }
}

static void unlock(ErgoTask *t) {
    atomic_store_explicit(&t->lock, 0u, memory_order_release);
}

static void link_kid(ErgoTask *p, ErgoTask *t) {
    t->parent = p;
    t->prev = NULL;
    t->next = p->kids;
    if (p->kids != NULL) {
        p->kids->prev = t;
    }
    p->kids = t;
}

static void unlink_kid(ErgoTask *p, ErgoTask *t) {
    if (t->prev != NULL) {
        t->prev->next = t->next;
    } else {
        p->kids = t->next;
    }
    if (t->next != NULL) {
        t->next->prev = t->prev;
    }
    t->prev = NULL;
    t->next = NULL;
    t->parent = NULL;
}

/* A stop of t and of every task below it but a shielded subtree, which
   only a direct stop reaches (rt Task.interrupt). Its fiber's stop
   cancels the wait it is in (sched.c, the I1 path). */
static void interrupt(ErgoTask *t) {
    lock(t);
    ergo_fiber_stop(t->fiber);
    for (ErgoTask *k = t->kids; k != NULL; k = k->next) {
        if (k->shield == 0u) {
            interrupt(k);
        }
    }
    unlock(t);
}

void ergo_task_interrupt(ErgoTask *t) {
    interrupt(t);
}

/* t's parent, locked, or NULL: a parent's own finish may move t to its
   parent meanwhile (rt lockParent). */
static ErgoTask *lock_parent(ErgoTask *t) {
    for (;;) {
        ErgoTask *p = __atomic_load_n(&t->parent, __ATOMIC_ACQUIRE);
        if (p == NULL) {
            return NULL;
        }
        lock(p);
        if (__atomic_load_n(&t->parent, __ATOMIC_ACQUIRE) == p) {
            return p;
        }
        unlock(p);
    }
}

/* A finished task leaves the tree; its running children go to its parent,
   and a stop of that parent reaches them even when it came first (Tasks
   1). Then its exit is published. */
static void finish(ErgoTask *t) {
    ErgoTask *p = lock_parent(t);
    lock(t);
    while (t->kids != NULL) {
        ErgoTask *k = t->kids;
        unlink_kid(t, k);
        if (p != NULL) {
            lock(k);
            __atomic_store_n(&k->parent, p, __ATOMIC_RELEASE);
            k->prev = NULL;
            k->next = p->kids;
            if (p->kids != NULL) {
                p->kids->prev = k;
            }
            p->kids = k;
            unlock(k);
            if (k->shield == 0u && stop_requested(p)) {
                interrupt(k);
            }
        }
    }
    if (p != NULL) {
        unlink_kid(p, t);
    }
    unlock(t);
    if (p != NULL) {
        unlock(p);
    }
    ErgoGroup *g = t->group;
    if (g != NULL) {
        uint32_t k = atomic_fetch_add_explicit(&g->n_end, 1u, memory_order_acq_rel);
        atomic_store_explicit(&g->order[k], (int32_t)t->index, memory_order_release);
        ErgoFiber *w = atomic_load_explicit(&g->waiter, memory_order_seq_cst);
        if (w != NULL) {
            ergo_wake(w);
        }
    }
    atomic_store_explicit(&t->done, 1u, memory_order_seq_cst);
    ErgoFiber *w = atomic_exchange_explicit(&t->waiter, NULL, memory_order_seq_cst);
    if (w != NULL) {
        ergo_wake(w);
    }
}

/* The child's boundary (rt Handle.run, complete): the body's exit, then
   stop wins over a success (Exit causes 5); the value stays for the
   owner's drain. */
static void task_main(void *arg) {
    (void)arg;
    ErgoTask *t = (ErgoTask *)(void *)ergo_fiber_current()->ext;
    uint64_t v = 0u, fail = 0u;
    uint32_t st = t->ifn != NULL ? t->ifn(t->env, t->index, &v, &fail) : t->fn(t->env, &v, &fail);
    ErgoCause c = {0};
    if (st == ERGO_FAILED) {
        c.failures = 1u;
        c.failure = fail;
    } else if (st == ERGO_RAISED) {
        c = t->raised;
        t->raised = (ErgoCause){0};
    }
    /* The call returned its own exit (a value or a typed failure): race
       keeps it over a stop that came after (RaceSpan own[i]). */
    if (st != ERGO_RAISED) {
        t->ends |= T_OWN;
    }
    if (st == ERGO_OK) {
        t->ends |= T_VALUE;
    }
    if (ergo_fiber_stopping()) {
        c.interrupted = 1u;
    }
    t->value = v;
    t->exit = c;
    finish(t);
}

static ErgoTask *spawn(ErgoTask *p, const char *span, ErgoTaskFn fn, ErgoIndexFn ifn, void *env, uint32_t index, bool shielded, ErgoGroup *g) {
    ErgoFiber *f = ergo_fiber_create(task_main, NULL);
    if (f == NULL) {
        ergo_os_abort();
    }
    ErgoTask *t = (ErgoTask *)(void *)f->ext;
    task_init(t, f);
    t->fn = fn;
    t->ifn = ifn;
    t->env = env;
    t->index = index;
    t->span = span;
    t->group = g;
    t->shield = shielded ? 1u : 0u;
    lock(p);
    link_kid(p, t);
    if (!shielded && stop_requested(p)) {
        /* Started by a stopped task: it starts stopped (rt init). */
        atomic_store_explicit(&f->stop, 1u, memory_order_seq_cst);
    }
    unlock(p);
    ergo_fiber_start(f);
    return t;
}

/* Waits until t's exit is published; false when the waiter was stopped
   first and interruptible. */
static bool await_done(ErgoTask *t, bool interruptible) {
    if (atomic_load_explicit(&t->done, memory_order_seq_cst) != 0u) {
        return true;
    }
    ErgoFiber *me = ergo_fiber_current();
    atomic_store_explicit(&t->waiter, me, memory_order_seq_cst);
    while (atomic_load_explicit(&t->done, memory_order_seq_cst) == 0u) {
        if (interruptible && ergo_fiber_stopping()) {
            return false;
        }
        ergo_park();
    }
    return true;
}

/* The joined task's slot goes back to its worker (ergo_join waits for the
   fiber's last switch). */
static void reap(ErgoTask *t) {
    t->magic = 0u;
    ergo_join(t->fiber);
}

/* ---- Frame scopes (runtime/v1 Scope) ---- */

void ergo_scope_open(ErgoScope *s, bool plain) {
    s->task = ergo_task_self();
    s->last = NULL;
    s->action = NULL;
    s->exits = (ErgoCause){0};
    s->n = 0u;
    s->ended = 0u;
    s->plain = plain ? 1u : 0u;
    s->in_action = 0u;
}

/* The frame that owns what code at s starts now: the running exit
   action's, nested ones followed down (Scope.current). */
static ErgoScope *current(ErgoScope *s) {
    while (s->action != NULL) {
        s = s->action;
    }
    return s;
}

static void push(ErgoScope *s, ErgoEntry *e) {
    e->prev = s->last;
    e->next = NULL;
    if (s->last != NULL) {
        s->last->next = e;
    }
    s->last = e;
    s->n++;
}

static void remove_entry(ErgoScope *s, ErgoEntry *e) {
    if (e->prev != NULL) {
        e->prev->next = e->next;
    }
    if (e->next != NULL) {
        e->next->prev = e->prev;
    } else {
        s->last = e->prev;
    }
    e->prev = NULL;
    e->next = NULL;
    s->n--;
}

static ErgoTask *entry_task(ErgoEntry *e) {
    return (ErgoTask *)(void *)((char *)e - offsetof(ErgoTask, entry));
}

ErgoTask *ergo_sched_go(ErgoScope *s, const char *span, ErgoTaskFn fn, void *env) {
    s = current(s);
    if (s->ended != 0u) {
        ergo_defect("task.Go: the frame that would own this task has returned (law R9)");
        return NULL;
    }
    ErgoTask *t = spawn(s->task, span, fn, NULL, env, 0u, s->in_action != 0u, NULL);
    t->owner = s;
    t->entry.kind = ENTRY_TASK;
    t->entry.action = NULL;
    t->entry.env = NULL;
    push(s, &t->entry);
    return t;
}

uint32_t ergo_scope_on_exit(ErgoScope *s, uint32_t (*action)(void *env), void *env) {
    s = current(s);
    if (s->ended != 0u) {
        return ergo_defect("scope.OnExit: the frame that would run this exit action has returned");
    }
    ErgoEntry *e = (ErgoEntry *)ergo_os_alloc(sizeof(ErgoEntry));
    if (e == NULL) {
        ergo_os_abort();
    }
    atomic_fetch_add_explicit(&entry_allocs, 1u, memory_order_relaxed);
    e->kind = ENTRY_ACTION;
    e->action = action;
    e->env = env;
    push(s, e);
    return ERGO_OK;
}

/* A Task's release in its owner's list: stop and drain, masked; its
   defects join the scope's exits (Task.Close, Handle.StopBy). */
static void close_task(ErgoScope *s, ErgoTask *t) {
    t->flags |= T_CONSUMED;
    ergo_mask();
    interrupt(t);
    await_done(t, false);
    ErgoCause d = defects_of(&t->exit);
    reap(t);
    ergo_unmask();
    cause_join(&s->exits, &d);
}

static void release(ErgoScope *s);

/* An exit action: masked, as a frame of its own for what it starts and
   registers; its defects join the scope's exits (exitAction.run). */
static void run_action(ErgoScope *s, ErgoEntry *e) {
    ErgoScope a;
    ergo_scope_open(&a, false);
    a.in_action = 1u;
    ErgoScope *prev = s->action;
    s->action = &a;
    ergo_mask();
    uint32_t st = e->action(e->env);
    ErgoCause c = {0};
    if (st == ERGO_RAISED) {
        c = ergo_raised_take();
    }
    a.ended = 1u;
    release(&a);
    cause_join(&c, &a.exits);
    ergo_unmask();
    s->action = prev;
    cause_join(&s->exits, &c);
    ergo_os_free(e);
}

/* The entries, last first (Scope.release). */
static void release(ErgoScope *s) {
    while (s->last != NULL) {
        ErgoEntry *e = s->last;
        remove_entry(s, e);
        if (e->kind == ENTRY_TASK) {
            close_task(s, entry_task(e));
        } else {
            run_action(s, e);
        }
    }
}

uint32_t ergo_scope_end(ErgoScope *s, uint32_t status, uint64_t *failure) {
    ErgoCause e = {0};
    if (status == ERGO_FAILED) {
        e.failures = 1u;
        e.failure = *failure;
    } else if (status == ERGO_RAISED) {
        e = ergo_raised_take();
    }
    s->ended = 1u;
    release(s);
    cause_join(&e, &s->exits);
    if (s->plain == 0u && ergo_fiber_stopping()) {
        e.interrupted = 1u; /* stop wins (Exit causes 5; rt ScopeExit) */
    }
    return settle(&e, failure);
}

/* ---- Wait and Stop (rt Handle.WaitBy, StopBy) ---- */

static uint32_t consume(ErgoTask *t) {
    if ((t->flags & T_CONSUMED) != 0u) {
        return ergo_defect("Task: a second Wait, or a Wait after Stop");
    }
    t->flags |= T_CONSUMED;
    if (t->owner != NULL) {
        remove_entry(t->owner, &t->entry);
        t->owner = NULL;
    }
    return ERGO_OK;
}

static uint32_t wait_task(ErgoTask *t, uint64_t *value, uint64_t *failure, uint32_t *flags) {
    if (consume(t) != ERGO_OK) {
        return ERGO_RAISED;
    }
    bool interruptible = atomic_load_explicit(&ergo_fiber_current()->mask, memory_order_relaxed) == 0u;
    if (!ergo_fiber_stopping() && await_done(t, interruptible) && !ergo_fiber_stopping()) {
        ErgoCause c = t->exit;
        uint64_t v = t->value;
        t->exit = (ErgoCause){0};
        *flags = t->ends;
        reap(t);
        uint32_t st = settle(&c, failure);
        if (st == ERGO_OK || (*flags & T_VALUE) != 0u) {
            *value = v;
        }
        return st;
    }
    /* Stopped first or while it waited: the task is stopped and drained;
       its defects and the interruption are the exit (law R4). */
    interrupt(t);
    await_done(t, false);
    ErgoCause c = defects_of(&t->exit);
    *flags = 0u;
    reap(t);
    c.interrupted = 1u;
    cause_join(&ergo_task_self()->raised, &c);
    return ERGO_RAISED;
}

uint32_t ergo_task_wait(ErgoTask *t, uint64_t *value, uint64_t *failure) {
    uint32_t flags = 0u;
    return wait_task(t, value, failure, &flags);
}

/* task.ExitOf (v1 TaskExit): Wait, with the exit as a value. A defect it
   gives is contained (freed here); a stop of the waiter is raised. */
uint32_t ergo_task_exit_of(ErgoTask *t, uint32_t *kind, uint64_t *value, uint64_t *failure) {
    uint32_t flags = 0u;
    uint32_t st = wait_task(t, value, failure, &flags);
    if (st != ERGO_RAISED) {
        *kind = st == ERGO_OK ? ERGO_EXIT_DONE : ERGO_EXIT_FAILED;
        return ERGO_OK;
    }
    ErgoTask *me = ergo_task_self();
    if (me->raised.interrupted == 0u || !ergo_fiber_stopping()) {
        uint32_t k = 0u;
        if (me->raised.first != NULL) {
            k = ERGO_EXIT_DEFECTED;
        } else if ((flags & T_VALUE) != 0u) {
            k = ERGO_EXIT_DONE; /* the kept value (Tasks 12, 13) */
        } else if (me->raised.interrupted != 0u) {
            k = ERGO_EXIT_STOPPED;
        }
        if (k != 0u) {
            ergo_cause_free(&me->raised);
            *kind = k;
            return ERGO_OK;
        }
    }
    return ERGO_RAISED;
}

uint32_t ergo_task_stop(ErgoTask *t) {
    if ((t->flags & T_CONSUMED) != 0u) {
        return ERGO_OK;
    }
    consume(t);
    interrupt(t);
    await_done(t, false);
    ErgoCause c = defects_of(&t->exit);
    reap(t);
    if (cause_empty(&c)) {
        return ERGO_OK;
    }
    cause_join(&ergo_task_self()->raised, &c);
    return ERGO_RAISED;
}

/* ---- Groups: the order children end in (rt ends) ---- */

enum { GROUP_STACK = 16u };

typedef struct GroupMem {
    ErgoGroup g;
    ErgoTask **hs;
    ErgoTask *hs_stack[GROUP_STACK];
    _Atomic int32_t order_stack[GROUP_STACK];
} GroupMem;

static void group_init(GroupMem *m, uint32_t n) {
    atomic_init(&m->g.n_end, 0u);
    m->g.n = n;
    atomic_init(&m->g.waiter, NULL);
    if (n <= GROUP_STACK) {
        m->hs = m->hs_stack;
        m->g.order = m->order_stack;
    } else {
        atomic_fetch_add_explicit(&group_allocs, 1u, memory_order_relaxed);
        m->hs = (ErgoTask **)ergo_os_alloc(n * sizeof(ErgoTask *));
        m->g.order = (_Atomic int32_t *)ergo_os_alloc(n * sizeof(_Atomic int32_t));
        if (m->hs == NULL || m->g.order == NULL) {
            ergo_os_abort();
        }
    }
    for (uint32_t i = 0; i < n; i++) {
        m->hs[i] = NULL;
        atomic_init(&m->g.order[i], -1);
    }
}

static void group_free(GroupMem *m) {
    if (m->hs != m->hs_stack) {
        ergo_os_free(m->hs);
        ergo_os_free((void *)m->g.order);
    }
}

/* The index of the k-th child to end, waiting for it; -1 when the waiter
   is stopped first (rt ends.next). */
static int32_t group_next(ErgoGroup *g, uint32_t k) {
    ErgoFiber *me = ergo_fiber_current();
    atomic_store_explicit(&g->waiter, me, memory_order_seq_cst);
    for (;;) {
        int32_t i = atomic_load_explicit(&g->order[k], memory_order_acquire);
        if (i >= 0) {
            return i;
        }
        if (ergo_fiber_stopping()) {
            return -1;
        }
        ergo_park();
    }
}

uint32_t ergo_tasks_all(const char *span, uint32_t n, uint32_t limit, ErgoIndexFn fn, void *env, uint64_t *values, uint64_t *failure) {
    ErgoTask *me = ergo_task_self();
    if (ergo_fiber_stopping()) {
        me->raised.interrupted = 1u;
        return ERGO_RAISED;
    }
    if (n == 0u) {
        return ERGO_OK;
    }
    if (limit == 0u || limit > n) {
        limit = n;
    }
    GroupMem m;
    group_init(&m, n);
    ErgoCause c = {0};
    uint32_t next = 0u, running = 0u;
    for (uint32_t ended = 0u; ended < n; ended++) {
        if (ergo_fiber_stopping()) {
            break; /* no call starts after a stop */
        }
        while (running < limit && next < n) {
            m.hs[next] = spawn(me, span, NULL, fn, env, next, false, &m.g);
            next++;
            running++;
        }
        int32_t i = group_next(&m.g, ended);
        if (i < 0) {
            break;
        }
        ErgoTask *t = m.hs[i];
        await_done(t, false);
        m.hs[i] = NULL;
        running--;
        if (!cause_empty(&t->exit)) {
            cause_join(&c, &t->exit);
            reap(t);
            break; /* the first exit that is not a success ends the map */
        }
        values[i] = t->value;
        reap(t);
    }
    /* Stop every running child first, so all wind down at once, then
       drain each (MapSpan's deferred drain). */
    ergo_mask();
    for (uint32_t i = 0; i < n; i++) {
        if (m.hs[i] != NULL) {
            interrupt(m.hs[i]);
        }
    }
    for (uint32_t i = 0; i < n; i++) {
        if (m.hs[i] != NULL) {
            await_done(m.hs[i], false);
            ErgoCause d = defects_of(&m.hs[i]->exit);
            cause_join(&c, &d);
            reap(m.hs[i]);
            m.hs[i] = NULL;
        }
    }
    ergo_unmask();
    group_free(&m);
    if (ergo_fiber_stopping()) {
        c.interrupted = 1u;
    }
    return settle(&c, failure);
}

uint32_t ergo_tasks_race(const char *span, uint32_t n, ErgoIndexFn fn, void *env, uint64_t *value, uint64_t *failure) {
    ErgoTask *me = ergo_task_self();
    if (ergo_fiber_stopping()) {
        me->raised.interrupted = 1u;
        return ERGO_RAISED;
    }
    if (n == 0u) {
        return ergo_defect("tasks.Race of no blocks");
    }
    GroupMem m;
    group_init(&m, n);
    for (uint32_t i = 0; i < n; i++) {
        m.hs[i] = spawn(me, span, NULL, fn, env, i, false, &m.g);
    }
    int32_t win = group_next(&m.g, 0u);
    ergo_mask();
    for (uint32_t i = 0; i < n; i++) {
        if ((int32_t)i != win) {
            interrupt(m.hs[i]);
        }
    }
    for (uint32_t i = 0; i < n; i++) {
        await_done(m.hs[i], false);
    }
    /* The winner is the lowest index that ended with its own exit; the
       one seen first is among them unless a stop of the caller ended it
       (RaceSpan). */
    if (win >= 0) {
        for (uint32_t i = 0; i < n; i++) {
            if ((m.hs[i]->ends & T_OWN) != 0u) {
                win = (int32_t)i;
                break;
            }
        }
    }
    ErgoCause c = {0};
    uint64_t v = 0u;
    for (uint32_t i = 0; i < n; i++) {
        ErgoTask *t = m.hs[i];
        if ((int32_t)i == win) {
            if ((t->ends & T_OWN) != 0u) {
                t->exit.interrupted = 0u; /* its own exit: a stop after it does not change it */
            }
            cause_join(&c, &t->exit);
            v = t->value;
        } else {
            ErgoCause d = defects_of(&t->exit);
            cause_join(&c, &d);
        }
        reap(t);
    }
    ergo_unmask();
    group_free(&m);
    if (ergo_fiber_stopping()) {
        c.interrupted = 1u;
    }
    uint32_t st = settle(&c, failure);
    if (st == ERGO_OK) {
        *value = v;
    }
    return st;
}
