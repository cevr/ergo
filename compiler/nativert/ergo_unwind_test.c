/* ergo_unwind_test.c: the laws of the freestanding table-driven frame
   unwinder and ErgoDefectCell (ergo_unwind.c). Multi-frame records at
   [fp - fp_off] drop in inner-to-outer order interleaved with per-frame
   LIFO cleanup callbacks; a cleanup that raises a secondary defect does
   not stop the remaining callbacks or drops; a >63-slot site resolves its
   live bitset through the shared pool; ergo_unwind_set/jump resumes a
   nested boundary inside a cleanup while the outer walk continues; and an
   ErgoDefectCell copies and deep-shares its die payload for has_type and
   as_type. Run freestanding by nativert's FreestandingCTests. */

#include "ergo_unwind.h"
#include "ergo_rt.h"

static int g_failures = 0;
static uint8_t g_log[128];
static int g_log_len = 0;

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

static void log_event(uint8_t ev) {
    if (g_log_len < (int)(sizeof(g_log) / sizeof(g_log[0]))) {
        g_log[g_log_len++] = ev;
    }
}

static void log_reset(void) {
    g_log_len = 0;
}

/* A handle cell whose payload logs its drop event when last released. */
typedef struct DropCell {
    ErgoDropFn fn;
    uintptr_t tag;
} DropCell;

static void log_drop_payload(void *p) {
    const DropCell *c = (const DropCell *)p;
    log_event((uint8_t)c->tag);
}

static void *make_handle(uint8_t tag) {
    DropCell *c = (DropCell *)ergo_rc_alloc(sizeof(DropCell), 0u, 0u);
    c->fn = log_drop_payload;
    c->tag = (uintptr_t)tag;
    return c;
}

#define FRAME_SLOTS 4
typedef struct TestFrame {
    uintptr_t slot[FRAME_SLOTS];
    uintptr_t fp[2];
} TestFrame;

_Static_assert(offsetof(TestFrame, fp) == FRAME_SLOTS * sizeof(uintptr_t),
               "TestFrame fp sits after its slots");

static void test_chain_link(TestFrame *frames, int n) {
    for (int i = 0; i < n; i++) {
        frames[i].fp[0] = (uintptr_t)&frames[i + 1].fp[0];
    }
    frames[n].fp[0] = 0u;
    frames[n].fp[1] = 0u;
}

typedef struct SimpleCbEnv {
    TestFrame *frame;
    uint8_t event;
    int saw_dead;
} SimpleCbEnv;

static ErgoDefectCell *cb_simple(void *env) {
    SimpleCbEnv *e = (SimpleCbEnv *)env;
    if (e->frame != NULL) {
        e->saw_dead = (e->frame->slot[0] == 0u);
    }
    log_event(e->event);
    return NULL;
}

/* ---- multi-frame drops and interleaved cleanups ---- */

static const ErgoDropSlot kMultiSlots[4] = {
    {32, ERGO_DROP_HANDLE, NULL},
    {32, ERGO_DROP_HANDLE, NULL},
    {32, ERGO_DROP_HANDLE, NULL},
    {32, ERGO_DROP_HANDLE, NULL}
};

static const ErgoUnwindFunc kMultiFuncs[4] = {
    {0x1000u, 0x1100u, 0u, 1u, 0u},
    {0x1100u, 0x1200u, 1u, 1u, 0u},
    {0x1200u, 0x1300u, 2u, 1u, 0u},
    {0x1300u, 0x1400u, 3u, 1u, 0u}
};

static const ErgoUnwindSite kMultiSites[4] = {
    {0x1010u, 1u},
    {0x1110u, 1u},
    {0x1210u, 1u},
    {0x1310u, 1u}
};

static const ErgoUnwindTable kMultiTable = {
    kMultiSlots, kMultiFuncs, kMultiSites, NULL, 4u, 4u, 4u, 0u
};

static void law_multiframe(void) {
    ErgoAllocStats base = ergo_alloc_stats();
    log_reset();
    ergo_unwind_register(&kMultiTable);
    TestFrame frames[5];
    __builtin_memset(frames, 0, sizeof(frames));
    frames[0].fp[1] = 0x1110u;
    frames[1].fp[1] = 0x1210u;
    frames[2].fp[1] = 0x1310u;
    frames[3].fp[1] = 0u;
    test_chain_link(frames, 4);
    for (int i = 0; i < 4; i++) {
        frames[i].slot[0] = (uintptr_t)make_handle((uint8_t)(0x20 + i));
    }
    SimpleCbEnv envs[4];
    ErgoUnwindCleanup cleanups[5];
    for (int i = 0; i < 4; i++) {
        envs[i].frame = &frames[i];
        envs[i].event = (uint8_t)(0x10 + i);
        envs[i].saw_dead = 0;
    }
    /* Oldest registration is the outer boundary; last is the inner frame
       that registered first in LIFO execution. */
    SimpleCbEnv benv;
    benv.frame = NULL;
    benv.event = 0x30u;
    benv.saw_dead = 0;
    cleanups[0].owner_fp = (uintptr_t)&frames[4].fp[0];
    cleanups[0].run = cb_simple;
    cleanups[0].env = &benv;
    for (int i = 1; i <= 4; i++) {
        int fi = 4 - i; /* i=1 -> frame3, i=4 -> frame0 */
        cleanups[i].owner_fp = (uintptr_t)&frames[fi].fp[0];
        cleanups[i].run = cb_simple;
        cleanups[i].env = &envs[fi];
    }
    int64_t len = 5;
    ErgoUnwindFrame boundary;
    __builtin_memset(&boundary, 0, sizeof(boundary));
    boundary.fp = (uintptr_t)&frames[4].fp[0];
    ergo_unwind_walk(&boundary, (uintptr_t)&frames[0].fp[0], 0x1010u,
                     cleanups, &len, NULL);
    const uint8_t want[9] = {0x10u, 0x20u, 0x11u, 0x21u, 0x12u, 0x22u, 0x13u, 0x23u, 0x30u};
    LAW("MultiFrameOrder", 0, len == 0);
    LAW("MultiFrameOrder", 1, g_log_len == 9);
    for (int i = 0; i < 9; i++) {
        LAW("MultiFrameOrder", (int64_t)(2 + i), g_log[i] == want[i]);
    }
    for (int i = 0; i < 4; i++) {
        LAW("MultiFrameSlotsZeroed", i, frames[i].slot[0] == 0u);
        LAW("MultiFrameCallbackSawLive", i, envs[i].saw_dead == 0);
    }
    LAW("MultiFrameBoundaryCb", 0, benv.saw_dead == 0);
    LAW("MultiFrameNoLeak", 0, ergo_alloc_stats().live_blocks == base.live_blocks);
}

/* ---- secondary defect inside a cleanup continues ---- */

typedef struct SecondaryCbEnv {
    TestFrame *frame;
    uint8_t event;
    int saw_dead;
} SecondaryCbEnv;

static ErgoDefectCell *cb_secondary(void *env) {
    SecondaryCbEnv *e = (SecondaryCbEnv *)env;
    e->saw_dead = (e->frame->slot[0] == 0u);
    log_event(e->event);
    return ergo_defect_cell_create("secondary", (int64_t)(sizeof("secondary") - 1u),
                                   "s.ergo:2:3", (int64_t)(sizeof("s.ergo:2:3") - 1u),
                                   "t.ergo:1:1", (int64_t)(sizeof("t.ergo:1:1") - 1u),
                                   0);
}

static void law_secondary_defect(void) {
    ErgoAllocStats base = ergo_alloc_stats();
    log_reset();
    ergo_unwind_register(&kMultiTable);
    TestFrame frames[3];
    __builtin_memset(frames, 0, sizeof(frames));
    frames[0].fp[1] = 0x1110u;
    frames[1].fp[1] = 0u;
    test_chain_link(frames, 2);
    frames[0].slot[0] = (uintptr_t)make_handle(0x20u);
    frames[1].slot[0] = (uintptr_t)make_handle(0x21u);
    SecondaryCbEnv senv;
    senv.frame = &frames[0];
    senv.event = 0x12u;
    senv.saw_dead = 0;
    SimpleCbEnv env1;
    env1.frame = &frames[1];
    env1.event = 0x11u;
    env1.saw_dead = 0;
    ErgoUnwindCleanup cleanups[3];
    cleanups[0].owner_fp = (uintptr_t)&frames[2].fp[0];
    cleanups[0].run = NULL;
    cleanups[0].env = NULL;
    cleanups[1].owner_fp = (uintptr_t)&frames[1].fp[0];
    cleanups[1].run = cb_simple;
    cleanups[1].env = &env1;
    cleanups[2].owner_fp = (uintptr_t)&frames[0].fp[0];
    cleanups[2].run = cb_secondary;
    cleanups[2].env = &senv;
    ErgoDefectCell *first = ergo_defect_cell_create(
        "first", (int64_t)(sizeof("first") - 1u),
        "a.ergo:1:2", (int64_t)(sizeof("a.ergo:1:2") - 1u),
        "m.ergo:3:4", (int64_t)(sizeof("m.ergo:3:4") - 1u), 0);
    int64_t len = 3;
    ErgoUnwindFrame boundary;
    __builtin_memset(&boundary, 0, sizeof(boundary));
    boundary.fp = (uintptr_t)&frames[2].fp[0];
    ergo_unwind_walk(&boundary, (uintptr_t)&frames[0].fp[0], 0x1010u,
                     cleanups, &len, &first);
    const uint8_t want[4] = {0x12u, 0x20u, 0x11u, 0x21u};
    LAW("SecondaryContinues", 0, len == 0);
    LAW("SecondaryContinues", 1, g_log_len == 4);
    for (int i = 0; i < 4; i++) {
        LAW("SecondaryContinues", (int64_t)(2 + i), g_log[i] == want[i]);
    }
    LAW("SecondaryCounts", 0, first != NULL);
    LAW("SecondaryCounts", 1, first->defect_count == 2);
    LAW("SecondaryCounts", 2, first->cause_count == 2);
    LAW("SecondaryCounts", 3, first->in_action == 0);
    LAW("SecondaryFirstPreserved", 0, first->msg_len == 5 &&
        __builtin_memcmp(first->msg, "first", 5u) == 0);
    LAW("SecondarySlotsZeroed", 0, frames[0].slot[0] == 0u && frames[1].slot[0] == 0u);
    LAW("SecondaryCallbackSawLive", 0, senv.saw_dead == 0 && env1.saw_dead == 0);
    ergo_defect_cell_drop(first);
    LAW("SecondaryNoLeak", 0, ergo_alloc_stats().live_blocks == base.live_blocks);
}

/* ---- nested boundary set/jump and inner walk ---- */

typedef struct InnerLawEnv InnerLawEnv;

typedef struct NestedCbEnv {
    TestFrame *frame;
    uint8_t event;
    int saw_dead;
    InnerLawEnv *inner;
} NestedCbEnv;

static const ErgoDropSlot kInnerSlots[1] = {{32, ERGO_DROP_HANDLE, NULL}};
static const ErgoUnwindFunc kInnerFuncs[1] = {{0x2000u, 0x2100u, 0u, 1u, 0u}};
static const ErgoUnwindSite kInnerSites[1] = {{0x2010u, 1u}};
static const ErgoUnwindTable kInnerTable = {
    kInnerSlots, kInnerFuncs, kInnerSites, NULL, 1u, 1u, 1u, 0u
};

struct InnerLawEnv {
    ErgoUnwindFrame boundary;
    TestFrame frames[2];
    ErgoUnwindCleanup cleanups[1];
    int64_t cleanup_len;
    SimpleCbEnv cb_env;
    ErgoDefectCell *first_defect;
    int set_calls;
    int resumed;
};

static ErgoDefectCell *cb_nested(void *env) {
    NestedCbEnv *e = (NestedCbEnv *)env;
    InnerLawEnv *in = e->inner;
    e->saw_dead = (e->frame->slot[0] == 0u);
    log_event(e->event);
    ErgoUnwindFrame here;
    int r = ergo_unwind_set(&here);
    if (r == 0) {
        in->set_calls++;
        log_event(0x51u);
        ergo_unwind_register(&kInnerTable);
        ergo_unwind_walk(&in->boundary, (uintptr_t)&in->frames[0].fp[0], 0x2010u,
                         in->cleanups, &in->cleanup_len, &in->first_defect);
        log_event(0x52u);
        ergo_unwind_jump(&here);
    }
    in->resumed = 1;
    log_event(0x54u);
    return NULL;
}

static void law_nested_boundary(void) {
    ErgoAllocStats base = ergo_alloc_stats();
    log_reset();
    ergo_unwind_register(&kMultiTable);
    TestFrame frames[3];
    __builtin_memset(frames, 0, sizeof(frames));
    frames[0].fp[1] = 0x1110u;
    frames[1].fp[1] = 0u;
    test_chain_link(frames, 2);
    frames[0].slot[0] = (uintptr_t)make_handle(0x20u);
    frames[1].slot[0] = (uintptr_t)make_handle(0x21u);
    InnerLawEnv inner;
    __builtin_memset(&inner, 0, sizeof(inner));
    inner.frames[0].fp[0] = (uintptr_t)&inner.frames[1].fp[0];
    inner.frames[0].fp[1] = 0u;
    inner.frames[1].fp[0] = 0u;
    inner.frames[1].fp[1] = 0u;
    inner.boundary.fp = (uintptr_t)&inner.frames[1].fp[0];
    inner.frames[0].slot[0] = (uintptr_t)make_handle(0x44u);
    inner.cb_env.frame = &inner.frames[0];
    inner.cb_env.event = 0x43u;
    inner.cb_env.saw_dead = 0;
    inner.cleanups[0].owner_fp = (uintptr_t)&inner.frames[0].fp[0];
    inner.cleanups[0].run = cb_simple;
    inner.cleanups[0].env = &inner.cb_env;
    inner.cleanup_len = 1;

    NestedCbEnv nenv;
    nenv.frame = &frames[0];
    nenv.event = 0x50u;
    nenv.saw_dead = 0;
    nenv.inner = &inner;
    SimpleCbEnv env1;
    env1.frame = &frames[1];
    env1.event = 0x11u;
    env1.saw_dead = 0;
    SimpleCbEnv envb;
    envb.frame = NULL;
    envb.event = 0x30u;
    envb.saw_dead = 0;
    ErgoUnwindCleanup cleanups[3];
    cleanups[0].owner_fp = (uintptr_t)&frames[2].fp[0];
    cleanups[0].run = cb_simple;
    cleanups[0].env = &envb;
    cleanups[1].owner_fp = (uintptr_t)&frames[1].fp[0];
    cleanups[1].run = cb_simple;
    cleanups[1].env = &env1;
    cleanups[2].owner_fp = (uintptr_t)&frames[0].fp[0];
    cleanups[2].run = cb_nested;
    cleanups[2].env = &nenv;
    int64_t len = 3;
    ErgoUnwindFrame boundary;
    __builtin_memset(&boundary, 0, sizeof(boundary));
    boundary.fp = (uintptr_t)&frames[2].fp[0];
    ergo_unwind_walk(&boundary, (uintptr_t)&frames[0].fp[0], 0x1010u,
                     cleanups, &len, &inner.first_defect);
    const uint8_t want[10] = {0x50u, 0x51u, 0x43u, 0x44u, 0x52u,
                              0x54u, 0x20u, 0x11u, 0x21u, 0x30u};
    LAW("NestedBoundaryResumes", 0, inner.set_calls == 1 && inner.resumed == 1);
    LAW("NestedBoundaryOrder", 0, len == 0);
    LAW("NestedBoundaryOrder", 1, g_log_len == 10);
    for (int i = 0; i < 10; i++) {
        LAW("NestedBoundaryOrder", (int64_t)(2 + i), g_log[i] == want[i]);
    }
    LAW("NestedBoundaryInnerWalk", 0, inner.cleanup_len == 0);
    LAW("NestedBoundaryInnerWalk", 1, inner.first_defect == NULL);
    LAW("NestedBoundaryInnerSlots", 0,
        inner.frames[0].slot[0] == 0u && frames[0].slot[0] == 0u &&
        frames[1].slot[0] == 0u);
    LAW("NestedBoundaryInnerCallbackSawLive", 0, inner.cb_env.saw_dead == 0 &&
        nenv.saw_dead == 0 && env1.saw_dead == 0);
    LAW("NestedBoundaryNoLeak", 0, ergo_alloc_stats().live_blocks == base.live_blocks);
}

/* ---- >63-slot bitvec pool lookup ---- */

#define MANY_SLOTS 70
typedef struct ManyFrame {
    uintptr_t slot[MANY_SLOTS];
    uintptr_t fp[2];
} ManyFrame;

typedef struct ManyChain {
    ManyFrame many;
    TestFrame boundary;
} ManyChain;

_Static_assert(offsetof(ManyFrame, fp) == MANY_SLOTS * sizeof(uintptr_t),
               "ManyFrame fp sits after its 70 slots");

static const ErgoUnwindFunc kManyFuncs[1] = {
    {0x3000u, 0x3100u, 0u, MANY_SLOTS, 0u}
};
static const ErgoUnwindSite kManySites[1] = {
    {0x3010u, (1ULL << 63) | 1ULL}
};
static const uint64_t kManyPool[3] = {
    0xdeadbeefULL,
    (1ULL << 0) | (1ULL << 7) | (1ULL << 63),
    (1ULL << 0) | (1ULL << 5)
};

static void law_wide_bitset(void) {
    ErgoAllocStats base = ergo_alloc_stats();
    log_reset();
    ErgoDropSlot slots[MANY_SLOTS];
    for (int i = 0; i < MANY_SLOTS; i++) {
        slots[i].fp_off = (int32_t)((int64_t)offsetof(ManyFrame, fp) - (int64_t)i * 8);
        slots[i].drop_kind = ERGO_DROP_HANDLE;
        slots[i].desc = NULL;
    }
    ErgoUnwindTable table = {
        slots, kManyFuncs, kManySites, kManyPool, MANY_SLOTS, 1u, 1u, 3u
    };
    ergo_unwind_register(&table);
    ManyChain chain;
    __builtin_memset(&chain, 0, sizeof(chain));
    chain.many.fp[0] = (uintptr_t)&chain.boundary.fp[0];
    chain.many.fp[1] = 0u;
    chain.boundary.fp[0] = 0u;
    chain.boundary.fp[1] = 0u;
    const int live_idx[5] = {0, 7, 63, 64, 69};
    for (int j = 0; j < 5; j++) {
        int i = live_idx[j];
        chain.many.slot[i] = (uintptr_t)make_handle((uint8_t)(0x60 + i));
    }
    chain.many.slot[1] = (uintptr_t)make_handle(0xEEu); /* not live */
    ErgoUnwindFrame boundary;
    __builtin_memset(&boundary, 0, sizeof(boundary));
    boundary.fp = (uintptr_t)&chain.boundary.fp[0];
    int64_t len = 0;
    ergo_unwind_walk(&boundary, (uintptr_t)&chain.many.fp[0], 0x3010u,
                     NULL, &len, NULL);
    LAW("WideBitsetPool", 0, g_log_len == 5);
    for (int j = 0; j < 5; j++) {
        LAW("WideBitsetPool", (int64_t)(1 + j), g_log[j] == (uint8_t)(0x60 + live_idx[j]));
    }
    for (int i = 0; i < MANY_SLOTS; i++) {
        if (i == 1) {
            LAW("WideBitsetSentinel", i, chain.many.slot[i] != 0u);
            continue;
        }
        int was_live = 0;
        for (int j = 0; j < 5; j++) {
            if (live_idx[j] == i) {
                was_live = 1;
            }
        }
        if (was_live) {
            LAW("WideBitsetSlotZeroed", i, chain.many.slot[i] == 0u);
        } else {
            LAW("WideBitsetSlotUntouched", i, chain.many.slot[i] == 0u);
        }
    }
    ergo_handle_drop((void *)chain.many.slot[1]);
    chain.many.slot[1] = 0u;
    LAW("WideBitsetNoLeak", 0, ergo_alloc_stats().live_blocks == base.live_blocks);
}

/* ---- ErgoDefectCell fields, payload copy/share and dup/drop ---- */

typedef struct TestPayload {
    ErgoStr label;
    int64_t code;
} TestPayload;

static const ErgoTypeRef kPayloadRefs[1] = {{0u, ERGO_REF_CELL, NULL}};
static const ErgoTypeDesc kPayloadDesc = {
    77u,
    (uint32_t)sizeof(TestPayload),
    (uint32_t)_Alignof(TestPayload),
    1u,
    0u,
    kPayloadRefs,
    NULL,
    NULL,
    NULL
};

static void law_defect_cell(void) {
    ErgoAllocStats base = ergo_alloc_stats();
    const char *key = "pkg.Payload";
    int64_t klen = (int64_t)(sizeof("pkg.Payload") - 1u);
    ErgoDefectCell *cell = ergo_defect_cell_create(
        "die text", (int64_t)(sizeof("die text") - 1u),
        "f.ergo:10:20", (int64_t)(sizeof("f.ergo:10:20") - 1u),
        "task.ergo:5:6", (int64_t)(sizeof("task.ergo:5:6") - 1u), 1);
    LAW("DefectCellCreate", 0, cell != NULL);
    LAW("DefectCellCreate", 1, cell->in_action == 1);
    LAW("DefectCellCreate", 2, cell->defect_count == 1 && cell->cause_count == 1);
    LAW("DefectCellCreate", 3, cell->occurrence != 0u);
    LAW("DefectCellText", 0, cell->msg_len == 8 &&
        __builtin_memcmp(cell->msg, "die text", 8u) == 0);
    LAW("DefectCellText", 1, cell->site_len == 12 &&
        __builtin_memcmp(cell->site, "f.ergo:10:20", 12u) == 0);
    LAW("DefectCellText", 2, cell->task_site_len == 13 &&
        __builtin_memcmp(cell->task_site, "task.ergo:5:6", 13u) == 0);
    ErgoDefectCell *later = ergo_defect_cell_create("later", 5, NULL, 0, NULL, 0, 0);
    LAW("DefectCellOccurrence", 0, later != NULL && later->occurrence > cell->occurrence);
    ergo_defect_cell_drop(later);

    uint8_t *sp = (uint8_t *)ergo_rc_alloc(5u, 0u, 0u);
    __builtin_memcpy(sp, "hello", 5u);
    TestPayload p;
    p.label.ptr = sp;
    p.label.len = 5;
    p.code = 41;
    LAW("DefectCellPayloadSet", 0,
        ergo_defect_cell_set_payload(cell, &kPayloadDesc, &p, key, klen) == 0);
    LAW("DefectCellPayloadCopied", 0, cell->payload_desc == &kPayloadDesc);
    LAW("DefectCellPayloadCopied", 1, cell->payload != NULL && cell->payload != (void *)&p);
    LAW("DefectCellPayloadCopied", 2, cell->payload_size == sizeof(TestPayload));
    LAW("DefectCellPayloadCopied", 3, ((const TestPayload *)cell->payload)->code == 41);
    LAW("DefectCellPayloadCopied", 4, ((const TestPayload *)cell->payload)->label.len == 5 &&
        __builtin_memcmp(((const TestPayload *)cell->payload)->label.ptr, "hello", 5u) == 0);
    LAW("DefectCellPayloadDeepShared", 0, ergo_rc_count(sp) == 2u);
    LAW("DefectCellTypeKey", 0, cell->type_key_len == klen &&
        __builtin_memcmp(cell->type_key, key, (size_t)klen) == 0);
    LAW("DefectCellHasType", 0, ergo_defect_cell_has_type(cell, &kPayloadDesc, key, klen) == 1);
    LAW("DefectCellHasType", 1,
        ergo_defect_cell_has_type(cell, &kPayloadDesc, "pkg.Other", 9) == 0);
    LAW("DefectCellHasType", 2, ergo_defect_cell_has_type(cell, &kPayloadDesc, NULL, 0) == 1);
    static const ErgoTypeDesc otherDesc = {78u, 8u, 8u, 0u, 0u, NULL, NULL, NULL, NULL};
    LAW("DefectCellHasType", 3, ergo_defect_cell_has_type(cell, &otherDesc, NULL, 0) == 0);

    TestPayload out;
    __builtin_memset(&out, 0, sizeof(out));
    LAW("DefectCellAsType", 0,
        ergo_defect_cell_as_type(cell, &kPayloadDesc, key, klen, &out) == 1);
    LAW("DefectCellAsType", 1, out.code == 41 && out.label.len == 5 &&
        out.label.ptr == sp && ergo_rc_count(sp) == 3u);
    ergo_desc_drop(&kPayloadDesc, &out);
    LAW("DefectCellAsTypeDrop", 0, ergo_rc_count(sp) == 2u);
    uint8_t wrong[sizeof(TestPayload)];
    __builtin_memset(wrong, 0xAA, sizeof(wrong));
    LAW("DefectCellAsTypeMiss", 0,
        ergo_defect_cell_as_type(cell, &kPayloadDesc, "pkg.Other", 9, wrong) == 0);
    int all_zero = 1;
    for (size_t i = 0; i < sizeof(wrong); i++) {
        if (wrong[i] != 0u) {
            all_zero = 0;
        }
    }
    LAW("DefectCellAsTypeMiss", 1, all_zero);
    LAW("DefectCellAsTypeMiss", 2, ergo_rc_count(sp) == 2u);

    ErgoDefectCell *dup = ergo_defect_cell_dup(cell);
    LAW("DefectCellDup", 0, dup == cell);
    ergo_defect_cell_drop(dup);
    LAW("DefectCellDup", 1, cell->msg_len == 8 && ergo_rc_count(sp) == 2u);
    ergo_defect_cell_drop(cell);
    LAW("DefectCellDropPayload", 0, ergo_rc_count(sp) == 1u);
    LAW("DefectCellDropPayload", 1, __builtin_memcmp(sp, "hello", 5u) == 0);
    ergo_desc_drop(&kPayloadDesc, &p);
    LAW("DefectCellNoLeak", 0, ergo_alloc_stats().live_blocks == base.live_blocks);
}

/* ---- raise through -O2 runtime entry drops caller's table slot ---- */

ErgoStr ergo_str_sub(const uint8_t *p, int64_t n, int64_t i, int64_t j);

#if defined(__APPLE__)
#define UT_NAME(s) "_" #s
#define UT_TYPE(s) ""
#define UT_SIZE(s) ""
#else
#define UT_NAME(s) #s
#define UT_TYPE(s) ".type " #s ",@function\n"
#define UT_SIZE(s) ".size " #s ",.-" #s "\n"
#endif

/* A simulated Ergo frame whose fp_off slot holds a counted handle across
   a direct call to an -O2 runtime entry fn(a0, a1, a2, a3). The return
   PC right after the call is exported as raise_table_ret so the unwind
   table registers the exact call site. */
void raise_table_frame(void (*fn)(uintptr_t, uintptr_t, uintptr_t, uintptr_t),
                       uintptr_t a0, uintptr_t a1, uintptr_t a2, uintptr_t a3,
                       uintptr_t handle);
extern const uint8_t raise_table_ret[];
extern const uint8_t raise_table_end[];

#if defined(__x86_64__)
__asm__(
    ".text\n"
    ".globl " UT_NAME(raise_table_frame) "\n"
    UT_TYPE(raise_table_frame)
    UT_NAME(raise_table_frame) ":\n"
    "\tpushq %rbp\n"
    "\tmovq %rsp, %rbp\n"
    "\tsubq $16, %rsp\n"
    "\tmovq %r9, -8(%rbp)\n"
    "\tmovq %rdi, %rax\n"
    "\tmovq %rsi, %rdi\n"
    "\tmovq %rdx, %rsi\n"
    "\tmovq %rcx, %rdx\n"
    "\tmovq %r8, %rcx\n"
    "\tcall *%rax\n"
    ".globl " UT_NAME(raise_table_ret) "\n"
    UT_NAME(raise_table_ret) ":\n"
    "\taddq $16, %rsp\n"
    "\tpopq %rbp\n"
    "\tret\n"
    ".globl " UT_NAME(raise_table_end) "\n"
    UT_NAME(raise_table_end) ":\n"
    UT_SIZE(raise_table_frame)
    ".section .note.GNU-stack,\"\",@progbits\n"
    ".text\n");
#define RAISE_TABLE_FP_OFF 8
#elif defined(__aarch64__)
__asm__(
    ".text\n"
    ".globl " UT_NAME(raise_table_frame) "\n"
    UT_TYPE(raise_table_frame)
    UT_NAME(raise_table_frame) ":\n"
    "\tsub sp, sp, #32\n"
    "\tstp x29, x30, [sp, #16]\n"
    "\tadd x29, sp, #16\n"
    "\tstr x5, [x29, #-16]\n"
    "\tmov x9, x0\n"
    "\tmov x0, x1\n"
    "\tmov x1, x2\n"
    "\tmov x2, x3\n"
    "\tmov x3, x4\n"
    "\tblr x9\n"
    ".globl " UT_NAME(raise_table_ret) "\n"
    UT_NAME(raise_table_ret) ":\n"
    "\tldp x29, x30, [sp, #16]\n"
    "\tadd sp, sp, #32\n"
    "\tret\n"
    ".globl " UT_NAME(raise_table_end) "\n"
    UT_NAME(raise_table_end) ":\n"
    UT_SIZE(raise_table_frame));
#define RAISE_TABLE_FP_OFF 16
#else
#error "ergo_unwind_test.c supports amd64 and arm64 only"
#endif

typedef int64_t (*RaiseBoxedFn)(void *clo, const void *arg, void *out);

typedef struct RaiseClo {
    void *thunk;
    RaiseBoxedFn boxed;
    const ErgoTypeDesc *desc;
    void (*fn)(uintptr_t, uintptr_t, uintptr_t, uintptr_t);
    uintptr_t a0;
    uintptr_t a1;
    uintptr_t a2;
    uintptr_t a3;
    uintptr_t handle;
} RaiseClo;

static int64_t raise_clo_run(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    RaiseClo *c = (RaiseClo *)clo;
    raise_table_frame(c->fn, c->a0, c->a1, c->a2, c->a3, c->handle);
    return 0;
}

static void *run_raise_in_task(void (*fn)(uintptr_t, uintptr_t, uintptr_t, uintptr_t),
                               uintptr_t a0, uintptr_t a1, uintptr_t a2, uintptr_t a3,
                               uint8_t tag) {
    RaiseClo *clo = (RaiseClo *)ergo_rc_alloc(sizeof(RaiseClo), 0u, 0u);
    clo->thunk = NULL;
    clo->boxed = raise_clo_run;
    clo->desc = NULL;
    clo->fn = fn;
    clo->a0 = a0;
    clo->a1 = a1;
    clo->a2 = a2;
    clo->a3 = a3;
    clo->handle = (uintptr_t)make_handle(tag);
    void *k = ergo_task_go(clo, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(clo);
    return k;
}

static void law_raise_through_runtime(void) {
    ErgoAllocStats base = ergo_alloc_stats();
    ErgoDropSlot slots[1] = {
        {RAISE_TABLE_FP_OFF, ERGO_DROP_HANDLE, NULL}
    };
    ErgoUnwindFunc funcs[1] = {
        {(uintptr_t)raise_table_frame, (uintptr_t)raise_table_end, 0u, 1u, 0u}
    };
    ErgoUnwindSite sites[1] = {
        {(uintptr_t)raise_table_ret, 1ULL}
    };
    ErgoUnwindTable tbl = {slots, funcs, sites, NULL, 1u, 1u, 1u, 0u};
    ergo_unwind_register(&tbl);

    /* 1. Direct raise via ergo_exit_defect. */
    log_reset();
    static const uint8_t msg[] = "boom\n";
    void *k1 = run_raise_in_task(
        (void (*)(uintptr_t, uintptr_t, uintptr_t, uintptr_t))(uintptr_t)ergo_exit_defect,
        (uintptr_t)msg, 5u, 0u, 0u, 0x71u);
    LAW("RaiseExitDefectDroppedSlot", 0, g_log_len == 1 && g_log[0] == 0x71u);

    /* 2. Indirect raise via ergo_task_exit on k1 (still holding its defect). */
    log_reset();
    uint64_t pair[2] = {0u, 0u};
    void *k2 = run_raise_in_task(
        (void (*)(uintptr_t, uintptr_t, uintptr_t, uintptr_t))(uintptr_t)ergo_task_exit,
        (uintptr_t)pair, (uintptr_t)k1, 8u, 0u, 0x72u);
    LAW("RaiseTaskExitDroppedSlot", 0, g_log_len == 1 && g_log[0] == 0x72u);

    /* 3. Indirect raise via ergo_str_sub (ergo_std.c bounds panic). */
    log_reset();
    static const uint8_t hi[] = "hi";
    void *k3 = run_raise_in_task(
        (void (*)(uintptr_t, uintptr_t, uintptr_t, uintptr_t))(uintptr_t)ergo_str_sub,
        (uintptr_t)hi, 2u, 0u, 99u, 0x73u);
    LAW("RaiseStrSubDroppedSlot", 0, g_log_len == 1 && g_log[0] == 0x73u);

    void *d1 = ergo_task_defect(k1);
    void *d2 = ergo_task_defect(k2);
    void *d3 = ergo_task_defect(k3);
    ergo_defect_drop(d1);
    ergo_defect_drop(d2);
    ergo_defect_drop(d3);
    ergo_handle_drop(k1);
    ergo_handle_drop(k2);
    ergo_handle_drop(k3);
    ergo_unwind_register(NULL);
    LAW("RaiseThroughRuntimeNoLeak", 0, ergo_alloc_stats().live_blocks == base.live_blocks);
}

int main(void) {
    law_multiframe();
    law_secondary_defect();
    law_nested_boundary();
    law_wide_bitset();
    law_defect_cell();
    law_raise_through_runtime();
    if (g_failures != 0) {
        OUT_LIT("ergo_unwind_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    ErgoAllocStats st = ergo_alloc_stats();
    if (st.live_blocks != 0u) {
        OUT_LIT("FAIL ergo_unwind_test: blocks left live: ");
        out_u64(st.live_blocks);
        OUT_LIT("\n");
        return 1;
    }
    OUT_LIT("ergo_unwind_test: all laws hold\n");
    return 0;
}
