#include "ergo_rt.h"

#ifdef ERGO_RT_TEST_FULL
#include "sched.h"
#endif

/* Declared locally until ergo_rt.h carries it (NB2-DERIVED ... -P4). */
void ergo_task_limit_steps(int64_t n);

static int g_failures = 0;

#define OUT_LIT(fd, s) ((void)ergo_write((fd), (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))

static void out_u64(int32_t fd, uint64_t v) {
    uint8_t buf[20];
    int i = 20;
    do {
        buf[--i] = (uint8_t)('0' + (v % 10u));
        v /= 10u;
    } while (v != 0u);
    (void)ergo_write(fd, buf + i, (int64_t)(20 - i));
}

#define CHECK(cond)                                                              \
    do {                                                                         \
        if (!(cond)) {                                                           \
            OUT_LIT(2, "FAIL " __FILE__ ":");                                    \
            out_u64(2, (uint64_t)__LINE__);                                      \
            OUT_LIT(2, ": " #cond "\n");                                         \
            g_failures++;                                                        \
        }                                                                        \
    } while (0)

#define LAYOUT_BEGIN(name) OUT_LIT(1, "LAYOUT " name)
#define LAYOUT_FIELD(key, v) (OUT_LIT(1, " " key "="), out_u64(1, (uint64_t)(v)))
#define LAYOUT_END() OUT_LIT(1, "\n")

/* ---- Layout verification matching compiler/nativeabi ---- */

static void emit_and_check_layouts(bool verbose) {
    CHECK(sizeof(ErgoRCHeader) == 16u);
    CHECK(_Alignof(ErgoRCHeader) == 4u);
    CHECK(offsetof(ErgoRCHeader, rc) == 0u);
    CHECK(offsetof(ErgoRCHeader, flags) == 4u);
    CHECK(offsetof(ErgoRCHeader, payload_size) == 8u);
    CHECK(offsetof(ErgoRCHeader, type_tag) == 12u);

    CHECK(sizeof(ErgoStr) == 16u);
    CHECK(_Alignof(ErgoStr) == 8u);
    CHECK(offsetof(ErgoStr, ptr) == 0u);
    CHECK(offsetof(ErgoStr, len) == 8u);

    CHECK(sizeof(ErgoBytes) == 24u);
    CHECK(_Alignof(ErgoBytes) == 8u);
    CHECK(offsetof(ErgoBytes, ptr) == 0u);
    CHECK(offsetof(ErgoBytes, len) == 8u);
    CHECK(offsetof(ErgoBytes, cap) == 16u);

    CHECK(sizeof(ErgoSlice) == 24u);
    CHECK(_Alignof(ErgoSlice) == 8u);
    CHECK(offsetof(ErgoSlice, ptr) == 0u);
    CHECK(offsetof(ErgoSlice, len) == 8u);
    CHECK(offsetof(ErgoSlice, cap) == 16u);

    CHECK(sizeof(ErgoError) == 24u);
    CHECK(_Alignof(ErgoError) == 8u);
    CHECK(offsetof(ErgoError, tag) == 0u);
    CHECK(offsetof(ErgoError, _pad) == 4u);
    CHECK(offsetof(ErgoError, msg) == 8u);

    CHECK(sizeof(ErgoArenaMark) == 24u);
    CHECK(_Alignof(ErgoArenaMark) == 8u);
    CHECK(offsetof(ErgoArenaMark, chunk) == 0u);
    CHECK(offsetof(ErgoArenaMark, offset) == 8u);
    CHECK(offsetof(ErgoArenaMark, total_used) == 16u);

    CHECK(sizeof(ErgoActorLimits) == 16u);
    CHECK(_Alignof(ErgoActorLimits) == 8u);
    CHECK(offsetof(ErgoActorLimits, limit_bytes) == 0u);
    CHECK(offsetof(ErgoActorLimits, limit_steps) == 8u);

    CHECK(sizeof(ErgoActorHeap) == 40u);
    CHECK(_Alignof(ErgoActorHeap) == 8u);
    CHECK(offsetof(ErgoActorHeap, slabs) == 0u);
    CHECK(offsetof(ErgoActorHeap, current) == 8u);
    CHECK(offsetof(ErgoActorHeap, limit_bytes) == 16u);
    CHECK(offsetof(ErgoActorHeap, used_bytes) == 24u);
    CHECK(offsetof(ErgoActorHeap, peak_bytes) == 32u);

    CHECK(sizeof(ErgoCrashReport) == 24u);
    CHECK(_Alignof(ErgoCrashReport) == 8u);
    CHECK(offsetof(ErgoCrashReport, panicked) == 0u);
    CHECK(offsetof(ErgoCrashReport, code) == 4u);
    CHECK(offsetof(ErgoCrashReport, msg) == 8u);
    CHECK(offsetof(ErgoCrashReport, heap_peak_bytes) == 16u);

    if (verbose) {
        LAYOUT_BEGIN("ErgoRCHeader");
        LAYOUT_FIELD("size", sizeof(ErgoRCHeader));
        LAYOUT_FIELD("align", _Alignof(ErgoRCHeader));
        LAYOUT_FIELD("rc", offsetof(ErgoRCHeader, rc));
        LAYOUT_FIELD("flags", offsetof(ErgoRCHeader, flags));
        LAYOUT_FIELD("payload_size", offsetof(ErgoRCHeader, payload_size));
        LAYOUT_FIELD("type_tag", offsetof(ErgoRCHeader, type_tag));
        LAYOUT_END();
        LAYOUT_BEGIN("ErgoStr");
        LAYOUT_FIELD("size", sizeof(ErgoStr));
        LAYOUT_FIELD("align", _Alignof(ErgoStr));
        LAYOUT_FIELD("ptr", offsetof(ErgoStr, ptr));
        LAYOUT_FIELD("len", offsetof(ErgoStr, len));
        LAYOUT_END();
        LAYOUT_BEGIN("ErgoBytes");
        LAYOUT_FIELD("size", sizeof(ErgoBytes));
        LAYOUT_FIELD("align", _Alignof(ErgoBytes));
        LAYOUT_FIELD("ptr", offsetof(ErgoBytes, ptr));
        LAYOUT_FIELD("len", offsetof(ErgoBytes, len));
        LAYOUT_FIELD("cap", offsetof(ErgoBytes, cap));
        LAYOUT_END();
        LAYOUT_BEGIN("ErgoSlice");
        LAYOUT_FIELD("size", sizeof(ErgoSlice));
        LAYOUT_FIELD("align", _Alignof(ErgoSlice));
        LAYOUT_FIELD("ptr", offsetof(ErgoSlice, ptr));
        LAYOUT_FIELD("len", offsetof(ErgoSlice, len));
        LAYOUT_FIELD("cap", offsetof(ErgoSlice, cap));
        LAYOUT_END();
        LAYOUT_BEGIN("ErgoError");
        LAYOUT_FIELD("size", sizeof(ErgoError));
        LAYOUT_FIELD("align", _Alignof(ErgoError));
        LAYOUT_FIELD("tag", offsetof(ErgoError, tag));
        LAYOUT_FIELD("_pad", offsetof(ErgoError, _pad));
        LAYOUT_FIELD("msg", offsetof(ErgoError, msg));
        LAYOUT_END();
        LAYOUT_BEGIN("ErgoArenaMark");
        LAYOUT_FIELD("size", sizeof(ErgoArenaMark));
        LAYOUT_FIELD("align", _Alignof(ErgoArenaMark));
        LAYOUT_FIELD("chunk", offsetof(ErgoArenaMark, chunk));
        LAYOUT_FIELD("offset", offsetof(ErgoArenaMark, offset));
        LAYOUT_FIELD("total_used", offsetof(ErgoArenaMark, total_used));
        LAYOUT_END();
        LAYOUT_BEGIN("ErgoActorLimits");
        LAYOUT_FIELD("size", sizeof(ErgoActorLimits));
        LAYOUT_FIELD("align", _Alignof(ErgoActorLimits));
        LAYOUT_FIELD("limit_bytes", offsetof(ErgoActorLimits, limit_bytes));
        LAYOUT_FIELD("limit_steps", offsetof(ErgoActorLimits, limit_steps));
        LAYOUT_END();
        LAYOUT_BEGIN("ErgoActorHeap");
        LAYOUT_FIELD("size", sizeof(ErgoActorHeap));
        LAYOUT_FIELD("align", _Alignof(ErgoActorHeap));
        LAYOUT_FIELD("slabs", offsetof(ErgoActorHeap, slabs));
        LAYOUT_FIELD("current", offsetof(ErgoActorHeap, current));
        LAYOUT_FIELD("limit_bytes", offsetof(ErgoActorHeap, limit_bytes));
        LAYOUT_FIELD("used_bytes", offsetof(ErgoActorHeap, used_bytes));
        LAYOUT_FIELD("peak_bytes", offsetof(ErgoActorHeap, peak_bytes));
        LAYOUT_END();
        LAYOUT_BEGIN("ErgoCrashReport");
        LAYOUT_FIELD("size", sizeof(ErgoCrashReport));
        LAYOUT_FIELD("align", _Alignof(ErgoCrashReport));
        LAYOUT_FIELD("panicked", offsetof(ErgoCrashReport, panicked));
        LAYOUT_FIELD("code", offsetof(ErgoCrashReport, code));
        LAYOUT_FIELD("msg", offsetof(ErgoCrashReport, msg));
        LAYOUT_FIELD("heap_peak_bytes", offsetof(ErgoCrashReport, heap_peak_bytes));
        LAYOUT_END();
    }
}

/* ---- Perceus RC + own unique reuse tests ---- */

enum {
    TAG_NODE = 101u,
    TAG_SMALL = 102u,
    TAG_MEDIUM = 103u,
    TAG_LARGE = 104u
};

typedef struct TestNode {
    int32_t id;
    struct TestNode *left;
    struct TestNode *right;
} TestNode;

static int g_drop_log[16];
static int g_drop_count = 0;

static void reset_drop_log(void) {
    __builtin_memset(g_drop_log, 0, sizeof(g_drop_log));
    g_drop_count = 0;
}

static void drop_node(void *payload) {
    TestNode *n = (TestNode *)payload;
    if (g_drop_count < 16) {
        g_drop_log[g_drop_count++] = n->id;
    }
    if (n->left != NULL) {
        ergo_rc_drop(n->left, drop_node);
        n->left = NULL;
    }
    if (n->right != NULL) {
        ergo_rc_drop(n->right, drop_node);
        n->right = NULL;
    }
}

static TestNode *alloc_node(int32_t id, TestNode *left, TestNode *right, uint32_t flags) {
    TestNode *n = (TestNode *)ergo_rc_alloc((uint32_t)sizeof(TestNode), TAG_NODE, flags);
    CHECK(n != NULL);
    CHECK(((uintptr_t)n % _Alignof(max_align_t)) == 0u);
    n->id = id;
    n->left = left;
    n->right = right;
    return n;
}

typedef struct StaticWrapper {
    _Alignas(max_align_t) ErgoRCHeader hdr;
    int32_t value;
} StaticWrapper;

static StaticWrapper g_static_obj = {
    ERGO_RC_STATIC_HEADER(sizeof(int32_t), 777u),
    42
};

static int g_static_drop_calls = 0;

static void drop_static_should_not_run(void *p) {
    (void)p;
    g_static_drop_calls++;
}

static void test_rc_dup_drop_recursive(void) {
    reset_drop_log();

    TestNode *leaf = alloc_node(1, NULL, NULL, 0u);
    CHECK(ergo_rc_count(leaf) == 1u);
    CHECK(ergo_rc_is_unique(leaf));
    CHECK(ergo_rc_type_tag(leaf) == TAG_NODE);
    CHECK(ergo_rc_payload_size(leaf) == sizeof(TestNode));
    CHECK(ergo_rc_capacity(leaf) == sizeof(TestNode));

    /* Shared diamond DAG: root has two refs to mid, mid references leaf */
    TestNode *mid = alloc_node(2, (TestNode *)ergo_rc_dup(leaf), NULL, 0u);
    CHECK(ergo_rc_count(leaf) == 2u);
    CHECK(!ergo_rc_is_unique(leaf));

    TestNode *root = alloc_node(3, (TestNode *)ergo_rc_dup(mid), (TestNode *)ergo_rc_dup(mid), 0u);
    CHECK(ergo_rc_count(mid) == 3u);

    /* Drop caller refs to leaf and mid; root still keeps both alive */
    ergo_rc_drop(leaf, drop_node);
    ergo_rc_drop(mid, drop_node);
    CHECK(ergo_rc_count(leaf) == 1u);
    CHECK(ergo_rc_count(mid) == 2u);
    CHECK(g_drop_count == 0);

    /* Drop root: drops root (3), decrements mid (2->1), decrements mid (1->0 -> drops 2 -> drops leaf 1) */
    ergo_rc_drop(root, drop_node);
    CHECK(g_drop_count == 3);
    CHECK(g_drop_log[0] == 3);
    CHECK(g_drop_log[1] == 2);
    CHECK(g_drop_log[2] == 1);
}

static void test_rc_shared_and_static(void) {
    reset_drop_log();
    TestNode *s1 = alloc_node(10, NULL, NULL, ERGO_RC_FLAG_SHARED);
    CHECK(ergo_rc_flags(s1) == ERGO_RC_FLAG_SHARED);
    CHECK(ergo_rc_is_unique(s1));
    CHECK(ergo_rc_dup(s1) == s1);
    CHECK(ergo_rc_count(s1) == 2u);
    CHECK(!ergo_rc_is_unique(s1));
    ergo_rc_drop(s1, drop_node);
    CHECK(ergo_rc_count(s1) == 1u);
    CHECK(ergo_rc_is_unique(s1));
    ergo_rc_drop(s1, drop_node);
    CHECK(g_drop_count == 1 && g_drop_log[0] == 10);

    /* Immortal static object: dup/drop are no-ops, never unique, never reused in place */
    void *imm = (void *)(&g_static_obj.hdr + 1);
    CHECK(ergo_rc_flags(imm) == ERGO_RC_FLAG_STATIC);
    CHECK(ergo_rc_count(imm) == 1u);
    CHECK(!ergo_rc_is_unique(imm));
    CHECK(ergo_rc_dup(imm) == imm);
    CHECK(ergo_rc_count(imm) == 1u);
    ergo_rc_drop(imm, drop_static_should_not_run);
    ergo_rc_drop(imm, drop_static_should_not_run);
    CHECK(g_static_drop_calls == 0);

    void *fresh = ergo_rc_reuse_or_alloc(imm, 8u, TAG_SMALL, drop_static_should_not_run);
    CHECK(fresh != NULL);
    CHECK(fresh != imm);
    CHECK(g_static_drop_calls == 0);
    CHECK(ergo_rc_flags(fresh) == 0u);
    CHECK(ergo_rc_is_unique(fresh));
    ergo_rc_drop(fresh, NULL);
}

static void test_rc_reuse_or_alloc(void) {
    reset_drop_log();

    /* Allocate 64 bytes with a child reference to ensure drop_old cleans children on reuse */
    TestNode *child = alloc_node(55, NULL, NULL, 0u);
    void *p = ergo_rc_alloc(64u, TAG_NODE, 0u);
    CHECK(p != NULL);
    TestNode *as_node = (TestNode *)p;
    as_node->id = 66;
    as_node->left = child;
    as_node->right = NULL;

    /* rc == 1, shrink to 16 bytes -> MUST return exact same pointer and preserve cap=64 */
    void *p_shrunk = ergo_rc_reuse_or_alloc(p, 16u, TAG_SMALL, drop_node);
    CHECK(p_shrunk == p);
    CHECK(g_drop_count == 2); /* node 66 then child 55 */
    CHECK(g_drop_log[0] == 66 && g_drop_log[1] == 55);
    CHECK(ergo_rc_type_tag(p_shrunk) == TAG_SMALL);
    CHECK(ergo_rc_payload_size(p_shrunk) == 16u);
    CHECK(ergo_rc_capacity(p_shrunk) == 64u);
    CHECK(ergo_rc_count(p_shrunk) == 1u);
    __builtin_memset(p_shrunk, 0xAB, 16u);

    /* rc == 1, regrow to 48 bytes (<= preserved cap 64) -> MUST return exact same pointer without ASan overflow */
    void *p_regrown = ergo_rc_reuse_or_alloc(p_shrunk, 48u, TAG_MEDIUM, NULL);
    CHECK(p_regrown == p);
    CHECK(ergo_rc_type_tag(p_regrown) == TAG_MEDIUM);
    CHECK(ergo_rc_payload_size(p_regrown) == 48u);
    CHECK(ergo_rc_capacity(p_regrown) == 64u);
    __builtin_memset(p_regrown, 0xCD, 48u);

    /* rc == 2 -> MUST NOT reuse even for smaller size; drops old ref and allocates fresh pointer */
    void *extra_ref = ergo_rc_dup(p_regrown);
    CHECK(ergo_rc_count(p_regrown) == 2u);
    void *p_aliased = ergo_rc_reuse_or_alloc(p_regrown, 8u, TAG_SMALL, NULL);
    CHECK(p_aliased != NULL);
    CHECK(p_aliased != p_regrown);
    CHECK(ergo_rc_count(extra_ref) == 1u);
    CHECK(ergo_rc_count(p_aliased) == 1u);
    ergo_rc_drop(extra_ref, NULL);

    /* rc == 1, grow beyond cap (8 -> 128) -> allocates new pointer and frees old */
    void *p_grown = ergo_rc_reuse_or_alloc(p_aliased, 128u, TAG_LARGE, NULL);
    CHECK(p_grown != NULL);
    CHECK(p_grown != p_aliased);
    CHECK(ergo_rc_payload_size(p_grown) == 128u);
    CHECK(ergo_rc_capacity(p_grown) == 128u);
    __builtin_memset(p_grown, 0xEF, 128u);
    ergo_rc_drop(p_grown, NULL);

    /* NULL old_ptr allocates fresh */
    void *from_null = ergo_rc_reuse_or_alloc(NULL, 32u, TAG_SMALL, NULL);
    CHECK(from_null != NULL);
    CHECK(ergo_rc_count(from_null) == 1u);
    ergo_rc_drop(from_null, NULL);
}

/* ---- The wide header form (NATIVE-RC-WIDE) ----
   A block of 4 GiB + 1 is allocated, written at both ends, shared, reused
   and freed; the allocator maps it fresh and the runtime writes only its
   header, so the run touches three pages, not 4 GiB. 2^32-1 is the largest
   small block; a size past the address space is NULL, never a wrapped
   small block. */

static const ErgoRCHeader *hdr_of(const void *p) {
    return ((const ErgoRCHeader *)p) - 1;
}

static void test_rc_wide(void) {
    const uint64_t four = (uint64_t)1 << 32;
    ErgoAllocStats before = ergo_alloc_stats();

    uint8_t *small = ergo_rc_alloc(four - 1u, TAG_LARGE, 0u);
    CHECK(small != NULL);
    CHECK((hdr_of(small)->flags & ERGO_RC_FLAG_WIDE) == 0u);
    CHECK(ergo_rc_payload_size(small) == four - 1u);
    CHECK(ergo_rc_capacity(small) <= four - 1u && four - 1u - ergo_rc_capacity(small) < 4096u);
    small[four - 2u] = 7u;
    ergo_rc_drop(small, NULL);

    uint8_t *p = ergo_rc_alloc(four + 1u, TAG_LARGE, 0u);
    CHECK(p != NULL);
    CHECK(((uintptr_t)p & 15u) == 0u);
    CHECK((hdr_of(p)->flags & ERGO_RC_FLAG_WIDE) != 0u);
    CHECK(hdr_of(p)->payload_size == ERGO_RC_WIDE_SIZE);
    CHECK(ergo_rc_payload_size(p) == four + 1u);
    CHECK(ergo_rc_capacity(p) == four + 1u);
    CHECK(ergo_rc_type_tag(p) == TAG_LARGE);
    CHECK(p[0] == 0u && p[four] == 0u);
    p[0] = 1u;
    p[four] = 2u;
    CHECK(ergo_rc_dup(p) == p);
    CHECK(ergo_rc_count(p) == 2u);
    CHECK(ergo_rc_share(p) == 1u);
    ergo_rc_drop(p, NULL);
    CHECK(ergo_rc_count(p) == 1u);
    CHECK(p[0] == 1u && p[four] == 2u);

    /* Reused in place while its capacity word holds the new size; the
       size reads back through the small field or the word. */
    CHECK(ergo_rc_reuse_or_alloc(p, 100u, TAG_SMALL, NULL) == p);
    CHECK(ergo_rc_payload_size(p) == 100u);
    CHECK(ergo_rc_capacity(p) == four + 1u);
    CHECK(ergo_rc_reuse_or_alloc(p, 0u, TAG_SMALL, NULL) == p);
    CHECK(ergo_rc_payload_size(p) == 0u);
    CHECK(ergo_rc_reuse_or_alloc(p, four, TAG_MEDIUM, NULL) == p);
    CHECK(ergo_rc_payload_size(p) == four);
    CHECK(ergo_rc_type_tag(p) == TAG_MEDIUM);
    CHECK((hdr_of(p)->flags & ERGO_RC_FLAG_SHARED) != 0u);
    ergo_rc_drop(p, NULL);

    ErgoAllocStats after = ergo_alloc_stats();
    CHECK(after.live_blocks == before.live_blocks);
    CHECK(after.mapped_bytes == before.mapped_bytes);

    CHECK(ergo_rc_alloc(UINT64_MAX, TAG_LARGE, 0u) == NULL);
    CHECK(ergo_rc_alloc((uint64_t)INT64_MAX - 31u, TAG_LARGE, 0u) == NULL);
    CHECK(ergo_rc_alloc((uint64_t)1 << 63, TAG_LARGE, 0u) == NULL);
    CHECK(ergo_alloc_stats().live_blocks == before.live_blocks);
}

/* ---- Scoped O(1) Bump Arena tests ---- */

static void test_arena(void) {
    /* Lazy arena (initial_cap = 0), mark before first chunk */
    ErgoArena *lazy = ergo_arena_create(0u);
    CHECK(lazy != NULL);
    CHECK(ergo_arena_used(lazy) == 0u);
    ErgoArenaMark m0 = ergo_arena_mark(lazy);
    void *a0 = ergo_arena_alloc(lazy, 64u, 32u);
    CHECK(a0 != NULL);
    CHECK(((uintptr_t)a0 & 31u) == 0u);
    __builtin_memset(a0, 0x11, 64u);
    CHECK(ergo_arena_used(lazy) >= 64u);
    ergo_arena_reset(lazy, m0);
    CHECK(ergo_arena_used(lazy) == 0u);
    void *a1 = ergo_arena_alloc(lazy, 64u, 32u);
    CHECK(a1 == a0);
    ergo_arena_destroy(lazy);

    /* Chunked arena with small initial cap forcing multi-chunk growth + O(1) mark/reset */
    ErgoArena *arena = ergo_arena_create(128u);
    CHECK(arena != NULL);
    void *p1 = ergo_arena_alloc(arena, 64u, 16u);
    CHECK(p1 != NULL);
    CHECK(((uintptr_t)p1 & 15u) == 0u);
    __builtin_memset(p1, 0x22, 64u);

    ErgoArenaMark mark = ergo_arena_mark(arena);
    size_t used_at_mark = ergo_arena_used(arena);
    CHECK(used_at_mark == 64u);

    /* Cross chunk boundaries repeatedly */
    void *first_after_mark = ergo_arena_alloc(arena, 100u, 8u);
    CHECK(first_after_mark != NULL);
    for (int i = 0; i < 8; i++) {
        void *blk = ergo_arena_alloc(arena, 200u, 64u);
        CHECK(blk != NULL);
        CHECK(((uintptr_t)blk & 63u) == 0u);
        __builtin_memset(blk, (int)(0x30 + i), 200u);
    }
    CHECK(ergo_arena_used(arena) > used_at_mark + 1600u);

    /* O(1) reset restores exact byte accounting and reuses existing chunks */
    ergo_arena_reset(arena, mark);
    CHECK(ergo_arena_used(arena) == used_at_mark);
    void *reused_after_mark = ergo_arena_alloc(arena, 100u, 8u);
    CHECK(reused_after_mark == first_after_mark);
    CHECK(((const uint8_t *)p1)[0] == 0x22 && ((const uint8_t *)p1)[63] == 0x22);

    ergo_arena_destroy(arena);
}

/* ---- System layer and allocator ---- */

static void test_sys(void) {
    _Atomic uint32_t word = 7u;
    CHECK(ergo_sys_futex_wait(&word, 8u) == -ERGO_SYS_EAGAIN);
    CHECK(ergo_sys_futex_wake(&word, 1u) == 0);
    uint8_t *m = (uint8_t *)ergo_sys_mmap(8192u);
    CHECK(m != NULL);
    if (m != NULL) {
        CHECK(m[0] == 0u && m[8191] == 0u);
        m[8191] = 1u;
        CHECK(ergo_sys_munmap(m, 8192u) == 0);
    }
    CHECK(ergo_sys_write(-1, "x", 1u) == -9);
    CHECK(ergo_write(1, (const uint8_t *)"", 0) == 0);
}

/* ---- The environment's one reader (ergo_os.h) ---- */

void ergo_rt_init(int argc, char **argv, char **envp);
const char *ergo_os_env(const char *name);
const char *ergo_os_env_n(const uint8_t *name, int64_t n);

static bool same_text(const char *a, const char *b) {
    if (a == NULL || b == NULL) {
        return a == b;
    }
    while (*a != '\0' && *a == *b) {
        a++;
        b++;
    }
    return *a == *b;
}

/* Go's syscall rules: an entry's name ends at its first '=', a name's
   first entry wins, an empty name and an entry with no '=' are never set,
   and nothing is set before ergo_rt_init gives an envp. */
static void test_env(void) {
    int argc = ergo_rt_argc();
    char **argv = ergo_rt_argv();
    char **envp = ergo_rt_envp();
    ergo_rt_init(argc, argv, NULL);
    CHECK(ergo_os_env_n((const uint8_t *)"A", 1) == NULL);
    char *fake[] = {"A=1", "A=2", "B=x=y", "NOEQ", "=empty", "C=", NULL};
    ergo_rt_init(argc, argv, fake);
    CHECK(same_text(ergo_os_env("A"), "1"));
    CHECK(same_text(ergo_os_env("B"), "x=y"));
    CHECK(ergo_os_env("B=x") == NULL);
    CHECK(ergo_os_env("NOEQ") == NULL);
    CHECK(ergo_os_env("") == NULL);
    CHECK(ergo_os_env_n((const uint8_t *)"", 0) == NULL);
    CHECK(same_text(ergo_os_env("C"), ""));
    CHECK(ergo_os_env_n((const uint8_t *)"A\0", 2) == NULL);
    CHECK(same_text(ergo_os_env_n((const uint8_t *)"AB", 1), "1"));
    CHECK(ergo_os_env("D") == NULL);
    ergo_rt_init(argc, argv, envp);
}

enum { ALLOC_MANY = 5000 };

static void *g_many[ALLOC_MANY];

static void test_alloc(void) {
    ErgoAllocStats s0 = ergo_alloc_stats();
    static const size_t sizes[] = {
        0u, 1u, 15u, 16u, 17u, 127u, 128u, 129u, 160u, 161u, 255u, 256u, 257u,
        1000u, 4096u, 16383u, 16384u, 16385u, 65536u, 1048576u
    };
    enum { N = (int)(sizeof(sizes) / sizeof(sizes[0])) };
    uint8_t *ps[N];
    for (int i = 0; i < N; i++) {
        size_t n = sizes[i];
        ps[i] = (uint8_t *)ergo_alloc(n);
        CHECK(ps[i] != NULL);
        CHECK(((uintptr_t)ps[i] & 15u) == 0u);
        size_t u = ergo_alloc_usable(ps[i]);
        CHECK(u >= n && u >= 16u);
        if (n > 128u && n <= 16384u) {
            CHECK(u - n < n / 4u + 16u);
        } else if (n <= 128u) {
            CHECK(u - n < 16u || n == 0u);
        }
        __builtin_memset(ps[i], i + 1, n);
    }
    for (int i = 0; i < N; i++) {
        size_t n = sizes[i];
        if (n > 0u) {
            CHECK(ps[i][0] == (uint8_t)(i + 1) && ps[i][n - 1u] == (uint8_t)(i + 1));
        }
    }
    ErgoAllocStats s1 = ergo_alloc_stats();
    CHECK(s1.live_blocks == s0.live_blocks + (uint64_t)N);
    CHECK(s1.allocs == s0.allocs + (uint64_t)N);
    for (int i = 0; i < N; i++) {
        ergo_free(ps[i]);
    }
    ErgoAllocStats s2 = ergo_alloc_stats();
    CHECK(s2.live_blocks == s0.live_blocks && s2.live_bytes == s0.live_bytes);
    CHECK(s2.frees == s0.frees + (uint64_t)N);

    /* A freed block is the next one of its class (LIFO); cached large blocks
       (<= 2 MiB) are reused without growing mapped_bytes (and zeroed on RC
       reuse), while blocks above the per-block cap go straight back to the kernel */
    void *p = ergo_alloc(48u);
    ergo_free(p);
    CHECK(ergo_alloc(40u) == p);
    ergo_free(p);
    uint64_t mapped = ergo_alloc_stats().mapped_bytes;
    void *cached = ergo_alloc(1u << 20);
    CHECK(cached != NULL);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped);
    ergo_free(cached);
    CHECK(ergo_alloc_stats().mapped_bytes <= mapped + ((uint64_t)16u << 20));
    uint8_t *rc1 = (uint8_t *)ergo_rc_alloc(1u << 20, TAG_LARGE, 0u);
    CHECK(rc1 != NULL);
    __builtin_memset(rc1, 0x5Au, 1u << 20);
    ergo_rc_drop(rc1, NULL);
    uint64_t mapped_rc = ergo_alloc_stats().mapped_bytes;
    uint8_t *rc2 = (uint8_t *)ergo_rc_alloc(1u << 20, TAG_LARGE, 0u);
    CHECK(rc2 == rc1);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped_rc);
    {
        size_t nz = 0u;
        for (size_t i = 0u; i < (1u << 20); i++) {
            if (rc2[i] != 0u) {
                nz++;
            }
        }
        CHECK(nz == 0u);
    }
    ergo_rc_drop(rc2, NULL);
    ergo_alloc_give_back();
    mapped = ergo_alloc_stats().mapped_bytes;
    void *just_over = ergo_alloc(((size_t)2u << 20) + 65536u);
    CHECK(ergo_alloc_stats().mapped_bytes > mapped);
    ergo_free(just_over);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped);
    void *big16 = ergo_alloc((size_t)16u << 20);
    CHECK(ergo_alloc_stats().mapped_bytes > mapped);
    ergo_free(big16);
    CHECK(ergo_alloc_stats().mapped_bytes == mapped);

    /* Many blocks span chunks; freeing them all leaves nothing live, and a second round maps nothing new */
    for (int round = 0; round < 2; round++) {
        for (int i = 0; i < ALLOC_MANY; i++) {
            g_many[i] = ergo_alloc((size_t)(16 + (i % 7) * 24));
            CHECK(g_many[i] != NULL);
            *(int *)g_many[i] = i;
        }
        for (int i = 0; i < ALLOC_MANY; i++) {
            CHECK(*(int *)g_many[i] == i);
        }
        for (int i = 0; i < ALLOC_MANY; i++) {
            ergo_free(g_many[(i * 7) % ALLOC_MANY]);
        }
        if (round == 0) {
            mapped = ergo_alloc_stats().mapped_bytes;
        }
    }
    CHECK(ergo_alloc_stats().mapped_bytes == mapped);
    CHECK(ergo_alloc_stats().live_blocks == s0.live_blocks);
}

#ifndef ERGO_FREESTANDING

/* ---- BEAM/OTP Per-Actor Bounded Heap & die isolation tests ---- */

static void test_actor_heap_limits(void) {
    ErgoActorHeap heap;
    ergo_actor_heap_init(&heap, 256u);

    ErgoStatus st = ERGO_STATUS_OK;
    void *b1 = ergo_actor_heap_alloc(&heap, 128u, 8u, &st);
    CHECK(b1 != NULL && st == ERGO_STATUS_OK);
    CHECK(heap.used_bytes == 128u && heap.peak_bytes == 128u);
    __builtin_memset(b1, 0x41, 128u);

    void *b2 = ergo_actor_heap_alloc(&heap, 128u, 8u, &st);
    CHECK(b2 != NULL && st == ERGO_STATUS_OK);
    CHECK(heap.used_bytes == 256u && heap.peak_bytes == 256u);
    __builtin_memset(b2, 0x42, 128u);

    /* Exact ceiling refusal before exceeding limit_bytes */
    void *b3 = ergo_actor_heap_alloc(&heap, 1u, 1u, &st);
    CHECK(b3 == NULL && st == ERGO_STATUS_OVER_BYTES);
    CHECK(heap.used_bytes == 256u && heap.peak_bytes == 256u);

    ergo_actor_heap_destroy(&heap);
    CHECK(heap.used_bytes == 0u && heap.peak_bytes == 256u);

    /* Unlimited heap (limit_bytes = 0) across multiple slabs + jumbo */
    ErgoActorHeap unlimited;
    ergo_actor_heap_init(&unlimited, 0u);
    for (int i = 0; i < 16; i++) {
        void *s = ergo_actor_heap_alloc(&unlimited, 1024u, 16u, &st);
        CHECK(s != NULL && st == ERGO_STATUS_OK);
        __builtin_memset(s, i, 1024u);
    }
    void *jumbo = ergo_actor_heap_alloc(&unlimited, 131072u, 32u, &st);
    CHECK(jumbo != NULL && st == ERGO_STATUS_OK);
    CHECK(((uintptr_t)jumbo & 31u) == 0u);
    __builtin_memset(jumbo, 0x77, 131072u);
    CHECK(unlimited.peak_bytes >= 16u * 1024u + 131072u);
    ergo_actor_heap_destroy(&unlimited);
}

static void actor_normal_fn(void *arg) {
    int *out = (int *)arg;
    void *buf = ergo_actor_alloc(128u, 8u);
    CHECK(buf != NULL);
    __builtin_memset(buf, 0x55, 128u);
    ergo_actor_step(4u);
    ergo_actor_step(6u);
    CHECK(ergo_actor_steps_used() == 10u);
    *out = 99;
}

static void actor_die_with_heap_msg_fn(void *arg) {
    (void)arg;
    for (int i = 0; i < 6; i++) {
        void *slab_fill = ergo_actor_alloc(2048u, 16u);
        __builtin_memset(slab_fill, i, 2048u);
    }
    const char *text = "boom from actor heap";
    size_t len = __builtin_strlen(text);
    char *heap_msg = (char *)ergo_actor_alloc(len + 1u, 1u);
    __builtin_memcpy(heap_msg, text, len + 1u);
    ergo_die(42u, ergo_str_make(heap_msg, (int64_t)len));
}

static void actor_over_bytes_fn(void *arg) {
    (void)arg;
    for (;;) {
        (void)ergo_actor_alloc(128u, 8u);
    }
}

static void actor_over_steps_fn(void *arg) {
    int *ticks = (int *)arg;
    for (;;) {
        ergo_actor_step(3u);
        (*ticks)++;
    }
}

static void actor_outer_spawns_inner_fn(void *arg) {
    int *outer_done = (int *)arg;
    void *outer_mem = ergo_actor_alloc(256u, 8u);
    __builtin_memset(outer_mem, 0x1A, 256u);

    char inner_buf[128];
    ErgoActorLimits inner_lim = { 1024u, 5u };
    int inner_ticks = 0;
    ErgoCrashReport inner_rep = ergo_actor_run_isolated(
        actor_over_steps_fn, &inner_ticks, inner_lim, inner_buf, sizeof(inner_buf)
    );
    CHECK(inner_rep.panicked);
    CHECK(inner_rep.code == ERGO_DIE_OVER_STEPS);
    CHECK(inner_ticks == 1);

    /* Outer actor context must be restored intact */
    ergo_actor_step(2u);
    CHECK(ergo_actor_steps_used() == 2u);
    CHECK(((const uint8_t *)outer_mem)[0] == 0x1A);
    *outer_done = 1;
}

static void test_actor_isolation_and_steps(void) {
    char msg_buf[64];

    /* 1. Normal completion within Limits.Bytes and Limits.Steps */
    int result = 0;
    ErgoActorLimits ok_lim = { 4096u, 10u };
    ErgoCrashReport ok_rep = ergo_actor_run_isolated(
        actor_normal_fn, &result, ok_lim, msg_buf, sizeof(msg_buf)
    );
    CHECK(!ok_rep.panicked);
    CHECK(ok_rep.code == 0u);
    CHECK(ok_rep.msg == NULL);
    CHECK(ok_rep.heap_peak_bytes == 128u);
    CHECK(result == 99);

    /* 2. ergo_die with actor-heap-allocated message: copied before heap destroy, zero UAF/leaks */
    ErgoActorLimits die_lim = { 0u, 0u };
    ErgoCrashReport die_rep = ergo_actor_run_isolated(
        actor_die_with_heap_msg_fn, NULL, die_lim, msg_buf, sizeof(msg_buf)
    );
    CHECK(die_rep.panicked);
    CHECK(die_rep.code == 42u);
    CHECK(die_rep.msg != NULL && __builtin_strcmp(die_rep.msg, "boom from actor heap") == 0);
    CHECK(die_rep.heap_peak_bytes >= 6u * 2048u);

    /* 3. Truncation safety for short caller buffer */
    char tiny_buf[8];
    ErgoCrashReport trunc_rep = ergo_actor_run_isolated(
        actor_die_with_heap_msg_fn, NULL, die_lim, tiny_buf, sizeof(tiny_buf)
    );
    CHECK(trunc_rep.panicked);
    CHECK(trunc_rep.msg != NULL && __builtin_strcmp(trunc_rep.msg, "boom fr") == 0);

    /* 4. Limits.Bytes trap via ergo_actor_alloc */
    ErgoActorLimits bytes_lim = { 512u, 0u };
    ErgoCrashReport bytes_rep = ergo_actor_run_isolated(
        actor_over_bytes_fn, NULL, bytes_lim, msg_buf, sizeof(msg_buf)
    );
    CHECK(bytes_rep.panicked);
    CHECK(bytes_rep.code == ERGO_DIE_OVER_BYTES);
    CHECK(bytes_rep.heap_peak_bytes <= 512u);
    CHECK(bytes_rep.heap_peak_bytes == 512u);

    /* 5. Limits.Steps trap via ergo_actor_step */
    int ticks = 0;
    ErgoActorLimits steps_lim = { 1024u, 10u };
    ErgoCrashReport steps_rep = ergo_actor_run_isolated(
        actor_over_steps_fn, &ticks, steps_lim, msg_buf, sizeof(msg_buf)
    );
    CHECK(steps_rep.panicked);
    CHECK(steps_rep.code == ERGO_DIE_OVER_STEPS);
    CHECK(ticks == 3); /* 3*3=9 ok, 4th step (+3=12 > 10) traps before incrementing ticks */

    /* 6. Nested isolated actors */
    int outer_done = 0;
    ErgoActorLimits outer_lim = { 4096u, 10u };
    ErgoCrashReport outer_rep = ergo_actor_run_isolated(
        actor_outer_spawns_inner_fn, &outer_done, outer_lim, msg_buf, sizeof(msg_buf)
    );
    CHECK(!outer_rep.panicked);
    CHECK(outer_done == 1);
}

#else

/* Freestanding: ergo_actor.c's isolated actors stay hosted (thread-local
   context, setjmp; NB-5); free_start.c is the process entry. */

#endif

/* ---- Profile ---- */

enum { PROFILE_O_RDONLY = 0, PROFILE_O_WRITE = 01 | 0100 | 01000 };

/* counter_file writes n counter readings (value, time enabled, time
   running) to path, the i-th value base+step*i; running is enabled unless
   short is set. Each read of its descriptor takes the next reading. */
static int32_t counter_file(const char *path, int n, uint64_t base, uint64_t step, bool short_run) {
    int64_t fd = ergo_sys_open(path, PROFILE_O_WRITE, 0600);
    CHECK(fd >= 0);
    for (int i = 0; i < n; i++) {
        uint64_t rec[3] = {base + step * (uint64_t)i, 100u, short_run ? 50u : 100u};
        CHECK(ergo_sys_write((int32_t)fd, rec, sizeof rec) == (int64_t)sizeof rec);
    }
    (void)ergo_sys_close((int32_t)fd);
    int64_t r = ergo_sys_open(path, PROFILE_O_RDONLY, 0);
    CHECK(r >= 0);
    return (int32_t)r;
}

static bool text_is(const uint8_t *a, size_t n, const char *b) {
    size_t i = 0;
    while (i < n && b[i] != '\0' && a[i] == (uint8_t)b[i]) {
        i++;
    }
    return i == n && b[i] == '\0';
}

static void env_fds(char *out, int32_t ins, int32_t miss) {
    const char *k = "ERGO_PERF_FDS=instructions=";
    size_t n = 0;
    while (k[n] != '\0') {
        out[n] = k[n];
        n++;
    }
    out[n++] = (char)('0' + ins / 10);
    out[n++] = (char)('0' + ins % 10);
    const char *m = ",cache-misses=";
    for (size_t i = 0; m[i] != '\0'; i++) {
        out[n++] = m[i];
    }
    out[n++] = (char)('0' + miss / 10);
    out[n++] = (char)('0' + miss % 10);
    out[n] = '\0';
}

static void test_profile(void) {
    /* Off: no tree, a malformed one, or one with no instructions counter;
       a region off is no span. */
    char *none[] = {"PATH=/bin", NULL};
    CHECK(!ergo_profile_init(none) && !ergo_profile_on());
    CHECK(ergo_profile_begin(ERGO_STR_LIT("off")) == -1);
    ergo_profile_end(-1);
    CHECK(ergo_profile_text(NULL, 0) == sizeof("{\"events\":[\"instructions\",\"cache-misses\"],\"records\":[]}\n") - 1u);
    char *bad[] = {"ERGO_PERF_FDS=instructions=x", NULL};
    CHECK(!ergo_profile_init(bad));
    char *other[] = {"ERGO_PERF_FDS=cache-misses=3", NULL};
    CHECK(!ergo_profile_init(other));

    /* Multiplexed: the count is short, so the profiler stays off. */
    int32_t mux = counter_file("ergo_profile_test.mux", 2, 1u, 1u, true);
    char env[64];
    env_fds(env, mux, mux);
    char *muxed[] = {env, NULL};
    CHECK(!ergo_profile_init(muxed));
    ErgoProfileReading r;
    CHECK(ergo_profile_read(&r) == ERGO_PROFILE_NO_COUNTER);
    (void)ergo_sys_close(mux);

    /* On: reads at init, outer begin, inner begin, inner end, outer end. */
    int32_t ins = counter_file("ergo_profile_test.ins", 5, 1000u, 10u, false);
    int32_t miss = counter_file("ergo_profile_test.miss", 5, 7u, 1u, false);
    env_fds(env, ins, miss);
    char *on[] = {"HOME=/nonexistent", env, "ERGO_STAGE_REGIONS=ergo_profile_test.regions", NULL};
    CHECK(ergo_profile_init(on) && ergo_profile_on());
    int32_t outer = ergo_profile_begin(ERGO_STR_LIT("outer \"q\""));
    int32_t inner = ergo_profile_begin(ERGO_STR_LIT("inner"));
    CHECK(outer == 0 && inner == 1);
    ergo_profile_end(outer); /* not the innermost: ignored */
    ergo_profile_end(inner);
    ergo_profile_end(outer);
    const char *want = "{\"events\":[\"instructions\",\"cache-misses\"],\"records\":["
                       "{\"seq\":0,\"cell\":\"outer \\\"q\\\"\",\"parent\":-1,\"begin\":[1010,8],\"end\":[1040,11]},"
                       "{\"seq\":1,\"cell\":\"inner\",\"parent\":0,\"begin\":[1020,9],\"end\":[1030,10]}]}\n";
    uint8_t text[512];
    size_t n = ergo_profile_text(text, sizeof text);
    CHECK(n < sizeof text && text_is(text, n, want));
    /* The outermost end wrote the same text to the regions file. */
    int64_t fd = ergo_sys_open("ergo_profile_test.regions", PROFILE_O_RDONLY, 0);
    CHECK(fd >= 0);
    uint8_t file[512];
    int64_t got = ergo_sys_read((int32_t)fd, file, sizeof file);
    CHECK(got == (int64_t)n && text_is(file, (size_t)got, want));
    (void)ergo_sys_close((int32_t)fd);
    (void)ergo_sys_close(ins);
    (void)ergo_sys_close(miss);
    ergo_profile_reset();
}

/* std/atomic's Int64 and Bool: the values, the results Swap and Add give,
   CompareAndSwap's decision, and that the cell every copy of a handle
   names is one cell (ergo_atomic.c). */
static void drop_atomic_handle(void *h) { ergo_rc_drop(h, *(ErgoDropFn *)h); }

static void test_atomic(void) {
    void *n = ergo_atomic_new_int64(7);
    CHECK(ergo_atomic_int64_load(n) == 7);
    ergo_atomic_int64_store(n, 10);
    CHECK(ergo_atomic_int64_load(n) == 10);
    CHECK(ergo_atomic_int64_add(n, 5) == 15);
    CHECK(ergo_atomic_int64_swap(n, 3) == 15);
    CHECK(ergo_atomic_int64_load(n) == 3);
    CHECK(ergo_atomic_int64_compare_and_swap(n, 3, 4));
    CHECK(ergo_atomic_int64_load(n) == 4);
    CHECK(!ergo_atomic_int64_compare_and_swap(n, 3, 5));
    CHECK(ergo_atomic_int64_load(n) == 4);
    CHECK(ergo_atomic_int64_add(n, -4) == 0);
    drop_atomic_handle(n);

    void *f = ergo_atomic_new_bool(true);
    CHECK(ergo_atomic_bool_load(f));
    ergo_atomic_bool_store(f, false);
    CHECK(!ergo_atomic_bool_load(f));
    CHECK(!ergo_atomic_bool_swap(f, true));
    CHECK(ergo_atomic_bool_load(f));
    CHECK(ergo_atomic_bool_compare_and_swap(f, true, false));
    CHECK(!ergo_atomic_bool_load(f));
    CHECK(!ergo_atomic_bool_compare_and_swap(f, true, true));
    CHECK(!ergo_atomic_bool_load(f));
    drop_atomic_handle(f);

    void *bf = ergo_atomic_new_bool(false);
    CHECK(!ergo_atomic_bool_load(bf));
    drop_atomic_handle(bf);
}

static bool arg_is(const char *a, const char *b) {
    size_t i = 0;
    while (a[i] != '\0' && a[i] == b[i]) {
        i++;
    }
    return a[i] == b[i];
}


#ifdef ERGO_RT_TEST_FULL
#include "ergo_sysno.h"

#if defined(__x86_64__)
enum { TEST_NR_DUP3 = 292, TEST_NR_WAIT4 = 61 };
#elif defined(__aarch64__)
enum { TEST_NR_DUP3 = 24, TEST_NR_WAIT4 = 260 };
#endif

enum { TEST_SIGCHLD = 17, TEST_EINTR = 4, TEST_AT_FDCWD = -100, TEST_O_RDWR = 2, TEST_LOCK_EX = 2, TEST_LOCK_NB = 4 };

int64_t ergo_sys_openat(int32_t dirfd, const char *path, int32_t flags, uint32_t mode);
int64_t ergo_sys_flock(int32_t fd, int32_t how);
int64_t ergo_host_cpath(const uint8_t *p, int64_t n, char out[4096]);
int64_t ergo_fs_mkdir(const uint8_t *p, int64_t n, int64_t perm);
int64_t ergo_fs_chmod(const uint8_t *p, int64_t n, int64_t perm);
int64_t ergo_fs_remove(const uint8_t *p, int64_t n);
int64_t ergo_fs_write_file(const uint8_t *p, int64_t n, const uint8_t *t, int64_t tn, int64_t perm, int64_t how);

typedef struct TestHostFileRes {
    int64_t slot;
    int64_t err;
} TestHostFileRes;

typedef struct TestRootWriteRes {
    int64_t slot;
    int64_t err;
    ErgoStr reason;
} TestRootWriteRes;

TestHostFileRes ergo_fs_file_op(int64_t slot, const uint8_t *p, int64_t n, int64_t perm, int64_t how);
TestRootWriteRes ergo_root_write(void *h, const uint8_t *p, int64_t n, const uint8_t *q, int64_t m, int64_t perm, int64_t how);

typedef struct TestHostEntry {
    ErgoSlice f;
    int64_t err;
    ErgoStr reason;
} TestHostEntry;

typedef struct TestHostPage {
    ErgoSlice names;
    ErgoSlice f;
    int64_t next;
    int64_t more;
    int64_t err;
    ErgoStr ename;
    ErgoStr reason;
} TestHostPage;

typedef struct TestHostResolved {
    ErgoStr v;
    int64_t err;
    ErgoStr reason;
} TestHostResolved;

typedef struct TestHostDone {
    int64_t err;
    ErgoStr reason;
} TestHostDone;

typedef struct TestHostLock {
    int64_t n;
    int64_t err;
    bool gate;
    ErgoStr reason;
} TestHostLock;

typedef struct TestRootOpen {
    void *h;
    int64_t err;
    ErgoStr reason;
} TestRootOpen;

typedef struct TestRootText {
    ErgoStr v;
    int64_t err;
    ErgoStr reason;
} TestRootText;

typedef struct TestRootStat {
    int64_t size;
    int64_t mode;
    int64_t err;
    ErgoStr reason;
} TestRootStat;

TestHostEntry ergo_fs_lstat_entry(const uint8_t *p, int64_t n);
TestHostPage ergo_fs_dir_page(const uint8_t *p, int64_t n, int64_t from, int64_t limit);
TestHostResolved ergo_fs_resolve(const uint8_t *p, int64_t n);
TestHostResolved ergo_fs_readlink(const uint8_t *p, int64_t n);
TestHostDone ergo_fs_symlink(const uint8_t *tp, int64_t tn, const uint8_t *p, int64_t n);
TestHostLock ergo_fs_lock(const uint8_t *p, int64_t n, int64_t wait);
void ergo_fs_unlock(int64_t n);
void ergo_root_drop_payload(void *h);
TestRootOpen ergo_root_open(const uint8_t *p, int64_t n);
void ergo_root_close(void *h);
TestRootText ergo_root_read_file(void *h, const uint8_t *p, int64_t n);
TestRootStat ergo_root_stat(void *h, const uint8_t *p, int64_t n, bool follow);
ErgoStr ergo_str_sub(const uint8_t *p, int64_t n, int64_t i, int64_t j);
void ergo_strs_drop(void *p);

typedef int64_t (*TestBoxedFn)(void *clo, const void *arg, void *out);
typedef struct TestClo {
    void *thunk;
    TestBoxedFn boxed;
    const ErgoTypeDesc *desc;
} TestClo;

typedef struct StaticTestClo {
    _Alignas(max_align_t) ErgoRCHeader hdr;
    TestClo clo;
} StaticTestClo;

typedef struct TaggedTestClo {
    TestClo clo;
    int64_t tag;
} TaggedTestClo;

typedef struct StaticTaggedClo {
    _Alignas(max_align_t) ErgoRCHeader hdr;
    TaggedTestClo body;
} StaticTaggedClo;

_Static_assert(offsetof(StaticTaggedClo, body) == sizeof(ErgoRCHeader),
               "StaticTaggedClo header precedes body");

static size_t test_cstr_len(const char *s) {
    size_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    return n;
}

static bool test_str_eq(ErgoStr s, const char *lit) {
    size_t n = test_cstr_len(lit);
    return s.len == (int64_t)n && (n == 0u || __builtin_memcmp(s.ptr, lit, n) == 0);
}

static bool test_buf_eq(const uint8_t *buf, size_t n, const char *lit) {
    size_t m = test_cstr_len(lit);
    return n == m && (m == 0u || __builtin_memcmp(buf, lit, m) == 0);
}

static void test_drop_str(ErgoStr s) {
    ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL);
}

static size_t test_read_all(int32_t fd, uint8_t *buf, size_t cap) {
    size_t n = 0;
    while (n < cap) {
        int64_t r = ergo_sys_read(fd, buf + n, cap - n);
        if (r == -TEST_EINTR) {
            continue;
        }
        if (r <= 0) {
            break;
        }
        n += (size_t)r;
    }
    return n;
}

typedef void (*TestChildFn)(void *arg, int32_t aux_fd);

static bool test_run_child(
    TestChildFn fn, void *arg, int *out_status,
    uint8_t *err_buf, size_t err_cap, size_t *out_err_len,
    uint8_t *aux_buf, size_t aux_cap, size_t *out_aux_len
) {
    int32_t ep[2] = {-1, -1};
    int32_t ap[2] = {-1, -1};
    if (ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)ep, 0, 0, 0, 0, 0) != 0) {
        return false;
    }
    if (ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)ap, 0, 0, 0, 0, 0) != 0) {
        (void)ergo_sys_close(ep[0]);
        (void)ergo_sys_close(ep[1]);
        return false;
    }
    int64_t pid = ergo_sys_call6(ERGO_NR_CLONE, TEST_SIGCHLD, 0, 0, 0, 0, 0);
    if (pid < 0) {
        (void)ergo_sys_close(ep[0]);
        (void)ergo_sys_close(ep[1]);
        (void)ergo_sys_close(ap[0]);
        (void)ergo_sys_close(ap[1]);
        return false;
    }
    if (pid == 0) {
        (void)ergo_sys_close(ep[0]);
        (void)ergo_sys_close(ap[0]);
        if (ep[1] != 2) {
            (void)ergo_sys_call6(TEST_NR_DUP3, ep[1], 2, 0, 0, 0, 0);
            (void)ergo_sys_close(ep[1]);
        }
        fn(arg, ap[1]);
        (void)ergo_sys_close(ap[1]);
        ergo_sys_exit(0);
    }
    (void)ergo_sys_close(ep[1]);
    (void)ergo_sys_close(ap[1]);
    *out_err_len = test_read_all(ep[0], err_buf, err_cap);
    *out_aux_len = test_read_all(ap[0], aux_buf, aux_cap);
    (void)ergo_sys_close(ep[0]);
    (void)ergo_sys_close(ap[0]);
    int32_t wstatus = 0;
    int64_t wr;
    do {
        wr = ergo_sys_call6(TEST_NR_WAIT4, pid, (int64_t)(uintptr_t)&wstatus, 0, 0, 0, 0);
    } while (wr == -TEST_EINTR);
    if (wr != pid || (wstatus & 0x7f) != 0) {
        return false;
    }
    *out_status = (wstatus >> 8) & 0xff;
    return true;
}

static int64_t g_test_set_ran = 0;

static int64_t test_set_clo_fn(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    g_test_set_ran++;
    return 0;
}

static int64_t test_transform_fn(void *clo, const void *arg, void *out) {
    (void)clo;
    int64_t x = *(const int64_t *)arg;
    if (x == 0) {
        uint8_t *p = (uint8_t *)ergo_rc_alloc(8u, 0u, 0u);
        __builtin_memcpy(p, "ok", 2u);
        ErgoStr s;
        s.ptr = p;
        s.len = 2;
        *(ErgoStr *)out = s;
        return 0;
    }
    *(int64_t *)out = 7;
    return 1;
}

static int64_t test_task_ok_fn(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    *(int64_t *)out = 42;
    return 0;
}

static int64_t g_test_exit_ran = 0;

static int64_t test_exit_noop_fn(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    g_test_exit_ran++;
    return 0;
}

static int32_t g_test_aux_fd = -1;

static int64_t test_exit_aux_fn(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    (void)ergo_sys_write(g_test_aux_fd, "ran", 3u);
    return 0;
}

static int64_t test_exit_second_defect_fn(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    ergo_exit_defect((const uint8_t *)"second\n", 7);
}

static int64_t g_exit_log[32];
static int64_t g_exit_log_len = 0;

static int64_t test_exit_log_fn(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    const TaggedTestClo *tc = (const TaggedTestClo *)clo;
    if (g_exit_log_len < 32) {
        g_exit_log[g_exit_log_len++] = tc->tag;
    }
    return 0;
}

static int64_t test_exit_aux_byte_fn(void *clo, const void *arg, void *out) {
    (void)arg;
    (void)out;
    const TaggedTestClo *tc = (const TaggedTestClo *)clo;
    uint8_t b = (uint8_t)tc->tag;
    (void)ergo_sys_write(g_test_aux_fd, &b, 1u);
    return 0;
}

static int64_t test_exit_reenter_spill_fn(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    static StaticTaggedClo inner[10] = {
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 100}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 101}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 102}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 103}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 104}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 105}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 106}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 107}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 108}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 109}},
    };
    ergo_exit_enter();
    for (int i = 0; i < 10; i++) {
        ergo_on_exit(&inner[i].body.clo);
    }
    ergo_exit_leave();
    return 0;
}

static void child_exit_defect_spilled(void *arg, int32_t aux_fd) {
    (void)arg;
    static StaticTaggedClo acts[10] = {
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '0'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '1'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '2'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '3'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '4'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '5'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '6'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '7'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '8'}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_aux_byte_fn, NULL}, '9'}},
    };
    g_test_aux_fd = aux_fd;
    ergo_exit_enter();
    for (int i = 0; i < 10; i++) {
        ergo_on_exit(&acts[i].body.clo);
    }
    ergo_exit_defect((const uint8_t *)"spill\n", 6);
}

static void child_transform_neg_limit(void *arg, int32_t aux_fd) {
    (void)arg;
    (void)aux_fd;
    TestClo clo = {NULL, test_task_ok_fn, NULL};
    ErgoSlice xs = {NULL, 0, 0};
    uint8_t out[32];
    ergo_tasks_transform(out, &ergo_desc_int64, &ergo_desc_int64, &xs, -5, &clo, 8u, 16u, 8u, 0u, -1);
}

static void child_exit_defect_runs_actions(void *arg, int32_t aux_fd) {
    (void)arg;
    static StaticTestClo s_clo = {ERGO_RC_STATIC_HEADER(sizeof(TestClo), 0u), {NULL, test_exit_aux_fn, NULL}};
    g_test_aux_fd = aux_fd;
    ergo_exit_enter();
    ergo_on_exit(&s_clo.clo);
    ergo_exit_defect((const uint8_t *)"boom\n", 5);
}

static void child_exit_defect_reports_first(void *arg, int32_t aux_fd) {
    (void)arg;
    (void)aux_fd;
    static StaticTestClo s_clo = {ERGO_RC_STATIC_HEADER(sizeof(TestClo), 0u), {NULL, test_exit_second_defect_fn, NULL}};
    ergo_exit_enter();
    ergo_on_exit(&s_clo.clo);
    ergo_exit_defect((const uint8_t *)"first\n", 6);
}

static void child_exit_defect_in_action(void *arg, int32_t aux_fd) {
    (void)arg;
    (void)aux_fd;
    static StaticTestClo s_clo = {ERGO_RC_STATIC_HEADER(sizeof(TestClo), 0u), {NULL, test_exit_second_defect_fn, NULL}};
    ergo_exit_enter();
    ergo_on_exit(&s_clo.clo);
    ergo_exit_leave();
}

static void child_assert_panic_head(void *arg, int32_t aux_fd) {
    (void)arg;
    (void)aux_fd;
    ergo_assert_failed((const uint8_t *)"assert failed", 13);
}

static void child_stdout_buffered(void *arg, int32_t aux_fd) {
    (void)arg;
    if (aux_fd != 1) {
        (void)ergo_sys_call6(TEST_NR_DUP3, aux_fd, 1, 0, 0, 0, 0);
    }
    for (int i = 0; i < 100; i++) {
        ergo_io_print((const uint8_t *)"ab", 2);
    }
    int64_t over = ergo_stdout_over_budget();
    ergo_stdout_flush();
    ergo_sys_exit(over != 0 ? 1 : 0);
}

typedef struct TestTransformOut {
    int64_t tag;
    ErgoSlice s;
    int64_t err;
} TestTransformOut;

typedef struct TestTaskExitOut {
    int64_t tag;
    ErgoStr err;
} TestTaskExitOut;

static void test_task_and_exit(void) {
    ErgoAllocStats before = ergo_alloc_stats();

    /* 1. Set.Stop closes admission */
    void *set = ergo_set_new(&ergo_desc_int64, 0, -1);
    ergo_set_stop(set);
    g_test_set_ran = 0;
    TestClo set_clo = {NULL, test_set_clo_fn, NULL};
    CHECK(ergo_set_go(set, &set_clo, 0u) == 1);
    CHECK(g_test_set_ran == 0);
    ergo_rc_drop(set, ergo_set_drop_payload);

    /* 2. Transform failure drops elements made before failure */
    int64_t *vals = (int64_t *)ergo_rc_alloc(2u * sizeof(int64_t), 0u, 0u);
    vals[0] = 0;
    vals[1] = 1;
    ErgoSlice xs = {vals, 2, 2};
    TestClo tr_clo = {NULL, test_transform_fn, NULL};
    TestTransformOut tr_out;
    __builtin_memset(&tr_out, 0, sizeof(tr_out));
    ergo_tasks_transform(&tr_out, &ergo_desc_int64, &ergo_desc_string, &xs, 1, &tr_clo,
                         (uint64_t)offsetof(TestTransformOut, s),
                         (uint64_t)offsetof(TestTransformOut, err),
                         (uint64_t)sizeof(int64_t), 0u, -1);
    CHECK(tr_out.tag == 1 && tr_out.err == 7);
    ergo_rc_drop(vals, NULL);

    /* 3. Task.Exit writes zero failure bytes when tag == 0 */
    TestClo ok_clo = {NULL, test_task_ok_fn, NULL};
    void *task = ergo_task_go(&ok_clo, &ergo_desc_int64, &ergo_desc_string, 0u, -1);
    TestTaskExitOut exit_out;
    __builtin_memset(&exit_out, 0xAA, sizeof(exit_out));
    ergo_task_exit(&exit_out, task, (uint64_t)offsetof(TestTaskExitOut, err));
    CHECK(exit_out.tag == 0 && exit_out.err.ptr == NULL && exit_out.err.len == 0);
    ergo_rc_drop(task, ergo_task_drop_payload);

    /* 4. OnExit takes a reference and drops it after running */
    TestClo *exit_clo = (TestClo *)ergo_rc_alloc(sizeof(TestClo), 0u, 0u);
    exit_clo->thunk = NULL;
    exit_clo->boxed = test_exit_noop_fn;
    exit_clo->desc = NULL;
    g_test_exit_ran = 0;
    ergo_exit_enter();
    ergo_on_exit(exit_clo);
    uint32_t rc_on_stack = ergo_rc_count(exit_clo);
    CHECK(rc_on_stack == 2u);
    if (rc_on_stack == 2u) {
        ergo_closure_drop(exit_clo);
    }
    ergo_exit_leave();
    CHECK(g_test_exit_ran == 1);
    CHECK(ergo_alloc_stats().live_blocks == before.live_blocks);

    /* 4b. Inline exit stack: zero heap allocations within ERGO_EXITS_INLINE,
       clean spill past 8 -> 16 -> 32, re-entrant spill inside leave, and
       settle back to inline with zero leaks. */
    static StaticTaggedClo tagged[18] = {
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 0}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 1}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 2}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 3}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 4}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 5}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 6}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 7}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 8}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 9}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 10}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 11}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 12}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 13}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 14}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 15}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 16}},
        {ERGO_RC_STATIC_HEADER(sizeof(TaggedTestClo), 0u), {{NULL, test_exit_log_fn, NULL}, 17}},
    };
    ErgoAllocStats inl_before = ergo_alloc_stats();
    g_exit_log_len = 0;
    for (int i = 0; i < 64; i++) {
        ergo_exit_enter();
        ergo_on_exit(&tagged[0].body.clo);
        ergo_exit_leave();
    }
    CHECK(g_exit_log_len == 32);
    /* Fill all ERGO_EXITS_INLINE (8) slots via 4 nested frames: 0 allocs and LIFO. */
    g_exit_log_len = 0;
    for (int i = 0; i < 4; i++) {
        ergo_exit_enter();
        ergo_on_exit(&tagged[i].body.clo);
    }
    for (int i = 0; i < 4; i++) {
        ergo_exit_leave();
    }
    ErgoAllocStats inl_after = ergo_alloc_stats();
    CHECK(inl_after.allocs == inl_before.allocs);
    CHECK(inl_after.live_blocks == inl_before.live_blocks);
    CHECK(g_exit_log_len == 4 && g_exit_log[0] == 3 && g_exit_log[1] == 2 &&
          g_exit_log[2] == 1 && g_exit_log[3] == 0);

    /* Spill across 8 -> 16 -> 32: 18 actions in one frame (19 slots). */
    g_exit_log_len = 0;
    ergo_exit_enter();
    for (int i = 0; i < 18; i++) {
        ergo_on_exit(&tagged[i].body.clo);
    }
    ergo_exit_leave();
    CHECK(g_exit_log_len == 18);
    for (int i = 0; i < 18; i++) {
        CHECK(g_exit_log[i] == 17 - i);
    }
    ErgoAllocStats after_spill = ergo_alloc_stats();
    CHECK(after_spill.live_blocks == before.live_blocks);

    /* After settling, shallow enter/on_exit/leave allocates 0 blocks again. */
    g_exit_log_len = 0;
    ergo_exit_enter();
    ergo_on_exit(&tagged[1].body.clo);
    ergo_exit_leave();
    CHECK(ergo_alloc_stats().allocs == after_spill.allocs);
    CHECK(g_exit_log_len == 1 && g_exit_log[0] == 1);

    /* Re-entrant spill during ergo_exit_leave: outer frame starts on inline_buf,
       inner action spills to heap, outer leave pops remaining action cleanly. */
    static StaticTestClo s_reenter = {ERGO_RC_STATIC_HEADER(sizeof(TestClo), 0u), {NULL, test_exit_reenter_spill_fn, NULL}};
    g_exit_log_len = 0;
    ergo_exit_enter();
    ergo_on_exit(&tagged[5].body.clo);
    ergo_on_exit(&s_reenter.clo);
    ergo_exit_leave();
    CHECK(g_exit_log_len == 11);
    for (int i = 0; i < 10; i++) {
        CHECK(g_exit_log[i] == 109 - i);
    }
    CHECK(g_exit_log[10] == 5);
    CHECK(ergo_alloc_stats().live_blocks == before.live_blocks);

    /* 5. Child-process checks for _Noreturn defect/assert paths */
    int st = 0;
    uint8_t eb[256];
    uint8_t ab[64];
    size_t el = 0, al = 0;

    CHECK(test_run_child(child_transform_neg_limit, NULL, &st, eb, sizeof(eb), &el, ab, sizeof(ab), &al));
    CHECK(st == 2 && test_buf_eq(eb, el, "panic: tasks.Transform: limit -5 is less than 1\n"));

    CHECK(test_run_child(child_exit_defect_runs_actions, NULL, &st, eb, sizeof(eb), &el, ab, sizeof(ab), &al));
    CHECK(st == 2 && test_buf_eq(eb, el, "boom\n") && test_buf_eq(ab, al, "ran"));

    CHECK(test_run_child(child_exit_defect_reports_first, NULL, &st, eb, sizeof(eb), &el, ab, sizeof(ab), &al));
    CHECK(st == 2 && test_buf_eq(eb, el, "first\n"));

    CHECK(test_run_child(child_exit_defect_in_action, NULL, &st, eb, sizeof(eb), &el, ab, sizeof(ab), &al));
    CHECK(st == 2 && test_buf_eq(eb, el, "second (in an exit action)\n"));

    CHECK(test_run_child(child_exit_defect_spilled, NULL, &st, eb, sizeof(eb), &el, ab, sizeof(ab), &al));
    CHECK(st == 2 && test_buf_eq(eb, el, "spill\n") && test_buf_eq(ab, al, "9876543210"));

    CHECK(test_run_child(child_assert_panic_head, NULL, &st, eb, sizeof(eb), &el, ab, sizeof(ab), &al));
    CHECK(st == 2 && test_buf_eq(eb, el, "panic: assert failed\n"));

    /* 6. Stdout buffering on a non-terminal fd, ergo_str_sub, and ergo_strs_drop */
    uint8_t out_b[256];
    size_t ol = 0;
    CHECK(test_run_child(child_stdout_buffered, NULL, &st, eb, sizeof(eb), &el, out_b, sizeof(out_b), &ol));
    CHECK(st == 0 && el == 0 && ol == 200u);

    ErgoStr sub = ergo_str_sub((const uint8_t *)"abcdef", 6, 2, 5);
    CHECK(test_str_eq(sub, "cde"));
    test_drop_str(sub);

    ErgoStr *arr = (ErgoStr *)ergo_rc_alloc(4u * sizeof(ErgoStr), 0u, 0u);
    for (int i = 0; i < 4; i++) {
        uint8_t *sp = (uint8_t *)ergo_rc_alloc(4u, 0u, 0u);
        __builtin_memcpy(sp, "elem", 4u);
        arr[i].ptr = sp;
        arr[i].len = 4;
    }
    ergo_rc_drop(arr, ergo_strs_drop);
    CHECK(ergo_alloc_stats().live_blocks == before.live_blocks);
}

static size_t test_make_path(char *dst, const char *dir, const char *name) {
    size_t dn = test_cstr_len(dir);
    size_t nn = test_cstr_len(name);
    __builtin_memcpy(dst, dir, dn);
    dst[dn] = '/';
    __builtin_memcpy(dst + dn + 1u, name, nn + 1u);
    return dn + 1u + nn;
}


static bool test_root_text(void *h, const char *name, const char *want) {
    TestRootText t = ergo_root_read_file(h, (const uint8_t *)name, (int64_t)test_cstr_len(name));
    bool ok = t.err == 0 && test_str_eq(t.v, want);
    test_drop_str(t.v);
    test_drop_str(t.reason);
    return ok;
}

static bool test_root_perm(void *h, const char *name, int64_t want) {
    TestRootStat st = ergo_root_stat(h, (const uint8_t *)name, (int64_t)test_cstr_len(name), false);
    bool ok = st.err == 0 && (st.mode & 0777) == want;
    test_drop_str(st.reason);
    return ok;
}

static bool test_root_write_escapes(void *h, const char *path, int64_t how) {
    uint8_t arg[4] = {'x', 'a', 'r', 'g'};
    TestRootWriteRes r = ergo_root_write(h, (const uint8_t *)path, (int64_t)test_cstr_len(path), arg, 4, 0600, how);
    bool ok = r.slot == -1 && r.err == -1 && test_str_eq(r.reason, "path escapes from parent");
    test_drop_str(r.reason);
    return ok;
}

static void child_unlock_check(void *arg, int32_t aux_fd) {
    (void)aux_fd;
    const char *lk = (const char *)arg;
    TestHostLock lc = ergo_fs_lock((const uint8_t *)lk, (int64_t)test_cstr_len(lk), 0);
    int code = (lc.err == 0 && lc.n > 0) ? 0 : 1;
    if (lc.n > 0) {
        ergo_fs_unlock(lc.n);
    }
    ergo_sys_exit(code);
}

static void test_fs_and_root(void) {
    ErgoAllocStats before = ergo_alloc_stats();

    /* 1. ergo_host_cpath refuses length >= HOST_PATH_MAX before copying */
    struct {
        char buf[4096];
        uint8_t guard[16];
    } cp;
    __builtin_memset(cp.guard, 0xA5, sizeof(cp.guard));
    uint8_t long_path[4096];
    __builtin_memset(long_path, 'a', sizeof(long_path));
    CHECK(ergo_host_cpath(long_path, 4096, cp.buf) == -36);
    CHECK(cp.guard[0] == 0xA5);

    char dir[64];
    const char *prefix = "ergo_rt_fs_";
    size_t pn = test_cstr_len(prefix);
    __builtin_memcpy(dir, prefix, pn);
    uint64_t pid = (uint64_t)ergo_sys_call6(ERGO_NR_GETPID, 0, 0, 0, 0, 0, 0);
    size_t dn = pn;
    char digits[20];
    int nd = 0;
    do {
        digits[nd++] = (char)('0' + (int)(pid % 10u));
        pid /= 10u;
    } while (pid != 0u);
    while (nd > 0) {
        dir[dn++] = digits[--nd];
    }
    dir[dn] = '\0';
    CHECK(ergo_fs_mkdir((const uint8_t *)dir, (int64_t)dn, 0700) == 0);

    char f[96], sub[96], lnk[96], f_sub[96], lk[96], gate[96];
    size_t fn = test_make_path(f, dir, "f");
    size_t subn = test_make_path(sub, dir, "sub");
    size_t lnkn = test_make_path(lnk, dir, "lnk");
    size_t fsubn = test_make_path(f_sub, dir, "f/x");
    size_t lkn = test_make_path(lk, dir, "lk");
    size_t gaten = test_make_path(gate, dir, "lk.gate");

    CHECK(ergo_fs_write_file((const uint8_t *)f, (int64_t)fn, (const uint8_t *)"hi", 2, 0600, 0) == 0);
    CHECK(ergo_fs_mkdir((const uint8_t *)sub, (int64_t)subn, 0700) == 0);

    /* 2. Symlink target/link order and LstatEntry kind == 2 */
    TestHostDone sd = ergo_fs_symlink((const uint8_t *)"f", 1, (const uint8_t *)lnk, (int64_t)lnkn);
    CHECK(sd.err == 0);
    test_drop_str(sd.reason);
    TestHostResolved rl = ergo_fs_readlink((const uint8_t *)lnk, (int64_t)lnkn);
    CHECK(rl.err == 0 && test_str_eq(rl.v, "f"));
    test_drop_str(rl.v);
    test_drop_str(rl.reason);

    TestHostEntry ent = ergo_fs_lstat_entry((const uint8_t *)lnk, (int64_t)lnkn);
    CHECK(ent.err == 0 && ent.f.len == 10 && ((const int64_t *)ent.f.ptr)[0] == 2);
    ergo_rc_drop(ent.f.ptr, NULL);
    test_drop_str(ent.reason);

    /* 3. DirPage skips "." and ".." */
    TestHostPage pg = ergo_fs_dir_page((const uint8_t *)dir, (int64_t)dn, 0, 16);
    CHECK(pg.err == 0 && pg.names.len >= 3);
    ErgoStr *pg_names = (ErgoStr *)pg.names.ptr;
    for (int64_t i = 0; i < pg.names.len; i++) {
        CHECK(!test_str_eq(pg_names[i], ".") && !test_str_eq(pg_names[i], ".."));
        test_drop_str(pg_names[i]);
    }
    ergo_rc_drop(pg.names.ptr, NULL);
    ergo_rc_drop(pg.f.ptr, NULL);
    test_drop_str(pg.ename);
    test_drop_str(pg.reason);

    /* 4. Resolve through a regular file fails ENOTDIR (20) */
    TestHostResolved rv = ergo_fs_resolve((const uint8_t *)f_sub, (int64_t)fsubn);
    CHECK(rv.err == 20);
    test_drop_str(rv.v);
    test_drop_str(rv.reason);

    /* 5. HostRoot contracts */
    TestRootOpen ro = ergo_root_open((const uint8_t *)dir, (int64_t)dn);
    CHECK(ro.err == 0);
    test_drop_str(ro.reason);

    TestRootText r_dotdot = ergo_root_read_file(ro.h, (const uint8_t *)"../f", 4);
    CHECK(r_dotdot.err == -1 && test_str_eq(r_dotdot.reason, "path escapes from parent"));
    test_drop_str(r_dotdot.v);
    test_drop_str(r_dotdot.reason);

    TestRootText r_abs = ergo_root_read_file(ro.h, (const uint8_t *)"/f", 2);
    CHECK(r_abs.err == -1 && test_str_eq(r_abs.reason, "path escapes from parent"));
    test_drop_str(r_abs.v);
    test_drop_str(r_abs.reason);

    TestRootStat r_slash = ergo_root_stat(ro.h, (const uint8_t *)"f/", 2, true);
    CHECK(r_slash.err == 20);
    test_drop_str(r_slash.reason);

    ergo_root_close(ro.h);
    TestRootText r_closed = ergo_root_read_file(ro.h, (const uint8_t *)"f", 1);
    CHECK(r_closed.err == -1 && test_str_eq(r_closed.reason, "file already closed"));
    test_drop_str(r_closed.v);
    test_drop_str(r_closed.reason);
    ergo_rc_drop(ro.h, ergo_root_drop_payload);

    /* 6. LockFile directory reopen, turn tracking, UnlockFile fd close, gate path */
    TestHostLock ld = ergo_fs_lock((const uint8_t *)sub, (int64_t)subn, 0);
    CHECK(ld.err == 0 && ld.n > 0);
    test_drop_str(ld.reason);
    ergo_fs_unlock(ld.n);

    TestHostLock l1 = ergo_fs_lock((const uint8_t *)lk, (int64_t)lkn, 0);
    CHECK(l1.err == 0 && l1.n > 0);
    test_drop_str(l1.reason);
    CHECK(ergo_fs_remove((const uint8_t *)lk, (int64_t)lkn) == 0);
    TestHostLock l2 = ergo_fs_lock((const uint8_t *)lk, (int64_t)lkn, 0);
    CHECK(l2.err == 0 && l2.n == -1 && !l2.gate);
    test_drop_str(l2.reason);
    ergo_fs_unlock(l1.n);

    TestHostLock l3 = ergo_fs_lock((const uint8_t *)lk, (int64_t)lkn, 0);
    CHECK(l3.err == 0 && l3.n > 0);
    test_drop_str(l3.reason);
    ergo_fs_unlock(l3.n);
    int st = 0;
    uint8_t eb[64];
    uint8_t ab[64];
    size_t el = 0, al = 0;
    CHECK(test_run_child(child_unlock_check, lk, &st, eb, sizeof(eb), &el, ab, sizeof(ab), &al));
    CHECK(st == 0);

    CHECK(ergo_fs_write_file((const uint8_t *)gate, (int64_t)gaten, (const uint8_t *)"", 0, 0444, 0) == 0);
    CHECK(ergo_fs_chmod((const uint8_t *)gate, (int64_t)gaten, 0444) == 0);
    int32_t ready_p[2] = {-1, -1};
    int32_t hold_p[2] = {-1, -1};
    CHECK(ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)ready_p, 0, 0, 0, 0, 0) == 0);
    CHECK(ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)hold_p, 0, 0, 0, 0, 0) == 0);
    int64_t cpid = ergo_sys_call6(ERGO_NR_CLONE, TEST_SIGCHLD, 0, 0, 0, 0, 0);
    CHECK(cpid >= 0);
    if (cpid == 0) {
        (void)ergo_sys_close(ready_p[0]);
        (void)ergo_sys_close(hold_p[1]);
        int64_t cfd = ergo_sys_openat(TEST_AT_FDCWD, lk, TEST_O_RDWR, 0);
        if (cfd >= 0) {
            (void)ergo_sys_flock((int32_t)cfd, TEST_LOCK_EX | TEST_LOCK_NB);
        }
        (void)ergo_sys_write(ready_p[1], "1", 1u);
        (void)ergo_sys_close(ready_p[1]);
        uint8_t ch = 0;
        (void)ergo_sys_read(hold_p[0], &ch, 1u);
        if (cfd >= 0) {
            (void)ergo_sys_close((int32_t)cfd);
        }
        (void)ergo_sys_close(hold_p[0]);
        ergo_sys_exit(0);
    }
    (void)ergo_sys_close(ready_p[1]);
    (void)ergo_sys_close(hold_p[0]);
    uint8_t ready_b = 0;
    CHECK(ergo_sys_read(ready_p[0], &ready_b, 1u) == 1);
    (void)ergo_sys_close(ready_p[0]);

    TestHostLock lg = ergo_fs_lock((const uint8_t *)lk, (int64_t)lkn, 0);
    CHECK(lg.n == -1 && lg.err == 13 && lg.gate);
    test_drop_str(lg.reason);

    (void)ergo_sys_close(hold_p[1]);
    int32_t wst = 0;
    int64_t wr;
    do {
        wr = ergo_sys_call6(TEST_NR_WAIT4, cpid, (int64_t)(uintptr_t)&wst, 0, 0, 0, 0);
    } while (wr == -TEST_EINTR);
    CHECK(wr == cpid);

    /* 7. Durable writes, exclusive create, file slots and root writes */
    char wd[96], wdm[96], wn[96], ex[96], none[96], app[96], dang[96];
    size_t wdn = test_make_path(wd, dir, "wd");
    size_t wdmn = test_make_path(wdm, dir, "wdm");
    size_t wnn = test_make_path(wn, dir, "wn");
    size_t exn = test_make_path(ex, dir, "ex");
    size_t nonen = test_make_path(none, dir, "none");
    size_t appn = test_make_path(app, dir, "app");
    size_t dangn = test_make_path(dang, dir, "dang");

    CHECK(ergo_fs_write_file((const uint8_t *)wd, (int64_t)wdn, (const uint8_t *)"old", 3, 0600, 1) == 0);
    CHECK(ergo_fs_write_file((const uint8_t *)wd, (int64_t)wdn, (const uint8_t *)"new", 3, 0, 3) == 0);
    CHECK(ergo_fs_write_file((const uint8_t *)wdm, (int64_t)wdmn, (const uint8_t *)"secret", 6, 0400, 4) == 0);
    CHECK(ergo_fs_write_file((const uint8_t *)wn, (int64_t)wnn, (const uint8_t *)"fresh", 5, 0600, 5) == 0);
    CHECK(ergo_fs_write_file((const uint8_t *)wn, (int64_t)wnn, (const uint8_t *)"second", 6, 0644, 5) == 17);
    CHECK(ergo_fs_write_file((const uint8_t *)wdm, (int64_t)wdmn, (const uint8_t *)"", 0, 0, 6) == 0);
    CHECK(ergo_fs_write_file((const uint8_t *)sub, (int64_t)subn, (const uint8_t *)"", 0, 0, 6) == 21);
    CHECK(ergo_fs_write_file((const uint8_t *)lnk, (int64_t)lnkn, (const uint8_t *)"", 0, 0, 6) == 0);
    CHECK(ergo_fs_write_file((const uint8_t *)sub, (int64_t)subn, (const uint8_t *)"", 0, 0, 7) == 0);
    CHECK(ergo_fs_write_file((const uint8_t *)f, (int64_t)fn, (const uint8_t *)"", 0, 0, 7) == 20);
    TestHostDone ds = ergo_fs_symlink((const uint8_t *)"missing", 7, (const uint8_t *)dang, (int64_t)dangn);
    CHECK(ds.err == 0);
    test_drop_str(ds.reason);
    CHECK(ergo_fs_write_file((const uint8_t *)dang, (int64_t)dangn, (const uint8_t *)"x", 1, 0600, 5) == 17);

    TestRootOpen rw = ergo_root_open((const uint8_t *)dir, (int64_t)dn);
    CHECK(rw.err == 0);
    test_drop_str(rw.reason);
    CHECK(test_root_text(rw.h, "wd", "new"));
    CHECK(test_root_perm(rw.h, "wd", 0600));
    CHECK(test_root_text(rw.h, "wdm", "secret"));
    CHECK(test_root_perm(rw.h, "wdm", 0400));
    CHECK(test_root_text(rw.h, "wn", "fresh"));
    CHECK(test_root_perm(rw.h, "wn", 0600));

    TestHostFileRes cr = ergo_fs_file_op(-1, (const uint8_t *)ex, (int64_t)exn, 0600, 0);
    CHECK(cr.err == 0 && cr.slot > 0);
    TestHostFileRes cr2 = ergo_fs_file_op(-1, (const uint8_t *)ex, (int64_t)exn, 0644, 0);
    CHECK(cr2.err == 17 && cr2.slot == -1);
    CHECK(ergo_fs_file_op(cr.slot, (const uint8_t *)"ab", 2, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(cr.slot, (const uint8_t *)"ab", 2, 0, 4).err == 0);
    CHECK(ergo_fs_file_op(cr.slot, (const uint8_t *)"ab", 2, 0, 5).err == 0);
    CHECK(ergo_fs_file_op(cr.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(ergo_fs_file_op(cr.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(ergo_fs_file_op(cr.slot, (const uint8_t *)"z", 1, 0, 3).err == 9);
    CHECK(ergo_fs_file_op(cr.slot, (const uint8_t *)"", 0, 0, 4).err == 9);
    CHECK(ergo_fs_file_op(cr.slot, (const uint8_t *)"", 0, 0, 5).err == 9);
    CHECK(test_root_text(rw.h, "ex", "ab"));
    CHECK(test_root_perm(rw.h, "ex", 0600));
    TestHostFileRes dc = ergo_fs_file_op(-1, (const uint8_t *)dang, (int64_t)dangn, 0600, 0);
    CHECK(dc.err == 17 && dc.slot == -1);

    TestHostFileRes om = ergo_fs_file_op(-1, (const uint8_t *)none, (int64_t)nonen, 0, 1);
    CHECK(om.err == 2 && om.slot == -1);
    TestRootStat ns = ergo_root_stat(rw.h, (const uint8_t *)"none", 4, false);
    CHECK(ns.err == 2);
    test_drop_str(ns.reason);
    TestHostFileRes oe = ergo_fs_file_op(-1, (const uint8_t *)ex, (int64_t)exn, 0, 1);
    CHECK(oe.err == 0 && oe.slot > 0);
    CHECK(ergo_fs_file_op(oe.slot, (const uint8_t *)"xy", 2, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(oe.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(test_root_text(rw.h, "ex", "xy"));
    CHECK(test_root_perm(rw.h, "ex", 0600));
    TestHostFileRes ol = ergo_fs_file_op(-1, (const uint8_t *)lnk, (int64_t)lnkn, 0, 1);
    CHECK(ol.err == 40 && ol.slot == -1);
    CHECK(test_root_text(rw.h, "f", "hi"));
    TestHostFileRes od = ergo_fs_file_op(-1, (const uint8_t *)sub, (int64_t)subn, 0, 1);
    CHECK(od.err == 21 && od.slot == -1);

    TestHostFileRes ap1 = ergo_fs_file_op(-1, (const uint8_t *)app, (int64_t)appn, 0600, 2);
    CHECK(ap1.err == 0 && ap1.slot > 0);
    CHECK(ergo_fs_file_op(ap1.slot, (const uint8_t *)"a", 1, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(ap1.slot, (const uint8_t *)"a", 1, 0, 5).err == 0);
    CHECK(ergo_fs_file_op(ap1.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(ergo_fs_file_op(ap1.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(test_root_text(rw.h, "app", "a"));
    CHECK(test_root_perm(rw.h, "app", 0600));
    TestHostFileRes ap2 = ergo_fs_file_op(-1, (const uint8_t *)app, (int64_t)appn, 0644, 2);
    CHECK(ap2.err == 0 && ap2.slot > 0);
    CHECK(ergo_fs_file_op(ap2.slot, (const uint8_t *)"b", 1, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(ap2.slot, (const uint8_t *)"b", 1, 0, 4).err == 0);
    CHECK(ergo_fs_file_op(ap2.slot, (const uint8_t *)"b", 1, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(ap2.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(test_root_text(rw.h, "app", "abb"));
    CHECK(test_root_perm(rw.h, "app", 0600));

    const char *links[][2] = {
        {"rlink", "rc"},
        {"dangroot", "missingroot"},
        {"resc", "../outside"},
        {"rapp", "rap"},
        {"rsub", "sub"},
    };
    for (size_t i = 0; i < sizeof links / sizeof links[0]; i++) {
        char lp[96];
        size_t lpn = test_make_path(lp, dir, links[i][0]);
        TestHostDone ls = ergo_fs_symlink((const uint8_t *)links[i][1], (int64_t)test_cstr_len(links[i][1]), (const uint8_t *)lp, (int64_t)lpn);
        CHECK(ls.err == 0);
        test_drop_str(ls.reason);
    }

    for (int64_t how = 0; how <= 8; how++) {
        CHECK(test_root_write_escapes(rw.h, "../f", how));
        CHECK(test_root_write_escapes(rw.h, "/f", how));
    }
    CHECK(test_root_write_escapes(rw.h, "resc", 2));
    CHECK(test_root_write_escapes(rw.h, "resc", 3));
    CHECK(test_root_write_escapes(rw.h, "resc", 4));
    CHECK(test_root_write_escapes(rw.h, "resc", 6));
    CHECK(test_root_write_escapes(rw.h, "resc", 7));

    TestRootWriteRes rcn = ergo_root_write(rw.h, (const uint8_t *)"rc", 2, (const uint8_t *)"", 0, 0600, 0);
    CHECK(rcn.err == 0 && rcn.slot > 0);
    test_drop_str(rcn.reason);
    TestRootWriteRes rcn2 = ergo_root_write(rw.h, (const uint8_t *)"rc", 2, (const uint8_t *)"", 0, 0644, 0);
    CHECK(rcn2.slot == -1 && rcn2.err == 17);
    test_drop_str(rcn2.reason);
    TestRootWriteRes rdc = ergo_root_write(rw.h, (const uint8_t *)"dangroot", 8, (const uint8_t *)"", 0, 0600, 0);
    CHECK(rdc.slot == -1 && rdc.err == 17);
    test_drop_str(rdc.reason);
    CHECK(ergo_fs_file_op(rcn.slot, (const uint8_t *)"root", 4, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(rcn.slot, (const uint8_t *)"root", 4, 0, 4).err == 0);
    CHECK(ergo_fs_file_op(rcn.slot, (const uint8_t *)"root", 4, 0, 5).err == 0);
    CHECK(ergo_fs_file_op(rcn.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(test_root_text(rw.h, "rc", "root"));
    CHECK(test_root_perm(rw.h, "rc", 0600));

    TestRootWriteRes roe = ergo_root_write(rw.h, (const uint8_t *)"rc", 2, (const uint8_t *)"", 0, 0, 1);
    CHECK(roe.err == 0 && roe.slot > 0);
    test_drop_str(roe.reason);
    CHECK(ergo_fs_file_op(roe.slot, (const uint8_t *)"new", 3, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(roe.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(test_root_text(rw.h, "rc", "new"));
    CHECK(test_root_perm(rw.h, "rc", 0600));
    TestRootWriteRes rnone = ergo_root_write(rw.h, (const uint8_t *)"none", 4, (const uint8_t *)"", 0, 0, 1);
    CHECK(rnone.slot == -1 && rnone.err == 2);
    test_drop_str(rnone.reason);
    TestRootWriteRes rlink = ergo_root_write(rw.h, (const uint8_t *)"rlink", 5, (const uint8_t *)"", 0, 0, 1);
    CHECK(rlink.slot == -1 && rlink.err == 40);
    test_drop_str(rlink.reason);
    TestRootWriteRes rdir = ergo_root_write(rw.h, (const uint8_t *)"sub", 3, (const uint8_t *)"", 0, 0, 1);
    CHECK(rdir.slot == -1 && rdir.err == 21);
    test_drop_str(rdir.reason);

    TestRootWriteRes rap = ergo_root_write(rw.h, (const uint8_t *)"rap", 3, (const uint8_t *)"", 0, 0600, 2);
    CHECK(rap.err == 0 && rap.slot > 0);
    test_drop_str(rap.reason);
    CHECK(ergo_fs_file_op(rap.slot, (const uint8_t *)"a", 1, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(rap.slot, (const uint8_t *)"a", 1, 0, 5).err == 0);
    CHECK(ergo_fs_file_op(rap.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    TestRootWriteRes rap2 = ergo_root_write(rw.h, (const uint8_t *)"rap", 3, (const uint8_t *)"", 0, 0644, 2);
    CHECK(rap2.err == 0 && rap2.slot > 0);
    test_drop_str(rap2.reason);
    CHECK(ergo_fs_file_op(rap2.slot, (const uint8_t *)"b", 1, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(rap2.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    TestRootWriteRes rap3 = ergo_root_write(rw.h, (const uint8_t *)"rapp", 4, (const uint8_t *)"", 0, 0644, 2);
    CHECK(rap3.err == 0 && rap3.slot > 0);
    test_drop_str(rap3.reason);
    CHECK(ergo_fs_file_op(rap3.slot, (const uint8_t *)"c", 1, 0, 3).err == 0);
    CHECK(ergo_fs_file_op(rap3.slot, (const uint8_t *)"", 0, 0, 6).err == 0);
    CHECK(test_root_text(rw.h, "rap", "abc"));
    CHECK(test_root_perm(rw.h, "rap", 0600));

    TestRootWriteRes rwn = ergo_root_write(rw.h, (const uint8_t *)"rn", 2, (const uint8_t *)"newf", 4, 0600, 5);
    CHECK(rwn.slot == -1 && rwn.err == 0);
    test_drop_str(rwn.reason);
    CHECK(test_root_text(rw.h, "rn", "newf"));
    CHECK(test_root_perm(rw.h, "rn", 0600));
    TestRootWriteRes rwn2 = ergo_root_write(rw.h, (const uint8_t *)"rn", 2, (const uint8_t *)"x", 1, 0644, 5);
    CHECK(rwn2.slot == -1 && rwn2.err == 17);
    test_drop_str(rwn2.reason);
    TestRootWriteRes rwdn = ergo_root_write(rw.h, (const uint8_t *)"dangroot", 8, (const uint8_t *)"x", 1, 0600, 5);
    CHECK(rwdn.slot == -1 && rwdn.err == 17);
    test_drop_str(rwdn.reason);
    TestRootWriteRes rro = ergo_root_write(rw.h, (const uint8_t *)"rro", 3, (const uint8_t *)"ro", 2, 0400, 5);
    CHECK(rro.slot == -1 && rro.err == 0);
    test_drop_str(rro.reason);
    CHECK(test_root_text(rw.h, "rro", "ro"));
    CHECK(test_root_perm(rw.h, "rro", 0400));

    TestRootWriteRes rw4 = ergo_root_write(rw.h, (const uint8_t *)"rwd", 3, (const uint8_t *)"one", 3, 0600, 4);
    CHECK(rw4.slot == -1 && rw4.err == 0);
    test_drop_str(rw4.reason);
    CHECK(test_root_text(rw.h, "rwd", "one"));
    CHECK(test_root_perm(rw.h, "rwd", 0600));
    TestRootWriteRes rw3 = ergo_root_write(rw.h, (const uint8_t *)"rwd", 3, (const uint8_t *)"two", 3, 0, 3);
    CHECK(rw3.slot == -1 && rw3.err == 0);
    test_drop_str(rw3.reason);
    CHECK(test_root_text(rw.h, "rwd", "two"));
    CHECK(test_root_perm(rw.h, "rwd", 0600));

    TestRootWriteRes rsf = ergo_root_write(rw.h, (const uint8_t *)"rro", 3, (const uint8_t *)"", 0, 0, 6);
    CHECK(rsf.slot == -1 && rsf.err == 0);
    test_drop_str(rsf.reason);
    TestRootWriteRes rsfd = ergo_root_write(rw.h, (const uint8_t *)"sub", 3, (const uint8_t *)"", 0, 0, 6);
    CHECK(rsfd.slot == -1 && rsfd.err == 21);
    test_drop_str(rsfd.reason);
    TestRootWriteRes rsfm = ergo_root_write(rw.h, (const uint8_t *)"none", 4, (const uint8_t *)"", 0, 0, 6);
    CHECK(rsfm.slot == -1 && rsfm.err == 2);
    test_drop_str(rsfm.reason);
    TestRootWriteRes rsfl = ergo_root_write(rw.h, (const uint8_t *)"rapp", 4, (const uint8_t *)"", 0, 0, 6);
    CHECK(rsfl.slot == -1 && rsfl.err == 0);
    test_drop_str(rsfl.reason);

    TestRootWriteRes rsd0 = ergo_root_write(rw.h, (const uint8_t *)".", 1, (const uint8_t *)"", 0, 0, 7);
    CHECK(rsd0.slot == -1 && rsd0.err == 0);
    test_drop_str(rsd0.reason);
    TestRootWriteRes rsd = ergo_root_write(rw.h, (const uint8_t *)"sub", 3, (const uint8_t *)"", 0, 0, 7);
    CHECK(rsd.slot == -1 && rsd.err == 0);
    test_drop_str(rsd.reason);
    TestRootWriteRes rsdl = ergo_root_write(rw.h, (const uint8_t *)"rsub", 4, (const uint8_t *)"", 0, 0, 7);
    CHECK(rsdl.slot == -1 && rsdl.err == 0);
    test_drop_str(rsdl.reason);
    TestRootWriteRes rsdf = ergo_root_write(rw.h, (const uint8_t *)"rn", 2, (const uint8_t *)"", 0, 0, 7);
    CHECK(rsdf.slot == -1 && rsdf.err == 20);
    test_drop_str(rsdf.reason);
    TestRootWriteRes rsdm = ergo_root_write(rw.h, (const uint8_t *)"none", 4, (const uint8_t *)"", 0, 0, 7);
    CHECK(rsdm.slot == -1 && rsdm.err == 2);
    test_drop_str(rsdm.reason);

    TestRootWriteRes rrn = ergo_root_write(rw.h, (const uint8_t *)"rren", 4, (const uint8_t *)"mov", 3, 0600, 5);
    CHECK(rrn.slot == -1 && rrn.err == 0);
    test_drop_str(rrn.reason);
    TestRootWriteRes rnm = ergo_root_write(rw.h, (const uint8_t *)"rren", 4, (const uint8_t *)"rren2", 5, 0, 8);
    CHECK(rnm.slot == -1 && rnm.err == 0);
    test_drop_str(rnm.reason);
    TestRootStat g1 = ergo_root_stat(rw.h, (const uint8_t *)"rren", 4, false);
    CHECK(g1.err == 2);
    test_drop_str(g1.reason);
    CHECK(test_root_text(rw.h, "rren2", "mov"));
    CHECK(test_root_perm(rw.h, "rren2", 0600));
    TestRootWriteRes rto = ergo_root_write(rw.h, (const uint8_t *)"rto", 3, (const uint8_t *)"old", 3, 0600, 5);
    CHECK(rto.slot == -1 && rto.err == 0);
    test_drop_str(rto.reason);
    TestRootWriteRes rrp = ergo_root_write(rw.h, (const uint8_t *)"rren2", 5, (const uint8_t *)"rto", 3, 0, 8);
    CHECK(rrp.slot == -1 && rrp.err == 0);
    test_drop_str(rrp.reason);
    CHECK(test_root_text(rw.h, "rto", "mov"));
    TestRootWriteRes rrm = ergo_root_write(rw.h, (const uint8_t *)"rren2", 5, (const uint8_t *)"rto", 3, 0, 8);
    CHECK(rrm.slot == -1 && rrm.err == 2);
    test_drop_str(rrm.reason);
    TestRootWriteRes rre = ergo_root_write(rw.h, (const uint8_t *)"rto", 3, (const uint8_t *)"../f", 4, 0, 8);
    CHECK(rre.slot == -1 && rre.err == -1 && test_str_eq(rre.reason, "path escapes from parent"));
    test_drop_str(rre.reason);
    CHECK(test_root_text(rw.h, "rto", "mov"));

    ergo_root_close(rw.h);
    TestRootWriteRes rclosed = ergo_root_write(rw.h, (const uint8_t *)".", 1, (const uint8_t *)"", 0, 0, 7);
    CHECK(rclosed.slot == -1 && rclosed.err == -1 && test_str_eq(rclosed.reason, "file already closed"));
    test_drop_str(rclosed.reason);
    ergo_rc_drop(rw.h, ergo_root_drop_payload);

    const char *made[] = {
        "rlink", "dangroot", "resc", "rapp", "rsub", "dang",
        "rto", "rn", "rc", "rwd", "rro", "rren2", "rren",
        "app", "ex", "wn", "wdm", "wd", "none", "rap",
    };
    for (size_t i = 0; i < sizeof made / sizeof made[0]; i++) {
        char mp[96];
        size_t mpn = test_make_path(mp, dir, made[i]);
        (void)ergo_fs_remove((const uint8_t *)mp, (int64_t)mpn);
    }

    (void)ergo_fs_remove((const uint8_t *)gate, (int64_t)gaten);
    (void)ergo_fs_remove((const uint8_t *)lk, (int64_t)lkn);
    (void)ergo_fs_remove((const uint8_t *)lnk, (int64_t)lnkn);
    (void)ergo_fs_remove((const uint8_t *)f, (int64_t)fn);
    (void)ergo_fs_remove((const uint8_t *)sub, (int64_t)subn);
    (void)ergo_fs_remove((const uint8_t *)dir, (int64_t)dn);

    CHECK(ergo_alloc_stats().live_blocks == before.live_blocks);
}

typedef struct LimitStepsCase {
    int64_t first;
    uint64_t pre;
    int64_t second;
    int64_t third;
    bool has_second;
    bool has_third;
    uint64_t ticks;
    uint32_t status;
    uint64_t limit;
} LimitStepsCase;

/* Runs on its own fiber: sets a step budget, takes pre steps, then
   optionally second and third budgets, and counts steps up to a bound
   (the bound only ends a broken no-budget run; a real budget ends the
   fiber with OverSteps before it). */
static void limit_steps_case_run(void *arg) {
    LimitStepsCase *c = (LimitStepsCase *)arg;
    ergo_task_limit_steps(c->first);
    for (uint64_t i = 0; i < c->pre; i++) {
        ergo_step();
        c->ticks++;
    }
    if (c->has_second) {
        ergo_task_limit_steps(c->second);
    }
    if (c->has_third) {
        ergo_task_limit_steps(c->third);
    }
    while (c->ticks < 1000u) {
        ergo_step();
        c->ticks++;
    }
}

static void limit_steps_cases_main(void *arg) {
    LimitStepsCase *cases = (LimitStepsCase *)arg;
    for (int i = 0; i < 3; i++) {
        ErgoFiber *f = ergo_spawn(limit_steps_case_run, &cases[i]);
        ErgoFiberResult res = ergo_join(f);
        cases[i].status = res.status;
        cases[i].limit = res.limit;
    }
}

static void test_task_limit_steps(void) {
    /* 1: a fresh budget of 10 lets 10 steps run and trips on the next.
       2: 100, 3 steps, then a tighter 5 leaves 5 more (total 8), and a
          looser 100 after it must not loosen the cap.
       3: nonpositive budgets (0, -7) leave the 5-step budget alone. */
    LimitStepsCase cases[3] = {
        { 10, 0u, 0, 0, false, false, 0u, 0u, 0u },
        { 100, 3u, 5, 100, true, true, 0u, 0u, 0u },
        { 5, 2u, 0, -7, true, true, 0u, 0u, 0u },
    };
    ErgoSchedConfig cfg;
    __builtin_memset(&cfg, 0, sizeof cfg);
    cfg.workers = 1u;
    CHECK(ergo_sched_run(&cfg, limit_steps_cases_main, cases, NULL) == 0);
    CHECK(cases[0].status == ERGO_FIBER_OVER_STEPS && cases[0].ticks == 10u && cases[0].limit == 10u);
    CHECK(cases[1].status == ERGO_FIBER_OVER_STEPS && cases[1].ticks == 8u && cases[1].limit == 8u);
    CHECK(cases[2].status == ERGO_FIBER_OVER_STEPS && cases[2].ticks == 5u && cases[2].limit == 5u);
}
#endif /* ERGO_RT_TEST_FULL */

int main(int argc, char **argv) {
    bool verbose_layout = false;
    bool skip_wide = false;
    for (int i = 1; i < argc; i++) {
        if (arg_is(argv[i], "--layout")) {
            verbose_layout = true;
        } else if (arg_is(argv[i], "--skip-wide")) {
            skip_wide = true;
        }
    }
    emit_and_check_layouts(verbose_layout);
    test_sys();
    test_env();
    test_alloc();
    test_rc_dup_drop_recursive();
    test_rc_shared_and_static();
    test_rc_reuse_or_alloc();
    if (!skip_wide) {
        test_rc_wide();
    }
    test_atomic();
    test_arena();
    test_profile();
#ifdef ERGO_RT_TEST_FULL
    test_task_and_exit();
    test_task_limit_steps();
    test_fs_and_root();
#endif
#ifndef ERGO_FREESTANDING
    test_actor_heap_limits();
    test_actor_isolation_and_steps();
#endif
    ErgoAllocStats st = ergo_alloc_stats();
    CHECK(st.live_blocks == 0u && st.live_bytes == 0u);
    CHECK(st.allocs == st.frees);

    if (g_failures != 0) {
        OUT_LIT(2, "ergo_rt_test: ");
        out_u64(2, (uint64_t)g_failures);
        OUT_LIT(2, " check(s) failed\n");
        return 1;
    }
    OUT_LIT(1, "ergo_rt_test: all checks passed (");
    out_u64(1, st.allocs);
    OUT_LIT(1, " blocks allocated and freed, 0 live)\n");
    return 0;
}
