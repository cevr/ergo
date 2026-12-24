/* ergo_exec_ptyproc_darwin.c: ergo_exec_ptyproc.c's PTY child primitives
   (allocate a pair, start a session leader on its slave, reap it) on
   macOS, over libSystem. The child's steps, their order and every answer
   are that file's; read it for the why. What differs:

     /dev/ptmx           the same device, opened with O_CLOEXEC at once
                         (posix_openpt refuses that flag), then grantpt,
                         unlockpt and ptsname_r ("/dev/ttysNNN")
     clone, pipe2        ergo_exec_darwin.c's fork and pipe, under its one
                         fork lock
     TIOCSCTTY           the same, on a slave opened with O_NOCTTY: Darwin's
                         open would take the terminal by itself
     /proc/<pid>/stat    sysctl(KERN_PROC_PID): the start in microseconds,
                         ergo_exec_darwin.c's token; it answers for a child
                         that has ended too, where proc_pidinfo does not
     dup3                dup2, which leaves a descriptor already in its
                         place close-on-exec: that mark is cleared

   The child starts with no signal blocked, as ergo_exec.c's children do.
   The pair holds no slave open, so a read of the master ends when the
   child's last descriptor closes (0 here, EIO on Linux); ergo_exec_pty_open
   is the pair that keeps its slave. On any other target this file is
   empty. */
#if defined(__APPLE__)
#include "ergo_rt.h"

#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdlib.h>
#include <sys/ioctl.h>
#include <sys/sysctl.h>
#include <sys/wait.h>
#include <unistd.h>

int64_t ergo_exec_host_pipe(int32_t p[2]); /* ergo_exec_darwin.c's */
int64_t ergo_exec_host_fork(void);

enum { PP_PATH_MAX = 4096 };

/* A call's result, or -errno. */
static int64_t pp_neg(int64_t r) {
    return r < 0 ? -(int64_t)errno : r;
}

/* A NUL-terminated copy of p's n bytes in dst; false when it holds a NUL
   or does not fit. */
static bool pp_cstr(char dst[PP_PATH_MAX], const uint8_t *p, int64_t n) {
    if (n < 0 || n >= PP_PATH_MAX) {
        return false;
    }
    for (int64_t i = 0; i < n; i++) {
        if (p[i] == 0) {
            return false;
        }
        dst[i] = (char)p[i];
    }
    dst[n] = 0;
    return true;
}

/* fd as the child's descriptor to, open across the execve. */
static int64_t pp_onto(int fd, int to) {
    if (fd == to) {
        return pp_neg(fcntl(fd, F_SETFD, 0));
    }
    int64_t r;
    do {
        r = pp_neg(dup2(fd, to));
    } while (r == -EINTR);
    return r < 0 ? r : 0;
}

typedef struct {
    char slave[PP_PATH_MAX], prog[PP_PATH_MAX], dir[PP_PATH_MAX];
    const char *const *argv, *const *envp;
} PtyStart;

/* The child between the fork and the execve: only async-signal-safe
   calls. A failure is its errno on rep and exit 127. */
static _Noreturn void pp_child(const PtyStart *c, int rep) {
    sigset_t none;
    sigemptyset(&none);
    int sfd = -1;
    int64_t e = 0;
    if (rep < 3) { /* out of the way of 0, 1 and 2 */
        e = pp_neg(fcntl(rep, F_DUPFD_CLOEXEC, 3));
        rep = e < 0 ? rep : (int)e;
    }
    e = e < 0 ? e : pp_neg(sigprocmask(SIG_SETMASK, &none, NULL));
    e = e < 0 ? e : pp_neg(setsid());
    if (e >= 0) {
        e = pp_neg(open(c->slave, O_RDWR | O_NOCTTY | O_CLOEXEC));
        sfd = (int)e;
    }
    e = e < 0 ? e : pp_neg(ioctl(sfd, TIOCSCTTY, 0));
    for (int to = 0; to < 3 && e >= 0; to++) {
        e = pp_onto(sfd, to);
    }
    if (e >= 0) {
        for (int fd = 3; fd < 1024; fd++) {
            if (fd != rep) {
                (void)close(fd);
            }
        }
        if (c->dir[0] != 0) {
            e = pp_neg(chdir(c->dir));
        }
    }
    if (e >= 0) {
        e = pp_neg(execve(c->prog, (char *const *)c->argv, (char *const *)c->envp));
    }
    int32_t code = (int32_t)-e;
    (void)write(rep, &code, sizeof code);
    _exit(127);
}

/* The start of pid, a child not reaped yet; 0 when the host gives none. */
static int64_t pp_start(int64_t pid) {
    int mib[4] = {CTL_KERN, KERN_PROC, KERN_PROC_PID, (int)pid};
    struct kinfo_proc kp;
    size_t n = sizeof kp;
    if (sysctl(mib, 4, &kp, &n, NULL, 0) != 0 || n != sizeof kp) {
        return 0;
    }
    return (int64_t)kp.kp_proc.p_starttime.tv_sec * 1000000 + (int64_t)kp.kp_proc.p_starttime.tv_usec;
}

int64_t ergo_exec_pty_alloc(uint8_t *slave_path, int64_t slave_cap, int64_t *slave_len, int64_t *out_master, int64_t *out_err) {
    if (slave_path == NULL || slave_len == NULL || out_master == NULL || out_err == NULL) {
        if (out_err != NULL) {
            *out_err = EINVAL;
        }
        return -1;
    }
    *out_err = 0;
    char name[128];
    int64_t n = 0, e = 0;
    int fd = open("/dev/ptmx", O_RDWR | O_NOCTTY | O_CLOEXEC);
    if (fd < 0 || grantpt(fd) < 0 || unlockpt(fd) < 0 || ptsname_r(fd, name, sizeof name) != 0) {
        e = errno;
    }
    while (e == 0 && name[n] != 0) {
        n++;
    }
    if (e == 0 && n > slave_cap) {
        e = EINVAL;
    }
    if (e != 0) {
        *out_err = e;
        if (fd >= 0) {
            (void)close(fd);
        }
        return -1;
    }
    __builtin_memcpy(slave_path, name, (size_t)n);
    *slave_len = n;
    *out_master = fd;
    return 0;
}

int64_t ergo_exec_pty_spawn(const uint8_t *slave_path, int64_t slave_len, const uint8_t *prog, int64_t prog_len, const char *const *argv, const char *const *envp, const uint8_t *dir, int64_t dir_len, int64_t *out_pid, int64_t *out_start, int64_t *out_err) {
    static const char *const empty_env[] = {NULL};
    if (out_pid == NULL || out_start == NULL || out_err == NULL) {
        return -1;
    }
    *out_pid = 0;
    *out_start = 0;
    *out_err = 0;
    PtyStart c;
    if (slave_path == NULL || prog == NULL || argv == NULL || (dir_len > 0 && dir == NULL) ||
        !pp_cstr(c.slave, slave_path, slave_len) || !pp_cstr(c.prog, prog, prog_len) ||
        !pp_cstr(c.dir, dir, dir_len > 0 ? dir_len : 0)) {
        *out_err = EINVAL;
        return -1;
    }
    c.argv = argv;
    c.envp = envp == NULL ? empty_env : envp;
    int32_t rep[2] = {-1, -1};
    int64_t e = ergo_exec_host_pipe(rep);
    if (e < 0) {
        *out_err = -e;
        return -1;
    }
    int64_t pid = ergo_exec_host_fork();
    if (pid == 0) {
        (void)close(rep[0]);
        pp_child(&c, rep[1]);
    }
    (void)close(rep[1]);
    int32_t code = 0;
    int64_t got = 0;
    while (pid > 0) {
        got = pp_neg(read(rep[0], &code, sizeof code));
        if (got != -EINTR) {
            break;
        }
    }
    (void)close(rep[0]);
    if (pid < 0) {
        *out_err = -pid;
        return -1;
    }
    if (got == (int64_t)sizeof code) {
        int st = 0;
        while (waitpid((pid_t)pid, &st, 0) < 0 && errno == EINTR) {
        }
        *out_err = code > 0 ? code : EINVAL;
        return -1;
    }
    *out_pid = pid;
    *out_start = pp_start(pid);
    return 0;
}

int64_t ergo_exec_pty_reap(int64_t pid, int64_t *out_status, int64_t *out_sig, int64_t *out_err) {
    if (out_status == NULL || out_sig == NULL || out_err == NULL) {
        return -1;
    }
    *out_status = 0;
    *out_sig = 0;
    *out_err = 0;
    int st = 0;
    int64_t r;
    do {
        r = pp_neg(waitpid((pid_t)pid, &st, 0));
    } while (r == -EINTR);
    if (r < 0) {
        *out_err = -r;
        return -1;
    }
    *out_sig = st & 0x7f;
    *out_status = *out_sig == 0 ? (st >> 8) & 0xff : 128 + *out_sig;
    return 0;
}

#endif
