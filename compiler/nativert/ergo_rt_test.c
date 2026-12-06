#include "ergo_rt.h"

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

    /* A freed block is the next one of its class (LIFO), and a large block's mapping goes back to the kernel */
    void *p = ergo_alloc(48u);
    ergo_free(p);
    CHECK(ergo_alloc(40u) == p);
    ergo_free(p);
    uint64_t mapped = ergo_alloc_stats().mapped_bytes;
    void *big = ergo_alloc(1u << 20);
    CHECK(ergo_alloc_stats().mapped_bytes > mapped);
    ergo_free(big);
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

int main(int argc, char **argv) {
    bool verbose_layout = (argc > 1 && arg_is(argv[1], "--layout"));
    emit_and_check_layouts(verbose_layout);
    test_sys();
    test_env();
    test_alloc();
    test_rc_dup_drop_recursive();
    test_rc_shared_and_static();
    test_rc_reuse_or_alloc();
    test_rc_wide();
    test_atomic();
    test_arena();
    test_profile();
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
