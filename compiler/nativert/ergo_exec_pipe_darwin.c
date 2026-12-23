/* ergo_exec_pipe_darwin.c: ergo_exec_pipe.c's host primitives (std exec
   Pipe's open, reattach, dup, read, write and close) on macOS, over
   libSystem, as ergo_exec_darwin.c is ergo_exec.c's. Every answer has the
   Linux unit's shape and every errno is Darwin's. Where the two differ:

     pipe2(O_CLOEXEC)   ergo_exec_host_pipe: pipe(2) and
                        fcntl(FD_CLOEXEC) under ergo_exec_darwin.c's fork
                        lock, the one every fork of the runtime takes, so
                        no child started meanwhile inherits an end
     O_PATH             macOS has no such descriptor: reattach takes any
                        open one, as its Go twin does there
     read, write        a count above INT_MAX is EINVAL, where Linux moves
                        what it can: one call asks for INT_MAX at most
     SIGPIPE            write(2) raises it at the process, not at the
                        calling thread, so blocking it in this thread
                        leaves it to any other: the descriptor is told to
                        raise none (F_SETNOSIGPIPE) before its first
                        write, and the write gives EPIPE. The flag belongs
                        to the open pipe, so an end never written here
                        reaches a child with its SIGPIPE as it was
     close              not tried again after EINTR: the descriptor is
                        gone and its number may be another thread's

   On any other target this file is empty. */
#if defined(__APPLE__)
#include "ergo_rt.h"

#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <unistd.h>

int64_t ergo_exec_host_pipe(int32_t p[2]); /* ergo_exec_darwin.c's */

int64_t ergo_exec_pipe_open(int64_t *out_r, int64_t *out_w);
int64_t ergo_exec_pipe_reattach(int64_t fd);
int64_t ergo_exec_pipe_dup(int64_t fd, int64_t *out_fd);
int64_t ergo_exec_pipe_read(int64_t fd, uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_write(int64_t fd, const uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_close(int64_t fd);

int64_t ergo_exec_pipe_open(int64_t *out_r, int64_t *out_w) {
    int32_t fds[2] = {-1, -1};
    int64_t r = ergo_exec_host_pipe(fds);
    if (r < 0) {
        return -r;
    }
    *out_r = fds[0];
    *out_w = fds[1];
    return 0;
}

int64_t ergo_exec_pipe_reattach(int64_t fd) {
    if (fd < 0) {
        return EBADF;
    }
    int flags = fcntl((int)fd, F_GETFD);
    if (flags < 0 || fcntl((int)fd, F_SETFD, flags | FD_CLOEXEC) < 0) {
        return errno;
    }
    return 0;
}

int64_t ergo_exec_pipe_dup(int64_t fd, int64_t *out_fd) {
    int r = fcntl((int)fd, F_DUPFD_CLOEXEC, 3);
    if (r < 0) {
        return errno;
    }
    *out_fd = r;
    return 0;
}

int64_t ergo_exec_pipe_read(int64_t fd, uint8_t *buf, int64_t n) {
    if (n > INT_MAX) {
        n = INT_MAX;
    }
    for (;;) {
        ssize_t r = read((int)fd, buf, (size_t)n);
        if (r >= 0) {
            return r;
        }
        if (errno != EINTR) {
            return -(int64_t)errno;
        }
    }
}

int64_t ergo_exec_pipe_write(int64_t fd, const uint8_t *buf, int64_t n) {
    if (n > 0 && fcntl((int)fd, F_SETNOSIGPIPE, 1) < 0) {
        return -(int64_t)errno;
    }
    for (int64_t done = 0; done < n;) {
        int64_t ask = n - done;
        if (ask > INT_MAX) {
            ask = INT_MAX;
        }
        ssize_t w = write((int)fd, buf + done, (size_t)ask);
        if (w >= 0) {
            done += w;
        } else if (errno != EINTR) {
            return -(int64_t)errno;
        }
    }
    return n;
}

int64_t ergo_exec_pipe_close(int64_t fd) {
    if (fd < 0) {
        return EBADF;
    }
    return close((int)fd) < 0 && errno != EINTR ? errno : 0;
}
#endif
