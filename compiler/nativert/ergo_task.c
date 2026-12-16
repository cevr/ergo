/* ergo_task.c: std/tasks' Set and Transform on the single-task runtime
   (NB2-TASKS). A task runs its block inline, to completion, where it is
   started: one legal schedule of the Go route's (a task sees another's
   progress only through queues, Refs and Wait), so a program whose result
   does not depend on the schedule gives the Go route's result.

   Under the scheduler (a program that spawns: ergo_task_fiber.c), task.Go
   and a Set's Go start their body on a fiber of its own and the starter
   goes on; every read of how a task or a Set ended (Wait, ExitOf, a Set's
   Wait) first waits for it (ergo_task_join, ergo_set_join).

   INTERIM LIMIT (not a difference from Go on purpose): a member's defect
   ends the run at once with its own text, where the Go route raises it at
   the owner's Wait; and until tasks can be stopped, Stop and Close of a
   Task or a Set wait for what still runs to end on its own (a task only a
   stop would end is the run's deadlock report), and FailFast's first
   failure closes admission while the other members run to their own end.

   A Set is a handle (mir KHandle) like sync.Ref's: a counted cell, shared
   from its birth, its payload starting with its drop routine. Its policy
   is FailFast: the first failure of a member closes admission (a later Go
   is Closed) and every Wait gives that failure. The other policies
   (LogFailures, Restart) differ only when members run at once or defect,
   which they cannot here; they are refused at the Set's making. A failure
   crosses by address, known by its descriptor. */

#include "ergo_rt.h"
#include "ergo_os.h"
#include "fiber.h"

#if !defined(ERGO_FREESTANDING) && !defined(__APPLE__)
/* The scheduler's fiber and TLS and the actor context are optional in a
   hosted program that links ergo_task.c alone: weak references let it
   link and make the cap a no-op outside its fiber/actor. */
#pragma weak ergo_fiber_self
#pragma weak ergo_sched_tls
#pragma weak ergo_actor_tls_get
#endif

typedef struct ErgoSet {
    ErgoDropFn drop;
    const ErgoTypeDesc *fail;
    int64_t poff;
    uint32_t closed;
    uint32_t failed;
    /* The members started on a fiber that have not ended, and the list
       of fibers parked until none runs (ergo_task_fiber.c's SetWaiter). */
    int64_t running;
    void *waiters;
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
}

void *ergo_set_new(const ErgoTypeDesc *fail, int64_t kind, int64_t poff) {
    if (kind != 0) {
        TASK_DEFECT("fatal error: nb2: a tasks.Set policy other than FailFast (interim limit until tasks)\n");
    }
    ErgoSet *s = (ErgoSet *)ergo_rc_alloc((uint64_t)SET_FAIL + fail->size, 0u, ERGO_RC_FLAG_SHARED);
    s->drop = ergo_set_drop_payload;
    s->fail = fail;
    s->poff = poff;
    s->closed = 0u;
    s->failed = 0u;
    s->running = 0;
    s->waiters = NULL;
    return s;
}

int64_t ergo_set_go(void *h, void *body, uint64_t tags) {
    ErgoSet *s = (ErgoSet *)h;
    if (s->closed != 0u) {
        return 1;
    }
    uint8_t *buf = ergo_set_member_buf(h);
    int64_t tag = ergo_call_closure(body, NULL, buf);
    ergo_set_member_end(h, buf, tag, tags);
    return 0;
}

uint8_t *ergo_set_member_buf(void *h) { return task_buf(((ErgoSet *)h)->fail->size); }

void ergo_set_member_end(void *h, uint8_t *buf, int64_t tag, uint64_t tags) {
    ErgoSet *s = (ErgoSet *)h;
    if (tag != 0) {
        s->closed = 1u;
        if (s->failed == 0u) {
            task_fail_as(set_fail(s), buf, tag, tags, s->poff, s->fail->size);
            (void)ergo_desc_share(s->fail, set_fail(s));
            s->failed = 1u;
        } else {
            uint8_t *e = task_buf(s->fail->size);
            task_fail_as(e, buf, tag, tags, s->poff, s->fail->size);
            ergo_desc_drop(s->fail, e);
            ergo_free(e);
        }
    }
    ergo_free(buf);
}

int32_t ergo_set_closed(void *h) { return ((ErgoSet *)h)->closed != 0u; }

int64_t *ergo_set_running_word(void *h) { return &((ErgoSet *)h)->running; }

void **ergo_set_waiters_word(void *h) { return &((ErgoSet *)h)->waiters; }

void ergo_set_wait(void *out, void *h, uint64_t e_off) {
    ErgoSet *s = (ErgoSet *)h;
    uint8_t *o = (uint8_t *)out;
    if (s->failed == 0u) {
        if (s->fail != NULL) {
            task_zero(o + e_off, s->fail->size);
        }
        *(int64_t *)o = 0;
        return;
    }
    task_copy(o + e_off, set_fail(s), s->fail->size);
    ergo_desc_dup(s->fail, o + e_off);
    *(int64_t *)o = 1;
}

void ergo_set_stop(void *h) { ((ErgoSet *)h)->closed = 1u; }

int64_t ergo_set_len(void *h) {
    return ((ErgoSet *)h)->running;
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
    /* How a fiber-ended task exited: 0 its tag/value, 3 stopped that was
       not the waiter's, 4 its step budget ran out (fromcheck's statuses
       for TaskExit/OutcomeOf). Set by ergo_task_note_status at join when
       the fiber ended without returning to ergo_task_fiber_main. */
    int64_t status;
    uint32_t taken;
    uint32_t pad;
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
    if (k->taken == 0u) {
        ergo_desc_drop(k->tag == 0 ? k->t : k->e, task_held(k));
    }
    if (k->ctx_head != NULL) {
        ergo_handle_drop(k->ctx_head);
    }
}

static uint64_t task_span(const ErgoTask *k) { return k->t->size > k->e->size ? k->t->size : k->e->size; }

void *ergo_task_cell(const ErgoTypeDesc *t, const ErgoTypeDesc *e) {
    uint64_t n = t->size > e->size ? t->size : e->size;
    ErgoTask *k = (ErgoTask *)ergo_rc_alloc((uint64_t)TASK_BUF + n + 16u, 0u, ERGO_RC_FLAG_SHARED);
    k->drop = ergo_task_drop_payload;
    k->t = t;
    k->e = e;
    k->tag = 0;
    k->status = 0;
    k->taken = 0u;
    k->fiber = NULL;
    k->ctx_head = ergo_rc_dup(ergo_task_ctx_get());
    return k;
}

static ErgoExits *exits_now(void);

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
    k->tag = ergo_call_closure(body, NULL, buf);
    if (x->ctx_head != NULL) {
        ergo_handle_drop(x->ctx_head);
    }
    x->ctx_head = saved;
    if (k->tag == 0) {
        task_copy(task_held(k), buf, k->t->size);
    } else {
        task_fail_as(task_held(k), buf, k->tag, tags, poff, k->e->size);
    }
    ergo_free(buf);
}

void **ergo_task_fiber_word(void *h) { return &((ErgoTask *)h)->fiber; }

void *ergo_task_go(void *body, const ErgoTypeDesc *t, const ErgoTypeDesc *e, uint64_t tags, int64_t poff) {
    void *k = ergo_task_cell(t, e);
    ergo_task_run(k, body, tags, poff);
    return k;
}

void ergo_task_note_status(void *h, int64_t status) {
    ((ErgoTask *)h)->status = status;
}

void ergo_task_exit(void *out, void *h, uint64_t e_off) {
    ErgoTask *k = (ErgoTask *)h;
    uint8_t *o = (uint8_t *)out;
    if (k->status != 0) {
        if (k->e == NULL) {
            *(int64_t *)o = k->status;
            return;
        }
        task_zero(o + e_off, k->e->size);
        *(int64_t *)o = k->status;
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

void ergo_task_value(void *out, void *h) {
    ErgoTask *k = (ErgoTask *)h;
    if (k->tag != 0 || k->taken != 0u) {
        TASK_DEFECT("fatal error: nb2: task value of a task that did not end with one\n");
    }
    task_copy((uint8_t *)out, task_held(k), k->t->size);
    k->taken = 1u;
}

/* tasks.Transform: f of each element of xs in order, inline. It writes
   at out the triple (int, []B, E): the status at byte 0 (0, or f's
   failure tag), the slice at s_off, the first failure (fail_size bytes) at
   e_off, after which no call starts and the values made so far are
   dropped. The part it does not give is zero, as ergo_task_exit's: the
   counted caller drops the whole triple, so stale words there would be
   dropped. An element is f's to take over, so it is dup'd from xs. */
void ergo_tasks_transform(void *out, const ErgoTypeDesc *a, const ErgoTypeDesc *b, const ErgoSlice *xsp, int64_t limit, void *f, uint64_t s_off, uint64_t e_off, uint64_t fail_size, uint64_t tags, int64_t poff) {
    if (limit < 1) {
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

#if defined(ERGO_FREESTANDING)
/* Weak: a reference that pulls in no fiber code (objfmt's archive rule),
   NULL in a program that spawns no task. */
__attribute__((weak)) void ergo_task_fiber_main(void *arg);
__attribute__((weak)) void ergo_set_fiber_main(void *arg);
#endif

static ErgoExits *exits_now(void) {
#if defined(ERGO_FREESTANDING)
    ErgoFiber *f = ERGO_TB_FIELD(sched).fiber;
    if (f != NULL && ergo_task_fiber_main != NULL && f->fn == ergo_task_fiber_main) {
        return (ErgoExits *)f->arg;
    }
    if (f != NULL && ergo_set_fiber_main != NULL && f->fn == ergo_set_fiber_main) {
        return (ErgoExits *)f->arg;
    }
#endif
    return &exit_main;
}

static void exit_push(ErgoExits *x, void *p) {
    if (x->len == x->cap) {
        uint64_t cap = x->cap == 0u ? 8u : x->cap * 2u;
        void **next = (void **)ergo_alloc((size_t)(cap * sizeof(void *)));
        for (uint64_t i = 0; i < x->len; i++) {
            next[i] = x->stack[i];
        }
        if (x->stack != NULL) {
            ergo_free(x->stack);
        }
        x->stack = next;
        x->cap = cap;
    }
    x->stack[x->len++] = p;
}

static void exit_settle(ErgoExits *x) {
    if (x->len == 0u && x->stack != NULL) {
        ergo_free(x->stack);
        x->stack = NULL;
        x->cap = 0u;
    }
}

static void exit_run(ErgoExits *x, void *a) {
    uint8_t out[16];
    x->in_action++;
    (void)ergo_call_closure(a, NULL, out);
    x->in_action--;
    ergo_closure_drop(a);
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

void ergo_exit_leave(void) {
    ErgoExits *x = exits_now();
    while (x->len > 0u) {
        void *a = x->stack[--x->len];
        if (a == NULL) {
            break;
        }
        exit_run(x, a);
    }
    exit_settle(x);
}

static int exit_unwinding;
static const uint8_t *exit_first;
static int64_t exit_first_n;
static int exit_first_in_action;

int ergo_exit_unwinding(void) { return exit_unwinding; }

_Noreturn void ergo_exit_defect(const uint8_t *text, int64_t n) {
    if (!exit_unwinding) {
        exit_unwinding = 1;
        exit_first = text;
        exit_first_n = n;
        exit_first_in_action = exits_now()->in_action > 0;
    }
    ergo_exit_unwind();
    ergo_stdout_flush();
    if (exit_first_in_action && exit_first_n > 0 && exit_first[exit_first_n - 1] == '\n') {
        /* The Go route's report of a defect an exit action raised. */
        static const char in_action[] = " (in an exit action)\n";
        (void)ergo_write(2, exit_first, exit_first_n - 1);
        (void)ergo_write(2, (const uint8_t *)in_action, (int64_t)(sizeof(in_action) - 1u));
    } else {
        (void)ergo_write(2, exit_first, exit_first_n);
    }
    ergo_sys_exit(2);
}

void ergo_exit_unwind(void) {
    ErgoExits *x = exits_now();
    while (x->len > 0u) {
        void *a = x->stack[--x->len];
        if (a != NULL) {
            exit_run(x, a);
        }
    }
    exit_settle(x);
}
