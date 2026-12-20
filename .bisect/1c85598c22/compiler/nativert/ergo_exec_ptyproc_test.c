/* ergo_exec_ptyproc_test.c: freestanding driver of ergo_exec_ptyproc.c
   (ExecStartWithPTY / ExecSpawnWithPTY's child start). It spawns
   /bin/sh on a fresh PTY slave as controlling terminal, writes a line
   to the master and requires the child's echo of it, its /dev/tty
   write and its exit 0; then a missing program, which must come back
   ENOENT reaped. It skips cleanly only when /dev/ptmx itself is
   unavailable (EACCES/ENOENT). Every wait is a read to the slave's end
   or a wait4, never a time. Run freestanding by
   exec_ptyproc_test.ergo's ExecPTYChildFreestandingEchoAndNotFound. */

#include "ergo_rt.h"
#include "ergo_os.h"

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
int64_t ergo_exec_pty_alloc(uint8_t *slave_path, int64_t slave_cap, int64_t *slave_len, int64_t *out_master, int64_t *out_err);
int64_t ergo_exec_pty_spawn(const uint8_t *slave_path, int64_t slave_len, const uint8_t *prog, int64_t prog_len, const char *const *argv, const char *const *envp, const uint8_t *dir, int64_t dir_len, int64_t *out_pid, int64_t *out_start, int64_t *out_err);
int64_t ergo_exec_pty_reap(int64_t pid, int64_t *out_status, int64_t *out_sig, int64_t *out_err);

#if defined(__x86_64__)
__asm__(
    ".text\n"
    ".globl _start\n"
    "_start:\n"
    "\txor %ebp, %ebp\n"
    "\tmov (%rsp), %r12\n"
    "\tlea 8(%rsp), %r13\n"
    "\tlea 8(%r13,%r12,8), %r14\n"
    "\tand $-16, %rsp\n"
    "\tmov %r12, %rdi\n"
    "\tmov %r13, %rsi\n"
    "\tmov %r14, %rdx\n"
    "\tcall main\n"
    "\tmov %eax, %edi\n"
    "\tmov $231, %eax\n"
    "\tsyscall\n"
    "\thlt\n");
#elif defined(__aarch64__)
__asm__(
    ".text\n"
    ".globl _start\n"
    "_start:\n"
    "\tmov x29, #0\n"
    "\tmov x30, #0\n"
    "\tldr x19, [sp]\n"
    "\tadd x20, sp, #8\n"
    "\tadd x21, x20, x19, lsl #3\n"
    "\tadd x21, x21, #8\n"
    "\tmov x0, x19\n"
    "\tmov x1, x20\n"
    "\tmov x2, x21\n"
    "\tbl main\n"
    "\tmov x8, #94\n"
    "\tsvc #0\n"
    "\tbrk #0\n");
#endif

static int64_t sys6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e) {
    return ergo_sys_call6(n, a, b, c, d, e, 0);
}

#if defined(__x86_64__)
enum { T_READ = 0, T_WRITE = 1, T_CLOSE = 3, T_WAIT4 = 61 };
#else
enum { T_READ = 63, T_WRITE = 64, T_CLOSE = 57, T_WAIT4 = 260 };
#endif

static int failures;

static void say(const char *s) {
    int64_t n = 0;
    while (s[n] != 0) {
        n++;
    }
    (void)sys6(T_WRITE, 1, (int64_t)(uintptr_t)s, n, 0, 0);
}

#define CHECK(cond, what)                                     \
    do {                                                      \
        if (!(cond)) {                                        \
            say("FAIL ");                                     \
            say(what);                                        \
            say("\n");                                        \
            failures++;                                       \
        }                                                     \
    } while (0)

static void say_i64(int64_t v) {
    char b[24];
    int64_t n = 0;
    uint64_t u = v < 0 ? (uint64_t)(-(v + 1)) + 1 : (uint64_t)v;
    if (v < 0) {
        b[n++] = '-';
    }
    char r[24];
    int64_t m = 0;
    do {
        r[m++] = (char)('0' + u % 10);
        u /= 10;
    } while (u != 0);
    while (m > 0) {
        b[n++] = r[--m];
    }
    (void)sys6(T_WRITE, 1, (int64_t)(uintptr_t)b, n, 0, 0);
}

static bool contains(const uint8_t *p, int64_t n, const char *needle) {
    int64_t m = 0;
    while (needle[m] != 0) {
        m++;
    }
    if (m == 0 || n < m) {
        return false;
    }
    for (int64_t i = 0; i + m <= n; i++) {
        bool ok = true;
        for (int64_t j = 0; j < m; j++) {
            if (p[i + j] != (uint8_t)needle[j]) {
                ok = false;
                break;
            }
        }
        if (ok) {
            return true;
        }
    }
    return false;
}

int main(int argc, char **argv, char **envp) {
    (void)argc;
    (void)argv;
    (void)envp;
    uint8_t slave[64];
    int64_t slave_len = 0, master = -1, err = 0;
    if (ergo_exec_pty_alloc(slave, (int64_t)sizeof slave, &slave_len, &master, &err) != 0) {
        if (err == 13 /* EACCES */ || err == 2 /* ENOENT */) {
            say("SKIP no ptmx\n");
            return 0;
        }
        say("FAIL alloc\n");
        return 1;
    }
    static const char *const env[] = {"PATH=/usr/bin:/bin", NULL};
    static const char *const shargv[] = {"sh", "-c", "test -t 0 && test -t 1 && echo tty > /dev/tty && read x && echo ok:$x", NULL};
    int64_t pid = 0, start = 0;
    err = 0;
    int64_t r = ergo_exec_pty_spawn(slave, slave_len, (const uint8_t *)"/bin/sh", 7, shargv, env, NULL, 0, &pid, &start, &err);
    if (r != 0) {
        say("spawn err=");
        say_i64(err);
        say(" slave_len=");
        say_i64(slave_len);
        say("\n");
    }
    CHECK(r == 0, "spawn echo");
    CHECK(pid > 0, "pid positive");
    CHECK(start > 0, "start ticks positive");
    if (r == 0) {
        static const char line[] = "hello\n";
        (void)sys6(T_WRITE, master, (int64_t)(uintptr_t)line, (int64_t)sizeof line - 1, 0, 0);
        uint8_t buf[4096];
        int64_t n = 0;
        for (;;) {
            int64_t k = sys6(T_READ, master, (int64_t)(uintptr_t)(buf + n), (int64_t)sizeof buf - n, 0, 0);
            if (k == -4 /* EINTR */) {
                continue;
            }
            if (k <= 0) {
                break;
            }
            n += k;
            if (n == (int64_t)sizeof buf) {
                break;
            }
        }
        CHECK(contains(buf, n, "tty"), "output has tty through controlling terminal");
        CHECK(contains(buf, n, "ok:hello"), "output echoes ok:hello");
        int64_t status = -1, sig = -1, rerr = 0;
        CHECK(ergo_exec_pty_reap(pid, &status, &sig, &rerr) == 0, "reap echo child");
        CHECK(status == 0, "echo child exits 0");
    }
    static const char *const badargv[] = {"/nonexistent_ergo_bin", NULL};
    int64_t pid2 = -1, start2 = -1;
    err = 0;
    r = ergo_exec_pty_spawn(slave, slave_len, (const uint8_t *)"/nonexistent_ergo_bin", 21, badargv, env, NULL, 0, &pid2, &start2, &err);
    CHECK(r != 0, "missing program spawn fails");
    if (err != 2) {
        say("bad err=");
        say_i64(err);
        say("\n");
    }
    CHECK(err == 2, "missing program is ENOENT");
    CHECK(pid2 == 0, "missing program gives no pid");
    {
        int32_t st = 0;
        int64_t w;
        int tries = 0;
        do {
            w = sys6(T_WAIT4, -1, (int64_t)(uintptr_t)&st, 1 /* WNOHANG */, 0, 0);
            tries++;
        } while (w == -4 && tries < 1000);
        CHECK(w == -10, "no zombie left");
    }
    (void)sys6(T_CLOSE, master, 0, 0, 0, 0);
    if (failures == 0) {
        say("ok ptyproc\n");
    }
    return failures == 0 ? 0 : 1;
}
