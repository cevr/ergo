/* ergo_slots_test.c: freestanding laws of ergo_slots.c's columnar
   typed-slot handle (sequential ids, LIFO reuse across types, cross-type
   Set, IEEE float equality, zero steady-state allocations, balanced RC)
   and ui's step trace hooks (ERGO_TRACE JSONL step lines). Run by
   slots_test.ergo's SlotsColumnsBalanceRCAndZeroSteadyAllocs, linked with
   every Freestanding() object and free_start.c, no libc. */

#include "ergo_rt.h"
#include "ergo_os.h"

void *ergo_slots_new(void);
int64_t ergo_slots_put(void *h, const ErgoTypeDesc *desc, const void *a);
bool ergo_slots_same(void *h, const ErgoTypeDesc *desc, int64_t slot, const void *a);
void ergo_slots_set(void *h, const ErgoTypeDesc *desc, int64_t slot, const void *a);
bool ergo_slots_has(void *h, const ErgoTypeDesc *desc, int64_t slot);
void ergo_slots_at(void *out, void *h, const ErgoTypeDesc *desc, int64_t slot);
void ergo_slots_free(void *h, int64_t slot);
int64_t ergo_slots_held(void *h);
void ergo_slots_drop_payload(void *h);
bool ergo_ui_traced(void);
void ergo_ui_trace_step(ErgoStr line);
extern const ErgoTypeDesc ergo_desc_float32;

static int g_failures = 0;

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
            OUT_LIT("\n");                                  \
            g_failures++;                                   \
            return;                                         \
        }                                                   \
    } while (0)

static ErgoStr str_lit(const char *p, int64_t n) {
    uint8_t *q = (uint8_t *)ergo_rc_alloc((uint64_t)(n == 0 ? 1 : n), 0u, 0u);
    if (q == NULL) {
        ergo_sys_exit(2);
    }
    if (n > 0) {
        __builtin_memcpy(q, p, (size_t)n);
    }
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

static void str_drop(ErgoStr s) { ergo_desc_drop(&ergo_desc_string, &s); }

/* A mounted record with a counted string and a counted slice. */
typedef struct SlotsTestRec {
    ErgoStr name;
    ErgoSlice xs;
    int64_t tag;
} SlotsTestRec;

_Static_assert(sizeof(SlotsTestRec) == 48, "SlotsTestRec layout");
_Static_assert(offsetof(SlotsTestRec, xs) == 16, "SlotsTestRec.xs offset");
_Static_assert(offsetof(SlotsTestRec, tag) == 40, "SlotsTestRec.tag offset");

static const ErgoTypeRef slots_test_rec_refs[2] = {
    {0u, ERGO_REF_CELL, NULL},
    {16u, ERGO_REF_ELEMS, &ergo_desc_int64},
};
static const ErgoTypeDesc slots_test_rec_desc = {
    900u, 48u, 8u, 2u, 0u, slots_test_rec_refs, NULL, NULL, NULL,
};

static SlotsTestRec make_rec(uint64_t v) {
    SlotsTestRec r;
    r.name = str_lit("rec", 3);
    int64_t vals[2] = {(int64_t)v, (int64_t)(v + 7u)};
    r.xs = ergo_slice_append((ErgoSlice){NULL, 0, 0}, &ergo_desc_int64, vals, 2);
    r.tag = (int64_t)v;
    return r;
}

static void rec_drop(SlotsTestRec *r) { ergo_desc_drop(&slots_test_rec_desc, r); }

static void law_slots_model(void) {
    void *h = ergo_slots_new();
    LAW("new", 0, h != NULL);
    int64_t a = 10;
    int64_t b = 20;
    LAW("put0", 0, ergo_slots_put(h, &ergo_desc_int64, &a) == 0);
    LAW("put1", 1, ergo_slots_put(h, &ergo_desc_int64, &b) == 1);
    ErgoStr alpha = str_lit("alpha", 5);
    LAW("put2", 2, ergo_slots_put(h, &ergo_desc_string, &alpha) == 2);
    LAW("held3", 0, ergo_slots_held(h) == 3);
    LAW("same10", 0, ergo_slots_same(h, &ergo_desc_int64, 0, &a));
    int64_t a2 = 11;
    LAW("same11", 0, !ergo_slots_same(h, &ergo_desc_int64, 0, &a2));
    LAW("samewrongtype", 0, !ergo_slots_same(h, &ergo_desc_string, 0, &alpha));
    LAW("has0int", 0, ergo_slots_has(h, &ergo_desc_int64, 0));
    LAW("has0str", 0, !ergo_slots_has(h, &ergo_desc_string, 0));
    LAW("has2str", 0, ergo_slots_has(h, &ergo_desc_string, 2));
    LAW("hasneg", 0, !ergo_slots_has(h, &ergo_desc_int64, -1));
    LAW("hasbig", 0, !ergo_slots_has(h, &ergo_desc_int64, 3));
    int64_t got_i = 99;
    ergo_slots_at(&got_i, h, &ergo_desc_int64, 0);
    LAW("at0", 0, got_i == 10);
    ErgoStr got_s = {0, 0};
    ergo_slots_at(&got_s, h, &ergo_desc_string, 2);
    LAW("at2", 0, got_s.ptr != NULL && got_s.len == 5 && __builtin_memcmp(got_s.ptr, "alpha", 5) == 0);
    str_drop(got_s);
    ErgoStr zero_s = {0, 0};
    ergo_slots_at(&zero_s, h, &ergo_desc_string, 0);
    LAW("atmismatch", 0, zero_s.ptr == NULL && zero_s.len == 0);
    int64_t zero_i = 77;
    ergo_slots_at(&zero_i, h, &ergo_desc_int64, 99);
    LAW("atrange", 0, zero_i == 0);
    LAW("samerange", 0, !ergo_slots_same(h, &ergo_desc_int64, 99, &a));

    ergo_slots_free(h, 1);
    LAW("held2", 0, ergo_slots_held(h) == 2);
    ergo_slots_free(h, 2);
    LAW("held1", 0, ergo_slots_held(h) == 1);
    ErgoStr beta = str_lit("beta", 4);
    LAW("reuse2", 0, ergo_slots_put(h, &ergo_desc_string, &beta) == 2);
    LAW("reuse1", 0, ergo_slots_put(h, &ergo_desc_int64, &b) == 1);
    LAW("held3b", 0, ergo_slots_held(h) == 3);

    ErgoStr gamma = str_lit("gamma", 5);
    ergo_slots_set(h, &ergo_desc_string, 1, &gamma);
    LAW("setintstr_has_int", 0, !ergo_slots_has(h, &ergo_desc_int64, 1));
    LAW("setintstr_has_str", 0, ergo_slots_has(h, &ergo_desc_string, 1));
    LAW("setintstr_held", 0, ergo_slots_held(h) == 3);
    int64_t int_after = 55;
    ergo_slots_at(&int_after, h, &ergo_desc_int64, 1);
    LAW("setintstr_at_int_zero", 0, int_after == 0);
    ErgoStr str_got = {0, 0};
    ergo_slots_at(&str_got, h, &ergo_desc_string, 1);
    LAW("setintstr_at_str", 0, str_got.ptr != NULL && str_got.len == 5 && __builtin_memcmp(str_got.ptr, "gamma", 5) == 0);
    str_drop(str_got);
    int64_t c = 40;
    ergo_slots_set(h, &ergo_desc_int64, 1, &c);
    LAW("setstrint_has", 0, !ergo_slots_has(h, &ergo_desc_string, 1) && ergo_slots_has(h, &ergo_desc_int64, 1));
    LAW("setstrint_held", 0, ergo_slots_held(h) == 3);
    ergo_slots_at(&int_after, h, &ergo_desc_int64, 1);
    LAW("setstrint_at", 0, int_after == 40);
    zero_s.ptr = NULL;
    zero_s.len = 0;
    ergo_slots_at(&zero_s, h, &ergo_desc_string, 1);
    LAW("setstrint_at_str_zero", 0, zero_s.ptr == NULL && zero_s.len == 0);
    int64_t d = 41;
    ergo_slots_set(h, &ergo_desc_int64, 1, &d);
    LAW("setinplace", 0, ergo_slots_same(h, &ergo_desc_int64, 1, &d) && !ergo_slots_same(h, &ergo_desc_int64, 1, &c));

    uint64_t nan_bits = 0x7ff8000000000000ull;
    uint64_t nz_bits = 0x8000000000000000ull;
    double dnan = 0.0;
    double dnz = 0.0;
    double dpz = 0.0;
    __builtin_memcpy(&dnan, &nan_bits, 8u);
    __builtin_memcpy(&dnz, &nz_bits, 8u);
    LAW("f64eqnan", 0, !ergo_desc_equal(&ergo_desc_float64, &dnan, &dnan));
    LAW("f64eqz", 0, ergo_desc_equal(&ergo_desc_float64, &dnz, &dpz));
    LAW("f64hashz", 0, ergo_desc_hash(&ergo_desc_float64, &dnz, 7u) == ergo_desc_hash(&ergo_desc_float64, &dpz, 7u));
    LAW("putnan", 0, ergo_slots_put(h, &ergo_desc_float64, &dnan) == 3);
    LAW("samenan", 0, !ergo_slots_same(h, &ergo_desc_float64, 3, &dnan));
    ergo_slots_set(h, &ergo_desc_float64, 3, &dnz);
    LAW("samenegpos", 0, ergo_slots_same(h, &ergo_desc_float64, 3, &dpz));
    ergo_slots_set(h, &ergo_desc_float64, 3, &dpz);
    LAW("sameposneg", 0, ergo_slots_same(h, &ergo_desc_float64, 3, &dnz));

    uint32_t fnan_bits = 0x7fc00000u;
    uint32_t fnz_bits = 0x80000000u;
    float fnan = 0.0f;
    float fnz = 0.0f;
    float fpz = 0.0f;
    __builtin_memcpy(&fnan, &fnan_bits, 4u);
    __builtin_memcpy(&fnz, &fnz_bits, 4u);
    LAW("f32id", 0, ergo_desc_float32.id == 6u && ergo_desc_float32.size == 4u && ergo_desc_float32.align == 4u && ergo_desc_float32.nrefs == 0u);
    LAW("f32nan", 0, !ergo_desc_equal(&ergo_desc_float32, &fnan, &fnan));
    LAW("f32z", 0, ergo_desc_equal(&ergo_desc_float32, &fnz, &fpz));
    LAW("f32hashz", 0, ergo_desc_hash(&ergo_desc_float32, &fnz, 9u) == ergo_desc_hash(&ergo_desc_float32, &fpz, 9u));

    ergo_handle_drop(h);
    str_drop(alpha);
    str_drop(beta);
    str_drop(gamma);
}

static void law_slots_columns_alloc(void) {
    enum { N = 200 };
    void *h = ergo_slots_new();
    LAW("new", 0, h != NULL);
    SlotsTestRec *recs = (SlotsTestRec *)ergo_alloc(sizeof(SlotsTestRec) * (size_t)N);
    if (recs == NULL) {
        ergo_sys_exit(2);
    }
    for (int i = 0; i < N; i++) {
        recs[i] = make_rec((uint64_t)(i + 1));
        int64_t slot = ergo_slots_put(h, &slots_test_rec_desc, &recs[i]);
        LAW("putseq", i, slot == (int64_t)i);
    }
    LAW("heldN", 0, ergo_slots_held(h) == N);
    SlotsTestRec alt = make_rec(9999u);
    ErgoAllocStats before = ergo_alloc_stats();
    for (int i = 0; i < N; i++) {
        LAW("same", i, ergo_slots_same(h, &slots_test_rec_desc, i, &recs[i]));
        ergo_slots_set(h, &slots_test_rec_desc, i, &alt);
        LAW("samealt", i, ergo_slots_same(h, &slots_test_rec_desc, i, &alt));
        LAW("sameneq", i, !ergo_slots_same(h, &slots_test_rec_desc, i, &recs[i]));
        ergo_slots_set(h, &slots_test_rec_desc, i, &recs[i]);
        LAW("sameback", i, ergo_slots_same(h, &slots_test_rec_desc, i, &recs[i]));
        ergo_slots_free(h, i);
        LAW("heldfree", i, ergo_slots_held(h) == N - 1);
        int64_t reused = ergo_slots_put(h, &slots_test_rec_desc, &recs[i]);
        LAW("liforeuse", i, reused == (int64_t)i);
        LAW("heldback", i, ergo_slots_held(h) == N);
    }
    ErgoAllocStats after = ergo_alloc_stats();
    LAW("noallocs", 0, after.allocs == before.allocs);
    LAW("samelive", 0, after.live_blocks == before.live_blocks);
    ergo_handle_drop(h);
    for (int i = 0; i < N; i++) {
        rec_drop(&recs[i]);
    }
    rec_drop(&alt);
    ergo_free(recs);
    LAW("live0", 0, ergo_alloc_stats().live_blocks == 0u);
}

static void law_ui_trace(void) {
    const char *env = ergo_os_env("ERGO_TRACE");
    bool want = env != NULL && env[0] != '\0';
    bool on = ergo_ui_traced();
    LAW("traceenv", 0, on == want);
    LAW("tracecache", 0, ergo_ui_traced() == on);
    if (on) {
        ergo_ui_trace_step(ERGO_STR_LIT("step 1 TapOn \"add\""));
        ergo_ui_trace_step(ERGO_STR_LIT("step 2: a\\b\tc"));
    } else {
        ergo_ui_trace_step(ERGO_STR_LIT("not traced"));
    }
}

int main(void) {
    law_slots_model();
    law_slots_columns_alloc();
    law_ui_trace();
    ErgoAllocStats st = ergo_alloc_stats();
    if (st.live_blocks != 0u) {
        OUT_LIT("FAIL ergo_slots_test: blocks left live: ");
        out_u64(st.live_blocks);
        OUT_LIT("\n");
        g_failures++;
    }
    if (g_failures != 0) {
        OUT_LIT("ergo_slots_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_slots_test: all laws hold\n");
    return 0;
}
