/* ergo_atomic.c: std/atomic's Int64 and Bool, cells that tasks share
   (runtime/v1/atomic.go). A handle (mir KHandle) like sync.Ref's: a counted
   cell, shared from its birth, whose payload starts with its drop routine
   (ergo_handle_drop). The cell holds one scalar and nothing else, so its
   drop routine has no work; the operations are C11's sequentially
   consistent atomics, the memory order Go's sync/atomic gives them.

     ergo_atomic_new_int64(v) handle     ergo_atomic_new_bool(v) handle
     ergo_atomic_int64_load(h) int64     ergo_atomic_bool_load(h) bool
     ergo_atomic_int64_store(h, v)       ergo_atomic_bool_store(h, v)
     ergo_atomic_int64_add(h, d) int64
     ergo_atomic_int64_swap(h, v) int64  ergo_atomic_bool_swap(h, v) bool
     ergo_atomic_int64_compare_and_swap(h, old, v) bool
     ergo_atomic_bool_compare_and_swap(h, old, v) bool */

#include "ergo_rt.h"

enum { ATOMIC_TAG = 0x41544fu };

typedef struct ErgoAtomic64 {
    ErgoDropFn drop;
    _Atomic int64_t value;
} ErgoAtomic64;

typedef struct ErgoAtomicBool {
    ErgoDropFn drop;
    _Atomic bool value;
} ErgoAtomicBool;

/* The cell holds no counted value: dropping the handle frees the cell and
   nothing else. */
static void atomic_drop_payload(void *p) { (void)p; }

void *ergo_atomic_new_int64(int64_t v) {
    ErgoAtomic64 *c = (ErgoAtomic64 *)ergo_rc_alloc(sizeof(ErgoAtomic64), ATOMIC_TAG, ERGO_RC_FLAG_SHARED);
    c->drop = atomic_drop_payload;
    atomic_init(&c->value, v);
    return c;
}

int64_t ergo_atomic_int64_load(void *h) {
    return atomic_load_explicit(&((ErgoAtomic64 *)h)->value, memory_order_seq_cst);
}

void ergo_atomic_int64_store(void *h, int64_t v) {
    atomic_store_explicit(&((ErgoAtomic64 *)h)->value, v, memory_order_seq_cst);
}

int64_t ergo_atomic_int64_add(void *h, int64_t d) {
    return atomic_fetch_add_explicit(&((ErgoAtomic64 *)h)->value, d, memory_order_seq_cst) + d;
}

int64_t ergo_atomic_int64_swap(void *h, int64_t v) {
    return atomic_exchange_explicit(&((ErgoAtomic64 *)h)->value, v, memory_order_seq_cst);
}

bool ergo_atomic_int64_compare_and_swap(void *h, int64_t old, int64_t v) {
    return atomic_compare_exchange_strong_explicit(&((ErgoAtomic64 *)h)->value, &old, v, memory_order_seq_cst, memory_order_seq_cst);
}

void *ergo_atomic_new_bool(bool v) {
    ErgoAtomicBool *c = (ErgoAtomicBool *)ergo_rc_alloc(sizeof(ErgoAtomicBool), ATOMIC_TAG, ERGO_RC_FLAG_SHARED);
    c->drop = atomic_drop_payload;
    atomic_init(&c->value, v);
    return c;
}

bool ergo_atomic_bool_load(void *h) {
    return atomic_load_explicit(&((ErgoAtomicBool *)h)->value, memory_order_seq_cst);
}

void ergo_atomic_bool_store(void *h, bool v) {
    atomic_store_explicit(&((ErgoAtomicBool *)h)->value, v, memory_order_seq_cst);
}

bool ergo_atomic_bool_swap(void *h, bool v) {
    return atomic_exchange_explicit(&((ErgoAtomicBool *)h)->value, v, memory_order_seq_cst);
}

bool ergo_atomic_bool_compare_and_swap(void *h, bool old, bool v) {
    return atomic_compare_exchange_strong_explicit(&((ErgoAtomicBool *)h)->value, &old, v, memory_order_seq_cst, memory_order_seq_cst);
}
