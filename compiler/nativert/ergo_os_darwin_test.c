/* ergo_os_darwin_test.c: the laws of ergo_os_darwin.c, each held to Go's
   darwin answer (or to the libSystem call Go's darwin port makes): the
   arguments and the environment ergo_rt_init gives (first entry wins, an
   empty name never set), the working directory, the page size, the pid,
   the CPU count, the executable, statfs, time.Host's clocks, rand.Host's
   bytes, standard input's one reader with std term's peek over a pipe,
   std term on a pseudo-terminal, and std signal's watch. Each wait is for
   an event (a queue's length), never a time. Built and run on Apple
   silicon under the Makefile's Darwin free flags (macOS 14.4 floor). */
#if defined(__APPLE__)
#include "ergo_os.h"
#include "ergo_unwind.h"
#include "sched.h"

#include <fcntl.h>
#include <signal.h>
#include <stdlib.h>
#include <sys/ioctl.h>
#include <sys/stat.h>
#include <termios.h>
#include <unistd.h>

typedef struct ErgoHostText {
    ErgoStr v;
    int64_t err;
} ErgoHostText;

typedef struct ErgoHostLine {
    ErgoStr v;
    int64_t ok;
    int64_t err;
} ErgoHostLine;

typedef struct ErgoHostStatfs {
    int64_t blocks;
    int64_t bfree;
    int64_t bavail;
    int64_t unit;
    int64_t err;
} ErgoHostStatfs;

typedef struct ErgoReading {
    int64_t sec;
    int64_t nsec;
    int64_t mono;
} ErgoReading;

ErgoSlice ergo_os_args(void);
int64_t ergo_os_has_env(const uint8_t *k, int64_t kn);
ErgoStr ergo_os_getenv(const uint8_t *k, int64_t kn);
ErgoSlice ergo_os_env_entries(void);
ErgoHostText ergo_os_getcwd(void);
ErgoHostText ergo_io_read_all(void);
ErgoHostLine ergo_io_line(void);
ErgoHostText ergo_io_read_chunk(int64_t max);
int64_t ergo_os_pagesize(void);
ErgoHostStatfs ergo_os_statfs(const uint8_t *p, int64_t n);
int64_t ergo_os_getpid(void);
int64_t ergo_os_num_cpu(void);
ErgoHostText ergo_os_executable(void);
int64_t ergo_time_host_mono(void);
ErgoReading ergo_time_host_now(void);
uint64_t ergo_rand_u64(void);
ErgoStr ergo_rand_bytes(int64_t n);
int64_t ergo_signal_number(int64_t code);
int64_t ergo_signal_watch(void *q, const int64_t *kinds, int64_t n, int64_t cap);
void ergo_signal_unwatch(int64_t id);
void ergo_darwin_limit_steps(int64_t n);

#define OUT_LIT(s) ((void)ergo_write(2, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))

/* No scheduler is linked here. Mach-O's linker refuses an undefined weak
   reference (ELF's resolves it to 0), so the scheduler routines that
   ergo_queue.c, ergo_std.c, ergo_task.c and ergo_os_darwin.c name weakly
   are given here as a program with no scheduler answers them: no running
   fiber, no reactor read; the rest are never reached off a fiber. */
__attribute__((weak)) struct ErgoFiber *ergo_fiber_current(void) { return NULL; }
__attribute__((weak)) struct ErgoFiber *ergo_fiber_self(void) { return NULL; }
__attribute__((weak)) ErgoIoResult ergo_io_read(int32_t fd, void *buf, uint32_t len, int64_t off) {
    (void)fd;
    (void)buf;
    (void)len;
    (void)off;
    ErgoIoResult r = {0, 2u /* ERGO_IO_UNSUPPORTED */, 0u};
    return r;
}
__attribute__((weak)) ErgoIoResult ergo_sleep(uint64_t ns) {
    (void)ns;
    ErgoIoResult r = {0, 2u, 0u};
    return r;
}
__attribute__((weak)) void ergo_park(void) { ergo_os_abort(); }
__attribute__((weak)) void ergo_wake(struct ErgoFiber *f) {
    (void)f;
    ergo_os_abort();
}
__attribute__((weak)) void ergo_task_fiber_main(void *arg) { (void)arg; }
__attribute__((weak)) void ergo_set_fiber_main(void *arg) { (void)arg; }

/* test-darwin-os links ergo_os_darwin.c and ergo_task.c without
   ergo_stack.c or ergo_unwind.c; trap immediately if any unlinked
   stack-overflow or unwind/defect routine is ever reached here. */
__attribute__((weak)) _Noreturn void ergo_stack_overflow(void) {
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_stack_overflow called\n");
    abort();
}
__attribute__((weak)) int ergo_unwind_set(ErgoUnwindFrame *frame) {
    (void)frame;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_unwind_set called\n");
    abort();
}
__attribute__((weak)) _Noreturn void ergo_unwind_jump(ErgoUnwindFrame *frame) {
    (void)frame;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_unwind_jump called\n");
    abort();
}
__attribute__((weak)) void ergo_unwind_walk(const ErgoUnwindFrame *boundary,
                                            uintptr_t start_fp,
                                            uintptr_t start_pc,
                                            ErgoUnwindCleanup *cleanups,
                                            int64_t *cleanup_len,
                                            ErgoDefectCell **first_defect) {
    (void)boundary;
    (void)start_fp;
    (void)start_pc;
    (void)cleanups;
    (void)cleanup_len;
    (void)first_defect;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_unwind_walk called\n");
    abort();
}
__attribute__((weak)) ErgoDefectCell *ergo_defect_cell_create(const void *msg, int64_t msg_len,
                                                               const void *site, int64_t site_len,
                                                               const void *task_site, int64_t task_site_len,
                                                               int64_t in_action) {
    (void)msg;
    (void)msg_len;
    (void)site;
    (void)site_len;
    (void)task_site;
    (void)task_site_len;
    (void)in_action;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_defect_cell_create called\n");
    abort();
}
__attribute__((weak)) ErgoDefectCell *ergo_defect_cell_dup(ErgoDefectCell *cell) {
    (void)cell;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_defect_cell_dup called\n");
    abort();
}
__attribute__((weak)) void ergo_defect_cell_drop(ErgoDefectCell *cell) {
    (void)cell;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_defect_cell_drop called\n");
    abort();
}
__attribute__((weak)) int ergo_defect_cell_set_payload(ErgoDefectCell *cell,
                                                       const ErgoTypeDesc *desc,
                                                       const void *payload,
                                                       const void *type_key,
                                                       int64_t type_key_len) {
    (void)cell;
    (void)desc;
    (void)payload;
    (void)type_key;
    (void)type_key_len;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_defect_cell_set_payload called\n");
    abort();
}
__attribute__((weak)) int ergo_defect_cell_has_type(const ErgoDefectCell *cell,
                                                    const ErgoTypeDesc *desc,
                                                    const void *type_key,
                                                    int64_t type_key_len) {
    (void)cell;
    (void)desc;
    (void)type_key;
    (void)type_key_len;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_defect_cell_has_type called\n");
    abort();
}
__attribute__((weak)) int ergo_defect_cell_as_type(const ErgoDefectCell *cell,
                                                   const ErgoTypeDesc *desc,
                                                   const void *type_key,
                                                   int64_t type_key_len,
                                                   void *out) {
    (void)cell;
    (void)desc;
    (void)type_key;
    (void)type_key_len;
    (void)out;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_defect_cell_as_type called\n");
    abort();
}
__attribute__((weak)) void ergo_defect_cell_record(ErgoDefectCell **first, ErgoDefectCell *raised) {
    (void)first;
    (void)raised;
    OUT_LIT("ergo_os_darwin_test: unlinked ergo_defect_cell_record called\n");
    abort();
}

static int g_failures = 0;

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

static int64_t lit_len(const char *s) {
    int64_t n = 0;
    while (s[n] != 0) {
        n++;
    }
    return n;
}

static bool str_is(ErgoStr s, const char *want) {
    int64_t n = lit_len(want);
    return s.len == n && (n == 0 || __builtin_memcmp(s.ptr, want, (size_t)n) == 0);
}

#define K(lit) (const uint8_t *)(lit), (int64_t)(sizeof(lit) - 1u)

static char *g_argv[] = {"prog", "a", "", "b c", NULL};
static char *g_envp[] = {"K=1", "K=2", "E=", "NOEQ", "=x", "PATH=/bin", NULL};

static void law_args_env(void) {
    ErgoSlice a = ergo_os_args();
    const ErgoStr *s = (const ErgoStr *)a.ptr;
    LAW("ArgsAreArgvPastTheProgram", 0, a.len == 3);
    LAW("ArgsAreArgvPastTheProgram", 1, str_is(s[0], "a") && str_is(s[1], "") && str_is(s[2], "b c"));
    LAW("FirstEntryWins", 0, str_is(ergo_os_getenv(K("K")), "1"));
    LAW("EmptyValueIsSet", 0, ergo_os_has_env(K("E")) == 1 && str_is(ergo_os_getenv(K("E")), ""));
    LAW("NoEqualsIsUnset", 0, ergo_os_has_env(K("NOEQ")) == 0);
    LAW("EmptyNameIsUnset", 0, ergo_os_has_env(K("")) == 0);
    LAW("UnsetGetsEmpty", 0, ergo_os_has_env(K("NOPE")) == 0 && str_is(ergo_os_getenv(K("NOPE")), ""));
    ErgoSlice e = ergo_os_env_entries();
    const ErgoStr *es = (const ErgoStr *)e.ptr;
    LAW("EntriesAreEnvpInOrder", 0, e.len == 6);
    for (int64_t i = 0; i < 6; i++) {
        LAW("EntriesAreEnvpInOrder", i + 1, str_is(es[i], g_envp[i]));
    }
}

static bool same_file(const char *p, const struct stat *want) {
    struct stat st;
    return stat(p, &st) == 0 && st.st_dev == want->st_dev && st.st_ino == want->st_ino;
}

static char *cpath(ErgoStr s) {
    char *c = (char *)malloc((size_t)s.len + 1u);
    __builtin_memcpy(c, s.ptr, (size_t)s.len);
    c[s.len] = 0;
    return c;
}

static void law_getcwd(void) {
    struct stat dot;
    (void)stat(".", &dot);
    ErgoHostText w = ergo_os_getcwd();
    LAW("GetwdNamesDot", 0, w.err == 0 && w.v.len > 0 && w.v.ptr[0] == '/');
    char *c = cpath(w.v);
    LAW("GetwdNamesDot", 1, same_file(c, &dot));
    free(c);
}

static void law_process(const char *argv0) {
    int64_t p = ergo_os_pagesize();
    LAW("PagesizeIsTheKernels", 0, p == (int64_t)sysconf(_SC_PAGESIZE) && (p & (p - 1)) == 0);
    LAW("GetpidIsTheProcess", 0, ergo_os_getpid() == (int64_t)getpid());
    LAW("NumCPUIsPositive", 0, ergo_os_num_cpu() >= 1 && ergo_os_num_cpu() == (int64_t)sysconf(_SC_NPROCESSORS_CONF));
    ErgoHostText x = ergo_os_executable();
    LAW("ExecutableIsAbsolute", 0, x.err == 0 && x.v.len > 0 && x.v.ptr[0] == '/');
    struct stat me;
    LAW("ExecutableIsThisProgram", 0, stat(argv0, &me) == 0);
    char *c = cpath(x.v);
    LAW("ExecutableIsThisProgram", 1, same_file(c, &me));
    free(c);
}

static void law_statfs(void) {
    ErgoHostStatfs r = ergo_os_statfs(K("/"));
    LAW("StatfsOfRoot", 0, r.err == 0 && r.blocks > 0 && r.unit > 0);
    LAW("StatfsOfRoot", 1, r.bavail <= r.bfree && r.bfree <= r.blocks);
    static const uint8_t nul[] = {'/', 0, 'x'};
    LAW("StatfsNulIsEinval", 0, ergo_os_statfs(nul, 3).err == EINVAL);
    LAW("StatfsMissingIsEnoent", 0, ergo_os_statfs(K("/nonexistent/loop-probe-x")).err == ENOENT);
}

static void law_time_rand(void) {
    int64_t m0 = ergo_time_host_mono();
    ErgoReading r = ergo_time_host_now();
    LAW("MonoNeverGoesBack", 0, r.mono >= m0 && ergo_time_host_mono() >= r.mono);
    struct timespec ts;
    (void)clock_gettime(CLOCK_REALTIME, &ts);
    LAW("NowIsTheWallClock", 0, r.sec > 0 && r.sec <= (int64_t)ts.tv_sec && r.nsec >= 0 && r.nsec < 1000000000);
    LAW("RandBytesEmpty", 0, ergo_rand_bytes(0).len == 0);
    ErgoStr a = ergo_rand_bytes(32);
    ErgoStr b = ergo_rand_bytes(32);
    LAW("RandBytesLength", 0, a.len == 32 && b.len == 32);
    LAW("RandBytesDiffer", 0, __builtin_memcmp(a.ptr, b.ptr, 32) != 0);
    LAW("RandU64Differ", 0, ergo_rand_u64() != ergo_rand_u64());
}

/* Standard input is a pipe this test writes. */
static void law_stdin(void) {
    int p[2];
    LAW("Pipe", 0, pipe(p) == 0);
    int saved = dup(0);
    (void)dup2(p[0], 0);
    (void)close(p[0]);
    LAW("EnterOnNoTerminal", 0, ergo_term_enter(0) == 0);
    (void)write(p[1], "xyz", 3);
    ErgoTermPeek k = ergo_term_peek(0);
    LAW("PeekSeesTheBytes", 0, k.err == 0 && !k.end && !k.resized && str_is(k.bytes, "xyz"));
    ergo_term_drop(1);
    ErgoHostText c = ergo_io_read_chunk(1);
    LAW("ChunkTakesAfterTheDrop", 0, c.err == 0 && str_is(c.v, "y"));
    (void)write(p[1], "\nab\ncd", 6);
    ErgoHostLine l = ergo_io_line();
    LAW("LineIsHeldThenRead", 0, l.ok == 1 && str_is(l.v, "z"));
    l = ergo_io_line();
    LAW("LineIsHeldThenRead", 1, l.ok == 1 && str_is(l.v, "ab"));
    (void)write(p[1], "\nrest", 5);
    (void)close(p[1]);
    l = ergo_io_line();
    LAW("LineIsHeldThenRead", 2, l.ok == 1 && str_is(l.v, "cd"));
    ErgoHostText all = ergo_io_read_all();
    LAW("ReadAllTakesTheRest", 0, all.err == 0 && str_is(all.v, "rest"));
    l = ergo_io_line();
    LAW("LineAtTheEnd", 0, l.ok == 0 && l.err == 0);
    k = ergo_term_peek(0);
    LAW("PeekSeesTheEnd", 0, k.err == 0 && k.end && k.bytes.len == 0);
    (void)dup2(saved, 0);
    (void)close(saved);
}

/* std term on a pseudo-terminal as standard input. */
static void law_term(void) {
    int m = posix_openpt(O_RDWR | O_NOCTTY);
    LAW("Pty", 0, m >= 0 && grantpt(m) == 0 && unlockpt(m) == 0);
    int s = open(ptsname(m), O_RDWR | O_NOCTTY);
    LAW("Pty", 1, s >= 0);
    struct winsize w = {24, 100, 0, 0};
    (void)ioctl(m, TIOCSWINSZ, &w);
    ErgoTermSize z = ergo_term_size(s);
    LAW("SizeIsTheWindows", 0, z.ok && z.cols == 100 && z.rows == 24);
    int p[2];
    (void)pipe(p);
    LAW("SizeOfNoTerminal", 0, !ergo_term_size(p[0]).ok);
    (void)close(p[0]);
    (void)close(p[1]);
    int saved = dup(0);
    (void)dup2(s, 0);
    struct termios t;
    (void)tcgetattr(0, &t);
    LAW("CanonicalAtFirst", 0, (t.c_lflag & ICANON) != 0 && (t.c_lflag & ECHO) != 0);
    LAW("EnterRaw", 0, ergo_term_enter(0) == 1);
    (void)tcgetattr(0, &t);
    LAW("EnterRaw", 1, (t.c_lflag & (ICANON | ECHO | ISIG)) == 0 && (t.c_cflag & CSIZE) == CS8 && t.c_cc[VMIN] == 1);
    LAW("EnterNoEcho", 0, ergo_term_enter(1) == 1);
    ergo_term_leave();
    (void)tcgetattr(0, &t);
    LAW("LeaveRestoresRaw", 0, (t.c_lflag & ICANON) == 0);
    ergo_term_leave();
    (void)tcgetattr(0, &t);
    LAW("LeaveRestoresCanonical", 0, (t.c_lflag & ICANON) != 0 && (t.c_lflag & ECHO) != 0);
    ergo_term_leave();
    (void)dup2(saved, 0);
    (void)close(saved);
    (void)close(s);
    (void)close(m);
}

static void *handler_of(int s) {
    struct sigaction old;
    __builtin_memset(&old, 0, sizeof old);
    (void)sigaction(s, NULL, &old);
    return (void *)(uintptr_t)old.sa_handler;
}

static void wait_len(void *q, int64_t n) {
    while (ergo_queue_len(q) < n) {
        ergo_os_yield();
    }
}

static int64_t poll_int(void *q) {
    struct {
        int64_t st;
        int64_t v;
    } p;
    ergo_queue_poll(&p, q, 8u);
    return p.st == 0 ? p.v : -1;
}

static void law_signal_number(void) {
    static const int64_t want[8][2] = {{1, SIGINT}, {2, SIGTERM}, {3, SIGHUP}, {4, SIGUSR1}, {5, SIGUSR2}, {0, SIGUSR2}, {7, SIGUSR2}, {-1, SIGUSR2}};
    LAW("DarwinNumbers", 0, SIGUSR1 == 30 && SIGUSR2 == 31 && SIGTERM == 15);
    for (int k = 0; k < 8; k++) {
        LAW("SignalNumberIsGos", k, ergo_signal_number(want[k][0]) == want[k][1]);
    }
}

/* raise sends to this thread, so a signal is taken before raise returns
   and the forwarder reads the codes in the order sent. */
static void law_signal_watch(void) {
    void *q1 = ergo_queue_new(&ergo_desc_int64, 8);
    void *q2 = ergo_queue_new(&ergo_desc_int64, 8);
    void *q3 = ergo_queue_new(&ergo_desc_int64, 8);
    int64_t k1[1] = {4};
    int64_t k2[1] = {5};
    int64_t k3[1] = {2};
    int64_t w1 = ergo_signal_watch(q1, k1, 1, 1);
    int64_t w2 = ergo_signal_watch(q2, k2, 1, 1);
    LAW("WatchNumbersDiffer", 0, w1 != w2);
    (void)raise(SIGUSR1);
    (void)raise(SIGUSR2);
    wait_len(q2, 1);
    LAW("User1Delivered", 0, poll_int(q1) == 4);
    LAW("User2Delivered", 0, poll_int(q2) == 5);
    ergo_signal_unwatch(w1);
    ergo_signal_unwatch(w1);
    LAW("User1StaysCaught", 0, handler_of(SIGUSR1) != (void *)(uintptr_t)SIG_DFL);
    (void)raise(SIGUSR1);
    (void)raise(SIGUSR2);
    wait_len(q2, 1);
    LAW("UnwatchedGetsNone", 0, ergo_queue_len(q1) == 0);
    LAW("User2StillDelivered", 0, poll_int(q2) == 5);
    ergo_signal_unwatch(w2);
    int64_t w3 = ergo_signal_watch(q3, k3, 1, 1);
    LAW("TerminateCaught", 0, handler_of(SIGTERM) != (void *)(uintptr_t)SIG_DFL);
    ergo_signal_unwatch(w3);
    LAW("TerminateDefaultAgain", 0, handler_of(SIGTERM) == (void *)(uintptr_t)SIG_DFL);
    ergo_handle_drop(q1);
    ergo_handle_drop(q2);
    ergo_handle_drop(q3);
}

typedef struct DarwinLimitStepsArg {
    int64_t budget;
    uint64_t ticks;
    uint32_t status;
    uint64_t limit;
} DarwinLimitStepsArg;

static void limit_steps_worker(void *arg) {
    DarwinLimitStepsArg *a = (DarwinLimitStepsArg *)arg;
    ergo_darwin_limit_steps(a->budget);
    while (a->ticks < 1000u) {
        ergo_step();
        a->ticks++;
    }
}

static void limit_steps_main(void *arg) {
    DarwinLimitStepsArg *a = (DarwinLimitStepsArg *)arg;
    ErgoFiber *f = ergo_spawn(limit_steps_worker, a);
    ErgoFiberResult r = ergo_join(f);
    a->status = r.status;
    a->limit = r.limit;
}

static void law_limit_steps(void) {
    DarwinLimitStepsArg a = {10, 0u, 0u, 0u};
    ErgoSchedConfig cfg;
    __builtin_memset(&cfg, 0, sizeof cfg);
    cfg.workers = 1u;
    int rc = ergo_sched_run(&cfg, limit_steps_main, &a, NULL);
    LAW("LimitStepsEndsOverSteps", 0, rc == 0 && a.status == ERGO_FIBER_OVER_STEPS && a.ticks == 10u && a.limit == 10u);
}

int main(int argc, char **argv) {
    (void)argc;
    const char *argv0 = argv[0];
    ergo_rt_init(4, g_argv, g_envp);
    law_args_env();
    law_getcwd();
    law_process(argv0);
    law_statfs();
    law_time_rand();
    law_stdin();
    law_term();
    law_signal_number();
    law_signal_watch();
    law_limit_steps();
    if (g_failures != 0) {
        OUT_LIT("ergo_os_darwin_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_os_darwin_test: all laws hold\n");
    return 0;
}
#else
int main(void) { return 0; }
#endif /* __APPLE__ */
