/* ergo_exec.c: std exec's host primitives (Run, RunIn, Spawn, Alive,
   Kill, PollDetached, WaitDetached, Replace; below each its Go twin).
   Run on the host (runtime/v1/exec's ExecRun,
   its Go twin ExecHostRun): start a program in a process group of its
   own, give it its standard input, read its standard output and standard
   error to their ends, reap it and give its status. Direct system calls
   through ergo_sys.c's ergo_sys_call6, Linux only.

   The request is one text of fields, each its length in decimal, ':' and
   its bytes: the name as the caller wrote it, the working directory ("" is
   the caller's), the standard input ("" is the null device), env's PATH,
   the count of arguments, the arguments, then the environment's "K=V"
   entries (std exec checked each and sorted them by key).

   The order of the checks is Go's (ExecCommand, then the start): the
   directory (kind 3: its errno, or 0 when it is no directory), the lookup
   on PATH (kind 1 none found, kind 2 one found that may not run), then the
   start (kind 4: its errno; a NUL in an argument is EINVAL, as Go's
   syscall.SlicePtrFromStrings has it).

   After the start the parent reads both streams and writes the input
   until the program (the group's leader) exits, which a pidfd tells.
   Then, as Go's execRun does, it reads on until both streams end or
   execWaitDelay (500 ms) passes, kills the group with SIGKILL, closes
   what a process outside the group still holds open (keeping what was
   read), reaps the leader and waits at most execReapWait (500 ms) for the
   group to be gone. A child that outlives the leader and holds the
   streams therefore ends the read at the deadline, never later, and
   leaves no zombie of the leader behind. On a fiber each wait parks
   (wait_park), and a stop of the task there kills the group with SIGKILL
   at once and ends the task: the request holds no grace. */

#include "ergo_rt.h"
#include "ergo_os.h"

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
uint8_t *ergo_host_block(int64_t cap);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

typedef struct { int64_t size, mode, dev, ino, err; } ErgoExecStat;
ErgoExecStat ergo_fs_stat(const uint8_t *p, int64_t n);


#if defined(__linux__) && defined(__x86_64__)
enum {
    X_READ = 0, X_WRITE = 1, X_CLOSE = 3, X_RT_SIGPROCMASK = 14, X_CHDIR = 80,
    X_IOCTL = 16, X_CLONE = 56, X_EXECVE = 59, X_WAIT4 = 61, X_KILL = 62, X_FCNTL = 72,
    X_SETPGID = 109, X_RT_SIGTIMEDWAIT = 128, X_CLOCK_GETTIME = 228,
    X_EXIT_GROUP = 231, X_OPENAT = 257, X_FACCESSAT = 269, X_PPOLL = 271,
    X_DUP3 = 292, X_PIPE2 = 293, X_PRLIMIT64 = 302, X_PIDFD_OPEN = 434,
    X_GETCWD = 79, X_GETUID = 102, X_GETGID = 104, X_SETSID = 112, X_CAPSET = 126,
    X_PRCTL = 157, X_MOUNT = 165, X_MOUNT_SETATTR = 442, X_LANDLOCK = 444,
    X_EPOLL_CTL = 233, X_TIMERFD_CREATE = 283, X_TIMERFD_SETTIME = 286, X_EPOLL_CREATE1 = 291
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    X_READ = 63, X_WRITE = 64, X_CLOSE = 57, X_RT_SIGPROCMASK = 135, X_CHDIR = 49,
    X_IOCTL = 29, X_CLONE = 220, X_EXECVE = 221, X_WAIT4 = 260, X_KILL = 129, X_FCNTL = 25,
    X_SETPGID = 154, X_RT_SIGTIMEDWAIT = 137, X_CLOCK_GETTIME = 113,
    X_EXIT_GROUP = 94, X_OPENAT = 56, X_FACCESSAT = 48, X_PPOLL = 73,
    X_DUP3 = 24, X_PIPE2 = 59, X_PRLIMIT64 = 261, X_PIDFD_OPEN = 434,
    X_GETCWD = 17, X_GETUID = 174, X_GETGID = 176, X_SETSID = 157, X_CAPSET = 91,
    X_PRCTL = 167, X_MOUNT = 40, X_MOUNT_SETATTR = 442, X_LANDLOCK = 444,
    X_EPOLL_CTL = 21, X_TIMERFD_CREATE = 85, X_TIMERFD_SETTIME = 86, X_EPOLL_CREATE1 = 20
};
#else
#error "ergo_exec: direct system calls are Linux only; this target is not supported yet"
#endif

enum {
    XE_EINTR = 4, XE_EBADF = 9, XE_EAGAIN = 11, XE_EINVAL = 22, XE_ENOENT = 2, XE_ENOTDIR = 20,
    XE_ERANGE = 34, XE_ENAMETOOLONG = 36, XE_ENOSPC = 28,
    XE_SIGCHLD = 17, XE_SIGKILL = 9, XE_SIGPIPE = 13,
    XE_O_CLOEXEC = 02000000, XE_O_PATH = 010000000, XE_O_RDONLY = 0, XE_O_RDWR = 2, XE_O_NOCTTY = 0400, XE_O_NONBLOCK = 04000,
    XE_F_GETFL = 3, XE_F_SETFL = 4, XE_F_DUPFD_CLOEXEC = 1030, XE_AT_FDCWD = -100, XE_X_OK = 1,
    XE_RLIMIT_DATA = 2,
    XE_TIOCGWINSZ = 0x5413, XE_TIOCSWINSZ = 0x5414,
    XE_POLLIN = 1, XE_POLLOUT = 4, XE_POLLERR = 8, XE_POLLHUP = 16,
    XE_SIG_BLOCK = 0, XE_SIG_SETMASK = 2,
    XE_S_IFMT = 0170000, XE_S_IFDIR = 0040000, XE_S_IFREG = 0100000,
    XE_PATH_MAX = 4096, XE_WNOHANG = 1,
    XE_CLONE_NEWNS = 0x00020000, XE_CLONE_NEWUSER = 0x10000000,
    XE_MS_BIND = 4096, XE_MS_REC = 16384, XE_MS_PRIVATE = 1 << 18,
    XE_AT_RECURSIVE = 0x8000, XE_MOUNT_ATTR_RDONLY = 1,
    XE_PR_SET_PDEATHSIG = 1, XE_PR_CAPBSET_DROP = 24, XE_PR_SET_NO_NEW_PRIVS = 38, XE_PR_GET_NO_NEW_PRIVS = 39,
    XE_PR_CAP_AMBIENT = 47, XE_PR_CAP_AMBIENT_CLEAR_ALL = 4
};

static const uint32_t XE_TIOCGPTN = 0x80045430u;
static const uint32_t XE_TIOCSPTLCK = 0x40045431u;

/* Go's execWaitDelay and execReapWait, in nanoseconds. */
static const int64_t wait_delay = 500000000;
static const int64_t reap_wait = 500000000;

typedef struct { int64_t sec, nsec; } XTime;
typedef struct { int32_t fd; int16_t events, revents; } XPoll;

static int64_t sys(int64_t nr, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e) {
    return ergo_sys_call6(nr, a, b, c, d, e, 0);
}

static int64_t now_ns(void) {
    XTime t = {0, 0};
    (void)sys(X_CLOCK_GETTIME, 1 /* CLOCK_MONOTONIC */, (int64_t)(uintptr_t)&t, 0, 0, 0);
    return t.sec * 1000000000 + t.nsec;
}

static void xclose(int32_t fd) {
    if (fd >= 0) {
        (void)sys(X_CLOSE, fd, 0, 0, 0, 0);
    }
}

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
    int64_t r = sys(X_READ, fd, (int64_t)(uintptr_t)(b->p + b->len), b->cap - b->len, 0, 0);
    if (r > 0) {
        b->len += r;
    } else if (r != -XE_EINTR && r != -XE_EAGAIN) {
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
            ErgoExecStat st = ergo_fs_stat(file, fn);
            if (st.err == 0 && (st.mode & XE_S_IFMT) == XE_S_IFREG) {
                __builtin_memcpy(out, file, (size_t)fn);
                out[fn] = 0;
                int64_t a;
                do {
                    a = sys(X_FACCESSAT, XE_AT_FDCWD, (int64_t)(uintptr_t)out, XE_X_OK, 0, 0);
                } while (a == -XE_EINTR);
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

/* fd as the child's descriptor to (dup3; one already there loses its
   close-on-exec, as Go's forkExec does). */
static int64_t onto(int32_t fd, int32_t to) {
    if (fd == to) {
        return sys(X_FCNTL, fd, 2 /* F_SETFD */, 0, 0, 0);
    }
    int64_t r = sys(X_DUP3, fd, to, 0, 0, 0);
    return r < 0 ? r : 0;
}

/* What a child that did not reach its execve tells the parent on the
   report pipe: the errno, and for a sandbox's step (SB_*, 0 for the
   execve's own failure) its argument (a capability's number). */
typedef struct { int32_t code, step, arg; } XReport;

/* The sandbox of a test's folder (runtime/v1/exec exec_sandbox_linux.go,
   whose helper builds it once per folder; here the child builds it
   between its clone and its execve): new user and mount namespaces, the
   caller's user and group mapped to themselves, no new user namespace,
   every mount read-only but the folder, which is bound onto itself and
   writable, and no capability left. The steps, in the helper's order, by
   the number std exec's body names each failure with. */
enum {
    SB_START = 1,       /* the clone into the namespaces, and their maps */
    SB_USERNS_OPEN = 2, /* /proc/sys/user/max_user_namespaces */
    SB_USERNS_WRITE = 3,
    SB_PRIVATE = 4,
    SB_BIND = 5,
    SB_READONLY = 6,
    SB_WRITABLE = 7,
    SB_CAPBSET = 9,     /* arg: the capability */
    SB_AMBIENT = 10,
    SB_NO_NEW_PRIVS = 11,
    SB_CAPSET = 12
};

typedef struct {
    const char *root; /* NUL-terminated, absolute */
    int64_t uid, gid;
    bool within; /* this process stands in a folder's sandbox (clone_child) */
} XSandbox;

/* A command decoded from a request: the program found, its argv and envp
   (in block, which the caller drops) and its directory ("" is the
   caller's). nul: an argument, the name or an entry holds a NUL, which the
   start fails with EINVAL, as Go's syscall.SlicePtrFromStrings does. */
typedef struct {
    const uint8_t *name, *input;
    int64_t nn, inn;
    char dir[XE_PATH_MAX];
    char prog[XE_PATH_MAX];
    uint8_t *block;
    char **argv, **envp;
    bool nul;
    bool wrapper_limit;
    int64_t data_limit;
    int32_t wrap_exit;
    char wrap_msg[512];
    int64_t wrap_msg_len;
} XCmd;

static _Noreturn void report(int32_t fd, int64_t e, int32_t step, int32_t arg) {
    XReport r = {(int32_t)-e, step, arg};
    (void)sys(X_WRITE, fd, (int64_t)(uintptr_t)&r, (int64_t)sizeof r, 0, 0);
    for (;;) {
        (void)sys(X_EXIT_GROUP, 127, 0, 0, 0, 0);
    }
}

static int64_t read_report(int32_t fd, XReport *r) {
    int64_t got;
    do {
        got = sys(X_READ, fd, (int64_t)(uintptr_t)r, (int64_t)sizeof *r, 0, 0);
    } while (got == -XE_EINTR);
    return got;
}

/* The decimal text of v (v >= 0) at p; its length. */
static int64_t decimal(char *p, int64_t v) {
    char t[24];
    int64_t n = 0;
    do {
        t[n++] = (char)('0' + v % 10);
        v /= 10;
    } while (v > 0);
    for (int64_t i = 0; i < n; i++) {
        p[i] = t[n - 1 - i];
    }
    return n;
}

/* Writes text to the file path (open, one write, close): 0 or the
   negated errno; *at_write is whether the write failed, not the open. */
static int64_t write_file(const char *path, const char *text, int64_t n, bool *at_write) {
    *at_write = false;
    int64_t fd = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)path, 1 /* O_WRONLY */ | XE_O_CLOEXEC, 0, 0);
    if (fd < 0) {
        return fd;
    }
    int64_t w;
    do {
        w = sys(X_WRITE, fd, (int64_t)(uintptr_t)text, n, 0, 0);
    } while (w == -XE_EINTR);
    xclose((int32_t)fd);
    *at_write = w < 0;
    return w < 0 ? w : 0;
}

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
        } else if (ch == '\t') {
            buf[n++] = '\\';
            buf[n++] = 't';
        } else if (ch == '\n') {
            buf[n++] = '\\';
            buf[n++] = 'n';
        } else if (ch == '\r') {
            buf[n++] = '\\';
            buf[n++] = 'r';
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
        buf[n++] = '\\';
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
        int64_t w = sys(X_WRITE, 2, (int64_t)(uintptr_t)(msg + at), n - at, 0, 0);
        if (w == -XE_EINTR) {
            continue;
        }
        if (w <= 0) {
            break;
        }
        at += w;
    }
    for (;;) {
        (void)sys(X_EXIT_GROUP, code, 0, 0, 0, 0);
    }
}

/* apply_data_limit is Go's applyProcessBytesLimit: RLIMIT_DATA capped by
   its hard maximum, then oom_score_adj 1000 best-effort. */
static int64_t apply_data_limit(int64_t bytes) {
    uint64_t old[2] = {0, 0};
    int64_t e = sys(X_PRLIMIT64, 0, XE_RLIMIT_DATA, 0, (int64_t)(uintptr_t)old, 0);
    if (e < 0) {
        return e;
    }
    uint64_t want = (uint64_t)bytes;
    if (old[1] != ~(uint64_t)0 && want > old[1]) {
        want = old[1];
    }
    uint64_t nw[2] = {want, want};
    e = sys(X_PRLIMIT64, 0, XE_RLIMIT_DATA, (int64_t)(uintptr_t)nw, 0, 0);
    if (e < 0) {
        return e;
    }
    bool at_write = false;
    (void)write_file("/proc/self/oom_score_adj", "1000", 4, &at_write);
    return 0;
}

/* child_wrapper_hook is the process wrapper's init in the child before
   execve: a wrapper failure prints its line and exits 127/126; a memory
   bound sets RLIMIT_DATA (and oom_score_adj), in the wrapper or for the
   bytes-only program itself. */
static void child_wrapper_hook(const XCmd *c) {
    if (c->wrap_exit != 0) {
        exit_with_line(c->wrap_exit, c->wrap_msg, c->wrap_msg_len);
    }
    if (c->data_limit > 0) {
        int64_t le = apply_data_limit(c->data_limit);
        if (le < 0) {
            const char *msg = c->wrapper_limit ? "ergo process wrapper: setrlimit(RLIMIT_DATA) failed\n"
                                               : "ergo process limit: setrlimit(RLIMIT_DATA) failed\n";
            exit_with_line(126, msg, xstrlen(msg));
        }
    }
}

/* struct mount_attr (linux/mount.h). */
typedef struct { uint64_t set, clr, propagation, userns_fd; } XMountAttr;

/* Whether this process stands in a folder's sandbox: no new privileges,
   and one mount alone (the folder) that is not read-only. mountinfo's
   sixth field is a mount's own options, "ro" or "rw" first. */
static bool in_folder_sandbox(void) {
    int64_t fd = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)"/proc/self/mountinfo", XE_O_RDONLY | XE_O_CLOEXEC, 0, 0);
    if (fd < 0) {
        return false;
    }
    char buf[4096];
    int64_t field = 0, at = 0, writable = 0, n;
    while ((n = sys(X_READ, fd, (int64_t)(uintptr_t)buf, (int64_t)sizeof buf, 0, 0)) > 0 || n == -XE_EINTR) {
        for (int64_t i = 0; i < n; i++) {
            if (buf[i] == ' ' || buf[i] == '\n') {
                field = buf[i] == ' ' ? field + 1 : 0;
                at = 0;
            } else {
                writable += field == 5 && at == 1 && buf[i] == 'w';
                at++;
            }
        }
    }
    xclose((int32_t)fd);
    return n == 0 && writable == 1 && sys(X_PRCTL, XE_PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0) == 1;
}

/* The clone of a program's child, in new namespaces for the sandbox sb. A
   folder's sandbox forbids the second one (ENOSPC), so a process that
   stands in one clones without, and its child narrows that sandbox to the
   folder of sb (narrow). A host that gives no namespace stays refused. */
static int64_t clone_child(XSandbox *sb) {
    int64_t pid = sys(X_CLONE, XE_SIGCHLD | (sb != NULL ? XE_CLONE_NEWUSER | XE_CLONE_NEWNS : 0), 0, 0, 0, 0);
    if (pid == -XE_ENOSPC && sb != NULL && in_folder_sandbox()) {
        sb->within = true;
        pid = sys(X_CLONE, XE_SIGCHLD, 0, 0, 0, 0);
    }
    return pid;
}

/* The sandbox the process stands in, narrowed to the folder root, in the
   child: Landlock (linux/landlock.h; it needs no namespace and only takes
   rights away) refuses each write, make, remove, rename and truncate out
   of the folder, but a write to a device. A kernel without it (before
   6.2, for the truncate) runs nothing. */
static int64_t narrow(const char *root) {
    enum { WRITE = 1 << 1, ALL = WRITE | 0x7ff0 /* remove_dir .. truncate */ };
    uint64_t handled = ALL;
    int64_t rules = sys(X_LANDLOCK, (int64_t)(uintptr_t)&handled, (int64_t)sizeof handled, 0, 0, 0);
    int64_t e = rules < 0 ? rules : 0;
    for (int32_t i = 0; e == 0 && i < 2; i++) {
        struct __attribute__((packed)) { uint64_t allowed; int32_t fd; } rule = {i == 0 ? ALL : WRITE, -1};
        int64_t fd = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)(i == 0 ? root : "/dev"), XE_O_PATH | XE_O_CLOEXEC, 0, 0);
        rule.fd = (int32_t)fd;
        e = fd < 0 ? fd : sys(X_LANDLOCK + 1, rules, 1 /* PATH_BENEATH */, (int64_t)(uintptr_t)&rule, 0, 0);
        xclose((int32_t)fd);
    }
    e = e < 0 ? e : sys(X_LANDLOCK + 2, rules, 0, 0, 0, 0);
    xclose((int32_t)rules);
    return e;
}

/* The sandbox, in the child: a failed step goes to the parent on rep. */
static void sandbox(const XSandbox *sb, int32_t rep) {
    bool at_write = false;
    if (sb->within) {
        int64_t ne = narrow(sb->root);
        if (ne != 0) {
            report(rep, ne, SB_START, 0);
        }
        return;
    }
    char line[64];
    int64_t e = write_file("/proc/self/setgroups", "deny", 4, &at_write);
    for (int64_t i = 0; e == 0 && i < 2; i++) {
        int64_t id = i == 0 ? sb->uid : sb->gid;
        int64_t n = decimal(line, id);
        line[n++] = ' ';
        n += decimal(line + n, id);
        line[n++] = ' ';
        line[n++] = '1';
        e = write_file(i == 0 ? "/proc/self/uid_map" : "/proc/self/gid_map", line, n, &at_write);
    }
    if (e != 0) {
        report(rep, e, SB_START, 0);
    }
    e = write_file("/proc/sys/user/max_user_namespaces", "0\n", 2, &at_write);
    if (e != 0) {
        report(rep, e, at_write ? SB_USERNS_WRITE : SB_USERNS_OPEN, 0);
    }
    e = sys(X_MOUNT, (int64_t)(uintptr_t)"", (int64_t)(uintptr_t)"/", (int64_t)(uintptr_t)"", XE_MS_REC | XE_MS_PRIVATE, (int64_t)(uintptr_t)"");
    if (e != 0) {
        report(rep, e, SB_PRIVATE, 0);
    }
    e = sys(X_MOUNT, (int64_t)(uintptr_t)sb->root, (int64_t)(uintptr_t)sb->root, (int64_t)(uintptr_t)"", XE_MS_BIND, (int64_t)(uintptr_t)"");
    if (e != 0) {
        report(rep, e, SB_BIND, 0);
    }
    XMountAttr ro = {XE_MOUNT_ATTR_RDONLY, 0, 0, 0};
    e = ergo_sys_call6(X_MOUNT_SETATTR, XE_AT_FDCWD, (int64_t)(uintptr_t)"/", XE_AT_RECURSIVE, (int64_t)(uintptr_t)&ro, (int64_t)sizeof ro, 0);
    if (e != 0) {
        report(rep, e, SB_READONLY, 0);
    }
    XMountAttr rw = {0, XE_MOUNT_ATTR_RDONLY, 0, 0};
    e = ergo_sys_call6(X_MOUNT_SETATTR, XE_AT_FDCWD, (int64_t)(uintptr_t)sb->root, 0, (int64_t)(uintptr_t)&rw, (int64_t)sizeof rw, 0);
    if (e != 0) {
        report(rep, e, SB_WRITABLE, 0);
    }
    /* Every capability out of the bounding set, up to the last the kernel
       knows (EINVAL past it: /proc/sys/kernel/cap_last_cap's number). */
    for (int32_t c = 0; c < 64; c++) {
        e = sys(X_PRCTL, XE_PR_CAPBSET_DROP, c, 0, 0, 0);
        if (e == -XE_EINVAL && c > 0) {
            break;
        }
        if (e != 0) {
            report(rep, e, SB_CAPBSET, c);
        }
    }
    e = sys(X_PRCTL, XE_PR_CAP_AMBIENT, XE_PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0);
    if (e != 0) {
        report(rep, e, SB_AMBIENT, 0);
    }
    e = sys(X_PRCTL, XE_PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0);
    if (e != 0) {
        report(rep, e, SB_NO_NEW_PRIVS, 0);
    }
    struct { uint32_t version; int32_t pid; } hdr = {0x20080522u, 0};
    struct { uint32_t effective, permitted, inheritable; } sets[2] = {{0, 0, 0}, {0, 0, 0}};
    e = sys(X_CAPSET, (int64_t)(uintptr_t)&hdr, (int64_t)(uintptr_t)sets, 0, 0, 0);
    if (e != 0) {
        report(rep, e, SB_CAPSET, 0);
    }
}

/* The child's half between the clone and the execve: only system calls.
   Any failure goes to the parent on report, as Go's forkExec reports it.
   A Spawn's program (session) starts a session of its own (setsid);
   any other a process group (setpgid). */
static _Noreturn void child_of(int32_t in, int32_t out, int32_t err, int32_t rep, const XCmd *c, const XSandbox *sb, bool session) {
    uint64_t none = 0;
    int64_t e = sys(X_RT_SIGPROCMASK, XE_SIG_SETMASK, (int64_t)(uintptr_t)&none, 0, 8, 0);
    if (e == 0 && sb != NULL) {
        sandbox(sb, rep);
    }
    if (e == 0) {
        e = session ? sys(X_SETSID, 0, 0, 0, 0, 0) : sys(X_SETPGID, 0, 0, 0, 0, 0);
        e = e < 0 ? e : 0;
    }
    if (e == 0) {
        e = onto(in, 0);
        e = e < 0 ? e : onto(out, 1);
        e = e < 0 ? e : onto(err, 2);
    }
    if (e == 0 && c->dir[0] != 0) {
        e = sys(X_CHDIR, (int64_t)(uintptr_t)c->dir, 0, 0, 0, 0);
    }
    if (e == 0) {
        child_wrapper_hook(c);
        e = sys(X_EXECVE, (int64_t)(uintptr_t)c->prog, (int64_t)(uintptr_t)c->argv, (int64_t)(uintptr_t)c->envp, 0, 0);
    }
    report(rep, e, 0, 0);
}

static _Noreturn void child(int32_t in, int32_t out, int32_t err, int32_t rep, const XCmd *c, const XSandbox *sb) {
    child_of(in, out, err, rep, c, sb, false);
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

/* Waits for the leader and gives its status: the exit code, or 128 plus
   the signal that ended it. */
static int64_t reap(int64_t pid) {
    int32_t st = 0;
    int64_t r;
    do {
        r = sys(X_WAIT4, pid, (int64_t)(uintptr_t)&st, 0, 0, 0);
    } while (r == -XE_EINTR);
    int64_t sig = 0;
    return status_of(st, &sig);
}

static void pause_ns(int64_t ns) {
    XTime t = {ns / 1000000000, ns % 1000000000};
    (void)sys(X_PPOLL, 0, 0, (int64_t)(uintptr_t)&t, 0, 8);
}

/* Go's execAwaitGroupEnd: until no process of the group is left, or the
   bound passes, pausing 20 us, doubling to 2 ms. */
static void await_group_end(int64_t group) {
    int64_t deadline = now_ns() + reap_wait;
    int64_t pause = 20000;
    while (sys(X_KILL, -group, 0, 0, 0, 0) == 0 && now_ns() < deadline) {
        pause_ns(pause);
        pause = pause * 2 > 2000000 ? 2000000 : pause * 2;
    }
}

/* The command of the request p from byte at: the fields of ergo_exec_run's
   request. 0, or the failure's kind and *e its errno (Go's ExecCommand:
   kind 3 the directory, 1 or 2 the lookup). */
static int64_t decode(const uint8_t *p, int64_t n, int64_t at, XCmd *c, int64_t *e) {
    const uint8_t *dir, *path, *countf;
    int64_t dn, pn, cn;
    *e = 0;
    c->block = NULL;
    c->nul = false;
    c->wrapper_limit = false;
    c->data_limit = 0;
    c->wrap_exit = 0;
    c->wrap_msg_len = 0;
    c->wrap_msg[0] = 0;
    if (!field(p, n, &at, &c->name, &c->nn) || !field(p, n, &at, &dir, &dn) || !field(p, n, &at, &c->input, &c->inn) ||
        !field(p, n, &at, &path, &pn) || !field(p, n, &at, &countf, &cn)) {
        *e = XE_EINVAL;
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
        ErgoExecStat st = ergo_fs_stat(dir, dn);
        if (st.err != 0) {
            *e = st.err;
            return 3;
        }
        if ((st.mode & XE_S_IFMT) != XE_S_IFDIR) {
            return 3;
        }
        __builtin_memcpy(c->dir, dir, (size_t)dn); /* ergo_fs_stat took it: no NUL, below PATH_MAX */
        c->dir[dn] = 0;
    }
    bool slash = false;
    for (int64_t i = 0; i < nn; i++) {
        slash = slash || name[i] == '/';
    }
    if (slash) {
        if (has_nul(name, nn)) {
            *e = XE_EINVAL;
            return 4;
        }
        if (nn >= XE_PATH_MAX) {
            *e = 36; /* ENAMETOOLONG */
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
            *e = XE_EINVAL;
            return 4;
        }
        envc++;
    }
    envc -= argc;
    if (envc < 0) {
        *e = XE_EINVAL;
        return 4;
    }
    int64_t ptrs = (argc + 2 + envc + 1) * (int64_t)sizeof(char *);
    uint8_t *block = ergo_host_block(ptrs + n + nn + 1 + argc + envc + 2);
    char **argv = (char **)(void *)block;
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
    /* The process wrapper's markers (runtime/v1/process/process_linux.go):
       WRAP=1 turns this program into a wrapper that strips all three
       markers, bounds RLIMIT_DATA, makes target argv[0] and execs it;
       BYTES alone bounds the program and is removed, as the wrapper init
       does before main. */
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
__attribute__((weak)) ErgoIoResult ergo_io_poll(int32_t fd, uint32_t events);
__attribute__((weak)) void ergo_unwind_stop(void);

/* The descriptors a fiber waits for, as the one its reactor polls: an
   epoll descriptor, which keeps them from one wait to the next, and with
   them a timer for the deadline or for a wake by another fiber. -1 is
   none. A descriptor leaves the set before it is closed (wait_forget): a
   child that still holds a copy would keep it there. */
enum { XW_FDS = 4 };
typedef struct {
    int32_t ep, timer;
    int32_t fd[XW_FDS];
    int64_t until; /* the timer's deadline; 0 none */
} XWait;

/* How a wait ended: look again; the task is stopped; it did not park (no
   fiber, or no reactor), so the caller waits on its thread. */
enum { XW_WOKE, XW_STOPPED, XW_THREAD };

/* The kernel's struct epoll_event: packed on x86-64 only. */
typedef struct
#if defined(__x86_64__)
    __attribute__((packed))
#endif
{
    uint32_t events;
    uint64_t data;
} XEpoll;

static void wait_init(XWait *w) {
    w->ep = w->timer = -1;
    for (int64_t i = 0; i < XW_FDS; i++) {
        w->fd[i] = -1;
    }
    w->until = 0;
}

static void wait_end(XWait *w) {
    xclose(w->ep);
    xclose(w->timer);
    wait_init(w);
}

static bool wait_add(const XWait *w, int32_t fd, int16_t events) {
    XEpoll ev = {(uint32_t)(uint16_t)events, 0};
    return sys(X_EPOLL_CTL, w->ep, 1 /* EPOLL_CTL_ADD */, fd, (int64_t)(uintptr_t)&ev, 0) == 0;
}

static void wait_forget(XWait *w, int32_t fd) {
    for (int64_t i = 0; i < XW_FDS; i++) {
        if (fd >= 0 && w->fd[i] == fd) {
            XEpoll ev = {0, 0};
            (void)sys(X_EPOLL_CTL, w->ep, 2 /* EPOLL_CTL_DEL */, fd, (int64_t)(uintptr_t)&ev, 0);
            w->fd[i] = -1;
        }
    }
}

/* Sets the timer to the time at of CLOCK_MONOTONIC. */
static void wait_until(XWait *w, int64_t at) {
    XTime t[2] = {{0, 0}, {at / 1000000000, at % 1000000000}};
    (void)sys(X_TIMERFD_SETTIME, w->timer, 1 /* TFD_TIMER_ABSTIME */, (int64_t)(uintptr_t)t, 0, 0);
    w->until = at;
}

/* Makes the set hold the nf descriptors of fds and no other. */
static bool wait_hold(XWait *w, const XPoll *fds, int64_t nf) {
    if (w->ep < 0) {
        w->ep = (int32_t)sys(X_EPOLL_CREATE1, XE_O_CLOEXEC, 0, 0, 0, 0);
        w->timer = (int32_t)sys(X_TIMERFD_CREATE, 1 /* CLOCK_MONOTONIC */, XE_O_CLOEXEC, 0, 0, 0);
        if (w->ep < 0 || w->timer < 0 || !wait_add(w, w->timer, XE_POLLIN)) {
            wait_end(w);
            return false;
        }
    }
    for (int64_t i = 0; i < XW_FDS; i++) {
        bool wanted = false;
        for (int64_t k = 0; k < nf; k++) {
            wanted = wanted || fds[k].fd == w->fd[i];
        }
        if (!wanted) {
            wait_forget(w, w->fd[i]);
        }
    }
    for (int64_t k = 0; k < nf; k++) {
        int64_t at = -1;
        for (int64_t i = 0; i < XW_FDS; i++) {
            if (w->fd[i] == fds[k].fd) {
                at = i;
                break;
            }
            if (w->fd[i] < 0) {
                at = i;
            }
        }
        if (w->fd[at] < 0) {
            if (!wait_add(w, fds[k].fd, fds[k].events)) {
                return false;
            }
            w->fd[at] = fds[k].fd;
        }
    }
    return true;
}

/* Parks the running fiber until one of the nf (at most XW_FDS)
   descriptors of fds is ready or the deadline (0: none) passes, so the
   other fibers of its worker run. A wake may find nothing ready. */
static int64_t wait_park(XWait *w, const XPoll *fds, int64_t nf, int64_t deadline) {
    if (ergo_io_poll == NULL || ergo_fiber_self == NULL || ergo_fiber_self() == NULL || !wait_hold(w, fds, nf)) {
        return XW_THREAD;
    }
    if (deadline != w->until && deadline != 0) {
        wait_until(w, deadline);
    }
    ErgoIoResult got = ergo_io_poll(w->ep, XE_POLLIN);
    if (ergo_fiber_stopping != NULL && ergo_fiber_stopping()) {
        return XW_STOPPED;
    }
    return got.status == XR_IO_UNSUPPORTED || got.res < 0 ? XW_THREAD : XW_WOKE;
}

/* write(2) to a pipe whose reader may be gone: the SIGPIPE it raises is
   blocked on this thread, then taken, as Go's runtime ignores it on a
   pipe it did not make standard output. The mask is the thread's, so no
   fiber parks while it is set. */
static int64_t write_no_sigpipe(int32_t fd, const uint8_t *p, int64_t n) {
    uint64_t pipe_sig = (uint64_t)1 << (XE_SIGPIPE - 1), old_mask = 0;
    (void)sys(X_RT_SIGPROCMASK, XE_SIG_BLOCK, (int64_t)(uintptr_t)&pipe_sig, (int64_t)(uintptr_t)&old_mask, 8, 0);
    int64_t w = sys(X_WRITE, fd, (int64_t)(uintptr_t)p, n, 0, 0);
    XTime zero = {0, 0};
    while (sys(X_RT_SIGTIMEDWAIT, (int64_t)(uintptr_t)&pipe_sig, 0, (int64_t)(uintptr_t)&zero, 8, 0) == XE_SIGPIPE) {
    }
    (void)sys(X_RT_SIGPROCMASK, XE_SIG_SETMASK, (int64_t)(uintptr_t)&old_mask, 0, 8, 0);
    return w;
}

/* Runs the decoded command c to its end, in the sandbox sb when it is not
   NULL; drops c's block. On a fiber the wait parks; a stop of its task
   there kills the program's group at once and ends the task (Go's Run
   with no grace). */
static ErgoExecRun run_cmd(XCmd *c, XSandbox *sb) {
    int32_t outp[2] = {-1, -1}, errp[2] = {-1, -1}, inp[2] = {-1, -1}, rep[2] = {-1, -1};
    int64_t e = sys(X_PIPE2, (int64_t)(uintptr_t)outp, XE_O_CLOEXEC, 0, 0, 0);
    e = e < 0 ? e : sys(X_PIPE2, (int64_t)(uintptr_t)errp, XE_O_CLOEXEC, 0, 0, 0);
    e = e < 0 ? e : sys(X_PIPE2, (int64_t)(uintptr_t)rep, XE_O_CLOEXEC, 0, 0, 0);
    if (e == 0) {
        if (c->inn > 0) {
            e = sys(X_PIPE2, (int64_t)(uintptr_t)inp, XE_O_CLOEXEC, 0, 0, 0);
        } else {
            int64_t fd = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)"/dev/null", XE_O_RDONLY | XE_O_CLOEXEC, 0, 0);
            e = fd < 0 ? fd : 0;
            inp[0] = (int32_t)fd;
        }
    }
    int64_t pid = e < 0 ? e : clone_child(sb);
    if (pid == 0) {
        xclose(rep[0]);
        child(inp[0], outp[1], errp[1], rep[1], c, sb);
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
        if (sb != NULL && e == 0) {
            return fail_sandbox(SB_START, 0, -pid);
        }
        return fail_run(4, -pid);
    }
    /* The start: the report pipe closes at the execve (O_CLOEXEC), or
       carries the child's errno. */
    XReport rp = {0, 0, 0};
    int64_t got = read_report(rep[0], &rp);
    xclose(rep[0]);
    if (got == (int64_t)sizeof rp) {
        (void)reap(pid);
        xclose(outp[0]);
        xclose(errp[0]);
        xclose(inp[1]);
        if (rp.step != 0) {
            return fail_sandbox(rp.step, rp.arg, rp.code);
        }
        return fail_run(4, rp.code);
    }
    int64_t group = pid; /* setpgid(0, 0) made it the leader */
    int64_t pidfd = sys(X_PIDFD_OPEN, pid, 0, 0, 0, 0);
    if (inp[1] >= 0) {
        int64_t fl = sys(X_FCNTL, inp[1], XE_F_GETFL, 0, 0, 0);
        (void)sys(X_FCNTL, inp[1], XE_F_SETFL, (fl < 0 ? 0 : fl) | XE_O_NONBLOCK, 0, 0);
    }
    XBuf ob = {NULL, 0, 0}, eb = {NULL, 0, 0};
    bool out_open = true, err_open = true, exited = pidfd < 0;
    int64_t written = 0, deadline = 0;
    if (exited) {
        /* No pidfd (a kernel before 5.3): the leader's end is the streams'. */
        deadline = INT64_MAX;
    }
    ergo_stdout_flush();
    XWait wait;
    wait_init(&wait);
    bool stopped = false;
    while (out_open || err_open || !exited) {
        XPoll fds[4];
        int64_t nf = 0;
        int64_t io = -1, ie = -1, ii = -1, ip = -1;
        if (out_open) { io = nf; fds[nf].fd = outp[0]; fds[nf].events = XE_POLLIN; fds[nf++].revents = 0; }
        if (err_open) { ie = nf; fds[nf].fd = errp[0]; fds[nf].events = XE_POLLIN; fds[nf++].revents = 0; }
        if (inp[1] >= 0) { ii = nf; fds[nf].fd = inp[1]; fds[nf].events = XE_POLLOUT; fds[nf++].revents = 0; }
        if (!exited) { ip = nf; fds[nf].fd = (int32_t)pidfd; fds[nf].events = XE_POLLIN; fds[nf++].revents = 0; }
        XTime t = {0, 0};
        XTime *tp = NULL;
        if (exited && deadline != INT64_MAX) {
            int64_t left = deadline - now_ns();
            if (left <= 0) {
                break;
            }
            t.sec = left / 1000000000;
            t.nsec = left % 1000000000;
            tp = &t;
        }
        int64_t how = wait_park(&wait, fds, nf, tp == NULL ? 0 : deadline);
        if (how == XW_STOPPED) {
            stopped = true;
            break;
        }
        if (how == XW_WOKE) {
            t.sec = t.nsec = 0;
            tp = &t;
        }
        int64_t r = sys(X_PPOLL, (int64_t)(uintptr_t)fds, nf, (int64_t)(uintptr_t)tp, 0, 8);
        if (r == -XE_EINTR || (r == 0 && how == XW_WOKE)) {
            continue;
        }
        if (r == 0) {
            break; /* the deadline after the leader's exit */
        }
        if (io >= 0 && fds[io].revents != 0) {
            buf_read(&ob, outp[0], &out_open);
        }
        if (ie >= 0 && fds[ie].revents != 0) {
            buf_read(&eb, errp[0], &err_open);
        }
        if (ii >= 0 && fds[ii].revents != 0) {
            int64_t w = write_no_sigpipe(inp[1], c->input + written, c->inn - written);
            if (w > 0) {
                written += w;
            }
            if (written == c->inn || (w < 0 && w != -XE_EAGAIN && w != -XE_EINTR)) {
                wait_forget(&wait, inp[1]);
                xclose(inp[1]); /* all written, or the program stopped reading */
                inp[1] = -1;
            }
        }
        if (ip >= 0 && fds[ip].revents != 0) {
            exited = true;
            deadline = now_ns() + wait_delay;
            wait_forget(&wait, inp[1]);
            xclose(inp[1]);
            inp[1] = -1;
        }
    }
    (void)sys(X_KILL, -group, XE_SIGKILL, 0, 0, 0);
    xclose(outp[0]);
    xclose(errp[0]);
    xclose(inp[1]);
    xclose((int32_t)pidfd);
    wait_end(&wait);
    ErgoExecRun res;
    res.status = reap(pid);
    await_group_end(group);
    if (stopped) {
        if (ob.p != NULL) {
            ergo_rc_drop(ob.p, NULL);
        }
        if (eb.p != NULL) {
            ergo_rc_drop(eb.p, NULL);
        }
        ob = eb = (XBuf){NULL, 0, 0};
        if (ergo_unwind_stop != NULL) {
            ergo_unwind_stop(); /* returns when no boundary is open */
        }
    }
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
        return fail_run(4, XE_EINVAL);
    }
    return run_cmd(&c, NULL);
}

/* std exec's Run for a test's Host (runtime/v1/exec ExecRunIn, its Go twin
   ExecHostRunIn): ergo_exec_run's answer for the request p, the program
   run in the sandbox of the folder root (exec_sandbox_linux.go), or kind 5
   for a failed step of the sandbox: status the step (SB_*) times 256 plus
   its argument, errnum its errno. The program's directory is entered
   after the mounts, the folder when the request names none (Go's helper
   runs in the folder), so it is the folder's writable mount and not the
   one under it. */
ErgoExecRun ergo_exec_run_in(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n) {
    XCmd c;
    int64_t e = 0;
    int64_t k = decode(p, n, 0, &c, &e);
    if (k != 0) {
        return fail_run(k, e);
    }
    if (c.nul) {
        ergo_rc_drop(c.block, NULL);
        return fail_run(4, XE_EINVAL);
    }
    char croot[XE_PATH_MAX];
    if (rn <= 0 || rn >= XE_PATH_MAX || has_nul(root, rn)) {
        ergo_rc_drop(c.block, NULL);
        return fail_sandbox(SB_BIND, 0, rn <= 0 ? XE_ENOENT : XE_EINVAL);
    }
    __builtin_memcpy(croot, root, (size_t)rn);
    croot[rn] = 0;
    if (c.dir[0] == 0) {
        __builtin_memcpy(c.dir, croot, (size_t)rn + 1);
    }
    XSandbox sb = {croot, sys(X_GETUID, 0, 0, 0, 0, 0), sys(X_GETGID, 0, 0, 0, 0, 0), false};
    return run_cmd(&c, &sb);
}

/* ---- Detached programs (std exec's Spawn, Alive, Kill, PollDetached,
   WaitDetached; runtime/v1/exec exec_spawn.go, exec_pty.go) ---- */

/* The fields of /proc/<pid>/stat this file reads: the state (field 3)
   and the start time in clock ticks after boot (field 22). false when the
   process has no entry or the start is no number (Go's execProcStat and
   ParseInt). */
static bool proc_stat(int64_t pid, char *state, int64_t *start) {
    char path[48] = "/proc/";
    int64_t k = 6 + decimal(path + 6, pid);
    __builtin_memcpy(path + k, "/stat", 6);
    int64_t fd = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)path, XE_O_RDONLY | XE_O_CLOEXEC, 0, 0);
    if (fd < 0) {
        return false;
    }
    char buf[1024];
    int64_t n = 0;
    for (;;) {
        int64_t r = sys(X_READ, fd, (int64_t)(uintptr_t)(buf + n), (int64_t)sizeof buf - n, 0, 0);
        if (r == -XE_EINTR) {
            continue;
        }
        if (r <= 0) {
            break;
        }
        n += r;
        if (n == (int64_t)sizeof buf) {
            break;
        }
    }
    xclose((int32_t)fd);
    int64_t i = n - 1;
    while (i >= 0 && buf[i] != ')') {
        i--;
    }
    if (i < 0) {
        return false;
    }
    /* Fields after the name, by white space (strings.Fields). */
    int64_t f = 0;
    *start = 0;
    bool number = true;
    for (int64_t j = i + 1; j < n;) {
        while (j < n && (buf[j] == ' ' || buf[j] == '\n' || buf[j] == '\t')) {
            j++;
        }
        if (j >= n) {
            break;
        }
        int64_t s = j;
        while (j < n && buf[j] != ' ' && buf[j] != '\n' && buf[j] != '\t') {
            j++;
        }
        if (f == 0) {
            *state = buf[s];
        } else if (f == 19) {
            int64_t v = 0;
            number = j > s;
            for (int64_t q = s; q < j; q++) {
                number = number && buf[q] >= '0' && buf[q] <= '9';
                v = v * 10 + (buf[q] - '0');
            }
            *start = v;
        }
        f++;
    }
    return f > 19 && number;
}

/* Go's execStartTime: the start time, 0 when the host gives none. */
static int64_t start_time(int64_t pid) {
    char st = 0;
    int64_t start = 0;
    return proc_stat(pid, &st, &start) ? start : 0;
}

/* Go's execRunning: the process exists, has not ended (Z, X) and started
   at start. */
static bool running(int64_t pid, int64_t start) {
    char st = 0;
    int64_t s = 0;
    return proc_stat(pid, &st, &s) && st != 'Z' && st != 'X' && s == start;
}

/* The programs this process spawned, and their ends once a wait took
   them: Go's detachedRegistry. Go's reaper goroutine waits for each at
   once; here the wait is taken at each Alive, Kill, Poll, Wait and Spawn
   (sweep), so a program that ended stays a zombie only until the next of
   them, and its status is kept for Poll and Wait. A stdin writer (helper)
   is swept too and kept for nothing. Full, an entry whose end was taken
   longest ago makes room (Go keeps maxCompletedDetached). */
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
        int64_t r;
        do {
            r = sys(X_WAIT4, c->pid, (int64_t)(uintptr_t)&st, XE_WNOHANG, 0, 0);
        } while (r == -XE_EINTR);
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

/* The entry of the spawned program pid that started at start, copied
   into *out. */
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

/* std exec's Spawn on the host (runtime/v1/exec ExecSpawn, its Go twin
   ExecHostSpawn). The request is six fields, the sinks of standard output
   and standard error (each its kind: 0 Inherit, 1 Discard, 2 ToFile, 3
   ToCaller, 4 ToStdout; its path; "1" to append), then ergo_exec_run's.
   It gives the program's pid and start time, or a failure's kind in Go's
   order: ExecCommand's (1, 2, 3), then each sink in turn (5: a file that
   would not open, errnum its errno; 6: ToCaller; 7: ToStdout for standard
   output; which is the sink, 0 or 1), then the start's errno (4). The
   program starts a session of its own; standard input, when given, is
   written by a helper process that dies with this one (Go's goroutine). */
static ErgoExecSpawn spawn_fail(int64_t kind, int64_t e, int64_t which) {
    ErgoExecSpawn r = {0, 0, kind, e, which};
    return r;
}

static int64_t open_text(const uint8_t *p, int64_t n, int64_t flags, int64_t mode) {
    char path[XE_PATH_MAX];
    if (has_nul(p, n)) {
        return -XE_EINVAL;
    }
    if (n >= XE_PATH_MAX) {
        return -36; /* ENAMETOOLONG */
    }
    if (n > 0) {
        __builtin_memcpy(path, p, (size_t)n);
    }
    path[n] = 0;
    int64_t fd;
    do {
        fd = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)path, flags | XE_O_CLOEXEC, mode, 0);
    } while (fd == -XE_EINTR);
    return fd;
}

ErgoExecSpawn ergo_exec_spawn(const uint8_t *p, int64_t n) {
    const uint8_t *sf[6];
    int64_t sn[6], at = 0;
    for (int64_t i = 0; i < 6; i++) {
        if (!field(p, n, &at, &sf[i], &sn[i])) {
            return spawn_fail(4, XE_EINVAL, 0);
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
            int64_t flags = 1 /* O_WRONLY */;
            if (kind == 2) {
                flags |= 0100 /* O_CREAT */ | (sn[3 * i + 2] == 1 && sf[3 * i + 2][0] == '1' ? 02000 /* O_APPEND */ : 01000 /* O_TRUNC */);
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
            fail = spawn_fail(4, XE_EINVAL, i);
        }
    }
    int32_t inp[2] = {-1, -1}, rep[2] = {-1, -1};
    if (fail.kind == 0 && c.nul) {
        fail = spawn_fail(4, XE_EINVAL, 0);
    }
    if (fail.kind == 0) {
        e = c.inn > 0 ? sys(X_PIPE2, (int64_t)(uintptr_t)inp, XE_O_CLOEXEC, 0, 0, 0) : 0;
        if (e == 0 && c.inn == 0) {
            int64_t fd = open_text((const uint8_t *)"/dev/null", 9, XE_O_RDONLY, 0);
            e = fd < 0 ? fd : 0;
            inp[0] = (int32_t)fd;
        }
        e = e < 0 ? e : sys(X_PIPE2, (int64_t)(uintptr_t)rep, XE_O_CLOEXEC, 0, 0, 0);
        if (e < 0) {
            fail = spawn_fail(4, -e, 0);
        }
    }
    ErgoExecSpawn res = fail;
    if (fail.kind == 0) {
        int64_t pid = sys(X_CLONE, XE_SIGCHLD, 0, 0, 0, 0);
        if (pid == 0) {
            xclose(rep[0]);
            child_of(inp[0], fds[0], fds[1], rep[1], &c, NULL, true);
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
                    /* The input's writer: it dies with this process. */
                    int64_t w = sys(X_CLONE, XE_SIGCHLD, 0, 0, 0, 0);
                    if (w == 0) {
                        (void)sys(X_PRCTL, XE_PR_SET_PDEATHSIG, XE_SIGKILL, 0, 0, 0);
                        for (int64_t done = 0; done < c.inn;) {
                            int64_t r = sys(X_WRITE, inp[1], (int64_t)(uintptr_t)(c.input + done), c.inn - done, 0, 0);
                            if (r == -XE_EINTR) {
                                continue;
                            }
                            if (r <= 0) {
                                break;
                            }
                            done += r;
                        }
                        for (;;) {
                            (void)sys(X_EXIT_GROUP, 0, 0, 0, 0, 0);
                        }
                    }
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

/* std exec's Alive (runtime/v1/exec ExecAlive). */
int64_t ergo_exec_alive(int64_t pid, int64_t start) {
    if (pid <= 0) {
        return 0; /* no Spawn gives one; -1 and 0 would name groups */
    }
    sweep();
    return running(pid, start) ? 1 : 0;
}

static bool group_left(int64_t pid, int64_t start) {
    sweep();
    return sys(X_KILL, -pid, 0, 0, 0, 0) == 0 || running(pid, start);
}

/* std exec's Kill (runtime/v1/exec ExecKill): SIGTERM to the program's
   group and up to grace (nanoseconds) for its end, pausing 50 us,
   doubling to 10 ms (Go's execSpawnPoll); then SIGKILL to the group and
   the program, the group's end awaited, and the program's, each bounded
   by execReapWait. With one task the call has no stop. */
void ergo_exec_kill(int64_t pid, int64_t start, int64_t grace) {
    sweep();
    if (pid <= 0 || !running(pid, start)) {
        return;
    }
    int64_t group = pid; /* Spawn's setsid made the program its group's leader */
    if (grace > 0) {
        (void)sys(X_KILL, -group, 15 /* SIGTERM */, 0, 0, 0);
        int64_t deadline = now_ns() + grace;
        for (int64_t pause = 50000; group_left(pid, start); pause = pause * 2 > 10000000 ? 10000000 : pause * 2) {
            int64_t left = deadline - now_ns();
            if (left <= 0) {
                break;
            }
            pause_ns(pause < left ? pause : left);
        }
    }
    (void)sys(X_KILL, -group, XE_SIGKILL, 0, 0, 0);
    if (running(pid, start)) {
        (void)sys(X_KILL, pid, XE_SIGKILL, 0, 0, 0);
    }
    int64_t deadline = now_ns() + reap_wait;
    int64_t pause = 20000;
    while (group_left(pid, start) && now_ns() < deadline) {
        pause_ns(pause);
        pause = pause * 2 > 2000000 ? 2000000 : pause * 2;
    }
}

/* A detached program's outcome (runtime/v1/exec ExecPollDetached and
   ExecWaitDetached; the Go twins ExecHostPollDetached and
   ExecHostWaitDetached): kind 0 running, 1 exited (status, signal), 2
   unavailable (notChild, reason). */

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

/* Go's tryReapChildIfMatch: pid's end when it is a child of this process
   that ended (and, for a start not 0, started at start or has no start
   left), taken and kept. */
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
    int64_t r;
    if (wait) {
        ergo_stdout_flush();
    }
    do {
        r = sys(X_WAIT4, pid, (int64_t)(uintptr_t)&st, wait ? 0 : XE_WNOHANG, 0, 0);
    } while (r == -XE_EINTR);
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
    /* Not this process's child: its pidfd tells its end. */
    ergo_stdout_flush();
    int64_t pidfd = sys(X_PIDFD_OPEN, pid, 0, 0, 0, 0);
    if (pidfd >= 0) {
        if (start != 0 && !running(pid, start)) {
            xclose((int32_t)pidfd);
            if (try_reap(pid, start, false, &st, &sg)) {
                return outcome(1, st, sg, false, "");
            }
            return outcome(2, 0, 0, true, gone_outside);
        }
        for (;;) {
            XPoll f = {(int32_t)pidfd, XE_POLLIN, 0};
            int64_t r = sys(X_PPOLL, (int64_t)(uintptr_t)&f, 1, 0, 0, 8);
            if (r != -XE_EINTR) {
                break;
            }
        }
        xclose((int32_t)pidfd);
    } else if (pidfd == -3 /* ESRCH */) {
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

/* std exec's Replace (runtime/v1/exec ExecReplace, its Go twin
   ExecHostReplace): this process becomes the program of ergo_exec_run's
   request (its standard input field unused). Standard output is flushed
   first, as an exit does. It returns only with a failure: ExecCommand's
   kind (1, 2, 3), 5 for the working directory that could not be read, 6
   for the directory that could not be entered, or 4 for the execve's
   errno, after which the working directory is set back. */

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
        int64_t g = sys(X_GETCWD, (int64_t)(uintptr_t)back, XE_PATH_MAX, 0, 0, 0);
        if (g < 0) {
            ergo_rc_drop(c.block, NULL);
            r.kind = 5;
            r.errnum = -g;
            return r;
        }
        int64_t d = sys(X_CHDIR, (int64_t)(uintptr_t)c.dir, 0, 0, 0, 0);
        if (d < 0) {
            ergo_rc_drop(c.block, NULL);
            r.kind = 6;
            r.errnum = -d;
            return r;
        }
    }
    ergo_stdout_flush();
    if (!c.nul) {
        child_wrapper_hook(&c);
    }
    e = c.nul ? -XE_EINVAL : sys(X_EXECVE, (int64_t)(uintptr_t)c.prog, (int64_t)(uintptr_t)c.argv, (int64_t)(uintptr_t)c.envp, 0, 0);
    if (c.dir[0] != 0) {
        (void)sys(X_CHDIR, (int64_t)(uintptr_t)back, 0, 0, 0, 0);
    }
    ergo_rc_drop(c.block, NULL);
    r.kind = 4;
    r.errnum = -e;
    return r;
}

/* ---- Started programs (std exec's Start, StartIn, StartInteractive,
   StartInteractiveIn and Script's replay; runtime/v1/exec exec_start.go's
   Running, its Go twins ExecHostStart, ExecHostRunningNext,
   ExecHostRunningUnread, ExecHostRunningWriteStdin,
   ExecHostRunningCloseStdin and ExecHostReplay; Pid, Wait, Stop and Close
   bind Running's own methods) ----

   A Running is a handle (the t row kind running) whose cell holds the
   program: its pid and start time, the group it leads (setpgid(0, 0)),
   a pidfd that tells its end, the read ends of the streams whose sink is
   ToCaller, the write end of an interactive program's standard input,
   the chunks Lines put back (a replay's recorded chunks too), the
   command's grace and, once it is done, its status.

   Go reads the ToCaller streams on goroutines into a buffer the caller
   drains; here the caller's next reads them on demand: one read of at
   most 32 KiB from the first stream ready (standard output first), a
   chunk with no bytes at each stream's end, none once both ended. Wait
   (and the release) reads what the caller did not, and drops it, as
   Go's finish drops the chunks still buffered; so a program never waits
   on a full pipe the caller stopped reading, where Go's would once its
   64 chunks are buffered (Go is the floor). The end of a program that
   still runs is Go's: SIGTERM to the group when the grace is above 0,
   the grace, then SIGKILL; then finish as ergo_exec_run does: the
   streams read to their end for at most execWaitDelay, SIGKILL to what
   is left of the group, the leader reaped and the group awaited. A
   program's standard input text (not interactive) is written by a helper
   process, as Spawn's is, which dies with this process. */

enum { XR_CHUNK = 32 << 10, XR_CHUNKS = 64 };

typedef struct {
    ErgoStr text;
    bool stderr_;
} XChunk;

typedef struct ErgoExecRunning {
    ErgoDropFn drop;
    int64_t pid, start, grace, status, writer;
    int32_t fd[2]; /* stdout's, stderr's ToCaller read ends; -1 none or ended */
    int32_t in;    /* an interactive program's standard input; -1 none */
    int32_t pidfd;
    bool caller, exited, done, replay;
    ErgoStr name;
    XChunk *back; /* put back (a replay's chunks), from at to n */
    int64_t at, n, cap;
    XWait wait;      /* the ToCaller streams a fiber waits for in next */
    int64_t reading; /* the fibers parked there */
} ErgoExecRunning;

typedef ErgoExecRunning XRun;

static _Noreturn void run_oom(void) {
    static const char msg[] = "fatal error: out of memory\n";
    (void)sys(X_WRITE, 2, (int64_t)(uintptr_t)msg, (int64_t)sizeof msg - 1, 0, 0);
    for (;;) {
        (void)sys(X_EXIT_GROUP, 2, 0, 0, 0, 0);
    }
}

/* Drops s: every text here is a block of its own, the empty one too
   (ergo_host_text). */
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
    wait_init(&r->wait);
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
        XPoll fds[3];
        int64_t nf = 0, ip = -1, io[2] = {-1, -1};
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                io[s] = nf;
                fds[nf].fd = r->fd[s];
                fds[nf].events = XE_POLLIN;
                fds[nf++].revents = 0;
            }
        }
        if (r->pidfd >= 0) {
            ip = nf;
            fds[nf].fd = r->pidfd;
            fds[nf].events = XE_POLLIN;
            fds[nf++].revents = 0;
        }
        if (ip < 0) {
            /* No pidfd (a kernel before 5.3): the leader's end is the reap. */
            r->exited = true;
            return true;
        }
        XTime t = {0, 0};
        XTime *tp = NULL;
        if (deadline != INT64_MAX) {
            int64_t left = deadline - now_ns();
            if (left < 0) {
                left = 0;
            }
            t.sec = left / 1000000000;
            t.nsec = left % 1000000000;
            tp = &t;
        }
        if (ns != 0) {
            ergo_stdout_flush();
        }
        int64_t got = sys(X_PPOLL, (int64_t)(uintptr_t)fds, nf, (int64_t)(uintptr_t)tp, 0, 8);
        if (got == -XE_EINTR) {
            continue;
        }
        if (fds[ip].revents != 0) {
            r->exited = true;
            return true;
        }
        for (int64_t s = 0; s < 2; s++) {
            if (io[s] >= 0 && fds[io[s]].revents != 0) {
                uint8_t buf[4096];
                int64_t k = sys(X_READ, r->fd[s], (int64_t)(uintptr_t)buf, (int64_t)sizeof buf, 0, 0);
                if (k == 0 || (k < 0 && k != -XE_EINTR && k != -XE_EAGAIN)) {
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
    XPoll f = {r->pidfd, XE_POLLIN, 0};
    int64_t got;
    do {
        XTime zero = {0, 0};
        got = sys(X_PPOLL, (int64_t)(uintptr_t)&f, 1, (int64_t)(uintptr_t)&zero, 0, 8);
    } while (got == -XE_EINTR);
    r->exited = got > 0;
    return r->exited;
}

/* Reads what the ToCaller streams hold now into back, each read one chunk
   and each stream's end an empty one, as ergo_exec_running_next gives
   them, up to Go's execChunkBuffer (64) of them: a program that writes
   more waits for its reader. */
static void run_fill(XRun *r) {
    if (r->reading > 0) {
        return; /* a parked reader takes them: its wait would miss them */
    }
    while (r->n - r->at < XR_CHUNKS) {
        XPoll fds[2];
        int64_t nf = 0, io[2] = {-1, -1};
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                io[s] = nf;
                fds[nf].fd = r->fd[s];
                fds[nf].events = XE_POLLIN;
                fds[nf++].revents = 0;
            }
        }
        if (nf == 0) {
            return;
        }
        XTime zero = {0, 0};
        int64_t got = sys(X_PPOLL, (int64_t)(uintptr_t)fds, nf, (int64_t)(uintptr_t)&zero, 0, 8);
        if (got == -XE_EINTR) {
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
                k = sys(X_READ, r->fd[s], (int64_t)(uintptr_t)buf, XR_CHUNK, 0, 0);
            } while (k == -XE_EINTR);
            XChunk c = {ergo_host_text(buf, k > 0 ? k : 0), s == 1};
            ergo_rc_drop(buf, NULL);
            back_push(r, c);
            if (k <= 0) {
                wait_forget(&r->wait, r->fd[s]);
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
   parks the fiber on the pidfd itself. */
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
    if (r->reading > 0) {
        wait_until(&r->wait, 1); /* a parked reader gets none (Go's drop) */
    }
    int64_t deadline = now_ns() + wait_delay;
    while (r->fd[0] >= 0 || r->fd[1] >= 0) {
        XPoll fds[2];
        int64_t nf = 0, io[2] = {-1, -1};
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                io[s] = nf;
                fds[nf].fd = r->fd[s];
                fds[nf].events = XE_POLLIN;
                fds[nf++].revents = 0;
            }
        }
        int64_t left = deadline - now_ns();
        if (left <= 0) {
            break;
        }
        XTime t = {left / 1000000000, left % 1000000000};
        int64_t got = sys(X_PPOLL, (int64_t)(uintptr_t)fds, nf, (int64_t)(uintptr_t)&t, 0, 8);
        if (got == -XE_EINTR) {
            continue;
        }
        if (got == 0) {
            break;
        }
        for (int64_t s = 0; s < 2; s++) {
            if (io[s] >= 0 && fds[io[s]].revents != 0) {
                uint8_t buf[4096];
                int64_t k = sys(X_READ, r->fd[s], (int64_t)(uintptr_t)buf, (int64_t)sizeof buf, 0, 0);
                if (k == 0 || (k < 0 && k != -XE_EINTR && k != -XE_EAGAIN)) {
                    xclose(r->fd[s]);
                    r->fd[s] = -1;
                }
            }
        }
    }
    (void)sys(X_KILL, -r->pid, XE_SIGKILL, 0, 0, 0); /* what is left of the group */
    for (int64_t s = 0; s < 2; s++) {
        xclose(r->fd[s]);
        r->fd[s] = -1;
    }
    r->status = reap(r->pid);
    await_group_end(r->pid);
    xclose(r->pidfd);
    r->pidfd = -1;
    if (r->writer > 0) {
        (void)sys(X_KILL, r->writer, XE_SIGKILL, 0, 0, 0);
        (void)reap(r->writer);
        r->writer = -1;
    }
    if (r->reading == 0) {
        wait_end(&r->wait);
    }
}

/* Go's end: a program that still runs gets SIGTERM and the grace when
   the grace is above 0, then SIGKILL, and its end is awaited. */
static void run_end(XRun *r) {
    if (run_ended(r)) {
        return;
    }
    if (r->grace > 0) {
        (void)sys(X_KILL, -r->pid, 15 /* SIGTERM */, 0, 0, 0);
        if (run_await_exit(r, r->grace)) {
            return;
        }
    }
    (void)sys(X_KILL, -r->pid, XE_SIGKILL, 0, 0, 0);
    (void)run_await_exit(r, -1);
}

void ergo_exec_running_drop_payload(void *h) {
    XRun *r = (XRun *)h;
    run_end(r);
    run_finish(r);
    wait_end(&r->wait);
    if (r->back != NULL) {
        ergo_rc_drop(r->back, NULL);
    }
    str_drop(r->name);
}

/* Starts the command of the request p (ergo_exec_spawn's: the two sinks,
   then ergo_exec_run's fields), in the sandbox of the folder root when rn
   is above 0, with an interactive standard input when interactive. The
   failure's kind is Spawn's (1, 2, 3 the command; 4 the start's errno; 5
   a sink's file, which the sink; 7 ToStdout for standard output) or 8 the
   sandbox's step: which its step times 256 plus its argument. */
/* req is a string by value: past the four argument registers its words
   take, System V passes it whole on the stack, as nb2's emitter does (a
   string that does not fit the registers left goes whole on the stack). */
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
            res.errnum = XE_EINVAL;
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
    char croot[XE_PATH_MAX];
    XSandbox sb = {NULL, 0, 0, false};
    if (rn > 0) {
        if (rn >= XE_PATH_MAX || has_nul(root, rn)) {
            ergo_rc_drop(c.block, NULL);
            res.kind = 8;
            res.which = SB_BIND * 256;
            res.errnum = XE_EINVAL;
            return res;
        }
        __builtin_memcpy(croot, root, (size_t)rn);
        croot[rn] = 0;
        if (c.dir[0] == 0) {
            __builtin_memcpy(c.dir, croot, (size_t)rn + 1);
        }
        sb.root = croot;
        sb.uid = sys(X_GETUID, 0, 0, 0, 0, 0);
        sb.gid = sys(X_GETGID, 0, 0, 0, 0, 0);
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
            int64_t flags = 1 /* O_WRONLY */ | XE_O_CLOEXEC;
            if (kind == 2) {
                flags |= 0100 /* O_CREAT */ | (sn[3 * i + 2] == 1 && sf[3 * i + 2][0] == '1' ? 02000 /* O_APPEND */ : 01000 /* O_TRUNC */);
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
            int64_t pe = sys(X_PIPE2, (int64_t)(uintptr_t)pp, XE_O_CLOEXEC, 0, 0, 0);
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
            res.errnum = XE_EINVAL;
            failed = true;
        }
    }
    int32_t inp[2] = {-1, -1}, rep[2] = {-1, -1};
    if (!failed && c.nul) {
        res.kind = 4;
        res.errnum = XE_EINVAL;
        failed = true;
    }
    if (!failed) {
        if (interactive || c.inn > 0) {
            e = sys(X_PIPE2, (int64_t)(uintptr_t)inp, XE_O_CLOEXEC, 0, 0, 0);
        } else {
            int64_t fd = open_text((const uint8_t *)"/dev/null", 9, XE_O_RDONLY, 0);
            e = fd < 0 ? fd : 0;
            inp[0] = (int32_t)fd;
        }
        e = e < 0 ? e : sys(X_PIPE2, (int64_t)(uintptr_t)rep, XE_O_CLOEXEC, 0, 0, 0);
        if (e < 0) {
            res.kind = 4;
            res.errnum = -e;
            failed = true;
        }
    }
    if (!failed) {
        ergo_stdout_flush(); /* the program starts after what was printed */
        int64_t pid = clone_child(rn > 0 ? &sb : NULL);
        if (pid == 0) {
            xclose(rep[0]);
            child(inp[0], fds[0], fds[1], rep[1], &c, rn > 0 ? &sb : NULL);
        }
        xclose(rep[1]);
        rep[1] = -1;
        if (pid < 0) {
            res.kind = rn > 0 ? 8 : 4;
            res.which = rn > 0 ? SB_START * 256 : 0;
            res.errnum = -pid;
        } else {
            XReport rp = {0, 0, 0};
            int64_t got = read_report(rep[0], &rp);
            if (got == (int64_t)sizeof rp) {
                (void)reap(pid);
                if (rp.step != 0) {
                    res.kind = 8;
                    res.which = rp.step * 256 + rp.arg;
                } else {
                    res.kind = 4;
                }
                res.errnum = rp.code;
            } else {
                r->pid = pid;
                r->start = start_time(pid);
                r->pidfd = (int32_t)sys(X_PIDFD_OPEN, pid, 0, 0, 0, 0);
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
                    /* The input's writer: it dies with this process. */
                    int64_t w = sys(X_CLONE, XE_SIGCHLD, 0, 0, 0, 0);
                    if (w == 0) {
                        (void)sys(X_PRCTL, XE_PR_SET_PDEATHSIG, XE_SIGKILL, 0, 0, 0);
                        for (int64_t done = 0; done < c.inn;) {
                            int64_t wr = sys(X_WRITE, inp[1], (int64_t)(uintptr_t)(c.input + done), c.inn - done, 0, 0);
                            if (wr == -XE_EINTR) {
                                continue;
                            }
                            if (wr <= 0) {
                                break;
                            }
                            done += wr;
                        }
                        for (;;) {
                            (void)sys(X_EXIT_GROUP, 0, 0, 0, 0, 0);
                        }
                    }
                    r->writer = w;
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

/* The child's half of a start on a terminal (ergo_exec_spawn_pty), as
   Go's forkExec runs SysProcAttr{Setsid, Setctty, Ctty: 0}: a session of
   its own, the slave on descriptors 0, 1 and 2, the slave (descriptor 0)
   made its controlling terminal, the directory, then the execve. Any
   failure goes to the parent on report. */
static _Noreturn void pty_child_of(int32_t slave, int32_t rep, const XCmd *c) {
    uint64_t none = 0;
    int64_t e = sys(X_RT_SIGPROCMASK, XE_SIG_SETMASK, (int64_t)(uintptr_t)&none, 0, 8, 0);
    if (e == 0) {
        e = sys(X_SETSID, 0, 0, 0, 0, 0);
        e = e < 0 ? e : 0;
    }
    if (e == 0) {
        e = onto(slave, 0);
        e = e < 0 ? e : onto(slave, 1);
        e = e < 0 ? e : onto(slave, 2);
    }
    if (e == 0) {
        e = sys(X_IOCTL, 0, 0x540E /* TIOCSCTTY */, 0, 0, 0);
        e = e < 0 ? e : 0;
    }
    if (e == 0 && c->dir[0] != 0) {
        e = sys(X_CHDIR, (int64_t)(uintptr_t)c->dir, 0, 0, 0, 0);
    }
    if (e == 0) {
        child_wrapper_hook(c);
        e = sys(X_EXECVE, (int64_t)(uintptr_t)c->prog, (int64_t)(uintptr_t)c->argv, (int64_t)(uintptr_t)c->envp, 0, 0);
    }
    report(rep, e, 0, 0);
}

/* What ergo_exec_spawn_pty gives: the Running, and the failure's kind and
   errno (0 and 0 when it started). */
typedef struct {
    void *h;
    int64_t kind, errnum;
} ErgoExecPtyStart;
ErgoExecPtyStart ergo_exec_spawn_pty(int64_t pty_fd, const uint8_t *path, int64_t pn, int64_t grace, ErgoStr req);

/* std exec's start on a terminal (runtime/v1/exec ExecHostPTYStart, its
   Go twin): the command of the request req (hostRequest's fields, no
   sinks) started as a session leader whose standard streams are the slave
   at path (opened O_RDWR | O_NOCTTY in the parent, as Go's
   acquireSlaveForSpawn opens it) and whose controlling terminal it is.
   The checks run in Go's order: the request (kind 1, 2, 3 or 4 as
   ergo_exec_start's), a closed master (pty_fd < 0: kind 4, EBADF), the
   slave's open (kind 4, its errno), the start (kind 4, its errno). The
   Running has no ToCaller stream (the program writes to the terminal),
   ends its group by grace as ergo_exec_start's does, and on a failure is
   a closed replay, as Go's ExecReplay(nil, 0, false). req is a string by
   value: with the result's pointer, the five words before it take the
   argument registers it would need, so System V passes it whole on the
   stack, as nb2's emitter does. */
ErgoExecPtyStart ergo_exec_spawn_pty(int64_t pty_fd, const uint8_t *path, int64_t pn, int64_t grace, ErgoStr req) {
    ErgoExecPtyStart res = {NULL, 0, 0};
    XRun *r = run_new();
    r->done = true; /* a closed cell until the program starts */
    r->exited = true;
    r->replay = true;
    res.h = r;
    XCmd c;
    int64_t e = 0;
    int64_t k = decode(req.ptr, req.len, 0, &c, &e);
    if (k != 0) {
        res.kind = k;
        res.errnum = e;
        return res;
    }
    int64_t slave = -XE_EBADF;
    if (pty_fd < 0) {
        res.kind = 4;
        res.errnum = XE_EBADF;
    } else if (c.nul || c.inn > 0) {
        res.kind = 4;
        res.errnum = XE_EINVAL;
    } else {
        slave = pn > 0 ? open_text(path, pn, XE_O_RDWR | XE_O_NOCTTY, 0) : -XE_ENOENT;
        if (slave < 0) {
            res.kind = 4;
            res.errnum = -slave;
        }
    }
    int32_t rep[2] = {-1, -1};
    if (res.kind == 0) {
        e = sys(X_PIPE2, (int64_t)(uintptr_t)rep, XE_O_CLOEXEC, 0, 0, 0);
        if (e < 0) {
            res.kind = 4;
            res.errnum = -e;
        }
    }
    if (res.kind == 0) {
        ergo_stdout_flush(); /* the program starts after what was printed */
        int64_t pid = sys(X_CLONE, XE_SIGCHLD, 0, 0, 0, 0);
        if (pid == 0) {
            xclose(rep[0]);
            pty_child_of((int32_t)slave, rep[1], &c);
        }
        xclose(rep[1]);
        rep[1] = -1;
        if (pid < 0) {
            res.kind = 4;
            res.errnum = -pid;
        } else {
            XReport rp = {0, 0, 0};
            if (read_report(rep[0], &rp) == (int64_t)sizeof rp) {
                (void)reap(pid);
                res.kind = 4;
                res.errnum = rp.code;
            } else {
                r->pid = pid;
                r->start = start_time(pid);
                r->pidfd = (int32_t)sys(X_PIDFD_OPEN, pid, 0, 0, 0, 0);
                r->grace = grace;
                r->caller = false;
                r->exited = r->done = r->replay = false;
                str_drop(r->name);
                r->name = ergo_host_text(c.name, c.nn);
            }
        }
    }
    xclose(rep[0]);
    xclose(rep[1]);
    if (slave >= 0) {
        xclose((int32_t)slave); /* the program holds its own copies */
    }
    if (c.block != NULL) {
        ergo_rc_drop(c.block, NULL);
    }
    return res;
}

/* Script's replay (ExecReplay): a Running whose program ended with
   status; its chunks are texts (each from standard error when its errs
   word is not 0) when caller, none otherwise. */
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

/* Parks the running fiber until next has something to give: a ready
   stream, a chunk put back, or the end. Another fiber may take the
   chunk, or finish r, while it is parked, so each wake looks again. A
   stop ends the task here: r, its program and its unread bytes stay the
   owner's (Go's next). With no fiber it returns at once, and next waits
   on the thread. */
static void run_park_next(XRun *r) {
    while (!r->done && r->caller && r->at == r->n && (r->fd[0] >= 0 || r->fd[1] >= 0)) {
        XPoll fds[2];
        int64_t nf = 0;
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                fds[nf].fd = r->fd[s];
                fds[nf].events = XE_POLLIN;
                fds[nf++].revents = 0;
            }
        }
        ergo_stdout_flush();
        r->reading++;
        int64_t how = wait_park(&r->wait, fds, nf, 0);
        r->reading--;
        if (how == XW_STOPPED && ergo_unwind_stop != NULL) {
            ergo_unwind_stop(); /* returns when no boundary is open */
        }
        if (how != XW_WOKE) {
            return;
        }
        XTime zero = {0, 0};
        if (!r->done && sys(X_PPOLL, (int64_t)(uintptr_t)fds, nf, (int64_t)(uintptr_t)&zero, 0, 8) > 0) {
            return;
        }
    }
}

/* The next chunk of the ToCaller streams: one put back first, then one
   read; ok false once both streams ended, after Wait, Stop or Close, or
   when no stream's sink is ToCaller. */
ErgoExecNext ergo_exec_running_next(void *h) {
    XRun *r = (XRun *)h;
    run_park_next(r);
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
        XPoll fds[2];
        int64_t nf = 0, io[2] = {-1, -1};
        for (int64_t s = 0; s < 2; s++) {
            if (r->fd[s] >= 0) {
                io[s] = nf;
                fds[nf].fd = r->fd[s];
                fds[nf].events = XE_POLLIN;
                fds[nf++].revents = 0;
            }
        }
        ergo_stdout_flush();
        int64_t got = sys(X_PPOLL, (int64_t)(uintptr_t)fds, nf, 0, 0, 8);
        if (got == -XE_EINTR || got == 0) {
            continue;
        }
        for (int64_t s = 0; s < 2; s++) {
            if (io[s] < 0 || fds[io[s]].revents == 0) {
                continue;
            }
            uint8_t *buf = ergo_host_block(XR_CHUNK);
            int64_t k;
            do {
                k = sys(X_READ, r->fd[s], (int64_t)(uintptr_t)buf, XR_CHUNK, 0, 0);
            } while (k == -XE_EINTR);
            res.stderr_ = s == 1;
            res.ok = true;
            if (k > 0) {
                str_drop(res.text);
                res.text = ergo_host_text(buf, k);
            } else {
                wait_forget(&r->wait, r->fd[s]);
                xclose(r->fd[s]); /* the end, or a failure Go's read ends at too */
                r->fd[s] = -1;
            }
            ergo_rc_drop(buf, NULL);
            return res;
        }
    }
    return res;
}

/* The view of the Running h its Lines and Chunks keep: h itself, one
   more reference. */
void *ergo_exec_running_reader(void *h) { return ergo_rc_dup(h); }

/* Puts the chunk text (stderr: from standard error) back before every
   chunk not given yet: Lines's rest after a break. */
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

/* Wait: the program's end, its unread bytes dropped, then finish. */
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

/* Close: the release; a program that still runs is ended by the grace
   rule, then finished. A second Close does nothing. */
void ergo_exec_running_close(void *h) {
    XRun *r = (XRun *)h;
    run_end(r);
    run_finish(r);
}

/* Stop: Close, then the status. */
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

/* WriteStdin: data written whole to the interactive standard input:
   kind 0, 1 when there is none (or it closed), 2 with the write's
   errno. SIGPIPE from a program that stopped reading is blocked while
   it writes, then taken, as in ergo_exec_run. */
ErgoExecStdin ergo_exec_running_write_stdin(void *h, const uint8_t *p, int64_t n) {
    XRun *r = (XRun *)h;
    if (r->in < 0) {
        return stdin_result(r, 1, 0);
    }
    uint64_t pipe_sig = (uint64_t)1 << (XE_SIGPIPE - 1), old_mask = 0;
    (void)sys(X_RT_SIGPROCMASK, XE_SIG_BLOCK, (int64_t)(uintptr_t)&pipe_sig, (int64_t)(uintptr_t)&old_mask, 8, 0);
    int64_t e = 0;
    for (int64_t done = 0; done < n;) {
        int64_t w = sys(X_WRITE, r->in, (int64_t)(uintptr_t)(p + done), n - done, 0, 0);
        if (w == -XE_EINTR) {
            continue;
        }
        if (w < 0) {
            e = -w;
            break;
        }
        done += w;
    }
    XTime zero = {0, 0};
    while (sys(X_RT_SIGTIMEDWAIT, (int64_t)(uintptr_t)&pipe_sig, 0, (int64_t)(uintptr_t)&zero, 8, 0) == XE_SIGPIPE) {
    }
    (void)sys(X_RT_SIGPROCMASK, XE_SIG_SETMASK, (int64_t)(uintptr_t)&old_mask, 0, 8, 0);
    return stdin_result(r, e == 0 ? 0 : 2, e);
}

/* CloseStdin: the interactive standard input closed (EOF to the
   program): kind 0, or 1 when there is none open. */
ErgoExecStdin ergo_exec_running_close_stdin(void *h) {
    XRun *r = (XRun *)h;
    if (r->in < 0) {
        return stdin_result(r, 1, 0);
    }
    int64_t e = sys(X_CLOSE, r->in, 0, 0, 0, 0);
    r->in = -1;
    return stdin_result(r, e < 0 && e != -XE_EINTR ? 2 : 0, e < 0 ? -e : 0);
}

/* ---- Freestanding PTY and raw-descriptor primitives (std exec's PTY/Pipe) ---- */

typedef struct {
    uint16_t row, col, xpixel, ypixel;
} XWinsize;

/* Allocates a Linux pseudo-terminal master via /dev/ptmx (O_RDWR | O_NOCTTY |
   O_CLOEXEC), unlocks its slave (TIOCSPTLCK), reads its PTY index (TIOCGPTN),
   and writes "/dev/pts/<n>" into slave_path (NUL-terminated). Returns 0 or a
   positive errno. */
int64_t ergo_exec_pty_open(int64_t *master_fd, char *slave_path, int64_t slave_cap) {
    if (master_fd == NULL || slave_path == NULL || slave_cap <= 0) {
        return XE_EINVAL;
    }
    *master_fd = -1;
    slave_path[0] = 0;
    int64_t mfd;
    do {
        mfd = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)"/dev/ptmx", XE_O_RDWR | XE_O_NOCTTY | XE_O_CLOEXEC, 0, 0);
    } while (mfd == -XE_EINTR);
    if (mfd < 0) {
        return -mfd;
    }
    uint32_t unlock = 0;
    int64_t r;
    do {
        r = sys(X_IOCTL, mfd, (int64_t)XE_TIOCSPTLCK, (int64_t)(uintptr_t)&unlock, 0, 0);
    } while (r == -XE_EINTR);
    if (r < 0) {
        xclose((int32_t)mfd);
        return -r;
    }
    uint32_t ptn = 0;
    do {
        r = sys(X_IOCTL, mfd, (int64_t)XE_TIOCGPTN, (int64_t)(uintptr_t)&ptn, 0, 0);
    } while (r == -XE_EINTR);
    if (r < 0) {
        xclose((int32_t)mfd);
        return -r;
    }
    char num[24];
    int64_t dn = decimal(num, (int64_t)ptn);
    if (9 + dn + 1 > slave_cap) {
        xclose((int32_t)mfd);
        return XE_ERANGE;
    }
    __builtin_memcpy(slave_path, "/dev/pts/", 9);
    __builtin_memcpy(slave_path + 9, num, (size_t)dn);
    slave_path[9 + dn] = 0;
    *master_fd = mfd;
    return 0;
}

/* Reads the terminal window size via TIOCGWINSZ. Returns 0 or positive errno. */
int64_t ergo_exec_pty_size(int64_t fd, int64_t *rows, int64_t *cols, int64_t *xpixels, int64_t *ypixels) {
    if (fd < 0) {
        return XE_EBADF;
    }
    XWinsize ws = {0, 0, 0, 0};
    int64_t r;
    do {
        r = sys(X_IOCTL, fd, XE_TIOCGWINSZ, (int64_t)(uintptr_t)&ws, 0, 0);
    } while (r == -XE_EINTR);
    if (r < 0) {
        return -r;
    }
    if (rows != NULL) {
        *rows = (int64_t)ws.row;
    }
    if (cols != NULL) {
        *cols = (int64_t)ws.col;
    }
    if (xpixels != NULL) {
        *xpixels = (int64_t)ws.xpixel;
    }
    if (ypixels != NULL) {
        *ypixels = (int64_t)ws.ypixel;
    }
    return 0;
}

/* Sets the terminal window size via TIOCSWINSZ after validating kernel uint16 bounds. */
int64_t ergo_exec_pty_resize(int64_t fd, int64_t rows, int64_t cols, int64_t xpixels, int64_t ypixels) {
    if (fd < 0) {
        return XE_EBADF;
    }
    if (rows <= 0 || cols <= 0 || rows > 65535 || cols > 65535 ||
        xpixels < 0 || ypixels < 0 || xpixels > 65535 || ypixels > 65535) {
        return XE_EINVAL;
    }
    XWinsize ws = {(uint16_t)rows, (uint16_t)cols, (uint16_t)xpixels, (uint16_t)ypixels};
    int64_t r;
    do {
        r = sys(X_IOCTL, fd, XE_TIOCSWINSZ, (int64_t)(uintptr_t)&ws, 0, 0);
    } while (r == -XE_EINTR);
    return r < 0 ? -r : 0;
}

/* Reads up to cap bytes from fd into buf, storing bytes read in *nread (0 on EOF). */
int64_t ergo_exec_fd_read(int64_t fd, uint8_t *buf, int64_t cap, int64_t *nread) {
    if (nread == NULL || cap < 0 || (cap > 0 && buf == NULL)) {
        if (nread != NULL) {
            *nread = 0;
        }
        return XE_EINVAL;
    }
    *nread = 0;
    if (fd < 0) {
        return XE_EBADF;
    }
    uint8_t dummy = 0;
    uintptr_t ptr = buf != NULL ? (uintptr_t)buf : (uintptr_t)&dummy;
    int64_t r;
    ergo_stdout_flush();
    do {
        r = sys(X_READ, fd, (int64_t)ptr, cap, 0, 0);
    } while (r == -XE_EINTR);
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
        return XE_EINVAL;
    }
    if (nwritten != NULL) {
        *nwritten = 0;
    }
    if (fd < 0) {
        return XE_EBADF;
    }
    uint64_t pipe_sig = (uint64_t)1 << (XE_SIGPIPE - 1), old_mask = 0;
    (void)sys(X_RT_SIGPROCMASK, XE_SIG_BLOCK, (int64_t)(uintptr_t)&pipe_sig, (int64_t)(uintptr_t)&old_mask, 8, 0);
    int64_t done = 0;
    int64_t err = 0;
    if (len == 0) {
        uint8_t dummy = 0;
        int64_t w;
        do {
            w = sys(X_WRITE, fd, (int64_t)(uintptr_t)&dummy, 0, 0, 0);
        } while (w == -XE_EINTR);
        if (w < 0) {
            err = -w;
        }
    } else {
        while (done < len) {
            int64_t w = sys(X_WRITE, fd, (int64_t)(uintptr_t)(buf + done), len - done, 0, 0);
            if (w == -XE_EINTR) {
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
    XTime zero = {0, 0};
    while (sys(X_RT_SIGTIMEDWAIT, (int64_t)(uintptr_t)&pipe_sig, 0, (int64_t)(uintptr_t)&zero, 8, 0) == XE_SIGPIPE) {
    }
    (void)sys(X_RT_SIGPROCMASK, XE_SIG_SETMASK, (int64_t)(uintptr_t)&old_mask, 0, 8, 0);
    if (nwritten != NULL) {
        *nwritten = done;
    }
    return err;
}

/* Duplicates fd with close-on-exec (F_DUPFD_CLOEXEC). */
int64_t ergo_exec_fd_dup(int64_t fd, int64_t *new_fd) {
    if (new_fd == NULL) {
        return XE_EINVAL;
    }
    *new_fd = -1;
    if (fd < 0) {
        return XE_EBADF;
    }
    int64_t r;
    do {
        r = sys(X_FCNTL, fd, XE_F_DUPFD_CLOEXEC, 0, 0, 0);
    } while (r == -XE_EINTR);
    if (r < 0) {
        return -r;
    }
    *new_fd = r;
    return 0;
}

/* Closes fd via raw close syscall. */
int64_t ergo_exec_fd_close(int64_t fd) {
    if (fd < 0) {
        return XE_EBADF;
    }
    int64_t r = sys(X_CLOSE, fd, 0, 0, 0, 0);
    if (r < 0 && r != -XE_EINTR) {
        return -r;
    }
    return 0;
}

/* The raw pipe system calls behind std/exec's Pipe native body. Go's
   syscall binding is the Ergo-side spelling on both routes: the Go route
   runs Go's syscall, and the native route runs these c rows. A NUL-led
   path selects one of the pipe operations: flags 1 opens a pipe pair with
   close-on-exec and packs the descriptors in perm's int result; flags 2
   validates and duplicates perm (reattach); flags 3 duplicates perm; flags
   4 closes perm. Any other path that holds a NUL is EINVAL and opens
   nothing, as Go refuses it; every other path is openat with the flags and
   mode. */

static bool pipe_tag(const uint8_t *p, int64_t n) {
    static const char tag[] = "\0ergo-exec-pipe";
    if (p == NULL || n != (int64_t)(sizeof(tag) - 1)) {
        return false;
    }
    for (int64_t i = 0; i < n; i++) {
        if (p[i] != (uint8_t)tag[i]) {
            return false;
        }
    }
    return true;
}

int64_t ergo_exec_pipe_sys_open(const uint8_t *p, int64_t n, int64_t flags, uint32_t perm) {
    if (pipe_tag(p, n)) {
        int64_t fd = (int64_t)perm;
        if (flags == 1) {
            int32_t fds[2];
            int64_t r;
            do {
                r = sys(X_PIPE2, (int64_t)(uintptr_t)fds, XE_O_CLOEXEC, 0, 0, 0);
            } while (r == -XE_EINTR);
            if (r < 0) {
                return r;
            }
            uint64_t packed = ((uint64_t)(uint32_t)fds[0] << 32) | (uint32_t)fds[1];
            return (int64_t)packed;
        }
        if (flags == 2 || flags == 3) {
            if (fd < 0) {
                return -XE_EBADF;
            }
            if (flags == 2) {
                int64_t fl = sys(X_FCNTL, fd, XE_F_GETFL, 0, 0, 0);
                if (fl < 0) {
                    return fl;
                }
                if ((fl & XE_O_PATH) != 0) {
                    return -XE_EINVAL;
                }
            }
            int64_t d;
            do {
                d = sys(X_FCNTL, fd, XE_F_DUPFD_CLOEXEC, 0, 0, 0);
            } while (d == -XE_EINTR);
            return d;
        }
        if (flags == 4) {
            if (fd < 0) {
                return -XE_EBADF;
            }
            int64_t r;
            do {
                r = sys(X_CLOSE, fd, 0, 0, 0, 0);
            } while (r == -XE_EINTR);
            return r < 0 ? r : 0;
        }
        return -XE_EINVAL;
    }
    if (p != NULL && has_nul(p, n)) {
        return -XE_EINVAL; /* Go's syscall.BytePtrFromString, before any length */
    }
    if (p == NULL || n <= 0 || n >= XE_PATH_MAX) {
        return -XE_ENAMETOOLONG;
    }
    char buf[XE_PATH_MAX];
    __builtin_memcpy(buf, p, (size_t)n);
    buf[n] = '\0';
    int64_t r;
    do {
        r = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)buf, flags, (int64_t)perm, 0);
    } while (r == -XE_EINTR);
    return r;
}

/* syscall.Read for the native route: the bytes read, or -errno. */
int64_t ergo_exec_pipe_sys_read(int64_t fd, uint8_t *p, int64_t len, int64_t cap) {
    (void)cap;
    if (len < 0 || (len > 0 && p == NULL)) {
        return -XE_EINVAL;
    }
    int64_t nread = 0;
    int64_t e = ergo_exec_fd_read(fd, p, len, &nread);
    return e != 0 ? -e : nread;
}

/* syscall.Write for the native route: the bytes written, or -errno. */
int64_t ergo_exec_pipe_sys_write(int64_t fd, const uint8_t *p, int64_t len, int64_t cap) {
    (void)cap;
    if (len < 0 || (len > 0 && p == NULL)) {
        return -XE_EINVAL;
    }
    int64_t nwritten = 0;
    int64_t e = ergo_exec_fd_write(fd, p, len, &nwritten);
    return e != 0 ? -e : nwritten;
}
