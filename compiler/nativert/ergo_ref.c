/* ergo_ref.c: sync.Ref[T], one value of T that tasks share (std/sync,
   runtime/v1/sync.go). A Ref is a handle (mir KHandle): the address of a
   counted cell (ergo_rc_alloc) whose every copy is the same cell, so the
   cell carries ERGO_RC_FLAG_SHARED. Its payload is a lock, the poisoned
   bit, T's descriptor and then T's bytes at REF_VAL.

   T crosses by address: the runtime knows T only by its descriptor, so a
   value going in (init, Set's v) is read at a pointer and borrowed (the
   cell dups what it keeps), and a value coming out (Get's) is written at
   a pointer and owned by the caller (dup'd). Update and Modify call an
   Ergo closure with the lock held, through ergo_call_closure1: f takes
   the held value over (the cell gives it up) and the cell keeps what f
   returns. What the cell holds is marked shared (ergo_desc_share): any
   task may Get it.

   A defect in f poisons the cell: the bit is set before f runs and
   cleared after it returns, and every operation of a poisoned cell
   raises a defect, Go's text. Today a defect ends the run, so no later
   operation runs; the bit is what a defect-catching edge will read. */

#include "ergo_rt.h"
#include "ergo_os.h"
#if defined(__APPLE__)
extern void dbg_puts(const char *s);
extern void dbg_hex(uint64_t v);
#endif

/* Every handle cell's payload starts with the routine that drops what the
   cell holds, so one call drops any handle (ergo_handle_drop). */
typedef struct ErgoRef {
    ErgoDropFn drop;
    ErgoLock lock;
    uint32_t poisoned;
    const ErgoTypeDesc *desc;
} ErgoRef;

/* The byte of the payload T's value starts at: past the fields, 16-aligned. */
#define REF_VAL ((sizeof(ErgoRef) + 15u) & ~(size_t)15u)

static uint8_t *ref_val(ErgoRef *r) { return (uint8_t *)r + REF_VAL; }

static void ref_copy(uint8_t *to, const uint8_t *from, uint64_t n) {
    for (uint64_t i = 0; i < n; i++) {
        to[i] = from[i];
    }
}

static const char ref_poisoned_text[] = "panic: sync: Ref poisoned by a defect in Update\n";

_Noreturn static void ref_poisoned(ErgoRef *r) {
    ergo_unlock(&r->lock);
    ergo_exit_defect((const uint8_t *)ref_poisoned_text, (int64_t)(sizeof(ref_poisoned_text) - 1u));
}

static ErgoRef *ref_enter(void *ref) {
    ErgoRef *r = (ErgoRef *)ref;
    ergo_lock(&r->lock);
    if (r->poisoned != 0u) {
        ref_poisoned(r);
    }
    return r;
}

void *ergo_ref_new(const ErgoTypeDesc *desc, const void *init) {
#if defined(__APPLE__)
    { static int dn = 0; if (dn < 6) { dn++; dbg_puts("[dbg ref_new] ret="); dbg_hex((uint64_t)(uintptr_t)__builtin_return_address(0)); dbg_puts(" desc="); dbg_hex((uint64_t)(uintptr_t)desc); dbg_puts("\n"); } }
#endif
    ErgoRef *r = (ErgoRef *)ergo_rc_alloc((uint64_t)REF_VAL + desc->size, 0u, ERGO_RC_FLAG_SHARED);
    r->drop = ergo_ref_drop_payload;
    ergo_lock_init(&r->lock);
    r->poisoned = 0u;
    r->desc = desc;
    ref_copy(ref_val(r), (const uint8_t *)init, desc->size);
    ergo_desc_dup(desc, ref_val(r));
    (void)ergo_desc_share(desc, ref_val(r));
    return r;
}

void ergo_ref_get(void *out, void *ref) {
#if defined(__APPLE__)
    { static int dg = 0; if (dg < 10) { dg++; dbg_puts("[dbg ref_get] ref="); dbg_hex((uint64_t)(uintptr_t)ref); dbg_puts("\n"); } }
#endif
    ErgoRef *r = ref_enter(ref);
    ref_copy((uint8_t *)out, ref_val(r), r->desc->size);
    ergo_desc_dup(r->desc, out);
    ergo_unlock(&r->lock);
}

void ergo_ref_set(void *ref, const void *v) {
#if defined(__APPLE__)
    dbg_puts("[dbg ref_set] ref="); dbg_hex((uint64_t)(uintptr_t)ref); dbg_puts("\n");
#endif
    ErgoRef *r = ref_enter(ref);
    ergo_desc_drop(r->desc, ref_val(r));
    ref_copy(ref_val(r), (const uint8_t *)v, r->desc->size);
    ergo_desc_dup(r->desc, ref_val(r));
    (void)ergo_desc_share(r->desc, ref_val(r));
    ergo_unlock(&r->lock);
}

void ergo_ref_update(void *ref, void *clo) {
    ErgoRef *r = ref_enter(ref);
    r->poisoned = 1u;
    ergo_call_closure1(clo, ref_val(r), ref_val(r));
    (void)ergo_desc_share(r->desc, ref_val(r));
    r->poisoned = 0u;
    ergo_unlock(&r->lock);
}

void ergo_ref_modify(void *out, void *ref, void *clo, uint64_t r_size, uint64_t t_off, uint64_t pair_size) {
    ErgoRef *r = ref_enter(ref);
    uint8_t *pair = (uint8_t *)ergo_alloc((size_t)pair_size);
    r->poisoned = 1u;
    ergo_call_closure1(clo, ref_val(r), pair);
    ref_copy(ref_val(r), pair + t_off, r->desc->size);
    (void)ergo_desc_share(r->desc, ref_val(r));
    r->poisoned = 0u;
    ergo_unlock(&r->lock);
    ref_copy((uint8_t *)out, pair, r_size);
    ergo_free(pair);
}

void ergo_ref_drop_payload(void *ref) {
    ErgoRef *r = (ErgoRef *)ref;
    ergo_desc_drop(r->desc, ref_val(r));
    ergo_lock_destroy(&r->lock);
}

/* A closure is a cell (compiler/nb2/emit/call.ergo, its layout constants
   cloThunk, cloBoxed, cloDesc, cloCaps): word 0 its thunk, word 1
   (cloBoxed) its boxed entry, made for a closure of at most one own
   parameter: it takes the closure, the address of the argument (unused
   with none) and the address the value or failure is written at, and
   returns the failure tag (0 the value, i+1 failure i of the closure's
   failure set). */
typedef int64_t (*ErgoBoxedFn)(void *clo, const void *arg, void *out);

int64_t ergo_call_closure(void *clo, const void *arg, void *out) {
    ErgoBoxedFn f = ((ErgoBoxedFn *)clo)[1];
#if defined(__APPLE__)
    dbg_puts("[dbg call_closure] clo="); dbg_hex((uint64_t)(uintptr_t)clo); dbg_puts(" code="); dbg_hex((uint64_t)(uintptr_t)f); dbg_puts("\n");
#endif
    int64_t tag = f(clo, arg, out);
#if defined(__APPLE__)
    dbg_puts("[dbg call_closure done]\n");
#endif
    return tag;
}

void ergo_call_closure1(void *clo, const void *arg, void *out) { (void)ergo_call_closure(clo, arg, out); }