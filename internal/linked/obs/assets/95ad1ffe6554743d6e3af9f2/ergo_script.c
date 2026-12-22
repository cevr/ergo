/* ergo_script.c: std/testing's Script[S] operations (testing.Op[A, F]
   and testing.Unanswered), the native runtime of runtime/v1/script.go
   (docs/spec/stdlib.md, Testing 7 to 12).

   An Op is a handle (mir KHandle): a counted cell, shared from its birth,
   whose payload starts with its drop routine (ergo_handle_drop). It keeps
   the calls recorded so far, a read cursor, an answer closure, a hold
   flag, the held calls (oldest first) and the early releases no held call
   took yet (oldest first). A is known by its ErgoTypeDesc (stored by
   new_op and passed for every value kept or copied); F is a closure cell,
   duplicated and shared when stored and dropped with ergo_closure_drop.

   A held Call and a WaitCall park the running fiber (sched.h parks and
   wakes, named weakly as ergo_queue.c names them so a program with no
   task links no scheduler) until a Release answers a held call or a new
   call is recorded. Off a fiber nothing can wake the waiter, so the wait
   is the run's deadlock report, Go's text and exit status 2.

   A call of Call returns the pair (bool, F) in registers: the two words
   of the MIR tuple (bool at byte 0, F at byte 8). Its A argument crosses
   by address, as a generic value does in the other handle cells, since A
   is any Ergo type. ScriptUnanswered is "ScriptUnanswered" in
   runtime/v1/script.go: the clauses of every live op touched by a Hold or
   an early Release, in first-touch order, joined by "; ", and "" when
   there are none. */

#include "ergo_rt.h"
#include "ergo_os.h"

typedef struct ErgoFiber ErgoFiber;
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);
__attribute__((weak)) void ergo_park(void);
__attribute__((weak)) void ergo_wake(ErgoFiber *f);
__attribute__((weak)) bool ergo_fiber_stopping(void);
__attribute__((weak)) void ergo_unwind_stop(void);

typedef struct ScriptHeldCall ScriptHeldCall;
typedef struct ScriptWaiter ScriptWaiter;

/* A held call: its arguments (past the header, 16-aligned) and, once a
   Release answered it, its answer closure. done is set under op->lock.
   left is set there when a stop ended its caller: the call stays held, as
   Go's does, and the Release that takes it answers no one and frees it. */
struct ScriptHeldCall {
    ScriptHeldCall *prev;
    ScriptHeldCall *next;
    void *answer;
    uint32_t done;
    uint32_t left;
};

/* A parked fiber (a held Call or WaitCall), on its fiber's stack. */
struct ScriptWaiter {
    ScriptWaiter *prev;
    ScriptWaiter *next;
    ErgoFiber *fiber;
    uint32_t linked;
    uint32_t _pad;
};

typedef struct ErgoScriptOp {
    ErgoDropFn drop;
    ErgoLock lock;
    const ErgoTypeDesc *desc; /* A */
    ErgoStr script;
    ErgoStr name;
    uint8_t *calls; /* calls_len values of A */
    int64_t calls_len;
    int64_t calls_cap;
    int64_t read;
    void *answer; /* F, owned, when has_answer */
    uint32_t has_answer;
    uint32_t hold;
    ScriptHeldCall *held_head;
    ScriptHeldCall *held_tail;
    int64_t held_count;
    void **early; /* early_head..early_len closures, owned */
    int64_t early_head;
    int64_t early_len;
    int64_t early_cap;
    ScriptWaiter *waiters_head;
    ScriptWaiter *waiters_tail;
    struct ErgoScriptOp *ledger_prev;
    struct ErgoScriptOp *ledger_next;
    uint32_t ledger_listed;
    uint32_t _pad;
} ErgoScriptOp;

/* The pair Call returns, laid out as the MIR tuple (bool, F). */
typedef struct ErgoScriptCall {
    bool has;
    void *f;
} ErgoScriptCall;

_Static_assert(sizeof(ErgoScriptCall) == 16u, "ErgoScriptCall must be 16 bytes");
_Static_assert(offsetof(ErgoScriptCall, has) == 0u, "ErgoScriptCall.has offset");
_Static_assert(offsetof(ErgoScriptCall, f) == 8u, "ErgoScriptCall.f offset");

#define SCRIPT_HELD_ARGS ((sizeof(ScriptHeldCall) + 15u) & ~(size_t)15u)

/* Every live op touched by a Hold or an early Release, in first-touch
   order (runtime/v1/script.go's scriptHeld ledger). */
static ErgoLock script_ledger_lock = ERGO_LOCK_INIT;
static ErgoScriptOp *script_ledger_head;
static ErgoScriptOp *script_ledger_tail;

static void script_copy(uint8_t *to, const uint8_t *from, uint64_t n) {
    for (uint64_t i = 0; i < n; i++) {
        to[i] = from[i];
    }
}

static uint8_t *script_held_args(ScriptHeldCall *h) {
    return (uint8_t *)h + SCRIPT_HELD_ARGS;
}

static ErgoStr script_str_dup(ErgoStr s) {
    ErgoStr r;
    r.ptr = (const uint8_t *)ergo_rc_dup((void *)(uintptr_t)s.ptr);
    r.len = s.len;
    return r;
}

static void script_str_drop(ErgoStr s) {
    if (s.ptr != NULL) {
        ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL);
    }
}

static void *script_closure_dup(void *f) {
    if (f == NULL) {
        return NULL;
    }
    void *d = ergo_rc_dup(f);
    (void)ergo_closure_share(d);
    return d;
}

static void script_closure_drop(void *f) {
    if (f != NULL) {
        ergo_closure_drop(f);
    }
}

/* Stores a copy of a borrowed A at dst: bytes, then a counted reference
   shared for the other tasks that may read the cell. */
static void script_value_store(const ErgoTypeDesc *desc, uint8_t *dst, const void *src) {
    if (desc->size == 0u) {
        return;
    }
    script_copy(dst, (const uint8_t *)src, desc->size);
    ergo_desc_dup(desc, dst);
    (void)ergo_desc_share(desc, dst);
}

/* Drops the A stored at v (when its descriptor has counted words). */
static void script_value_drop(const ErgoTypeDesc *desc, uint8_t *v) {
    if (desc->size != 0u) {
        ergo_desc_drop(desc, v);
    }
}

/* The running fiber, NULL off a scheduler (or with none linked). */
static ErgoFiber *script_fiber(void) {
    return ergo_fiber_self != NULL ? ergo_fiber_self() : NULL;
}

static bool script_stopping(void) {
    return ergo_fiber_stopping != NULL && ergo_fiber_stopping();
}

/* A wait its fiber's stop ended, its waiter off the list and the lock
   released: the fiber unwinds here as Go's raises rt.Interrupted. It
   returns only with no boundary open. */
__attribute__((noinline, cold)) static void script_stopped(void) {
    if (ergo_unwind_stop != NULL) {
        ergo_unwind_stop();
    }
}

static const char script_deadlock_text[] = "fatal error: all goroutines are asleep - deadlock!\n";

_Noreturn static void script_deadlock(ErgoScriptOp *op) {
    if (op != NULL) {
        ergo_unlock(&op->lock);
    }
    ergo_exit_defect((const uint8_t *)script_deadlock_text, (int64_t)(sizeof(script_deadlock_text) - 1u));
}

static void script_waiter_put(ErgoScriptOp *op, ScriptWaiter *w) {
    w->prev = op->waiters_tail;
    w->next = NULL;
    w->linked = 1u;
    if (op->waiters_tail != NULL) {
        op->waiters_tail->next = w;
    } else {
        op->waiters_head = w;
    }
    op->waiters_tail = w;
}

static void script_waiter_take(ErgoScriptOp *op, ScriptWaiter *w) {
    if (w->linked == 0u) {
        return;
    }
    if (w->prev != NULL) {
        w->prev->next = w->next;
    } else {
        op->waiters_head = w->next;
    }
    if (w->next != NULL) {
        w->next->prev = w->prev;
    } else {
        op->waiters_tail = w->prev;
    }
    w->prev = NULL;
    w->next = NULL;
    w->linked = 0u;
}

/* Wakes every parked fiber: a Release or a call changed state and each
   waiter checks its own condition again. The lock is held. */
static void script_signal(ErgoScriptOp *op) {
    ScriptWaiter *w = op->waiters_head;
    op->waiters_head = NULL;
    op->waiters_tail = NULL;
    while (w != NULL) {
        ScriptWaiter *next = w->next;
        w->prev = NULL;
        w->next = NULL;
        w->linked = 0u;
        ergo_wake(w->fiber);
        w = next;
    }
}

static void script_ledger_add(ErgoScriptOp *op) {
    ergo_lock(&script_ledger_lock);
    if (op->ledger_listed == 0u) {
        op->ledger_listed = 1u;
        op->ledger_prev = script_ledger_tail;
        op->ledger_next = NULL;
        if (script_ledger_tail != NULL) {
            script_ledger_tail->ledger_next = op;
        } else {
            script_ledger_head = op;
        }
        script_ledger_tail = op;
    }
    ergo_unlock(&script_ledger_lock);
}

static void script_ledger_remove(ErgoScriptOp *op) {
    ergo_lock(&script_ledger_lock);
    if (op->ledger_listed != 0u) {
        if (op->ledger_prev != NULL) {
            op->ledger_prev->ledger_next = op->ledger_next;
        } else {
            script_ledger_head = op->ledger_next;
        }
        if (op->ledger_next != NULL) {
            op->ledger_next->ledger_prev = op->ledger_prev;
        } else {
            script_ledger_tail = op->ledger_prev;
        }
        op->ledger_prev = NULL;
        op->ledger_next = NULL;
        op->ledger_listed = 0u;
    }
    ergo_unlock(&script_ledger_lock);
}

static void script_drop_payload(void *h) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    script_ledger_remove(op);
    if (op->calls != NULL) {
        for (int64_t i = 0; i < op->calls_len; i++) {
            script_value_drop(op->desc, op->calls + (uint64_t)i * op->desc->size);
        }
        ergo_free(op->calls);
    }
    if (op->has_answer != 0u) {
        script_closure_drop(op->answer);
    }
    ScriptHeldCall *e = op->held_head;
    while (e != NULL) {
        ScriptHeldCall *next = e->next;
        script_value_drop(op->desc, script_held_args(e));
        if (e->answer != NULL) {
            script_closure_drop(e->answer);
        }
        ergo_free(e);
        e = next;
    }
    if (op->early != NULL) {
        for (int64_t i = op->early_head; i < op->early_len; i++) {
            script_closure_drop(op->early[i]);
        }
        ergo_free(op->early);
    }
    script_str_drop(op->script);
    script_str_drop(op->name);
    ergo_lock_destroy(&op->lock);
}

void *ergo_script_new_op(const ErgoTypeDesc *desc, ErgoStr script, ErgoStr op) {
    ErgoScriptOp *s = (ErgoScriptOp *)ergo_rc_alloc((uint64_t)sizeof(ErgoScriptOp), 0u, ERGO_RC_FLAG_SHARED);
    s->drop = script_drop_payload;
    ergo_lock_init(&s->lock);
    s->desc = desc;
    s->script = script_str_dup(script);
    s->name = script_str_dup(op);
    s->calls = NULL;
    s->calls_len = 0;
    s->calls_cap = 0;
    s->read = 0;
    s->answer = NULL;
    s->has_answer = 0u;
    s->hold = 0u;
    s->held_head = NULL;
    s->held_tail = NULL;
    s->held_count = 0;
    s->early = NULL;
    s->early_head = 0;
    s->early_len = 0;
    s->early_cap = 0;
    s->waiters_head = NULL;
    s->waiters_tail = NULL;
    s->ledger_prev = NULL;
    s->ledger_next = NULL;
    s->ledger_listed = 0u;
    return s;
}

void ergo_script_answer(void *h, void *f) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    ergo_lock(&op->lock);
    void *old = NULL;
    if (op->has_answer != 0u) {
        old = op->answer;
    }
    op->answer = script_closure_dup(f);
    op->has_answer = 1u;
    op->hold = 0u;
    ergo_unlock(&op->lock);
    script_closure_drop(old);
}

void ergo_script_hold(void *h) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    ergo_lock(&op->lock);
    op->hold = 1u;
    ergo_unlock(&op->lock);
    script_ledger_add(op);
}

/* Grows (or compacts) the early releases array for one more entry; the
   lock is held. */
static void script_early_room(ErgoScriptOp *op) {
    int64_t active = op->early_len - op->early_head;
    if (op->early_head > 0 && op->early_len < op->early_cap) {
        return;
    }
    if (active < op->early_cap) {
        for (int64_t i = 0; i < active; i++) {
            op->early[i] = op->early[op->early_head + i];
        }
        op->early_head = 0;
        op->early_len = active;
        return;
    }
    int64_t ncap = op->early_cap == 0 ? 4 : op->early_cap * 2;
    void **ne = (void **)ergo_alloc((size_t)((uint64_t)ncap * sizeof(void *)));
    for (int64_t i = 0; i < active; i++) {
        ne[i] = op->early[op->early_head + i];
    }
    if (op->early != NULL) {
        ergo_free(op->early);
    }
    op->early = ne;
    op->early_head = 0;
    op->early_len = active;
    op->early_cap = ncap;
}

void ergo_script_release(void *h, void *f) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    ergo_lock(&op->lock);
    ScriptHeldCall *e = op->held_head;
    if (e == NULL) {
        script_early_room(op);
        op->early[op->early_len++] = script_closure_dup(f);
        ergo_unlock(&op->lock);
        script_ledger_add(op);
        return;
    }
    if (e->prev != NULL) {
        e->prev->next = e->next;
    } else {
        op->held_head = e->next;
    }
    if (e->next != NULL) {
        e->next->prev = e->prev;
    } else {
        op->held_tail = e->prev;
    }
    e->prev = NULL;
    e->next = NULL;
    op->held_count--;
    if (e->left != 0u) {
        ergo_unlock(&op->lock);
        script_value_drop(op->desc, script_held_args(e));
        ergo_free(e);
        return;
    }
    e->answer = script_closure_dup(f);
    e->done = 1u;
    script_signal(op);
    ergo_unlock(&op->lock);
}

static void script_push_call(ErgoScriptOp *op, const void *a) {
    uint64_t size = op->desc->size;
    if (op->calls_len == op->calls_cap) {
        int64_t ncap = op->calls_cap == 0 ? 4 : op->calls_cap * 2;
        uint8_t *nb = NULL;
        if (size > 0u) {
            nb = (uint8_t *)ergo_alloc((size_t)((uint64_t)ncap * size));
            if (op->calls_len > 0) {
                script_copy(nb, op->calls, (uint64_t)op->calls_len * size);
            }
        }
        if (op->calls != NULL) {
            ergo_free(op->calls);
        }
        op->calls = nb;
        op->calls_cap = ncap;
    }
    if (size > 0u) {
        script_value_store(op->desc, op->calls + (uint64_t)op->calls_len * size, a);
    }
    op->calls_len++;
}

/* A fresh slice block of n A values, each copied from src[i] (with the
   counted references duplicated and shared), or the empty slice. */
static ErgoSlice script_slice_new(const ErgoTypeDesc *desc, int64_t n) {
    ErgoSlice s;
    s.ptr = NULL;
    s.len = 0;
    s.cap = 0;
    if (n <= 0) {
        return s;
    }
    uint64_t size = desc->size;
    uint64_t bytes = (uint64_t)n * size;
    uint8_t *p = (uint8_t *)ergo_rc_alloc(bytes == 0u ? 1u : bytes, 0u, 0u);
    s.ptr = p;
    s.len = n;
    s.cap = n;
    return s;
}

ErgoScriptCall ergo_script_call(void *h, const void *a) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    ErgoScriptCall out;
    out.has = false;
    out.f = NULL;
    ergo_lock(&op->lock);
    script_push_call(op, a);
    if (op->hold == 0u) {
        if (op->has_answer != 0u) {
            out.has = true;
            out.f = script_closure_dup(op->answer);
        }
        script_signal(op);
        ergo_unlock(&op->lock);
        return out;
    }
    if (op->early_head < op->early_len) {
        void *f = op->early[op->early_head];
        op->early[op->early_head] = NULL;
        op->early_head++;
        if (op->early_head == op->early_len) {
            op->early_head = 0;
            op->early_len = 0;
        }
        out.has = true;
        out.f = f;
        script_signal(op);
        ergo_unlock(&op->lock);
        return out;
    }
    ErgoFiber *fiber = script_fiber();
    if (fiber == NULL) {
        script_deadlock(op);
    }
    ScriptHeldCall *e = (ScriptHeldCall *)ergo_alloc(SCRIPT_HELD_ARGS + (op->desc->size == 0u ? 1u : (size_t)op->desc->size));
    e->prev = op->held_tail;
    e->next = NULL;
    e->answer = NULL;
    e->done = 0u;
    e->left = 0u;
    if (op->held_tail != NULL) {
        op->held_tail->next = e;
    } else {
        op->held_head = e;
    }
    op->held_tail = e;
    op->held_count++;
    script_value_store(op->desc, script_held_args(e), a);
    script_signal(op);
    ScriptWaiter w;
    w.prev = NULL;
    w.next = NULL;
    w.fiber = fiber;
    w.linked = 0u;
    while (e->done == 0u) {
        if (script_stopping()) {
            e->left = 1u;
            ergo_unlock(&op->lock);
            script_stopped();
            return out;
        }
        script_waiter_put(op, &w);
        ergo_unlock(&op->lock);
        ergo_park();
        ergo_lock(&op->lock);
        script_waiter_take(op, &w);
    }
    out.has = true;
    out.f = e->answer;
    e->answer = NULL;
    ergo_unlock(&op->lock);
    script_value_drop(op->desc, script_held_args(e));
    ergo_free(e);
    return out;
}

ErgoSlice ergo_script_calls(void *h) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    ergo_lock(&op->lock);
    int64_t n = op->calls_len;
    ErgoSlice s = script_slice_new(op->desc, n);
    uint64_t size = op->desc->size;
    for (int64_t i = 0; i < n; i++) {
        if (size > 0u) {
            uint8_t *slot = (uint8_t *)s.ptr + (uint64_t)i * size;
            script_value_store(op->desc, slot, op->calls + (uint64_t)i * size);
        }
    }
    op->read = op->calls_len;
    ergo_unlock(&op->lock);
    return s;
}

ErgoSlice ergo_script_unread(void *h) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    ergo_lock(&op->lock);
    int64_t from = op->read;
    if (from > op->calls_len) {
        from = op->calls_len;
    }
    int64_t n = op->calls_len - from;
    ErgoSlice s = script_slice_new(op->desc, n);
    uint64_t size = op->desc->size;
    for (int64_t i = 0; i < n; i++) {
        if (size > 0u) {
            uint8_t *slot = (uint8_t *)s.ptr + (uint64_t)i * size;
            script_value_store(op->desc, slot, op->calls + (uint64_t)(from + i) * size);
        }
    }
    ergo_unlock(&op->lock);
    return s;
}

ErgoSlice ergo_script_held(void *h) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    ergo_lock(&op->lock);
    int64_t n = op->held_count;
    ErgoSlice s = script_slice_new(op->desc, n);
    uint64_t size = op->desc->size;
    int64_t i = 0;
    for (ScriptHeldCall *e = op->held_head; e != NULL && i < n; e = e->next, i++) {
        if (size > 0u) {
            uint8_t *slot = (uint8_t *)s.ptr + (uint64_t)i * size;
            script_value_store(op->desc, slot, script_held_args(e));
        }
    }
    ergo_unlock(&op->lock);
    return s;
}

void ergo_script_wait_call(void *h) {
    ErgoScriptOp *op = (ErgoScriptOp *)h;
    ergo_lock(&op->lock);
    if (op->calls_len > op->read) {
        ergo_unlock(&op->lock);
        return;
    }
    ErgoFiber *fiber = script_fiber();
    if (fiber == NULL) {
        script_deadlock(op);
    }
    ScriptWaiter w;
    w.prev = NULL;
    w.next = NULL;
    w.fiber = fiber;
    w.linked = 0u;
    while (op->calls_len <= op->read) {
        if (script_stopping()) {
            ergo_unlock(&op->lock);
            script_stopped();
            return;
        }
        script_waiter_put(op, &w);
        ergo_unlock(&op->lock);
        ergo_park();
        ergo_lock(&op->lock);
        script_waiter_take(op, &w);
    }
    ergo_unlock(&op->lock);
}

/* ---- ScriptUnanswered: a growable byte buffer, then its own counted
   block (NULL for the empty text), as Go's strings.Join gives. ---- */

typedef struct ScriptBuf {
    uint8_t *p;
    int64_t len;
    int64_t cap;
} ScriptBuf;

static void script_buf_put(ScriptBuf *b, const uint8_t *s, int64_t n) {
    if (n <= 0) {
        return;
    }
    if (b->len + n > b->cap) {
        int64_t ncap = b->cap == 0 ? 32 : b->cap * 2;
        while (ncap < b->len + n) {
            ncap = ncap * 2;
        }
        uint8_t *np = (uint8_t *)ergo_alloc((size_t)ncap);
        if (b->len > 0) {
            script_copy(np, b->p, (uint64_t)b->len);
        }
        if (b->p != NULL) {
            ergo_free(b->p);
        }
        b->p = np;
        b->cap = ncap;
    }
    script_copy(b->p + b->len, s, (uint64_t)n);
    b->len += n;
}

static void script_buf_cstr(ScriptBuf *b, const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    script_buf_put(b, (const uint8_t *)s, n);
}

static void script_buf_int(ScriptBuf *b, int64_t v) {
    uint8_t tmp[24];
    int k = 0;
    uint64_t u = v < 0 ? (uint64_t)0 - (uint64_t)v : (uint64_t)v;
    do {
        tmp[k++] = (uint8_t)('0' + (u % 10u));
        u /= 10u;
    } while (u != 0u);
    uint8_t out[25];
    int n = 0;
    if (v < 0) {
        out[n++] = '-';
    }
    while (k > 0) {
        out[n++] = tmp[--k];
    }
    script_buf_put(b, out, n);
}

static void script_buf_sep(ScriptBuf *b) {
    if (b->len > 0) {
        script_buf_cstr(b, "; ");
    }
}

static void script_buf_name(ScriptBuf *b, ErgoStr script, ErgoStr name) {
    script_buf_put(b, script.ptr, script.len);
    script_buf_cstr(b, ": ");
    script_buf_put(b, name.ptr, name.len);
}

ErgoStr ergo_script_unanswered(void) {
    ScriptBuf b;
    b.p = NULL;
    b.len = 0;
    b.cap = 0;
    ergo_lock(&script_ledger_lock);
    for (ErgoScriptOp *op = script_ledger_head; op != NULL; op = op->ledger_next) {
        ergo_lock(&op->lock);
        int64_t held_n = op->held_count;
        int64_t early_n = op->early_len - op->early_head;
        ErgoStr script = op->script;
        ErgoStr name = op->name;
        if (held_n == 1) {
            script_buf_sep(&b);
            script_buf_name(&b, script, name);
            script_buf_cstr(&b, " has a held call that no Release answered");
        } else if (held_n > 1) {
            script_buf_sep(&b);
            script_buf_name(&b, script, name);
            script_buf_cstr(&b, " has ");
            script_buf_int(&b, held_n);
            script_buf_cstr(&b, " held calls that no Release answered");
        }
        if (early_n == 1) {
            script_buf_sep(&b);
            script_buf_name(&b, script, name);
            script_buf_cstr(&b, " was released with no held call");
        } else if (early_n > 1) {
            script_buf_sep(&b);
            script_buf_name(&b, script, name);
            script_buf_cstr(&b, " was released ");
            script_buf_int(&b, early_n);
            script_buf_cstr(&b, " times with no held call");
        }
        ergo_unlock(&op->lock);
    }
    ergo_unlock(&script_ledger_lock);
    ErgoStr out;
    if (b.len == 0) {
        if (b.p != NULL) {
            ergo_free(b.p);
        }
        out.ptr = NULL;
        out.len = 0;
        return out;
    }
    uint8_t *p = (uint8_t *)ergo_rc_alloc((uint64_t)b.len, 0u, 0u);
    script_copy(p, b.p, (uint64_t)b.len);
    out.ptr = p;
    out.len = b.len;
    ergo_free(b.p);
    return out;
}
