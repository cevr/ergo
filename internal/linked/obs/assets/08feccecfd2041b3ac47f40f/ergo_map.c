/* ergo_map.c: maps (ergo_rt.h). A map is a cell holding an ErgoMap: its
   entries in insertion order (dense arrays of hashes, live flags, keys
   and values, by the descriptors' sizes) and an open-addressing index of
   entry numbers over them (CPython's compact dict). A deleted entry stays
   in the arrays, dead, until the map grows and the live ones are packed. */

#include "ergo_rc_check.h"

#if defined(__APPLE__)
#include <stdlib.h>
#else
int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
#endif

struct ErgoMap {
    const ErgoTypeDesc *key;
    const ErgoTypeDesc *val;
    int64_t len;
    int64_t used;
    int64_t cap;
    uint64_t mask;
    void *mem;
    uint64_t *hashes;
    int32_t *index;
    uint8_t *live;
    uint8_t *keys;
    uint8_t *vals;
};

/* The seed of every key's hash: 0 until ergo_map_make draws it, then the
   same for the rest of the process. A map's keys are hashed only after a
   map was made, so a hash loads it without a check. */
static _Atomic uint64_t map_seed;
static _Atomic uint32_t map_seed_reads;
static ErgoMapSeedSource map_seed_source;

static __attribute__((noreturn, cold)) void map_oom(void) {
    static const char msg[] = "fatal error: runtime: out of memory\n";
    (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1u));
    ergo_sys_exit(2);
}

static __attribute__((noreturn, cold)) void map_no_random(void) {
    static const char msg[] = "fatal error: runtime: cannot read the system's random source\n";
    (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1u));
    ergo_sys_exit(2);
}

/* The system's random bytes. On Linux the call is ergo_sys_getrandom's
   (ergo_sys_fs.c), made here so that a program with a map and no host
   extern still links none of that unit. */
static int64_t map_random(void *buf, size_t n) {
#if defined(__APPLE__)
    arc4random_buf(buf, n);
    return (int64_t)n;
#else
#if defined(__x86_64__)
    enum { NR_GETRANDOM = 318 };
#else
    enum { NR_GETRANDOM = 278 };
#endif
    enum { NEG_EINTR = -4 };
    int64_t r;
    do {
        r = ergo_sys_call6(NR_GETRANDOM, (int64_t)(uintptr_t)buf, (int64_t)n, 0, 0, 0, 0);
    } while (r == NEG_EINTR);
    return r;
#endif
}

/* Two threads that make the first map together may both draw: the first to
   store its seed gives both theirs. 0 means not drawn, so it is drawn
   again. */
static __attribute__((noinline, cold)) void map_seed_draw(void) {
    uint64_t seed = 0u;
    do {
        atomic_fetch_add_explicit(&map_seed_reads, 1u, memory_order_relaxed);
        int64_t r = map_seed_source != NULL ? map_seed_source(&seed, sizeof seed) : map_random(&seed, sizeof seed);
        if (r != (int64_t)sizeof seed) {
            map_no_random();
        }
    } while (seed == 0u);
    uint64_t none = 0u;
    (void)atomic_compare_exchange_strong_explicit(&map_seed, &none, seed, memory_order_relaxed, memory_order_relaxed);
}

void ergo_map_seed_from(ErgoMapSeedSource source) {
    map_seed_source = source;
    atomic_store_explicit(&map_seed, 0u, memory_order_relaxed);
    atomic_store_explicit(&map_seed_reads, 0u, memory_order_relaxed);
}

uint64_t ergo_map_seed_read(uint32_t *reads) {
    if (reads != NULL) {
        *reads = atomic_load_explicit(&map_seed_reads, memory_order_relaxed);
    }
    return atomic_load_explicit(&map_seed, memory_order_relaxed);
}

static uint64_t map_hash(const ErgoTypeDesc *d, const void *key) {
    return ergo_desc_hash(d, key, atomic_load_explicit(&map_seed, memory_order_relaxed));
}

static uint64_t map_round(uint64_t n, uint64_t a) {
    return (n + a - 1u) / a * a;
}

/* Gives m arrays for cap entries and an index of at least twice as many
   slots, all empty. */
static void map_arrays(ErgoMap *m, int64_t cap) {
    uint64_t slots = 8u;
    while (slots < 2u * (uint64_t)cap) {
        slots <<= 1;
    }
    uint64_t c = (uint64_t)cap;
    uint64_t off_index = map_round(8u * c, 16u);
    uint64_t off_live = map_round(off_index + 4u * slots, 16u);
    uint64_t off_keys = map_round(off_live + c, 16u);
    uint64_t off_vals = map_round(off_keys + c * m->key->size, 16u);
    uint64_t total = off_vals + c * m->val->size;
    uint8_t *mem = ergo_alloc((size_t)(total == 0u ? 1u : total));
    if (mem == NULL) {
        map_oom();
    }
    m->mem = mem;
    m->hashes = (uint64_t *)(void *)mem;
    m->index = (int32_t *)(void *)(mem + off_index);
    m->live = mem + off_live;
    m->keys = mem + off_keys;
    m->vals = mem + off_vals;
    m->cap = cap;
    m->used = 0;
    m->mask = slots - 1u;
    __builtin_memset(m->index, 0xff, (size_t)(4u * slots));
}

static void *map_key(const ErgoMap *m, int64_t i) {
    return m->keys + (uint64_t)i * m->key->size;
}

static void *map_val(const ErgoMap *m, int64_t i) {
    return m->vals + (uint64_t)i * m->val->size;
}

static void map_index_add(ErgoMap *m, uint64_t h, int64_t i) {
    uint64_t s = h & m->mask;
    while (m->index[s] >= 0) {
        s = (s + 1u) & m->mask;
    }
    m->index[s] = (int32_t)i;
}

/* Appends an entry (its key and value moved in from k and v). */
static void map_append(ErgoMap *m, uint64_t h, const void *k, const void *v) {
    int64_t i = m->used++;
    m->hashes[i] = h;
    m->live[i] = 1u;
    __builtin_memcpy(map_key(m, i), k, m->key->size);
    __builtin_memcpy(map_val(m, i), v, m->val->size);
    map_index_add(m, h, i);
    m->len++;
}

/* The entry of key (hash h), or -1. */
static int64_t map_lookup(const ErgoMap *m, const void *key, uint64_t h) {
    if (m->cap == 0) {
        return -1;
    }
    uint64_t s = h & m->mask;
    for (;;) {
        int32_t i = m->index[s];
        if (i < 0) {
            return -1;
        }
        if (m->live[i] && m->hashes[i] == h && ergo_desc_equal(m->key, map_key(m, i), key)) {
            return i;
        }
        s = (s + 1u) & m->mask;
    }
}

/* Moves m's live entries, in order, into fresh arrays of cap entries
   (dup'ing them when dup says the old arrays stay another map's), and
   frees the old arrays when they were m's own. */
static void map_rebuild(ErgoMap *m, int64_t cap, bool dup) {
    ErgoMap old = *m;
    map_arrays(m, cap);
    m->len = 0;
    for (int64_t i = 0; i < old.used; i++) {
        if (!old.live[i]) {
            continue;
        }
        void *k = map_key(&old, i);
        void *v = map_val(&old, i);
        map_append(m, old.hashes[i], k, v);
        if (dup) {
            ergo_desc_dup(m->key, map_key(m, m->used - 1));
            ergo_desc_dup(m->val, map_val(m, m->used - 1));
        }
    }
    if (!dup && old.mem != NULL) {
        ergo_free(old.mem);
    }
}

static int64_t map_need(int64_t len) {
    return len < 4 ? 8 : 2 * len;
}

static void map_payload_drop(void *p) {
    ErgoMap *m = (ErgoMap *)p;
    for (int64_t i = 0; i < m->used; i++) {
        if (m->live[i]) {
            ergo_desc_drop(m->key, map_key(m, i));
            ergo_desc_drop(m->val, map_val(m, i));
        }
    }
    if (m->mem != NULL) {
        ergo_free(m->mem);
    }
}

ErgoMap *ergo_map_make(const ErgoTypeDesc *key, const ErgoTypeDesc *val, int64_t hint) {
    if (__builtin_expect(atomic_load_explicit(&map_seed, memory_order_relaxed) == 0u, 0)) {
        map_seed_draw();
    }
    ErgoMap *m = ergo_rc_alloc(sizeof(ErgoMap), 0u, 0u);
    if (m == NULL) {
        map_oom();
    }
    m->key = key;
    m->val = val;
    m->len = 0;
    if (hint > 0) {
        map_arrays(m, hint);
    } else {
        m->used = 0;
        m->cap = 0;
        m->mask = 0;
        m->mem = NULL;
    }
    return m;
}

/* m when it is unique, else a copy holding its own references (and m's
   reference dropped). */
static ErgoMap *map_unique(ErgoMap *m) {
    if (ergo_rc_is_unique(m)) {
        return m;
    }
    ErgoMap *c = ergo_map_make(m->key, m->val, 0);
    if (m->len > 0) {
        *c = *m;
        map_rebuild(c, map_need(m->len), true);
    }
    ergo_map_drop(m);
    return c;
}

int64_t ergo_map_len(const ErgoMap *m) {
    return m == NULL ? 0 : m->len;
}

void *ergo_map_find(const ErgoMap *m, const void *key) {
    if (m == NULL || m->len == 0) {
        return NULL;
    }
    int64_t i = map_lookup(m, key, map_hash(m->key, key));
    return i < 0 ? NULL : map_val(m, i);
}

/* Marks entry i's key and value shared when m is: a share walk stops at a
   map already marked, so what is stored into one is marked at the store. */
static void map_share_stored(ErgoMap *m, int64_t i) {
    if ((ergo_rc_flags(m) & ERGO_RC_FLAG_SHARED) != 0u) {
        (void)ergo_desc_share(m->key, map_key(m, i));
        (void)ergo_desc_share(m->val, map_val(m, i));
    }
}

ErgoMap *ergo_map_put(ErgoMap *m, const ErgoTypeDesc *key_desc, const ErgoTypeDesc *val_desc, const void *key, const void *val) {
    m = m == NULL ? ergo_map_make(key_desc, val_desc, 0) : map_unique(m);
    uint64_t h = map_hash(m->key, key);
    int64_t i = map_lookup(m, key, h);
    if (i >= 0) {
        ergo_desc_drop(m->key, (void *)(uintptr_t)key);
        ergo_desc_drop(m->val, map_val(m, i));
        __builtin_memcpy(map_val(m, i), val, m->val->size);
        map_share_stored(m, i);
        return m;
    }
    if (m->used == m->cap) {
        if (m->len >= (int64_t)(INT32_MAX / 4)) {
            map_oom();
        }
        map_rebuild(m, map_need(m->len + 1), false);
    }
    map_append(m, h, key, val);
    map_share_stored(m, m->used - 1);
    return m;
}

ErgoMap *ergo_map_delete(ErgoMap *m, const void *key) {
    if (m == NULL || m->len == 0) {
        return m;
    }
    uint64_t h = map_hash(m->key, key);
    if (map_lookup(m, key, h) < 0) {
        return m;
    }
    m = map_unique(m);
    int64_t i = map_lookup(m, key, h);
    ergo_desc_drop(m->key, map_key(m, i));
    ergo_desc_drop(m->val, map_val(m, i));
    m->live[i] = 0u;
    m->len--;
    return m;
}

int64_t ergo_map_next(const ErgoMap *m, int64_t i) {
    if (m == NULL) {
        return -1;
    }
    for (; i < m->used; i++) {
        if (i >= 0 && m->live[i]) {
            return i;
        }
    }
    return -1;
}

void *ergo_map_key_at(const ErgoMap *m, int64_t i) {
    if (m == NULL || i < 0 || i >= m->used || !m->live[i]) {
        return NULL;
    }
    return map_key(m, i);
}

void *ergo_map_val_at(const ErgoMap *m, int64_t i) {
    if (m == NULL || i < 0 || i >= m->used || !m->live[i]) {
        return NULL;
    }
    return map_val(m, i);
}

void ergo_map_drop(ErgoMap *m) {
    ergo_rc_drop(m, map_payload_drop);
}

uint32_t ergo_map_share(ErgoMap *m) {
    if (!ergo_rc_share(m)) {
        return 0u;
    }
    for (int64_t i = 0; i < m->used; i++) {
        if (m->live[i]) {
            (void)ergo_desc_share(m->key, map_key(m, i));
            (void)ergo_desc_share(m->val, map_val(m, i));
        }
    }
    return 1u;
}
