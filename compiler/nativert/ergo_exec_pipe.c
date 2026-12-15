/* ergo_exec_pipe.c: std exec Pipe's freestanding host primitives
   (std/exec/pty.ergo's Pipe, ExecOpenPipe and ExecReattachPipe; their Go
   twins are runtime/v1/exec's ExecOpenPipe, ExecReattachPipe and Pipe's
   DupFD, Read, Write and Close). Direct system calls through
   ergo_sys.c's ergo_sys_call6, Linux only, as in ergo_exec.c.

   ergo_exec_pipe_open: pipe2 with O_CLOEXEC, so neither end leaks across
   an exec; 0, or the errno.
   ergo_exec_pipe_reattach: the descriptor must be open and not O_PATH
   (a path-only descriptor names no stream), and gains FD_CLOEXEC in
   place; 0, EBADF for a negative or closed descriptor, EINVAL for
   O_PATH, or the errno.
   ergo_exec_pipe_dup: F_DUPFD_CLOEXEC at 3 or above; 0 with *out_fd
   set, or the errno.
   ergo_exec_pipe_read: the bytes read, or -errno.
   ergo_exec_pipe_write: the bytes written, or -errno; SIGPIPE is
   blocked while it writes and the pending signal taken afterwards, as
   in ergo_exec.c's WriteStdin, so a write to a pipe whose reader has
   gone gives EPIPE instead of ending the process.
   ergo_exec_pipe_close: 0, EBADF for a negative descriptor, or the
   errno. */

#include "ergo_rt.h"
#include "ergo_os.h"
#include "ergo_sysno.h"

int64_t ergo_exec_pipe_open(int64_t *out_r, int64_t *out_w);
int64_t ergo_exec_pipe_reattach(int64_t fd);
int64_t ergo_exec_pipe_dup(int64_t fd, int64_t *out_fd);
int64_t ergo_exec_pipe_read(int64_t fd, uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_write(int64_t fd, const uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_close(int64_t fd);

#if defined(__linux__) && defined(__x86_64__)
enum { XP_RT_SIGTIMEDWAIT = 128 };
#elif defined(__linux__) && defined(__aarch64__)
enum { XP_RT_SIGTIMEDWAIT = 137 };
#else
#error "ergo_exec_pipe: direct system calls are Linux only; this target is not supported yet"
#endif

enum {
    XP_EBADF = 9, XP_EINTR = 4, XP_EINVAL = 22, XP_EPIPE = 32, XP_SIGPIPE = 13,
    XP_O_CLOEXEC = 02000000, XP_O_PATH = 010000000,
    XP_F_GETFD = 1, XP_F_SETFD = 2, XP_F_GETFL = 3, XP_F_DUPFD_CLOEXEC = 1030,
    XP_FD_CLOEXEC = 1, XP_SIG_BLOCK = 0, XP_SIG_SETMASK = 2
};

static int64_t xsys(int64_t nr, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e) {
    return ergo_sys_call6(nr, a, b, c, d, e, 0);
}

typedef struct { int64_t sec, nsec; } XTime;

int64_t ergo_exec_pipe_open(int64_t *out_r, int64_t *out_w) {
    int32_t fds[2];
    int64_t r = xsys(ERGO_NR_PIPE2, (int64_t)(uintptr_t)fds, XP_O_CLOEXEC, 0, 0, 0);
    if (r < 0) {
        return -r;
    }
    *out_r = fds[0];
    *out_w = fds[1];
    return 0;
}

int64_t ergo_exec_pipe_reattach(int64_t fd) {
    if (fd < 0) {
        return XP_EBADF;
    }
    int64_t fl = xsys(ERGO_NR_FCNTL, fd, XP_F_GETFL, 0, 0, 0);
    if (fl < 0) {
        return -fl;
    }
    if ((fl & XP_O_PATH) != 0) {
        return XP_EINVAL;
    }
    int64_t flags = xsys(ERGO_NR_FCNTL, fd, XP_F_GETFD, 0, 0, 0);
    if (flags < 0) {
        return -flags;
    }
    int64_t r = xsys(ERGO_NR_FCNTL, fd, XP_F_SETFD, flags | XP_FD_CLOEXEC, 0, 0);
    return r < 0 ? -r : 0;
}

int64_t ergo_exec_pipe_dup(int64_t fd, int64_t *out_fd) {
    int64_t r = xsys(ERGO_NR_FCNTL, fd, XP_F_DUPFD_CLOEXEC, 3, 0, 0);
    if (r < 0) {
        return -r;
    }
    *out_fd = r;
    return 0;
}

int64_t ergo_exec_pipe_read(int64_t fd, uint8_t *buf, int64_t n) {
    for (;;) {
        int64_t r = xsys(ERGO_NR_READ, fd, (int64_t)(uintptr_t)buf, n, 0, 0);
        if (r != -XP_EINTR) {
            return r;
        }
    }
}

int64_t ergo_exec_pipe_write(int64_t fd, const uint8_t *buf, int64_t n) {
    uint64_t pipe_sig = (uint64_t)1 << (XP_SIGPIPE - 1), old_mask = 0;
    (void)xsys(ERGO_NR_RT_SIGPROCMASK, XP_SIG_BLOCK, (int64_t)(uintptr_t)&pipe_sig, (int64_t)(uintptr_t)&old_mask, 8, 0);
    int64_t e = 0;
    for (int64_t done = 0; done < n;) {
        int64_t w = xsys(ERGO_NR_WRITE, fd, (int64_t)(uintptr_t)(buf + done), n - done, 0, 0);
        if (w == -XP_EINTR) {
            continue;
        }
        if (w < 0) {
            e = w;
            break;
        }
        done += w;
    }
    XTime zero = {0, 0};
    while (xsys(XP_RT_SIGTIMEDWAIT, (int64_t)(uintptr_t)&pipe_sig, 0, (int64_t)(uintptr_t)&zero, 8, 0) == XP_SIGPIPE) {
    }
    (void)xsys(ERGO_NR_RT_SIGPROCMASK, XP_SIG_SETMASK, (int64_t)(uintptr_t)&old_mask, 0, 8, 0);
    return e != 0 ? e : n;
}

int64_t ergo_exec_pipe_close(int64_t fd) {
    if (fd < 0) {
        return XP_EBADF;
    }
    int64_t r;
    do {
        r = xsys(ERGO_NR_CLOSE, fd, 0, 0, 0, 0);
    } while (r == -XP_EINTR);
    return r < 0 ? -r : 0;
}
