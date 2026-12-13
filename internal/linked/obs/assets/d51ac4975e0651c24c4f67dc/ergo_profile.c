/* std profile's C half (NB-PROFILER): the counter tree a measuring process
   hands the program (ERGO_PERF_FDS, internal/opcount's Tree.Spec) and the
   regions the program measures, written in internal/stage's regions format
   to ERGO_STAGE_REGIONS, as runtime/v1/profile does for a program on the Go
   route. Freestanding: system calls through ergo_sys, memory from
   ergo_alloc. One thread profiles. */

#include "ergo_rt.h"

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
