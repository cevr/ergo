/* ergo_exec_darwin.c: ergo_exec.c's host primitives (std exec's Run,
   RunIn, Spawn, Alive, Kill, PollDetached, WaitDetached, Replace, Start
   and its Running, Script's replay, the PTY and raw-descriptor calls) on
   macOS, over libSystem. macOS has no stable system-call numbers a
   program may make (ergo_sys_darwin.c), so each Linux call of ergo_exec.c
   is here the C library's of the same work, and every errno is Darwin's:

     pipe2(O_CLOEXEC)     pipe(2) and fcntl(FD_CLOEXEC), under fork_mu,
                          which every fork here takes too (Go's ForkLock),
                          so no child started meanwhile inherits a pipe
                          before its close-on-exec is set
     clone                fork(2)
     pidfd                a kqueue(2) watching the pid (EVFILT_PROC,
                          NOTE_EXIT), readable to poll(2) once it ended
     ppoll                poll(2), its bound rounded up to a millisecond
     /proc/<pid>/stat     proc_pidinfo(PROC_PIDTBSDINFO): the state
                          (SZOMB) and the start time in microseconds
                          (pbi_start_tvsec * 1000000 + pbi_start_tvusec),
                          the token Spawn gives against pid reuse
     PR_SET_PDEATHSIG     the input's writer watches this process with a
                          kqueue and ends when it does
     rt_sigtimedwait      sigpending(2) then sigwait(2): a SIGPIPE the
                          writes raised is taken only when it is pending
     /dev/ptmx            posix_openpt, grantpt, unlockpt, ptsname_r

   The sandbox of a test's folder (ergo_exec_run_in, ergo_exec_start with
   a root) is a seatbelt: /usr/bin/sandbox-exec applies seatbelt_profile
   and execs the program in place, as runtime/v1/exec's
   exec_sandbox_other.go does on the Go route. A host that applies none,
   as for a process in a seatbelt itself, fails the request at the
   sandbox's first step (SB_START); nothing runs unconfined.
   The request's wire, the order of the checks, the deadlines
   (execWaitDelay, execReapWait) and every answer's shape are
   ergo_exec.c's; read it for the why of each step. On any other target
   this file is empty, so a build may list it beside ergo_exec.c. */
#if defined(__APPLE__)
#include "ergo_rt.h"
#include "ergo_os.h"

#include <errno.h>
#include <fcntl.h>
#include <libproc.h>
#include <limits.h>
#include <poll.h>
#include <signal.h>
#include <stdlib.h>
#include <sys/event.h>
#include <sys/ioctl.h>
#include <sys/proc_info.h>
#include <sys/resource.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

uint8_t *ergo_host_block(int64_t cap);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

/* Go's execWaitDelay and execReapWait, in nanoseconds. */
static const int64_t wait_delay = 500000000;
static const int64_t reap_wait = 500000000;

enum { XE_PATH_MAX = PATH_MAX };

/* ---- The host's blocks, for a link without ergo_fs.c ---- */

/* ergo_fs.c's (its strong definitions win where it is linked): a fresh
   byte block of cap bytes, the caller's to drop, and a fresh string. */
static _Noreturn void host_oom(void) {
    static const char msg[] = "fatal error: runtime: out of memory\n";
    (void)write(2, msg, sizeof msg - 1);
    _exit(2);
}

__attribute__((weak)) uint8_t *ergo_host_block(int64_t cap) {
    if (cap < 0) {
        host_oom();
    }
    uint8_t *q = ergo_rc_alloc((uint64_t)(cap == 0 ? 1 : cap), 0x5354u /* ergo_fs.c's HOST_BYTES */, 0u);
    if (q == NULL) {
        host_oom();
    }
    return q;
}

__attribute__((weak)) ErgoStr ergo_host_text(const uint8_t *p, int64_t n) {
    uint8_t *q = ergo_host_block(n);
    if (n > 0) {
        __builtin_memcpy(q, p, (size_t)n);
    }
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

/* ---- System calls as ergo_exec.c reads them: a result, or -errno ---- */

static int64_t neg(int64_t r) {
    return r < 0 ? -(int64_t)errno : r;
}

static int64_t now_ns(void) {
    struct timespec t = {0, 0};
    (void)clock_gettime(CLOCK_MONOTONIC, &t);
    return (int64_t)t.tv_sec * 1000000000 + (int64_t)t.tv_nsec;
}

static void xclose(int32_t fd) {
    if (fd >= 0) {
        (void)close(fd);
    }
}

/* poll(2) over fds for at most ns (-1: no bound), rounded up to a
   millisecond so a bound never ends early: its count, or -errno. */
static int64_t xpoll(struct pollfd *fds, int64_t nf, int64_t ns) {
    int ms = -1;
    if (ns >= 0) {
        int64_t m = (ns + 999999) / 1000000;
        ms = m > INT_MAX ? INT_MAX : (int)m;
    }
    return neg(poll(fds, (nfds_t)nf, ms));
}

static void pause_ns(int64_t ns) {
    struct timespec t = {(time_t)(ns / 1000000000), (long)(ns % 1000000000)};
    (void)nanosleep(&t, NULL);
}

/* Go's syscall.ForkLock: held while a pipe's ends get their close-on-exec
   and across each fork, so a fork never copies an end without it. */
static ErgoLock fork_mu = ERGO_LOCK_INIT;

/* pipe2(p, O_CLOEXEC): 0 or -errno. */
static int64_t xpipe(int32_t p[2]) {
    int q[2] = {-1, -1};
    ergo_lock(&fork_mu);
    int64_t e = neg(pipe(q));
    if (e == 0 && (fcntl(q[0], F_SETFD, FD_CLOEXEC) < 0 || fcntl(q[1], F_SETFD, FD_CLOEXEC) < 0)) {
        e = -(int64_t)errno;
        (void)close(q[0]);
        (void)close(q[1]);
    }
    ergo_unlock(&fork_mu);
    if (e == 0) {
        p[0] = q[0];
        p[1] = q[1];
    }
    return e;
}

/* xpipe for the other Darwin units (ergo_exec_pipe_darwin.c), so a pipe
   made there is under the one fork lock too. */
int64_t ergo_exec_host_pipe(int32_t p[2]);
int64_t ergo_exec_host_pipe(int32_t p[2]) { return xpipe(p); }

static int64_t xfork(void) {
    ergo_lock(&fork_mu);
    int64_t pid = neg(fork());
    if (pid != 0) {
        ergo_unlock(&fork_mu);
    }
    return pid;
}

/* xfork for ergo_exec_ptyproc_darwin.c, under the one fork lock too. */
int64_t ergo_exec_host_fork(void);
int64_t ergo_exec_host_fork(void) { return xfork(); }

/* The pidfd of pid: a kqueue that turns readable when pid ends; -errno
   (-ESRCH: pid is gone already, or ended unreaped). */
static int64_t proc_watch(int64_t pid) {
    int64_t kq = neg(kqueue());
    if (kq < 0) {
        return kq;
    }
    (void)fcntl((int)kq, F_SETFD, FD_CLOEXEC); /* a kqueue is never inherited by a fork */
    struct kevent ev;
    EV_SET(&ev, (uintptr_t)pid, EVFILT_PROC, EV_ADD | EV_CLEAR, NOTE_EXIT, 0, NULL);
    int64_t r;
    do {
        r = neg(kevent((int)kq, &ev, 1, NULL, 0, NULL));
    } while (r == -EINTR);
    if (r < 0) {
        xclose((int32_t)kq);
        return r;
    }
    return kq;
}

/* SIGPIPE blocked while this thread writes; *old the mask to restore. */
static void pipe_block(sigset_t *old) {
    sigset_t s;
    sigemptyset(&s);
    sigaddset(&s, SIGPIPE);
    (void)pthread_sigmask(SIG_BLOCK, &s, old);
}

/* Takes a SIGPIPE the writes raised (rt_sigtimedwait with no wait), then
   restores the mask. */
static void pipe_unblock(const sigset_t *old) {
    sigset_t s, pend;
    sigemptyset(&s);
    sigaddset(&s, SIGPIPE);
    while (sigpending(&pend) == 0 && sigismember(&pend, SIGPIPE)) {
        int got = 0;
        (void)sigwait(&s, &got);
    }
    (void)pthread_sigmask(SIG_SETMASK, old, NULL);
}

/* ---- The request ---- */

/* One field of the request at *at: its bytes in *f, *fn; false when the
   request is malformed (std exec wrote it, so never). */
static bool field(const uint8_t *p, int64_t n, int64_t *at, const uint8_t **f, int64_t *fn) {
    int64_t i = *at, len = 0;
    if (i >= n) {
        return false;
    }
    while (i < n && p[i] != ':') {
        if (p[i] < '0' || p[i] > '9') {
            return false;
        }
        len = len * 10 + (p[i] - '0');
        i++;
    }
    if (i >= n || len > n - i - 1) {
        return false;
    }
    *f = p + i + 1;
    *fn = len;
    *at = i + 1 + len;
    return true;
}

static bool has_nul(const uint8_t *p, int64_t n) {
    for (int64_t i = 0; i < n; i++) {
        if (p[i] == 0) {
            return true;
        }
    }
    return false;
}

/* A NUL-terminated copy of p's n bytes, from the bump block at *b. */
static char *cstr(uint8_t **b, const uint8_t *p, int64_t n) {
    char *s = (char *)*b;
    if (n > 0) {
        __builtin_memcpy(s, p, (size_t)n);
    }
    s[n] = 0;
    *b += n + 1;
    return s;
}

/* A growing byte buffer of one stream. */
typedef struct { uint8_t *p; int64_t len, cap; } XBuf;

static void buf_read(XBuf *b, int32_t fd, bool *open) {
    if (b->len == b->cap) {
        int64_t cap = b->cap < 512 ? 512 : b->cap * 2;
        uint8_t *q = ergo_host_block(cap);
        if (b->len > 0) {
            __builtin_memcpy(q, b->p, (size_t)b->len);
        }
        if (b->p != NULL) {
            ergo_rc_drop(b->p, NULL);
        }
        b->p = q;
        b->cap = cap;
    }
    int64_t r = neg(read(fd, b->p + b->len, (size_t)(b->cap - b->len)));
    if (r > 0) {
        b->len += r;
    } else if (r != -EINTR && r != -EAGAIN) {
        *open = false; /* the end, or a failure Go's ReadFrom ends at too */
    }
}

static ErgoStr buf_text(XBuf *b) {
    ErgoStr s = ergo_host_text(b->p == NULL ? (const uint8_t *)"" : b->p, b->len);
    if (b->p != NULL) {
        ergo_rc_drop(b->p, NULL);
    }
    return s;
}

static ErgoExecRun fail_run(int64_t kind, int64_t e) {
    ErgoExecRun r;
    r.status = 0;
    r.out = ergo_host_text((const uint8_t *)"", 0);
    r.err = ergo_host_text((const uint8_t *)"", 0);
    r.kind = kind;
    r.errnum = e;
    return r;
}

/* Go's os.Stat of the n bytes at p: 0 and *mode, or the errno (EINVAL
   for a NUL, ENAMETOOLONG for a name no path holds). */
static int64_t stat_mode(const uint8_t *p, int64_t n, mode_t *mode) {
    char path[XE_PATH_MAX];
    if (has_nul(p, n)) {
        return EINVAL;
    }
    if (n >= XE_PATH_MAX) {
        return ENAMETOOLONG;
    }
    if (n > 0) {
        __builtin_memcpy(path, p, (size_t)n);
    }
    path[n] = 0;
    struct stat st;
    int r;
    do {
        r = stat(path, &st);
    } while (r < 0 && errno == EINTR);
    if (r < 0) {
        return errno;
    }
    *mode = st.st_mode;
    return 0;
}

/* Go's ExecLookPath over path: the program's file in out, 0; or kind 1
   (none) or 2 (one found that may not run). */
static int64_t look_path(const uint8_t *name, int64_t nn, const uint8_t *path, int64_t pn, char out[XE_PATH_MAX]) {
    bool denied = false;
    int64_t i = 0;
    for (;;) {
        int64_t j = i;
        while (j < pn && path[j] != ':') {
            j++;
        }
        int64_t dn = j - i;
        if (dn > 0 && path[i] == '/' && dn + 1 + nn < XE_PATH_MAX) {
            uint8_t file[XE_PATH_MAX];
            __builtin_memcpy(file, path + i, (size_t)dn);
            file[dn] = '/';
            if (nn > 0) {
                __builtin_memcpy(file + dn + 1, name, (size_t)nn);
            }
            int64_t fn = dn + 1 + nn;
            mode_t mode = 0;
            if (stat_mode(file, fn, &mode) == 0 && (mode & S_IFMT) == S_IFREG) {
                __builtin_memcpy(out, file, (size_t)fn);
                out[fn] = 0;
                int a;
                do {
                    a = faccessat(AT_FDCWD, out, X_OK, 0);
                } while (a < 0 && errno == EINTR);
                if (a == 0) {
                    return 0;
                }
                denied = true;
            }
        }
        if (j >= pn) {
            break;
        }
        i = j + 1;
    }
    return denied ? 2 : 1;
}

/* fd as the child's descriptor to (dup2; one already there loses its
   close-on-exec, as Go's forkExec does). */
static int64_t onto(int32_t fd, int32_t to) {
    if (fd == to) {
        return neg(fcntl(fd, F_SETFD, 0));
    }
    int64_t r;
    do {
        r = neg(dup2(fd, to));
    } while (r == -EINTR);
    return r < 0 ? r : 0;
}

/* What a child that did not reach its execve tells the parent on the
   report pipe: the errno, and the sandbox's step (always 0 here). */
typedef struct { int32_t code, step, arg; } XReport;

/* ergo_exec.c's sandbox steps, those a seatbelt has. */
enum { SB_START = 1, SB_BIND = 5 };

/* The folder's sandbox: reads everywhere, writes in ROOT and to the
   devices (exec_sandbox_other.go's execSeatbeltProfile). */
static const char seatbelt[] = "/usr/bin/sandbox-exec";
static const char seatbelt_profile[] =
    "(version 1)(allow default)(deny file-write*)(allow file-write* (subpath (param \"ROOT\")))(allow file-write-data (subpath \"/dev\"))";

/* The words before a confined program's own arguments: sandbox-exec, -D,
   ROOT=<folder>, -p, the profile and --; decode leaves room for them
   before argv. */
enum { SEATBELT_WORDS = 6 };

/* The -D word's text, of the folder with its links resolved (a seatbelt
   compares resolved paths); the caller's until the command started. */
typedef struct { char text[5 + XE_PATH_MAX]; } XRoot;

/* A command decoded from a request (ergo_exec.c's XCmd). */
typedef struct {
    const uint8_t *name, *input;
    int64_t nn, inn;
    char dir[XE_PATH_MAX];
    char prog[XE_PATH_MAX];
    uint8_t *block;
    char **argv, **envp;
    char **boxed; /* the seatbelt's command line, or NULL on the host */
    bool nul;
    bool wrapper_limit;
    int64_t data_limit;
    int32_t wrap_exit;
    char wrap_msg[512];
    int64_t wrap_msg_len;
} XCmd;

static int64_t xstrlen(const char *s) {
    int64_t n = 0;
    while (s[n] != 0) {
        n++;
    }
    return n;
}

/* env_get reads key's value from an environment entry "key=value". */
static bool env_get(const char *entry, const char *key, const char **val, int64_t *vlen) {
    int64_t k = xstrlen(key);
    for (int64_t i = 0; i < k; i++) {
        if (entry[i] != key[i]) {
            return false;
        }
    }
    if (entry[k] != '=') {
        return false;
    }
    const char *v = entry + k + 1;
    *val = v;
    *vlen = xstrlen(v);
    return true;
}

static bool env_key_in(const char *entry, const char *key) {
    int64_t k = xstrlen(key);
    for (int64_t i = 0; i < k; i++) {
        if (entry[i] != key[i]) {
            return false;
        }
    }
    return entry[k] == '=';
}

/* parse_positive parses a decimal limit > 0, the range the process
   wrapper accepts (Go strconv.ParseInt then limitBytes <= 0 rejected). */
static bool parse_positive(const char *s, int64_t n, int64_t *out) {
    int64_t i = 0;
    if (i < n && s[i] == '+') {
        i++;
    }
    if (i >= n) {
        return false;
    }
    uint64_t v = 0;
    const uint64_t max = 0x7fffffffffffffffULL;
    for (; i < n; i++) {
        if (s[i] < '0' || s[i] > '9') {
            return false;
        }
        uint64_t d = (uint64_t)(s[i] - '0');
        if (v > (max - d) / 10) {
            return false;
        }
        v = v * 10 + d;
    }
    if (v == 0) {
        return false;
    }
    *out = (int64_t)v;
    return true;
}

static void wrap_set_fail(XCmd *c, int32_t code, const char *msg) {
    int64_t n = xstrlen(msg);
    if (n > (int64_t)sizeof(c->wrap_msg) - 1) {
        n = (int64_t)sizeof(c->wrap_msg) - 1;
    }
    __builtin_memcpy(c->wrap_msg, msg, (size_t)n);
    c->wrap_msg[n] = 0;
    c->wrap_msg_len = n;
    c->wrap_exit = code;
}

/* wrap_set_invalid_limit writes Go's processWrapperExit line for a bad
   __ERGO_PROCESS_BYTES value, quoting the raw text as strconv.Quote does
   for the control characters a limit string can hold. */
static void wrap_set_invalid_limit(XCmd *c, const char *raw, int64_t rn) {
    char buf[512];
    int64_t n = 0;
    const char *prefix = "ergo process wrapper: invalid memory limit \"";
    for (int64_t i = 0; prefix[i] != 0 && n < (int64_t)sizeof(buf) - 8; i++) {
        buf[n++] = prefix[i];
    }
    const char *hex = "0123456789abcdef";
    for (int64_t i = 0; i < rn && n < (int64_t)sizeof(buf) - 8; i++) {
        unsigned char ch = (unsigned char)raw[i];
        if (ch == '"' || ch == '\\') {
            buf[n++] = '\\';
            buf[n++] = (char)ch;
        } else if (ch == '\a') {
            buf[n++] = '\\';
            buf[n++] = 'a';
        } else if (ch == '\b') {
            buf[n++] = '\\';
            buf[n++] = 'b';
        } else if (ch == '\f') {
            buf[n++] = '\\';
            buf[n++] = 'f';
        } else if (ch == '\n') {
            buf[n++] = '\\';
            buf[n++] = 'n';
        } else if (ch == '\r') {
            buf[n++] = '\\';
            buf[n++] = 'r';
        } else if (ch == '\t') {
            buf[n++] = '\\';
            buf[n++] = 't';
        } else if (ch == '\v') {
            buf[n++] = '\\';
            buf[n++] = 'v';
        } else if (ch < 0x20 || ch == 0x7f) {
            buf[n++] = '\\';
            buf[n++] = 'x';
            buf[n++] = hex[(ch >> 4) & 15];
            buf[n++] = hex[ch & 15];
        } else {
            buf[n++] = (char)ch;
        }
    }
    if (n < (int64_t)sizeof(buf) - 4) {
        buf[n++] = '"';
    }
    if (n < (int64_t)sizeof(buf) - 1) {
        buf[n++] = '\n';
    }
    buf[n] = 0;
    wrap_set_fail(c, 126, buf);
}

/* exit_with_line is Go's processWrapperExit: one line on standard error,
   then the exit code. */
static _Noreturn void exit_with_line(int32_t code, const char *msg, int64_t n) {
    int64_t at = 0;
    while (at < n) {
        int64_t w = neg(write(2, msg + at, (size_t)(n - at)));
        if (w == -EINTR) {
            continue;
        }
        if (w <= 0) {
            break;
        }
        at += w;
    }
    _exit(code);
}

/* apply_bytes_limit is Go's applyProcessBytesLimit on Darwin: RLIMIT_DATA
   is not enforced by XNU for malloc, and RLIMIT_AS cannot go below the
   process's current virtual reservation (the shared cache's ~466 GiB), so
   the bound is that current virtual size plus bytes. */
static int64_t apply_bytes_limit(int64_t bytes) {
    struct proc_taskinfo ti;
    int n = proc_pidinfo(getpid(), PROC_PIDTASKINFO, 0, &ti, sizeof ti);
    if (n != (int)sizeof ti) {
        return n < 0 ? -(int64_t)errno : -(int64_t)EIO;
    }
    struct rlimit old;
    if (getrlimit(RLIMIT_AS, &old) != 0) {
        return -(int64_t)errno;
    }
    uint64_t base = ti.pti_virtual_size;
    uint64_t want = (uint64_t)bytes;
    const uint64_t inf = (uint64_t)RLIM_INFINITY;
    if (base > inf - want) {
        want = inf;
    } else {
        want += base;
    }
    if (old.rlim_max != (rlim_t)RLIM_INFINITY && (rlim_t)want > old.rlim_max) {
        want = (uint64_t)old.rlim_max;
    }
    struct rlimit nw = {(rlim_t)want, (rlim_t)want};
    if (setrlimit(RLIMIT_AS, &nw) != 0) {
        return -(int64_t)errno;
    }
    return 0;
}

/* child_wrapper_hook is the process wrapper's init in the child before
   execve: a wrapper failure prints its line and exits 127/126; a memory
   bound sets RLIMIT_AS, in the wrapper or for the bytes-only program. */
static void child_wrapper_hook(const XCmd *c) {
    if (c->wrap_exit != 0) {
        exit_with_line(c->wrap_exit, c->wrap_msg, c->wrap_msg_len);
    }
    if (c->data_limit > 0) {
        int64_t le = apply_bytes_limit(c->data_limit);
        if (le < 0) {
            const char *msg = c->wrapper_limit ? "ergo process wrapper: setrlimit(RLIMIT_AS) failed\n"
                                               : "ergo process limit: setrlimit(RLIMIT_AS) failed\n";
            exit_with_line(126, msg, xstrlen(msg));
        }
    }
}

static _Noreturn void report(int32_t fd, int64_t e) {
    XReport r = {(int32_t)-e, 0, 0};
    (void)write(fd, &r, sizeof r);
    _exit(127);
}

static int64_t read_report(int32_t fd, XReport *r) {
    int64_t got;
    do {
        got = neg(read(fd, r, sizeof *r));
    } while (got == -EINTR);
    return got;
}

/* What execve would run at path, by async-signal-safe calls: 0 for a
   Mach-O file, 1 for a script with its interpreter in interp, or -errno
   for what is neither. */
static int64_t image(const char *path, char interp[512]) {
    struct stat st;
    int64_t e = neg(stat(path, &st));
    if (e == 0 && (st.st_mode & S_IFMT) != S_IFREG) {
        e = -EACCES;
    }
    e = e < 0 ? e : neg(faccessat(AT_FDCWD, path, X_OK, 0));
    if (e < 0) {
        return e;
    }
    int32_t fd = open(path, O_RDONLY | O_CLOEXEC);
    if (fd < 0) {
        return 0; /* it may be run and not read: execve tells */
    }
    char head[512];
    int64_t n = 0, got;
    do {
        got = neg(read(fd, head + n, sizeof head - (size_t)n));
        n += got > 0 ? got : 0;
    } while (got == -EINTR || (got > 0 && n < (int64_t)sizeof head));
    xclose(fd);
    if (got < 0) {
        return got;
    }
    if (n >= 2 && head[0] == '#' && head[1] == '!') {
        int64_t at = 2, to = 0;
        while (at < n && (head[at] == ' ' || head[at] == '\t')) {
            at++;
        }
        while (at < n && head[at] != ' ' && head[at] != '\t' && head[at] != '\n' && head[at] != '#' && head[at] != 0) {
            interp[to++] = head[at++];
        }
        interp[to] = 0;
        return to > 0 ? 1 : -ENOEXEC;
    }
    uint32_t magic = 0;
    if (n >= 4) {
        __builtin_memcpy(&magic, head, 4);
    }
    /* A thin file of 64 or 32 bits, or a fat one (big-endian). */
    bool macho = magic == 0xfeedfacfu || magic == 0xfeedfaceu || magic == 0xbebafecau || magic == 0xbfbafecau;
    return macho ? 0 : -ENOEXEC;
}

/* The errno execve gives for prog, negated, or 0: sandbox-exec would tell
   of it only by its own exit status, and would hand a file of no known
   format to the shell. */
static int64_t refusal(const char *prog) {
    char interp[512], second[512];
    int64_t e = image(prog, interp);
    if (e == 1) {
        e = image(interp, second);
        e = e == 1 ? -ENOEXEC : e; /* a script is no script's interpreter */
    }
    return e;
}

/* The child's half between the fork and the execve: only
   async-signal-safe calls. A Spawn's program (session) starts a session
   of its own (setsid); any other a process group (setpgid). */
static _Noreturn void child_of(int32_t in, int32_t out, int32_t err, int32_t rep, const XCmd *c, bool session) {
    sigset_t none;
    sigemptyset(&none);
    int64_t e = neg(sigprocmask(SIG_SETMASK, &none, NULL));
    if (e == 0) {
        e = session ? neg(setsid()) : neg(setpgid(0, 0));
        e = e < 0 ? e : 0;
    }
    if (e == 0) {
        e = onto(in, 0);
        e = e < 0 ? e : onto(out, 1);
        e = e < 0 ? e : onto(err, 2);
    }
    if (e == 0 && c->dir[0] != 0) {
        e = neg(chdir(c->dir));
    }
    if (e == 0) {
        child_wrapper_hook(c);
        e = c->boxed == NULL ? 0 : refusal(c->prog);
    }
    if (e == 0) {
        e = neg(execve(c->boxed == NULL ? c->prog : seatbelt, c->boxed == NULL ? c->argv : c->boxed, c->envp));
    }
    report(rep, e);
}

/* The status of a wait: the exit code, or 128 plus the signal that ended
   it; *sig the signal (0 for an exit). */
static int64_t status_of(int32_t st, int64_t *sig) {
    if ((st & 0x7f) == 0) {
        *sig = 0;
        return (st >> 8) & 0xff;
    }
    *sig = st & 0x7f;
    return 128 + (st & 0x7f);
}

static int64_t xwait(int64_t pid, int32_t *st, int options) {
    int64_t r;
    int s = 0;
    do {
        r = neg(wait4((pid_t)pid, &s, options, NULL));
    } while (r == -EINTR);
    *st = s;
    return r;
}

/* Waits for the leader and gives its status. */
static int64_t reap(int64_t pid) {
    int32_t st = 0;
    (void)xwait(pid, &st, 0);
    int64_t sig = 0;
    return status_of(st, &sig);
}

/* Go's execAwaitGroupEnd: until no process of the group is left, or the
   bound passes, pausing 20 us, doubling to 2 ms. */
static void await_group_end(int64_t group) {
    int64_t deadline = now_ns() + reap_wait;
    int64_t pause = 20000;
    while (kill((pid_t)-group, 0) == 0 && now_ns() < deadline) {
        pause_ns(pause);
        pause = pause * 2 > 2000000 ? 2000000 : pause * 2;
    }
}

/* The command of the request p from byte at (ergo_exec.c's decode). */
static int64_t decode(const uint8_t *p, int64_t n, int64_t at, XCmd *c, int64_t *e) {
    const uint8_t *dir, *path, *countf;
    int64_t dn, pn, cn;
    *e = 0;
    c->block = NULL;
    c->boxed = NULL;
    c->nul = false;
    c->wrapper_limit = false;
    c->data_limit = 0;
    c->wrap_exit = 0;
    c->wrap_msg[0] = 0;
    c->wrap_msg_len = 0;
    if (!field(p, n, &at, &c->name, &c->nn) || !field(p, n, &at, &dir, &dn) || !field(p, n, &at, &c->input, &c->inn) ||
        !field(p, n, &at, &path, &pn) || !field(p, n, &at, &countf, &cn)) {
        *e = EINVAL;
        return 4;
    }
    const uint8_t *name = c->name;
    int64_t nn = c->nn;
    int64_t argc = 0;
    for (int64_t i = 0; i < cn; i++) {
        argc = argc * 10 + (countf[i] - '0');
    }
    int64_t rest = at;
    /* The directory, as Go's os.Stat(dir) in ExecCommand. */
    c->dir[0] = 0;
    if (dn > 0) {
        mode_t mode = 0;
        int64_t se = stat_mode(dir, dn, &mode);
        if (se != 0) {
            *e = se;
            return 3;
        }
        if ((mode & S_IFMT) != S_IFDIR) {
            return 3;
        }
        __builtin_memcpy(c->dir, dir, (size_t)dn); /* stat took it: no NUL, below PATH_MAX */
        c->dir[dn] = 0;
    }
    bool slash = false;
    for (int64_t i = 0; i < nn; i++) {
        slash = slash || name[i] == '/';
    }
    if (slash) {
        if (has_nul(name, nn)) {
            *e = EINVAL;
            return 4;
        }
        if (nn >= XE_PATH_MAX) {
            *e = ENAMETOOLONG;
            return 4;
        }
        __builtin_memcpy(c->prog, name, (size_t)nn);
        c->prog[nn] = 0;
    } else {
        int64_t k = look_path(name, nn, path, pn, c->prog);
        if (k != 0) {
            return k;
        }
    }
    /* argv and envp, in one block: the pointers, then the texts. */
    int64_t envc = 0;
    for (int64_t a = at; a < n;) {
        const uint8_t *f;
        int64_t fn;
        if (!field(p, n, &a, &f, &fn)) {
            *e = EINVAL;
            return 4;
        }
        envc++;
    }
    envc -= argc;
    if (envc < 0) {
        *e = EINVAL;
        return 4;
    }
    int64_t ptrs = (SEATBELT_WORDS + argc + 2 + envc + 1) * (int64_t)sizeof(char *);
    uint8_t *block = ergo_host_block(ptrs + n + nn + 1 + argc + envc + 2);
    char **argv = (char **)(void *)block + SEATBELT_WORDS;
    char **envp = argv + argc + 2;
    uint8_t *texts = block + ptrs;
    bool nul = has_nul(name, nn);
    argv[0] = cstr(&texts, name, nn);
    for (int64_t i = 0; i < argc + envc; i++) {
        const uint8_t *f;
        int64_t fn;
        (void)field(p, n, &rest, &f, &fn);
        nul = nul || has_nul(f, fn);
        if (i < argc) {
            argv[i + 1] = cstr(&texts, f, fn);
        } else {
            envp[i - argc] = cstr(&texts, f, fn);
        }
    }
    /* The process wrapper's markers (runtime/v1/process/process_linux.go
       and process_other.go): WRAP=1 turns this program into a wrapper that
       strips all three markers, bounds memory, makes target argv[0] and
       execs it; BYTES alone bounds the program and is removed. */
    const char *wrap_val = NULL, *target_val = NULL, *bytes_val = NULL;
    int64_t wrap_vn = 0, target_vn = 0, bytes_vn = 0;
    bool wrap_found = false, target_found = false, bytes_found = false;
    for (int64_t i = 0; i < envc; i++) {
        const char *v;
        int64_t vn;
        if (!wrap_found && env_get(envp[i], "__ERGO_PROCESS_WRAP", &v, &vn)) {
            wrap_found = true;
            wrap_val = v;
            wrap_vn = vn;
        }
        if (!target_found && env_get(envp[i], "__ERGO_PROCESS_TARGET", &v, &vn)) {
            target_found = true;
            target_val = v;
            target_vn = vn;
        }
        if (!bytes_found && env_get(envp[i], "__ERGO_PROCESS_BYTES", &v, &vn)) {
            bytes_found = true;
            bytes_val = v;
            bytes_vn = vn;
        }
    }
    bool is_wrap = wrap_found && wrap_vn == 1 && wrap_val[0] == '1';
    int64_t keep = 0;
    if (is_wrap) {
        c->wrapper_limit = true;
        if (!target_found || target_vn == 0) {
            wrap_set_fail(c, 127, "ergo process wrapper: missing target binary\n");
        } else {
            int64_t lim = 0;
            bool bad = false;
            if (bytes_found && bytes_vn > 0 && !parse_positive(bytes_val, bytes_vn, &lim)) {
                bad = true;
            }
            if (bad) {
                wrap_set_invalid_limit(c, bytes_val, bytes_vn);
            } else {
                c->data_limit = lim;
                bool slash = false;
                for (int64_t i = 0; i < target_vn; i++) {
                    slash = slash || target_val[i] == '/';
                }
                if (slash) {
                    if (target_vn >= XE_PATH_MAX) {
                        wrap_set_fail(c, 127, "ergo process wrapper: exec target path too long\n");
                    } else {
                        __builtin_memcpy(c->prog, target_val, (size_t)target_vn);
                        c->prog[target_vn] = 0;
                    }
                } else {
                    const uint8_t *pv = (const uint8_t *)"";
                    int64_t pvn = 0;
                    for (int64_t i = 0; i < envc; i++) {
                        const char *v;
                        int64_t vn;
                        if (env_get(envp[i], "PATH", &v, &vn)) {
                            pv = (const uint8_t *)v;
                            pvn = vn;
                            break;
                        }
                    }
                    if (look_path((const uint8_t *)target_val, target_vn, pv, pvn, c->prog) != 0) {
                        wrap_set_fail(c, 127, "ergo process wrapper: target not found on PATH\n");
                    }
                }
                if (c->wrap_exit == 0) {
                    argv[0] = (char *)target_val;
                }
            }
        }
        for (int64_t i = 0; i < envc; i++) {
            if (env_key_in(envp[i], "__ERGO_PROCESS_WRAP") || env_key_in(envp[i], "__ERGO_PROCESS_TARGET") ||
                env_key_in(envp[i], "__ERGO_PROCESS_BYTES")) {
                continue;
            }
            envp[keep++] = envp[i];
        }
    } else if (bytes_found && bytes_vn > 0) {
        int64_t lim = 0;
        if (parse_positive(bytes_val, bytes_vn, &lim)) {
            c->data_limit = lim;
        }
        for (int64_t i = 0; i < envc; i++) {
            if (env_key_in(envp[i], "__ERGO_PROCESS_BYTES")) {
                continue;
            }
            envp[keep++] = envp[i];
        }
    } else {
        keep = envc;
    }
    argv[argc + 1] = NULL;
    envp[keep] = NULL;
    c->block = block;
    c->argv = argv;
    c->envp = envp;
    c->nul = nul;
    return 0;
}

static ErgoExecRun fail_sandbox(int64_t step, int64_t arg, int64_t e) {
    ErgoExecRun r = fail_run(5, e);
    r.status = step * 256 + arg;
    return r;
}

static int64_t open_text(const uint8_t *p, int64_t n, int flags, int mode) {
    char path[XE_PATH_MAX];
    if (has_nul(p, n)) {
        return -EINVAL;
    }
    if (n >= XE_PATH_MAX) {
        return -ENAMETOOLONG;
    }
    if (n > 0) {
        __builtin_memcpy(path, p, (size_t)n);
    }
    path[n] = 0;
    int64_t fd;
    do {
        fd = neg(open(path, flags | O_CLOEXEC, mode));
    } while (fd == -EINTR);
    return fd;
}

/* Runs the decoded command c to its end; drops c's block. */
static ErgoExecRun run_cmd(XCmd *c) {
    int32_t outp[2] = {-1, -1}, errp[2] = {-1, -1}, inp[2] = {-1, -1}, rep[2] = {-1, -1};
    int64_t e = xpipe(outp);
    e = e < 0 ? e : xpipe(errp);
    e = e < 0 ? e : xpipe(rep);
    if (e == 0) {
        if (c->inn > 0) {
            e = xpipe(inp);
        } else {
            int64_t fd = open_text((const uint8_t *)"/dev/null", 9, O_RDONLY, 0);
            e = fd < 0 ? fd : 0;
            inp[0] = (int32_t)fd;
        }
    }
    int64_t pid = e < 0 ? e : xfork();
    if (pid == 0) {
        xclose(rep[0]);
        child_of(inp[0], outp[1], errp[1], rep[1], c, false);
    }
    ergo_rc_drop(c->block, NULL);
    xclose(outp[1]);
    xclose(errp[1]);
    xclose(rep[1]);
    xclose(inp[0]);
    if (pid < 0) {
        xclose(outp[0]);
        xclose(errp[0]);
        xclose(rep[0]);
        xclose(inp[1]);
        return fail_run(4, -pid);
    }
    /* The start: the report pipe closes at the execve (close-on-exec), or
       carries the child's errno. */
    XReport rp = {0, 0, 0};
    int64_t got = read_report(rep[0], &rp);
    xclose(rep[0]);
    if (got == (int64_t)sizeof rp) {
        (void)reap(pid);
        xclose(outp[0]);
        xclose(errp[0]);
        xclose(inp[1]);
        return fail_run(4, rp.code);
    }
    int64_t group = pid; /* setpgid(0, 0) made it the leader */
    int64_t pidfd = proc_watch(pid);
    sigset_t old_mask;
    pipe_block(&old_mask);
    if (inp[1] >= 0) {
        int fl = fcntl(inp[1], F_GETFL);
        (void)fcntl(inp[1], F_SETFL, (fl < 0 ? 0 : fl) | O_NONBLOCK);
    }
    XBuf ob = {NULL, 0, 0}, eb = {NULL, 0, 0};
    bool out_open = true, err_open = true, exited = pidfd < 0;
    int64_t written = 0, deadline = 0;
    if (pidfd == -ESRCH) {
        /* The leader ended before the watch: its end is now. */
        deadline = now_ns() + wait_delay;
        xclose(inp[1]);
        inp[1] = -1;
    } else if (exited) {
        /* No watch: the leader's end is the streams'. */
        deadline = INT64_MAX;
    }
    while (out_open || err_open || !exited) {
        struct pollfd fds[4];
        int64_t nf = 0;
        int64_t io = -1, ie = -1, ii = -1, ip = -1;
        if (out_open) { io = nf; fds[nf].fd = outp[0]; fds[nf].events = POLLIN; fds[nf++].revents = 0; }
        if (err_open) { ie = nf; fds[nf].fd = errp[0]; fds[nf].events = POLLIN; fds[nf++].revents = 0; }
        if (inp[1] >= 0) { ii = nf; fds[nf].fd = inp[1]; fds[nf].events = POLLOUT; fds[nf++].revents = 0; }
        if (!exited) { ip = nf; fds[nf].fd = (int32_t)pidfd; fds[nf].events = POLLIN; fds[nf++].revents = 0; }
        int64_t left = -1;
        if (exited && deadline != INT64_MAX) {
            left = deadline - now_ns();
            if (left <= 0) {
                break;
            }
        }
        int64_t r = xpoll(fds, nf, left);
        if (r == -EINTR) {
            continue;
        }
        if (r == 0) {
            if (exited && deadline != INT64_MAX && deadline - now_ns() > 0) {
                continue; /* poll's millisecond ended before the nanosecond bound */
            }
            break; /* the deadline after the leader's exit */
        }
        if (io >= 0 && fds[io].revents != 0) {
            buf_read(&ob, outp[0], &out_open);
        }
        if (ie >= 0 && fds[ie].revents != 0) {
            buf_read(&eb, errp[0], &err_open);
        }
        if (ii >= 0 && fds[ii].revents != 0) {
            int64_t w = neg(write(inp[1], c->input + written, (size_t)(c->inn - written)));
            if (w > 0) {
                written += w;
            }
            if (written == c->inn || (w < 0 && w != -EAGAIN && w != -EINTR)) {
                xclose(inp[1]); /* all written, or the program stopped reading */
                inp[1] = -1;
            }
        }
        if (ip >= 0 && fds[ip].revents != 0) {
            exited = true;
            deadline = now_ns() + wait_delay;
            xclose(inp[1]);
            inp[1] = -1;
        }
    }
    (void)kill((pid_t)-group, SIGKILL);
    xclose(outp[0]);
    xclose(errp[0]);
    xclose(inp[1]);
    xclose((int32_t)pidfd);
    pipe_unblock(&old_mask);
    ErgoExecRun res;
    res.status = reap(pid);
    await_group_end(group);
    res.out = buf_text(&ob);
    res.err = buf_text(&eb);
    res.kind = 0;
    res.errnum = 0;
    return res;
}

ErgoExecRun ergo_exec_run(const uint8_t *p, int64_t n) {
    XCmd c;
    int64_t e = 0;
    int64_t k = decode(p, n, 0, &c, &e);
    if (k != 0) {
        return fail_run(k, e);
    }
    if (c.nul) {
        ergo_rc_drop(c.block, NULL);
        return fail_run(4, EINVAL);
    }
    return run_cmd(&c);
}

/* c's command line in the seatbelt of the folder in r, written before the
   fork. The program is named by its file, which sandbox-exec execs. */
static void box(XCmd *c, XRoot *r) {
    char **w = c->argv - SEATBELT_WORDS;
    w[0] = (char *)(uintptr_t)seatbelt;
    w[1] = (char *)(uintptr_t)"-D";
    w[2] = r->text;
    w[3] = (char *)(uintptr_t)"-p";
    w[4] = (char *)(uintptr_t)seatbelt_profile;
    w[5] = (char *)(uintptr_t)"--";
    c->argv[0] = c->prog;
    c->boxed = w;
}

/* Runs /usr/bin/true in a seatbelt before the first command that needs
   one, so a host that applies none is the sandbox's failure and not the
   program's exit status: 0, or the errno (EPERM for a process in a
   seatbelt itself: macOS applies no second one). */
static int64_t seatbelt_holds(void) {
    static ErgoLock mu = ERGO_LOCK_INIT;
    static bool holds;
    static const char req[] = "13:/usr/bin/true0:0:0:1:0";
    ergo_lock(&mu);
    int64_t e = 0;
    if (!holds) {
        XCmd c;
        XRoot r = {"ROOT=/"};
        if (decode((const uint8_t *)req, (int64_t)sizeof req - 1, 0, &c, &e) == 0) {
            box(&c, &r);
            ErgoExecRun got = run_cmd(&c);
            e = got.kind != 0 ? got.errnum : got.status != 0 ? EPERM : 0;
            ergo_rc_drop((void *)(uintptr_t)got.out.ptr, NULL);
            ergo_rc_drop((void *)(uintptr_t)got.err.ptr, NULL);
        }
        holds = e == 0;
    }
    ergo_unlock(&mu);
    return e;
}

/* Puts c in the seatbelt of the folder root (rn bytes, no NUL, below
   PATH_MAX), entered when the request names no directory: 0, or the errno
   of the failed step *step. r is the caller's until c started. */
static int64_t confine(XCmd *c, const uint8_t *root, int64_t rn, XRoot *r, int64_t *step) {
    char path[XE_PATH_MAX];
    __builtin_memcpy(path, root, (size_t)rn);
    path[rn] = 0;
    __builtin_memcpy(r->text, "ROOT=", 5);
    *step = SB_BIND;
    int64_t fd = neg(open(path, O_RDONLY | O_DIRECTORY | O_CLOEXEC));
    int64_t e = fd < 0 ? fd : neg(fcntl((int32_t)fd, F_GETPATH, r->text + 5));
    xclose((int32_t)fd);
    if (e < 0) {
        return -e;
    }
    *step = SB_START;
    e = seatbelt_holds();
    if (e != 0) {
        return e;
    }
    if (c->dir[0] == 0) {
        __builtin_memcpy(c->dir, path, (size_t)rn + 1);
    }
    box(c, r);
    return 0;
}

/* std exec's Run for a test's Host: ergo_exec_run's answer, the program
   run in the seatbelt of the folder root, or kind 5 for a failed step of
   the sandbox (ergo_exec.c's ergo_exec_run_in). */
ErgoExecRun ergo_exec_run_in(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n) {
    XCmd c;
    int64_t e = 0;
    int64_t k = decode(p, n, 0, &c, &e);
    if (k != 0) {
        return fail_run(k, e);
    }
    if (c.nul) {
        ergo_rc_drop(c.block, NULL);
        return fail_run(4, EINVAL);
    }
    if (rn <= 0 || rn >= XE_PATH_MAX || has_nul(root, rn)) {
        ergo_rc_drop(c.block, NULL);
        return fail_sandbox(SB_BIND, 0, rn <= 0 ? ENOENT : EINVAL);
    }
    XRoot r;
    int64_t step = 0;
    e = confine(&c, root, rn, &r, &step);
    if (e != 0) {
        ergo_rc_drop(c.block, NULL);
        return fail_sandbox(step, 0, e);
    }
    return run_cmd(&c);
}

/* ---- Detached programs ---- */

/* proc_pidinfo's state and start of pid (ergo_exec.c's /proc/<pid>/stat
   read): false when the process has no entry (a zombie has none). */
static bool proc_stat(int64_t pid, bool *zombie, int64_t *start) {
    struct proc_bsdinfo bi;
    if (pid <= 0 || proc_pidinfo((int)pid, PROC_PIDTBSDINFO, 0, &bi, (int)sizeof bi) != (int)sizeof bi) {
        return false;
    }
    *zombie = bi.pbi_status == 5; /* <sys/proc.h>'s SZOMB */
    *start = (int64_t)bi.pbi_start_tvsec * 1000000 + (int64_t)bi.pbi_start_tvusec;
    return true;
}

/* Go's execStartTime: the start time, 0 when the host gives none. */
static int64_t start_time(int64_t pid) {
    bool z = false;
    int64_t start = 0;
    return proc_stat(pid, &z, &start) ? start : 0;
}

/* Go's execRunning: the process exists, has not ended and started at
   start. */
static bool running(int64_t pid, int64_t start) {
    bool z = false;
    int64_t s = 0;
    return proc_stat(pid, &z, &s) && !z && s == start;
}

/* The programs this process spawned, and their ends once a wait took
   them: ergo_exec.c's table (Go's detachedRegistry). */
typedef struct {
    int64_t pid, start, status, signal, seq;
    bool used, exited, helper;
} XChild;

enum { X_CHILDREN = 4096 };
static XChild children[X_CHILDREN];
static int64_t child_seq;
static ErgoLock children_mu = ERGO_LOCK_INIT;

static XChild *slot_locked(void) {
    XChild *old = NULL;
    for (int64_t i = 0; i < X_CHILDREN; i++) {
        if (!children[i].used) {
            return &children[i];
        }
        if (children[i].exited && (old == NULL || children[i].seq < old->seq)) {
            old = &children[i];
        }
    }
    return old;
}

static void remember(int64_t pid, int64_t start, bool helper) {
    ergo_lock(&children_mu);
    XChild *c = slot_locked();
    if (c != NULL) {
        XChild v = {pid, start, 0, 0, 0, true, false, helper};
        *c = v;
    }
    ergo_unlock(&children_mu);
}

/* Takes the end of each remembered child that ended, without waiting. */
static void sweep(void) {
    ergo_lock(&children_mu);
    for (int64_t i = 0; i < X_CHILDREN; i++) {
        XChild *c = &children[i];
        if (!c->used || c->exited) {
            continue;
        }
        int32_t st = 0;
        int64_t r = xwait(c->pid, &st, WNOHANG);
        if (r == c->pid) {
            c->status = status_of(st, &c->signal);
            c->exited = true;
            c->seq = ++child_seq;
            if (c->helper) {
                c->used = false;
            }
        } else if (r < 0) {
            c->used = false; /* no longer this process's child */
        }
    }
    ergo_unlock(&children_mu);
}

static bool lookup(int64_t pid, int64_t start, XChild *out) {
    bool ok = false;
    ergo_lock(&children_mu);
    for (int64_t i = 0; i < X_CHILDREN && !ok; i++) {
        XChild *c = &children[i];
        if (c->used && !c->helper && c->pid == pid && c->start == start) {
            *out = *c;
            ok = true;
        }
    }
    ergo_unlock(&children_mu);
    return ok;
}

static void record(int64_t pid, int64_t start, int64_t status, int64_t sig) {
    ergo_lock(&children_mu);
    XChild *c = NULL;
    for (int64_t i = 0; i < X_CHILDREN && c == NULL; i++) {
        if (children[i].used && !children[i].helper && children[i].pid == pid && children[i].start == start) {
            c = &children[i];
        }
    }
    if (c == NULL) {
        c = slot_locked();
    }
    if (c != NULL) {
        XChild v = {pid, start, status, sig, ++child_seq, true, true, false};
        *c = v;
    }
    ergo_unlock(&children_mu);
}

/* The input's writer, in a child of this process: writes the n bytes at
   p to fd, and ends when they are written, when the reader stopped, or
   when the parent ends (Linux's PR_SET_PDEATHSIG; here a kqueue watches
   the parent, and the writes do not block past its end). */
static _Noreturn void writer(int32_t fd, const uint8_t *p, int64_t n, pid_t parent) {
    int kq = kqueue();
    struct kevent ev;
    EV_SET(&ev, (uintptr_t)parent, EVFILT_PROC, EV_ADD, NOTE_EXIT, 0, NULL);
    if (kq < 0 || kevent(kq, &ev, 1, NULL, 0, NULL) < 0 || getppid() != parent) {
        _exit(0); /* the parent is gone already */
    }
    int fl = fcntl(fd, F_GETFL);
    (void)fcntl(fd, F_SETFL, (fl < 0 ? 0 : fl) | O_NONBLOCK);
    for (int64_t done = 0; done < n;) {
        struct pollfd fds[2] = {{fd, POLLOUT, 0}, {kq, POLLIN, 0}};
        int r = poll(fds, 2, -1);
        if (r < 0 && errno == EINTR) {
            continue;
        }
        if (r < 0 || fds[1].revents != 0) {
            break;
        }
        ssize_t w = write(fd, p + done, (size_t)(n - done));
        if (w < 0 && (errno == EINTR || errno == EAGAIN)) {
            continue;
        }
        if (w <= 0) {
            break;
        }
        done += w;
    }
    _exit(0);
}

/* The writer of in's n bytes at p onto fd (forked): its pid, or -errno. */
static int64_t start_writer(int32_t fd, const uint8_t *p, int64_t n) {
    pid_t parent = getpid();
    int64_t w = xfork();
    if (w == 0) {
        writer(fd, p, n, parent);
    }
    return w;
}

static ErgoExecSpawn spawn_fail(int64_t kind, int64_t e, int64_t which) {
    ErgoExecSpawn r = {0, 0, kind, e, which};
    return r;
}

/* std exec's Spawn on the host (ergo_exec.c's ergo_exec_spawn). */
ErgoExecSpawn ergo_exec_spawn(const uint8_t *p, int64_t n) {
    const uint8_t *sf[6];
    int64_t sn[6], at = 0;
    for (int64_t i = 0; i < 6; i++) {
        if (!field(p, n, &at, &sf[i], &sn[i])) {
            return spawn_fail(4, EINVAL, 0);
        }
    }
    sweep();
    XCmd c;
    int64_t e = 0;
    int64_t k = decode(p, n, at, &c, &e);
    if (k != 0) {
        return spawn_fail(k, e, 0);
    }
    int32_t fds[2] = {-1, -1};
    bool opened[2] = {false, false};
    ErgoExecSpawn fail = {0, 0, 0, 0, 0};
    for (int64_t i = 0; i < 2 && fail.kind == 0; i++) {
        int64_t kind = sn[3 * i] == 1 ? sf[3 * i][0] - '0' : -1;
        switch (kind) {
        case 0:
            fds[i] = (int32_t)(i + 1);
            break;
        case 1:
        case 2: {
            int flags = O_WRONLY;
            if (kind == 2) {
                flags |= O_CREAT | (sn[3 * i + 2] == 1 && sf[3 * i + 2][0] == '1' ? O_APPEND : O_TRUNC);
            }
            int64_t fd = kind == 1 ? open_text((const uint8_t *)"/dev/null", 9, flags, 0) : open_text(sf[3 * i + 1], sn[3 * i + 1], flags, 0644);
            if (fd < 0) {
                fail = spawn_fail(5, -fd, i);
            } else {
                fds[i] = (int32_t)fd;
                opened[i] = true;
            }
            break;
        }
        case 3:
            fail = spawn_fail(6, 0, i);
            break;
        case 4:
            if (i == 0) {
                fail = spawn_fail(7, 0, 0);
            } else {
                fds[1] = fds[0];
            }
            break;
        default:
            fail = spawn_fail(4, EINVAL, i);
        }
    }
    int32_t inp[2] = {-1, -1}, rep[2] = {-1, -1};
    if (fail.kind == 0 && c.nul) {
        fail = spawn_fail(4, EINVAL, 0);
    }
    if (fail.kind == 0) {
        e = c.inn > 0 ? xpipe(inp) : 0;
        if (e == 0 && c.inn == 0) {
            int64_t fd = open_text((const uint8_t *)"/dev/null", 9, O_RDONLY, 0);
            e = fd < 0 ? fd : 0;
            inp[0] = (int32_t)fd;
        }
        e = e < 0 ? e : xpipe(rep);
        if (e < 0) {
            fail = spawn_fail(4, -e, 0);
        }
    }
    ErgoExecSpawn res = fail;
    if (fail.kind == 0) {
        int64_t pid = xfork();
        if (pid == 0) {
            xclose(rep[0]);
            child_of(inp[0], fds[0], fds[1], rep[1], &c, true);
        }
        xclose(rep[1]);
        if (pid < 0) {
            res = spawn_fail(4, -pid, 0);
        } else {
            XReport rp = {0, 0, 0};
            int64_t got = read_report(rep[0], &rp);
            if (got == (int64_t)sizeof rp) {
                (void)reap(pid);
                res = spawn_fail(4, rp.code, 0);
            } else {
                res.pid = pid;
                res.start = start_time(pid);
                remember(pid, res.start, false);
                if (inp[1] >= 0) {
                    /* The input's writer: it ends with this process. */
                    int64_t w = start_writer(inp[1], c.input, c.inn);
                    if (w > 0) {
                        remember(w, 0, true);
                    }
                }
            }
        }
        xclose(rep[0]);
    }
    xclose(inp[0]);
    xclose(inp[1]);
    for (int64_t i = 0; i < 2; i++) {
        if (opened[i]) {
            xclose(fds[i]);
        }
    }
    if (c.block != NULL) {
        ergo_rc_drop(c.block, NULL);
    }
    return res;
}

/* std exec's Alive. */
int64_t ergo_exec_alive(int64_t pid, int64_t start) {
    if (pid <= 0) {
        return 0; /* no Spawn gives one; -1 and 0 would name groups */
    }
    sweep();
    return running(pid, start) ? 1 : 0;
}

static bool group_left(int64_t pid, int64_t start) {
    sweep();
    return kill((pid_t)-pid, 0) == 0 || running(pid, start);
}

/* std exec's Kill: SIGTERM to the group, the grace, SIGKILL, each end
   awaited (ergo_exec.c's ergo_exec_kill). */
void ergo_exec_kill(int64_t pid, int64_t start, int64_t grace) {
    sweep();
    if (pid <= 0 || !running(pid, start)) {
        return;
    }
    int64_t group = pid; /* Spawn's setsid made the program its group's leader */
    if (grace > 0) {
        (void)kill((pid_t)-group, SIGTERM);
        int64_t deadline = now_ns() + grace;
        for (int64_t pause = 50000; group_left(pid, start); pause = pause * 2 > 10000000 ? 10000000 : pause * 2) {
            int64_t left = deadline - now_ns();
            if (left <= 0) {
                break;
            }
            pause_ns(pause < left ? pause : left);
        }
    }
    (void)kill((pid_t)-group, SIGKILL);
    if (running(pid, start)) {
        (void)kill((pid_t)pid, SIGKILL);
    }
    int64_t deadline = now_ns() + reap_wait;
    int64_t pause = 20000;
    while (group_left(pid, start) && now_ns() < deadline) {
        pause_ns(pause);
        pause = pause * 2 > 2000000 ? 2000000 : pause * 2;
    }
}

static ErgoExecOutcome outcome(int64_t kind, int64_t status, int64_t sig, bool not_child, const char *reason) {
    ErgoExecOutcome o;
    o.kind = kind;
    o.status = status;
    o.signal = sig;
    o.not_child = not_child;
    int64_t n = 0;
    while (reason[n] != 0) {
        n++;
    }
    o.reason = ergo_host_text((const uint8_t *)reason, n);
    return o;
}

static const char gone_outside[] = "detached process exited outside this process (not a child / already reaped)";

/* Go's tryReapChildIfMatch. */
static bool try_reap(int64_t pid, int64_t start, bool wait, int64_t *status, int64_t *sig) {
    if (pid <= 0) {
        return false;
    }
    if (start != 0) {
        int64_t cur = start_time(pid);
        if (cur != 0 && cur != start) {
            return false;
        }
    }
    int32_t st = 0;
    if (wait) {
        ergo_stdout_flush();
    }
    int64_t r = xwait(pid, &st, wait ? 0 : WNOHANG);
    if (r <= 0) {
        return false;
    }
    *status = status_of(st, sig);
    record(pid, start, *status, *sig);
    return true;
}

ErgoExecOutcome ergo_exec_poll_detached(int64_t pid, int64_t start) {
    if (pid <= 0) {
        return outcome(2, 0, 0, true, "invalid pid");
    }
    sweep();
    XChild c;
    if (lookup(pid, start, &c)) {
        if (c.exited) {
            return outcome(1, c.status, c.signal, false, "");
        }
        return outcome(0, 0, 0, false, "");
    }
    int64_t st = 0, sg = 0;
    if (try_reap(pid, start, false, &st, &sg)) {
        return outcome(1, st, sg, false, "");
    }
    if (running(pid, start)) {
        return outcome(0, 0, 0, false, "");
    }
    return outcome(2, 0, 0, true, "process exited or start time mismatch");
}

ErgoExecOutcome ergo_exec_wait_detached(int64_t pid, int64_t start) {
    if (pid <= 0) {
        return outcome(2, 0, 0, true, "invalid pid");
    }
    sweep();
    XChild c;
    if (lookup(pid, start, &c)) {
        if (!c.exited) {
            int64_t st = 0, sg = 0;
            if (try_reap(pid, start, true, &st, &sg)) {
                return outcome(1, st, sg, false, "");
            }
            /* Swept meanwhile: the entry holds the end. */
            if (!lookup(pid, start, &c) || !c.exited) {
                return outcome(2, 0, 0, true, gone_outside);
            }
        }
        return outcome(1, c.status, c.signal, false, "");
    }
    int64_t st = 0, sg = 0;
    if (try_reap(pid, start, false, &st, &sg)) {
        return outcome(1, st, sg, false, "");
    }
    if (!running(pid, start)) {
        return outcome(2, 0, 0, true, "process exited or start time mismatch");
    }
    /* Not this process's child: a kqueue watch tells its end. */
    int64_t kq = proc_watch(pid);
    if (kq >= 0) {
        if (start != 0 && !running(pid, start)) {
            xclose((int32_t)kq);
            if (try_reap(pid, start, false, &st, &sg)) {
                return outcome(1, st, sg, false, "");
            }
            return outcome(2, 0, 0, true, gone_outside);
        }
        for (;;) {
            struct pollfd f = {(int)kq, POLLIN, 0};
            ergo_stdout_flush();
            if (xpoll(&f, 1, -1) != -EINTR) {
                break;
            }
        }
        xclose((int32_t)kq);
    } else if (kq == -ESRCH) {
        /* gone already */
    } else {
        for (int64_t pause = 50000; running(pid, start); pause = pause * 2 > 10000000 ? 10000000 : pause * 2) {
            pause_ns(pause);
        }
    }
    if (try_reap(pid, start, false, &st, &sg)) {
        return outcome(1, st, sg, false, "");
    }
    return outcome(2, 0, 0, true, gone_outside);
}

/* std exec's Replace (ergo_exec.c's ergo_exec_replace). */
ErgoExecReplace ergo_exec_replace(const uint8_t *p, int64_t n) {
    XCmd c;
    int64_t e = 0;
    ErgoExecReplace r = {0, 0};
    r.kind = decode(p, n, 0, &c, &e);
    r.errnum = e;
    if (r.kind != 0) {
        return r;
    }
    char back[XE_PATH_MAX];
    if (c.dir[0] != 0) {
        if (getcwd(back, sizeof back) == NULL) {
            ergo_rc_drop(c.block, NULL);
            r.kind = 5;
            r.errnum = errno;
            return r;
        }
        if (chdir(c.dir) < 0) {
            ergo_rc_drop(c.block, NULL);
            r.kind = 6;
            r.errnum = errno;
            return r;
        }
    }
    ergo_stdout_flush();
    if (!c.nul) {
        child_wrapper_hook(&c);
    }
    e = c.nul ? -EINVAL : neg(execve(c.prog, c.argv, c.envp));
    if (c.dir[0] != 0) {
        (void)chdir(back);
    }
    ergo_rc_drop(c.block, NULL);
    r.kind = 4;
    r.errnum = -e;
    return r;
}

/* ---- Started programs (ergo_exec.c's Running) ---- */

enum { XR_CHUNK = 32 << 10, XR_CHUNKS = 64 };

/* The scheduler's and the unwinder's entries a fiber's wait uses, weak: a
   program with no fibers (or this file alone in a C test) links none of
   them and waits on its thread. */
typedef struct ErgoFiber ErgoFiber;
typedef struct ErgoIoResult {
    int64_t res;
    uint32_t status;
    uint32_t _pad;
} ErgoIoResult;
enum { XR_IO_UNSUPPORTED = 2 };
__attribute__((weak)) ErgoFiber *ergo_fiber_self(void);
__attribute__((weak)) bool ergo_fiber_stopping(void);
__attribute__((weak)) ErgoIoResult ergo_sleep(uint64_t ns);
__attribute__((weak)) void ergo_unwind_stop(void);

typedef struct {
    ErgoStr text;
    bool stderr_;
} XChunk;

typedef struct ErgoExecRunning {
    ErgoDropFn drop;
    int64_t pid, start, grace, status, writer;
    int32_t fd[2]; /* stdout's, stderr's ToCaller read ends; -1 none or ended */
    int32_t in;    /* an interactive program's standard input; -1 none */
    int32_t pidfd; /* the kqueue watching the leader; -1 none */
    bool caller, exited, done, replay;
    ErgoStr name;
    XChunk *back; /* put back (a replay's chunks), from at to n */
    int64_t at, n, cap;
} ErgoExecRunning;

typedef ErgoExecRunning XRun;

static _Noreturn void run_oom(void) {
    static const char msg[] = "fatal error: out of memory\n";
    (void)write(2, msg, sizeof msg - 1);
    _exit(2);
}

static void str_drop(ErgoStr s) {
    if (s.ptr != NULL) {
        ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL);
    }
}

static void back_clear(XRun *r) {
    for (int64_t i = r->at; i < r->n; i++) {
        str_drop(r->back[i].text);
    }
    r->at = r->n = 0;
}

/* Puts c (owned) back before every chunk not given yet. */
static void back_push_front(XRun *r, XChunk c) {
    if (r->at == 0) {
        int64_t live = r->n;
        int64_t cap = r->cap < 8 ? 8 : r->cap * 2;
        while (cap < live + 1 + 4) {
            cap *= 2;
        }
        XChunk *q = (XChunk *)(void *)ergo_host_block(cap * (int64_t)sizeof(XChunk));
        int64_t head = cap - live; /* room in front */
        if (live > 0) {
            __builtin_memcpy(q + head, r->back, (size_t)live * sizeof(XChunk));
        }
        if (r->back != NULL) {
            ergo_rc_drop(r->back, NULL);
        }
        r->back = q;
        r->cap = cap;
        r->at = head;
        r->n = cap;
    }
    r->back[--r->at] = c;
}

static void back_push(XRun *r, XChunk c) {
    if (r->n == r->cap && r->at > 0) {
        __builtin_memmove(r->back, r->back + r->at, (size_t)(r->n - r->at) * sizeof(XChunk));
        r->n -= r->at;
        r->at = 0;
    }
    if (r->n == r->cap) {
        int64_t cap = r->cap < 8 ? 8 : r->cap * 2;
        XChunk *q = (XChunk *)(void *)ergo_host_block(cap * (int64_t)sizeof(XChunk));
        if (r->n - r->at > 0) {
            __builtin_memcpy(q, r->back + r->at, (size_t)(r->n - r->at) * sizeof(XChunk));
        }
        if (r->back != NULL) {
            ergo_rc_drop(r->back, NULL);
        }
        r->n -= r->at;
        r->at = 0;
        r->back = q;
        r->cap = cap;
    }
    r->back[r->n++] = c;
}

static XRun *run_new(void) {
    XRun *r = (XRun *)ergo_rc_alloc((uint64_t)sizeof(XRun), 0u, ERGO_RC_FLAG_SHARED);
    if (r == NULL) {
        run_oom();
    }
    __builtin_memset(r, 0, sizeof *r);
    r->drop = ergo_exec_running_drop_payload;
    r->fd[0] = r->fd[1] = r->in = r->pidfd = -1;
    r->writer = -1;
    r->name = ergo_host_text((const uint8_t *)"", 0);
    return r;
}

/* Whether the leader ended, waiting at most ns (-1: until it does) and
   reading the ToCaller streams meanwhile, dropping their bytes. */
static bool run_await_exit(XRun *r, int64_t ns) {
    if (r->exited) {
        return true;
    }
    int64_t deadline = ns < 0 ? INT64_MAX : now_ns() + ns;
    for (;;) {
        struct pollfd fds[3];
        int64_t nf = 0, ip = -1, io[2] = {-1, -1};
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                io[s] = nf;
                fds[nf].fd = r->fd[s];
                fds[nf].events = POLLIN;
                fds[nf++].revents = 0;
            }
        }
        if (r->pidfd >= 0) {
            ip = nf;
            fds[nf].fd = r->pidfd;
            fds[nf].events = POLLIN;
            fds[nf++].revents = 0;
        }
        if (ip < 0) {
            /* No watch (the leader had ended before it): the end is the reap. */
            r->exited = true;
            return true;
        }
        int64_t left = -1;
        if (deadline != INT64_MAX) {
            left = deadline - now_ns();
            if (left < 0) {
                left = 0;
            }
        }
        if (ns != 0) {
            ergo_stdout_flush();
        }
        int64_t got = xpoll(fds, nf, left);
        if (got == -EINTR) {
            continue;
        }
        if (fds[ip].revents != 0) {
            r->exited = true;
            return true;
        }
        for (int64_t s = 0; s < 2; s++) {
            if (io[s] >= 0 && fds[io[s]].revents != 0) {
                uint8_t buf[4096];
                int64_t k = neg(read(r->fd[s], buf, sizeof buf));
                if (k == 0 || (k < 0 && k != -EINTR && k != -EAGAIN)) {
                    xclose(r->fd[s]);
                    r->fd[s] = -1;
                }
            }
        }
        if (got == 0) {
            return false; /* the deadline */
        }
    }
}

/* Whether the leader ended, read now: it waits for nothing and reads no
   stream. */
static bool run_ended(XRun *r) {
    if (r->replay || r->done || r->exited || r->pidfd < 0) {
        return true;
    }
    struct pollfd f = {r->pidfd, POLLIN, 0};
    int64_t got;
    do {
        got = xpoll(&f, 1, 0);
    } while (got == -EINTR);
    r->exited = got > 0;
    return r->exited;
}

/* Reads what the ToCaller streams hold now into back, each read one chunk
   and each stream's end an empty one, as ergo_exec_running_next gives
   them, up to Go's execChunkBuffer (64) of them: a program that writes
   more waits for its reader. */
static void run_fill(XRun *r) {
    while (r->n - r->at < XR_CHUNKS) {
        struct pollfd fds[2];
        int64_t nf = 0, io[2] = {-1, -1};
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                io[s] = nf;
                fds[nf].fd = r->fd[s];
                fds[nf].events = POLLIN;
                fds[nf++].revents = 0;
            }
        }
        if (nf == 0) {
            return;
        }
        int64_t got = xpoll(fds, nf, 0);
        if (got == -EINTR) {
            continue;
        }
        if (got <= 0) {
            return;
        }
        for (int64_t s = 0; s < 2 && r->n - r->at < XR_CHUNKS; s++) {
            if (io[s] < 0 || fds[io[s]].revents == 0) {
                continue;
            }
            uint8_t *buf = ergo_host_block(XR_CHUNK);
            int64_t k;
            do {
                k = neg(read(r->fd[s], buf, XR_CHUNK));
            } while (k == -EINTR);
            XChunk c = {ergo_host_text(buf, k > 0 ? k : 0), s == 1};
            ergo_rc_drop(buf, NULL);
            back_push(r, c);
            if (k <= 0) {
                xclose(r->fd[s]); /* the end, or a failure Go's read ends at too */
                r->fd[s] = -1;
            }
        }
    }
}

/* Whether the program ended, without waiting: Go's look at r.proc.exited().
   What the streams hold is kept for the owner (run_fill), as Go's readers
   keep it. */
int64_t ergo_exec_running_exited(void *h) {
    XRun *r = (XRun *)h;
    if (run_ended(r)) {
        return 1;
    }
    run_fill(r);
    return run_ended(r) ? 1 : 0;
}

/* Waits for the leader's end on the running fiber, which parks between two
   looks, so the other fibers of its worker run and a stop ends the wait
   there (Go's Wait: r's program, group and unread bytes stay the owner's);
   false when it must be waited for on the thread: no fiber, or no
   reactor. The timer is a stopgap until
   NATIVERT-A-FIBER-WAITING-FOR-A-PROCESS-PARKS-ON-ITS-END-AND-ARMS-NO-TIMER
   parks the fiber on the kqueue watch itself. */
static bool run_park_exit(XRun *r) {
    if (ergo_sleep == NULL || ergo_fiber_self == NULL || ergo_fiber_self() == NULL) {
        return false;
    }
    uint64_t tick = 50000;
    while (ergo_exec_running_exited(r) == 0) {
        uint32_t slept = ergo_sleep(tick).status;
        /* Before the next look: a stopped wait gives no status, though the
           program may have ended meanwhile. */
        if (ergo_fiber_stopping != NULL && ergo_fiber_stopping()) {
            if (ergo_unwind_stop != NULL) {
                ergo_unwind_stop(); /* returns when no boundary is open */
            }
            return false;
        }
        if (slept == XR_IO_UNSUPPORTED) {
            return false;
        }
        tick = tick < 1600000 ? tick * 2 : 2000000;
    }
    return true;
}

/* Go's finish, once, after the leader exited. */
static void run_finish(XRun *r) {
    if (r->done) {
        return;
    }
    r->done = true;
    xclose(r->in);
    r->in = -1;
    back_clear(r);
    if (r->replay) {
        return;
    }
    int64_t deadline = now_ns() + wait_delay;
    while (r->fd[0] >= 0 || r->fd[1] >= 0) {
        struct pollfd fds[2];
        int64_t nf = 0, io[2] = {-1, -1};
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                io[s] = nf;
                fds[nf].fd = r->fd[s];
                fds[nf].events = POLLIN;
                fds[nf++].revents = 0;
            }
        }
        int64_t left = deadline - now_ns();
        if (left <= 0) {
            break;
        }
        int64_t got = xpoll(fds, nf, left);
        if (got == -EINTR || (got == 0 && deadline - now_ns() > 0)) {
            continue;
        }
        if (got == 0) {
            break;
        }
        for (int64_t s = 0; s < 2; s++) {
            if (io[s] >= 0 && fds[io[s]].revents != 0) {
                uint8_t buf[4096];
                int64_t k = neg(read(r->fd[s], buf, sizeof buf));
                if (k == 0 || (k < 0 && k != -EINTR && k != -EAGAIN)) {
                    xclose(r->fd[s]);
                    r->fd[s] = -1;
                }
            }
        }
    }
    (void)kill((pid_t)-r->pid, SIGKILL); /* what is left of the group */
    for (int64_t s = 0; s < 2; s++) {
        xclose(r->fd[s]);
        r->fd[s] = -1;
    }
    r->status = reap(r->pid);
    await_group_end(r->pid);
    xclose(r->pidfd);
    r->pidfd = -1;
    if (r->writer > 0) {
        (void)kill((pid_t)r->writer, SIGKILL);
        (void)reap(r->writer);
        r->writer = -1;
    }
}

/* Go's end: SIGTERM and the grace when the grace is above 0, then
   SIGKILL, and the end awaited. */
static void run_end(XRun *r) {
    if (run_ended(r)) {
        return;
    }
    if (r->grace > 0) {
        (void)kill((pid_t)-r->pid, SIGTERM);
        if (run_await_exit(r, r->grace)) {
            return;
        }
    }
    (void)kill((pid_t)-r->pid, SIGKILL);
    (void)run_await_exit(r, -1);
}

void ergo_exec_running_drop_payload(void *h) {
    XRun *r = (XRun *)h;
    run_end(r);
    run_finish(r);
    if (r->back != NULL) {
        ergo_rc_drop(r->back, NULL);
    }
    str_drop(r->name);
}

/* std exec's Start (ergo_exec.c's ergo_exec_start); a root (rn above 0)
   asks for its seatbelt, whose failed step is kind 8. */
ErgoExecStart ergo_exec_start(const uint8_t *root, int64_t rn, bool interactive, int64_t grace, ErgoStr req) {
    const uint8_t *p = req.ptr;
    int64_t n = req.len;
    ErgoExecStart res;
    __builtin_memset(&res, 0, sizeof res);
    res.text = ergo_host_text((const uint8_t *)"", 0);
    XRun *r = run_new();
    r->done = true; /* a closed cell until the program starts */
    r->exited = true;
    r->replay = true;
    res.h = r;
    const uint8_t *sf[6];
    int64_t sn[6], at = 0;
    for (int64_t i = 0; i < 6; i++) {
        if (!field(p, n, &at, &sf[i], &sn[i])) {
            res.kind = 4;
            res.errnum = EINVAL;
            return res;
        }
    }
    XCmd c;
    int64_t e = 0;
    int64_t k = decode(p, n, at, &c, &e);
    if (k != 0) {
        res.kind = k;
        res.errnum = e;
        return res;
    }
    if (rn > 0 && (rn >= XE_PATH_MAX || has_nul(root, rn))) {
        ergo_rc_drop(c.block, NULL);
        res.kind = 8;
        res.which = SB_BIND * 256;
        res.errnum = EINVAL;
        return res;
    }
    int32_t fds[2] = {1, 2}, rd[2] = {-1, -1};
    bool opened[2] = {false, false};
    bool failed = false;
    for (int64_t i = 0; i < 2 && !failed; i++) {
        int64_t kind = sn[3 * i] == 1 ? sf[3 * i][0] - '0' : -1;
        switch (kind) {
        case 0:
            fds[i] = (int32_t)(i + 1);
            break;
        case 1:
        case 2: {
            int flags = O_WRONLY;
            if (kind == 2) {
                flags |= O_CREAT | (sn[3 * i + 2] == 1 && sf[3 * i + 2][0] == '1' ? O_APPEND : O_TRUNC);
            }
            int64_t fd = kind == 1 ? open_text((const uint8_t *)"/dev/null", 9, flags, 0) : open_text(sf[3 * i + 1], sn[3 * i + 1], flags, 0644);
            if (fd < 0) {
                res.kind = 5;
                res.errnum = -fd;
                res.which = i;
                failed = true;
            } else {
                fds[i] = (int32_t)fd;
                opened[i] = true;
            }
            break;
        }
        case 3: {
            int32_t pp[2] = {-1, -1};
            int64_t pe = xpipe(pp);
            if (pe < 0) {
                res.kind = 4;
                res.errnum = -pe;
                failed = true;
            } else {
                rd[i] = pp[0];
                fds[i] = pp[1];
                opened[i] = true;
            }
            break;
        }
        case 4:
            if (i == 0) {
                res.kind = 7;
                failed = true;
            } else {
                fds[1] = fds[0];
            }
            break;
        default:
            res.kind = 4;
            res.errnum = EINVAL;
            failed = true;
        }
    }
    int32_t inp[2] = {-1, -1}, rep[2] = {-1, -1};
    if (!failed && c.nul) {
        res.kind = 4;
        res.errnum = EINVAL;
        failed = true;
    }
    XRoot folder;
    if (!failed && rn > 0) {
        int64_t step = 0;
        e = confine(&c, root, rn, &folder, &step);
        if (e != 0) {
            res.kind = 8;
            res.which = step * 256;
            res.errnum = e;
            failed = true;
        }
    }
    if (!failed) {
        if (interactive || c.inn > 0) {
            e = xpipe(inp);
        } else {
            int64_t fd = open_text((const uint8_t *)"/dev/null", 9, O_RDONLY, 0);
            e = fd < 0 ? fd : 0;
            inp[0] = (int32_t)fd;
        }
        e = e < 0 ? e : xpipe(rep);
        if (e < 0) {
            res.kind = 4;
            res.errnum = -e;
            failed = true;
        }
    }
    if (!failed) {
        ergo_stdout_flush(); /* the program starts after what was printed */
        int64_t pid = xfork();
        if (pid == 0) {
            xclose(rep[0]);
            child_of(inp[0], fds[0], fds[1], rep[1], &c, false);
        }
        xclose(rep[1]);
        rep[1] = -1;
        if (pid < 0) {
            res.kind = 4;
            res.errnum = -pid;
        } else {
            XReport rp = {0, 0, 0};
            int64_t got = read_report(rep[0], &rp);
            if (got == (int64_t)sizeof rp) {
                (void)reap(pid);
                res.kind = 4;
                res.errnum = rp.code;
            } else {
                r->pid = pid;
                r->start = start_time(pid);
                int64_t kq = proc_watch(pid);
                r->pidfd = kq < 0 ? -1 : (int32_t)kq; /* -1: it ended already, the reap tells */
                r->grace = grace;
                r->fd[0] = rd[0];
                r->fd[1] = rd[1];
                rd[0] = rd[1] = -1;
                r->caller = r->fd[0] >= 0 || r->fd[1] >= 0;
                r->exited = r->done = r->replay = false;
                str_drop(r->name);
                r->name = ergo_host_text(c.name, c.nn);
                if (interactive) {
                    r->in = inp[1];
                    inp[1] = -1;
                } else if (inp[1] >= 0) {
                    /* The input's writer: it ends with this process. */
                    r->writer = start_writer(inp[1], c.input, c.inn);
                }
            }
        }
    }
    xclose(rep[0]);
    xclose(rep[1]);
    xclose(inp[0]);
    xclose(inp[1]);
    for (int64_t i = 0; i < 2; i++) {
        xclose(rd[i]);
        if (opened[i]) {
            xclose(fds[i]); /* the program holds its own copy */
        }
    }
    if (c.block != NULL) {
        ergo_rc_drop(c.block, NULL);
    }
    return res;
}

/* Script's replay (ExecReplay). */
void *ergo_exec_replay(const ErgoStr *texts, int64_t tn, int64_t tc, const int64_t *errs, int64_t en, int64_t ec, int64_t status, bool caller) {
    (void)tc;
    (void)ec;
    XRun *r = run_new();
    r->replay = true;
    r->exited = true;
    r->status = status;
    r->caller = caller;
    for (int64_t i = 0; i < tn; i++) { /* next gives none unless caller */
        XChunk c = {ergo_host_text(texts[i].ptr, texts[i].len), i < en && errs[i] != 0};
        back_push(r, c);
    }
    return r;
}

/* The next chunk of the ToCaller streams. */
ErgoExecNext ergo_exec_running_next(void *h) {
    XRun *r = (XRun *)h;
    ErgoExecNext res;
    res.text = ergo_host_text((const uint8_t *)"", 0);
    res.stderr_ = false;
    res.ok = false;
    if (r->done || !r->caller) {
        return res;
    }
    if (r->at < r->n) {
        XChunk c = r->back[r->at++];
        str_drop(res.text);
        res.text = c.text;
        res.stderr_ = c.stderr_;
        res.ok = true;
        return res;
    }
    while (r->fd[0] >= 0 || r->fd[1] >= 0) {
        struct pollfd fds[2];
        int64_t nf = 0, io[2] = {-1, -1};
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                io[s] = nf;
                fds[nf].fd = r->fd[s];
                fds[nf].events = POLLIN;
                fds[nf++].revents = 0;
            }
        }
        ergo_stdout_flush();
        int64_t got = xpoll(fds, nf, -1);
        if (got == -EINTR || got == 0) {
            continue;
        }
        for (int64_t s = 0; s < 2; s++) {
            if (io[s] < 0 || fds[io[s]].revents == 0) {
                continue;
            }
            uint8_t *buf = ergo_host_block(XR_CHUNK);
            int64_t k;
            do {
                k = neg(read(r->fd[s], buf, XR_CHUNK));
            } while (k == -EINTR);
            res.stderr_ = s == 1;
            res.ok = true;
            if (k > 0) {
                str_drop(res.text);
                res.text = ergo_host_text(buf, k);
            } else {
                xclose(r->fd[s]); /* the end, or a failure Go's read ends at too */
                r->fd[s] = -1;
            }
            ergo_rc_drop(buf, NULL);
            return res;
        }
    }
    return res;
}

void *ergo_exec_running_reader(void *h) { return ergo_rc_dup(h); }

void ergo_exec_running_unread(void *h, const uint8_t *p, int64_t n, bool stderr_) {
    XRun *r = (XRun *)h;
    if (r->done) {
        return;
    }
    XChunk c = {ergo_host_text(p, n), stderr_};
    back_push_front(r, c);
}

int64_t ergo_exec_running_pid(void *h) {
    XRun *r = (XRun *)h;
    return r->replay ? 0 : r->pid;
}

int64_t ergo_exec_running_wait(void *h) {
    XRun *r = (XRun *)h;
    if (!r->done) {
        if (!run_park_exit(r)) {
            (void)run_await_exit(r, -1);
        }
        run_finish(r);
    }
    return r->status;
}

void ergo_exec_running_close(void *h) {
    XRun *r = (XRun *)h;
    run_end(r);
    run_finish(r);
}

int64_t ergo_exec_running_stop(void *h) {
    ergo_exec_running_close(h);
    return ((XRun *)h)->status;
}

static ErgoExecStdin stdin_result(XRun *r, int64_t kind, int64_t e) {
    ErgoExecStdin res;
    res.kind = kind;
    res.errnum = e;
    res.name = ergo_host_text(r->name.ptr, r->name.len);
    res.reason = ergo_host_text((const uint8_t *)"", 0);
    return res;
}

ErgoExecStdin ergo_exec_running_write_stdin(void *h, const uint8_t *p, int64_t n) {
    XRun *r = (XRun *)h;
    if (r->in < 0) {
        return stdin_result(r, 1, 0);
    }
    sigset_t old_mask;
    pipe_block(&old_mask);
    int64_t e = 0;
    for (int64_t done = 0; done < n;) {
        int64_t w = neg(write(r->in, p + done, (size_t)(n - done)));
        if (w == -EINTR) {
            continue;
        }
        if (w < 0) {
            e = -w;
            break;
        }
        done += w;
    }
    pipe_unblock(&old_mask);
    return stdin_result(r, e == 0 ? 0 : 2, e);
}

ErgoExecStdin ergo_exec_running_close_stdin(void *h) {
    XRun *r = (XRun *)h;
    if (r->in < 0) {
        return stdin_result(r, 1, 0);
    }
    int64_t e = neg(close(r->in));
    r->in = -1;
    return stdin_result(r, e < 0 && e != -EINTR ? 2 : 0, e < 0 ? -e : 0);
}

/* ---- PTY and raw-descriptor primitives ---- */

/* Darwin's terminal keeps no window size while no slave is open (the
   master's TIOCSWINSZ is ENOTTY, and a slave's first open clears it),
   where Linux's master holds it from the start. So the master holds its
   slave open, as Go's openOSPTY does (its PTY keeps the slave), until
   ergo_exec_fd_close closes the master: the pairs, under fork_mu. */
enum { X_PTYS = 256 };
static struct { int32_t master, slave; } ptys[X_PTYS];
static int64_t npty;

/* The slave the master fd holds, taken out of the table; -1 none. */
static int32_t pty_release(int64_t fd) {
    int32_t s = -1;
    ergo_lock(&fork_mu);
    for (int64_t i = 0; i < npty; i++) {
        if (ptys[i].master == fd) {
            s = ptys[i].slave;
            ptys[i] = ptys[--npty];
            break;
        }
    }
    ergo_unlock(&fork_mu);
    return s;
}

/* A pseudo-terminal: posix_openpt(O_RDWR | O_NOCTTY), close-on-exec,
   grantpt, unlockpt; its slave's name (ptsname_r, "/dev/ttysNNN") into
   slave_path, NUL-terminated, and the slave held open (above). 0 or a
   positive errno (ERANGE when the name does not fit; EMFILE past
   X_PTYS terminals open at once). */
int64_t ergo_exec_pty_open(int64_t *master_fd, char *slave_path, int64_t slave_cap) {
    if (master_fd == NULL || slave_path == NULL || slave_cap <= 0) {
        return EINVAL;
    }
    *master_fd = -1;
    slave_path[0] = 0;
    ergo_lock(&fork_mu);
    int mfd;
    do {
        mfd = posix_openpt(O_RDWR | O_NOCTTY);
    } while (mfd < 0 && errno == EINTR);
    int64_t e = mfd < 0 ? errno : 0;
    if (e == 0 && fcntl(mfd, F_SETFD, FD_CLOEXEC) < 0) {
        e = errno;
    }
    ergo_unlock(&fork_mu);
    if (e == 0 && grantpt(mfd) < 0) {
        e = errno;
    }
    if (e == 0 && unlockpt(mfd) < 0) {
        e = errno;
    }
    char name[128];
    if (e == 0) {
        int pe = ptsname_r(mfd, name, sizeof name);
        e = pe == 0 ? 0 : (pe > 0 ? pe : errno);
    }
    int64_t nn = 0;
    while (e == 0 && name[nn] != 0) {
        nn++;
    }
    if (e == 0 && nn + 1 > slave_cap) {
        e = ERANGE;
    }
    int sfd = -1;
    if (e == 0) {
        sfd = open(name, O_RDWR | O_NOCTTY | O_CLOEXEC);
        e = sfd < 0 ? errno : 0;
    }
    if (e == 0) {
        ergo_lock(&fork_mu);
        if (npty < X_PTYS) {
            ptys[npty].master = mfd;
            ptys[npty++].slave = sfd;
        } else {
            e = EMFILE;
        }
        ergo_unlock(&fork_mu);
    }
    if (e != 0) {
        xclose(sfd);
        xclose(mfd);
        return e;
    }
    __builtin_memcpy(slave_path, name, (size_t)nn + 1);
    *master_fd = mfd;
    return 0;
}

int64_t ergo_exec_pty_size(int64_t fd, int64_t *rows, int64_t *cols, int64_t *xpixels, int64_t *ypixels) {
    if (fd < 0) {
        return EBADF;
    }
    struct winsize ws = {0, 0, 0, 0};
    int64_t r;
    do {
        r = neg(ioctl((int)fd, TIOCGWINSZ, &ws));
    } while (r == -EINTR);
    if (r < 0) {
        return -r;
    }
    if (rows != NULL) {
        *rows = (int64_t)ws.ws_row;
    }
    if (cols != NULL) {
        *cols = (int64_t)ws.ws_col;
    }
    if (xpixels != NULL) {
        *xpixels = (int64_t)ws.ws_xpixel;
    }
    if (ypixels != NULL) {
        *ypixels = (int64_t)ws.ws_ypixel;
    }
    return 0;
}

int64_t ergo_exec_pty_resize(int64_t fd, int64_t rows, int64_t cols, int64_t xpixels, int64_t ypixels) {
    if (fd < 0) {
        return EBADF;
    }
    if (rows <= 0 || cols <= 0 || rows > 65535 || cols > 65535 ||
        xpixels < 0 || ypixels < 0 || xpixels > 65535 || ypixels > 65535) {
        return EINVAL;
    }
    struct winsize ws = {(unsigned short)rows, (unsigned short)cols, (unsigned short)xpixels, (unsigned short)ypixels};
    int64_t r;
    do {
        r = neg(ioctl((int)fd, TIOCSWINSZ, &ws));
    } while (r == -EINTR);
    return r < 0 ? -r : 0;
}

int64_t ergo_exec_fd_read(int64_t fd, uint8_t *buf, int64_t cap, int64_t *nread) {
    if (nread == NULL || cap < 0 || (cap > 0 && buf == NULL)) {
        if (nread != NULL) {
            *nread = 0;
        }
        return EINVAL;
    }
    *nread = 0;
    if (fd < 0) {
        return EBADF;
    }
    uint8_t dummy = 0;
    int64_t r;
    do {
        r = neg(read((int)fd, buf != NULL ? buf : &dummy, (size_t)cap));
    } while (r == -EINTR);
    if (r < 0) {
        return -r;
    }
    *nread = r;
    return 0;
}

/* Writes len bytes from buf to fd completely, blocking and taking any SIGPIPE. */
int64_t ergo_exec_fd_write(int64_t fd, const uint8_t *buf, int64_t len, int64_t *nwritten) {
    if (len < 0 || (len > 0 && buf == NULL)) {
        if (nwritten != NULL) {
            *nwritten = 0;
        }
        return EINVAL;
    }
    if (nwritten != NULL) {
        *nwritten = 0;
    }
    if (fd < 0) {
        return EBADF;
    }
    sigset_t old_mask;
    pipe_block(&old_mask);
    int64_t done = 0;
    int64_t err = 0;
    if (len == 0) {
        uint8_t dummy = 0;
        int64_t w;
        do {
            w = neg(write((int)fd, &dummy, 0));
        } while (w == -EINTR);
        if (w < 0) {
            err = -w;
        }
    } else {
        while (done < len) {
            int64_t w = neg(write((int)fd, buf + done, (size_t)(len - done)));
            if (w == -EINTR) {
                continue;
            }
            if (w < 0) {
                err = -w;
                break;
            }
            if (w == 0) {
                break;
            }
            done += w;
        }
    }
    pipe_unblock(&old_mask);
    if (nwritten != NULL) {
        *nwritten = done;
    }
    return err;
}

/* Duplicates fd with close-on-exec (F_DUPFD_CLOEXEC). */
int64_t ergo_exec_fd_dup(int64_t fd, int64_t *new_fd) {
    if (new_fd == NULL) {
        return EINVAL;
    }
    *new_fd = -1;
    if (fd < 0) {
        return EBADF;
    }
    int64_t r;
    do {
        r = neg(fcntl((int)fd, F_DUPFD_CLOEXEC, 0));
    } while (r == -EINTR);
    if (r < 0) {
        return -r;
    }
    *new_fd = r;
    return 0;
}

int64_t ergo_exec_fd_close(int64_t fd) {
    if (fd < 0) {
        return EBADF;
    }
    xclose(pty_release(fd)); /* a master's held slave goes with it */
    int64_t r = neg(close((int)fd));
    if (r < 0 && r != -EINTR) {
        return -r;
    }
    return 0;
}

#endif
