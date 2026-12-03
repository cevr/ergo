/* ergo_task.c: std/tasks' Set and Transform on the single-task runtime
   (NB2-TASKS). A task runs its block inline, to completion, where it is
   started: one legal schedule of the Go route's (a task sees another's
   progress only through queues, Refs and Wait), so a program whose result
   does not depend on the schedule gives the Go route's result.

   INTERIM LIMIT (not a difference from Go on purpose): one task runs, so
   an operation that would park is a defect (ergo_queue.c), and a member's
   defect ends the run at once with its own text, where the Go route
   raises it at the owner's Wait. The scheduler that runs tasks in parallel
   is owed after NB-7a.

   A Set is a handle (mir KHandle) like sync.Ref's: a counted cell, shared
   from its birth, its payload starting with its drop routine. Its policy
   is FailFast: the first failure of a member closes admission (a later Go
   is Closed) and every Wait gives that failure. The other policies
   (LogFailures, Restart) differ only when members run at once or defect,
   which they cannot here; they are refused at the Set's making. A failure
   crosses by address, known by its descriptor. */

#include "ergo_rt.h"
#include "ergo_os.h"

typedef struct ErgoSet {
    ErgoDropFn drop;
    const ErgoTypeDesc *fail;
    int64_t poff;
    uint32_t closed;
    uint32_t failed;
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
    return s;
}

int64_t ergo_set_go(void *h, void *body, uint64_t tags) {
    ErgoSet *s = (ErgoSet *)h;
    if (s->closed != 0u) {
        return 1;
    }
    uint8_t *buf = task_buf(s->fail->size);
    int64_t tag = ergo_call_closure(body, NULL, buf);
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
    return 0;
}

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
    (void)h;
    return 0;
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
    uint32_t pad;
} ErgoTask;

#define TASK_BUF ((sizeof(ErgoTask) + 15u) & ~(size_t)15u)

static uint8_t *task_held(ErgoTask *k) { return (uint8_t *)k + TASK_BUF; }

void ergo_task_drop_payload(void *h) {
    ErgoTask *k = (ErgoTask *)h;
    if (k->taken == 0u) {
        ergo_desc_drop(k->tag == 0 ? k->t : k->e, task_held(k));
    }
}

void *ergo_task_go(void *body, const ErgoTypeDesc *t, const ErgoTypeDesc *e, uint64_t tags, int64_t poff) {
    uint64_t n = t->size > e->size ? t->size : e->size;
    ErgoTask *k = (ErgoTask *)ergo_rc_alloc((uint64_t)TASK_BUF + n + 16u, 0u, ERGO_RC_FLAG_SHARED);
    k->drop = ergo_task_drop_payload;
    k->t = t;
    k->e = e;
    k->taken = 0u;
    uint8_t *buf = task_buf(n);
    k->tag = ergo_call_closure(body, NULL, buf);
    if (k->tag == 0) {
        task_copy(task_held(k), buf, t->size);
    } else {
        task_fail_as(task_held(k), buf, k->tag, tags, poff, e->size);
    }
    ergo_free(buf);
    return k;
}

void ergo_task_exit(void *out, void *h, uint64_t e_off) {
    ErgoTask *k = (ErgoTask *)h;
    uint8_t *o = (uint8_t *)out;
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
    *(int64_t *)out = 0;
}
/* scope.OnExit (touched for CALL). The exit stack holds the live frames'
   actions, innermost last; a NULL entry opens a frame's segment. An action
   is a counted closure the stack holds one reference to. Each is taken off
   before it runs, so a defect inside one (which unwinds) runs the others
   once. The stack's block is freed when it empties: a program that ends
   leaves no live block. */
static void **exit_stack;
static uint64_t exit_len;
static uint64_t exit_cap;

static void exit_push(void *p) {
    if (exit_len == exit_cap) {
        uint64_t cap = exit_cap == 0u ? 8u : exit_cap * 2u;
        void **next = (void **)ergo_alloc((size_t)(cap * sizeof(void *)));
        for (uint64_t i = 0; i < exit_len; i++) {
            next[i] = exit_stack[i];
        }
        if (exit_stack != NULL) {
            ergo_free(exit_stack);
        }
        exit_stack = next;
        exit_cap = cap;
    }
    exit_stack[exit_len++] = p;
}

static void exit_settle(void) {
    if (exit_len == 0u && exit_stack != NULL) {
        ergo_free(exit_stack);
        exit_stack = NULL;
        exit_cap = 0u;
    }
}

static int exit_in_action;

static void exit_run(void *a) {
    uint8_t out[16];
    exit_in_action++;
    (void)ergo_call_closure(a, NULL, out);
    exit_in_action--;
    ergo_closure_drop(a);
}

void ergo_exit_enter(void) { exit_push(NULL); }

void ergo_on_exit(void *body) { exit_push(ergo_rc_dup(body)); }

void ergo_exit_leave(void) {
    while (exit_len > 0u) {
        void *a = exit_stack[--exit_len];
        if (a == NULL) {
            break;
        }
        exit_run(a);
    }
    exit_settle();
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
        exit_first_in_action = exit_in_action > 0;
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
    while (exit_len > 0u) {
        void *a = exit_stack[--exit_len];
        if (a != NULL) {
            exit_run(a);
        }
    }
    exit_settle();
}
