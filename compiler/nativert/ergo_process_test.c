/* ergo_process_test.c: the freestanding driver of ergo_process.c
   (std/process ChildProc's C row). This binary is its own child:
   re-execed with a mode argument it is an echo child (lines back on
   stdout, each line heard on stderr, exit 3 at stdin's end; the line
   "crlf" answers with a CRLF line), a paused child (a partial line,
   then the rest and a second line once a line arrives), or a
   TERM-ignoring child, or an idle child ("ready", then silence until a
   signal). The laws: lines return stripped of newline
   (and CR), stderr is captured while lines are awaited, a timed-out
   read keeps the partial line, Kill reports SIGTERM for a child that
   takes it and SIGKILL after the grace for one that ignores it, Close
   stops and Wait still reports, an RLIMIT_AS bound still lets the
   child run, and a missing binary fails the start. Run freestanding
   by process_test.ergo. */
#include "ergo_os.h"
#include "ergo_sysno.h"

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);

typedef struct { ErgoStr text; bool open; } ErgoChildLine;
typedef struct { int64_t pid, status, signal; ErgoStr stderr_text; bool kill_failed; } ErgoChildStatus;
typedef struct ErgoChildProc ErgoChildProc;

ErgoChildProc *ergo_process_start(const uint8_t *name, int64_t nn, const char *const *args, int64_t nargs,
                                  const char *const *env, int64_t nenv, const uint8_t *dir, int64_t dn,
                                  int64_t limit_bytes, int64_t grace_ns, int64_t *errnum);
bool ergo_process_write_line(ErgoChildProc *p, const uint8_t *line, int64_t n);
void ergo_process_close_stdin(ErgoChildProc *p);
ErgoChildLine ergo_process_read_line(ErgoChildProc *p);
ErgoChildLine ergo_process_read_line_within(ErgoChildProc *p, int64_t timeout_ns);
void ergo_process_kill(ErgoChildProc *p);
ErgoChildStatus ergo_process_wait(ErgoChildProc *p);
void ergo_process_close(ErgoChildProc *p);

static int g_failures = 0;
static const char *g_self = 0;

#define OUT_LIT(s) ((void)ergo_write(2, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))
#define CHECK(cond, what) do { if (!(cond)) { OUT_LIT("FAIL process "); OUT_LIT(what); OUT_LIT("\n"); g_failures++; return; } } while (0)

static int64_t t_len(const char *s) { int64_t n = 0; while (s[n] != 0) n++; return n; }
static bool t_eq(const char *a, const char *b) { int64_t i = 0; while (a[i] != 0 && a[i] == b[i]) i++; return a[i] == b[i]; }
static bool line_eq(ErgoChildLine l, const char *want) {
    return l.open && l.text.len == t_len(want) && (want[0] == 0 || __builtin_memcmp(l.text.ptr, want, (size_t)l.text.len) == 0);
}
static bool contains(ErgoStr s, const char *needle) {
    int64_t nn = t_len(needle);
    if (nn == 0) return true;
    for (int64_t i = 0; i + nn <= s.len; i++) {
        if (__builtin_memcmp(s.ptr + i, needle, (size_t)nn) == 0) return true;
    }
    return false;
}
static void write_all(int32_t fd, const char *s, int64_t n) {
    int64_t at = 0;
    while (at < n) {
        int64_t w = ergo_sys_write(fd, (const void *)(s + at), (size_t)(n - at));
        if (w <= 0) return;
        at += w;
    }
}
static _Noreturn void leave(int64_t code) {
    (void)ergo_sys_call6(ERGO_NR_EXIT_GROUP, code, 0, 0, 0, 0, 0);
    for (;;) { }
}

static int64_t read_line_fd(char *buf, int64_t cap) {
    int64_t n = 0;
    for (;;) {
        char c = 0;
        int64_t r = ergo_sys_read(0, &c, 1);
        if (r <= 0) { if (n == 0) return -1; break; }
        if (c == '\n') break;
        if (n + 1 < cap) buf[n++] = c;
    }
    if (n > 0 && buf[n - 1] == '\r') n--;
    buf[n] = 0;
    return n;
}
static void child_echo(void) {
    char buf[8192];
    for (;;) {
        int64_t n = read_line_fd(buf, (int64_t)sizeof buf);
        if (n < 0) leave(3);
        if (t_eq(buf, "crlf")) {
            write_all(1, "crlfdata\r\n", 10);
        } else {
            write_all(1, "echo:", 5);
            write_all(1, buf, n);
            write_all(1, "\n", 1);
        }
        write_all(2, "err:", 4);
        write_all(2, buf, n);
        write_all(2, "\n", 1);
    }
}

static void child_pause(void) {
    char buf[8192];
    write_all(1, "part", 4);
    if (read_line_fd(buf, (int64_t)sizeof buf) < 0) leave(9);
    write_all(1, "ial-done\nsecond\n", 17);
    for (;;) {
        int64_t n = read_line_fd(buf, (int64_t)sizeof buf);
        if (n < 0) leave(0);
    }
}

typedef struct { void (*handler)(int); uint64_t flags; void (*restorer)(void); uint64_t mask; } SigActionT;

static void child_idle(void) {
    write_all(1, "ready\n", 6);
    for (;;) { (void)ergo_sys_call6(ERGO_NR_PPOLL, 0, 0, 0, 0, 8, 0); }
}

static void child_ignore_term(void) {
    SigActionT act;
    __builtin_memset(&act, 0, sizeof act);
    act.handler = (void (*)(int))(uintptr_t)1;
    (void)ergo_sys_call6(ERGO_NR_RT_SIGACTION, 15, (int64_t)(uintptr_t)&act, 0, 8, 0, 0);
    write_all(1, "ready\n", 6);
    for (;;) { (void)ergo_sys_call6(ERGO_NR_PPOLL, 0, 0, 0, 0, 8, 0); }
}

static ErgoChildProc *start_mode(const char *mode, int64_t limit_bytes, int64_t grace_ns, int64_t *err) {
    const char *args[1] = {mode};
    const char *env[1] = {"PATH=/usr/bin:/bin"};
    return ergo_process_start((const uint8_t *)g_self, t_len(g_self), args, 1, env, 1,
                              (const uint8_t *)"", 0, limit_bytes, grace_ns, err);
}
static bool write_str(ErgoChildProc *p, const char *s) {
    return ergo_process_write_line(p, (const uint8_t *)s, t_len(s));
}
static void case_echo_lines_and_stderr(void) {
    int64_t err = 0;
    ErgoChildProc *p = start_mode("child-echo", 0, 1000000000, &err);
    CHECK(p != NULL && err == 0, "echo-start");
    CHECK(write_str(p, "hello"), "echo-write");
    CHECK(line_eq(ergo_process_read_line(p), "echo:hello"), "echo-line-stripped");
    CHECK(write_str(p, "crlf"), "crlf-write");
    CHECK(line_eq(ergo_process_read_line(p), "crlfdata"), "crlf-line-stripped");
    ergo_process_close_stdin(p);
    ErgoChildLine end = ergo_process_read_line(p);
    CHECK(!end.open, "echo-eof");
    ErgoChildStatus st = ergo_process_wait(p);
    CHECK(st.pid > 0 && st.status == 3 && st.signal == 0 && !st.kill_failed, "echo-wait-status");
    CHECK(contains(st.stderr_text, "err:hello") && contains(st.stderr_text, "err:crlf"), "echo-stderr-captured");
    ergo_process_close(p);
}

static void case_timeout_keeps_partial(void) {
    int64_t err = 0;
    ErgoChildProc *p = start_mode("child-pause", 0, 1000000000, &err);
    CHECK(p != NULL && err == 0, "pause-start");
    ErgoChildLine timed = ergo_process_read_line_within(p, 250000000);
    CHECK(!timed.open, "pause-within-times-out");
    CHECK(write_str(p, "go"), "pause-write");
    CHECK(line_eq(ergo_process_read_line(p), "partial-done"), "pause-partial-kept");
    CHECK(line_eq(ergo_process_read_line(p), "second"), "pause-second-line");
    ergo_process_close_stdin(p);
    ErgoChildStatus st = ergo_process_wait(p);
    CHECK(st.status == 0 && st.signal == 0, "pause-wait-status");
    ergo_process_close(p);
}

static void case_kill_sigterm(void) {
    int64_t err = 0;
    ErgoChildProc *p = start_mode("child-idle", 0, 2000000000, &err);
    CHECK(p != NULL && err == 0, "kill-start");
    CHECK(line_eq(ergo_process_read_line(p), "ready"), "kill-ready");
    ergo_process_kill(p);
    ErgoChildStatus st = ergo_process_wait(p);
    CHECK(st.signal == 15 && st.status == 143 && !st.kill_failed, "kill-sigterm-reported");
    ergo_process_close(p);
}

static void case_kill_after_grace_sigkill(void) {
    int64_t err = 0;
    ErgoChildProc *p = start_mode("child-ignore-term", 0, 100000000, &err);
    CHECK(p != NULL && err == 0, "ignore-start");
    CHECK(line_eq(ergo_process_read_line(p), "ready"), "ignore-ready");
    ergo_process_kill(p);
    ErgoChildStatus st = ergo_process_wait(p);
    CHECK(st.signal == 9 && st.status == 137 && !st.kill_failed, "kill-sigkill-after-grace");
    ergo_process_close(p);
}
static void case_close_then_wait(void) {
    int64_t err = 0;
    ErgoChildProc *p = start_mode("child-idle", 0, 1000000000, &err);
    CHECK(p != NULL && err == 0, "close-start");
    CHECK(line_eq(ergo_process_read_line(p), "ready"), "close-ready");
    ergo_process_close(p);
    ErgoChildStatus st = ergo_process_wait(p);
    CHECK(st.signal == 15 && st.status == 143, "close-then-wait-reports");
}

static void case_limit_bytes(void) {
    int64_t err = 0;
    ErgoChildProc *p = start_mode("child-echo", 268435456, 1000000000, &err);
    CHECK(p != NULL && err == 0, "limit-start");
    CHECK(write_str(p, "bounded"), "limit-write");
    CHECK(line_eq(ergo_process_read_line(p), "echo:bounded"), "limit-line");
    ergo_process_close_stdin(p);
    ErgoChildStatus st = ergo_process_wait(p);
    CHECK(st.status == 3 && st.signal == 0, "limit-wait-status");
    ergo_process_close(p);
}

static void case_start_failures(void) {
    int64_t err = 0;
    const char *env[1] = {"PATH=/usr/bin:/bin"};
    ErgoChildProc *p = ergo_process_start((const uint8_t *)"/nonexistent/ergo-no-such-child", 31,
                                          (const char *const *)0, 0, env, 1,
                                          (const uint8_t *)"", 0, 0, 0, &err);
    CHECK(p == NULL && err == 2, "missing-binary-fails");
    err = 0;
    p = ergo_process_start((const uint8_t *)"", 0, (const char *const *)0, 0, env, 1,
                           (const uint8_t *)"", 0, 0, 0, &err);
    CHECK(p == NULL && err == 22, "empty-name-fails");
}

int main(int argc, char **argv) {
    if (argc > 1 && argv[1][0] == 'c' && argv[1][1] == 'h') {
        if (t_eq(argv[1], "child-echo")) child_echo();
        if (t_eq(argv[1], "child-pause")) child_pause();
        if (t_eq(argv[1], "child-ignore-term")) child_ignore_term();
        if (t_eq(argv[1], "child-idle")) child_idle();
        leave(127);
    }
    g_self = argc > 0 ? argv[0] : "/nonexistent-self";
    case_echo_lines_and_stderr();
    case_timeout_keeps_partial();
    case_kill_sigterm();
    case_kill_after_grace_sigkill();
    case_close_then_wait();
    case_limit_bytes();
    case_start_failures();
    if (g_failures != 0) { OUT_LIT("process_test failures\n"); return 1; }
    OUT_LIT("process_test ok\n");
    return 0;
}




