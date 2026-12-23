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
#include "sched.h"

/* The scheduler is linked in the full freestanding suite (prebuilt_test.ergo)
   but not in make test-ref's standalone REF_SRCS link: these references are
   weak so the laws below that need a fiber run when it is present and are
   skipped otherwise. */
__attribute__((weak)) int ergo_sched_run(const ErgoSchedConfig *cfg, ErgoFiberFn main, void *arg, ErgoSchedStats *out);
__attribute__((weak)) ErgoFiber *ergo_spawn(ErgoFiberFn fn, void *arg);
__attribute__((weak)) ErgoFiberResult ergo_join(ErgoFiber *f);
__attribute__((weak)) void ergo_yield(void);
__attribute__((weak)) void ergo_fiber_stop(ErgoFiber *f);
__attribute__((weak)) bool ergo_fiber_stopping(void);
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);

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

/* The head of the Ref cell's layout (ergo_ref.c): reading the hold's word
   after an Update or Modify observes that the exit cleanup released the
   Ref, without a use of it (a mutant that keeps the hold would otherwise
   end the run). */
typedef struct RefProbe {
    ErgoDropFn drop;
    ErgoLock lock;
    _Atomic uint32_t hold;
    uint32_t poisoned;
} RefProbe;

static int ref_lock_free(void *ref) {
    return atomic_load_explicit(&((RefProbe *)ref)->hold, memory_order_acquire) == 0u;
}

/* A closure cell as compiler/nb2/emit lays it out: its thunk, its boxed
   entry, its captures' descriptor (none here). */
typedef int64_t (*BoxedFn)(void *clo, const void *arg, void *out);
typedef struct Clo {
    void *thunk;
    BoxedFn boxed;
    void *desc;
} Clo;

/* Update's f: v -> 3v+1, taking v over. */
static int64_t bump(void *clo, const void *arg, void *out) {
    (void)clo;
    ErgoStr v = *(const ErgoStr *)arg;
    uint64_t n = num_of(v);
    str_drop(v);
    *(ErgoStr *)out = str_of(n * 3u + 1u);
    return 0;
}

/* Modify's f: v -> (len(v), v+7), the pair (int, string). */
typedef struct Pair {
    int64_t r;
    ErgoStr t;
} Pair;

static int64_t split(void *clo, const void *arg, void *out) {
    (void)clo;
    ErgoStr v = *(const ErgoStr *)arg;
    uint64_t n = num_of(v);
    Pair p;
    p.r = v.len;
    str_drop(v);
    p.t = str_of(n + 7u);
    *(Pair *)out = p;
    return 0;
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
                LAW("UpdateReleasesTheLock", k, ref_lock_free(ref));
                model = model * 3u + 1u;
            } else {
                int64_t got = -1;
                ergo_ref_modify(&got, ref, &md, sizeof(int64_t), (uint64_t)__builtin_offsetof(Pair, t), sizeof(Pair));
                LAW("ModifyReleasesTheLock", k, ref_lock_free(ref));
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
static int64_t inc(void *clo, const void *arg, void *out) {
    (void)clo;
    *(int64_t *)out = *(const int64_t *)arg + 1;
    return 0;
}

static void law_ref_int(void) {
    int64_t z = 41;
    void *ref = ergo_ref_new(&ergo_desc_int64, &z);
    Clo c = {0, inc, 0};
    ergo_ref_update(ref, &c);
    LAW("UpdateReleasesTheLock", 0, ref_lock_free(ref));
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

/* A Set's member and Transform's f: a closure failing with a string
   (tag 1) when its counter reaches fail_at, else counting. */
typedef struct Counter {
    void *thunk;
    BoxedFn boxed;
    void *desc;
    int64_t runs;
    int64_t fail_at;
} Counter;

static int64_t member(void *clo, const void *arg, void *out) {
    (void)arg;
    Counter *c = (Counter *)clo;
    c->runs++;
    if (c->runs == c->fail_at) {
        *(ErgoStr *)out = str_of((uint64_t)c->runs);
        return 1;
    }
    return 0;
}

static int64_t square(void *clo, const void *arg, void *out) {
    Counter *c = (Counter *)clo;
    int64_t x = *(const int64_t *)arg;
    c->runs++;
    if (x == c->fail_at) {
        *(ErgoStr *)out = str_of((uint64_t)x);
        return 1;
    }
    *(int64_t *)out = x * x;
    return 0;
}

/* FailFast: members run inline in order; the first failure closes the
   Set (a later Go is Closed and runs nothing) and every Wait gives it.
   Transform is f of each element in order, or the first failure. */
static void law_set_failfast(void) {
    for (int k = 0; k < 16; k++) {
        int64_t fail_at = (int64_t)(next_rand() % 6u);
        Counter c = {0, member, 0, 0, fail_at};
        void *s = ergo_set_new(&ergo_desc_string, 0, -1);
        int64_t ran = 0;
        for (int i = 0; i < 5; i++) {
            int64_t st = ergo_set_go(s, &c, 0u);
            ran += st == 0 ? 1 : 0;
            LAW("ClosedAfterFailure", k, st == ((fail_at >= 1 && i >= fail_at) ? 1 : 0));
        }
        LAW("MembersRanInline", k, c.runs == ran);
        for (int w = 0; w < 2; w++) {
            struct {
                int64_t st;
                ErgoStr e;
            } got = {0, {0, 0}};
            ergo_set_wait(&got, s, 8u);
            LAW("WaitGivesTheFailure", k, got.st == (fail_at >= 1 && fail_at <= 5 ? 1 : 0));
            if (got.st == 1) {
                LAW("TheFirstFailure", k, num_of(got.e) == (uint64_t)fail_at);
                str_drop(got.e);
            }
        }
        ergo_handle_drop(s);
        /* A Task runs at Go: its exit is the member's end, its value moved
           out once. */
        Counter m = {0, member, 0, 0, fail_at == 1 ? 1 : 0};
        void *tk = ergo_task_go(&m, &ergo_desc_int64, &ergo_desc_string, 0u, -1);
        struct {
            int64_t st;
            ErgoStr e;
        } ex = {0, {0, 0}};
        ergo_task_exit(&ex, tk, 8u);
        LAW("TaskRanAtGo", k, m.runs == 1 && ex.st == (fail_at == 1 ? 1 : 0));
        if (ex.st == 1) {
            LAW("TaskFailure", k, num_of(ex.e) == 1u);
            str_drop(ex.e);
        }
        ergo_handle_drop(tk);
        int64_t xs[5] = {1, 2, 3, 4, 5};
        ErgoSlice sl = ergo_slice_append((ErgoSlice){NULL, 0, 0}, &ergo_desc_int64, xs, 5);
        Counter f = {0, square, 0, 0, fail_at};
        struct {
            int64_t st;
            ErgoSlice s;
            ErgoStr e;
        } out;
        ergo_tasks_transform(&out, &ergo_desc_int64, &ergo_desc_int64, &sl, 2, &f, 8u, 32u, sizeof(ErgoStr), 0u, -1);
        if (fail_at >= 1 && fail_at <= 5) {
            LAW("TransformFails", k, out.st == 1 && num_of(out.e) == (uint64_t)fail_at && f.runs == fail_at);
            str_drop(out.e);
        } else {
            LAW("TransformMaps", k, out.st == 0 && out.s.len == 5 && ((int64_t *)out.s.ptr)[4] == 25);
            ergo_rc_drop(out.s.ptr, NULL);
        }
        ergo_rc_drop(sl.ptr, NULL);
    }
}

/* A closure that stops its own fiber while an Update runs it: REF-MASK
   keeps the stop unobserved until the Update's cleanup unmasks. */
typedef struct MaskClo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    int64_t *saw_stopping;
    int64_t *runs;
} MaskClo;

static int64_t masked_update(void *clo, const void *arg, void *out) {
    MaskClo *c = (MaskClo *)clo;
    (*c->runs)++;
    if (ergo_fiber_stopping()) {
        *c->saw_stopping = 1;
    }
    ergo_fiber_stop(ergo_fiber_self());
    if (ergo_fiber_stopping()) {
        *c->saw_stopping = 1;
    }
    *(int64_t *)out = *(const int64_t *)arg + 1;
    return 0;
}

static int64_t mask_runs;
static int64_t mask_saw_stopping;
static int64_t mask_stopped_after;
static int64_t mask_lock_free_after;
static int64_t mask_value_after;

static void law_ref_mask_main(void *arg) {
    (void)arg;
    int64_t z = 41;
    void *ref = ergo_ref_new(&ergo_desc_int64, &z);
    MaskClo c = {0, masked_update, 0, &mask_saw_stopping, &mask_runs};
    ergo_ref_update(ref, &c);
    mask_stopped_after = ergo_fiber_stopping() ? 1 : 0;
    mask_lock_free_after = ref_lock_free(ref);
    if (mask_lock_free_after) {
        ergo_ref_get(&mask_value_after, ref);
    }
    ergo_handle_drop(ref);
}

/* Update masks its callback against a stop and unmasks exactly once the
   cleanup has run: the callback observes stopping false while the stop is
   requested, the caller observes it true after, the lock is free and the
   value is stored. Skips in the standalone link without the scheduler. */
static void law_ref_mask(void) {
    if (ergo_sched_run == NULL || ergo_fiber_self == NULL || ergo_fiber_stop == NULL || ergo_fiber_stopping == NULL) {
        return;
    }
    mask_runs = 0;
    mask_saw_stopping = 0;
    mask_stopped_after = 0;
    mask_lock_free_after = 0;
    mask_value_after = 0;
    ErgoSchedConfig c;
    __builtin_memset(&c, 0, sizeof c);
    c.deterministic = true;
    c.seed = 1;
    LAW("RefMaskSchedRuns", 0, ergo_sched_run(&c, law_ref_mask_main, NULL, NULL) == 0);
    LAW("UpdateMaskRunsF", 0, mask_runs == 1);
    LAW("UpdateMaskHidesStop", 0, mask_saw_stopping == 0);
    LAW("UpdateUnmasksAfter", 0, mask_stopped_after == 1);
    LAW("UpdateMaskLockFree", 0, mask_lock_free_after == 1);
    LAW("UpdateMaskStoresValue", 0, mask_value_after == 42);
}

/* ---- A held Ref's line (testdata/tla/RefWait.tla) ---- */

enum { LINE_FIBERS = 6, LINE_OPS = 4, LINE_TOTAL = LINE_FIBERS * LINE_OPS };

/* One use of the Ref: what it is, its number, what it gave (a Get's value,
   a Modify's old one) and whether its function ran. */
typedef struct LineOp {
    uint64_t kind;
    int64_t x;
    uint64_t gives_way;
    int64_t got;
    int64_t ran;
} LineOp;

static void *line_ref;
static LineOp line_ops[LINE_TOTAL];
/* The uses in the order they reached the Ref. */
static LineOp *line_order[LINE_TOTAL];
static int line_reached;
static int line_ended;
static uint64_t line_before[LINE_TOTAL];

typedef struct LineClo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    LineOp *op;
} LineClo;

typedef struct IntPair {
    int64_t r;
    int64_t t;
} IntPair;

static void line_yield(uint64_t n) {
    for (uint64_t i = 0; i < n; i++) {
        ergo_yield();
    }
}

/* v -> 3v + x (kept small), giving way while the Ref is held. */
static int64_t line_next(LineOp *op, int64_t v) {
    line_yield(op->gives_way);
    op->ran++;
    return (v * 3 + op->x) % 1000003;
}

static int64_t line_update(void *clo, const void *arg, void *out) {
    *(int64_t *)out = line_next(((LineClo *)clo)->op, *(const int64_t *)arg);
    return 0;
}

static int64_t line_modify(void *clo, const void *arg, void *out) {
    int64_t v = *(const int64_t *)arg;
    IntPair p = {v, line_next(((LineClo *)clo)->op, v)};
    *(IntPair *)out = p;
    return 0;
}

static void line_fiber(void *arg) {
    int64_t me = (int64_t)(intptr_t)arg;
    for (int64_t i = me * LINE_OPS; i < (me + 1) * LINE_OPS; i++) {
        LineOp *op = &line_ops[i];
        line_yield(line_before[i]);
        /* One worker, and nothing gives way between this and the use. */
        line_order[line_reached++] = op;
        if (op->kind == 0u) {
            ergo_ref_get(&op->got, line_ref);
        } else if (op->kind == 1u) {
            ergo_ref_set(line_ref, &op->x);
        } else if (op->kind == 2u) {
            LineClo c = {0, line_update, 0, op};
            ergo_ref_update(line_ref, &c);
        } else {
            LineClo c = {0, line_modify, 0, op};
            ergo_ref_modify(&op->got, line_ref, &c, sizeof(int64_t), (uint64_t)__builtin_offsetof(IntPair, t), sizeof(IntPair));
        }
    }
    line_ended++;
}

static void line_main(void *arg) {
    (void)arg;
    ErgoFiber *f[LINE_FIBERS];
    for (int64_t i = 0; i < LINE_FIBERS; i++) {
        f[i] = ergo_spawn(line_fiber, (void *)(intptr_t)i);
    }
    /* A stop asks for the end of a fiber wherever it is: running, or in
       the line. */
    uint64_t stops = next_rand() % 4u;
    for (uint64_t i = 0; i < stops; i++) {
        line_yield(next_rand() % 6u);
        ergo_fiber_stop(f[next_rand() % LINE_FIBERS]);
    }
    for (int i = 0; i < LINE_FIBERS; i++) {
        (void)ergo_join(f[i]);
    }
}

/* The scheduler's report that every fiber is parked: here a use that no
   release woke. */
static void line_asleep(void) {
    OUT_LIT("FAIL law HeldRefWakesItsLine: every fiber is parked\n");
    ergo_sys_exit(1);
}

/* Fibers that use one Ref while its functions give way agree with the
   same uses run one after another in the order they reached the Ref: none
   is lost or cut, a stopped fiber's neither, and none goes ahead. */
static void law_ref_line(void) {
    if (ergo_sched_run == NULL || ergo_spawn == NULL) {
        return;
    }
    for (int k = 0; k < 64; k++) {
        int64_t model = (int64_t)(next_rand() % 1000u);
        line_ref = ergo_ref_new(&ergo_desc_int64, &model);
        line_reached = 0;
        line_ended = 0;
        for (int i = 0; i < LINE_TOTAL; i++) {
            LineOp op = {next_rand() % 4u, (int64_t)(next_rand() % 1000u), next_rand() % 5u, -1, 0};
            line_ops[i] = op;
            line_before[i] = next_rand() % 3u;
        }
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.workers = 1u;
        c.fake_reactor = true;
        c.all_asleep = line_asleep;
        LAW("HeldRefSchedRuns", k, ergo_sched_run(&c, line_main, NULL, NULL) == 0);
        LAW("HeldRefEndsEveryUse", k, line_ended == LINE_FIBERS && line_reached == LINE_TOTAL);
        for (int i = 0; i < LINE_TOTAL; i++) {
            LineOp *op = line_order[i];
            LAW("HeldRefRunsEachUseOnce", k, op->ran == (op->kind >= 2u ? 1 : 0));
            if (op->kind == 0u || op->kind == 3u) {
                LAW("HeldRefServesInArrivalOrder", k, op->got == model);
            }
            if (op->kind == 1u) {
                model = op->x;
            } else if (op->kind >= 2u) {
                model = (model * 3 + op->x) % 1000003;
            }
        }
        int64_t last = -1;
        ergo_ref_get(&last, line_ref);
        LAW("HeldRefKeepsEveryWrite", k, last == model);
        LAW("HeldRefIsFreeAtTheEnd", k, ref_lock_free(line_ref));
        ergo_handle_drop(line_ref);
    }
}

/* A task whose Update's function defects. */
static int64_t defecting_update(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    static const char text[] = "panic: in the held function\n";
    ergo_exit_defect((const uint8_t *)text, (int64_t)(sizeof(text) - 1u));
}

static int64_t defecting_task(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    Clo up = {0, defecting_update, 0};
    ergo_ref_update(((LineClo *)clo)->op, &up);
    return 0;
}

/* A defect in an Update's function poisons the Ref and releases it. */
static void law_ref_defect(void) {
    int64_t z = 1;
    void *ref = ergo_ref_new(&ergo_desc_int64, &z);
    LineClo body = {0, defecting_task, 0, (LineOp *)ref};
    void *tk = ergo_task_go(&body, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    int64_t ex[2] = {0, 0};
    ergo_task_exit_contained(ex, tk, 8u);
    LAW("DefectEndsTheTask", 0, ex[0] == 2);
    LAW("DefectPoisonsTheRef", 0, ((RefProbe *)ref)->poisoned == 1u);
    LAW("DefectReleasesTheRef", 0, ref_lock_free(ref));
    ergo_handle_drop(tk);
    ergo_handle_drop(ref);
}

/* Inline vs heap-fallback pair laws for ergo_ref_modify:
   - pairs up to 1024 B (including the exact 1024 B boundary and nested
     Modify of a second Ref) perform 0 heap allocations;
   - pairs above 1024 B fall back to ergo_alloc, preserve every byte and
     counted reference, and free the heap block on return;
   - a defect raised inside the closure poisons and releases the Ref and
     leaves live_blocks unchanged on both inline and heap-fallback paths. */
typedef struct Big512 {
    uint64_t w[64];
} Big512;

typedef struct Pair1024 {
    Big512 r;
    Big512 t;
} Pair1024;

_Static_assert(sizeof(Pair1024) == 1024u, "Pair1024 must match ERGO_REF_MODIFY_INLINE_MAX");

static const ErgoTypeDesc desc_big512 = {901u, (uint32_t)sizeof(Big512), 8u, 0u, 0u, NULL, NULL, NULL, NULL};

typedef struct Big768 {
    uint64_t w[96];
} Big768;

typedef struct Pair1536 {
    Big768 r;
    Big768 t;
} Pair1536;

_Static_assert(sizeof(Pair1536) == 1536u, "Pair1536 must exceed ERGO_REF_MODIFY_INLINE_MAX");

static const ErgoTypeDesc desc_big768 = {902u, (uint32_t)sizeof(Big768), 8u, 0u, 0u, NULL, NULL, NULL, NULL};

typedef struct LargeStrRet {
    uint64_t w[130];
    ErgoStr s;
} LargeStrRet;

typedef struct LargeStrPair {
    LargeStrRet r;
    ErgoStr t;
} LargeStrPair;

_Static_assert(sizeof(LargeStrPair) > 1024u, "LargeStrPair must exceed ERGO_REF_MODIFY_INLINE_MAX");

static int64_t inline_int_modify(void *clo, const void *arg, void *out) {
    (void)clo;
    int64_t v = *(const int64_t *)arg;
    IntPair p = {v * 2, v + 3};
    *(IntPair *)out = p;
    return 0;
}

static int64_t boundary_512_modify(void *clo, const void *arg, void *out) {
    (void)clo;
    const Big512 *in = (const Big512 *)arg;
    Pair1024 *p = (Pair1024 *)out;
    for (uint64_t i = 0u; i < 64u; i++) {
        p->r.w[i] = in->w[i] ^ 0xA5A5A5A5u;
        p->t.w[i] = in->w[i] + 13u;
    }
    return 0;
}

typedef struct NestedClo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    void *inner_ref;
    int64_t inner_got;
} NestedClo;

static int64_t nested_outer_modify(void *clo, const void *arg, void *out) {
    NestedClo *nc = (NestedClo *)clo;
    const Big512 *in = (const Big512 *)arg;
    Pair1024 *p = (Pair1024 *)out;
    Clo inner = {0, inline_int_modify, 0};
    ergo_ref_modify(&nc->inner_got, nc->inner_ref, &inner, sizeof(int64_t), (uint64_t)__builtin_offsetof(IntPair, t), sizeof(IntPair));
    for (uint64_t i = 0u; i < 64u; i++) {
        p->r.w[i] = in->w[i] + (uint64_t)nc->inner_got;
        p->t.w[i] = in->w[i] + 100u;
    }
    return 0;
}

static int64_t large_768_modify(void *clo, const void *arg, void *out) {
    (void)clo;
    const Big768 *in = (const Big768 *)arg;
    Pair1536 *p = (Pair1536 *)out;
    for (uint64_t i = 0u; i < 96u; i++) {
        p->r.w[i] = in->w[i] ^ 0x5A5A5A5Au;
        p->t.w[i] = in->w[i] + 29u;
    }
    return 0;
}

static int64_t large_str_modify(void *clo, const void *arg, void *out) {
    (void)clo;
    ErgoStr old = *(const ErgoStr *)arg;
    uint64_t n = num_of(old);
    LargeStrPair *p = (LargeStrPair *)out;
    for (uint64_t i = 0u; i < 130u; i++) {
        p->r.w[i] = n + i;
    }
    p->r.s = old;
    p->t = str_of(n + 5u);
    return 0;
}

static int64_t defecting_modify(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    static const char text[] = "panic: in modify\n";
    ergo_exit_defect((const uint8_t *)text, (int64_t)(sizeof(text) - 1u));
}

static int64_t defecting_inline_modify_task(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    Clo md = {0, defecting_modify, 0};
    int64_t got = 0;
    ergo_ref_modify(&got, ((LineClo *)clo)->op, &md, sizeof(int64_t), (uint64_t)__builtin_offsetof(IntPair, t), sizeof(IntPair));
    return 0;
}

static int64_t defecting_large_modify_task(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    Clo md = {0, defecting_modify, 0};
    Big768 got;
    __builtin_memset(&got, 0, sizeof(got));
    ergo_ref_modify(&got, ((LineClo *)clo)->op, &md, sizeof(Big768), (uint64_t)__builtin_offsetof(Pair1536, t), sizeof(Pair1536));
    return 0;
}

static void law_ref_modify_inline(void) {
    /* 1. Small inline pair (16 B): 0 heap allocations over 100 calls. */
    int64_t z = 7;
    void *rsmall = ergo_ref_new(&ergo_desc_int64, &z);
    Clo sm = {0, inline_int_modify, 0};
    ErgoAllocStats b0 = ergo_alloc_stats();
    for (int i = 0; i < 100; i++) {
        int64_t got = -1;
        ergo_ref_modify(&got, rsmall, &sm, sizeof(int64_t), (uint64_t)__builtin_offsetof(IntPair, t), sizeof(IntPair));
        LAW("ModifyInlineGivesR", i, got == (7 + i * 3) * 2);
        LAW("ModifyInlineReleasesLock", i, ref_lock_free(rsmall));
    }
    ErgoAllocStats a0 = ergo_alloc_stats();
    LAW("ModifyInlineAllocatesNothing", 0, a0.allocs == b0.allocs && a0.live_blocks == b0.live_blocks);
    int64_t final_small = 0;
    ergo_ref_get(&final_small, rsmall);
    LAW("ModifyInlineStoresT", 0, final_small == 7 + 100 * 3);
    ergo_handle_drop(rsmall);

    /* 2. Exact 1024 B inline boundary: 0 heap allocations, every word preserved. */
    Big512 init512;
    for (uint64_t i = 0u; i < 64u; i++) {
        init512.w[i] = 0x2000u + i;
    }
    void *r512 = ergo_ref_new(&desc_big512, &init512);
    Clo bd = {0, boundary_512_modify, 0};
    Big512 out512;
    __builtin_memset(&out512, 0, sizeof(out512));
    ErgoAllocStats b1 = ergo_alloc_stats();
    ergo_ref_modify(&out512, r512, &bd, sizeof(Big512), (uint64_t)__builtin_offsetof(Pair1024, t), sizeof(Pair1024));
    ErgoAllocStats a1 = ergo_alloc_stats();
    LAW("ModifyInlineBoundaryAllocatesNothing", 0, a1.allocs == b1.allocs && a1.live_blocks == b1.live_blocks);
    LAW("ModifyInlineBoundaryReleasesLock", 0, ref_lock_free(r512));
    Big512 stored512;
    ergo_ref_get(&stored512, r512);
    for (uint64_t i = 0u; i < 64u; i++) {
        LAW("ModifyInlineBoundaryGivesR", i, out512.w[i] == ((0x2000u + i) ^ 0xA5A5A5A5u));
        LAW("ModifyInlineBoundaryStoresT", i, stored512.w[i] == (0x2000u + i) + 13u);
    }

    /* 3. Nested Modify of a second Ref inside a 1024 B Modify: 0 allocs, no clobbering. */
    int64_t iz = 11;
    void *rinner = ergo_ref_new(&ergo_desc_int64, &iz);
    NestedClo nc = {0, nested_outer_modify, 0, rinner, -1};
    Big512 nested_out;
    __builtin_memset(&nested_out, 0, sizeof(nested_out));
    ErgoAllocStats b2 = ergo_alloc_stats();
    ergo_ref_modify(&nested_out, r512, &nc, sizeof(Big512), (uint64_t)__builtin_offsetof(Pair1024, t), sizeof(Pair1024));
    ErgoAllocStats a2 = ergo_alloc_stats();
    LAW("ModifyNestedInlineAllocatesNothing", 0, a2.allocs == b2.allocs && a2.live_blocks == b2.live_blocks);
    LAW("ModifyNestedInnerGivesR", 0, nc.inner_got == 22);
    int64_t inner_stored = 0;
    ergo_ref_get(&inner_stored, rinner);
    LAW("ModifyNestedInnerStoresT", 0, inner_stored == 14);
    Big512 nested_stored;
    ergo_ref_get(&nested_stored, r512);
    for (uint64_t i = 0u; i < 64u; i++) {
        uint64_t prev = (0x2000u + i) + 13u;
        LAW("ModifyNestedOuterGivesR", i, nested_out.w[i] == prev + 22u);
        LAW("ModifyNestedOuterStoresT", i, nested_stored.w[i] == prev + 100u);
    }
    ergo_handle_drop(rinner);
    ergo_handle_drop(r512);

    /* 4. Large pair > 1024 B (1536 B): falls back to heap, copies all words, frees block. */
    Big768 init768;
    for (uint64_t i = 0u; i < 96u; i++) {
        init768.w[i] = 0x4000u + i;
    }
    void *r768 = ergo_ref_new(&desc_big768, &init768);
    Clo lg = {0, large_768_modify, 0};
    Big768 out768;
    __builtin_memset(&out768, 0, sizeof(out768));
    ErgoAllocStats b3 = ergo_alloc_stats();
    ergo_ref_modify(&out768, r768, &lg, sizeof(Big768), (uint64_t)__builtin_offsetof(Pair1536, t), sizeof(Pair1536));
    ErgoAllocStats a3 = ergo_alloc_stats();
    LAW("ModifyLargePairUsesHeap", 0, a3.allocs == b3.allocs + 1u);
    LAW("ModifyLargePairFreesHeapBlock", 0, a3.live_blocks == b3.live_blocks);
    LAW("ModifyLargePairReleasesLock", 0, ref_lock_free(r768));
    Big768 stored768;
    ergo_ref_get(&stored768, r768);
    for (uint64_t i = 0u; i < 96u; i++) {
        LAW("ModifyLargePairGivesR", i, out768.w[i] == ((0x4000u + i) ^ 0x5A5A5A5Au));
        LAW("ModifyLargePairStoresT", i, stored768.w[i] == (0x4000u + i) + 29u);
    }
    ergo_handle_drop(r768);

    /* 5. Large pair > 1024 B with counted ErgoStr: RC sharing/drop and 0 leaks. */
    ErgoAllocStats b4 = ergo_alloc_stats();
    ErgoStr s0 = str_of(1234u);
    void *rstr = ergo_ref_new(&ergo_desc_string, &s0);
    str_drop(s0);
    Clo lgs = {0, large_str_modify, 0};
    LargeStrRet lret;
    __builtin_memset(&lret, 0, sizeof(lret));
    ergo_ref_modify(&lret, rstr, &lgs, sizeof(LargeStrRet), (uint64_t)__builtin_offsetof(LargeStrPair, t), sizeof(LargeStrPair));
    LAW("ModifyLargeStrGivesR", 0, num_of(lret.s) == 1234u);
    for (uint64_t i = 0u; i < 130u; i++) {
        LAW("ModifyLargeStrGivesWords", i, lret.w[i] == 1234u + i);
    }
    ErgoStr sgot;
    ergo_ref_get(&sgot, rstr);
    LAW("ModifyLargeStrStoresT", 0, num_of(sgot) == 1239u);
    str_drop(lret.s);
    str_drop(sgot);
    ergo_handle_drop(rstr);
    ErgoAllocStats a4 = ergo_alloc_stats();
    LAW("ModifyLargeStrLeaksNothing", 0, a4.live_blocks == b4.live_blocks);

    /* 6. Defect inside inline Modify: poisons, releases, does not free stack buffer, 0 leaks. */
    ErgoAllocStats b5 = ergo_alloc_stats();
    int64_t di = 1;
    void *rdi = ergo_ref_new(&ergo_desc_int64, &di);
    LineClo body_di = {0, defecting_inline_modify_task, 0, (LineOp *)rdi};
    void *tk_di = ergo_task_go(&body_di, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    int64_t ex_di[2] = {0, 0};
    ergo_task_exit_contained(ex_di, tk_di, 8u);
    LAW("ModifyInlineDefectEndsTask", 0, ex_di[0] == 2);
    LAW("ModifyInlineDefectPoisonsRef", 0, ((RefProbe *)rdi)->poisoned == 1u);
    LAW("ModifyInlineDefectReleasesRef", 0, ref_lock_free(rdi));
    ergo_handle_drop(tk_di);
    ergo_handle_drop(rdi);
    ErgoAllocStats a5 = ergo_alloc_stats();
    LAW("ModifyInlineDefectLeaksNothing", 0, a5.live_blocks == b5.live_blocks);

    /* 7. Defect inside large heap-fallback Modify: poisons, releases, frees heap_pair on unwind. */
    ErgoAllocStats b6 = ergo_alloc_stats();
    void *rdl = ergo_ref_new(&desc_big768, &init768);
    LineClo body_dl = {0, defecting_large_modify_task, 0, (LineOp *)rdl};
    void *tk_dl = ergo_task_go(&body_dl, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    int64_t ex_dl[2] = {0, 0};
    ergo_task_exit_contained(ex_dl, tk_dl, 8u);
    LAW("ModifyLargeDefectEndsTask", 0, ex_dl[0] == 2);
    LAW("ModifyLargeDefectPoisonsRef", 0, ((RefProbe *)rdl)->poisoned == 1u);
    LAW("ModifyLargeDefectReleasesRef", 0, ref_lock_free(rdl));
    ergo_handle_drop(tk_dl);
    ergo_handle_drop(rdl);
    ErgoAllocStats a6 = ergo_alloc_stats();
    LAW("ModifyLargeDefectFreesHeapPair", 0, a6.live_blocks == b6.live_blocks);
}

/* No fiber runs this caller, so no other use of the Ref can be under way
   and the holder it finds is itself. As in Go, an Update inside the Ref's
   own Update ends the run with Go's deadlock line, and a Get there raises
   the poison defect; status 2 both. In a child process, whose standard
   error is a pipe. */
#if defined(__x86_64__) && defined(__linux__)
enum { SYS_X_READ = 0, SYS_X_CLOSE = 3, SYS_X_DUP2 = 33, SYS_X_FORK = 57, SYS_X_WAIT4 = 61, SYS_X_PIPE2 = 293 };

static int64_t self_update(void *clo, const void *arg, void *out) {
    ergo_ref_update(((LineClo *)clo)->op, clo);
    *(int64_t *)out = *(const int64_t *)arg;
    return 0;
}

static int64_t self_get(void *clo, const void *arg, void *out) {
    (void)arg;
    ergo_ref_get(out, ((LineClo *)clo)->op);
    return 0;
}

/* Runs an Update with f in a child: 1 when the child ends with status 2
   and its standard error starts with want. */
static int self_use_says(int64_t (*f)(void *, const void *, void *), const char *want, int64_t len) {
    int32_t p[2] = {-1, -1};
    if (ergo_sys_call6(SYS_X_PIPE2, (int64_t)(intptr_t)p, 0, 0, 0, 0, 0) != 0) {
        return 0;
    }
    int64_t pid = ergo_sys_call6(SYS_X_FORK, 0, 0, 0, 0, 0, 0);
    if (pid == 0) {
        (void)ergo_sys_call6(SYS_X_DUP2, p[1], 2, 0, 0, 0, 0);
        int64_t z = 1;
        void *ref = ergo_ref_new(&ergo_desc_int64, &z);
        LineClo c = {0, f, 0, (LineOp *)ref};
        ergo_ref_update(ref, &c);
        ergo_sys_exit(0);
    }
    (void)ergo_sys_call6(SYS_X_CLOSE, p[1], 0, 0, 0, 0, 0);
    char b[512];
    int64_t n = 0;
    for (;;) {
        int64_t got = ergo_sys_call6(SYS_X_READ, p[0], (int64_t)(intptr_t)(b + n), (int64_t)sizeof b - n, 0, 0, 0);
        if (got <= 0) {
            break;
        }
        n += got;
    }
    (void)ergo_sys_call6(SYS_X_CLOSE, p[0], 0, 0, 0, 0, 0);
    int32_t st = -1;
    if (pid <= 0 || ergo_sys_call6(SYS_X_WAIT4, pid, (int64_t)(intptr_t)&st, 0, 0, 0, 0) != pid) {
        return 0;
    }
    return (st & 0x7f) == 0 && ((st >> 8) & 0xff) == 2 && n >= len && __builtin_memcmp(b, want, (size_t)len) == 0;
}

static void law_ref_self(void) {
    static const char dead[] = "fatal error: all goroutines are asleep - deadlock!\n";
    static const char poison[] = "panic: sync.Ref is poisoned: ";
    LAW("SelfUpdateEndsWithGosDeadlockLine", 0, self_use_says(self_update, dead, (int64_t)(sizeof dead - 1u)));
    LAW("SelfGetRaisesThePoison", 0, self_use_says(self_get, poison, (int64_t)(sizeof poison - 1u)));
}
#else
static void law_ref_self(void) {}
#endif

int main(void) {
    law_ref_model();
    law_ref_self();
    law_ref_mask();
    law_ref_line();
    law_ref_defect();
    law_ref_modify_inline();
    law_set_failfast();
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
