/* ergo_map_test.c: the laws of type descriptors, maps and slices of any
   element type (ergo_desc.c, ergo_map.c). Each law runs seeded
   operations against a reference written the slow, obvious way (an
   association list in insertion order, a plain array), with counted
   strings as keys, values and elements, and copies kept across changes
   (copy on write); at the end no block is left live. A failure prints the
   law, the case and the line; the seed is fixed, so a rerun replays it.
   Run hosted, under ASan and UBSan with the count checker, and
   freestanding (make test-map). */

#include "ergo_rt.h"

static int g_failures = 0;
static uint64_t g_state = 0x9E3779B97F4A7C15ull;

#define OUT_LIT(s) ((void)ergo_write(2, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))

static void out_u64(uint64_t v) {
    uint8_t buf[20];
    int i = 20;
    do {
        buf[--i] = (uint8_t)('0' + (v % 10u));
        v /= 10u;
    } while (v != 0u);
    (void)ergo_write(2, buf + i, (int64_t)(20 - i));
}

#define LAW(name, k, cond)                                  \
    do {                                                    \
        if (!(cond)) {                                      \
            OUT_LIT("FAIL law " name " case ");             \
            out_u64((uint64_t)(k));                         \
            OUT_LIT(" line ");                              \
            out_u64((uint64_t)__LINE__);                    \
            OUT_LIT("\n");                                 \
            g_failures++;                                   \
            return;                                         \
        }                                                   \
    } while (0)

static uint64_t next_rand(void) {
    uint64_t z = (g_state += 0x9E3779B97F4A7C15ull);
    z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9ull;
    z = (z ^ (z >> 27)) * 0x94D049BB133111EBull;
    return z ^ (z >> 31);
}

/* A counted string of the decimal digits of v, and a prefix. */
static ErgoStr str_of(uint64_t v, char prefix) {
    uint8_t buf[24];
    int n = 0;
    buf[n++] = (uint8_t)prefix;
    do {
        buf[n++] = (uint8_t)('0' + (v % 10u));
        v /= 10u;
    } while (v != 0u);
    uint8_t *p = ergo_rc_alloc((uint64_t)n, 0u, 0u);
    __builtin_memcpy(p, buf, (size_t)n);
    ErgoStr s;
    s.ptr = p;
    s.len = n;
    return s;
}

static bool str_eq(ErgoStr a, ErgoStr b) {
    return a.len == b.len && __builtin_memcmp(a.ptr, b.ptr, (size_t)a.len) == 0;
}

/* The reference map: keys and values (as numbers) in insertion order. */
enum { MODEL_MAX = 64 };

typedef struct Model {
    int n;
    uint64_t keys[MODEL_MAX];
    uint64_t vals[MODEL_MAX];
} Model;

static int model_find(const Model *m, uint64_t k) {
    for (int i = 0; i < m->n; i++) {
        if (m->keys[i] == k) {
            return i;
        }
    }
    return -1;
}

static void model_put(Model *m, uint64_t k, uint64_t v) {
    int i = model_find(m, k);
    if (i >= 0) {
        m->vals[i] = v;
        return;
    }
    m->keys[m->n] = k;
    m->vals[m->n] = v;
    m->n++;
}

static void model_delete(Model *m, uint64_t k) {
    int i = model_find(m, k);
    if (i < 0) {
        return;
    }
    for (int j = i; j + 1 < m->n; j++) {
        m->keys[j] = m->keys[j + 1];
        m->vals[j] = m->vals[j + 1];
    }
    m->n--;
}

/* map agrees with model: its length, every lookup, and its iteration in
   insertion order. */
static bool agrees_str(const ErgoMap *map, const Model *m) {
    if (ergo_map_len(map) != m->n) {
        return false;
    }
    int k = 0;
    for (int64_t i = ergo_map_next(map, 0); i >= 0; i = ergo_map_next(map, i + 1)) {
        ErgoStr key = *(ErgoStr *)ergo_map_key_at(map, i);
        ErgoStr val = *(ErgoStr *)ergo_map_val_at(map, i);
        ErgoStr wk = str_of(m->keys[k], 'k');
        ErgoStr wv = str_of(m->vals[k], 'v');
        bool ok = str_eq(key, wk) && str_eq(val, wv);
        ErgoStr *found = ergo_map_find(map, &wk);
        ok = ok && found != NULL && str_eq(*found, wv);
        ergo_rc_drop((void *)(uintptr_t)wk.ptr, NULL);
        ergo_rc_drop((void *)(uintptr_t)wv.ptr, NULL);
        if (!ok) {
            return false;
        }
        k++;
    }
    return k == m->n;
}

/* MapAgreesWithTheModel: puts (new and existing keys), deletes (present
   and absent) and re-puts of deleted keys on a map of counted strings
   give the reference's lengths, lookups and insertion order; a copy taken
   before each change (a second reference) still shows the map as it was
   (copy on write), and dropping both leaves nothing live. */
static void law_map_model(void) {
    for (int c = 0; c < 200; c++) {
        Model m = {0};
        ErgoMap *map = (c % 3 == 0) ? ergo_map_make(&ergo_desc_string, &ergo_desc_string, (int64_t)(c % 7)) : NULL;
        int ops = (int)(next_rand() % 60u);
        for (int o = 0; o < ops; o++) {
            uint64_t r = next_rand();
            uint64_t k = r % 13u;
            ErgoMap *snap = NULL;
            Model before = m;
            if (map != NULL && (r >> 8) % 4u == 0u) {
                snap = ergo_rc_dup(map);
            }
            if ((r >> 4) % 3u == 0u) {
                ErgoStr key = str_of(k, 'k');
                map = ergo_map_delete(map, &key);
                ergo_rc_drop((void *)(uintptr_t)key.ptr, NULL);
                model_delete(&m, k);
            } else if (m.n < MODEL_MAX) {
                uint64_t v = r >> 20;
                ErgoStr key = str_of(k, 'k');
                ErgoStr val = str_of(v, 'v');
                map = ergo_map_put(map, &ergo_desc_string, &ergo_desc_string, &key, &val);
                model_put(&m, k, v);
            }
            LAW("MapAgreesWithTheModel", c, agrees_str(map, &m));
            if (snap != NULL) {
                LAW("MapAgreesWithTheModel (copy on write)", c, agrees_str(snap, &before));
                ergo_map_drop(snap);
            }
        }
        ergo_map_drop(map);
    }
}

/* The random source of the seed laws: known bytes, the same at each read. */
static uint64_t g_seed_bytes;

static int64_t seed_source(void *buf, size_t n) {
    if (n != sizeof g_seed_bytes) {
        return -1;
    }
    __builtin_memcpy(buf, &g_seed_bytes, n);
    return (int64_t)n;
}

static ErgoMap *map_of_strings(uint64_t n) {
    ErgoMap *map = NULL;
    for (uint64_t k = 0; k < n; k++) {
        ErgoStr key = str_of(k, 'k');
        ErgoStr val = str_of(k * 3u, 'v');
        map = ergo_map_put(map, &ergo_desc_string, &ergo_desc_string, &key, &val);
    }
    for (uint64_t k = 0; k < n; k += 3u) {
        ErgoStr key = str_of(k, 'k');
        map = ergo_map_delete(map, &key);
        ergo_rc_drop((void *)(uintptr_t)key.ptr, NULL);
    }
    for (uint64_t k = 0; k < n; k += 6u) {
        ErgoStr key = str_of(k, 'k');
        ErgoStr val = str_of(k * 5u, 'v');
        map = ergo_map_put(map, &ergo_desc_string, &ergo_desc_string, &key, &val);
    }
    return map;
}

/* MapSeedIsDrawnAtStart: the seed is the bytes the random source gave,
   not a constant of the source; the source is read once, by the first map
   made, however many follow; and the system's own source gives another
   seed at each draw. It is the first law to run: no map is made before it. */
static void law_map_seed_drawn(void) {
    uint32_t reads = 9u;
    LAW("MapSeedIsDrawnAtStart", 0, ergo_map_seed_read(&reads) == 0u && reads == 0u);
    g_seed_bytes = 0x0123456789abcdefull;
    ergo_map_seed_from(seed_source);
    for (uint32_t i = 0; i < 20u; i++) {
        ErgoMap *map = map_of_strings(i);
        ergo_map_drop(map);
        ergo_map_drop(ergo_map_make(&ergo_desc_int64, &ergo_desc_int64, (int64_t)i));
        uint64_t seed = ergo_map_seed_read(&reads);
        LAW("MapSeedIsDrawnAtStart", 1, seed == g_seed_bytes);
        LAW("MapSeedIsDrawnAtStart", 2, seed != 0x2d358dccaa6c78a5ull);
        LAW("MapSeedIsDrawnAtStart", 3, reads == 1u);
    }
    uint64_t drawn[2];
    for (int i = 0; i < 2; i++) {
        ergo_map_seed_from(NULL);
        ergo_map_drop(map_of_strings(1u));
        drawn[i] = ergo_map_seed_read(&reads);
        LAW("MapSeedIsDrawnAtStart", 4, reads == 1u);
    }
    LAW("MapSeedIsDrawnAtStart", 5, drawn[0] != drawn[1]);
    OUT_LIT("map seed drawn at start: yes\n");
}

/* MapsUnderTwoSeedsAgree: maps given the same keys in the same order under
   two seeds iterate in the same order, over the same values, and answer
   every lookup alike, present or absent. */
static void law_map_two_seeds(void) {
    enum { N = 60, ASKED = 90 };
    static const uint64_t seeds[2] = {0x0123456789abcdefull, 0xfedcba9876543210ull};
    ErgoMap *maps[2];
    ErgoStr *found[2][ASKED];
    for (int s = 0; s < 2; s++) {
        g_seed_bytes = seeds[s];
        ergo_map_seed_from(seed_source);
        maps[s] = map_of_strings(N);
        LAW("MapsUnderTwoSeedsAgree", s, ergo_map_seed_read(NULL) == seeds[s]);
        for (uint64_t k = 0; k < ASKED; k++) {
            ErgoStr key = str_of(k, 'k');
            found[s][k] = ergo_map_find(maps[s], &key);
            ergo_rc_drop((void *)(uintptr_t)key.ptr, NULL);
        }
    }
    ergo_map_seed_from(NULL);
    LAW("MapsUnderTwoSeedsAgree", 2, ergo_map_len(maps[0]) == ergo_map_len(maps[1]));
    for (uint64_t k = 0; k < ASKED; k++) {
        ErgoStr *a = found[0][k];
        ErgoStr *b = found[1][k];
        LAW("MapsUnderTwoSeedsAgree", 3, (a == NULL) == (b == NULL));
        LAW("MapsUnderTwoSeedsAgree", 4, (a != NULL) == (k < N && (k % 3u != 0u || k % 6u == 0u)));
        LAW("MapsUnderTwoSeedsAgree", 5, a == NULL || str_eq(*a, *b));
    }
    int64_t i = ergo_map_next(maps[0], 0);
    int64_t j = ergo_map_next(maps[1], 0);
    while (i >= 0 && j >= 0) {
        LAW("MapsUnderTwoSeedsAgree", 6, str_eq(*(ErgoStr *)ergo_map_key_at(maps[0], i), *(ErgoStr *)ergo_map_key_at(maps[1], j)));
        LAW("MapsUnderTwoSeedsAgree", 7, str_eq(*(ErgoStr *)ergo_map_val_at(maps[0], i), *(ErgoStr *)ergo_map_val_at(maps[1], j)));
        i = ergo_map_next(maps[0], i + 1);
        j = ergo_map_next(maps[1], j + 1);
    }
    LAW("MapsUnderTwoSeedsAgree", 8, i < 0 && j < 0);
    ergo_map_drop(maps[0]);
    ergo_map_drop(maps[1]);
    OUT_LIT("iteration order under two seeds: same\n");
}

/* MapsOfNumbersHashByBytes: a map of int64 keys (no hash function: the
   bytes) to int64 values agrees with the model across growth. */
static void law_map_numbers(void) {
    for (int c = 0; c < 50; c++) {
        Model m = {0};
        ErgoMap *map = NULL;
        for (int o = 0; o < MODEL_MAX; o++) {
            uint64_t r = next_rand();
            uint64_t k = r % 50u;
            if ((r >> 7) % 5u == 0u) {
                map = ergo_map_delete(map, &k);
                model_delete(&m, k);
            } else {
                uint64_t v = r >> 32;
                map = ergo_map_put(map, &ergo_desc_int64, &ergo_desc_int64, &k, &v);
                model_put(&m, k, v);
            }
        }
        LAW("MapsOfNumbersHashByBytes", c, ergo_map_len(map) == m.n);
        int k = 0;
        for (int64_t i = ergo_map_next(map, 0); i >= 0; i = ergo_map_next(map, i + 1)) {
            LAW("MapsOfNumbersHashByBytes", c, *(uint64_t *)ergo_map_key_at(map, i) == m.keys[k] && *(uint64_t *)ergo_map_val_at(map, i) == m.vals[k]);
            LAW("MapsOfNumbersHashByBytes", c, *(uint64_t *)ergo_map_find(map, &m.keys[k]) == m.vals[k]);
            k++;
        }
        LAW("MapsOfNumbersHashByBytes", c, k == m.n);
        ergo_map_drop(map);
    }
}

/* SlicesAgreeWithTheModel: appends of counted strings (one or several at
   a time) and reslices s[i:j] of a []string give the reference's
   elements, Go's lengths and capacities (cap(s[i:j]) == cap(s) - i,
   growth by Go's nextslicecap), while earlier views stay as they were;
   dropping every view leaves nothing live. */
static void law_slices(void) {
    for (int c = 0; c < 200; c++) {
        ErgoSlice s = {NULL, 0, 0};
        uint64_t ref[256];
        ErgoSlice keep = {NULL, 0, 0};
        uint64_t keepRef[256];
        int ops = (int)(next_rand() % 24u);
        for (int o = 0; o < ops; o++) {
            uint64_t r = next_rand();
            if ((r % 5u) == 0u && s.len > 0) {
                int64_t i = (int64_t)((r >> 8) % (uint64_t)(s.len + 1));
                int64_t j = i + (int64_t)((r >> 16) % (uint64_t)(s.len - i + 1));
                ErgoSlice t = ergo_slice_sub(s, &ergo_desc_string, i, j);
                LAW("SlicesAgreeWithTheModel (reslice)", c, t.len == j - i && t.cap == s.cap - i);
                for (int64_t k = 0; k < t.len; k++) {
                    ref[k] = ref[i + k];
                }
                ergo_rc_drop_elems(s.ptr, &ergo_desc_string);
                s = t;
            } else {
                int64_t n = (int64_t)((r >> 8) % 3u) + 1;
                if (s.len + n > 256) {
                    break;
                }
                ErgoStr add[3];
                for (int64_t k = 0; k < n; k++) {
                    ref[s.len + k] = (r >> 20) + (uint64_t)k;
                    add[k] = str_of(ref[s.len + k], 's');
                }
                int64_t old_cap = s.cap;
                bool room = s.cap - s.len >= n;
                s = ergo_slice_append(s, &ergo_desc_string, add, n);
                LAW("SlicesAgreeWithTheModel (append cap)", c, room ? s.cap == old_cap : s.cap == ergo_std_grown(old_cap, s.len));
            }
            for (int64_t k = 0; k < s.len; k++) {
                ErgoStr want = str_of(ref[k], 's');
                bool ok = str_eq(((ErgoStr *)s.ptr)[k], want);
                ergo_rc_drop((void *)(uintptr_t)want.ptr, NULL);
                LAW("SlicesAgreeWithTheModel", c, ok);
            }
            if (keep.ptr != NULL) {
                for (int64_t k = 0; k < keep.len; k++) {
                    ErgoStr want = str_of(keepRef[k], 's');
                    bool ok = str_eq(((ErgoStr *)keep.ptr)[k], want);
                    ergo_rc_drop((void *)(uintptr_t)want.ptr, NULL);
                    LAW("SlicesAgreeWithTheModel (earlier view)", c, ok);
                }
            } else if ((r >> 40) % 4u == 0u && s.len > 0) {
                keep = ergo_slice_sub(s, &ergo_desc_string, 0, s.len);
                for (int64_t k = 0; k < keep.len; k++) {
                    keepRef[k] = ref[k];
                }
            }
        }
        ergo_rc_drop_elems(s.ptr, &ergo_desc_string);
        ergo_rc_drop_elems(keep.ptr, &ergo_desc_string);
    }
}

/* A record { name string, any any } and a box holding a string. */
static const ErgoTypeRef rec_refs[2] = {{0u, ERGO_REF_CELL, NULL}, {16u, ERGO_REF_IFACE, NULL}};
static const ErgoTypeDesc rec_desc = {100u, 32u, 8u, 2u, 0u, rec_refs, NULL, NULL, NULL};

/* DescriptorsDropWhatTheyCount: a record holding a string and an
   interface boxing a string, dup'd and dropped through its descriptor,
   inside a map's values and a slice's elements, frees every cell; a
   share marks each cell it reaches. */
static void law_desc_drop(void) {
    for (int c = 0; c < 50; c++) {
        uint8_t rec[32];
        ErgoStr name = str_of((uint64_t)c, 'n');
        ErgoStr *box = ergo_rc_alloc(sizeof(ErgoStr), 0u, 0u);
        *box = str_of((uint64_t)c * 7u, 'b');
        __builtin_memcpy(rec, &name, 16u);
        const ErgoTypeDesc *bt = &ergo_desc_string;
        __builtin_memcpy(rec + 16, &bt, 8u);
        __builtin_memcpy(rec + 24, &box, 8u);
        ergo_desc_dup(&rec_desc, rec);
        LAW("DescriptorsDropWhatTheyCount", c, ergo_rc_count(name.ptr) == 2u && ergo_rc_count(box) == 2u && ergo_rc_count(box->ptr) == 1u);
        uint64_t key = (uint64_t)c;
        ErgoMap *m = ergo_map_put(NULL, &ergo_desc_int64, &rec_desc, &key, rec);
        ErgoSlice s = ergo_slice_append((ErgoSlice){NULL, 0, 0}, &rec_desc, rec, 1);
        (void)s;
        ergo_desc_dup(&rec_desc, rec);
        if (c % 2 == 0) {
            LAW("DescriptorsDropWhatTheyCount (share)", c, ergo_map_share(m) == 1u && (ergo_rc_flags(box->ptr) & ERGO_RC_FLAG_SHARED) != 0u);
        }
        ergo_map_drop(m);
        ergo_rc_drop_elems(s.ptr, &rec_desc);
        LAW("DescriptorsDropWhatTheyCount", c, ergo_rc_count(name.ptr) == 1u && ergo_rc_count(box) == 1u);
        ergo_desc_drop(&rec_desc, rec);
    }
}

/* An overlapping counted union: tag 0 holds int64 at +8 (non-pointer),
   tag 1 holds ErgoStr at +8. */
static const ErgoTypeRef union_refs[1] = {{0u, ERGO_REF_UNION | (1u << 8) | (8u << 16), &ergo_desc_string}};
static const ErgoTypeDesc union_desc = {101u, 24u, 8u, 1u, 0u, union_refs, NULL, NULL, NULL};

static void law_desc_union(void) {
    for (int c = 0; c < 30; c++) {
        ErgoSlice s = {NULL, 0, 0};
        ErgoMap *m = NULL;
        for (int i = 0; i < 6; i++) {
            uint8_t u[24];
            __builtin_memset(u, 0, sizeof(u));
            if (i % 2 == 0) {
                u[0] = 0u;
                uint64_t poison = 0xdeadbeefcafebabeull ^ (uint64_t)(c * 13 + i);
                __builtin_memcpy(u + 8, &poison, 8u);
            } else {
                u[0] = 1u;
                ErgoStr sv = str_of((uint64_t)(c * 17 + i), 'u');
                __builtin_memcpy(u + 8, &sv, 16u);
            }
            ergo_desc_dup(&union_desc, u);
            s = ergo_slice_append(s, &union_desc, u, 1);
            uint64_t key = (uint64_t)i;
            m = ergo_map_put(m, &ergo_desc_int64, &union_desc, &key, u);
        }
        ErgoSlice sub = ergo_slice_sub(s, &union_desc, 1, s.len);
        if (c % 2 == 0) {
            LAW("DescriptorsWalkOverlappingUnions (share)", c, ergo_map_share(m) == 1u);
            uint64_t k1 = 1u;
            const uint8_t *got = (const uint8_t *)ergo_map_find(m, &k1);
            LAW("DescriptorsWalkOverlappingUnions (find)", c, got != NULL && got[0] == 1u);
            if (got != NULL) {
                ErgoStr sv;
                __builtin_memcpy(&sv, got + 8, 16u);
                LAW("DescriptorsWalkOverlappingUnions (shared flag)", c, (ergo_rc_flags(sv.ptr) & ERGO_RC_FLAG_SHARED) != 0u);
            }
        }
        ergo_map_drop(m);
        ergo_rc_drop_elems(s.ptr, &union_desc);
        ergo_rc_drop_elems(sub.ptr, &union_desc);
    }
}

static void law_map_bounds(void) {
    uint64_t k = 7u;
    uint64_t v = 99u;
    LAW("MapBoundsEmptyNull", 0, ergo_map_len(NULL) == 0);
    LAW("MapBoundsEmptyNull", 1, ergo_map_find(NULL, &k) == NULL);
    LAW("MapBoundsEmptyNull", 2, ergo_map_delete(NULL, &k) == NULL);
    LAW("MapBoundsEmptyNull", 3, ergo_map_next(NULL, 0) == -1);
    LAW("MapBoundsEmptyNull", 4, ergo_map_key_at(NULL, 0) == NULL);
    LAW("MapBoundsEmptyNull", 5, ergo_map_val_at(NULL, 0) == NULL);
    LAW("MapBoundsEmptyNull", 6, ergo_map_key_at(NULL, -1) == NULL);
    LAW("MapBoundsEmptyNull", 7, ergo_map_val_at(NULL, -1) == NULL);

    ErgoMap *empty = ergo_map_make(&ergo_desc_int64, &ergo_desc_int64, 0);
    LAW("MapBoundsEmptyAlloc", 0, ergo_map_key_at(empty, 0) == NULL);
    LAW("MapBoundsEmptyAlloc", 1, ergo_map_val_at(empty, 0) == NULL);
    LAW("MapBoundsEmptyAlloc", 2, ergo_map_find(empty, &k) == NULL);
    empty = ergo_map_delete(empty, &k);
    LAW("MapBoundsEmptyAlloc", 3, ergo_map_len(empty) == 0);
    ergo_map_drop(empty);

    ErgoMap *m = ergo_map_put(NULL, &ergo_desc_int64, &ergo_desc_int64, &k, &v);
    LAW("MapBoundsLive", 0, ergo_map_key_at(m, -1) == NULL);
    LAW("MapBoundsLive", 1, ergo_map_val_at(m, -1) == NULL);
    LAW("MapBoundsLive", 2, ergo_map_key_at(m, 1) == NULL);
    LAW("MapBoundsLive", 3, ergo_map_val_at(m, 1) == NULL);
    LAW("MapBoundsLive", 4, *(uint64_t *)ergo_map_key_at(m, 0) == 7u);
    LAW("MapBoundsLive", 5, *(uint64_t *)ergo_map_val_at(m, 0) == 99u);
    m = ergo_map_delete(m, &k);
    LAW("MapBoundsTombstone", 0, ergo_map_len(m) == 0);
    LAW("MapBoundsTombstone", 1, ergo_map_key_at(m, 0) == NULL);
    LAW("MapBoundsTombstone", 2, ergo_map_val_at(m, 0) == NULL);
    ergo_map_drop(m);
}

/* Shared slice append with spare room (n <= cap - len) must COW-copy
   without growing capacity; only a full slice grows via ergo_std_grown. */
static void law_slice_append_shared_keeps_cap(void) {
    int64_t v1 = 11, v2 = 22, v3 = 33, v4 = 44, v5 = 55;
    ErgoSlice s = {NULL, 0, 0};
    s = ergo_slice_append(s, &ergo_desc_int64, &v1, 1); /* len=1, cap=1 */
    s = ergo_slice_append(s, &ergo_desc_int64, &v2, 1); /* len=2, cap=2 */
    s = ergo_slice_append(s, &ergo_desc_int64, &v3, 1); /* len=3, cap=4 */
    LAW("SliceAppendSharedKeepsCap (setup)", 0, s.len == 3 && s.cap == 4);
    /* Hold an extra ref so s is non-unique, mirroring pre-RC emitAppend. */
    void *alias = ergo_rc_dup(s.ptr);
    ErgoSlice s2 = ergo_slice_append(s, &ergo_desc_int64, &v4, 1);
    LAW("SliceAppendSharedKeepsCap (keeps cap=4)", 1, s2.len == 4 && s2.cap == 4 && s2.ptr != alias);
    LAW("SliceAppendSharedKeepsCap (alias intact)", 2, ((int64_t *)alias)[2] == 33 && ((int64_t *)s2.ptr)[3] == 44);
    /* Appending when full grows to ergo_std_grown(4, 5) == 8. */
    void *alias2 = ergo_rc_dup(s2.ptr);
    ErgoSlice s3 = ergo_slice_append(s2, &ergo_desc_int64, &v5, 1);
    LAW("SliceAppendSharedKeepsCap (grows at full)", 3, s3.len == 5 && s3.cap == 8 && s3.ptr != alias2);
    ergo_rc_drop_elems(alias, &ergo_desc_int64);
    ergo_rc_drop_elems(alias2, &ergo_desc_int64);
    ergo_rc_drop_elems(s3.ptr, &ergo_desc_int64);

    /* Same for counted ErgoStr elements with spare room in subslice [0:1] of cap=4. */
    ErgoSlice ss = {NULL, 0, 0};
    for (int i = 0; i < 3; i++) {
        ErgoStr x = str_of((uint64_t)(i + 1), 'c');
        ss = ergo_slice_append(ss, &ergo_desc_string, &x, 1);
    }
    ErgoSlice sub = ergo_slice_sub(ss, &ergo_desc_string, 0, 1); /* len=1, cap=4, shared */
    ErgoStr extra = str_of(99u, 'z');
    ErgoSlice sub2 = ergo_slice_append(sub, &ergo_desc_string, &extra, 1);
    LAW("SliceAppendSharedKeepsCap (str keeps cap=4)", 4, sub2.len == 2 && sub2.cap == 4 && sub2.ptr != ss.ptr);
    ergo_rc_drop_elems(ss.ptr, &ergo_desc_string);
    ergo_rc_drop_elems(sub2.ptr, &ergo_desc_string);
}

ErgoBytes ergo_std_str_bytes(const uint8_t *p, int64_t n);
ErgoBytes ergo_std_append_str(uint8_t *p, int64_t len, int64_t cap, const uint8_t *s, int64_t n);

/* SubSliceBlockHoldsItsValues: s[i:j] keeps Go's capacity s.cap - i but
   its block holds the j - i values alone, so every append writes within
   the block (ergo_slice_room): one that fits the capacity but not the
   block moves the values to a block of the capacity and keeps it, the
   next ones write in place, and one past the capacity grows. Under the
   ASan build a writer that trusted cap would write past the block. The
   bytes appends (std_room) do the same with a block shorter than cap. */
static void law_sub_block_room(void) {
    ErgoSlice s = {NULL, 0, 0};
    for (uint64_t k = 0; k < 64u; k++) {
        ErgoStr x = str_of(k, 'b');
        s = ergo_slice_append(s, &ergo_desc_string, &x, 1);
    }
    ErgoSlice t = ergo_slice_sub(s, &ergo_desc_string, 3, 5);
    int64_t cap = s.cap - 3;
    LAW("SubSliceBlockHoldsItsValues (sub)", 0, t.len == 2 && t.cap == cap && ergo_rc_payload_size(t.ptr) == 2u * sizeof(ErgoStr));
    LAW("SubSliceBlockHoldsItsValues (room)", 1, ergo_slice_room(t.ptr, t.cap, sizeof(ErgoStr)) == 2);
    bool kept = true;
    for (uint64_t k = 0; t.len < cap; k++) {
        ErgoStr x = str_of(1000u + k, 'a');
        t = ergo_slice_append(t, &ergo_desc_string, &x, 1);
        kept = kept && t.cap == cap;
    }
    LAW("SubSliceBlockHoldsItsValues (cap kept)", 2, kept && t.len == cap);
    ErgoStr w0 = str_of(3u, 'b');
    ErgoStr w1 = str_of(1000u, 'a');
    LAW("SubSliceBlockHoldsItsValues (values)", 3, str_eq(((ErgoStr *)t.ptr)[0], w0) && str_eq(((ErgoStr *)t.ptr)[2], w1));
    ergo_rc_drop((void *)(uintptr_t)w0.ptr, NULL);
    ergo_rc_drop((void *)(uintptr_t)w1.ptr, NULL);
    ErgoStr y = str_of(7u, 'y');
    t = ergo_slice_append(t, &ergo_desc_string, &y, 1);
    LAW("SubSliceBlockHoldsItsValues (grows past cap)", 4, t.len == cap + 1 && t.cap == ergo_std_grown(cap, cap + 1));
    ErgoSlice e = ergo_slice_sub(s, &ergo_desc_string, 9, 9);
    LAW("SubSliceBlockHoldsItsValues (empty)", 5, e.ptr == NULL && e.len == 0 && e.cap == s.cap - 9);
    ergo_rc_drop_elems(s.ptr, &ergo_desc_string);
    ergo_rc_drop_elems(t.ptr, &ergo_desc_string);

    static const uint8_t text[200] = "0123456789abcdef";
    ErgoBytes b = ergo_std_str_bytes(text, 16);
    ErgoBytes c = ergo_std_append_str(b.ptr, 4, 1000, text, 100);
    LAW("SubSliceBlockHoldsItsValues (bytes move)", 6, c.ptr != b.ptr && c.len == 104 && c.cap == 1000 && c.ptr[4] == '0' && c.ptr[3] == '3');
    ErgoBytes d = ergo_std_append_str(c.ptr, c.len, c.cap, text, 100);
    LAW("SubSliceBlockHoldsItsValues (bytes in place)", 7, d.ptr == c.ptr && d.len == 204 && d.cap == 1000);
    ergo_rc_drop(b.ptr, NULL);
    ergo_rc_drop(d.ptr, NULL);
}

static void law_desc_redacted_format(void) {
    static const ErgoTypeRef r_refs[1] = {{0u, ERGO_REF_CELL, NULL}};
    static const ErgoTypeDesc redacted_desc = {
        91u, 8u, 8u, 1u, ERGO_DESC_FLAG_REDACTED, r_refs, NULL, NULL, NULL
    };
    static const ErgoTypeRef iface_refs[1] = {{0u, ERGO_REF_IFACE, NULL}};
    static const ErgoTypeDesc iface_desc = {
        92u, 16u, 8u, 1u, 0u, iface_refs, NULL, NULL, NULL
    };
    const char *secret = "TOP-SECRET-999";
    uint8_t buf[32];
    int64_t n = ergo_desc_format(&redacted_desc, &secret, buf, 32);
    LAW("RedactedDescNeverRenders (direct len)", 0, n == 10);
    LAW("RedactedDescNeverRenders (direct text)", 0, __builtin_memcmp(buf, "<redacted>", 10u) == 0);
    int64_t n_null = ergo_desc_format(&redacted_desc, NULL, buf, 32);
    LAW("RedactedDescNeverRenders (null payload)", 0, n_null == 10 && __builtin_memcmp(buf, "<redacted>", 10u) == 0);
    const void *iface_val[2] = {&redacted_desc, &secret};
    int64_t n_iface = ergo_desc_format(&iface_desc, iface_val, buf, 32);
    LAW("RedactedDescNeverRenders (iface)", 0, n_iface == 10 && __builtin_memcmp(buf, "<redacted>", 10u) == 0);
    ErgoStr plain = {(const uint8_t *)"alice", 5};
    int64_t n_str = ergo_desc_format(&ergo_desc_string, &plain, buf, 32);
    LAW("RedactedDescNeverRenders (plain string)", 0, n_str == 5 && __builtin_memcmp(buf, "alice", 5u) == 0);
}

static void law_desc_nested_closure(void) {
    static const ErgoTypeRef clo_cap_refs[1] = {{0u, ERGO_REF_CLOSURE, NULL}};
    static const ErgoTypeDesc clo_cap_desc = {
        93u, 8u, 8u, 1u, 0u, clo_cap_refs, NULL, NULL, NULL
    };

    /* 1. Nested closures (and coerceClosure's 1-capture cell): outer -> inner -> ErgoStr.
       Dup outer's capture, share outer (propagates SHARED to inner and string),
       drop outer, verify inner still alive, drop inner -> 0 live blocks. */
    for (int k = 0; k < 8; k++) {
        uint8_t *inner = (uint8_t *)ergo_rc_alloc(24u + sizeof(ErgoStr), 0u, 0u);
        __builtin_memset(inner, 0, 24u);
        ((const ErgoTypeDesc **)inner)[2] = &ergo_desc_string;
        ErgoStr s = str_of((uint64_t)(k + 1), 'c');
        __builtin_memcpy(inner + 24u, &s, sizeof(ErgoStr));

        uint8_t *outer = (uint8_t *)ergo_rc_alloc(24u + sizeof(void *), 0u, 0u);
        __builtin_memset(outer, 0, 24u);
        ((const ErgoTypeDesc **)outer)[2] = &clo_cap_desc;
        __builtin_memcpy(outer + 24u, &inner, sizeof(void *));

        /* Hold a second reference to inner via descriptor dup. */
        void *alias = inner;
        ergo_desc_dup(&clo_cap_desc, &alias);
        LAW("NestedClosureSharePropagates", k, ergo_closure_share(outer) == 1u);
        LAW("NestedClosureShareInner", k, (ergo_rc_flags(inner) & ERGO_RC_FLAG_SHARED) != 0u);
        LAW("NestedClosureShareString", k, (ergo_rc_flags(s.ptr) & ERGO_RC_FLAG_SHARED) != 0u);
        LAW("NestedClosureShareIdempotent", k, ergo_closure_share(outer) == 0u);

        ergo_closure_drop(outer);
        LAW("NestedClosureAliasAlive", k, ergo_rc_count(alias) == 1u);
        ergo_closure_drop(alias);
    }

    /* 2. Slice of closures capturing counted strings, plus a closure with NULL desc
       and a NULL closure pointer. */
    ErgoSlice sl = {NULL, 0, 0};
    for (int k = 0; k < 4; k++) {
        uint8_t *c = (uint8_t *)ergo_rc_alloc(24u + sizeof(ErgoStr), 0u, 0u);
        __builtin_memset(c, 0, 24u);
        ((const ErgoTypeDesc **)c)[2] = &ergo_desc_string;
        ErgoStr s = str_of((uint64_t)(100 + k), 's');
        __builtin_memcpy(c + 24u, &s, sizeof(ErgoStr));
        sl = ergo_slice_append(sl, &clo_cap_desc, &c, 1);
    }
    uint8_t *plain = (uint8_t *)ergo_rc_alloc(24u, 0u, 0u);
    __builtin_memset(plain, 0, 24u);
    sl = ergo_slice_append(sl, &clo_cap_desc, &plain, 1);
    void *nil_clo = NULL;
    sl = ergo_slice_append(sl, &clo_cap_desc, &nil_clo, 1);
    ergo_rc_drop_elems(sl.ptr, &clo_cap_desc);
    ergo_closure_drop(NULL);
    LAW("NestedClosureShareNull", 0, ergo_closure_share(NULL) == 0u);
}

int main(void) {
    law_map_seed_drawn();
    law_map_two_seeds();
    law_map_bounds();
    law_slice_append_shared_keeps_cap();
    law_sub_block_room();
    law_map_model();
    law_map_numbers();
    law_slices();
    law_desc_drop();
    law_desc_union();
    law_desc_redacted_format();
    law_desc_nested_closure();
    ErgoAllocStats st = ergo_alloc_stats();
    if (st.live_blocks != 0u) {
        OUT_LIT("FAIL ergo_map_test: blocks left live: ");
        out_u64(st.live_blocks);
        OUT_LIT("\n");
        g_failures++;
    }
    if (g_failures != 0) {
        OUT_LIT("ergo_map_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_map_test: all laws hold\n");
    return 0;
}
