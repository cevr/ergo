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

   The pair (int, T) is written at out: the status at byte 0, T at t_off
   (T's zero bytes when no value comes out).

   INTERIM LIMIT (not a difference from Go on purpose): one task runs, so
   nothing can wake a Push on a full queue or a Pop on an open, empty one;
   each is a defect where the Go route parks, MIR's text. It goes away with
   the task runtime. */

#include "ergo_rt.h"
#include "ergo_os.h"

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
    return q;
}

static int64_t q_in(void *h, const void *v, int offer) {
    ErgoQueue *q = (ErgoQueue *)h;
    ergo_lock(&q->lock);
    if (q->ended != 0u) {
        ergo_unlock(&q->lock);
        return 1;
    }
    if (q->len >= q->cap) {
        if (offer) {
            ergo_unlock(&q->lock);
            return 2;
        }
        Q_DEFECT(q, "fatal error: all goroutines are asleep - deadlock! (nb2 interp: Push on a full queue would park; interim limit until tasks)\n");
    }
    q_put(q, v);
    ergo_unlock(&q->lock);
    return 0;
}

int64_t ergo_queue_push(void *h, const void *v) { return q_in(h, v, 0); }

int64_t ergo_queue_offer(void *h, const void *v) { return q_in(h, v, 1); }

static void q_out(void *out, void *h, uint64_t t_off, int poll) {
    ErgoQueue *q = (ErgoQueue *)h;
    uint8_t *o = (uint8_t *)out;
    ergo_lock(&q->lock);
    if (q->len > 0) {
        q_take(q, o + t_off);
        *(int64_t *)o = 0;
    } else if (q->ended != 0u || poll) {
        q_zero(o + t_off, q->desc->size);
        *(int64_t *)o = 1;
    } else {
        Q_DEFECT(q, "fatal error: all goroutines are asleep - deadlock! (nb2 interp: Pop on an open, empty queue would park; interim limit until tasks)\n");
    }
    ergo_unlock(&q->lock);
}

void ergo_queue_pop(void *out, void *h, uint64_t t_off) { q_out(out, h, t_off, 0); }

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
        q_put(q, v);
        q_zero(o + t_off, q->desc->size);
        *(int64_t *)o = 0;
    }
    ergo_unlock(&q->lock);
}

void ergo_queue_end(void *h) {
    ErgoQueue *q = (ErgoQueue *)h;
    ergo_lock(&q->lock);
    q->ended = 1u;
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
    q->ended = 1u;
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
