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
   leaves no zombie of the leader behind. With one task the call has no
   stop: the command's grace serves only a stop, so it is not here. */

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
    X_CLONE = 56, X_EXECVE = 59, X_WAIT4 = 61, X_KILL = 62, X_FCNTL = 72,
    X_SETPGID = 109, X_RT_SIGTIMEDWAIT = 128, X_CLOCK_GETTIME = 228,
    X_EXIT_GROUP = 231, X_OPENAT = 257, X_FACCESSAT = 269, X_PPOLL = 271,
    X_DUP3 = 292, X_PIPE2 = 293, X_PIDFD_OPEN = 434,
    X_GETCWD = 79, X_GETUID = 102, X_GETGID = 104, X_SETSID = 112, X_CAPSET = 126,
    X_PRCTL = 157, X_MOUNT = 165, X_MOUNT_SETATTR = 442
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    X_READ = 63, X_WRITE = 64, X_CLOSE = 57, X_RT_SIGPROCMASK = 135, X_CHDIR = 49,
    X_CLONE = 220, X_EXECVE = 221, X_WAIT4 = 260, X_KILL = 129, X_FCNTL = 25,
    X_SETPGID = 154, X_RT_SIGTIMEDWAIT = 137, X_CLOCK_GETTIME = 113,
    X_EXIT_GROUP = 94, X_OPENAT = 56, X_FACCESSAT = 48, X_PPOLL = 73,
    X_DUP3 = 24, X_PIPE2 = 59, X_PIDFD_OPEN = 434,
    X_GETCWD = 17, X_GETUID = 174, X_GETGID = 176, X_SETSID = 157, X_CAPSET = 91,
    X_PRCTL = 167, X_MOUNT = 40, X_MOUNT_SETATTR = 442
};
#else
#error "ergo_exec: direct system calls are Linux only; this target is not supported yet"
#endif

enum {
    XE_EINTR = 4, XE_EAGAIN = 11, XE_EINVAL = 22, XE_ENOENT = 2, XE_ENOTDIR = 20,
    XE_SIGCHLD = 17, XE_SIGKILL = 9, XE_SIGPIPE = 13,
    XE_O_CLOEXEC = 02000000, XE_O_RDONLY = 0, XE_O_NONBLOCK = 04000,
    XE_F_GETFL = 3, XE_F_SETFL = 4, XE_AT_FDCWD = -100, XE_X_OK = 1,
    XE_POLLIN = 1, XE_POLLOUT = 4, XE_POLLERR = 8, XE_POLLHUP = 16,
    XE_SIG_BLOCK = 0, XE_SIG_SETMASK = 2,
    XE_S_IFMT = 0170000, XE_S_IFDIR = 0040000, XE_S_IFREG = 0100000,
    XE_PATH_MAX = 4096, XE_WNOHANG = 1,
    XE_CLONE_NEWNS = 0x00020000, XE_CLONE_NEWUSER = 0x10000000,
    XE_MS_BIND = 4096, XE_MS_REC = 16384, XE_MS_PRIVATE = 1 << 18,
    XE_AT_RECURSIVE = 0x8000, XE_MOUNT_ATTR_RDONLY = 1,
    XE_PR_SET_PDEATHSIG = 1, XE_PR_CAPBSET_DROP = 24, XE_PR_SET_NO_NEW_PRIVS = 38,
    XE_PR_CAP_AMBIENT = 47, XE_PR_CAP_AMBIENT_CLEAR_ALL = 4
};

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

/* struct mount_attr (linux/mount.h). */
typedef struct { uint64_t set, clr, propagation, userns_fd; } XMountAttr;

/* The sandbox, in the child: a failed step goes to the parent on rep. */
static void sandbox(const XSandbox *sb, int32_t rep) {
    bool at_write = false;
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
    argv[argc + 1] = NULL;
    envp[envc] = NULL;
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

/* Runs the decoded command c to its end, in the sandbox sb when it is not
   NULL; drops c's block. */
static ErgoExecRun run_cmd(XCmd *c, const XSandbox *sb) {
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
    int64_t pid = e < 0 ? e : sys(X_CLONE, XE_SIGCHLD | (sb != NULL ? XE_CLONE_NEWUSER | XE_CLONE_NEWNS : 0), 0, 0, 0, 0);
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
    /* SIGPIPE from a write to a program that stopped reading: blocked
       while this call writes, then taken, as Go's runtime ignores it on
       a pipe it did not make standard output. */
    uint64_t pipe_sig = (uint64_t)1 << (XE_SIGPIPE - 1), old_mask = 0;
    (void)sys(X_RT_SIGPROCMASK, XE_SIG_BLOCK, (int64_t)(uintptr_t)&pipe_sig, (int64_t)(uintptr_t)&old_mask, 8, 0);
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
        int64_t r = sys(X_PPOLL, (int64_t)(uintptr_t)fds, nf, (int64_t)(uintptr_t)tp, 0, 8);
        if (r == -XE_EINTR) {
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
            int64_t w = sys(X_WRITE, inp[1], (int64_t)(uintptr_t)(c->input + written), c->inn - written, 0, 0);
            if (w > 0) {
                written += w;
            }
            if (written == c->inn || (w < 0 && w != -XE_EAGAIN && w != -XE_EINTR)) {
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
    (void)sys(X_KILL, -group, XE_SIGKILL, 0, 0, 0);
    xclose(outp[0]);
    xclose(errp[0]);
    xclose(inp[1]);
    xclose((int32_t)pidfd);
    /* Take a SIGPIPE the writes raised, then unblock. */
    XTime zero = {0, 0};
    while (sys(X_RT_SIGTIMEDWAIT, (int64_t)(uintptr_t)&pipe_sig, 0, (int64_t)(uintptr_t)&zero, 8, 0) == XE_SIGPIPE) {
    }
    (void)sys(X_RT_SIGPROCMASK, XE_SIG_SETMASK, (int64_t)(uintptr_t)&old_mask, 0, 8, 0);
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
    XSandbox sb = {croot, sys(X_GETUID, 0, 0, 0, 0, 0), sys(X_GETGID, 0, 0, 0, 0, 0)};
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
    e = c.nul ? -XE_EINVAL : sys(X_EXECVE, (int64_t)(uintptr_t)c.prog, (int64_t)(uintptr_t)c.argv, (int64_t)(uintptr_t)c.envp, 0, 0);
    if (c.dir[0] != 0) {
        (void)sys(X_CHDIR, (int64_t)(uintptr_t)back, 0, 0, 0, 0);
    }
    ergo_rc_drop(c.block, NULL);
    r.kind = 4;
    r.errnum = -e;
    return r;
}
