/* ergo_shared_store_test.c: a counted value stored into a block already
   marked shared is marked shared too, by a push that writes in place
   (ergo_slice_append) and by a map insert or overwrite (ergo_map_put); one
   stored into a block not shared stays unshared. A share walk stops at a
   marked cell, so a value left unmarked there is counted without the lock
   by two workers. One thread: the flag is read, no race is run. The index
   write is emitted code: its test is AStoreByIndexIntoASharedSliceSharesTheValue
   (compiler/nb2/emit), which make test-shared-store runs too. */

#include "ergo_rt.h"

#define OUT_LIT(s) ((void)ergo_write(1, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))

static ErgoStr text_of(char c) {
    uint8_t *p = ergo_rc_alloc(1u, 0u, 0u);
    p[0] = (uint8_t)c;
    ErgoStr s;
    s.ptr = p;
    s.len = 1;
    return s;
}

static bool is_shared(ErgoStr s) {
    return (ergo_rc_flags(s.ptr) & ERGO_RC_FLAG_SHARED) != 0u;
}

/* Pushes two texts into a block with room, marked shared or not, and says
   whether both carry the block's mark. */
static bool push_keeps_mark(bool shared) {
    ErgoStr first[3] = {text_of('a'), text_of('b'), text_of('c')};
    ErgoSlice s = ergo_slice_append((ErgoSlice){NULL, 0, 0}, &ergo_desc_string, first, 3);
    ErgoSlice head = ergo_slice_sub(s, &ergo_desc_string, 0, 1);
    ergo_rc_drop_elems(s.ptr, &ergo_desc_string);
    s = head;
    if (shared) {
        const ErgoTypeRef ref = {0u, ERGO_REF_ELEMS, &ergo_desc_string};
        ErgoTypeDesc d = {0};
        d.size = (uint32_t)sizeof(ErgoSlice);
        d.nrefs = 1u;
        d.refs = &ref;
        (void)ergo_desc_share(&d, &s);
    }
    const void *block = s.ptr;
    ErgoStr more[2] = {text_of('d'), text_of('e')};
    s = ergo_slice_append(s, &ergo_desc_string, more, 2);
    bool ok = s.ptr == block && is_shared(more[0]) == shared && is_shared(more[1]) == shared;
    ergo_rc_drop_elems(s.ptr, &ergo_desc_string);
    return ok;
}

/* Overwrites one value of a map, marked shared or not, and inserts one
   entry, and says whether the values and the key carry the map's mark. */
static bool put_keeps_mark(bool shared) {
    ErgoStr k = text_of('k');
    ErgoStr v = text_of('v');
    ErgoMap *m = ergo_map_put(NULL, &ergo_desc_string, &ergo_desc_string, &k, &v);
    if (shared) {
        (void)ergo_map_share(m);
    }
    const ErgoMap *block = m;
    ErgoStr same = text_of('k');
    ErgoStr over = text_of('w');
    m = ergo_map_put(m, &ergo_desc_string, &ergo_desc_string, &same, &over);
    ErgoStr key = text_of('n');
    ErgoStr val = text_of('x');
    m = ergo_map_put(m, &ergo_desc_string, &ergo_desc_string, &key, &val);
    bool ok = m == block && is_shared(over) == shared && is_shared(key) == shared && is_shared(val) == shared;
    ergo_map_drop(m);
    return ok;
}

int main(void) {
    int failures = 0;
    if (push_keeps_mark(true)) {
        OUT_LIT("stored into a shared slice: shared\n");
    } else {
        OUT_LIT("stored into a shared slice: NOT shared\n");
        failures++;
    }
    if (put_keeps_mark(true)) {
        OUT_LIT("stored into a shared map: shared\n");
    } else {
        OUT_LIT("stored into a shared map: NOT shared\n");
        failures++;
    }
    if (!push_keeps_mark(false) || !put_keeps_mark(false)) {
        OUT_LIT("stored into an unshared block: shared\n");
        failures++;
    }
    if (ergo_alloc_stats().live_blocks != 0u) {
        OUT_LIT("a block is left live\n");
        failures++;
    }
    return failures == 0 ? 0 : 1;
}
