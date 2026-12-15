/* ergo_exec_detach_test.c: laws of ergo_exec_detach.c (std exec DetachedRun). */
#include "ergo_rt.h"
#include "ergo_sysno.h"
int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
typedef struct ErgoDetachedRun ErgoDetachedRun;
typedef struct { int64_t pid, start; ErgoStr name; } ErgoExecDetachedInfo;
ErgoDetachedRun *ergo_exec_detached_new(int64_t pid, int64_t start, ErgoStr name, ErgoStr buffered_stdout, ErgoStr buffered_stderr, int32_t stdin_fd, int32_t stdout_fd, int32_t stderr_fd);
ErgoExecDetachedInfo ergo_exec_detached_info(const ErgoDetachedRun *d);
ErgoStr ergo_exec_detached_buffered_stdout(const ErgoDetachedRun *d);
ErgoStr ergo_exec_detached_buffered_stderr(const ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stdin(ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stdout(ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stderr(ErgoDetachedRun *d);
ErgoExecDetachedInfo ergo_exec_detached_into_detached(ErgoDetachedRun *d);
void ergo_exec_detached_close(ErgoDetachedRun *d);
enum { T_READ=0, T_WRITE=1, T_CLOSE=3, T_KILL=62, T_FCNTL=72, T_CLONE=56, T_WAIT4=61, T_PIPE2=293, T_EXIT_GROUP=231, T_F_GETFD=1, T_EBADF=9, T_EINTR=4, T_SIGCHLD=17 };
static int g_failures = 0;
static int32_t g_hold_r = -1;
static int32_t g_hold_w = -1;
#define OUT_LIT(s) ((void)ergo_write(2, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1)))
static void out_u64(uint64_t v) { uint8_t buf[20]; int i = 20; do { buf[--i] = (uint8_t)('0' + (v % 10u)); v /= 10u; } while (v != 0u); (void)ergo_write(2, buf + i, (int64_t)(20 - i)); }
#define CHECK(cond) do { if (!(cond)) { OUT_LIT("FAIL line "); out_u64((uint64_t)__LINE__); OUT_LIT("\n"); g_failures++; } } while (0)
static int64_t sys(int64_t nr, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e) { return ergo_sys_call6(nr, a, b, c, d, e, 0); }
static bool text_is(ErgoStr s, const char *lit) { int64_t n = 0; while (lit[n] != 0) { n++; } return s.len == n && (n == 0 || __builtin_memcmp(s.ptr, lit, (size_t)n) == 0); }
static bool fd_valid(int32_t fd) { return fd >= 0 && sys(T_FCNTL, fd, T_F_GETFD, 0, 0, 0) >= 0; }
static bool fd_gone(int32_t fd) { return sys(T_FCNTL, fd, T_F_GETFD, 0, 0, 0) == -T_EBADF; }
int main(void) {
 int32_t hold[2] = {-1,-1}, outp[2] = {-1,-1}, errp[2] = {-1,-1}, inp[2] = {-1,-1};
 CHECK(sys(T_PIPE2,(int64_t)(uintptr_t)hold,0,0,0,0)==0);
 CHECK(sys(T_PIPE2,(int64_t)(uintptr_t)outp,0,0,0,0)==0);
 CHECK(sys(T_PIPE2,(int64_t)(uintptr_t)errp,0,0,0,0)==0);
 CHECK(sys(T_PIPE2,(int64_t)(uintptr_t)inp,0,0,0,0)==0);
 g_hold_r = hold[0]; g_hold_w = hold[1];
 uint8_t *stack = (uint8_t *)ergo_alloc(65536u);
 int64_t child = sys(T_CLONE, T_SIGCHLD, (int64_t)(uintptr_t)(stack + 65536u - 16u), 0, 0, 0);
 if (child == 0) { char b; (void)sys(T_CLOSE, g_hold_w, 0,0,0,0); for (;;) { int64_t n = sys(T_READ, g_hold_r, (int64_t)(uintptr_t)&b, 1, 0, 0); if (n <= 0) break; } (void)sys(T_EXIT_GROUP,0,0,0,0,0); for (;;) {} }
 CHECK(child > 0);
 CHECK(sys(T_WRITE, outp[1], (int64_t)(uintptr_t)"live-out", 8, 0, 0) == 8);
 ErgoDetachedRun *d = ergo_exec_detached_new(child, 4242, ERGO_STR_LIT("worker"), ERGO_STR_LIT("buf-out"), ERGO_STR_LIT("buf-err"), inp[1], outp[0], errp[0]);
 CHECK(d != NULL);
 ErgoExecDetachedInfo info = ergo_exec_detached_info(d);
 CHECK(info.pid == child); CHECK(info.start == 4242); CHECK(text_is(info.name, "worker"));
 CHECK(text_is(ergo_exec_detached_buffered_stdout(d), "buf-out"));
 CHECK(text_is(ergo_exec_detached_buffered_stderr(d), "buf-err"));
 int32_t taken = ergo_exec_detached_take_stdout(d);
 CHECK(taken == outp[0]); CHECK(ergo_exec_detached_take_stdout(d) == -1);
 ergo_exec_detached_close(d);
 CHECK(ergo_exec_detached_take_stdout(d) == -1);
 CHECK(ergo_exec_detached_take_stderr(d) == -1);
 CHECK(ergo_exec_detached_take_stdin(d) == -1);
 CHECK(fd_gone(errp[0])); CHECK(fd_gone(inp[1])); CHECK(fd_valid(taken));
 char buf[9]; buf[8] = 0; int64_t got = 0;
 while (got != 8) { int64_t n = sys(T_READ, taken, (int64_t)(uintptr_t)(buf + got), (int64_t)(8 - got), 0, 0); if (n == -T_EINTR) continue; if (n <= 0) break; got += n; }
 CHECK(got == 8 && __builtin_memcmp(buf, "live-out", 8u) == 0);
 CHECK(sys(T_KILL, child, 0, 0, 0, 0) == 0);
 int32_t err2[2] = {-1,-1};
 CHECK(sys(T_PIPE2,(int64_t)(uintptr_t)err2,0,0,0,0)==0);
 ErgoDetachedRun *d2 = ergo_exec_detached_new(child, 7, ERGO_STR_LIT("w2"), ERGO_STR_LIT(""), ERGO_STR_LIT(""), -1, -1, err2[0]);
 ErgoExecDetachedInfo info2 = ergo_exec_detached_into_detached(d2);
 CHECK(info2.pid == child && info2.start == 7 && text_is(info2.name, "w2"));
 CHECK(fd_gone(err2[0])); CHECK(ergo_exec_detached_take_stderr(d2) == -1);
 CHECK(sys(T_KILL, child, 0, 0, 0, 0) == 0);
 (void)sys(T_CLOSE, hold[1], 0,0,0,0);
 int64_t status = 0, w; do { w = sys(T_WAIT4, child, (int64_t)(uintptr_t)&status, 0, 0, 0); } while (w == -T_EINTR);
 CHECK(w == child);
 (void)sys(T_CLOSE, taken, 0,0,0,0); (void)sys(T_CLOSE, outp[1], 0,0,0,0); (void)sys(T_CLOSE, errp[1], 0,0,0,0); (void)sys(T_CLOSE, inp[0], 0,0,0,0); (void)sys(T_CLOSE, err2[1], 0,0,0,0); (void)sys(T_CLOSE, hold[0], 0,0,0,0);
 if (g_failures != 0) { OUT_LIT("ergo_exec_detach_test: "); out_u64((uint64_t)g_failures); OUT_LIT(" check(s) failed\n"); return 1; }
 OUT_LIT("ergo_exec_detach_test: all checks hold\n"); return 0;
}
