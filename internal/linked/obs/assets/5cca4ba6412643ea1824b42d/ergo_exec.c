/* ergo_exec.c: std exec's Run on the host (runtime/v1/exec's ExecRun,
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
    X_DUP3 = 292, X_PIPE2 = 293, X_PIDFD_OPEN = 434
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    X_READ = 63, X_WRITE = 64, X_CLOSE = 57, X_RT_SIGPROCMASK = 135, X_CHDIR = 49,
    X_CLONE = 220, X_EXECVE = 221, X_WAIT4 = 260, X_KILL = 129, X_FCNTL = 25,
    X_SETPGID = 154, X_RT_SIGTIMEDWAIT = 137, X_CLOCK_GETTIME = 113,
    X_EXIT_GROUP = 94, X_OPENAT = 56, X_FACCESSAT = 48, X_PPOLL = 73,
    X_DUP3 = 24, X_PIPE2 = 59, X_PIDFD_OPEN = 434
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
    XE_PATH_MAX = 4096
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

/* The child's half between the clone and the execve: only system calls.
   Any failure goes to the parent on report, as Go's forkExec reports it. */
static _Noreturn void child(int32_t in, int32_t out, int32_t err, int32_t report, const char *dir, const char *path, char **argv, char **envp) {
    uint64_t none = 0;
    int64_t e = sys(X_RT_SIGPROCMASK, XE_SIG_SETMASK, (int64_t)(uintptr_t)&none, 0, 8, 0);
    if (e == 0) {
        e = sys(X_SETPGID, 0, 0, 0, 0, 0);
    }
    if (e == 0) {
        e = onto(in, 0);
        e = e < 0 ? e : onto(out, 1);
        e = e < 0 ? e : onto(err, 2);
    }
    if (e == 0 && dir[0] != 0) {
        e = sys(X_CHDIR, (int64_t)(uintptr_t)dir, 0, 0, 0, 0);
    }
    if (e == 0) {
        e = sys(X_EXECVE, (int64_t)(uintptr_t)path, (int64_t)(uintptr_t)argv, (int64_t)(uintptr_t)envp, 0, 0);
    }
    int32_t code = (int32_t)-e;
    (void)sys(X_WRITE, report, (int64_t)(uintptr_t)&code, 4, 0, 0);
    for (;;) {
        (void)sys(X_EXIT_GROUP, 127, 0, 0, 0, 0);
    }
}

/* Waits for the leader and gives its status: the exit code, or 128 plus
   the signal that ended it. */
static int64_t reap(int64_t pid) {
    int32_t st = 0;
    int64_t r;
    do {
        r = sys(X_WAIT4, pid, (int64_t)(uintptr_t)&st, 0, 0, 0);
    } while (r == -XE_EINTR);
    if ((st & 0x7f) == 0) {
        return (st >> 8) & 0xff;
    }
    return 128 + (st & 0x7f);
}

/* Go's execAwaitGroupEnd: until no process of the group is left, or the
   bound passes, pausing 20 us, doubling to 2 ms. */
static void await_group_end(int64_t group) {
    int64_t deadline = now_ns() + reap_wait;
    int64_t pause = 20000;
    while (sys(X_KILL, -group, 0, 0, 0, 0) == 0 && now_ns() < deadline) {
        XTime t = {0, pause};
        (void)sys(X_PPOLL, 0, 0, (int64_t)(uintptr_t)&t, 0, 8);
        pause = pause * 2 > 2000000 ? 2000000 : pause * 2;
    }
}

ErgoExecRun ergo_exec_run(const uint8_t *p, int64_t n) {
    const uint8_t *name, *dir, *input, *path, *countf;
    int64_t nn, dn, inn, pn, cn, at = 0;
    if (!field(p, n, &at, &name, &nn) || !field(p, n, &at, &dir, &dn) || !field(p, n, &at, &input, &inn) ||
        !field(p, n, &at, &path, &pn) || !field(p, n, &at, &countf, &cn)) {
        return fail_run(4, XE_EINVAL);
    }
    int64_t argc = 0;
    for (int64_t i = 0; i < cn; i++) {
        argc = argc * 10 + (countf[i] - '0');
    }
    int64_t rest = at;
    /* The directory, as Go's os.Stat(dir) in ExecCommand. */
    char cdir[XE_PATH_MAX];
    cdir[0] = 0;
    if (dn > 0) {
        ErgoExecStat st = ergo_fs_stat(dir, dn);
        if (st.err != 0) {
            return fail_run(3, st.err);
        }
        if ((st.mode & XE_S_IFMT) != XE_S_IFDIR) {
            return fail_run(3, 0);
        }
        __builtin_memcpy(cdir, dir, (size_t)dn); /* ergo_fs_stat took it: no NUL, below PATH_MAX */
        cdir[dn] = 0;
    }
    char prog[XE_PATH_MAX];
    bool slash = false;
    for (int64_t i = 0; i < nn; i++) {
        slash = slash || name[i] == '/';
    }
    if (slash) {
        if (has_nul(name, nn)) {
            return fail_run(4, XE_EINVAL);
        }
        if (nn >= XE_PATH_MAX) {
            return fail_run(4, 36 /* ENAMETOOLONG */);
        }
        __builtin_memcpy(prog, name, (size_t)nn);
        prog[nn] = 0;
    } else {
        int64_t k = look_path(name, nn, path, pn, prog);
        if (k != 0) {
            return fail_run(k, 0);
        }
    }
    /* argv and envp, in one block: the pointers, then the texts. */
    int64_t envc = 0;
    for (int64_t a = at; a < n;) {
        const uint8_t *f;
        int64_t fn;
        if (!field(p, n, &a, &f, &fn)) {
            return fail_run(4, XE_EINVAL);
        }
        envc++;
    }
    envc -= argc;
    if (envc < 0) {
        return fail_run(4, XE_EINVAL);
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
    if (nul) {
        ergo_rc_drop(block, NULL);
        return fail_run(4, XE_EINVAL);
    }
    int32_t outp[2] = {-1, -1}, errp[2] = {-1, -1}, inp[2] = {-1, -1}, rep[2] = {-1, -1};
    int64_t e = sys(X_PIPE2, (int64_t)(uintptr_t)outp, XE_O_CLOEXEC, 0, 0, 0);
    e = e < 0 ? e : sys(X_PIPE2, (int64_t)(uintptr_t)errp, XE_O_CLOEXEC, 0, 0, 0);
    e = e < 0 ? e : sys(X_PIPE2, (int64_t)(uintptr_t)rep, XE_O_CLOEXEC, 0, 0, 0);
    if (e == 0) {
        if (inn > 0) {
            e = sys(X_PIPE2, (int64_t)(uintptr_t)inp, XE_O_CLOEXEC, 0, 0, 0);
        } else {
            int64_t fd = sys(X_OPENAT, XE_AT_FDCWD, (int64_t)(uintptr_t)"/dev/null", XE_O_RDONLY | XE_O_CLOEXEC, 0, 0);
            e = fd < 0 ? fd : 0;
            inp[0] = (int32_t)fd;
        }
    }
    int64_t pid = e < 0 ? e : sys(X_CLONE, XE_SIGCHLD, 0, 0, 0, 0);
    if (pid == 0) {
        xclose(rep[0]);
        child(inp[0], outp[1], errp[1], rep[1], cdir, prog, argv, envp);
    }
    ergo_rc_drop(block, NULL);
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
    /* The start: the report pipe closes at the execve (O_CLOEXEC), or
       carries the child's errno. */
    int32_t code = 0;
    int64_t got;
    do {
        got = sys(X_READ, rep[0], (int64_t)(uintptr_t)&code, 4, 0, 0);
    } while (got == -XE_EINTR);
    xclose(rep[0]);
    if (got == 4) {
        (void)reap(pid);
        xclose(outp[0]);
        xclose(errp[0]);
        xclose(inp[1]);
        return fail_run(4, code);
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
            int64_t w = sys(X_WRITE, inp[1], (int64_t)(uintptr_t)(input + written), inn - written, 0, 0);
            if (w > 0) {
                written += w;
            }
            if (written == inn || (w < 0 && w != -XE_EAGAIN && w != -XE_EINTR)) {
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
