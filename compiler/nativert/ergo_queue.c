/* ergo_queue.c: std/queue's Queue[T] and OpenQueue[T], a bounded first-in
   first-out queue that tasks share (runtime/v1 queue.go). A queue is a
   handle (mir KHandle) like sync.Ref's (ergo_ref.c): a counted cell,
   shared from its birth, whose payload starts with its drop routine.

   T crosses by address and is known by its descriptor. A value going in
   (Push, Offer, Slide's v) is borrowed: the cell dups and shares what it
   keeps. A value coming out (Pop, Poll, Slide's evicted one, Drain's) is
   moved out of the cell to the caller. A failure is a status word the
   compiled code branches on (mir announce, NB2-EXTERN):

     ergo_queue_push(h, v)            0 in, 1 Closed
     ergo_queue_offer(h, v)           0 in, 1 Closed, 2 Full
     ergo_queue_pop(out, h, t_off)    0 a value, 1 Closed
     ergo_queue_poll(out, h, t_off)   0 a value, 1 none
     ergo_queue_slide(out, h, v, t_off)  0 none evicted, 1 evicted, 2 Closed
     ergo_queue_pop_or(out, h, t_off, fired, ctx)
                                      0 a value, 1 Closed, 2 fired
                                      (timeout's deadline pop), 3 stopped

   The pair (int, T) is written at out: the status at byte 0, T at t_off
   (T's zero bytes when no value comes out).

   On a fiber a Push on a full queue and a Pop on an open, empty one park
   until the other side or End wakes them (runtime/v1 queue.go, rule for
   rule): a waiting Push (a sender) and a waiting Pop (a taker) are records
   on their own fibers' stacks, listed oldest first. A Pop that takes from
   the ring moves the oldest sender's value in; one that finds the ring
   empty takes the oldest sender's value itself (capacity 0, a rendezvous;
   front, popSender). A Push that finds a taker hands it its value
   (handTaker). End fails every waiter Closed. Off a fiber (a program with
   no task) nothing can wake the caller, so a wait is the run's deadlock:
   Go's report, exit status 2. The scheduler's routines are named weakly,
   as ergo_os.c names its read's: a program with queues and no task links
   no scheduler. */

#include "ergo_rt.h"
#include "ergo_os.h"

typedef struct ErgoFiber ErgoFiber;
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);
__attribute__((weak)) void ergo_park(void);
__attribute__((weak)) void ergo_wake(ErgoFiber *f);
__attribute__((weak)) bool ergo_fiber_stopping(void);
__attribute__((weak)) void ergo_unwind_stop(void);

/* A Push or Pop its fiber's stop ended (Q_STOPPED), its waiter off the
   list and the lock released: no value moved, and the fiber unwinds here
   as Go's raises rt.Interrupted. It returns only with no boundary open. */
__attribute__((noinline, cold)) static void q_stopped(void) {
    if (ergo_unwind_stop != NULL) {
        ergo_unwind_stop();
    }
}

/* A waiting Push or Pop, on its fiber's stack. val is the Push's value
   (borrowed: the caller's until it is taken) or the Pop's slot (o +
   t_off). state: Q_WAITING, Q_TAKEN (the value moved), Q_CLOSED (End),
   Q_STOPPED (the waiter was stopped and unlinked before either), Q_FIRED
   (a watched Pop's other waker fired and it unlinked itself). */
enum { Q_WAITING = 0, Q_TAKEN = 1, Q_CLOSED = 2, Q_STOPPED = 3, Q_FIRED = 4 };

typedef struct QWaiter {
    ErgoFiber *fiber;
    uint8_t *val;
    struct QWaiter *next;
    uint32_t state;
} QWaiter;

typedef struct ErgoQueue {
    ErgoDropFn drop;
    ErgoLock lock;
    const ErgoTypeDesc *desc;
    int64_t cap;
    uint32_t ended;
    uint8_t *buf;
    int64_t slots;
    int64_t head;
    int64_t len;
    QWaiter *senders;
    QWaiter *senders_tail;
    QWaiter *takers;
    QWaiter *takers_tail;
} ErgoQueue;

static void q_copy(uint8_t *to, const uint8_t *from, uint64_t n) {
    for (uint64_t i = 0; i < n; i++) {
        to[i] = from[i];
    }
}

static void q_zero(uint8_t *to, uint64_t n) {
    for (uint64_t i = 0; i < n; i++) {
        to[i] = 0u;
    }
}

_Noreturn static void q_defect(ErgoQueue *q, const char *text, int64_t n) {
    if (q != NULL) {
        ergo_unlock(&q->lock);
    }
    ergo_exit_defect((const uint8_t *)text, n);
}

#define Q_DEFECT(q, lit) q_defect((q), (lit), (int64_t)(sizeof(lit) - 1u))

static uint8_t *q_at(ErgoQueue *q, int64_t i) {
    return q->buf + (uint64_t)((q->head + i) % q->slots) * q->desc->size;
}

/* Room for one more value (len < cap): grows the ring, doubling, up to cap. */
static void q_room(ErgoQueue *q) {
    if (q->len < q->slots) {
        return;
    }
    int64_t want = q->slots < 4 ? 4 : 2 * q->slots;
    if (want > q->cap) {
        want = q->cap;
    }
    uint64_t size = q->desc->size;
    uint8_t *nb = (uint8_t *)ergo_alloc((size_t)((uint64_t)want * (size == 0u ? 1u : size)));
    for (int64_t i = 0; i < q->len; i++) {
        q_copy(nb + (uint64_t)i * size, q_at(q, i), size);
    }
    if (q->buf != NULL) {
        ergo_free(q->buf);
    }
    q->buf = nb;
    q->slots = want;
    q->head = 0;
}

static void q_put(ErgoQueue *q, const void *v) {
    q_room(q);
    uint8_t *at = q_at(q, q->len);
    q_copy(at, (const uint8_t *)v, q->desc->size);
    ergo_desc_dup(q->desc, at);
    (void)ergo_desc_share(q->desc, at);
    q->len++;
}

/* Moves the first value to to and removes it. */
static void q_take(ErgoQueue *q, uint8_t *to) {
    q_copy(to, q_at(q, 0), q->desc->size);
    q->head = (q->head + 1) % q->slots;
    q->len--;
}

void ergo_queue_drop_payload(void *h) {
    ErgoQueue *q = (ErgoQueue *)h;
    for (int64_t i = 0; i < q->len; i++) {
        ergo_desc_drop(q->desc, q_at(q, i));
    }
    if (q->buf != NULL) {
        ergo_free(q->buf);
    }
    ergo_lock_destroy(&q->lock);
}

void *ergo_queue_new(const ErgoTypeDesc *desc, int64_t cap) {
    if (cap < 0) {
        Q_DEFECT(NULL, "panic: queue: negative capacity\n");
    }
    ErgoQueue *q = (ErgoQueue *)ergo_rc_alloc((uint64_t)sizeof(ErgoQueue), 0u, ERGO_RC_FLAG_SHARED);
    q->drop = ergo_queue_drop_payload;
    ergo_lock_init(&q->lock);
    q->desc = desc;
    q->cap = cap;
    q->ended = 0u;
    q->buf = NULL;
    q->slots = 0;
    q->head = 0;
    q->len = 0;
    q->senders = NULL;
    q->senders_tail = NULL;
    q->takers = NULL;
    q->takers_tail = NULL;
    return q;
}

static const char q_deadlock[] = "fatal error: all goroutines are asleep - deadlock!\n";

/* The running fiber, NULL off a scheduler (or with none linked). */
static ErgoFiber *q_fiber(void) {
    return ergo_fiber_self != NULL ? ergo_fiber_self() : NULL;
}

static void q_enlist(QWaiter **head, QWaiter **tail, QWaiter *w) {
    w->next = NULL;
    if (*tail != NULL) {
        (*tail)->next = w;
    } else {
        *head = w;
    }
    *tail = w;
}

static QWaiter *q_delist(QWaiter **head, QWaiter **tail) {
    QWaiter *w = *head;
    *head = w->next;
    if (*head == NULL) {
        *tail = NULL;
    }
    return w;
}

/* Removes w from list (head, tail) while q->lock is held: a waiter
   stopped while parked leaves its stack node out of the list before its
   frame returns, so no later Push, Pop or End touches that stack. */
static void q_unlink(QWaiter **head, QWaiter **tail, QWaiter *w) {
    QWaiter *prev = NULL;
    QWaiter **pp = head;
    while (*pp != NULL) {
        if (*pp == w) {
            *pp = w->next;
            if (*tail == w) {
                *tail = prev;
            }
            return;
        }
        prev = *pp;
        pp = &(*pp)->next;
    }
}

/* Ends w's wait with state; the lock is held. */
static void q_release(QWaiter *w, uint32_t state) {
    w->state = state;
    ergo_wake(w->fiber);
}

/* Parks the running fiber f as w on list (head, tail) until another side
   ends its wait; the lock is held on entry and on return. A wake may be
   an older one (park keeps one permit), so the state is read again. Out
   of line: w leaves the list (its waker takes it out) before this
   returns, which a caller that inlined it could not show the compiler. */
__attribute__((noinline)) static uint32_t q_wait(ErgoQueue *q, QWaiter **head, QWaiter **tail, QWaiter *w) {
    q_enlist(head, tail, w);
    while (w->state == Q_WAITING) {
        if (ergo_fiber_stopping != NULL && ergo_fiber_stopping()) {
            q_unlink(head, tail, w);
            w->state = Q_STOPPED;
            break;
        }
        ergo_unlock(&q->lock);
        ergo_park();
        ergo_lock(&q->lock);
    }
    return w->state;
}

/* Hands v to the oldest waiting Pop and wakes it (handTaker); unlocks.
   Push's status: 0. */
__attribute__((noinline)) static int64_t q_hand(ErgoQueue *q, const void *v) {
    QWaiter *t = q_delist(&q->takers, &q->takers_tail);
    q_copy(t->val, (const uint8_t *)v, q->desc->size);
    ergo_desc_dup(q->desc, t->val);
    (void)ergo_desc_share(q->desc, t->val);
    q_release(t, Q_TAKEN);
    ergo_unlock(&q->lock);
    return 0;
}

/* v enters: to the oldest waiting Pop when one waits (the ring is then
   empty), else into the ring, which has room. Inlined: a path that does
   not wait pays one test of the takers. */
__attribute__((always_inline)) static inline void q_enter(ErgoQueue *q, const void *v) {
    if (q->takers != NULL) {
        (void)q_hand(q, v);
        ergo_lock(&q->lock);
        return;
    }
    q_put(q, v);
}

/* A Push that must wait: until a Pop takes its value (0) or End (1). The
   lock is held and is released. Kept out of line: a Push that does not
   wait saves no register for it. */
__attribute__((noinline, cold)) static int64_t q_push_wait(ErgoQueue *q, const void *v) {
    ErgoFiber *f = q_fiber();
    if (f == NULL) {
        Q_DEFECT(q, q_deadlock);
    }
    QWaiter me = { f, (uint8_t *)v, NULL, Q_WAITING };
    uint32_t st = q_wait(q, &q->senders, &q->senders_tail, &me);
    ergo_unlock(&q->lock);
    if (st == Q_STOPPED) {
        q_stopped();
    }
    return st == Q_TAKEN ? 0 : 1;
}

/* The room a Pop made goes to the oldest waiting Push (front); unlocks. */
__attribute__((noinline)) static void q_admit(ErgoQueue *q) {
    QWaiter *s = q_delist(&q->senders, &q->senders_tail);
    q_put(q, s->val);
    q_release(s, Q_TAKEN);
    ergo_unlock(&q->lock);
}

/* An empty ring with a waiting Push: capacity 0, a rendezvous; the
   oldest Push's value is the Pop's, its pair written at o; unlocks. */
__attribute__((noinline)) static void q_from_sender(ErgoQueue *q, uint8_t *o, uint64_t t_off) {
    QWaiter *s = q_delist(&q->senders, &q->senders_tail);
    uint8_t *to = o + t_off;
    q_copy(to, s->val, q->desc->size);
    ergo_desc_dup(q->desc, to);
    (void)ergo_desc_share(q->desc, to);
    q_release(s, Q_TAKEN);
    *(int64_t *)o = 0;
    ergo_unlock(&q->lock);
}

/* A Pop on an open, empty queue: waits until a Push hands it a value or
   End closes the queue; writes the pair at o. The lock is held and is
   released. */
__attribute__((noinline, cold)) static void q_pop_wait(ErgoQueue *q, uint8_t *o, uint64_t t_off) {
    ErgoFiber *f = q_fiber();
    if (f == NULL) {
        Q_DEFECT(q, q_deadlock);
    }
    QWaiter me = { f, o + t_off, NULL, Q_WAITING };
    if (q_wait(q, &q->takers, &q->takers_tail, &me) == Q_TAKEN) {
        *(int64_t *)o = 0;
    } else {
        q_zero(o + t_off, q->desc->size);
        *(int64_t *)o = 1;
    }
    ergo_unlock(&q->lock);
    if (me.state == Q_STOPPED) {
        q_stopped();
    }
}

static int64_t q_in(void *h, const void *v, int offer) {
    ErgoQueue *q = (ErgoQueue *)h;
    ergo_lock(&q->lock);
    if (q->ended != 0u) {
        ergo_unlock(&q->lock);
        return 1;
    }
    if (q->senders == NULL) {
        if (q->takers != NULL) {
            if (!offer || q->len < q->cap) {
                return q_hand(q, v);
            }
        } else if (q->len < q->cap) {
            q_put(q, v);
            ergo_unlock(&q->lock);
            return 0;
        }
    }
    if (offer) {
        ergo_unlock(&q->lock);
        return 2;
    }
    return q_push_wait(q, v);
}

int64_t ergo_queue_push(void *h, const void *v) { return q_in(h, v, 0); }

int64_t ergo_queue_offer(void *h, const void *v) { return q_in(h, v, 1); }

/* The paths that move a waiter's value or wait are out of line and end
   with the unlock, so the ones that do not save no register for them. */
static void q_out(void *out, void *h, uint64_t t_off, int poll) {
    ErgoQueue *q = (ErgoQueue *)h;
    uint8_t *o = (uint8_t *)out;
    ergo_lock(&q->lock);
    if (q->len > 0) {
        q_take(q, o + t_off);
        *(int64_t *)o = 0;
        if (q->senders != NULL) {
            /* The room goes to the oldest waiting Push. */
            q_admit(q);
            return;
        }
    } else if (q->senders != NULL) {
        q_from_sender(q, o, t_off);
        return;
    } else if (q->ended != 0u || poll) {
        q_zero(o + t_off, q->desc->size);
        *(int64_t *)o = 1;
    } else {
        q_pop_wait(q, o, t_off);
        return;
    }
    ergo_unlock(&q->lock);
}

void ergo_queue_pop(void *out, void *h, uint64_t t_off) { q_out(out, h, t_off, 0); }

/* A watched Pop on an open, empty queue (ergo_queue_pop_or): a taker that
   a Push (q_hand) or End (q_close) releases as q_pop_wait's is, or that
   fired(ctx) ends: a deadline's fire, read with the lock held at each
   wake (fired may take its own lock inside this one; no Push or End
   takes it). The decision is made under the lock, so the taker is
   released once: a Push that handed it a value wins over a fire read
   after it, and a fire or a stop unlinks the taker before it leaves, so
   no later Push hands a value to a stack frame that is gone (Go's
   popBefore: a value, then Closed, then the fire, then the stop;
   testdata/tla/DeadlinePop.tla). Writes the pair at o and unlocks. */
__attribute__((noinline, cold)) static void q_pop_wait_or(ErgoQueue *q, uint8_t *o, uint64_t t_off, int64_t (*fired)(void *ctx), void *ctx) {
    ErgoFiber *f = q_fiber();
    if (f == NULL) {
        Q_DEFECT(q, q_deadlock);
    }
    QWaiter me = { f, o + t_off, NULL, Q_WAITING };
    q_enlist(&q->takers, &q->takers_tail, &me);
    while (me.state == Q_WAITING) {
        if (fired(ctx) != 0) {
            q_unlink(&q->takers, &q->takers_tail, &me);
            me.state = Q_FIRED;
            break;
        }
        if (ergo_fiber_stopping != NULL && ergo_fiber_stopping()) {
            q_unlink(&q->takers, &q->takers_tail, &me);
            me.state = Q_STOPPED;
            break;
        }
        ergo_unlock(&q->lock);
        ergo_park();
        ergo_lock(&q->lock);
    }
    if (me.state == Q_TAKEN) {
        *(int64_t *)o = 0;
    } else {
        q_zero(o + t_off, q->desc->size);
        *(int64_t *)o = me.state == Q_FIRED ? 2 : me.state == Q_STOPPED ? 3 : 1;
    }
    ergo_unlock(&q->lock);
}

/* Pop with a second waker (timeout's ergo_deadline_pop): what is there
   first, as Pop takes it, else the watched wait above; a stopped taker
   takes nothing (3, T's zero bytes) and returns, so its caller gives back
   its own waiter before it unwinds. */
void ergo_queue_pop_or(void *out, void *h, uint64_t t_off, int64_t (*fired)(void *ctx), void *ctx) {
    ErgoQueue *q = (ErgoQueue *)h;
    uint8_t *o = (uint8_t *)out;
    ergo_lock(&q->lock);
    if (q->len > 0) {
        q_take(q, o + t_off);
        *(int64_t *)o = 0;
        if (q->senders != NULL) {
            q_admit(q);
            return;
        }
    } else if (q->senders != NULL) {
        q_from_sender(q, o, t_off);
        return;
    } else if (q->ended != 0u) {
        q_zero(o + t_off, q->desc->size);
        *(int64_t *)o = 1;
    } else {
        q_pop_wait_or(q, o, t_off, fired, ctx);
        return;
    }
    ergo_unlock(&q->lock);
}

void ergo_queue_poll(void *out, void *h, uint64_t t_off) { q_out(out, h, t_off, 1); }

void ergo_queue_slide(void *out, void *h, const void *v, uint64_t t_off) {
    ErgoQueue *q = (ErgoQueue *)h;
    uint8_t *o = (uint8_t *)out;
    ergo_lock(&q->lock);
    if (q->ended != 0u) {
        q_zero(o + t_off, q->desc->size);
        *(int64_t *)o = 2;
    } else if (q->cap == 0) {
        Q_DEFECT(q, "panic: queue: Slide on a queue of capacity 0\n");
    } else if (q->len >= q->cap) {
        q_take(q, o + t_off);
        q_put(q, v);
        *(int64_t *)o = 1;
    } else {
        q_enter(q, v);
        q_zero(o + t_off, q->desc->size);
        *(int64_t *)o = 0;
    }
    ergo_unlock(&q->lock);
}

/* Closes admission and fails every waiter Closed: a waiting Push's value
   never entered (its caller keeps it); a Pop waits only on an empty ring.
   The lock is held. */
static void q_close(ErgoQueue *q) {
    q->ended = 1u;
    while (q->senders != NULL) {
        q_release(q_delist(&q->senders, &q->senders_tail), Q_CLOSED);
    }
    while (q->takers != NULL) {
        q_release(q_delist(&q->takers, &q->takers_tail), Q_CLOSED);
    }
}

void ergo_queue_end(void *h) {
    ErgoQueue *q = (ErgoQueue *)h;
    ergo_lock(&q->lock);
    q_close(q);
    ergo_unlock(&q->lock);
}

int64_t ergo_queue_cap(void *h) { return ((ErgoQueue *)h)->cap; }

int64_t ergo_queue_len(void *h) {
    ErgoQueue *q = (ErgoQueue *)h;
    ergo_lock(&q->lock);
    int64_t n = q->len;
    ergo_unlock(&q->lock);
    return n;
}

/* Ended(h): 1 when End closed admission. timeout's PopBefore and
   PopWithin read it to order Closed before a fired deadline, as Go's
   popBefore checks the close before the fire. It never waits. */
int64_t ergo_qended(void *h) {
    ErgoQueue *q = (ErgoQueue *)h;
    ergo_lock(&q->lock);
    int64_t ended = q->ended != 0u ? 1 : 0;
    ergo_unlock(&q->lock);
    return ended;
}

/* Ends the queue and moves its values, first to last, into a new slice. */
void ergo_queue_drain(ErgoSlice *out, void *h) {
    ErgoQueue *q = (ErgoQueue *)h;
    ergo_lock(&q->lock);
    q_close(q);
    ErgoSlice s;
    s.ptr = NULL;
    s.len = 0;
    s.cap = 0;
    if (q->len > 0) {
        int64_t first = q->slots - q->head;
        if (first > q->len) {
            first = q->len;
        }
        s = ergo_slice_append(s, q->desc, q_at(q, 0), first);
        if (q->len > first) {
            s = ergo_slice_append(s, q->desc, q->buf, q->len - first);
        }
    }
    q->head = 0;
    q->len = 0;
    ergo_unlock(&q->lock);
    *out = s;
}

/* std/config's Redacted[T]: a Ref cell nothing writes after it is made. */
void *ergo_redacted_new(const ErgoTypeDesc *desc, const void *v) { return ergo_ref_new(desc, v); }

void ergo_redacted_reveal(void *out, void *h) { ergo_ref_get(out, h); }
