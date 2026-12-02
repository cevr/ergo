/* ergo_ref_test.c: the laws of the handle cells, sync.Ref's (ergo_ref.c)
   and std/queue's (ergo_queue.c). Seeded
   operations (Get, Set, Update, Modify) on a Ref of a counted string run
   against a reference held as a number; Update's and Modify's functions
   are closures called the way compiled code's are (ergo_call_closure1
   through a cell's boxed entry). The cell is shared, every Get gives an
   owned copy, and at the end no block is left live. A failure prints
   the law, the case and the line; the seed is fixed, so a rerun replays
   it. Run hosted under ASan and UBSan with the count checker, and
   freestanding (make test-ref). */

#include "ergo_rt.h"

static int g_failures = 0;
static uint64_t g_state = 0x2545F4914F6CDD1Dull;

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

/* A counted string of v's decimal digits. */
static ErgoStr str_of(uint64_t v) {
    uint8_t buf[24];
    int n = 0;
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

/* The number str_of(v) spells. */
static uint64_t num_of(ErgoStr s) {
    uint64_t v = 0u;
    for (int64_t i = s.len - 1; i >= 0; i--) {
        v = v * 10u + (uint64_t)(s.ptr[i] - '0');
    }
    return v;
}

static void str_drop(ErgoStr s) { ergo_desc_drop(&ergo_desc_string, &s); }

/* A closure cell as compiler/nb2/emit lays it out: its thunk, its boxed
   entry, its captures' descriptor (none here). */
typedef void (*BoxedFn)(void *clo, const void *arg, void *out);
typedef struct Clo {
    void *thunk;
    BoxedFn boxed;
    void *desc;
} Clo;

/* Update's f: v -> 3v+1, taking v over. */
static void bump(void *clo, const void *arg, void *out) {
    (void)clo;
    ErgoStr v = *(const ErgoStr *)arg;
    uint64_t n = num_of(v);
    str_drop(v);
    *(ErgoStr *)out = str_of(n * 3u + 1u);
}

/* Modify's f: v -> (len(v), v+7), the pair (int, string). */
typedef struct Pair {
    int64_t r;
    ErgoStr t;
} Pair;

static void split(void *clo, const void *arg, void *out) {
    (void)clo;
    ErgoStr v = *(const ErgoStr *)arg;
    uint64_t n = num_of(v);
    Pair p;
    p.r = v.len;
    str_drop(v);
    p.t = str_of(n + 7u);
    *(Pair *)out = p;
}

/* Get, Set, Update and Modify agree with a number held aside; a Get's
   copy outlives a later Set (it is the caller's). */
static void law_ref_model(void) {
    for (int k = 0; k < 64; k++) {
        uint64_t model = next_rand() % 1000u;
        ErgoStr init = str_of(model);
        void *ref = ergo_ref_new(&ergo_desc_string, &init);
        str_drop(init);
        LAW("RefIsShared", k, (ergo_rc_flags(ref) & ERGO_RC_FLAG_SHARED) != 0u);
        Clo up = {0, bump, 0};
        Clo md = {0, split, 0};
        ErgoStr kept = str_of(0u);
        uint64_t keptModel = 0u;
        for (int i = 0; i < 32; i++) {
            uint64_t op = next_rand() % 4u;
            if (op == 0u) {
                ErgoStr got;
                ergo_ref_get(&got, ref);
                LAW("GetIsTheHeldValue", k, num_of(got) == model);
                str_drop(kept);
                kept = got;
                keptModel = model;
            } else if (op == 1u) {
                model = next_rand() % 100000u;
                ErgoStr v = str_of(model);
                ergo_ref_set(ref, &v);
                str_drop(v);
            } else if (op == 2u) {
                ergo_ref_update(ref, &up);
                model = model * 3u + 1u;
            } else {
                int64_t got = -1;
                ergo_ref_modify(&got, ref, &md, sizeof(int64_t), (uint64_t)__builtin_offsetof(Pair, t), sizeof(Pair));
                ErgoStr want = str_of(model);
                LAW("ModifyGivesR", k, got == want.len);
                str_drop(want);
                model = model + 7u;
            }
            LAW("AnEarlierGetIsKept", k, num_of(kept) == keptModel);
        }
        ErgoStr last;
        ergo_ref_get(&last, ref);
        LAW("GetIsTheHeldValue", k, num_of(last) == model);
        str_drop(last);
        str_drop(kept);
        ergo_handle_drop(ref);
    }
}

/* A Ref of an uncounted T (int64): Update and Modify by its bytes. */
static void inc(void *clo, const void *arg, void *out) {
    (void)clo;
    *(int64_t *)out = *(const int64_t *)arg + 1;
}

static void law_ref_int(void) {
    int64_t z = 41;
    void *ref = ergo_ref_new(&ergo_desc_int64, &z);
    Clo c = {0, inc, 0};
    ergo_ref_update(ref, &c);
    int64_t got = 0;
    ergo_ref_get(&got, ref);
    LAW("UpdateStoresF", 0, got == 42);
    int64_t v = -5;
    ergo_ref_set(ref, &v);
    ergo_ref_get(&got, ref);
    LAW("SetStores", 0, got == -5);
    ergo_handle_drop(ref);
}

/* Queue operations on strings agree with a ring of numbers held aside:
   Push and Offer below capacity, Offer on a full queue (Full), Poll,
   Pop of a non-empty queue, Slide (evicting the oldest when full), Len,
   End (then Closed), and Drain giving what is left in order. The
   operations that would park are never issued (one task). */
typedef struct QPair {
    int64_t st;
    ErgoStr v;
} QPair;

static void law_queue_model(void) {
    for (int k = 0; k < 64; k++) {
        int64_t cap = (int64_t)(next_rand() % 6u);
        void *q = ergo_queue_new(&ergo_desc_string, cap);
        LAW("QueueIsShared", k, (ergo_rc_flags(q) & ERGO_RC_FLAG_SHARED) != 0u);
        LAW("CapIsGiven", k, ergo_queue_cap(q) == cap);
        uint64_t model[8];
        int64_t n = 0;
        int ended = 0;
        for (int i = 0; i < 40; i++) {
            uint64_t op = next_rand() % 7u;
            uint64_t x = next_rand() % 1000u;
            QPair p;
            if (op == 0u && !ended && n < cap) {
                ErgoStr v = str_of(x);
                LAW("PushIn", k, ergo_queue_push(q, &v) == 0);
                str_drop(v);
                model[n++] = x;
            } else if (op == 1u) {
                ErgoStr v = str_of(x);
                int64_t st = ergo_queue_offer(q, &v);
                str_drop(v);
                LAW("OfferStatus", k, st == (ended ? 1 : (n >= cap ? 2 : 0)));
                if (st == 0) {
                    model[n++] = x;
                }
            } else if (op == 2u) {
                ergo_queue_poll(&p, q, (uint64_t)__builtin_offsetof(QPair, v));
                LAW("PollStatus", k, p.st == (n > 0 ? 0 : 1));
                if (n > 0) {
                    LAW("PollIsFirst", k, num_of(p.v) == model[0]);
                    str_drop(p.v);
                    for (int64_t j = 1; j < n; j++) {
                        model[j - 1] = model[j];
                    }
                    n--;
                } else {
                    LAW("NoneIsZero", k, p.v.ptr == NULL && p.v.len == 0);
                }
            } else if (op == 3u && (n > 0 || ended)) {
                ergo_queue_pop(&p, q, (uint64_t)__builtin_offsetof(QPair, v));
                LAW("PopStatus", k, p.st == (n > 0 ? 0 : 1));
                if (n > 0) {
                    LAW("PopIsFirst", k, num_of(p.v) == model[0]);
                    str_drop(p.v);
                    for (int64_t j = 1; j < n; j++) {
                        model[j - 1] = model[j];
                    }
                    n--;
                }
            } else if (op == 4u && (cap > 0 || ended)) {
                ErgoStr v = str_of(x);
                ergo_queue_slide(&p, q, &v, (uint64_t)__builtin_offsetof(QPair, v));
                str_drop(v);
                if (ended) {
                    LAW("SlideClosed", k, p.st == 2);
                } else if (n >= cap) {
                    LAW("SlideEvicts", k, p.st == 1 && num_of(p.v) == model[0]);
                    str_drop(p.v);
                    for (int64_t j = 1; j < n; j++) {
                        model[j - 1] = model[j];
                    }
                    model[n - 1] = x;
                } else {
                    LAW("SlideIn", k, p.st == 0);
                    model[n++] = x;
                }
            } else if (op == 5u) {
                LAW("LenIsHeld", k, ergo_queue_len(q) == n);
            } else if (op == 6u && next_rand() % 4u == 0u) {
                ergo_queue_end(q);
                ended = 1;
            }
        }
        ErgoSlice s;
        ergo_queue_drain(&s, q);
        LAW("DrainGivesTheRest", k, s.len == n);
        for (int64_t j = 0; j < s.len; j++) {
            LAW("DrainInOrder", k, num_of(((ErgoStr *)s.ptr)[j]) == model[j]);
        }
        ergo_rc_drop_elems(s.ptr, &ergo_desc_string);
        ErgoStr late = str_of(1u);
        LAW("DrainEnds", k, ergo_queue_offer(q, &late) == 1);
        str_drop(late);
        ergo_handle_drop(q);
    }
}

/* A record holding Refs of strings, dropped and dup'd by its descriptor
   (ERGO_REF_HANDLE): the last drop of each cell drops what it holds, so
   no block is left live (the leak check in main). */
static const ErgoTypeRef pair_refs[2] = {{0u, ERGO_REF_HANDLE, NULL}, {8u, ERGO_REF_HANDLE, NULL}};
static const ErgoTypeDesc pair_desc = {900u, 16u, 8u, 2u, 0u, pair_refs, NULL, NULL, NULL};

static void law_handles_by_desc(void) {
    for (int k = 0; k < 16; k++) {
        ErgoStr a = str_of(next_rand() % 1000u);
        ErgoStr b = str_of(next_rand() % 1000u);
        void *rec[2];
        rec[0] = ergo_ref_new(&ergo_desc_string, &a);
        rec[1] = ergo_queue_new(&ergo_desc_string, 2);
        LAW("QueueTakesIt", k, ergo_queue_push(rec[1], &b) == 0);
        str_drop(a);
        str_drop(b);
        ergo_desc_dup(&pair_desc, rec);
        ergo_desc_drop(&pair_desc, rec);
        ErgoStr got;
        ergo_ref_get(&got, rec[0]);
        str_drop(got);
        ergo_desc_drop(&pair_desc, rec);
    }
}

int main(void) {
    law_ref_model();
    law_handles_by_desc();
    law_queue_model();
    law_ref_int();
    ErgoAllocStats st = ergo_alloc_stats();
    if (st.live_blocks != 0u) {
        OUT_LIT("FAIL ergo_ref_test: blocks left live: ");
        out_u64(st.live_blocks);
        OUT_LIT("\n");
        g_failures++;
    }
    if (g_failures != 0) {
        OUT_LIT("ergo_ref_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_ref_test: all laws hold\n");
    return 0;
}