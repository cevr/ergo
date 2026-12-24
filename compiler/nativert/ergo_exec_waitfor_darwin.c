/* ergo_exec_waitfor_darwin.c: ergo_exec_waitfor.c's ergo_exec_wait_pid_within
   (std exec's WaitFor) on macOS, over libSystem. The order of the checks,
   the answers (0 reaped, 1 expired with the child left alive, -errno) and
   the status are that file's; read it for the why. What differs:

     wait4 WNOHANG     waitpid(2), its failure in errno
     pidfd and ppoll   a kqueue(2) watching the pid (EVFILT_PROC,
                       NOTE_EXIT), waited on by kevent(2)
     ppoll's bound     kevent refuses a bound above 100,000,000 s with
                       EINVAL, so one wait asks for a day at most
     CLOCK_MONOTONIC   CLOCK_UPTIME_RAW: Darwin's CLOCK_MONOTONIC runs on
                       while the machine sleeps, Linux's and Go's do not

   Darwin tells NOTE_EXIT, and refuses a new watch with ESRCH, a little
   before waitpid gives the child: from then on, and where no kqueue can be
   had, the child is looked at in short pauses up to the same deadline. On
   any other target this file is empty. */
#if defined(__APPLE__)
#include "ergo_rt.h"

#include <errno.h>
#include <fcntl.h>
#include <sys/event.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

static const int64_t wf_second = 1000000000;
static const int64_t wf_wait_most = 86400 * (int64_t)1000000000;
static const int64_t wf_pause_most = 10000000;

static int64_t wf_now_ns(void) {
    return (int64_t)clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
}

/* One WNOHANG look: 0 and *out_status when the child was reaped, 1 while
   it runs, or -errno. */
static int64_t wf_look(int64_t pid, int64_t *out_status) {
    int st = 0;
    pid_t r;
    do {
        r = waitpid((pid_t)pid, &st, WNOHANG);
    } while (r < 0 && errno == EINTR);
    if (r < 0) {
        return -(int64_t)errno;
    }
    if (r == 0) {
        return 1;
    }
    if (out_status != NULL) {
        *out_status = (st & 0x7f) == 0 ? (st >> 8) & 0xff : 128 + (st & 0x7f);
    }
    return 0;
}

/* A kqueue that tells pid's end; -1 when there is none to be had or pid is
   already ending. */
static int wf_watch(int64_t pid) {
    int kq = kqueue();
    if (kq < 0) {
        return -1;
    }
    (void)fcntl(kq, F_SETFD, FD_CLOEXEC);
    struct kevent ev;
    EV_SET(&ev, (uintptr_t)pid, EVFILT_PROC, EV_ADD | EV_ONESHOT, NOTE_EXIT, 0, NULL);
    int r;
    do {
        r = kevent(kq, &ev, 1, NULL, 0, NULL);
    } while (r < 0 && errno == EINTR);
    if (r < 0) {
        (void)close(kq);
        return -1;
    }
    return kq;
}

int64_t ergo_exec_wait_pid_within(int64_t pid, int64_t timeout_ns, int64_t *out_status) {
    /* The exited check first, before any deadline. */
    int64_t r = wf_look(pid, out_status);
    if (r != 1 || timeout_ns <= 0) {
        return r;
    }
    int64_t now = wf_now_ns();
    int64_t deadline = timeout_ns > INT64_MAX - now ? INT64_MAX : now + timeout_ns;
    int64_t pause = 50000;
    int kq = wf_watch(pid);
    for (;;) {
        r = wf_look(pid, out_status);
        int64_t remain = deadline - wf_now_ns();
        if (r != 1 || remain <= 0) {
            break;
        }
        ergo_stdout_flush();
        if (kq >= 0) {
            if (remain > wf_wait_most) {
                remain = wf_wait_most;
            }
            struct timespec ts = {(time_t)(remain / wf_second), (long)(remain % wf_second)};
            struct kevent ev;
            int n = kevent(kq, NULL, 0, &ev, 1, &ts);
            if (n < 0 && errno != EINTR) {
                r = -(int64_t)errno;
                break;
            }
            if (n > 0) { /* ending: waitpid gives it in a moment */
                (void)close(kq);
                kq = -1;
            }
        } else {
            int64_t ns = pause < remain ? pause : remain;
            struct timespec ts = {0, (long)ns};
            (void)nanosleep(&ts, NULL);
            pause = pause * 2 > wf_pause_most ? wf_pause_most : pause * 2;
        }
    }
    if (kq >= 0) {
        (void)close(kq);
    }
    return r;
}

#endif
