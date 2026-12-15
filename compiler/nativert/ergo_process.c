/* ergo_process.c: std/process's ChildProc host primitives, the
   freestanding Linux C row of runtime/v1/process/process.go (ProcessStart
   and ChildProc; std/process/child.ergo's hostStartProc and childProc).
   Go is the floor: a child in its own process group (setpgid(0, 0) in the
   child between clone and execve), an optional RLIMIT_AS bound
   (prlimit64 in the child when limit_bytes > 0; Go reached the same bound
   through its wrapper process), lines read from stdout with the trailing
   '\n' and an optional '\r' stripped as Go's readStdout does, stderr
   drained concurrently and held to 32768 bytes so the child never blocks
   on a full stderr pipe while a line is awaited, a line written with a
   '\n' appended and SIGPIPE masked, and termination of the process group
   as Go's stopAndReap: SIGTERM, the grace, then SIGKILL, the leader
   reaped by wait4. Direct system calls through ergo_sys_call6, Linux only.

   ergo_process_kill is the graceful stop (SIGTERM, grace_ns, SIGKILL),
   reap included; ergo_process_close is that stop plus closing the pipes;
   ergo_process_wait reaps a child that ended on its own and reports it,
   and still answers after kill or close. Test driver:
   ergo_process_test.c. */

#include "ergo_rt.h"
#include "ergo_os.h"
#include "ergo_sysno.h"

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
uint8_t *ergo_host_block(int64_t cap);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

typedef struct { ErgoStr text; bool open; } ErgoChildLine;
typedef struct { int64_t pid, status, signal; ErgoStr stderr_text; bool kill_failed; } ErgoChildStatus;

#if defined(__linux__) && defined(__x86_64__)
enum {
    P_READ = ERGO_NR_READ, P_WRITE = ERGO_NR_WRITE, P_CLOSE = ERGO_NR_CLOSE,
    P_RT_SIGPROCMASK = ERGO_NR_RT_SIGPROCMASK, P_CLONE = ERGO_NR_CLONE,
    P_CLOCK_GETTIME = ERGO_NR_CLOCK_GETTIME, P_EXIT_GROUP = ERGO_NR_EXIT_GROUP,
    P_PPOLL = ERGO_NR_PPOLL, P_PIPE2 = ERGO_NR_PIPE2, P_KILL = ERGO_NR_KILL,
    P_PRLIMIT64 = ERGO_NR_PRLIMIT64,
    P_CHDIR = 80, P_EXECVE = 59, P_WAIT4 = 61, P_SETPGID = 109,
    P_DUP3 = 292, P_FACCESSAT = 269, P_RT_SIGTIMEDWAIT = 128
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    P_READ = ERGO_NR_READ, P_WRITE = ERGO_NR_WRITE, P_CLOSE = ERGO_NR_CLOSE,
    P_RT_SIGPROCMASK = ERGO_NR_RT_SIGPROCMASK, P_CLONE = ERGO_NR_CLONE,
    P_CLOCK_GETTIME = ERGO_NR_CLOCK_GETTIME, P_EXIT_GROUP = ERGO_NR_EXIT_GROUP,
    P_PPOLL = ERGO_NR_PPOLL, P_PIPE2 = ERGO_NR_PIPE2, P_KILL = ERGO_NR_KILL,
    P_PRLIMIT64 = ERGO_NR_PRLIMIT64,
    P_CHDIR = 49, P_EXECVE = 221, P_WAIT4 = 260, P_SETPGID = 154,
    P_DUP3 = 24, P_FACCESSAT = 48, P_RT_SIGTIMEDWAIT = 137
};
#else
#error "ergo_process: direct system calls are Linux only; this target is not supported yet"
#endif

enum {
    PE_EINTR = 4, PE_EAGAIN = 11, PE_ECHILD = 10, PE_EACCES = 13, PE_ESRCH = 3,
    PE_EINVAL = 22, PE_ENOENT = 2, PE_SIGCHLD = 17, PE_SIGKILL = 9,
    PE_SIGTERM = 15, PE_SIGPIPE = 13, PE_O_CLOEXEC = 02000000,
    PE_AT_FDCWD = -100, PE_X_OK = 1, PE_WNOHANG = 1,
    PE_SIG_BLOCK = 0, PE_SIG_SETMASK = 2, PE_RLIMIT_AS = 9,
    PE_PATH_MAX = 4096, PE_STDERR_MAX = 32768
};
static const int64_t p_kill_timeout_ns = 2000000000; /* Go childKillTimeout: 2s */
static const int64_t p_drain_ns = 250000000;          /* Go childDrainDelay: 250ms */
static const int64_t p_group_wait_ns = 500000000;     /* Go childGroupWait: 500ms */
static const int64_t p_slice_ns = 5000000;

typedef struct { int64_t sec, nsec; } PTime;
typedef struct { int32_t fd; int16_t events, revents; } PPoll;

typedef struct ErgoChildProc {
    int64_t pid, grace_ns, status, signal;
    int32_t stdin_fd, stdout_fd, stderr_fd;
    uint8_t *out;
    int64_t out_len, out_cap;
    uint8_t *err;
    int64_t err_len, err_cap;
    bool stdin_down, stdout_eof, stderr_eof, reaped, stopped, kill_failed;
} ErgoChildProc;

static int64_t psys(int64_t nr, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e) {
    return ergo_sys_call6(nr, a, b, c, d, e, 0);
}
static int64_t p_now_ns(void) {
    PTime t = {0, 0};
    (void)psys(P_CLOCK_GETTIME, 1, (int64_t)(uintptr_t)&t, 0, 0, 0);
    return t.sec * 1000000000 + t.nsec;
}
static void pclose(int32_t fd) {
    if (fd >= 0) {
        (void)psys(P_CLOSE, fd, 0, 0, 0, 0);
    }
}
static void p_pause_ns(int64_t ns) {
    PTime t = {ns / 1000000000, ns % 1000000000};
    (void)psys(P_PPOLL, 0, 0, (int64_t)(uintptr_t)&t, 0, 8);
}
static int64_t p_strlen(const char *s) {
    int64_t n = 0;
    while (s[n] != 0) n++;
    return n;
}
static void p_buf_append(uint8_t **buf, int64_t *len, int64_t *cap, const uint8_t *src, int64_t n) {
    if (n <= 0) return;
    if (*len + n > *cap) {
        int64_t ncap = *cap < 512 ? 512 : *cap;
        while (ncap < *len + n) ncap *= 2;
        uint8_t *q = ergo_host_block(ncap);
        if (*len > 0) __builtin_memcpy(q, *buf, (size_t)*len);
        if (*buf != NULL) ergo_rc_drop(*buf, NULL);
        *buf = q;
        *cap = ncap;
    }
    __builtin_memcpy(*buf + *len, src, (size_t)n);
    *len += n;
}
static void p_err_append(ErgoChildProc *p, const uint8_t *src, int64_t n) {
    int64_t room = PE_STDERR_MAX - p->err_len;
    if (room <= 0) return;
    p_buf_append(&p->err, &p->err_len, &p->err_cap, src, n < room ? n : room);
}

/* One poll(2) round over both read ends: timeout_ns -1 waits for an
   event, 0 does not wait. Bytes read from stdout are buffered for the
   line reader; stderr is drained into the held head. True when a read
   made progress or an end was reached. */
static bool p_poll_once(ErgoChildProc *p, int64_t timeout_ns) {
    PPoll fds[2];
    int64_t nf = 0, io = -1, ie = -1;
    if (!p->stdout_eof && p->stdout_fd >= 0) {
        io = nf; fds[nf].fd = p->stdout_fd; fds[nf].events = 1; fds[nf++].revents = 0;
    }
    if (!p->stderr_eof && p->stderr_fd >= 0) {
        ie = nf; fds[nf].fd = p->stderr_fd; fds[nf].events = 1; fds[nf++].revents = 0;
    }
    PTime t = {0, 0};
    PTime *tp = NULL;
    if (timeout_ns >= 0) {
        t.sec = timeout_ns / 1000000000;
        t.nsec = timeout_ns % 1000000000;
        tp = &t;
    }
    if (nf == 0) {
        if (timeout_ns > 0) p_pause_ns(timeout_ns);
        return false;
    }
    int64_t r;
    do {
        r = psys(P_PPOLL, (int64_t)(uintptr_t)fds, nf, (int64_t)(uintptr_t)tp, 0, 8);
    } while (r == -PE_EINTR);
    if (r <= 0) return false;
    bool progressed = false;
    uint8_t chunk[4096];
    if (io >= 0 && fds[io].revents != 0) {
        int64_t n = psys(P_READ, p->stdout_fd, (int64_t)(uintptr_t)chunk, (int64_t)sizeof chunk, 0, 0);
        if (n > 0) {
            p_buf_append(&p->out, &p->out_len, &p->out_cap, chunk, n);
            progressed = true;
        } else if (n != -PE_EINTR && n != -PE_EAGAIN) {
            p->stdout_eof = true;
            progressed = true;
        }
    }
    if (ie >= 0 && fds[ie].revents != 0) {
        int64_t n = psys(P_READ, p->stderr_fd, (int64_t)(uintptr_t)chunk, (int64_t)sizeof chunk, 0, 0);
        if (n > 0) {
            p_err_append(p, chunk, n);
            progressed = true;
        } else if (n != -PE_EINTR && n != -PE_EAGAIN) {
            p->stderr_eof = true;
            progressed = true;
        }
    }
    return progressed;
}

/* The next complete buffered line, trailing '\n' (and '\r') stripped as
   Go's readStdout strips them. */
static bool p_take_line(ErgoChildProc *p, ErgoChildLine *line) {
    for (int64_t i = 0; i < p->out_len; i++) {
        if (p->out[i] != '\n') continue;
        int64_t len = i + 1;
        if (len > 0 && p->out[len - 1] == '\n') len--;
        if (len > 0 && p->out[len - 1] == '\r') len--;
        line->text = ergo_host_text(p->out_len > 0 ? p->out : (const uint8_t *)"", len);
        line->open = true;
        int64_t rest = p->out_len - (i + 1);
        if (rest > 0) __builtin_memmove(p->out, p->out + i + 1, (size_t)rest);
        p->out_len = rest;
        return true;
    }
    return false;
}

static ErgoChildLine p_closed_line(void) {
    ErgoChildLine l;
    l.text = ergo_host_text((const uint8_t *)"", 0);
    l.open = false;
    return l;
}

static ErgoChildLine p_read_line(ErgoChildProc *p, bool bounded, int64_t timeout_ns) {
    if (p == NULL) return p_closed_line();
    int64_t deadline = bounded ? p_now_ns() + timeout_ns : 0;
    for (;;) {
        ErgoChildLine line;
        if (p_take_line(p, &line)) return line;
        if (p->stdout_eof) {
            if (p->out_len > 0) {
                int64_t len = p->out_len;
                if (p->out[len - 1] == '\r') len--;
                line.text = ergo_host_text(p->out, len);
                line.open = true;
                p->out_len = 0;
                return line;
            }
            return p_closed_line();
        }
        if (bounded && timeout_ns <= 0) {
            (void)p_poll_once(p, 0);
            if (p_take_line(p, &line)) return line;
            if (p->stdout_eof && p->out_len > 0) continue;
            return p_closed_line();
        }
        int64_t wait = -1;
        if (bounded) {
            wait = deadline - p_now_ns();
            if (wait <= 0) return p_closed_line();
        }
        (void)p_poll_once(p, wait);
    }
}

ErgoChildLine ergo_process_read_line(ErgoChildProc *p) {
    return p_read_line(p, false, 0);
}

ErgoChildLine ergo_process_read_line_within(ErgoChildProc *p, int64_t timeout_ns) {
    if (timeout_ns > 1000000000) timeout_ns = 1000000000; /* Go caps ReadLineWithin at 1s */
    return p_read_line(p, true, timeout_ns);
}

static bool p_write_all(int32_t fd, const uint8_t *src, int64_t n) {
    int64_t at = 0;
    while (at < n) {
        int64_t w = psys(P_WRITE, fd, (int64_t)(uintptr_t)(src + at), n - at, 0, 0);
        if (w > 0) {
            at += w;
        } else if (w != -PE_EINTR) {
            return false;
        }
    }
    return true;
}

bool ergo_process_write_line(ErgoChildProc *p, const uint8_t *line, int64_t n) {
    if (p == NULL || p->stdin_down || p->stdin_fd < 0) return false;
    uint64_t pipe_sig = (uint64_t)1 << (PE_SIGPIPE - 1), old_mask = 0;
    (void)psys(P_RT_SIGPROCMASK, PE_SIG_BLOCK, (int64_t)(uintptr_t)&pipe_sig, (int64_t)(uintptr_t)&old_mask, 8, 0);
    bool ok = p_write_all(p->stdin_fd, line, n) && p_write_all(p->stdin_fd, (const uint8_t *)"\n", 1);
    PTime zero = {0, 0};
    while (psys(P_RT_SIGTIMEDWAIT, (int64_t)(uintptr_t)&pipe_sig, 0, (int64_t)(uintptr_t)&zero, 8, 0) == PE_SIGPIPE) {
    }
    (void)psys(P_RT_SIGPROCMASK, PE_SIG_SETMASK, (int64_t)(uintptr_t)&old_mask, 0, 8, 0);
    return ok;
}

void ergo_process_close_stdin(ErgoChildProc *p) {
    if (p == NULL || p->stdin_down) return;
    p->stdin_down = true;
    pclose(p->stdin_fd);
    p->stdin_fd = -1;
}

static void p_decode_status(int32_t st, ErgoChildProc *p) {
    if ((st & 0x7f) == 0) {
        p->signal = 0;
        p->status = (st >> 8) & 0xff;
    } else {
        p->signal = st & 0x7f;
        p->status = 128 + p->signal;
    }
}

/* Reaps the leader when it ended, draining both streams meanwhile so a
   child filling a pipe never blocks the reap. timeout_ns -1 waits
   without bound. True once reaped. */
static bool p_await_exit(ErgoChildProc *p, int64_t timeout_ns) {
    int64_t deadline = timeout_ns < 0 ? 0 : p_now_ns() + timeout_ns;
    for (;;) {
        if (p->reaped) return true;
        int32_t st = 0;
        int64_t r = psys(P_WAIT4, p->pid, (int64_t)(uintptr_t)&st, PE_WNOHANG, 0, 0);
        if (r > 0) {
            p_decode_status(st, p);
            p->reaped = true;
            return true;
        }
        if (r == -PE_ECHILD) {
            p->status = 1;
            p->signal = 0;
            p->reaped = true;
            return true;
        }
        int64_t wait = p_slice_ns;
        if (timeout_ns >= 0) {
            int64_t left = deadline - p_now_ns();
            if (left <= 0) return false;
            if (left < wait) wait = left;
        }
        (void)p_poll_once(p, wait);
    }
}

static void p_drain_after_exit(ErgoChildProc *p) {
    int64_t deadline = p_now_ns() + p_drain_ns;
    for (;;) {
        if (p->stdout_eof && p->stderr_eof) return;
        int64_t left = deadline - p_now_ns();
        if (left <= 0) return;
        int64_t wait = left < p_slice_ns ? left : p_slice_ns;
        if (!p_poll_once(p, wait) && p->stdout_fd < 0 && p->stderr_fd < 0) return;
    }
}

static void p_await_group_end(int64_t group) {
    int64_t deadline = p_now_ns() + p_group_wait_ns;
    while (psys(P_KILL, -group, 0, 0, 0, 0) == 0 && p_now_ns() < deadline) {
        p_pause_ns(5000000);
    }
}

/* Go's stopAndReap(false): stdin down, SIGTERM to the group, the grace,
   then SIGKILL; a final SIGKILL sweep and the group awaited. */
static void p_stop(ErgoChildProc *p) {
    if (p == NULL || p->stopped) return;
    ergo_process_close_stdin(p);
    if (!p->reaped) {
        bool exited = false;
        if (p->grace_ns > 0) {
            (void)psys(P_KILL, -p->pid, PE_SIGTERM, 0, 0, 0);
            exited = p_await_exit(p, p->grace_ns);
        }
        if (!exited) {
            (void)psys(P_KILL, -p->pid, PE_SIGKILL, 0, 0, 0);
            if (!p_await_exit(p, p_kill_timeout_ns)) p->kill_failed = true;
        }
    }
    (void)psys(P_KILL, -p->pid, PE_SIGKILL, 0, 0, 0);
    p_await_group_end(p->pid);
    p->stopped = true;
}

void ergo_process_kill(ErgoChildProc *p) {
    p_stop(p);
}

static void p_close_fds(ErgoChildProc *p) {
    ergo_process_close_stdin(p);
    pclose(p->stdout_fd);
    p->stdout_fd = -1;
    pclose(p->stderr_fd);
    p->stderr_fd = -1;
    p->stdout_eof = true;
    p->stderr_eof = true;
}

void ergo_process_close(ErgoChildProc *p) {
    if (p == NULL) return;
    p_stop(p);
    p_drain_after_exit(p);
    p_close_fds(p);
    p->out_len = 0;
}

ErgoChildStatus ergo_process_wait(ErgoChildProc *p) {
    ErgoChildStatus done;
    done.pid = p != NULL ? p->pid : 0;
    done.status = 0;
    done.signal = 0;
    done.stderr_text = ergo_host_text((const uint8_t *)"", 0);
    done.kill_failed = false;
    if (p == NULL) return done;
    if (!p->reaped) (void)p_await_exit(p, -1);
    if (p->reaped) p_drain_after_exit(p);
    done.status = p->status;
    done.signal = p->signal;
    done.kill_failed = p->kill_failed;
    done.stderr_text = ergo_host_text(p->err_len > 0 ? p->err : (const uint8_t *)"", p->err_len);
    return done;
}

/* fd as the child's descriptor to (dup3; one already there loses its
   close-on-exec). A successful dup3 returns the new descriptor, so the
   result is normalized to 0, the error negated errno. */
static int64_t p_onto_fd(int32_t fd, int32_t to) {
    int64_t r = fd == to ? psys(72 /* FCNTL */, fd, 2 /* F_SETFD */, 0, 0, 0) : psys(P_DUP3, fd, to, 0, 0, 0);
    return r < 0 ? r : 0;
}

/* The child's half between clone and execve: only system calls. Any
   failure's errno goes to the parent on the report pipe, which the
   CLOEXEC close at a successful execve ends. */
static _Noreturn void p_child(int32_t in, int32_t out, int32_t err, int32_t rep,
                              const char *prog, char *const *argv, char *const *envp,
                              const char *dir, int64_t limit_bytes) {
    uint64_t none = 0;
    int64_t e = psys(P_RT_SIGPROCMASK, PE_SIG_SETMASK, (int64_t)(uintptr_t)&none, 0, 8, 0);
    if (e == 0) e = psys(P_SETPGID, 0, 0, 0, 0, 0);
    if (e == 0 && limit_bytes > 0) {
        uint64_t lim[2] = {(uint64_t)limit_bytes, (uint64_t)limit_bytes};
        e = psys(P_PRLIMIT64, 0, PE_RLIMIT_AS, (int64_t)(uintptr_t)lim, 0, 0);
    }
    if (e == 0) e = p_onto_fd(in, 0);
    if (e == 0) e = p_onto_fd(out, 1);
    if (e == 0) e = p_onto_fd(err, 2);
    if (e == 0 && dir != NULL && dir[0] != 0) e = psys(P_CHDIR, (int64_t)(uintptr_t)dir, 0, 0, 0, 0);
    if (e == 0) e = psys(P_EXECVE, (int64_t)(uintptr_t)prog, (int64_t)(uintptr_t)argv, (int64_t)(uintptr_t)envp, 0, 0);
    int32_t code = (int32_t)-e;
    (void)psys(P_WRITE, rep, (int64_t)(uintptr_t)&code, (int64_t)sizeof code, 0, 0);
    for (;;) {
        (void)psys(P_EXIT_GROUP, 127, 0, 0, 0, 0);
    }
}

static int64_t p_onto_name(const uint8_t *name, int64_t nn, const char *const *env, int64_t nenv, char out[PE_PATH_MAX]) {
    bool has_slash = false;
    for (int64_t i = 0; i < nn; i++) {
        if (name[i] == 0) return -PE_EINVAL;
        if (name[i] == '/') has_slash = true;
    }
    if (nn <= 0) return -PE_EINVAL;
    if (has_slash) {
        if (nn >= PE_PATH_MAX) return -PE_EINVAL;
        __builtin_memcpy(out, name, (size_t)nn);
        out[nn] = 0;
        return 0;
    }
    const char *path = "/usr/bin:/bin";
    int64_t path_len = 14;
    for (int64_t i = 0; i < nenv; i++) {
        const char *e = env[i];
        if (e[0] == 'P' && e[1] == 'A' && e[2] == 'T' && e[3] == 'H' && e[4] == '=') {
            path = e + 5;
            path_len = p_strlen(path);
            break;
        }
    }
    bool denied = false;
    int64_t at = 0;
    for (;;) {
        int64_t j = at;
        while (j < path_len && path[j] != ':') j++;
        int64_t dn = j - at;
        if (dn > 0 && dn + 1 + nn < PE_PATH_MAX) {
            __builtin_memcpy(out, path + at, (size_t)dn);
            out[dn] = '/';
            __builtin_memcpy(out + dn + 1, name, (size_t)nn);
            out[dn + 1 + nn] = 0;
            int64_t a;
            do {
                a = psys(P_FACCESSAT, PE_AT_FDCWD, (int64_t)(uintptr_t)out, PE_X_OK, 0, 0);
            } while (a == -PE_EINTR);
            if (a == 0) return 0;
            if (a == -PE_EACCES) denied = true;
        }
        if (j >= path_len) break;
        at = j + 1;
    }
    return denied ? -PE_EACCES : -PE_ENOENT;
}

ErgoChildProc *ergo_process_start(const uint8_t *name, int64_t nn, const char *const *args, int64_t nargs,
                                  const char *const *env, int64_t nenv, const uint8_t *dir, int64_t dn,
                                  int64_t limit_bytes, int64_t grace_ns, int64_t *errnum) {
    char prog[PE_PATH_MAX];
    char dirbuf[PE_PATH_MAX];
    int64_t e = p_onto_name(name, nn, env, nenv, prog);
    if (e < 0 || dn >= PE_PATH_MAX) {
        if (errnum != NULL) *errnum = e < 0 ? -e : PE_EINVAL;
        return NULL;
    }
    if (dn > 0) {
        __builtin_memcpy(dirbuf, dir, (size_t)dn);
        dirbuf[dn] = 0;
    } else {
        dirbuf[0] = 0;
    }
    /* One block for the argument and environment strings and their
       pointer arrays; the child execs out of it, the parent drops it
       once the report pipe says the execve happened (or failed). */
    int64_t strings = p_strlen(prog) + 1 + (dn > 0 ? dn + 1 : 1);
    for (int64_t i = 0; i < nargs; i++) strings += p_strlen(args[i]) + 1;
    for (int64_t i = 0; i < nenv; i++) strings += p_strlen(env[i]) + 1;
    int64_t argv_off = strings;
    int64_t envp_off = argv_off + (nargs + 2) * (int64_t)sizeof(char *);
    int64_t total = envp_off + (nenv + 1) * (int64_t)sizeof(char *);
    uint8_t *block = ergo_host_block(total);
    char *cur = (char *)block;
    char *prog_copy = cur;
    int64_t plen = p_strlen(prog) + 1;
    __builtin_memcpy(cur, prog, (size_t)plen);
    cur += plen;
    char *dir_copy = cur;
    if (dn > 0) {
        __builtin_memcpy(cur, dir, (size_t)dn);
        cur += dn;
    }
    *cur++ = 0;
    char **argv = (char **)(void *)(block + argv_off);
    char **envp = (char **)(void *)(block + envp_off);
    argv[0] = prog_copy;
    for (int64_t i = 0; i < nargs; i++) {
        int64_t n = p_strlen(args[i]) + 1;
        argv[i + 1] = cur;
        __builtin_memcpy(cur, args[i], (size_t)n);
        cur += n;
    }
    argv[nargs + 1] = NULL;
    envp[0] = NULL;
    for (int64_t i = 0; i < nenv; i++) {
        int64_t n = p_strlen(env[i]) + 1;
        envp[i] = cur;
        __builtin_memcpy(cur, env[i], (size_t)n);
        cur += n;
    }
    envp[nenv] = NULL;

    int32_t inp[2] = {-1, -1}, outp[2] = {-1, -1}, errp[2] = {-1, -1}, rep[2] = {-1, -1};
    e = psys(P_PIPE2, (int64_t)(uintptr_t)inp, PE_O_CLOEXEC, 0, 0, 0);
    e = e < 0 ? e : psys(P_PIPE2, (int64_t)(uintptr_t)outp, PE_O_CLOEXEC, 0, 0, 0);
    e = e < 0 ? e : psys(P_PIPE2, (int64_t)(uintptr_t)errp, PE_O_CLOEXEC, 0, 0, 0);
    e = e < 0 ? e : psys(P_PIPE2, (int64_t)(uintptr_t)rep, PE_O_CLOEXEC, 0, 0, 0);
    int64_t pid = e < 0 ? e : psys(P_CLONE, PE_SIGCHLD, 0, 0, 0, 0);
    if (pid == 0) {
        pclose(rep[0]);
        p_child(inp[0], outp[1], errp[1], rep[1], prog_copy, argv, envp,
                dn > 0 ? dir_copy : NULL, limit_bytes);
    }
    if (pid < 0) {
        pclose(inp[0]); pclose(inp[1]); pclose(outp[0]); pclose(outp[1]);
        pclose(errp[0]); pclose(errp[1]); pclose(rep[0]); pclose(rep[1]);
        ergo_rc_drop(block, NULL);
        if (errnum != NULL) *errnum = -pid;
        return NULL;
    }
    pclose(inp[0]); pclose(outp[1]); pclose(errp[1]); pclose(rep[1]);
    int32_t report = 0;
    int64_t got = 0;
    while (got < (int64_t)sizeof report) {
        int64_t r = psys(P_READ, rep[0], (int64_t)(uintptr_t)((uint8_t *)&report + got),
                         (int64_t)sizeof report - got, 0, 0);
        if (r > 0) {
            got += r;
        } else if (r != -PE_EINTR) {
            break;
        }
    }
    pclose(rep[0]);
    ergo_rc_drop(block, NULL);
    if (got == (int64_t)sizeof report) {
        int32_t st = 0;
        int64_t r;
        do {
            r = psys(P_WAIT4, pid, (int64_t)(uintptr_t)&st, 0, 0, 0);
        } while (r == -PE_EINTR);
        pclose(inp[1]); pclose(outp[0]); pclose(errp[0]);
        if (errnum != NULL) *errnum = report < 0 ? -(int64_t)report : report;
        return NULL;
    }
    ErgoChildProc *p = (ErgoChildProc *)(void *)ergo_host_block((int64_t)sizeof(ErgoChildProc));
    __builtin_memset(p, 0, sizeof *p);
    p->pid = pid;
    p->grace_ns = grace_ns;
    p->stdin_fd = inp[1];
    p->stdout_fd = outp[0];
    p->stderr_fd = errp[0];
    if (errnum != NULL) *errnum = 0;
    return p;
}
