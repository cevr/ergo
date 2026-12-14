/* Freestanding laws of ergo_profile_host_read and ergo_profile_sample
   (compiler/nativert/ergo_profile.c): no libc, linked against Freestanding()
   and free_start.c, run by profile_test.ergo's ProfileFreestandingReadOffAndSampleChild. */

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
    TEST_O_WRONLY_CREAT_TRUNC = 01 | 0100 | 01000,
    TEST_O_RDONLY = 0,
    TEST_AT_FDCWD = -100
};

#if defined(__x86_64__)
enum { TEST_NR_UNLINKAT = 263 };
#elif defined(__aarch64__)
enum { TEST_NR_UNLINKAT = 35 };
#endif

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

#define LAW(name, k, cond)                                                       \
    do {                                                                         \
        if (!(cond)) {                                                           \
            OUT_LIT("FAIL law " name " case ");                                  \
            out_u64((uint64_t)(k));                                              \
            OUT_LIT(" line ");                                                   \
            out_u64((uint64_t)__LINE__);                                         \
            OUT_LIT(": " #cond "\n");                                            \
            g_failures++;                                                        \
            return;                                                              \
        }                                                                        \
    } while (0)

static bool str_eq(ErgoStr s, const char *lit) {
    size_t n = 0;
    while (lit[n] != 0) {
        n++;
    }
    if (s.len != (int64_t)n) {
        return false;
    }
    for (int64_t i = 0; i < s.len; i++) {
        if (s.ptr[i] != (uint8_t)lit[i]) {
            return false;
        }
    }
    return true;
}

static void drop_str(ErgoStr s) {
    if (s.ptr != NULL) {
        ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL);
    }
}

static void drop_host_read(ErgoProfileHostRead r) {
    drop_str(r.event);
    drop_str(r.reason);
}

static void drop_sample(ErgoProfileSample s) {
    drop_str(s.stdout_text);
    drop_str(s.stderr_text);
    drop_str(s.regions);
    drop_str(s.samples);
    drop_str(s.event);
    drop_str(s.reason);
}

static size_t append_cstr(char *dst, size_t at, const char *s) {
    while (*s != 0) {
        dst[at++] = *s++;
    }
    dst[at] = 0;
    return at;
}

static size_t append_u64(char *dst, size_t at, uint64_t v) {
    char d[20];
    int n = 0;
    do {
        d[n++] = (char)('0' + v % 10u);
        v /= 10u;
    } while (v != 0u);
    while (n > 0) {
        dst[at++] = d[--n];
    }
    dst[at] = 0;
    return at;
}

static size_t append_field(uint8_t *dst, size_t at, const char *s) {
    size_t n = 0;
    while (s[n] != 0) {
        n++;
    }
    at = append_u64((char *)dst, at, (uint64_t)n);
    dst[at++] = ':';
    for (size_t i = 0; i < n; i++) {
        dst[at++] = (uint8_t)s[i];
    }
    return at;
}

static int32_t make_counter_file(const char *path, uint64_t value, uint64_t enabled, uint64_t running) {
    int64_t fd = ergo_sys_open(path, TEST_O_WRONLY_CREAT_TRUNC, 0600);
    if (fd < 0) {
        return -1;
    }
    uint64_t rec[3] = {value, enabled, running};
    if (ergo_sys_write((int32_t)fd, rec, (size_t)sizeof rec) != (int64_t)sizeof rec) {
        (void)ergo_sys_close((int32_t)fd);
        return -1;
    }
    (void)ergo_sys_close((int32_t)fd);
    int64_t r = ergo_sys_open(path, TEST_O_RDONLY, 0);
    return r < 0 ? -1 : (int32_t)r;
}

static void unlink_file(const char *path) {
    (void)ergo_sys_call6(TEST_NR_UNLINKAT, TEST_AT_FDCWD, (int64_t)(uintptr_t)path, 0, 0, 0, 0);
}

static void law_host_read_off_when_unset(int argc, char **argv, char **orig_envp) {
    char *unset[] = {"PATH=/bin", NULL};
    ergo_rt_init(argc, argv, unset);
    ergo_profile_reset();
    ErgoProfileHostRead r0 = ergo_profile_host_read();
    LAW("ProfileHostReadOffWhenUnset", 0, r0.status == ERGO_PROFILE_HOST_OFF);
    LAW("ProfileHostReadOffWhenUnset", 1, r0.instructions == 0u && r0.cache_misses == 0u);
    LAW("ProfileHostReadOffWhenUnset", 2, r0.event.len == 0);
    LAW("ProfileHostReadOffWhenUnset", 3, str_eq(r0.reason, "ERGO_PERF_FDS is unset: no counter tree was handed over"));
    drop_host_read(r0);

    char *empty[] = {"ERGO_PERF_FDS=", NULL};
    ergo_rt_init(argc, argv, empty);
    ergo_profile_reset();
    ErgoProfileHostRead r1 = ergo_profile_host_read();
    LAW("ProfileHostReadOffWhenUnset", 4, r1.status == ERGO_PROFILE_HOST_OFF);
    LAW("ProfileHostReadOffWhenUnset", 5, str_eq(r1.reason, "ERGO_PERF_FDS is unset: no counter tree was handed over"));
    drop_host_read(r1);

    ergo_rt_init(argc, argv, orig_envp);
    ergo_profile_reset();
}

static void law_host_read_malformed(int argc, char **argv, char **orig_envp) {
    static const struct {
        const char *env;
        const char *want;
    } cases[5] = {
        {"ERGO_PERF_FDS=instructions=x", "ERGO_PERF_FDS=instructions=x: want EVENT=FD,..."},
        {"ERGO_PERF_FDS=instructions=-1", "ERGO_PERF_FDS=instructions=-1: want EVENT=FD,..."},
        {"ERGO_PERF_FDS=instructions=3,", "ERGO_PERF_FDS=instructions=3,: want EVENT=FD,..."},
        {"ERGO_PERF_FDS=cycles=3", "ERGO_PERF_FDS=cycles=3: unknown event cycles"},
        {"ERGO_PERF_FDS=cache-misses=3", "ERGO_PERF_FDS=cache-misses=3: no instructions counter"},
    };
    for (int k = 0; k < 5; k++) {
        char *envp[2] = {(char *)(uintptr_t)cases[k].env, NULL};
        ergo_rt_init(argc, argv, envp);
        ergo_profile_reset();
        ErgoProfileHostRead r = ergo_profile_host_read();
        LAW("ProfileHostReadMalformedSpec", k, r.status == ERGO_PROFILE_HOST_OFF);
        LAW("ProfileHostReadMalformedSpec", k, r.instructions == 0u && r.cache_misses == 0u);
        LAW("ProfileHostReadMalformedSpec", k, r.event.len == 0);
        LAW("ProfileHostReadMalformedSpec", k, str_eq(r.reason, cases[k].want));
        drop_host_read(r);
    }
    ergo_rt_init(argc, argv, orig_envp);
    ergo_profile_reset();
}

static void law_host_read_counters(int argc, char **argv, char **orig_envp) {
    int32_t mux = make_counter_file("ergo_profile_host_test.mux", 10u, 100u, 50u);
    LAW("ProfileHostReadCounterAndNoCounter", 0, mux >= 0);
    char env[128];
    size_t at = append_cstr(env, 0, "ERGO_PERF_FDS=instructions=");
    at = append_u64(env, at, (uint64_t)mux);
    (void)at;
    char *mux_env[] = {env, NULL};
    ergo_rt_init(argc, argv, mux_env);
    ergo_profile_reset();
    ErgoProfileHostRead rm = ergo_profile_host_read();
    LAW("ProfileHostReadCounterAndNoCounter", 1, rm.status == ERGO_PROFILE_HOST_NO_COUNTER);
    LAW("ProfileHostReadCounterAndNoCounter", 2, str_eq(rm.event, "instructions:u"));
    LAW("ProfileHostReadCounterAndNoCounter", 3, str_eq(rm.reason, "Multiplexed: the counter ran 50 of 100 ns enabled, so the count is short"));
    drop_host_read(rm);
    (void)ergo_sys_close(mux);
    unlink_file("ergo_profile_host_test.mux");

    int32_t unenabled = make_counter_file("ergo_profile_host_test.zero", 0u, 0u, 0u);
    LAW("ProfileHostReadCounterAndNoCounter", 4, unenabled >= 0);
    at = append_cstr(env, 0, "ERGO_PERF_FDS=instructions=");
    at = append_u64(env, at, (uint64_t)unenabled);
    (void)at;
    char *un_env[] = {env, NULL};
    ergo_rt_init(argc, argv, un_env);
    ergo_profile_reset();
    ErgoProfileHostRead ru = ergo_profile_host_read();
    LAW("ProfileHostReadCounterAndNoCounter", 5, ru.status == ERGO_PROFILE_HOST_NO_COUNTER);
    LAW("ProfileHostReadCounterAndNoCounter", 6, str_eq(ru.event, "instructions:u"));
    LAW("ProfileHostReadCounterAndNoCounter", 7, str_eq(ru.reason, "the counter was never enabled: the program was not exec'd under it"));
    drop_host_read(ru);
    (void)ergo_sys_close(unenabled);
    unlink_file("ergo_profile_host_test.zero");

    int32_t ins = make_counter_file("ergo_profile_host_test.ins", 12345u, 100u, 100u);
    int32_t miss = make_counter_file("ergo_profile_host_test.miss", 67u, 100u, 100u);
    LAW("ProfileHostReadCounterAndNoCounter", 8, ins >= 0 && miss >= 0);
    at = append_cstr(env, 0, "ERGO_PERF_FDS=instructions=");
    at = append_u64(env, at, (uint64_t)ins);
    at = append_cstr(env, at, ",cache-misses=");
    at = append_u64(env, at, (uint64_t)miss);
    (void)at;
    char *ok_env[] = {env, NULL};
    ergo_rt_init(argc, argv, ok_env);
    ergo_profile_reset();
    ErgoProfileHostRead rok = ergo_profile_host_read();
    LAW("ProfileHostReadCounterAndNoCounter", 9, rok.status == ERGO_PROFILE_HOST_OK);
    LAW("ProfileHostReadCounterAndNoCounter", 10, rok.instructions == 12345u && rok.cache_misses == 67u);
    LAW("ProfileHostReadCounterAndNoCounter", 11, rok.event.len == 0 && rok.reason.len == 0);
    drop_host_read(rok);
    (void)ergo_sys_close(ins);
    (void)ergo_sys_close(miss);
    unlink_file("ergo_profile_host_test.ins");
    unlink_file("ergo_profile_host_test.miss");

    ergo_rt_init(argc, argv, orig_envp);
    ergo_profile_reset();
}

static size_t build_sample_req(uint8_t *buf, const char *path, const char *dir) {
    size_t at = 0;
    at = append_field(buf, at, path);
    at = append_field(buf, at, dir);
    at = append_field(buf, at, "0");
    return at;
}

static void law_sample_missing_and_dir(void) {
    uint8_t req[512];
    size_t n = build_sample_req(req, "/nonexistent/ergo-profile-missing", "");
    ErgoProfileSample s0 = ergo_profile_sample(req, (int64_t)n);
    LAW("ProfileSampleMissingProgramFails", 0, s0.kind == ERGO_PROFILE_SAMPLE_FAILED);
    LAW("ProfileSampleMissingProgramFails", 1, s0.reason.len > 0);
    drop_sample(s0);

    n = build_sample_req(req, "/tmp", "");
    ErgoProfileSample s1 = ergo_profile_sample(req, (int64_t)n);
    LAW("ProfileSampleMissingProgramFails", 2, s1.kind == ERGO_PROFILE_SAMPLE_FAILED);
    LAW("ProfileSampleMissingProgramFails", 3, str_eq(s1.reason, "a directory"));
    drop_sample(s1);

    n = build_sample_req(req, "", "");
    ErgoProfileSample s2 = ergo_profile_sample(req, (int64_t)n);
    LAW("ProfileSampleMissingProgramFails", 4, s2.kind == ERGO_PROFILE_SAMPLE_FAILED);
    LAW("ProfileSampleMissingProgramFails", 5, s2.reason.len > 0);
    drop_sample(s2);
}

static void law_sample_bin_true(void) {
    uint8_t req[512];
    size_t n = build_sample_req(req, "/bin/true", "");
    ErgoProfileSample s = ergo_profile_sample(req, (int64_t)n);
    int64_t kind = s.kind;
    int64_t status = s.status;
    int64_t out_len = s.stdout_text.len;
    int64_t err_len = s.stderr_text.len;
    int64_t ev_len = s.event.len;
    int64_t reason_len = s.reason.len;
    drop_sample(s);
    LAW("ProfileSampleBinTrue", 0, kind == ERGO_PROFILE_SAMPLE_OK || kind == ERGO_PROFILE_SAMPLE_NO_COUNTER);
    if (kind == ERGO_PROFILE_SAMPLE_OK) {
        LAW("ProfileSampleBinTrue", 1, status == 0);
        LAW("ProfileSampleBinTrue", 2, out_len == 0 && err_len == 0);
    } else {
        LAW("ProfileSampleBinTrue", 3, ev_len > 0 && reason_len > 0);
    }
}

static void law_no_leaks(uint64_t live0) {
    LAW("ProfileFreestandingNoLeakedBlocks", 0, ergo_alloc_stats().live_blocks == live0);
}

int main(int argc, char **argv, char **envp) {
    uint64_t live0 = ergo_alloc_stats().live_blocks;
    law_host_read_off_when_unset(argc, argv, envp);
    law_host_read_malformed(argc, argv, envp);
    law_host_read_counters(argc, argv, envp);
    law_sample_missing_and_dir();
    law_sample_bin_true();
    law_no_leaks(live0);
    if (g_failures != 0) {
        OUT_LIT("ergo_profile_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_profile_test: all laws hold\n");
    return 0;
}
