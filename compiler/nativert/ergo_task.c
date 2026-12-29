/* ergo_task.c: std/tasks' Set and Transform on the single-task runtime
   (NB2-TASKS). A task runs its block inline, to completion, where it is
   started: one legal schedule of the Go route's (a task sees another's
   progress only through queues, Refs and Wait), so a program whose result
   does not depend on the schedule gives the Go route's result.

   Under the scheduler (a program that spawns: ergo_task_fiber.c), task.Go
   and a Set's Go start their body on a fiber of its own and the starter
   goes on; every read of how a task or a Set ended (Wait, ExitOf, a Set's
   Wait) first waits for it (ergo_task_join, ergo_set_join).

   A task's and a Set member's run are defect boundaries (ergo_unwind.h's
   frame on the running fiber's exit stack): a defect inside one runs the
   actions pending inside it and ends the run Defected, kept as a heap
   ErgoDefectCell the joiner reads (ExitOf's status 2, OutcomeOf's
   Defect) or raises again (Wait). INTERIM LIMIT (not a difference from
   Go on purpose): until tasks can be stopped, Stop and Close of a Task or
   a Set wait for what still runs to end on its own (a task only a stop
   would end is the run's deadlock report).

   A Set is a handle (mir KHandle) like sync.Ref's: a counted cell, shared
   from its birth, its payload starting with its drop routine. Its policy
   (runtime/v1/set.go's end): under FailFast the first failure or defect
   of a member closes admission (a later Go is Closed), stops the other
   members, and every Wait gives that failure (a defect is raised at
   Wait); LogFailures writes a member's defect to standard error and goes
   on; Restart runs a defected member's body again while its decide
   closure answers a wait >= 0. A failure crosses by address, known by its
   descriptor. */

#include "ergo_rt.h"
#include "ergo_os.h"
#include "ergo_unwind.h"
#include "fiber.h"

/* ergo_unwind_set returns twice: once when it saves the frame, again when
   ergo_unwind_jump resumes it. */
int ergo_unwind_set(ErgoUnwindFrame *frame) __attribute__((returns_twice));

#if !defined(ERGO_FREESTANDING) && !defined(__APPLE__)
/* The scheduler's fiber and TLS and the actor context are optional in a
   hosted program that links ergo_task.c alone: weak references let it
   link and make the cap a no-op outside its fiber/actor. */
#pragma weak ergo_fiber_self
#pragma weak ergo_sched_tls
#pragma weak ergo_actor_tls_get
#endif

static ErgoExits *exits_now(void);

/* An exit stack whose fiber's last join of the Set parked. */
typedef struct SetWaited {
    void *who;
    struct SetWaited *next;
} SetWaited;

typedef struct ErgoSet {
    ErgoDropFn drop;
    const ErgoTypeDesc *fail;
    int64_t poff;
    int64_t kind;
    void *decide;
    /* Guards every word below, and the failure after the struct: members
       start and end on every worker at once. Held for a few steps, never
       across a park or a call of the program's code; a member's stop under
       it takes ergo_task_fiber.c's task_joins_mu, never the other way. */
    ErgoLock mu;
    int64_t next_id;
    /* The defect that ended the Set, with every later one joined to it,
       until a Wait raises it. */
    ErgoDefectCell *defect;
    uint32_t closed;
    uint32_t failed;
    /* The members started on a fiber that have not ended, the list of
       fibers parked until none runs (ergo_task_fiber.c's SetWaiter), and
       the list of those members' fibers (its SetRun). */
    int64_t running;
    void *waiters;
    void *members;
    /* The fibers whose last join of the Set parked (ergo_set_waited writes
       it at a join's end, the Wait after it takes its own back): only a
       Wait that parked is ended by its fiber's stop. */
    SetWaited *waited;
} ErgoSet;

#define SET_FAIL ((sizeof(ErgoSet) + 15u) & ~(size_t)15u)

static uint8_t *set_fail(ErgoSet *s) { return (uint8_t *)s + SET_FAIL; }

static void task_copy(uint8_t *to, const uint8_t *from, uint64_t n) {
    for (uint64_t i = 0; i < n; i++) {
        to[i] = from[i];
    }
}

/* task_zero clears n bytes at to: a wait that ends with no failure
 * still leaves its failure words defined (zero), so the counted pass's
 * drop of the (status, failure) pair on the success edge drops nothing
 * (touched for CALL). */
static void task_zero(uint8_t *to, uint64_t n) {
    for (uint64_t i = 0; i < n; i++) {
        to[i] = 0;
    }
}

/* task_tighten_steps caps a step budget at n more steps from used:
   n <= 0 does nothing, and a cap looser than an existing limit leaves
   the existing limit (Go's TaskLimitSteps chains a nested budget, so
   the effective budget is the tightest remaining). */
static void task_tighten_steps(uint64_t *limit, uint64_t used, int64_t n) {
    if (n <= 0) {
        return;
    }
    uint64_t add = (uint64_t)n;
    uint64_t target = add > ~(uint64_t)0 - used ? ~(uint64_t)0 : used + add;
    if (*limit == 0u || target < *limit) {
        *limit = target;
    }
}

/* ergo_task_limit_steps is std/task's LimitSteps on a running task: a
   step budget of n more unmasked interruption points from this call
   (a nonpositive n does nothing, Go's TaskLimitSteps). An active actor
   context's limit_steps and the running fiber's reduction limit are
   both capped; a later looser call leaves a tighter one in place. On a
   fiber, shrinking the current grant left to min(quantum, remaining)
   makes the n-th further reduction the last and the next one trip
   ERGO_FIBER_OVER_STEPS; on an actor context the next ergo_actor_step
   past the limit trips ERGO_DIE_OVER_STEPS. */
void ergo_task_limit_steps(int64_t n) {
    if (n <= 0) {
        return;
    }
#if !defined(ERGO_FREESTANDING) && !defined(__APPLE__)
    if (ergo_actor_tls_get != NULL) {
        ErgoActorContext *ctx = ergo_actor_tls_get();
        if (ctx != NULL && ctx->active) {
            task_tighten_steps(&ctx->limit_steps, ctx->steps_used, n);
        }
    }
#endif
#if defined(ERGO_FREESTANDING)
    ErgoSchedTLS *tls = ERGO_SCHED_TLS_PTR();
    ErgoFiber *f = tls->fiber;
#elif !defined(__APPLE__)
    ErgoFiber *f = (ergo_fiber_self != NULL) ? ergo_fiber_self() : NULL;
    ErgoSchedTLS *tls = f != NULL ? ERGO_SCHED_TLS_PTR() : NULL;
#else
    ErgoFiber *f = NULL;
    ErgoSchedTLS *tls = NULL;
#endif
    if (f == NULL || tls == NULL) {
        return;
    }
    int64_t left = tls->steps_remaining < 0 ? 0 : tls->steps_remaining;
    uint64_t granted = (uint64_t)f->granted;
    uint64_t spent = f->steps_used + (granted >= (uint64_t)left ? granted - (uint64_t)left : 0u);
    uint64_t limit = f->steps_limit;
    task_tighten_steps(&limit, spent, n);
    if (limit == f->steps_limit) {
        return;
    }
    f->steps_limit = limit;
    uint64_t remaining = limit > spent ? limit - spent : 0u;
    uint64_t g = (uint64_t)ERGO_SCHED_QUANTUM;
    if (remaining < g) {
        g = remaining;
    }
    f->steps_used = spent;
    f->granted = (int64_t)g;
    tls->steps_remaining = (int64_t)g;
}

_Noreturn static void task_defect(const uint8_t *text, int64_t n) {
    ergo_exit_defect(text, n);
}

#define TASK_DEFECT(lit) task_defect((const uint8_t *)(lit), (int64_t)(sizeof(lit) - 1u))

/* A zeroed buffer a closure's value or failure of up to n bytes is
   written in. */
static uint8_t *task_buf(uint64_t n) {
    size_t sz = (size_t)((n + 15u) & ~(uint64_t)15u) + 16u;
    uint8_t *b = (uint8_t *)ergo_alloc(sz);
    for (size_t i = 0; i < sz; i++) {
        b[i] = 0;
    }
    return b;
}

/* The failure E (size bytes) at dst of the closure failure raw that a
   boxed entry wrote with tag (failure tag - 1 of the closure's own set):
   when E is a union (poff >= 0) its tag byte is byte tag - 1 of tags (the
   index of that failure's type among E's variants, compiler/nb2/emit's
   taskTags) and the failure is its payload at poff; else E is that one
   failure, as it is. */
static void task_fail_as(uint8_t *dst, const uint8_t *raw, int64_t tag, uint64_t tags, int64_t poff, uint64_t size) {
    if (poff < 0) {
        task_copy(dst, raw, size);
        return;
    }
    for (uint64_t i = 0; i < size; i++) {
        dst[i] = 0;
    }
    dst[0] = (uint8_t)(tags >> (8u * (uint64_t)(tag - 1)));
    task_copy(dst + poff, raw, size - (uint64_t)poff);
}

void ergo_set_drop_payload(void *h) {
    ErgoSet *s = (ErgoSet *)h;
    if (s->failed != 0u) {
        ergo_desc_drop(s->fail, set_fail(s));
    }
    if (s->decide != NULL) {
        ergo_closure_drop(s->decide);
    }
    if (s->defect != NULL) {
        ergo_defect_cell_drop(s->defect);
    }
    /* Joins no Wait followed (a Stop's). */
    while (s->waited != NULL) {
        SetWaited *w = s->waited;
        s->waited = w->next;
        ergo_free(w);
    }
    ergo_lock_destroy(&s->mu);
}

static void *set_make(const ErgoTypeDesc *fail, int64_t kind, int64_t poff, void *decide) {
    ErgoSet *s = (ErgoSet *)ergo_rc_alloc((uint64_t)SET_FAIL + fail->size, 0u, ERGO_RC_FLAG_SHARED);
    s->drop = ergo_set_drop_payload;
    s->fail = fail;
    s->poff = poff;
    s->kind = kind;
    s->decide = decide;
    s->next_id = 0;
    s->defect = NULL;
    s->closed = 0u;
    s->failed = 0u;
    s->running = 0;
    s->waiters = NULL;
    s->members = NULL;
    s->waited = NULL;
    ergo_lock_init(&s->mu);
    return s;
}

void *ergo_set_new(const ErgoTypeDesc *fail, int64_t kind, int64_t poff) {
    if (kind < 0 || kind > 2) {
        TASK_DEFECT("fatal error: nb2: a tasks.Set policy kind out of range\n");
    }
    return set_make(fail, kind, poff, NULL);
}

void *ergo_tasks_set_policy(const ErgoTypeDesc *fail, int64_t kind, int64_t limit, void *decide, int64_t poff) {
    if (limit < 0) {
        TASK_DEFECT("panic: tasks.Restart: a negative limit\n");
    }
    if (kind < 0 || kind > 2) {
        TASK_DEFECT("fatal error: nb2: a tasks.Set policy kind out of range\n");
    }
    void *d = NULL;
    if (kind == 2 && limit != 0 && decide != NULL) {
        /* Members on every worker call it. */
        (void)ergo_closure_share(decide);
        d = ergo_rc_dup(decide);
    }
    return set_make(fail, kind, poff, d);
}

/* The Set's lock, for ergo_task_fiber.c, which reads and writes the words
   below under it. */
ErgoLock *ergo_set_lock(void *h);
ErgoLock *ergo_set_lock(void *h) { return &((ErgoSet *)h)->mu; }

/* The next member's id; under the Set's lock. */
int64_t ergo_set_take_id(void *h) {
    ErgoSet *s = (ErgoSet *)h;
    int64_t id = s->next_id;
    s->next_id = id + 1;
    return id;
}

static int set_is_closed(ErgoSet *s) {
    ergo_lock(&s->mu);
    int closed = s->closed != 0u;
    ergo_unlock(&s->mu);
    return closed;
}

int64_t ergo_set_member_run(void *h, void *body, uint64_t tags, int64_t id);

int64_t ergo_set_go(void *h, void *body, uint64_t tags) {
    ErgoSet *s = (ErgoSet *)h;
    ergo_lock(&s->mu);
    if (s->closed != 0u) {
        ergo_unlock(&s->mu);
        return 1;
    }
    int64_t id = ergo_set_take_id(h);
    ergo_unlock(&s->mu);
    (void)ergo_set_member_run(h, body, tags, id);
    return 0;
}

uint8_t *ergo_set_member_buf(void *h) { return task_buf(((ErgoSet *)h)->fail->size); }

/* set_member_end records a member's return (its closure tag; the buffer
   is freed), by the policy (runtime/v1/set.go's end): a typed failure
   under LogFailures while the Set is open, or after the Set ended (the
   expected result of its stop), is dropped; else it ends the Set:
   admission closes and every Wait gives it. 1 when this end closed the
   Set. */
static int64_t set_member_end(ErgoSet *s, uint8_t *buf, int64_t tag, uint64_t tags) {
    int64_t closes = 0;
    if (tag != 0) {
        uint8_t *e = task_buf(s->fail->size);
        task_fail_as(e, buf, tag, tags, s->poff, s->fail->size);
        (void)ergo_desc_share(s->fail, e);
        ergo_lock(&s->mu);
        if (s->closed == 0u && s->kind != 1) {
            s->closed = 1u;
            closes = 1;
            task_copy(set_fail(s), e, s->fail->size);
            s->failed = 1u;
        }
        ergo_unlock(&s->mu);
        if (closes == 0) {
            ergo_desc_drop(s->fail, e);
        }
        ergo_free(e);
    }
    ergo_free(buf);
    return closes;
}

void ergo_set_member_end(void *h, uint8_t *buf, int64_t tag, uint64_t tags) {
    (void)set_member_end((ErgoSet *)h, buf, tag, tags);
}

/* Under the Set's lock, as the words after it. */
int32_t ergo_set_closed(void *h) { return ((ErgoSet *)h)->closed != 0u; }

int64_t *ergo_set_running_word(void *h) { return &((ErgoSet *)h)->running; }

void **ergo_set_waiters_word(void *h) { return &((ErgoSet *)h)->waiters; }

void **ergo_set_members_word(void *h) { return &((ErgoSet *)h)->members; }

/* Takes the running fiber's note off the Set's list: whether its last
   join of the Set parked. The Set's lock is held. */
static int set_take_waited(ErgoSet *s) {
    void *me = exits_now();
    SetWaited **at = &s->waited;
    while (*at != NULL && (*at)->who != me) {
        at = &(*at)->next;
    }
    SetWaited *w = *at;
    if (w == NULL) {
        return 0;
    }
    *at = w->next;
    ergo_free(w);
    return 1;
}

/* Notes whether the running fiber's join of the Set parked, in place of
   its last note; under the Set's lock. */
void ergo_set_waited(void *h, int did_park);
void ergo_set_waited(void *h, int did_park) {
    ErgoSet *s = (ErgoSet *)h;
    (void)set_take_waited(s);
    if (did_park) {
        SetWaited *w = (SetWaited *)ergo_alloc(sizeof(SetWaited));
        w->who = exits_now();
        w->next = s->waited;
        s->waited = w;
    }
}

void ergo_set_wait(void *out, void *h, uint64_t e_off) {
    ErgoSet *s = (ErgoSet *)h;
    uint8_t *o = (uint8_t *)out;
    ergo_lock(&s->mu);
    int parked = set_take_waited(s);
    ErgoDefectCell *d = s->defect;
    s->defect = NULL;
    int failed = s->failed != 0u;
    ergo_unlock(&s->mu);
    if (d != NULL) {
        /* The Set's defects are raised once (Go's Wait raises the failure
           joined with them, a cause of its own, and clears them). */
        if (failed) {
            d->cause_count += 1;
        }
        ergo_raise_recorded_defect(d);
    }
    if (parked) {
        /* The waiter was stopped while it waited (Go's Set.Wait checks its
           stop after each park, and only then). */
        ergo_unwind_stop();
    }
    if (!failed) {
        if (s->fail != NULL) {
            task_zero(o + e_off, s->fail->size);
        }
        *(int64_t *)o = 0;
        return;
    }
    /* Written once, before failed was, and shared: read without the lock. */
    task_copy(o + e_off, set_fail(s), s->fail->size);
    ergo_desc_dup(s->fail, o + e_off);
    *(int64_t *)o = 1;
}

void ergo_set_stop(void *h) {
    ErgoSet *s = (ErgoSet *)h;
    ergo_lock(&s->mu);
    s->closed = 1u;
    ergo_unlock(&s->mu);
}

int64_t ergo_set_len(void *h) {
    ErgoSet *s = (ErgoSet *)h;
    ergo_lock(&s->mu);
    int64_t n = s->running;
    ergo_unlock(&s->mu);
    return n;
}

typedef void (*ExitBody)(void *arg);
static ErgoExits *exits_now(void);
static ErgoDefectCell *exit_contain(ErgoExits *x, ExitBody fn, void *arg, int64_t *stopped) __attribute__((noinline));

/* A body closure called into buf, its tag kept. */
typedef struct ExitBodyRun {
    void *body;
    uint8_t *buf;
    int64_t tag;
} ExitBodyRun;

static void exit_call_body(void *arg) {
    ExitBodyRun *r = (ExitBodyRun *)arg;
    r->tag = ergo_call_closure(r->body, NULL, r->buf);
}

/* A std/task Task (task.Go) runs its body inline at Go and keeps how it
   ended: its tag (0 the value of descriptor t, i+1 failure i, written by
   the body's boxed entry) and that value or failure. exitOf writes the
   pair (int, E) at out: 0 (taskDone), or 1 and the failure at e_off (a
   defect ended the run already, and nothing stops a task that has ended,
   so Defected and Stopped cannot occur). value moves the value out, once;
   the cell's drop drops what was not moved. */
typedef struct ErgoTask {
    ErgoDropFn drop;
    const ErgoTypeDesc *t;
    const ErgoTypeDesc *e;
    int64_t tag;
    uint32_t taken;
    /* Whether a join read the task's defect (ExitOf, OutcomeOf, Wait). */
    _Atomic uint32_t observed;
    /* The defect that ended the run (status 2), or NULL. */
    ErgoDefectCell *defect;
    /* The fiber a spawned task runs on until ergo_task_join takes it
       (ergo_task_fiber.c); NULL for one that ran inline. */
    void *fiber;
    /* The context chain head its spawner had when it was made (one
       reference), until ergo_task_run installs it as the task's own. */
    void *ctx_head;
} ErgoTask;

#define TASK_BUF ((sizeof(ErgoTask) + 15u) & ~(size_t)15u)

static uint8_t *task_held(ErgoTask *k) { return (uint8_t *)k + TASK_BUF; }

void ergo_task_drop_payload(void *h) {
    ErgoTask *k = (ErgoTask *)h;
    if (k->taken == 0u && k->tag >= 0) {
        ergo_desc_drop(k->tag == 0 ? k->t : k->e, task_held(k));
    }
    if (k->ctx_head != NULL) {
        ergo_handle_drop(k->ctx_head);
    }
    if (k->defect != NULL) {
        ErgoDefectCell *d = k->defect;
        k->defect = NULL;
        if (k->observed == 0u) {
            /* No join read it: the release of an unconsumed task raises
               it (runtime.md: a child's defect re-raises in the parent
               that releases it). The cell's block is the defect path's. */
            ergo_raise_recorded_defect(d);
        }
        ergo_defect_cell_drop(d);
    }
}

void ergo_task_set_status(void *h, int64_t status) {
    ErgoTask *k = (ErgoTask *)h;
    if (k->defect != NULL) {
        return;
    }
    k->tag = -status;
}

void ergo_task_set_defect(void *h, void *cell) {
    ErgoTask *k = (ErgoTask *)h;
    if (cell == NULL) {
        return;
    }
    if (k->defect != NULL) {
        k->defect->defect_count += 1;
        k->defect->cause_count += 1;
        ergo_defect_cell_drop((ErgoDefectCell *)cell);
        return;
    }
    if (k->taken == 0u && k->tag >= 0) {
        ergo_desc_drop(k->tag == 0 ? k->t : k->e, task_held(k));
    }
    k->defect = (ErgoDefectCell *)cell;
    k->tag = -2;
}

static uint64_t task_span(const ErgoTask *k) { return k->t->size > k->e->size ? k->t->size : k->e->size; }

void *ergo_task_cell(const ErgoTypeDesc *t, const ErgoTypeDesc *e) {
    uint64_t n = t->size > e->size ? t->size : e->size;
    ErgoTask *k = (ErgoTask *)ergo_rc_alloc((uint64_t)TASK_BUF + n + 16u, 0u, ERGO_RC_FLAG_SHARED);
    k->drop = ergo_task_drop_payload;
    k->t = t;
    k->e = e;
    k->tag = 0;
    k->taken = 0u;
    k->observed = 0u;
    k->defect = NULL;
    k->fiber = NULL;
    k->ctx_head = ergo_rc_dup(ergo_task_ctx_get());
    return k;
}

/* The body runs with the head its cell took at spawn as the running
   task's (its fiber's record, or its spawner's when it runs inline); the
   head it ends with is dropped and the record's earlier head given
   back. */
void ergo_task_run(void *h, void *body, uint64_t tags, int64_t poff) {
    ErgoTask *k = (ErgoTask *)h;
    ErgoExits *x = exits_now();
    void *saved = x->ctx_head;
    x->ctx_head = k->ctx_head;
    k->ctx_head = NULL;
    uint8_t *buf = task_buf(task_span(k));
    ExitBodyRun run = {body, buf, 0};
    int64_t stopped = 0;
    ErgoDefectCell *d = exit_contain(x, exit_call_body, &run, &stopped);
    if (x->ctx_head != NULL) {
        ergo_handle_drop(x->ctx_head);
    }
    x->ctx_head = saved;
    if (d != NULL) {
        k->defect = d;
        k->tag = -2;
    } else if (stopped != 0) {
        k->tag = -3;
    } else if ((k->tag = run.tag) == 0) {
        task_copy(task_held(k), buf, k->t->size);
    } else {
        /* Two tasks may each read it: every read takes a reference. */
        task_fail_as(task_held(k), buf, k->tag, tags, poff, k->e->size);
        (void)ergo_desc_share(k->e, task_held(k));
    }
    ergo_free(buf);
}

void **ergo_task_fiber_word(void *h) { return &((ErgoTask *)h)->fiber; }

void *ergo_task_go(void *body, const ErgoTypeDesc *t, const ErgoTypeDesc *e, uint64_t tags, int64_t poff) {
    void *k = ergo_task_cell(t, e);
    ergo_task_run(k, body, tags, poff);
    return k;
}

/* The pair (status, E) of how the task ended: a defect is status 2 with
   E's words zero. */
static void task_exit_pair(void *out, void *h, uint64_t e_off) {
    ErgoTask *k = (ErgoTask *)h;
    uint8_t *o = (uint8_t *)out;
    if (k->tag < 0) {
        if (k->e != NULL) task_zero(o + e_off, k->e->size);
        *(int64_t *)o = -k->tag;
        return;
    }
    if (k->tag == 0) {
        if (k->e != NULL) {
            task_zero(o + e_off, k->e->size);
        }
        *(int64_t *)o = 0;
        return;
    }
    task_copy(o + e_off, task_held(k), k->e->size);
    ergo_desc_dup(k->e, o + e_off);
    *(int64_t *)o = 1;
}

_Noreturn static void exit_raise(ErgoDefectCell *c);
static int exit_stop_pending(void);

void ergo_task_exit(void *out, void *h, uint64_t e_off) {
    ErgoTask *k = (ErgoTask *)h;
    if (k->defect != NULL) {
        k->observed = 1u;
        ergo_raise_recorded_defect(ergo_defect_cell_dup(k->defect));
    }
    /* A stop that ended the task and was not the waiter's (an alarm's, one
       of the task's starter) is raised in the waiter as its own (runtime/v1
       task.go, Wait). Outside every task the pair says so. */
    if (k->tag == -3 && !exit_stop_pending() && exits_now()->boundary != NULL) {
        exit_raise(NULL);
    }
    /* A stopped waiter takes no result, even of a task that ended first
       (runtime/rt's WaitBy): the task's defect, else the interruption. */
    ergo_unwind_stop();
    task_exit_pair(out, h, e_off);
}

static int exit_stop_pending(void);

void ergo_task_exit_contained(void *out, void *h, uint64_t e_off) {
    ErgoTask *k = (ErgoTask *)h;
    if (exit_stop_pending() && exits_now()->boundary != NULL) {
        /* ExitOf of a stopped waiter ends as Wait does. */
        ergo_task_exit(out, h, e_off);
    }
    if (k->defect != NULL) {
        k->observed = 1u;
    }
    task_exit_pair(out, h, e_off);
}

/* std/task's Defect handle (a mir KHandle, dropped by ergo_handle_drop):
   a shared counted cell whose word 0 drops the one reference word 1
   holds to the task's ErgoDefectCell. */
typedef struct DefectView {
    ErgoDropFn drop;
    ErgoDefectCell *cell;
} DefectView;

static void defect_view_drop(void *p) { ergo_defect_cell_drop(((DefectView *)p)->cell); }

static const ErgoDefectCell *defect_of(void *d) { return d != NULL ? ((const DefectView *)d)->cell : NULL; }

void *ergo_task_defect(void *h) {
    ErgoTask *k = (ErgoTask *)h;
    if (k->defect == NULL) {
        return NULL;
    }
    k->observed = 1u;
    DefectView *v = (DefectView *)ergo_rc_alloc(sizeof(DefectView), 0u, ERGO_RC_FLAG_SHARED);
    if (v == NULL) {
        static const char oom[] = "fatal error: runtime: out of memory\n";
        ergo_stdout_flush();
        (void)ergo_write(2, (const uint8_t *)oom, (int64_t)(sizeof(oom) - 1u));
        ergo_sys_exit(2);
    }
    v->drop = defect_view_drop;
    v->cell = ergo_defect_cell_dup(k->defect);
    return v;
}

void ergo_defect_drop(void *d) { ergo_handle_drop(d); }

int64_t ergo_defect_has(void *d, const ErgoTypeDesc *desc, const uint8_t *key, int64_t key_len) {
    return ergo_defect_cell_has_type(defect_of(d), desc, key, key_len) != 0;
}

int64_t ergo_defect_as(void *out, void *d, const ErgoTypeDesc *desc, const uint8_t *key, int64_t key_len) {
    return ergo_defect_cell_as_type(defect_of(d), desc, key, key_len, out) != 0;
}

int64_t ergo_defect_count(void *d) {
    const ErgoDefectCell *c = defect_of(d);
    return c != NULL ? c->defect_count : 0;
}

ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

/* Defect.Text: the first defect's report without its "panic: " head and
   its last newline, the text Go's Defected.Reason holds (runtime/v1
   defectReason: rt.Text of the first defect's value). */
ErgoStr ergo_defect_text(void *d) {
    static const char head[] = "panic: ";
    const ErgoDefectCell *c = defect_of(d);
    const uint8_t *p = c != NULL ? c->msg : NULL;
    int64_t n = p != NULL ? c->msg_len : 0;
    int64_t h = (int64_t)(sizeof(head) - 1u);
    if (n >= h && __builtin_memcmp(p, head, (size_t)h) == 0) {
        p += h;
        n -= h;
    }
    if (n > 0 && p[n - 1] == '\n') {
        n--;
    }
    return ergo_host_text(p, n);
}

ErgoStr ergo_defect_position(void *d) {
    const ErgoDefectCell *c = defect_of(d);
    return ergo_host_text(c != NULL ? c->site : NULL, c != NULL && c->site != NULL ? c->site_len : 0);
}

int64_t ergo_defect_occurrence(void *d) {
    const ErgoDefectCell *c = defect_of(d);
    return c != NULL ? (int64_t)c->occurrence : 0;
}

int64_t ergo_defect_cause_count(void *d) {
    const ErgoDefectCell *c = defect_of(d);
    return c != NULL ? c->cause_count : 0;
}

void ergo_task_value(void *out, void *h) {
    ErgoTask *k = (ErgoTask *)h;
    if (k->tag != 0 || k->taken != 0u) {
        TASK_DEFECT("fatal error: nb2: task value of a task that did not end with one\n");
    }
    task_copy((uint8_t *)out, task_held(k), k->t->size);
    k->taken = 1u;
}

/* tasks.Transform's limit below 1: the Go route's panic, a defect of
   the caller. */
void ergo_tasks_transform_limit(int64_t limit) {
    if (limit >= 1) {
        return;
    }
    {
        uint8_t msg[96];
        int64_t n = 0;
        const char *p1 = "panic: tasks.Transform: limit ";
        while (p1[n] != '\0') {
            msg[n] = (uint8_t)p1[n];
            n++;
        }
        uint8_t dig[24];
        int64_t d = 0;
        uint64_t v = limit < 0 ? (uint64_t)(-(limit + 1)) + 1u : (uint64_t)limit;
        do {
            dig[d++] = (uint8_t)('0' + v % 10u);
            v /= 10u;
        } while (v != 0u);
        if (limit < 0) {
            msg[n++] = '-';
        }
        while (d > 0) {
            msg[n++] = dig[--d];
        }
        const char *p2 = " is less than 1\n";
        for (int64_t i = 0; p2[i] != '\0'; i++) {
            msg[n++] = (uint8_t)p2[i];
        }
        task_defect(msg, n);
    }
}

/* tasks.Transform: f of each element of xs in order, inline: the one
   schedule of a limit of 1, or of one element (ergo_task_fiber.c's
   ergo_tasks_transform_spawn runs the others on fibers). It writes
   at out the triple (int, []B, E): the status at byte 0 (0, or f's
   failure tag), the slice at s_off, the first failure (fail_size bytes) at
   e_off, after which no call starts and the values made so far are
   dropped. The part it does not give is zero, as ergo_task_exit's: the
   counted caller drops the whole triple, so stale words there would be
   dropped. An element is f's to take over, so it is dup'd from xs. */
void ergo_tasks_transform(void *out, const ErgoTypeDesc *a, const ErgoTypeDesc *b, const ErgoSlice *xsp, int64_t limit, void *f, uint64_t s_off, uint64_t e_off, uint64_t fail_size, uint64_t tags, int64_t poff) {
    ergo_tasks_transform_limit(limit);
    ErgoSlice xs = *xsp;
    uint64_t need = b->size > fail_size ? b->size : fail_size;
    uint8_t *buf = task_buf(need);
    uint8_t *arg = task_buf(a->size);
    ErgoSlice acc;
    acc.ptr = NULL;
    acc.len = 0;
    acc.cap = 0;
    for (int64_t i = 0; i < xs.len; i++) {
        task_copy(arg, (const uint8_t *)xs.ptr + (uint64_t)i * a->size, a->size);
        ergo_desc_dup(a, arg);
        int64_t tag = ergo_call_closure(f, arg, buf);
        if (tag != 0) {
            if (acc.ptr != NULL) {
                ergo_rc_drop_elems(acc.ptr, b);
            }
            task_fail_as((uint8_t *)out + e_off, buf, tag, tags, poff, fail_size);
            task_zero((uint8_t *)out + s_off, sizeof(ErgoSlice));
            *(int64_t *)out = tag;
            ergo_free(arg);
            ergo_free(buf);
            return;
        }
        acc = ergo_slice_append(acc, b, buf, 1);
    }
    ergo_free(arg);
    ergo_free(buf);
    *(ErgoSlice *)((uint8_t *)out + s_off) = acc;
    task_zero((uint8_t *)out + e_off, fail_size);
    *(int64_t *)out = 0;
}

/* One call of tasks.Transform on its own fiber (ergo_task_fiber.c's
   ergo_tasks_transform_spawn): f of the element at x (of descriptor a,
   dup'd, as f takes it over) under a defect boundary on the running
   fiber's exit stack. It writes f's value or raw failure at buf and
   answers f's tag; a defect answers 0 with *defect (an owned
   ErgoDefectCell) set, a stop 0 with *stopped 1. */
typedef struct TransformCallRun {
    void *f;
    uint8_t *arg;
    uint8_t *buf;
    int64_t tag;
} TransformCallRun;

static void transform_call_body(void *p) {
    TransformCallRun *r = (TransformCallRun *)p;
    r->tag = ergo_call_closure(r->f, r->arg, r->buf);
}

int64_t ergo_transform_call(void *f, const ErgoTypeDesc *a, const uint8_t *x, uint8_t *buf, void **defect, int64_t *stopped) {
    uint8_t *arg = task_buf(a->size);
    task_copy(arg, x, a->size);
    ergo_desc_dup(a, arg);
    TransformCallRun run = {f, arg, buf, 0};
    ErgoDefectCell *d = exit_contain(exits_now(), transform_call_body, &run, stopped);
    ergo_free(arg);
    *defect = d;
    return d != NULL || *stopped != 0 ? 0 : run.tag;
}

/* The failure E (size bytes) at dst of the closure failure raw f's boxed
   entry wrote with tag, as ergo_tasks_transform writes it. */
void ergo_transform_fail_as(uint8_t *dst, const uint8_t *raw, int64_t tag, uint64_t tags, int64_t poff, uint64_t size) {
    task_fail_as(dst, raw, tag, tags, poff, size);
}

/* A zeroed buffer of up to n bytes (task_buf), freed with ergo_free. */
uint8_t *ergo_task_zeroed(uint64_t n) { return task_buf(n); }

/* scope.OnExit (touched for CALL). The exit stack holds the live frames'
   actions, innermost last; a NULL entry opens a frame's segment. An action
   is a counted closure the stack holds one reference to. Each is taken off
   before it runs, so a defect inside one (which unwinds) runs the others
   once. The stack's block is freed when it empties: a program that ends
   leaves no live block.
   Each task fiber and Set member fiber (ergo_task_fiber.c) has its own
   stack, the first word of its run record; Main's, and a fiber's that is no task's, is the one
   below. A defect unwinds only the running fiber's, as Go runs only the
   panicking goroutine's deferred calls. */
static ErgoExits exit_main;

#if defined(ERGO_FREESTANDING) || !defined(__APPLE__)
/* Weak: a reference that pulls in no fiber code (objfmt's archive rule;
   a hosted host that links ergo_task.c alone, as test-ref-asan), NULL in
   a program that spawns no task. */
__attribute__((weak)) void ergo_task_fiber_main(void *arg);
__attribute__((weak)) void ergo_set_fiber_main(void *arg);
__attribute__((weak)) void ergo_transform_fiber_main(void *arg);
#endif

/* The hosted form reads the running fiber as the freestanding one does:
   every task on every worker has its own stack (HostedLinux). */
static ErgoExits *exits_now(void) {
#if defined(ERGO_FREESTANDING) || !defined(__APPLE__)
#if defined(ERGO_FREESTANDING)
    ErgoFiber *f = ERGO_TB_FIELD(sched).fiber;
#else
    ErgoFiber *f = ergo_fiber_self != NULL ? ergo_fiber_self() : NULL;
#endif
    if (f != NULL && ergo_task_fiber_main != NULL && f->fn == ergo_task_fiber_main) {
        return (ErgoExits *)f->arg;
    }
    if (f != NULL && ergo_set_fiber_main != NULL && f->fn == ergo_set_fiber_main) {
        return (ErgoExits *)f->arg;
    }
    if (f != NULL && ergo_transform_fiber_main != NULL && f->fn == ergo_transform_fiber_main) {
        return (ErgoExits *)f->arg;
    }
#endif
    return &exit_main;
}

/* The running fiber: the thread block's (a scheduler fiber), NULL off
   every fiber. */
static ErgoFiber *exit_fiber_now(void) {
#if defined(ERGO_FREESTANDING)
    if (ergo_task_fiber_main == NULL && ergo_set_fiber_main == NULL && ergo_transform_fiber_main == NULL) {
        return NULL;
    }
    return ERGO_TB_FIELD(sched).fiber;
#elif defined(__APPLE__)
    return NULL;
#else
    if (ergo_fiber_self == NULL) {
        return NULL;
    }
    return ergo_fiber_self();
#endif
}

/* Whether a stop of the running fiber is pending: requested, unmasked
   (I1; the scheduler's ergo_fiber_stopping, read here through the fiber's
   words so this unit pulls in no scheduler code). */
static int exit_stop_pending(void) {
    ErgoFiber *f = exit_fiber_now();
    return f != NULL && atomic_load_explicit(&f->stop, memory_order_seq_cst) != 0u &&
           atomic_load_explicit(&f->mask, memory_order_relaxed) == 0u;
}

/* Whether a stop of the running fiber was requested, masked or not. */
static int exit_stop_requested(void) {
    ErgoFiber *f = exit_fiber_now();
    return f != NULL && atomic_load_explicit(&f->stop, memory_order_seq_cst) != 0u;
}

/* A defect boundary (ergo_unwind.h's frame): a task's run, a Set member's
   run, or one exit action. It is linked on the running fiber's exit stack
   (ErgoExits.boundary), so a defect or a stop on one fiber finds that
   fiber's own boundary. base is the exit stack's depth when it opened:
   the actions above it are the ones a defect inside it unwinds. The
   fiber's in_action and unwinding are given back when it resumes. */
typedef struct ErgoExitBoundary {
    ErgoUnwindFrame frame;
    struct ErgoExitBoundary *outer;
    uint64_t base;
    int64_t in_action;
    int64_t unwinding;
    ErgoDefectCell *defect;
    int64_t stopped;
} ErgoExitBoundary;

/* exit_contain runs fn(arg) under a boundary on x, the running fiber's
   exit stack. It answers NULL when fn returned or (with *stopped 1) a
   stop unwound it, or the owned defect cell that unwound it. The frame
   pointer is forced (__builtin_frame_address), so the saved rbp/x29 is
   this frame's and ergo_unwind_walk stops at it. */
static ErgoDefectCell *exit_contain(ErgoExits *x, ExitBody fn, void *arg, int64_t *stopped) {
    ErgoExitBoundary b;
    volatile ErgoExitBoundary *vb = &b;
    volatile uintptr_t fp = (uintptr_t)__builtin_frame_address(0);
    (void)fp;
    b.outer = x->boundary;
    b.base = x->len;
    b.in_action = x->in_action;
    b.unwinding = x->unwinding;
    b.defect = NULL;
    b.stopped = 0;
    *stopped = 0;
    x->boundary = &b;
    if (ergo_unwind_set(&b.frame) == 0) {
        fn(arg);
        x->boundary = vb->outer;
        return NULL;
    }
    x->boundary = vb->outer;
    x->in_action = vb->in_action;
    x->unwinding = vb->unwinding;
    *stopped = vb->stopped;
    return vb->defect;
}

static int64_t set_member_end(ErgoSet *s, uint8_t *buf, int64_t tag, uint64_t tags);

/* set_member_defect_end records the defect d (owned) that ended a member,
   by the policy (runtime/v1/set.go's end): under LogFailures while the
   Set is open it is written to standard error and dropped; after the Set
   ended it joins the Set's kept defect; else it ends the Set (admission
   closes, the defect is kept for Wait). 1 when this end closed the Set:
   the member's fiber then stops the others. */
static int64_t set_member_defect_end(ErgoSet *s, ErgoDefectCell *d) {
    if (s->kind == 1 && !set_is_closed(s)) {
        if (d->msg != NULL && d->msg_len > 0) {
            (void)ergo_write(2, d->msg, d->msg_len);
        }
        ergo_defect_cell_drop(d);
        return 0;
    }
    ergo_lock(&s->mu);
    int64_t closes = s->closed == 0u;
    s->closed = 1u;
    int joined = s->defect != NULL;
    if (joined) {
        s->defect->defect_count += 1;
        s->defect->cause_count += 1;
    } else {
        s->defect = d;
    }
    ergo_unlock(&s->mu);
    if (joined) {
        ergo_defect_cell_drop(d);
    }
    return closes;
}

/* set_restarts is whether a member's defect runs its body again
   (runtime/v1/set.go's restarts): Restart with a decide closure, the Set
   open and the member not stopped, and decide's answer for the member's
   id a wait >= 0 (a positive wait is slept on the Scheduler by the Ergo
   decide body), after which the Set is still open and no stop came. */
static int set_restarts(ErgoSet *s, int64_t id) {
    if (s->kind != 2 || s->decide == NULL || set_is_closed(s) || exit_stop_requested()) {
        return 0;
    }
    int64_t idv = id;
    int64_t waitv = 0;
    int64_t dtag = ergo_call_closure(s->decide, &idv, &waitv);
    return dtag == 0 && waitv >= 0 && !set_is_closed(s) && !exit_stop_requested();
}

/* ergo_set_member_run runs a Set member's body under a boundary until its
   policy ends it: a return ends it with its typed failure
   (set_member_end), a stop ends it with nothing recorded (an
   interruption), and a defect restarts it under Restart (set_restarts)
   or ends it (set_member_defect_end). 1 when the member's end closed the
   Set, so its fiber stops the members still running. */
int64_t ergo_set_member_run(void *h, void *body, uint64_t tags, int64_t id) {
    ErgoSet *s = (ErgoSet *)h;
    uint8_t *buf = ergo_set_member_buf(h);
    for (;;) {
        task_zero(buf, s->fail->size);
        ExitBodyRun run = {body, buf, 0};
        int64_t stopped = 0;
        ErgoDefectCell *d = exit_contain(exits_now(), exit_call_body, &run, &stopped);
        if (d == NULL && stopped != 0) {
            ergo_free(buf);
            return 0;
        }
        if (d == NULL) {
            return set_member_end(s, buf, run.tag, tags);
        }
        if (set_restarts(s, id)) {
            ergo_defect_cell_drop(d);
            continue;
        }
        ergo_free(buf);
        return set_member_defect_end(s, d);
    }
}

static void **exit_slots(ErgoExits *x) {
    return x->stack != NULL ? x->stack : x->inline_buf;
}

static void exit_push(ErgoExits *x, void *p) {
    uint64_t cap = x->stack != NULL ? x->cap : (uint64_t)ERGO_EXITS_INLINE;
    if (x->len == cap) {
        uint64_t next_cap = cap * 2u;
        void **src = exit_slots(x);
        void **next = (void **)ergo_alloc((size_t)(next_cap * sizeof(void *)));
        for (uint64_t i = 0; i < x->len; i++) {
            next[i] = src[i];
        }
        if (x->stack != NULL) {
            ergo_free(x->stack);
        }
        x->stack = next;
        x->cap = next_cap;
    }
    exit_slots(x)[x->len++] = p;
}

static void exit_settle(ErgoExits *x) {
    if (x->len == 0u && x->stack != NULL) {
        ergo_free(x->stack);
        x->stack = NULL;
        x->cap = 0u;
    }
}

static void exit_call_action(void *a) {
    uint8_t out[16];
    (void)ergo_call_closure(a, NULL, out);
}

/* exit_run_one runs the action a (its reference taken off the stack) on
   the running fiber, masked (I2: a stop waits until the action ends) and
   under a boundary of its own, so a defect inside it ends only it: the
   owned defect is answered, the caller joins it and runs the remaining
   actions. A stop raised inside it (a Wait on a task a stop ended) ends
   only it too, and sets *stopped; an action no stop ended leaves *stopped
   as it was, so one word folds a whole segment's answers. */
static ErgoDefectCell *exit_run_action(void *a, int64_t *stopped) {
    ErgoExits *x = exits_now();
    ErgoFiber *f = exit_fiber_now();
    if (f != NULL) {
        atomic_fetch_add_explicit(&f->mask, 1u, memory_order_seq_cst);
    }
    x->in_action++;
    int64_t raised = 0;
    ErgoDefectCell *d = exit_contain(x, exit_call_action, a, &raised);
    *stopped |= raised;
    x->in_action--;
    ergo_closure_drop(a);
    if (f != NULL) {
        atomic_fetch_sub_explicit(&f->mask, 1u, memory_order_seq_cst);
    }
    return d;
}

/* exit_run_one is one action of a fiber that unwinds: a stop it raised
   changes nothing, for the fiber unwinds for a stop already, or for a
   defect, which is the end before a stop. */
static ErgoDefectCell *exit_run_one(void *a) {
    int64_t stopped = 0;
    return exit_run_action(a, &stopped);
}

/* exit_unwind_down runs x's actions above depth base, innermost first,
   each by exit_run_one, joining each one's defect into *first (the first
   one stays the defect, a later one counts in it) and never stopping at
   one. */
static void exit_unwind_down(ErgoExits *x, uint64_t base, ErgoDefectCell **first) {
    while (x->len > base) {
        void *a = exit_slots(x)[--x->len];
        if (a == NULL) {
            continue;
        }
        ErgoDefectCell *d = exit_run_one(a);
        ergo_defect_cell_record(first, d);
    }
    exit_settle(x);
}

void *ergo_task_ctx_get(void) { return exits_now()->ctx_head; }

void ergo_task_ctx_set(void *head) {
    ErgoExits *x = exits_now();
    void *old = x->ctx_head;
    x->ctx_head = ergo_rc_dup(head);
    if (old != NULL) {
        ergo_handle_drop(old);
    }
}

void ergo_exit_enter(void) { exit_push(exits_now(), NULL); }

void ergo_on_exit(void *body) { exit_push(exits_now(), ergo_rc_dup(body)); }

_Noreturn static void exit_raise(ErgoDefectCell *c);

/* Leave runs the segment's actions; a defect one raised is raised after
   the segment's other actions ran (Go's panic in a deferred call), and
   with no defect so is a stop one raised (runtime/v1 exits.go, end): the
   frame's task ends stopped. Outside every boundary (Main's top) there is
   no task to end, and the stop is dropped. */
void ergo_exit_leave(void) {
    ErgoExits *x = exits_now();
    ErgoDefectCell *first = NULL;
    int64_t stopped = 0;
    while (x->len > 0u) {
        void *a = exit_slots(x)[--x->len];
        if (a == NULL) {
            break;
        }
        ergo_defect_cell_record(&first, exit_run_action(a, &stopped));
    }
    exit_settle(x);
    if (first != NULL || (stopped != 0 && x->boundary != NULL)) {
        exit_raise(first);
    }
}

int ergo_exit_unwinding(void) { return exits_now()->unwinding != 0; }

/* exit_report is a defect's end outside every boundary: held standard
   output, then the report of the first defect (" (in an exit action)"
   when an exit action raised it, the Go route's), exit status 2. */
_Noreturn static void exit_report(ErgoDefectCell *first) {
    ergo_stdout_flush();
    const uint8_t *t = first != NULL ? first->msg : NULL;
    int64_t n = first != NULL ? first->msg_len : 0;
    if (t == NULL) {
        n = 0;
    }
    if (first != NULL && first->in_action != 0 && n > 0 && t[n - 1] == '\n') {
        static const char in_action[] = " (in an exit action)\n";
        (void)ergo_write(2, t, n - 1);
        (void)ergo_write(2, (const uint8_t *)in_action, (int64_t)(sizeof(in_action) - 1u));
    } else if (n > 0) {
        (void)ergo_write(2, t, n);
    }
    ergo_sys_exit(2);
}

/* exit_raise unwinds the running fiber for the defect c (owned), or for a
   stop when c is NULL: the actions inside its innermost boundary run
   (exit_unwind_down; a defect one raises is the first when the fiber was
   stopping, else it joins c), the frames between drop their live counted
   slots (ergo_unwind_walk over the program's unwind table, from the
   caller's frame record), and the fiber resumes at the boundary. With no
   boundary (Main's top) every action runs and the first defect ends the
   process (exit_report). */
_Noreturn static void exit_raise(ErgoDefectCell *c) {
    ErgoExits *x = exits_now();
    ErgoExitBoundary *b = x->boundary;
    x->unwinding = c != NULL ? 1 : 2;
    ErgoDefectCell *first = c;
    exit_unwind_down(x, b != NULL ? b->base : 0u, &first);
    if (b == NULL) {
        exit_report(first);
    }
    const uintptr_t *rec = (const uintptr_t *)__builtin_frame_address(0);
    uintptr_t from_fp = rec[0];
    if (from_fp > (uintptr_t)rec && from_fp < b->frame.fp) {
        ergo_unwind_walk(&b->frame, from_fp, rec[1], NULL, NULL, NULL);
    }
    b->defect = first;
    b->stopped = first == NULL;
    ergo_unwind_jump(&b->frame);
}

_Noreturn void ergo_raise_recorded_defect(void *cell) {
    ErgoDefectCell *c = (ErgoDefectCell *)cell;
    if (c == NULL) {
        static const char text[] = "panic: a defect\n";
        c = ergo_defect_cell_create(text, (int64_t)(sizeof(text) - 1u), NULL, 0, NULL, 0, 0);
    }
    if (c == NULL) {
        static const char oom[] = "fatal error: runtime: out of memory\n";
        ergo_stdout_flush();
        (void)ergo_write(2, (const uint8_t *)oom, (int64_t)(sizeof(oom) - 1u));
        ergo_sys_exit(2);
    }
    exit_raise(c);
}

_Noreturn void ergo_exit_defect(const uint8_t *text, int64_t n) {
    ErgoDefectCell *c = ergo_defect_cell_create(text, n, NULL, 0, NULL, 0, exits_now()->in_action > 0);
    if (c == NULL) {
        /* No memory for the cell: the report as it is, no action run. */
        ergo_stdout_flush();
        (void)ergo_write(2, text, n < 0 ? 0 : n);
        ergo_sys_exit(2);
    }
    exit_raise(c);
}

/* die's text is bare ("die at FILE:L:C: " and the payload's text); the
   report is built here, as ergo_assert_failed builds its own: "panic: ",
   the text and a newline, so the defect that ends the process reads as
   the Go route's panic and Defect.Text gives the text back. */
_Noreturn void ergo_die_raise(const uint8_t *text, int64_t n, const ErgoTypeDesc *desc, const void *payload, const uint8_t *type_key, int64_t type_key_len, const uint8_t *at, int64_t at_len) {
    static const char head[] = "panic: ";
    const int64_t h = (int64_t)(sizeof(head) - 1u);
    const int64_t m = n < 0 ? 0 : n;
    uint8_t *b = (uint8_t *)ergo_alloc((size_t)(h + m + 1));
    if (b == NULL) {
        /* No memory for the report: its three parts as they are, no
           action run (ergo_exit_defect's own out-of-memory path). */
        ergo_stdout_flush();
        (void)ergo_write(2, (const uint8_t *)head, h);
        (void)ergo_write(2, text, m);
        (void)ergo_write(2, (const uint8_t *)"\n", 1);
        ergo_sys_exit(2);
    }
    for (int64_t k = 0; k < h; k++) {
        b[k] = (uint8_t)head[k];
    }
    for (int64_t k = 0; k < m; k++) {
        b[h + k] = text[k];
    }
    b[h + m] = (uint8_t)'\n';
    ErgoDefectCell *c = ergo_defect_cell_create(b, h + m + 1, at, at_len, NULL, 0, exits_now()->in_action > 0);
    if (c == NULL) {
        ergo_exit_defect(b, h + m + 1);
    }
    ergo_free(b);
    if (desc != NULL && payload != NULL) {
        /* Two tasks may each read the payload of the defect they join. */
        (void)ergo_desc_share(desc, (void *)(uintptr_t)payload);
        (void)ergo_defect_cell_set_payload(c, desc, payload, type_key, type_key_len);
    }
    exit_raise(c);
}

void ergo_unwind_stop(void) {
    if (!exit_stop_pending() || exits_now()->boundary == NULL) {
        return;
    }
    exit_raise(NULL);
}

static void exit_unwind(ErgoExits *x) {
    ErgoDefectCell *first = NULL;
    exit_unwind_down(x, 0u, &first);
    if (first != NULL) {
        exit_raise(first);
    }
}

void ergo_exit_unwind(void) { exit_unwind(exits_now()); }

void *ergo_exit_unwind_of(ErgoExits *x) {
    ErgoDefectCell *first = NULL;
    exit_unwind_down(x, 0u, &first);
    return first;
}
