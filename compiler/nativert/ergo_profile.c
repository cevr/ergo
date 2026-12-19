/* std profile's C half (NB-PROFILER): the counter tree a measuring process
   hands the program (ERGO_PERF_FDS, internal/opcount's Tree.Spec) and the
   regions the program measures, written in internal/stage's regions format
   to ERGO_STAGE_REGIONS, as runtime/v1/profile does for a program on the Go
   route. Freestanding: system calls through ergo_sys, memory from
   ergo_alloc. One thread profiles. */

#include "ergo_rt.h"
#include "ergo_os.h"
#include "ergo_sysno.h"

enum {
    ERGO_PROFILE_HOST_OK = 0,
    ERGO_PROFILE_HOST_OFF = 1,
    ERGO_PROFILE_HOST_NO_COUNTER = 2
};

enum {
    ERGO_PROFILE_SAMPLE_OK = 0,
    ERGO_PROFILE_SAMPLE_NO_COUNTER = 1,
    ERGO_PROFILE_SAMPLE_NOT_ON_THIS_OS = 2,
    ERGO_PROFILE_SAMPLE_FAILED = 3
};

typedef struct ErgoProfileHostRead {
    int64_t status;
    uint64_t instructions;
    uint64_t cache_misses;
    ErgoStr event;
    ErgoStr reason;
} ErgoProfileHostRead;

typedef struct ErgoProfileSample {
    int64_t kind;
    int64_t status;
    uint64_t instructions;
    uint64_t cache_misses;
    uint64_t lost;
    uint64_t throttled;
    ErgoStr stdout_text;
    ErgoStr stderr_text;
    ErgoStr regions;
    ErgoStr samples;
    ErgoStr event;
    ErgoStr reason;
} ErgoProfileSample;

ErgoProfileHostRead ergo_profile_host_read(void);
ErgoProfileSample ergo_profile_sample(const uint8_t *req, int64_t req_len);

enum {
    PROFILE_O_WRONLY_CREAT_TRUNC_CLOEXEC = 01 | 0100 | 01000 | 02000000,
    PROFILE_TEXT_STEP = 4096
};

typedef struct ProfileSpan {
    uint8_t *name;
    int64_t name_len;
    int32_t parent;
    ErgoProfileReading begin;
    ErgoProfileReading end;
} ProfileSpan;

static struct {
    bool on;
    int32_t fds[2];           /* instructions, cache-misses; -1 when absent */
    char regions[4096];       /* the regions file's path, "" for none */
    ProfileSpan *spans;
    int32_t len, cap;
    int32_t *stack;
    int32_t depth, stack_cap;
} g_profile = {false, {-1, -1}, {0}, NULL, 0, 0, NULL, 0, 0};

#if defined(__linux__) && (defined(__x86_64__) || defined(__aarch64__))
static ErgoLock g_host_read_lock = ERGO_LOCK_INIT;
static struct {
    bool inited;
    int32_t fds[2];
    char why_not[4096];
    size_t why_len;
} g_host_read = {false, {-1, -1}, {0}, 0};
#endif

static bool prefix(const char *s, const char *p) {
    while (*p != 0) {
        if (*s++ != *p++) {
            return false;
        }
    }
    return true;
}

static size_t cstrlen(const char *s) {
    size_t n = 0;
    while (s[n] != 0) {
        n++;
    }
    return n;
}

/* parse_tree reads "instructions=3,cache-misses=4" into fds; false when it
   is malformed, names another event or no instructions counter. */
static bool parse_tree(const char *spec, int32_t fds[2]) {
    fds[0] = -1;
    fds[1] = -1;
    const char *s = spec;
    while (*s != 0) {
        int which;
        if (prefix(s, "instructions=")) {
            which = 0;
            s += 13;
        } else if (prefix(s, "cache-misses=")) {
            which = 1;
            s += 13;
        } else {
            return false;
        }
        if (*s < '0' || *s > '9') {
            return false;
        }
        int64_t fd = 0;
        while (*s >= '0' && *s <= '9') {
            fd = fd * 10 + (*s - '0');
            if (fd > 0x7fffffff) {
                return false;
            }
            s++;
        }
        fds[which] = (int32_t)fd;
        if (*s == ',') {
            s++;
        } else if (*s != 0) {
            return false;
        }
    }
    return fds[0] >= 0;
}

void ergo_profile_reset(void) {
    for (int32_t i = 0; i < g_profile.len; i++) {
        ergo_free(g_profile.spans[i].name);
    }
    if (g_profile.spans != NULL) {
        ergo_free(g_profile.spans);
    }
    if (g_profile.stack != NULL) {
        ergo_free(g_profile.stack);
    }
    g_profile.on = false;
    g_profile.fds[0] = -1;
    g_profile.fds[1] = -1;
    g_profile.regions[0] = 0;
    g_profile.spans = NULL;
    g_profile.len = 0;
    g_profile.cap = 0;
    g_profile.stack = NULL;
    g_profile.depth = 0;
    g_profile.stack_cap = 0;
#if defined(__linux__) && (defined(__x86_64__) || defined(__aarch64__))
    ergo_lock(&g_host_read_lock);
    g_host_read.inited = false;
    g_host_read.fds[0] = -1;
    g_host_read.fds[1] = -1;
    g_host_read.why_len = 0;
    g_host_read.why_not[0] = 0;
    ergo_unlock(&g_host_read_lock);
#endif
}

bool ergo_profile_init(char *const *envp) {
    ergo_profile_reset();
    const char *tree = NULL;
    for (size_t i = 0; envp != NULL && envp[i] != NULL; i++) {
        if (prefix(envp[i], "ERGO_PERF_FDS=")) {
            tree = envp[i] + 14;
        } else if (prefix(envp[i], "ERGO_STAGE_REGIONS=")) {
            const char *p = envp[i] + 19;
            size_t n = cstrlen(p);
            if (n < sizeof g_profile.regions) {
                for (size_t k = 0; k <= n; k++) {
                    g_profile.regions[k] = p[k];
                }
            }
        }
    }
    if (tree == NULL || !parse_tree(tree, g_profile.fds)) {
        g_profile.fds[0] = -1;
        g_profile.fds[1] = -1;
        return false;
    }
    ErgoProfileReading r;
    g_profile.on = ergo_profile_read(&r) == ERGO_PROFILE_OK;
    return g_profile.on;
}

bool ergo_profile_on(void) { return g_profile.on; }

/* read_count reads one counter: value, time enabled, time running. */
static int32_t read_count(int32_t fd, uint64_t *out) {
    uint64_t buf[3] = {0, 0, 0};
    int64_t n = ergo_sys_read(fd, buf, sizeof buf);
    if (n != (int64_t)sizeof buf) {
        return ERGO_PROFILE_OFF;
    }
    if (buf[1] == 0 || buf[2] < buf[1]) {
        return ERGO_PROFILE_NO_COUNTER;
    }
    *out = buf[0];
    return ERGO_PROFILE_OK;
}

int32_t ergo_profile_read(ErgoProfileReading *out) {
    out->instructions = 0;
    out->cache_misses = 0;
    if (g_profile.fds[0] < 0) {
        return ERGO_PROFILE_OFF;
    }
    int32_t r = read_count(g_profile.fds[0], &out->instructions);
    if (r != ERGO_PROFILE_OK) {
        return r;
    }
    if (g_profile.fds[1] >= 0) {
        r = read_count(g_profile.fds[1], &out->cache_misses);
    }
    return r;
}

static bool grow(void **p, int32_t *cap, size_t elem) {
    int32_t next = *cap == 0 ? 16 : *cap * 2;
    uint8_t *q = (uint8_t *)ergo_alloc((size_t)next * elem);
    if (q == NULL) {
        return false;
    }
    const uint8_t *old = (const uint8_t *)*p;
    for (size_t i = 0; i < (size_t)*cap * elem; i++) {
        q[i] = old[i];
    }
    if (*p != NULL) {
        ergo_free(*p);
    }
    *p = q;
    *cap = next;
    return true;
}

int32_t ergo_profile_begin(ErgoStr name) {
    if (!g_profile.on) {
        return -1;
    }
    if (g_profile.len == g_profile.cap && !grow((void **)&g_profile.spans, &g_profile.cap, sizeof(ProfileSpan))) {
        return -1;
    }
    if (g_profile.depth == g_profile.stack_cap && !grow((void **)&g_profile.stack, &g_profile.stack_cap, sizeof(int32_t))) {
        return -1;
    }
    uint8_t *copy = (uint8_t *)ergo_alloc(name.len > 0 ? (size_t)name.len : 1u);
    if (copy == NULL) {
        return -1;
    }
    for (int64_t i = 0; i < name.len; i++) {
        copy[i] = name.ptr[i];
    }
    ProfileSpan *s = &g_profile.spans[g_profile.len];
    s->name = copy;
    s->name_len = name.len;
    s->parent = g_profile.depth == 0 ? -1 : g_profile.stack[g_profile.depth - 1];
    (void)ergo_profile_read(&s->begin);
    s->end = s->begin;
    g_profile.stack[g_profile.depth++] = g_profile.len;
    return g_profile.len++;
}

static void write_regions(void) {
    if (g_profile.regions[0] == 0) {
        return;
    }
    size_t need = ergo_profile_text(NULL, 0);
    uint8_t *buf = (uint8_t *)ergo_alloc(need);
    if (buf == NULL) {
        return;
    }
    (void)ergo_profile_text(buf, need);
    int64_t fd = ergo_sys_open(g_profile.regions, PROFILE_O_WRONLY_CREAT_TRUNC_CLOEXEC, 0600);
    if (fd >= 0) {
        (void)ergo_write((int32_t)fd, buf, (int64_t)need);
        (void)ergo_sys_close((int32_t)fd);
    }
    ergo_free(buf);
}

void ergo_profile_end(int32_t span) {
    if (span < 0 || !g_profile.on || g_profile.depth == 0 || g_profile.stack[g_profile.depth - 1] != span) {
        return;
    }
    (void)ergo_profile_read(&g_profile.spans[span].end);
    g_profile.depth--;
    if (g_profile.depth == 0) {
        write_regions();
    }
}

/* The text writer: bytes past cap are counted, not written. */
typedef struct Out {
    uint8_t *buf;
    size_t cap, len;
} Out;

static void put(Out *o, const char *p, size_t n) {
    for (size_t i = 0; i < n; i++) {
        if (o->len < o->cap) {
            o->buf[o->len] = (uint8_t)p[i];
        }
        o->len++;
    }
}

static void puts_(Out *o, const char *p) { put(o, p, cstrlen(p)); }

static void put_u64(Out *o, uint64_t v) {
    char d[20];
    int n = 0;
    do {
        d[n++] = (char)('0' + v % 10);
        v /= 10;
    } while (v != 0);
    while (n > 0) {
        put(o, &d[--n], 1);
    }
}

static void put_i64(Out *o, int64_t v) {
    if (v < 0) {
        put(o, "-", 1);
        put_u64(o, (uint64_t)(-(v + 1)) + 1u);
    } else {
        put_u64(o, (uint64_t)v);
    }
}

/* put_quoted writes s as a JSON string: \" and \\ escaped, control bytes
   as \u00XX, every other byte as it is. */
static void put_quoted(Out *o, const uint8_t *s, int64_t n) {
    static const char hex[] = "0123456789abcdef";
    put(o, "\"", 1);
    for (int64_t i = 0; i < n; i++) {
        uint8_t c = s[i];
        if (c == '"' || c == '\\') {
            char e[2] = {'\\', (char)c};
            put(o, e, 2);
        } else if (c < 0x20) {
            char e[6] = {'\\', 'u', '0', '0', hex[c >> 4], hex[c & 15]};
            put(o, e, 6);
        } else {
            put(o, (const char *)&c, 1);
        }
    }
    put(o, "\"", 1);
}

size_t ergo_profile_text(uint8_t *buf, size_t cap) {
    Out o = {buf, buf == NULL ? 0 : cap, 0};
    puts_(&o, "{\"events\":[\"instructions\",\"cache-misses\"],\"records\":[");
    for (int32_t i = 0; i < g_profile.len; i++) {
        const ProfileSpan *s = &g_profile.spans[i];
        if (i > 0) {
            puts_(&o, ",");
        }
        puts_(&o, "{\"seq\":");
        put_i64(&o, i);
        puts_(&o, ",\"cell\":");
        put_quoted(&o, s->name, s->name_len);
        puts_(&o, ",\"parent\":");
        put_i64(&o, s->parent);
        puts_(&o, ",\"begin\":[");
        put_u64(&o, s->begin.instructions);
        puts_(&o, ",");
        put_u64(&o, s->begin.cache_misses);
        puts_(&o, "],\"end\":[");
        put_u64(&o, s->end.instructions);
        puts_(&o, ",");
        put_u64(&o, s->end.cache_misses);
        puts_(&o, "]}");
    }
    puts_(&o, "]}\n");
    return o.len;
}

/* ---- Host rows: ProfileRead and ProfileSample (runtime/v1/profile) ---- */

enum { PROFILE_HOST_BYTES = 0x5354u };

static _Noreturn void prof_oom(void) {
    static const char msg[] = "fatal error: runtime: out of memory\n";
    (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1u));
    ergo_sys_exit(2);
}

static ErgoStr prof_text(const uint8_t *p, int64_t n) {
    if (n < 0) {
        prof_oom();
    }
    uint8_t *q = (uint8_t *)ergo_rc_alloc((uint64_t)(n == 0 ? 1 : n), PROFILE_HOST_BYTES, 0u);
    if (q == NULL) {
        prof_oom();
    }
    if (n > 0 && p != NULL) {
        __builtin_memcpy(q, p, (size_t)n);
    }
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

static ErgoStr prof_cstr(const char *s) {
    if (s == NULL) {
        return prof_text(NULL, 0);
    }
    return prof_text((const uint8_t *)s, (int64_t)cstrlen(s));
}

#if !defined(__linux__) || (!defined(__x86_64__) && !defined(__aarch64__))

ErgoProfileHostRead ergo_profile_host_read(void) {
    ErgoProfileHostRead out;
    out.status = ERGO_PROFILE_HOST_OFF;
    out.instructions = 0;
    out.cache_misses = 0;
    out.event = prof_text(NULL, 0);
    out.reason = prof_cstr("NotOnThisOs: host has no perf_event_open");
    return out;
}

ErgoProfileSample ergo_profile_sample(const uint8_t *req, int64_t req_len) {
    (void)req;
    (void)req_len;
    ErgoProfileSample out;
    __builtin_memset(&out, 0, sizeof out);
    out.kind = ERGO_PROFILE_SAMPLE_NOT_ON_THIS_OS;
    out.stdout_text = prof_text(NULL, 0);
    out.stderr_text = prof_text(NULL, 0);
    out.regions = prof_text(NULL, 0);
    out.samples = prof_text(NULL, 0);
    out.event = prof_text(NULL, 0);
    out.reason = prof_cstr("NotOnThisOs: host has no perf_event_open");
    return out;
}

#else

#if defined(__x86_64__)
enum {
    PROF_NR_NEWFSTATAT = 262,
    PROF_NR_MKDIRAT = 258,
    PROF_NR_UNLINKAT = 263,
    PROF_NR_GETRANDOM = 318,
    PROF_NR_WAIT4 = 61,
    PROF_NR_EXECVE = 59,
    PROF_NR_CHDIR = 80,
    PROF_NR_SETPGID = 109,
    PROF_NR_DUP3 = 292,
    PROF_NR_PIDFD_OPEN = 434,
    PROF_NR_RT_SIGTIMEDWAIT = 128,
    PROF_NR_PERF_EVENT_OPEN = 298
};
#elif defined(__aarch64__)
enum {
    PROF_NR_NEWFSTATAT = 79,
    PROF_NR_MKDIRAT = 34,
    PROF_NR_UNLINKAT = 35,
    PROF_NR_GETRANDOM = 278,
    PROF_NR_WAIT4 = 260,
    PROF_NR_EXECVE = 221,
    PROF_NR_CHDIR = 49,
    PROF_NR_SETPGID = 154,
    PROF_NR_DUP3 = 24,
    PROF_NR_PIDFD_OPEN = 434,
    PROF_NR_RT_SIGTIMEDWAIT = 137,
    PROF_NR_PERF_EVENT_OPEN = 241
};
#endif

enum {
    PROF_AT_FDCWD = -100,
    PROF_AT_REMOVEDIR = 0x200,
    PROF_O_RDONLY = 0,
    PROF_O_CLOEXEC = 02000000,
    PROF_F_GETFD = 1,
    PROF_F_SETFD = 2,
    PROF_FD_CLOEXEC = 1,
    PROF_F_DUPFD_CLOEXEC = 1030,
    PROF_PROT_RW = 0x3,
    PROF_MAP_SHARED = 0x01,
    PROF_S_IFMT = 0170000,
    PROF_S_IFDIR = 0040000,
    PROF_SIGCHLD = 17,
    PROF_SIGKILL = 9,
    PROF_SIG_SETMASK = 2,
    PROF_POLLIN = 1,
    PROF_EPERM = 1,
    PROF_ENOENT = 2,
    PROF_EINTR = 4,
    PROF_EIO = 5,
    PROF_EBADF = 9,
    PROF_EAGAIN = 11,
    PROF_ENOMEM = 12,
    PROF_EACCES = 13,
    PROF_EEXIST = 17,
    PROF_ENOTDIR = 20,
    PROF_EINVAL = 22,
    PROF_EMFILE = 24,
    PROF_ENFILE = 23,
    PROF_ENAMETOOLONG = 36,
    PROF_EOPNOTSUPP = 95,
    PROF_PATH_MAX = 4096
};

enum {
    PROF_PERF_TYPE_HARDWARE = 0,
    PROF_PERF_HW_INSTRUCTIONS = 1,
    PROF_PERF_HW_CACHE_MISSES = 3,
    PROF_PERF_FORMAT_ENABLED = 1ULL << 0,
    PROF_PERF_FORMAT_RUNNING = 1ULL << 1,
    PROF_PERF_FLAG_DISABLED = 1ULL << 0,
    PROF_PERF_FLAG_INHERIT = 1ULL << 1,
    PROF_PERF_FLAG_EXCL_KERNEL = 1ULL << 5,
    PROF_PERF_FLAG_EXCL_HV = 1ULL << 6,
    PROF_PERF_FLAG_COMM = 1ULL << 9,
    PROF_PERF_FLAG_FREQ = 1ULL << 10,
    PROF_PERF_FLAG_ENABLE_EXEC = 1ULL << 12,
    PROF_PERF_FLAG_SAMPLE_ID_ALL = 1ULL << 18,
    PROF_PERF_FLAG_EXCL_CALLCHAIN_KERNEL = 1ULL << 21,
    PROF_PERF_FLAG_COMM_EXEC = 1ULL << 24,
    PROF_PERF_FLAG_USE_CLOCKID = 1ULL << 25,
    PROF_PERF_OPEN_CLOEXEC = 1ULL << 3,
    PROF_PERF_SAMPLE_IP = 1ULL << 0,
    PROF_PERF_SAMPLE_TID = 1ULL << 1,
    PROF_PERF_SAMPLE_TIME = 1ULL << 2,
    PROF_PERF_SAMPLE_CALLCHAIN = 1ULL << 5,
    PROF_PERF_SAMPLE_PERIOD = 1ULL << 8,
    PROF_PERF_RECORD_LOST = 2u,
    PROF_PERF_RECORD_COMM = 3u,
    PROF_PERF_RECORD_THROTTLE = 5u,
    PROF_PERF_RECORD_SAMPLE = 9u,
    PROF_PERF_RECORD_LOST_SAMPLES = 13u,
    PROF_PERF_MISC_COMM_EXEC = 1u << 13,
    PROF_PERF_CONTEXT_MAX = (~0ULL) - 4095ULL,
    PROF_CLOCK_MONOTONIC = 1,
    PROF_RING_PAGES = 8
};

typedef struct ProfPerfAttr {
    uint32_t type;
    uint32_t size;
    uint64_t config;
    uint64_t sample;
    uint64_t sample_type;
    uint64_t read_format;
    uint64_t flags;
    uint32_t wakeup_events;
    uint32_t bp_type;
    uint64_t config1;
    uint64_t config2;
    uint64_t branch_sample_type;
    uint64_t regs_user;
    uint32_t stack_user;
    int32_t clockid;
    uint64_t regs_intr;
    uint32_t aux_watermark;
    uint16_t sample_max_stack;
    uint16_t reserved2;
} ProfPerfAttr;

_Static_assert(sizeof(ProfPerfAttr) == 112, "ProfPerfAttr must be 112 bytes");

#if defined(__x86_64__)
typedef struct ProfKStat {
    uint64_t dev;
    uint64_t ino;
    uint64_t nlink;
    uint32_t mode;
    uint32_t uid;
    uint32_t gid;
    uint32_t pad0;
    uint64_t rdev;
    int64_t size;
    int64_t rest[12];
} ProfKStat;
#elif defined(__aarch64__)
typedef struct ProfKStat {
    uint64_t dev;
    uint64_t ino;
    uint32_t mode;
    uint32_t nlink;
    uint32_t uid;
    uint32_t gid;
    uint64_t rdev;
    uint64_t pad1;
    int64_t size;
    int64_t rest[12];
} ProfKStat;
#endif

typedef struct ProfBuf {
    char *b;
    size_t cap;
    size_t len;
} ProfBuf;

static void pb_put(ProfBuf *pb, const char *s, size_t n) {
    if (pb->cap == 0) {
        return;
    }
    for (size_t i = 0; i < n && pb->len + 1u < pb->cap; i++) {
        pb->b[pb->len++] = s[i];
    }
    pb->b[pb->len] = 0;
}

static void pb_lit(ProfBuf *pb, const char *s) { pb_put(pb, s, cstrlen(s)); }

static void pb_u64(ProfBuf *pb, uint64_t v) {
    char d[20];
    int n = 0;
    do {
        d[n++] = (char)('0' + v % 10u);
        v /= 10u;
    } while (v != 0u);
    while (n > 0) {
        pb_put(pb, &d[--n], 1u);
    }
}

static void pb_i64(ProfBuf *pb, int64_t v) {
    if (v < 0) {
        pb_put(pb, "-", 1u);
        pb_u64(pb, (uint64_t)(-(v + 1)) + 1u);
    } else {
        pb_u64(pb, (uint64_t)v);
    }
}

static void pb_errno(ProfBuf *pb, int64_t err) {
    switch (err) {
    case PROF_EPERM:
        pb_lit(pb, "operation not permitted");
        return;
    case PROF_ENOENT:
        pb_lit(pb, "no such file or directory");
        return;
    case PROF_EINTR:
        pb_lit(pb, "interrupted system call");
        return;
    case PROF_EIO:
        pb_lit(pb, "input/output error");
        return;
    case PROF_EBADF:
        pb_lit(pb, "bad file descriptor");
        return;
    case PROF_EAGAIN:
        pb_lit(pb, "resource temporarily unavailable");
        return;
    case PROF_ENOMEM:
        pb_lit(pb, "cannot allocate memory");
        return;
    case PROF_EACCES:
        pb_lit(pb, "permission denied");
        return;
    case PROF_ENOTDIR:
        pb_lit(pb, "not a directory");
        return;
    case PROF_EINVAL:
        pb_lit(pb, "invalid argument");
        return;
    case PROF_EMFILE:
        pb_lit(pb, "too many open files");
        return;
    case PROF_ENFILE:
        pb_lit(pb, "too many open files in system");
        return;
    case PROF_ENAMETOOLONG:
        pb_lit(pb, "file name too long");
        return;
    case PROF_EOPNOTSUPP:
        pb_lit(pb, "operation not supported");
        return;
    default:
        pb_lit(pb, "errno ");
        pb_i64(pb, err);
        return;
    }
}

static bool mem_eq(const char *a, const char *b, size_t n) {
    for (size_t i = 0; i < n; i++) {
        if (a[i] != b[i]) {
            return false;
        }
    }
    return true;
}

static const char *event_name_of(int i) {
    return i == 0 ? "instructions:u" : "cache-misses:u";
}

/* parse_host_tree matches runtime/v1/profile/profile.go's treeFds. */
static bool parse_host_tree(const char *spec, int32_t fds[2], char *why, size_t why_cap, size_t *why_len) {
    fds[0] = -1;
    fds[1] = -1;
    ProfBuf pb = {why, why_cap, 0};
    if (why_cap > 0) {
        why[0] = 0;
    }
    if (spec == NULL || spec[0] == 0) {
        pb_lit(&pb, "ERGO_PERF_FDS is unset: no counter tree was handed over");
        *why_len = pb.len;
        return false;
    }
    const char *p = spec;
    for (;;) {
        const char *comma = p;
        while (*comma != 0 && *comma != ',') {
            comma++;
        }
        const char *eq = p;
        while (eq < comma && *eq != '=') {
            eq++;
        }
        if (eq == comma) {
            pb_lit(&pb, "ERGO_PERF_FDS=");
            pb_lit(&pb, spec);
            pb_lit(&pb, ": want EVENT=FD,...");
            *why_len = pb.len;
            return false;
        }
        const char *fp = eq + 1;
        bool neg = false;
        if (fp < comma && (*fp == '+' || *fp == '-')) {
            neg = (*fp == '-');
            fp++;
        }
        if (fp == comma) {
            pb_lit(&pb, "ERGO_PERF_FDS=");
            pb_lit(&pb, spec);
            pb_lit(&pb, ": want EVENT=FD,...");
            *why_len = pb.len;
            return false;
        }
        uint64_t val = 0;
        bool bad_fd = false;
        while (fp < comma) {
            if (*fp < '0' || *fp > '9') {
                bad_fd = true;
                break;
            }
            if (val > 0x7fffffffULL) {
                bad_fd = true;
                break;
            }
            val = val * 10u + (uint64_t)(*fp - '0');
            if (val > 0x7fffffffULL) {
                bad_fd = true;
                break;
            }
            fp++;
        }
        if (bad_fd || neg) {
            pb_lit(&pb, "ERGO_PERF_FDS=");
            pb_lit(&pb, spec);
            pb_lit(&pb, ": want EVENT=FD,...");
            *why_len = pb.len;
            return false;
        }
        size_t nlen = (size_t)(eq - p);
        if (nlen == 12u && mem_eq(p, "instructions", 12u)) {
            fds[0] = (int32_t)val;
        } else if (nlen == 12u && mem_eq(p, "cache-misses", 12u)) {
            fds[1] = (int32_t)val;
        } else {
            pb_lit(&pb, "ERGO_PERF_FDS=");
            pb_lit(&pb, spec);
            pb_lit(&pb, ": unknown event ");
            pb_put(&pb, p, nlen);
            *why_len = pb.len;
            return false;
        }
        if (*comma == 0) {
            break;
        }
        p = comma + 1;
    }
    if (fds[0] < 0) {
        pb_lit(&pb, "ERGO_PERF_FDS=");
        pb_lit(&pb, spec);
        pb_lit(&pb, ": no instructions counter");
        *why_len = pb.len;
        return false;
    }
    *why_len = 0;
    return true;
}

static bool read_count_detail(int32_t fd, uint64_t *out, char *reason, size_t cap, size_t *rlen) {
    uint64_t buf[3] = {0, 0, 0};
    int64_t n = ergo_sys_read(fd, buf, sizeof buf);
    ProfBuf pb = {reason, cap, 0};
    if (cap > 0) {
        reason[0] = 0;
    }
    if (n != (int64_t)sizeof buf) {
        pb_lit(&pb, "read ");
        pb_i64(&pb, n < 0 ? -1 : n);
        pb_lit(&pb, " bytes of 24: ");
        if (n < 0) {
            pb_errno(&pb, -n);
        } else {
            pb_lit(&pb, "<nil>");
        }
        *rlen = pb.len;
        return false;
    }
    uint64_t value = buf[0];
    uint64_t enabled = buf[1];
    uint64_t running = buf[2];
    if (enabled == 0u) {
        pb_lit(&pb, "the counter was never enabled: the program was not exec'd under it");
        *rlen = pb.len;
        return false;
    }
    if (running < enabled) {
        pb_lit(&pb, "Multiplexed: the counter ran ");
        pb_u64(&pb, running);
        pb_lit(&pb, " of ");
        pb_u64(&pb, enabled);
        pb_lit(&pb, " ns enabled, so the count is short");
        *rlen = pb.len;
        return false;
    }
    *out = value;
    *rlen = 0;
    return true;
}

ErgoProfileHostRead ergo_profile_host_read(void) {
    ErgoProfileHostRead out;
    out.status = ERGO_PROFILE_HOST_OFF;
    out.instructions = 0;
    out.cache_misses = 0;
    out.event = prof_text(NULL, 0);
    out.reason = prof_text(NULL, 0);

    int32_t fds[2] = {-1, -1};
    char why[4096];
    size_t why_len = 0;

    ergo_lock(&g_host_read_lock);
    if (!g_host_read.inited) {
        const char *spec = ergo_os_env_n((const uint8_t *)"ERGO_PERF_FDS", 13);
        if (parse_host_tree(spec, g_host_read.fds, g_host_read.why_not, sizeof g_host_read.why_not, &g_host_read.why_len)) {
            for (int i = 0; i < 2; i++) {
                if (g_host_read.fds[i] >= 0) {
                    int64_t fl = ergo_sys_call6(ERGO_NR_FCNTL, g_host_read.fds[i], PROF_F_GETFD, 0, 0, 0, 0);
                    if (fl >= 0) {
                        (void)ergo_sys_call6(ERGO_NR_FCNTL, g_host_read.fds[i], PROF_F_SETFD, fl | PROF_FD_CLOEXEC, 0, 0, 0);
                    }
                }
            }
        }
        g_host_read.inited = true;
    }
    fds[0] = g_host_read.fds[0];
    fds[1] = g_host_read.fds[1];
    why_len = g_host_read.why_len;
    if (why_len > 0u) {
        __builtin_memcpy(why, g_host_read.why_not, why_len);
    }
    ergo_unlock(&g_host_read_lock);

    if (why_len > 0u) {
        out.status = ERGO_PROFILE_HOST_OFF;
        ergo_rc_drop((void *)(uintptr_t)out.reason.ptr, NULL);
        out.reason = prof_text((const uint8_t *)why, (int64_t)why_len);
        return out;
    }

    for (int i = 0; i < 2; i++) {
        if (fds[i] < 0) {
            continue;
        }
        uint64_t val = 0;
        char rbuf[256];
        size_t rlen = 0;
        if (!read_count_detail(fds[i], &val, rbuf, sizeof rbuf, &rlen)) {
            const char *ev = event_name_of(i);
            out.status = ERGO_PROFILE_HOST_NO_COUNTER;
            out.instructions = 0;
            out.cache_misses = 0;
            ergo_rc_drop((void *)(uintptr_t)out.event.ptr, NULL);
            ergo_rc_drop((void *)(uintptr_t)out.reason.ptr, NULL);
            out.event = prof_cstr(ev);
            out.reason = prof_text((const uint8_t *)rbuf, (int64_t)rlen);
            return out;
        }
        if (i == 0) {
            out.instructions = val;
        } else {
            out.cache_misses = val;
        }
    }
    out.status = ERGO_PROFILE_HOST_OK;
    return out;
}

/* ---- Sampler and child execution (ProfileSample) ---- */

typedef struct ProfXPoll {
    int32_t fd;
    int16_t events;
    int16_t revents;
} ProfXPoll;

typedef struct ProfXTime {
    int64_t sec;
    int64_t nsec;
} ProfXTime;

typedef struct ProfXBuf {
    uint8_t *p;
    int64_t len;
    int64_t cap;
} ProfXBuf;

static void xbuf_append(ProfXBuf *b, const uint8_t *data, int64_t n) {
    if (n <= 0) {
        return;
    }
    if (b->len + n > b->cap) {
        int64_t next = b->cap == 0 ? 4096 : b->cap;
        while (next < b->len + n) {
            next *= 2;
        }
        uint8_t *q = (uint8_t *)ergo_alloc((size_t)next);
        if (q == NULL) {
            prof_oom();
        }
        if (b->len > 0 && b->p != NULL) {
            __builtin_memcpy(q, b->p, (size_t)b->len);
        }
        if (b->p != NULL) {
            ergo_free(b->p);
        }
        b->p = q;
        b->cap = next;
    }
    __builtin_memcpy(b->p + b->len, data, (size_t)n);
    b->len += n;
}

static void xbuf_read(ProfXBuf *b, int32_t fd, bool *open) {
    uint8_t tmp[4096];
    int64_t r;
    do {
        r = ergo_sys_read(fd, tmp, sizeof tmp);
    } while (r == -PROF_EINTR);
    if (r > 0) {
        xbuf_append(b, tmp, r);
        return;
    }
    if (r == 0 || r != -PROF_EAGAIN) {
        *open = false;
    }
}

static ErgoStr xbuf_take_str(ProfXBuf *b) {
    ErgoStr s = prof_text(b->p, b->len);
    if (b->p != NULL) {
        ergo_free(b->p);
    }
    b->p = NULL;
    b->len = 0;
    b->cap = 0;
    return s;
}

static void xbuf_free(ProfXBuf *b) {
    if (b->p != NULL) {
        ergo_free(b->p);
    }
    b->p = NULL;
    b->len = 0;
    b->cap = 0;
}

static void xclose(int32_t fd) {
    if (fd >= 0) {
        (void)ergo_sys_close(fd);
    }
}

static int64_t now_ns(void) {
    ProfXTime t = {0, 0};
    (void)ergo_sys_call6(ERGO_NR_CLOCK_GETTIME, PROF_CLOCK_MONOTONIC, (int64_t)(uintptr_t)&t, 0, 0, 0, 0);
    return t.sec * 1000000000LL + t.nsec;
}

static bool has_nul(const uint8_t *p, int64_t n) {
    for (int64_t i = 0; i < n; i++) {
        if (p[i] == 0) {
            return true;
        }
    }
    return false;
}

static bool req_field(const uint8_t *p, int64_t n, int64_t *at, const uint8_t **out, int64_t *on) {
    int64_t i = *at;
    int64_t len = 0;
    if (i >= n || p[i] < '0' || p[i] > '9') {
        return false;
    }
    while (i < n && p[i] >= '0' && p[i] <= '9') {
        if (len > (INT64_MAX - 9) / 10) {
            return false;
        }
        len = len * 10 + (p[i] - '0');
        i++;
    }
    if (i >= n || p[i] != ':' || len > n - (i + 1)) {
        return false;
    }
    i++;
    *out = p + i;
    *on = len;
    *at = i + len;
    return true;
}

static char *push_cstr(uint8_t **at, const uint8_t *p, int64_t n) {
    char *s = (char *)(void *)*at;
    if (n > 0) {
        __builtin_memcpy(s, p, (size_t)n);
    }
    s[n] = 0;
    *at += n + 1;
    return s;
}

static bool starts_with_bytes(const uint8_t *p, int64_t n, const char *lit, int64_t ln) {
    if (n < ln) {
        return false;
    }
    return mem_eq((const char *)p, lit, (size_t)ln);
}

static int64_t read_small_file(const char *path, char *buf, size_t cap) {
    int64_t fd;
    do {
        fd = ergo_sys_call6(ERGO_NR_OPENAT, PROF_AT_FDCWD, (int64_t)(uintptr_t)path, PROF_O_RDONLY | PROF_O_CLOEXEC, 0, 0, 0);
    } while (fd == -PROF_EINTR);
    if (fd < 0) {
        return fd;
    }
    size_t total = 0;
    while (total < cap) {
        int64_t r = ergo_sys_read((int32_t)fd, buf + total, cap - total);
        if (r == -PROF_EINTR) {
            continue;
        }
        if (r <= 0) {
            break;
        }
        total += (size_t)r;
    }
    (void)ergo_sys_close((int32_t)fd);
    return (int64_t)total;
}

static size_t get_page_size(void) {
    uint64_t buf[64];
    int64_t n = read_small_file("/proc/self/auxv", (char *)buf, sizeof buf);
    if (n > 0) {
        size_t words = (size_t)n / sizeof(uint64_t);
        for (size_t i = 0; i + 1u < words; i += 2u) {
            if (buf[i] == 6u /* AT_PAGESZ */ && buf[i + 1u] >= 4096u) {
                return (size_t)buf[i + 1u];
            }
            if (buf[i] == 0u) {
                break;
            }
        }
    }
    return 4096u;
}

static uint64_t sample_rate_hz(void) {
    char buf[64];
    int64_t n = read_small_file("/proc/sys/kernel/perf_event_max_sample_rate", buf, sizeof buf - 1u);
    if (n <= 0) {
        return 1000u;
    }
    buf[n] = 0;
    size_t i = 0;
    while (i < (size_t)n && (buf[i] == ' ' || buf[i] == '\n' || buf[i] == '\r' || buf[i] == '\t')) {
        i++;
    }
    if (i >= (size_t)n || buf[i] < '0' || buf[i] > '9') {
        return 1000u;
    }
    uint64_t v = 0;
    while (i < (size_t)n && buf[i] >= '0' && buf[i] <= '9') {
        if (v > (UINT64_MAX - 9u) / 10u) {
            return 1000u;
        }
        v = v * 10u + (uint64_t)(buf[i] - '0');
        i++;
    }
    return v == 0u ? 1000u : v;
}

static bool parse_online_cpus(int32_t **out_cpus, int32_t *out_n) {
    char buf[1024];
    int64_t n = read_small_file("/sys/devices/system/cpu/online", buf, sizeof buf - 1u);
    if (n <= 0) {
        return false;
    }
    while (n > 0 && (buf[n - 1] == '\n' || buf[n - 1] == '\r' || buf[n - 1] == ' ')) {
        n--;
    }
    buf[n] = 0;
    if (n == 0) {
        return false;
    }
    int32_t *cpus = NULL;
    int32_t count = 0;
    int32_t cap = 0;
    const char *p = buf;
    for (;;) {
        if (*p < '0' || *p > '9') {
            if (cpus != NULL) {
                ergo_free(cpus);
            }
            return false;
        }
        int64_t a = 0;
        while (*p >= '0' && *p <= '9') {
            a = a * 10 + (*p - '0');
            if (a > 0x7fffffff) {
                ergo_free(cpus);
                return false;
            }
            p++;
        }
        int64_t b = a;
        if (*p == '-') {
            p++;
            if (*p < '0' || *p > '9') {
                ergo_free(cpus);
                return false;
            }
            b = 0;
            while (*p >= '0' && *p <= '9') {
                b = b * 10 + (*p - '0');
                if (b > 0x7fffffff) {
                    ergo_free(cpus);
                    return false;
                }
                p++;
            }
        }
        for (int64_t c = a; c <= b; c++) {
            if (count == cap) {
                int32_t next = cap == 0 ? 16 : cap * 2;
                int32_t *q = (int32_t *)ergo_alloc((size_t)next * sizeof(int32_t));
                if (q == NULL) {
                    ergo_free(cpus);
                    prof_oom();
                }
                if (count > 0) {
                    __builtin_memcpy(q, cpus, (size_t)count * sizeof(int32_t));
                }
                if (cpus != NULL) {
                    ergo_free(cpus);
                }
                cpus = q;
                cap = next;
            }
            cpus[count++] = (int32_t)c;
        }
        if (*p == ',') {
            p++;
        } else if (*p == 0) {
            break;
        } else {
            ergo_free(cpus);
            return false;
        }
    }
    *out_cpus = cpus;
    *out_n = count;
    return count > 0;
}

typedef struct ProfSampleRec {
    uint32_t pid;
    uint64_t time;
    uint64_t weight;
    int64_t chain_off;
    int64_t chain_len;
} ProfSampleRec;

typedef struct ProfExecRec {
    uint32_t pid;
    uint64_t time;
} ProfExecRec;

typedef struct ProfSampler {
    int32_t *fds;
    uint8_t **rings;
    int32_t n_cpus;
    size_t page_size;
    size_t ring_size;
    uint8_t *rec_buf;
    size_t rec_cap;
    ProfSampleRec *samples;
    int64_t nsamples;
    int64_t cap_samples;
    uint64_t *chains;
    int64_t nchains;
    int64_t cap_chains;
    ProfExecRec *execs;
    int64_t nexecs;
    int64_t cap_execs;
    uint64_t lost;
    uint64_t throttled;
} ProfSampler;

static uint16_t read_u16(const uint8_t *p) {
    uint16_t v;
    __builtin_memcpy(&v, p, sizeof v);
    return v;
}

static uint32_t read_u32(const uint8_t *p) {
    uint32_t v;
    __builtin_memcpy(&v, p, sizeof v);
    return v;
}

static uint64_t read_u64(const uint8_t *p) {
    uint64_t v;
    __builtin_memcpy(&v, p, sizeof v);
    return v;
}

static void sampler_push_chain_word(ProfSampler *s, uint64_t w) {
    if (s->nchains == s->cap_chains) {
        int64_t next = s->cap_chains == 0 ? 256 : s->cap_chains * 2;
        uint64_t *q = (uint64_t *)ergo_alloc((size_t)next * sizeof(uint64_t));
        if (q == NULL) {
            prof_oom();
        }
        if (s->nchains > 0) {
            __builtin_memcpy(q, s->chains, (size_t)s->nchains * sizeof(uint64_t));
        }
        if (s->chains != NULL) {
            ergo_free(s->chains);
        }
        s->chains = q;
        s->cap_chains = next;
    }
    s->chains[s->nchains++] = w;
}

static void sampler_push_sample(ProfSampler *s, ProfSampleRec rec) {
    if (s->nsamples == s->cap_samples) {
        int64_t next = s->cap_samples == 0 ? 64 : s->cap_samples * 2;
        ProfSampleRec *q = (ProfSampleRec *)ergo_alloc((size_t)next * sizeof(ProfSampleRec));
        if (q == NULL) {
            prof_oom();
        }
        if (s->nsamples > 0) {
            __builtin_memcpy(q, s->samples, (size_t)s->nsamples * sizeof(ProfSampleRec));
        }
        if (s->samples != NULL) {
            ergo_free(s->samples);
        }
        s->samples = q;
        s->cap_samples = next;
    }
    s->samples[s->nsamples++] = rec;
}

static void sampler_record_exec(ProfSampler *s, uint32_t pid, uint64_t at) {
    for (int64_t i = 0; i < s->nexecs; i++) {
        if (s->execs[i].pid == pid) {
            if (at > s->execs[i].time) {
                s->execs[i].time = at;
            }
            return;
        }
    }
    if (s->nexecs == s->cap_execs) {
        int64_t next = s->cap_execs == 0 ? 16 : s->cap_execs * 2;
        ProfExecRec *q = (ProfExecRec *)ergo_alloc((size_t)next * sizeof(ProfExecRec));
        if (q == NULL) {
            prof_oom();
        }
        if (s->nexecs > 0) {
            __builtin_memcpy(q, s->execs, (size_t)s->nexecs * sizeof(ProfExecRec));
        }
        if (s->execs != NULL) {
            ergo_free(s->execs);
        }
        s->execs = q;
        s->cap_execs = next;
    }
    s->execs[s->nexecs].pid = pid;
    s->execs[s->nexecs].time = at;
    s->nexecs++;
}

static uint64_t sampler_exec_since(const ProfSampler *s, uint32_t pid) {
    for (int64_t i = 0; i < s->nexecs; i++) {
        if (s->execs[i].pid == pid) {
            return s->execs[i].time;
        }
    }
    return 0u;
}

static void sampler_record(ProfSampler *s, uint32_t typ, uint16_t misc, const uint8_t *rec, size_t rlen) {
    switch (typ) {
    case PROF_PERF_RECORD_SAMPLE: {
        if (rlen < 48u) {
            return;
        }
        uint64_t ip = read_u64(rec + 8);
        uint32_t pid = read_u32(rec + 16);
        uint64_t at = read_u64(rec + 24);
        uint64_t period = read_u64(rec + 32);
        uint64_t nr = read_u64(rec + 40);
        if (nr > (rlen - 48u) / 8u) {
            return;
        }
        int64_t off = s->nchains;
        sampler_push_chain_word(s, ip);
        for (uint64_t i = 0; i < nr; i++) {
            uint64_t pc = read_u64(rec + 48u + 8u * i);
            if (pc >= PROF_PERF_CONTEXT_MAX || (s->nchains - off == 1 && pc == ip)) {
                continue;
            }
            sampler_push_chain_word(s, pc);
        }
        ProfSampleRec sr;
        sr.pid = pid;
        sr.time = at;
        sr.weight = period;
        sr.chain_off = off;
        sr.chain_len = s->nchains - off;
        sampler_push_sample(s, sr);
        break;
    }
    case PROF_PERF_RECORD_COMM:
        if ((misc & PROF_PERF_MISC_COMM_EXEC) != 0u && rlen >= 24u) {
            uint32_t pid = read_u32(rec + 8);
            uint64_t at = read_u64(rec + rlen - 8u);
            sampler_record_exec(s, pid, at);
        }
        break;
    case PROF_PERF_RECORD_LOST:
    case PROF_PERF_RECORD_LOST_SAMPLES:
        if (rlen >= 24u) {
            s->lost += read_u64(rec + 16);
        } else {
            s->lost++;
        }
        break;
    case PROF_PERF_RECORD_THROTTLE:
        s->throttled++;
        break;
    default:
        break;
    }
}

static void sampler_drain(ProfSampler *s) {
    size_t data_len = s->ring_size - s->page_size;
    if (data_len == 0u) {
        return;
    }
    for (int32_t i = 0; i < s->n_cpus; i++) {
        uint8_t *ring = s->rings[i];
        if (ring == NULL) {
            continue;
        }
        uint64_t head = __atomic_load_n((uint64_t *)(void *)(ring + 1024), __ATOMIC_ACQUIRE);
        uint64_t tail = __atomic_load_n((uint64_t *)(void *)(ring + 1032), __ATOMIC_RELAXED);
        const uint8_t *data = ring + s->page_size;
        while (tail < head) {
            uint8_t hdr[8];
            for (size_t k = 0; k < 8u; k++) {
                hdr[k] = data[(tail + k) % data_len];
            }
            uint32_t typ = read_u32(hdr);
            uint16_t misc = read_u16(hdr + 4);
            uint16_t size = read_u16(hdr + 6);
            if (size < 8u || (size_t)size > data_len) {
                break;
            }
            if ((size_t)size > s->rec_cap) {
                size_t next = s->rec_cap == 0u ? 4096u : s->rec_cap;
                while (next < (size_t)size) {
                    next *= 2u;
                }
                uint8_t *q = (uint8_t *)ergo_alloc(next);
                if (q == NULL) {
                    prof_oom();
                }
                if (s->rec_buf != NULL) {
                    ergo_free(s->rec_buf);
                }
                s->rec_buf = q;
                s->rec_cap = next;
            }
            for (size_t k = 0; k < (size_t)size; k++) {
                s->rec_buf[k] = data[(tail + k) % data_len];
            }
            sampler_record(s, typ, misc, s->rec_buf, (size_t)size);
            tail += size;
        }
        __atomic_store_n((uint64_t *)(void *)(ring + 1032), tail, __ATOMIC_RELEASE);
    }
}

static void sampler_close(ProfSampler *s) {
    for (int32_t i = 0; i < s->n_cpus; i++) {
        if (s->rings != NULL && s->rings[i] != NULL) {
            (void)ergo_sys_munmap(s->rings[i], s->ring_size);
            s->rings[i] = NULL;
        }
        if (s->fds != NULL && s->fds[i] >= 0) {
            (void)ergo_sys_close(s->fds[i]);
            s->fds[i] = -1;
        }
    }
}

static void sampler_free(ProfSampler *s) {
    sampler_close(s);
    if (s->fds != NULL) {
        ergo_free(s->fds);
    }
    if (s->rings != NULL) {
        ergo_free(s->rings);
    }
    if (s->rec_buf != NULL) {
        ergo_free(s->rec_buf);
    }
    if (s->samples != NULL) {
        ergo_free(s->samples);
    }
    if (s->chains != NULL) {
        ergo_free(s->chains);
    }
    if (s->execs != NULL) {
        ergo_free(s->execs);
    }
    __builtin_memset(s, 0, sizeof *s);
}

static bool open_sampler(ProfSampler *s, char *reason, size_t rcap) {
    __builtin_memset(s, 0, sizeof *s);
    int32_t *cpus = NULL;
    int32_t n_cpus = 0;
    if (!parse_online_cpus(&cpus, &n_cpus)) {
        ProfBuf pb = {reason, rcap, 0};
        pb_lit(&pb, "read /sys/devices/system/cpu/online");
        return false;
    }
    s->n_cpus = n_cpus;
    s->page_size = get_page_size();
    s->ring_size = (size_t)(1u + PROF_RING_PAGES) * s->page_size;
    s->fds = (int32_t *)ergo_alloc((size_t)n_cpus * sizeof(int32_t));
    s->rings = (uint8_t **)ergo_alloc((size_t)n_cpus * sizeof(uint8_t *));
    if (s->fds == NULL || s->rings == NULL) {
        ergo_free(cpus);
        prof_oom();
    }
    for (int32_t i = 0; i < n_cpus; i++) {
        s->fds[i] = -1;
        s->rings[i] = NULL;
    }
    uint64_t freq = sample_rate_hz() / 2u;
    if (freq < 1u) {
        freq = 1u;
    }
    for (int32_t i = 0; i < n_cpus; i++) {
        ProfPerfAttr attr;
        __builtin_memset(&attr, 0, sizeof attr);
        attr.type = PROF_PERF_TYPE_HARDWARE;
        attr.size = (uint32_t)sizeof attr;
        attr.config = PROF_PERF_HW_INSTRUCTIONS;
        attr.sample = freq;
        attr.sample_type = PROF_PERF_SAMPLE_IP | PROF_PERF_SAMPLE_TID | PROF_PERF_SAMPLE_TIME |
                           PROF_PERF_SAMPLE_CALLCHAIN | PROF_PERF_SAMPLE_PERIOD;
        attr.flags = PROF_PERF_FLAG_DISABLED | PROF_PERF_FLAG_INHERIT | PROF_PERF_FLAG_EXCL_KERNEL |
                     PROF_PERF_FLAG_EXCL_HV | PROF_PERF_FLAG_COMM | PROF_PERF_FLAG_FREQ |
                     PROF_PERF_FLAG_ENABLE_EXEC | PROF_PERF_FLAG_SAMPLE_ID_ALL | PROF_PERF_FLAG_COMM_EXEC |
                     PROF_PERF_FLAG_USE_CLOCKID | PROF_PERF_FLAG_EXCL_CALLCHAIN_KERNEL;
        attr.clockid = PROF_CLOCK_MONOTONIC;
        attr.sample_max_stack = 64u;
        int64_t fd = ergo_sys_call6(PROF_NR_PERF_EVENT_OPEN, (int64_t)(uintptr_t)&attr, 0, cpus[i], -1, PROF_PERF_OPEN_CLOEXEC, 0);
        if (fd < 0) {
            ProfBuf pb = {reason, rcap, 0};
            pb_lit(&pb, "perf_event_open: ");
            pb_errno(&pb, -fd);
            ergo_free(cpus);
            sampler_free(s);
            return false;
        }
        s->fds[i] = (int32_t)fd;
        int64_t r = ergo_sys_call6(ERGO_NR_MMAP, 0, (int64_t)s->ring_size, PROF_PROT_RW, PROF_MAP_SHARED, fd, 0);
        if (r < 0 && r >= -4095) {
            ProfBuf pb = {reason, rcap, 0};
            pb_lit(&pb, "mmap of cpu ");
            pb_i64(&pb, cpus[i]);
            pb_lit(&pb, "'s ring of samples: ");
            pb_errno(&pb, -r);
            pb_lit(&pb, " (perf_event_mlock_kb)");
            ergo_free(cpus);
            sampler_free(s);
            return false;
        }
        s->rings[i] = (uint8_t *)(uintptr_t)r;
    }
    ergo_free(cpus);
    return true;
}

static bool make_scratch_dir_in(const char *base, size_t blen, char scratch[PROF_PATH_MAX], char regions[PROF_PATH_MAX]) {
    static const char hex[] = "0123456789abcdef";
    while (blen > 1u && base[blen - 1u] == '/') {
        blen--;
    }
    if (blen == 0u || blen + 48u >= PROF_PATH_MAX) {
        return false;
    }
    for (int attempt = 0; attempt < 16; attempt++) {
        uint64_t rnd = 0;
        if (ergo_sys_call6(PROF_NR_GETRANDOM, (int64_t)(uintptr_t)&rnd, sizeof rnd, 0, 0, 0, 0) != (int64_t)sizeof rnd) {
            rnd = (uint64_t)now_ns() ^ ((uint64_t)ergo_sys_call6(ERGO_NR_GETPID, 0, 0, 0, 0, 0, 0) << 16) ^ (uint64_t)attempt;
        }
        ProfBuf pb = {scratch, PROF_PATH_MAX, 0};
        pb_put(&pb, base, blen);
        if (blen != 1u || base[0] != '/') {
            pb_lit(&pb, "/");
        }
        pb_lit(&pb, "ergo-profile-");
        for (int s = 60; s >= 0; s -= 4) {
            char c = hex[(rnd >> s) & 15u];
            pb_put(&pb, &c, 1u);
        }
        int64_t r = ergo_sys_call6(PROF_NR_MKDIRAT, PROF_AT_FDCWD, (int64_t)(uintptr_t)scratch, 0700, 0, 0, 0);
        if (r == 0) {
            ProfBuf rp = {regions, PROF_PATH_MAX, 0};
            pb_lit(&rp, scratch);
            pb_lit(&rp, "/regions.json");
            return true;
        }
        if (r != -PROF_EEXIST) {
            return false;
        }
    }
    return false;
}

static bool make_scratch_dir(char scratch[PROF_PATH_MAX], char regions[PROF_PATH_MAX]) {
    const char *tmp = ergo_os_env_n((const uint8_t *)"TMPDIR", 6);
    if (tmp != NULL && tmp[0] != 0 && make_scratch_dir_in(tmp, cstrlen(tmp), scratch, regions)) {
        return true;
    }
    if (make_scratch_dir_in("/tmp", 4u, scratch, regions)) {
        return true;
    }
    return make_scratch_dir_in(".", 1u, scratch, regions);
}

static void remove_scratch_dir(const char *scratch, const char *regions) {
    (void)ergo_sys_call6(PROF_NR_UNLINKAT, PROF_AT_FDCWD, (int64_t)(uintptr_t)regions, 0, 0, 0, 0);
    (void)ergo_sys_call6(PROF_NR_UNLINKAT, PROF_AT_FDCWD, (int64_t)(uintptr_t)scratch, PROF_AT_REMOVEDIR, 0, 0, 0);
}

static int64_t onto_fd(int32_t from, int32_t to) {
    if (from == to) {
        return 0;
    }
    int64_t r;
    do {
        r = ergo_sys_call6(PROF_NR_DUP3, from, to, 0, 0, 0, 0);
    } while (r == -PROF_EINTR);
    return r < 0 ? r : 0;
}

static int64_t child_setup_tree_fds(int32_t tree[2]) {
    int32_t t0 = tree[0];
    int32_t t1 = tree[1];
    if (t1 == 3) {
        int64_t nf = ergo_sys_call6(ERGO_NR_FCNTL, t1, PROF_F_DUPFD_CLOEXEC, 5, 0, 0, 0);
        if (nf < 0) {
            return nf;
        }
        if (t1 != t0) {
            (void)ergo_sys_close(t1);
        }
        t1 = (int32_t)nf;
    }
    if (t0 == 3) {
        int64_t fl = ergo_sys_call6(ERGO_NR_FCNTL, 3, PROF_F_GETFD, 0, 0, 0, 0);
        if (fl < 0) {
            return fl;
        }
        int64_t sr = ergo_sys_call6(ERGO_NR_FCNTL, 3, PROF_F_SETFD, fl & ~PROF_FD_CLOEXEC, 0, 0, 0);
        if (sr < 0) {
            return sr;
        }
    } else {
        int64_t r = onto_fd(t0, 3);
        if (r < 0) {
            return r;
        }
        if (t0 > 4 && t0 != t1) {
            (void)ergo_sys_close(t0);
        }
    }
    if (t1 == 4) {
        int64_t fl = ergo_sys_call6(ERGO_NR_FCNTL, 4, PROF_F_GETFD, 0, 0, 0, 0);
        if (fl < 0) {
            return fl;
        }
        int64_t sr = ergo_sys_call6(ERGO_NR_FCNTL, 4, PROF_F_SETFD, fl & ~PROF_FD_CLOEXEC, 0, 0, 0);
        if (sr < 0) {
            return sr;
        }
    } else {
        int64_t r = onto_fd(t1, 4);
        if (r < 0) {
            return r;
        }
        if (t1 > 4) {
            (void)ergo_sys_close(t1);
        }
    }
    return 0;
}

static ErgoProfileSample sample_empty(int64_t kind) {
    ErgoProfileSample out;
    __builtin_memset(&out, 0, sizeof out);
    out.kind = kind;
    out.stdout_text = prof_text(NULL, 0);
    out.stderr_text = prof_text(NULL, 0);
    out.regions = prof_text(NULL, 0);
    out.samples = prof_text(NULL, 0);
    out.event = prof_text(NULL, 0);
    out.reason = prof_text(NULL, 0);
    return out;
}

static ErgoProfileSample sample_fail(const char *reason) {
    ErgoProfileSample out = sample_empty(ERGO_PROFILE_SAMPLE_FAILED);
    ergo_rc_drop((void *)(uintptr_t)out.reason.ptr, NULL);
    out.reason = prof_cstr(reason);
    return out;
}

static ErgoProfileSample sample_no_counter(const char *ev, const char *reason) {
    ErgoProfileSample out = sample_empty(ERGO_PROFILE_SAMPLE_NO_COUNTER);
    ergo_rc_drop((void *)(uintptr_t)out.event.ptr, NULL);
    ergo_rc_drop((void *)(uintptr_t)out.reason.ptr, NULL);
    out.event = prof_cstr(ev);
    out.reason = prof_cstr(reason);
    return out;
}

static int64_t reap_child(int64_t pid) {
    int32_t st = 0;
    int64_t r;
    do {
        r = ergo_sys_call6(PROF_NR_WAIT4, pid, (int64_t)(uintptr_t)&st, 0, 0, 0, 0);
    } while (r == -PROF_EINTR);
    if (r < 0) {
        return 1;
    }
    if ((st & 0x7f) == 0) {
        return (st >> 8) & 0xff;
    }
    return 128 + (st & 0x7f);
}

static void read_regions_file(const char *path, ProfXBuf *out) {
    int64_t fd;
    do {
        fd = ergo_sys_call6(ERGO_NR_OPENAT, PROF_AT_FDCWD, (int64_t)(uintptr_t)path, PROF_O_RDONLY | PROF_O_CLOEXEC, 0, 0, 0);
    } while (fd == -PROF_EINTR);
    if (fd < 0) {
        return;
    }
    uint8_t tmp[4096];
    for (;;) {
        int64_t r = ergo_sys_read((int32_t)fd, tmp, sizeof tmp);
        if (r == -PROF_EINTR) {
            continue;
        }
        if (r <= 0) {
            break;
        }
        xbuf_append(out, tmp, r);
    }
    (void)ergo_sys_close((int32_t)fd);
}

ErgoProfileSample ergo_profile_sample(const uint8_t *req, int64_t req_len) {
    if (req == NULL || req_len <= 0) {
        return sample_fail("invalid request");
    }
    int64_t at = 0;
    const uint8_t *path_p = NULL, *dir_p = NULL, *argc_p = NULL;
    int64_t path_n = 0, dir_n = 0, argc_n = 0;
    if (!req_field(req, req_len, &at, &path_p, &path_n) ||
        !req_field(req, req_len, &at, &dir_p, &dir_n) ||
        !req_field(req, req_len, &at, &argc_p, &argc_n)) {
        return sample_fail("invalid request");
    }
    int64_t argc = 0;
    if (argc_n == 0) {
        return sample_fail("invalid request");
    }
    for (int64_t i = 0; i < argc_n; i++) {
        if (argc_p[i] < '0' || argc_p[i] > '9' || argc > 0x7fffff) {
            return sample_fail("invalid request");
        }
        argc = argc * 10 + (argc_p[i] - '0');
    }
    if (path_n == 0) {
        return sample_fail("stat : no such file or directory");
    }
    if (has_nul(path_p, path_n) || has_nul(dir_p, dir_n)) {
        return sample_fail("invalid argument");
    }
    if (path_n >= PROF_PATH_MAX || dir_n >= PROF_PATH_MAX) {
        return sample_fail("file name too long");
    }
    if (path_n < 0 || path_n >= PROF_PATH_MAX) {
        return sample_fail("file name too long");
    }
    char cpath[PROF_PATH_MAX];
    __builtin_memcpy(cpath, path_p, (size_t)path_n);
    cpath[path_n] = 0;
    char cdir[PROF_PATH_MAX];
    if (dir_n > 0) {
        __builtin_memcpy(cdir, dir_p, (size_t)dir_n);
    }
    cdir[dir_n] = 0;

    ProfKStat st;
    int64_t sr = ergo_sys_call6(PROF_NR_NEWFSTATAT, PROF_AT_FDCWD, (int64_t)(uintptr_t)cpath, (int64_t)(uintptr_t)&st, 0, 0, 0);
    if (sr < 0) {
        char msg[256];
        ProfBuf pb = {msg, sizeof msg, 0};
        pb_lit(&pb, "stat: ");
        pb_errno(&pb, -sr);
        return sample_fail(msg);
    }
    if ((st.mode & PROF_S_IFMT) == PROF_S_IFDIR) {
        return sample_fail("a directory");
    }
    if (cdir[0] != 0) {
        sr = ergo_sys_call6(PROF_NR_NEWFSTATAT, PROF_AT_FDCWD, (int64_t)(uintptr_t)cdir, (int64_t)(uintptr_t)&st, 0, 0, 0);
        if (sr < 0) {
            char msg[256];
            ProfBuf pb = {msg, sizeof msg, 0};
            pb_lit(&pb, "stat dir: ");
            pb_errno(&pb, -sr);
            return sample_fail(msg);
        }
        if ((st.mode & PROF_S_IFMT) != PROF_S_IFDIR) {
            return sample_fail("not a directory");
        }
    }

    int64_t rest = at;
    int64_t total_fields = 0;
    int64_t total_bytes = 0;
    for (int64_t a = at; a < req_len;) {
        const uint8_t *fp = NULL;
        int64_t fn = 0;
        if (!req_field(req, req_len, &a, &fp, &fn)) {
            return sample_fail("invalid request");
        }
        if (has_nul(fp, fn)) {
            return sample_fail("invalid argument");
        }
        total_fields++;
        total_bytes += fn + 1;
    }
    int64_t envc = total_fields - argc;
    if (envc < 0) {
        return sample_fail("invalid request");
    }

    int32_t tree[2] = {-1, -1};
    for (int i = 0; i < 2; i++) {
        ProfPerfAttr attr;
        __builtin_memset(&attr, 0, sizeof attr);
        attr.type = PROF_PERF_TYPE_HARDWARE;
        attr.size = (uint32_t)sizeof attr;
        attr.config = (i == 0) ? PROF_PERF_HW_INSTRUCTIONS : PROF_PERF_HW_CACHE_MISSES;
        attr.read_format = PROF_PERF_FORMAT_ENABLED | PROF_PERF_FORMAT_RUNNING;
        attr.flags = PROF_PERF_FLAG_DISABLED | PROF_PERF_FLAG_INHERIT | PROF_PERF_FLAG_EXCL_KERNEL |
                     PROF_PERF_FLAG_EXCL_HV | PROF_PERF_FLAG_ENABLE_EXEC;
        int64_t fd = ergo_sys_call6(PROF_NR_PERF_EVENT_OPEN, (int64_t)(uintptr_t)&attr, 0, -1, -1, PROF_PERF_OPEN_CLOEXEC, 0);
        if (fd < 0) {
            xclose(tree[0]);
            xclose(tree[1]);
            char msg[256];
            ProfBuf pb = {msg, sizeof msg, 0};
            pb_lit(&pb, "perf_event_open: ");
            pb_errno(&pb, -fd);
            return sample_no_counter(event_name_of(i), msg);
        }
        tree[i] = (int32_t)fd;
    }

    ProfSampler sampler;
    char sreason[256];
    if (!open_sampler(&sampler, sreason, sizeof sreason)) {
        xclose(tree[0]);
        xclose(tree[1]);
        return sample_no_counter("instructions:u sampled", sreason);
    }

    char scratch[PROF_PATH_MAX];
    char regions_path[PROF_PATH_MAX];
    if (!make_scratch_dir(scratch, regions_path)) {
        sampler_free(&sampler);
        xclose(tree[0]);
        xclose(tree[1]);
        return sample_fail("mkdtemp failed");
    }

    static const char env_tree[] = "ERGO_PERF_FDS=instructions=3,cache-misses=4";
    static const char env_reg_prefix[] = "ERGO_STAGE_REGIONS=";
    size_t reg_env_len = sizeof(env_reg_prefix) - 1u + cstrlen(regions_path) + 1u;
    size_t ptrs_bytes = (size_t)(argc + 2 + envc + 3) * sizeof(char *);
    size_t block_size = ptrs_bytes + (size_t)path_n + 1u + (size_t)total_bytes + sizeof(env_tree) + reg_env_len;
    uint8_t *block = (uint8_t *)ergo_alloc(block_size);
    if (block == NULL) {
        remove_scratch_dir(scratch, regions_path);
        sampler_free(&sampler);
        xclose(tree[0]);
        xclose(tree[1]);
        prof_oom();
    }
    char **argv = (char **)(void *)block;
    char **envp = argv + argc + 2;
    uint8_t *texts = block + ptrs_bytes;
    argv[0] = push_cstr(&texts, path_p, path_n);
    int64_t env_out = 0;
    for (int64_t i = 0; i < total_fields; i++) {
        const uint8_t *fp = NULL;
        int64_t fn = 0;
        (void)req_field(req, req_len, &rest, &fp, &fn);
        if (i < argc) {
            argv[i + 1] = push_cstr(&texts, fp, fn);
        } else {
            if (starts_with_bytes(fp, fn, "ERGO_PERF_FDS=", 14) ||
                starts_with_bytes(fp, fn, "ERGO_STAGE_REGIONS=", 19)) {
                continue;
            }
            envp[env_out++] = push_cstr(&texts, fp, fn);
        }
    }
    argv[argc + 1] = NULL;
    envp[env_out++] = push_cstr(&texts, (const uint8_t *)env_tree, (int64_t)(sizeof(env_tree) - 1u));
    {
        char *er = (char *)(void *)texts;
        size_t pfx_len = sizeof(env_reg_prefix) - 1u;
        size_t rpath_len = cstrlen(regions_path);
        __builtin_memcpy(er, env_reg_prefix, pfx_len);
        __builtin_memcpy(er + pfx_len, regions_path, rpath_len + 1u);
        texts += pfx_len + rpath_len + 1u;
        envp[env_out++] = er;
    }
    envp[env_out] = NULL;

    int32_t outp[2] = {-1, -1}, errp[2] = {-1, -1}, rep[2] = {-1, -1};
    int32_t in_fd = -1;
    int64_t e = ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)outp, PROF_O_CLOEXEC, 0, 0, 0, 0);
    e = e < 0 ? e : ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)errp, PROF_O_CLOEXEC, 0, 0, 0, 0);
    e = e < 0 ? e : ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)rep, PROF_O_CLOEXEC, 0, 0, 0, 0);
    if (e == 0) {
        int64_t fd = ergo_sys_call6(ERGO_NR_OPENAT, PROF_AT_FDCWD, (int64_t)(uintptr_t)"/dev/null", PROF_O_RDONLY | PROF_O_CLOEXEC, 0, 0, 0);
        if (fd < 0) {
            e = fd;
        } else {
            in_fd = (int32_t)fd;
        }
    }
    int64_t pid = e < 0 ? e : ergo_sys_call6(ERGO_NR_CLONE, PROF_SIGCHLD, 0, 0, 0, 0, 0);
    if (pid == 0) {
        xclose(rep[0]);
        xclose(outp[0]);
        xclose(errp[0]);
        uint64_t none = 0;
        int64_t ce = ergo_sys_call6(ERGO_NR_RT_SIGPROCMASK, PROF_SIG_SETMASK, (int64_t)(uintptr_t)&none, 0, 8, 0, 0);
        if (ce == 0) {
            ce = ergo_sys_call6(PROF_NR_SETPGID, 0, 0, 0, 0, 0, 0);
            if (ce > 0) {
                ce = 0;
            }
        }
        if (ce == 0) {
            ce = onto_fd(in_fd, 0);
            if (ce == 0) {
                ce = onto_fd(outp[1], 1);
            }
            if (ce == 0) {
                ce = onto_fd(errp[1], 2);
            }
            if (in_fd > 2 && in_fd != tree[0] && in_fd != tree[1]) {
                xclose(in_fd);
            }
            if (outp[1] > 2 && outp[1] != tree[0] && outp[1] != tree[1]) {
                xclose(outp[1]);
            }
            if (errp[1] > 2 && errp[1] != tree[0] && errp[1] != tree[1]) {
                xclose(errp[1]);
            }
        }
        if (ce == 0) {
            ce = child_setup_tree_fds(tree);
        }
        if (ce == 0 && cdir[0] != 0) {
            ce = ergo_sys_call6(PROF_NR_CHDIR, (int64_t)(uintptr_t)cdir, 0, 0, 0, 0, 0);
        }
        if (ce == 0) {
            ce = ergo_sys_call6(PROF_NR_EXECVE, (int64_t)(uintptr_t)cpath, (int64_t)(uintptr_t)argv, (int64_t)(uintptr_t)envp, 0, 0, 0);
        }
        int64_t code = ce < 0 ? -ce : PROF_EINVAL;
        (void)ergo_sys_write(rep[1], &code, sizeof code);
        ergo_sys_exit(127);
    }

    ergo_free(block);
    xclose(outp[1]);
    xclose(errp[1]);
    xclose(rep[1]);
    xclose(in_fd);

    if (pid < 0) {
        xclose(outp[0]);
        xclose(errp[0]);
        xclose(rep[0]);
        remove_scratch_dir(scratch, regions_path);
        sampler_free(&sampler);
        xclose(tree[0]);
        xclose(tree[1]);
        char msg[256];
        ProfBuf pb = {msg, sizeof msg, 0};
        pb_lit(&pb, "clone: ");
        pb_errno(&pb, -pid);
        return sample_fail(msg);
    }

    int64_t child_err = 0;
    int64_t rep_got;
    do {
        rep_got = ergo_sys_read(rep[0], &child_err, sizeof child_err);
    } while (rep_got == -PROF_EINTR);
    xclose(rep[0]);
    if (rep_got == (int64_t)sizeof child_err) {
        (void)reap_child(pid);
        xclose(outp[0]);
        xclose(errp[0]);
        remove_scratch_dir(scratch, regions_path);
        sampler_free(&sampler);
        xclose(tree[0]);
        xclose(tree[1]);
        char msg[256];
        ProfBuf pb = {msg, sizeof msg, 0};
        pb_lit(&pb, "exec: ");
        pb_errno(&pb, child_err);
        return sample_fail(msg);
    }

    int64_t pidfd = ergo_sys_call6(PROF_NR_PIDFD_OPEN, pid, 0, 0, 0, 0, 0);
    ProfXBuf ob = {NULL, 0, 0}, eb = {NULL, 0, 0};
    bool out_open = true, err_open = true, exited = pidfd < 0;
    int64_t deadline = exited ? INT64_MAX : 0;
    static const int64_t drain_step_ns = 5000000LL;
    static const int64_t wait_delay_ns = 500000000LL;
    while (out_open || err_open || !exited) {
        ProfXPoll pfds[3];
        int64_t nf = 0;
        int64_t io = -1, ie = -1, ip = -1;
        if (out_open) {
            io = nf;
            pfds[nf].fd = outp[0];
            pfds[nf].events = PROF_POLLIN;
            pfds[nf++].revents = 0;
        }
        if (err_open) {
            ie = nf;
            pfds[nf].fd = errp[0];
            pfds[nf].events = PROF_POLLIN;
            pfds[nf++].revents = 0;
        }
        if (!exited) {
            ip = nf;
            pfds[nf].fd = (int32_t)pidfd;
            pfds[nf].events = PROF_POLLIN;
            pfds[nf++].revents = 0;
        }
        int64_t wait_ns = drain_step_ns;
        if (exited && deadline != INT64_MAX) {
            int64_t left = deadline - now_ns();
            if (left <= 0) {
                break;
            }
            if (left < wait_ns) {
                wait_ns = left;
            }
        }
        ProfXTime t = {wait_ns / 1000000000LL, wait_ns % 1000000000LL};
        int64_t r = ergo_sys_call6(ERGO_NR_PPOLL, (int64_t)(uintptr_t)pfds, nf, (int64_t)(uintptr_t)&t, 0, 8, 0);
        if (r == -PROF_EINTR) {
            continue;
        }
        if (r > 0) {
            if (io >= 0 && pfds[io].revents != 0) {
                xbuf_read(&ob, outp[0], &out_open);
            }
            if (ie >= 0 && pfds[ie].revents != 0) {
                xbuf_read(&eb, errp[0], &err_open);
            }
            if (ip >= 0 && pfds[ip].revents != 0) {
                exited = true;
                deadline = now_ns() + wait_delay_ns;
            }
        }
        sampler_drain(&sampler);
        if (exited && deadline != INT64_MAX && now_ns() >= deadline) {
            break;
        }
    }
    if (exited && (out_open || err_open)) {
        (void)ergo_sys_call6(ERGO_NR_KILL, -pid, PROF_SIGKILL, 0, 0, 0, 0);
    }
    xclose(outp[0]);
    xclose(errp[0]);
    if (pidfd >= 0) {
        xclose((int32_t)pidfd);
    }
    int64_t exit_status = reap_child(pid);
    sampler_drain(&sampler);
    sampler_close(&sampler);

    uint64_t counts[2] = {0u, 0u};
    for (int i = 0; i < 2; i++) {
        char rbuf[256];
        size_t rlen = 0;
        if (!read_count_detail(tree[i], &counts[i], rbuf, sizeof rbuf, &rlen)) {
            xclose(tree[0]);
            xclose(tree[1]);
            remove_scratch_dir(scratch, regions_path);
            xbuf_free(&ob);
            xbuf_free(&eb);
            sampler_free(&sampler);
            return sample_no_counter(event_name_of(i), rbuf);
        }
    }
    xclose(tree[0]);
    xclose(tree[1]);

    ProfXBuf rb = {NULL, 0, 0};
    read_regions_file(regions_path, &rb);
    remove_scratch_dir(scratch, regions_path);

    uint32_t root = (uint32_t)pid;
    uint64_t since = sampler_exec_since(&sampler, root);
    ProfXBuf sb = {NULL, 0, 0};
    for (int64_t i = 0; i < sampler.nsamples; i++) {
        const ProfSampleRec *sr_rec = &sampler.samples[i];
        if (sr_rec->pid != root || sr_rec->time < since) {
            continue;
        }
        uint64_t hdr[2] = {sr_rec->weight, (uint64_t)sr_rec->chain_len};
        xbuf_append(&sb, (const uint8_t *)hdr, (int64_t)sizeof hdr);
        xbuf_append(&sb, (const uint8_t *)(sampler.chains + sr_rec->chain_off), sr_rec->chain_len * (int64_t)sizeof(uint64_t));
    }

    ErgoProfileSample out = sample_empty(ERGO_PROFILE_SAMPLE_OK);
    out.status = exit_status;
    out.instructions = counts[0];
    out.cache_misses = counts[1];
    out.lost = sampler.lost;
    out.throttled = sampler.throttled;
    ergo_rc_drop((void *)(uintptr_t)out.stdout_text.ptr, NULL);
    ergo_rc_drop((void *)(uintptr_t)out.stderr_text.ptr, NULL);
    ergo_rc_drop((void *)(uintptr_t)out.regions.ptr, NULL);
    ergo_rc_drop((void *)(uintptr_t)out.samples.ptr, NULL);
    out.stdout_text = xbuf_take_str(&ob);
    out.stderr_text = xbuf_take_str(&eb);
    out.regions = xbuf_take_str(&rb);
    out.samples = xbuf_take_str(&sb);
    sampler_free(&sampler);
    return out;
}

#endif /* __linux__ && (__x86_64__ || __aarch64__) */
