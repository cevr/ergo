/* ergo_exec_ptyproc.c: std exec's PTY child primitives (ExecStartWithPTY
   and ExecSpawnWithPTY, runtime/v1/exec exec_pty.go), freestanding Linux
   C rows disjoint from ergo_exec.c. A child starts as a session leader
   (setsid) with the PTY slave as its controlling terminal (TIOCSCTTY)
   wired onto descriptors 0, 1 and 2, as Go's SysProcAttr{Setsid,
   Setctty, Ctty: 0} does. Pre-exec failures are reported over a
   close-on-exec status pipe, as Go's forkExec reports them. */

#include "ergo_rt.h"
#include "ergo_os.h"

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);

#if defined(__linux__) && defined(__x86_64__)
enum {
    P_READ = 0, P_WRITE = 1, P_CLOSE = 3, P_IOCTL = 16, P_CHDIR = 80,
    P_CLONE = 56, P_EXECVE = 59, P_WAIT4 = 61, P_OPENAT = 257,
    P_PIPE2 = 293, P_DUP3 = 292, P_SETSID = 112, P_EXIT_GROUP = 231
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    P_READ = 63, P_WRITE = 64, P_CLOSE = 57, P_IOCTL = 29, P_CHDIR = 49,
    P_CLONE = 220, P_EXECVE = 221, P_WAIT4 = 260, P_OPENAT = 56,
    P_PIPE2 = 59, P_DUP3 = 24, P_SETSID = 157, P_EXIT_GROUP = 94
};
#else
#error "ergo_exec_ptyproc: direct system calls are Linux only; this target is not supported yet"
#endif

enum {
    P_EINTR = 4, P_EINVAL = 22, P_ENOENT = 2, P_ECHILD = 10,
    P_O_RDWR = 02, P_O_CLOEXEC = 02000000, P_AT_FDCWD = -100,
    P_SIGCHLD = 17, P_WNOHANG = 1, P_PATH_MAX = 4096,
    P_TIOCSCTTY = 0x540E, P_TIOCGPTN = 0x80045430, P_TIOCSPTLCK = 0x40045431
};

static int64_t psys(int64_t nr, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e) {
    return ergo_sys_call6(nr, a, b, c, d, e, 0);
}

static void pclose(int64_t fd) {
    if (fd >= 0) {
        (void)psys(P_CLOSE, (int64_t)(int32_t)fd, 0, 0, 0, 0);
    }
}

static bool p_has_nul(const uint8_t *p, int64_t n) {
    for (int64_t i = 0; i < n; i++) {
        if (p[i] == 0) {
            return true;
        }
    }
    return false;
}

/* A NUL-terminated copy of p's n bytes in dst (cap bytes); false when it
   holds a NUL or does not fit. dst needs cap > n. */
static bool p_cstr(char *dst, int64_t cap, const uint8_t *p, int64_t n) {
    if (n < 0 || n >= cap || p_has_nul(p, n)) {
        return false;
    }
    if (n > 0) {
        __builtin_memcpy(dst, p, (size_t)n);
    }
    dst[n] = 0;
    return true;
}

/* The child half (only system calls after the clone, as ergo_exec.c's):
   setsid, open the slave, take it as controlling terminal, wire it onto
   0, 1, 2, close inherited descriptors above 2 (the report write end
   excepted), chdir when a directory is given, then execve. Any failure
   reports its errno on rep and exits 127. */
typedef struct {
    const uint8_t *slave, *prog, *dir;
    int64_t slave_len, prog_len, dir_len;
    const char *const *argv, *const *envp;
    int32_t rep;
} PtyChild;

static _Noreturn void pty_child(const PtyChild *c) {
    char slave[P_PATH_MAX], prog[P_PATH_MAX], dir[P_PATH_MAX];
    int64_t step = 1;
    int64_t e = 0;
    int64_t sfd = -1;
    if (!p_cstr(slave, P_PATH_MAX, c->slave, c->slave_len)) {
        e = -P_EINVAL;
    }
    if (e == 0 && !p_cstr(prog, P_PATH_MAX, c->prog, c->prog_len)) {
        e = -P_EINVAL;
    }
    if (e == 0 && c->dir_len > 0 && !p_cstr(dir, P_PATH_MAX, c->dir, c->dir_len)) {
        e = -P_EINVAL;
    }
    if (e == 0) {
        e = psys(P_SETSID, 0, 0, 0, 0, 0);
        e = e < 0 ? e : 0; /* setsid gives the new session id: a pid, not 0 */
        step = 2;
    }
    if (e == 0) {
        sfd = psys(P_OPENAT, P_AT_FDCWD, (int64_t)(uintptr_t)slave, P_O_RDWR | P_O_CLOEXEC, 0, 0);
        e = sfd < 0 ? sfd : 0;
        if (e == 0) {
            step = 3;
        }
    }
    if (e == 0) {
        e = psys(P_IOCTL, sfd, P_TIOCSCTTY, 0, 0, 0);
        if (e == 0) {
            step = 4;
        }
    }
    if (e == 0) {
        int64_t r = psys(P_DUP3, sfd, 0, 0, 0, 0);
        e = r < 0 ? r : 0;
    }
    if (e == 0) {
        int64_t r = psys(P_DUP3, sfd, 1, 0, 0, 0);
        e = r < 0 ? r : 0;
    }
    if (e == 0) {
        int64_t r = psys(P_DUP3, sfd, 2, 0, 0, 0);
        e = r < 0 ? r : 0;
    }
    if (sfd > 2) {
        pclose(sfd);
    }
    if (e == 0) {
        for (int64_t fd = 3; fd < 1024; fd++) {
            if (fd != c->rep) {
                pclose(fd);
            }
        }
        if (c->dir_len > 0) {
            e = psys(P_CHDIR, (int64_t)(uintptr_t)dir, 0, 0, 0, 0);
        }
    }
    step = 6;
    if (e == 0) {
        e = psys(P_EXECVE, (int64_t)(uintptr_t)prog, (int64_t)(uintptr_t)c->argv, (int64_t)(uintptr_t)c->envp, 0, 0);
    }
    {
        int32_t rep2[2] = {(int32_t)-e, (int32_t)step};
        (void)psys(P_WRITE, c->rep, (int64_t)(uintptr_t)rep2, (int64_t)sizeof rep2, 0, 0);
    }
    for (;;) {
        (void)psys(P_EXIT_GROUP, 127, 0, 0, 0, 0);
    }
}

/* Field 22 (starttime) of /proc/<pid>/stat, as ergo_exec.c's proc_stat
   reads it after the closing parenthesis of the command name. *out is
   0 when the entry gives none. */
static void pty_start_ticks(int64_t pid, int64_t *out) {
    char path[48] = "/proc/";
    char t[24];
    int64_t nt = 0, v = pid < 0 ? 0 : pid;
    do {
        t[nt++] = (char)('0' + v % 10);
        v /= 10;
    } while (v > 0);
    int64_t k = 6;
    for (int64_t i = nt - 1; i >= 0; i--) {
        path[k++] = t[i];
    }
    __builtin_memcpy(path + k, "/stat", 6);
    *out = 0;
    int64_t fd = psys(P_OPENAT, P_AT_FDCWD, (int64_t)(uintptr_t)path, 0 /* O_RDONLY */ | P_O_CLOEXEC, 0, 0);
    if (fd < 0) {
        return;
    }
    char buf[1024];
    int64_t n = 0;
    for (;;) {
        int64_t r = psys(P_READ, fd, (int64_t)(uintptr_t)(buf + n), (int64_t)sizeof buf - n, 0, 0);
        if (r == -P_EINTR) {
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
    pclose(fd);
    int64_t i = n - 1;
    while (i >= 0 && buf[i] != ')') {
        i--;
    }
    if (i < 0) {
        return;
    }
    int64_t f = 0;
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
        if (f == 19) {
            int64_t val = 0;
            bool number = j > s;
            for (int64_t q = s; q < j; q++) {
                number = number && buf[q] >= '0' && buf[q] <= '9';
                val = val * 10 + (buf[q] - '0');
            }
            if (number) {
                *out = val;
            }
            return;
        }
        f++;
    }
}

/* Allocates a PTY pair: *out_master is /dev/ptmx opened O_RDWR, and
   slave_path (cap bytes) receives "/dev/pts/N" with *slave_len its
   length. 0 on success; otherwise -1 and *out_err the errno. */
int64_t ergo_exec_pty_alloc(uint8_t *slave_path, int64_t slave_cap, int64_t *slave_len, int64_t *out_master, int64_t *out_err) {
    if (slave_path == NULL || slave_len == NULL || out_master == NULL || out_err == NULL) {
        if (out_err != NULL) {
            *out_err = P_EINVAL;
        }
        return -1;
    }
    *out_err = 0;
    int64_t fd = psys(P_OPENAT, P_AT_FDCWD, (int64_t)(uintptr_t)"/dev/ptmx", P_O_RDWR | P_O_CLOEXEC, 0, 0);
    if (fd < 0) {
        *out_err = -fd;
        return -1;
    }
    uint32_t zero = 0;
    int64_t e = psys(P_IOCTL, fd, P_TIOCSPTLCK, (int64_t)(uintptr_t)&zero, 0, 0);
    uint32_t n = 0;
    if (e == 0) {
        e = psys(P_IOCTL, fd, P_TIOCGPTN, (int64_t)(uintptr_t)&n, 0, 0);
    }
    if (e < 0) {
        *out_err = -e;
        pclose(fd);
        return -1;
    }
    const char *pre = "/dev/pts/";
    int64_t plen = 9, k = 0;
    char rev[24];
    uint32_t v = n;
    do {
        rev[k++] = (char)('0' + v % 10);
        v /= 10;
    } while (v > 0);
    int64_t need = plen + k;
    if (need > slave_cap) {
        *out_err = P_EINVAL;
        pclose(fd);
        return -1;
    }
    __builtin_memcpy(slave_path, pre, (size_t)plen);
    for (int64_t i = k - 1; i >= 0; i--) {
        slave_path[plen + (k - 1 - i)] = (uint8_t)rev[i];
    }
    *slave_len = need;
    *out_master = fd;
    return 0;
}

/* Starts prog on the PTY slave at slave_path as a session leader with
   that slave as its controlling terminal on descriptors 0, 1 and 2.
   argv and envp are NUL-terminated arrays (envp NULL gives an empty
   environment). dir_len > 0 chdirs in the child first. On success
   returns 0 and *out_pid / *out_start give the child and its start
   ticks; on failure returns -1, *out_err the errno (ENOENT for a
   missing program) and the child is reaped (no zombie is left). */
int64_t ergo_exec_pty_spawn(const uint8_t *slave_path, int64_t slave_len, const uint8_t *prog, int64_t prog_len, const char *const *argv, const char *const *envp, const uint8_t *dir, int64_t dir_len, int64_t *out_pid, int64_t *out_start, int64_t *out_err) {
    static const char *const empty_env[] = {NULL};
    if (out_pid == NULL || out_start == NULL || out_err == NULL) {
        return -1;
    }
    *out_pid = 0;
    *out_start = 0;
    *out_err = 0;
    if (slave_path == NULL || prog == NULL || argv == NULL || (dir_len > 0 && dir == NULL)) {
        *out_err = P_EINVAL;
        return -1;
    }
    int32_t rep[2] = {-1, -1};
    int64_t e = psys(P_PIPE2, (int64_t)(uintptr_t)rep, P_O_CLOEXEC, 0, 0, 0);
    if (e < 0) {
        *out_err = -e;
        return -1;
    }
    PtyChild c = {slave_path, prog, dir, slave_len, prog_len, dir_len, argv, envp == NULL ? empty_env : envp, rep[1]};
    int64_t pid = psys(P_CLONE, P_SIGCHLD, 0, 0, 0, 0);
    if (pid < 0) {
        *out_err = -pid;
        pclose(rep[0]);
        pclose(rep[1]);
        return -1;
    }
    if (pid == 0) {
        pclose(rep[0]);
        pty_child(&c);
    }
    pclose(rep[1]);
    int32_t rep2[2] = {0, 0};
    int64_t got = 0;
    while (got < (int64_t)sizeof rep2) {
        int64_t r = psys(P_READ, rep[0], (int64_t)(uintptr_t)((uint8_t *)rep2 + got), (int64_t)sizeof rep2 - got, 0, 0);
        if (r == -P_EINTR) {
            continue;
        }
        if (r <= 0) {
            break;
        }
        got += r;
    }
    pclose(rep[0]);
    if (got == (int64_t)sizeof rep2) {
        int32_t st = 0;
        int64_t r;
        do {
            r = psys(P_WAIT4, pid, (int64_t)(uintptr_t)&st, 0, 0, 0);
        } while (r == -P_EINTR);
        *out_err = rep2[0] > 0 ? rep2[0] : P_EINVAL;
        (void)rep2[1];
        return -1;
    }
    *out_pid = pid;
    pty_start_ticks(pid, out_start);
    return 0;
}

/* Waits for pid: 0 and *out_status its exit code (or 128 plus the
   signal that ended it) with *out_sig the signal (0 for an exit);
   otherwise -1 and *out_err the errno. */
int64_t ergo_exec_pty_reap(int64_t pid, int64_t *out_status, int64_t *out_sig, int64_t *out_err) {
    if (out_status == NULL || out_sig == NULL || out_err == NULL) {
        return -1;
    }
    *out_status = 0;
    *out_sig = 0;
    *out_err = 0;
    int32_t st = 0;
    int64_t r;
    do {
        r = psys(P_WAIT4, pid, (int64_t)(uintptr_t)&st, 0, 0, 0);
    } while (r == -P_EINTR);
    if (r < 0) {
        *out_err = -r;
        return -1;
    }
    if ((st & 0x7f) == 0) {
        *out_sig = 0;
        *out_status = (st >> 8) & 0xff;
    } else {
        *out_sig = st & 0x7f;
        *out_status = 128 + (st & 0x7f);
    }
    (void)P_ECHILD;
    (void)P_ENOENT;
    return 0;
}
