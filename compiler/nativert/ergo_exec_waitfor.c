/* ergo_exec_waitfor.c: the freestanding C form of std exec's WaitFor
   (runtime/v1/exec's ExecWaitFor): wait for a child process with a
   deadline, on Linux.

   ergo_exec_wait_pid_within(pid, timeout_ns, out_status) checks
   wait4(pid, WNOHANG) first, so a child that has already ended is
   reaped and gives its status at once even when timeout_ns <= 0 (as
   ExecWaitFor's exited check does before arming any deadline).
   Otherwise, with time left, it polls a pidfd with ppoll up to the
   CLOCK_MONOTONIC deadline: the child ending first reaps it and
   returns 0; the deadline first returns 1 (Expired) and leaves the
   child alive, unsignaled and unreaped for its owner. A negative
   return is a wait4 errno (or a ppoll errno), never 0 or 1.

   The status is Go's encoding, as ergo_exec.c's status_of has it: the
   exit code when the child exited, 128 plus the signal that ended it
   otherwise. Direct system calls go through ergo_sys_call6
   (ergo_sys.c), Linux only; this unit is disjoint from ergo_exec.c so
   the deadline wait links without the Running machinery. */

#include <stddef.h>
#include <stdint.h>

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
void ergo_stdout_flush(void); /* ergo_io.c: before a wait of the program */

#if defined(__linux__) && defined(__x86_64__)
enum {
    WF_X_CLOSE = 3, WF_X_WAIT4 = 61, WF_X_CLOCK_GETTIME = 228,
    WF_X_PPOLL = 271, WF_X_PIDFD_OPEN = 434
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    WF_X_CLOSE = 57, WF_X_WAIT4 = 260, WF_X_CLOCK_GETTIME = 113,
    WF_X_PPOLL = 73, WF_X_PIDFD_OPEN = 434
};
#else
#error "ergo_exec_waitfor: direct system calls are Linux only; this target is not supported yet"
#endif

enum { WF_EINTR = 4, WF_WNOHANG = 1, WF_POLLIN = 1, WF_CLOCK_MONOTONIC = 1 };

typedef struct { int64_t sec, nsec; } WfTime;
typedef struct { int32_t fd; int16_t events, revents; } WfPoll;

/* Go's exit status of a raw wait status: the exit code, or 128 plus
   the signal that ended the child (ergo_exec.c's status_of). */
static int64_t waitfor_status(int32_t st) {
    if ((st & 0x7f) == 0) {
        return (st >> 8) & 0xff;
    }
    return 128 + (st & 0x7f);
}

static int64_t wf_sys(int64_t nr, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e) {
    return ergo_sys_call6(nr, a, b, c, d, e, 0);
}

static int64_t wf_now_ns(void) {
    WfTime t = {0, 0};
    (void)wf_sys(WF_X_CLOCK_GETTIME, WF_CLOCK_MONOTONIC, (int64_t)(uintptr_t)&t, 0, 0, 0);
    return t.sec * 1000000000 + t.nsec;
}

/* One WNOHANG reap attempt: the pid when the child was reaped (and
   raw holds its wait status), 0 while it runs, or -errno. */
static int64_t wait_once(int64_t pid, int32_t *raw) {
    int64_t r;
    do {
        r = wf_sys(WF_X_WAIT4, pid, (int64_t)(uintptr_t)raw, WF_WNOHANG, 0, 0);
    } while (r == -WF_EINTR);
    return r;
}

int64_t ergo_exec_wait_pid_within(int64_t pid, int64_t timeout_ns, int64_t *out_status) {
    int32_t raw = 0;
    /* The exited check first, before any deadline: an ended child is
       reaped and reported even when no time is left. */
    int64_t r = wait_once(pid, &raw);
    if (r > 0) {
        if (out_status != NULL) {
            *out_status = waitfor_status(raw);
        }
        return 0;
    }
    if (r < 0) {
        return r;
    }
    if (timeout_ns <= 0) {
        return 1;
    }
    int64_t now = wf_now_ns();
    int64_t deadline = timeout_ns > INT64_MAX - now ? INT64_MAX : now + timeout_ns;
    int64_t pidfd = wf_sys(WF_X_PIDFD_OPEN, pid, 0, 0, 0, 0);
    for (;;) {
        r = wait_once(pid, &raw);
        if (r > 0) {
            if (out_status != NULL) {
                *out_status = waitfor_status(raw);
            }
            if (pidfd >= 0) {
                (void)wf_sys(WF_X_CLOSE, pidfd, 0, 0, 0, 0);
            }
            return 0;
        }
        if (r < 0) {
            if (pidfd >= 0) {
                (void)wf_sys(WF_X_CLOSE, pidfd, 0, 0, 0, 0);
            }
            return r;
        }
        int64_t remain = deadline - wf_now_ns();
        if (remain <= 0) {
            if (pidfd >= 0) {
                (void)wf_sys(WF_X_CLOSE, pidfd, 0, 0, 0, 0);
            }
            return 1;
        }
        WfTime ts = {remain / 1000000000, remain % 1000000000};
        WfPoll f = {(int32_t)pidfd, WF_POLLIN, 0};
        int64_t nf = pidfd >= 0 ? 1 : 0;
        ergo_stdout_flush();
        int64_t pr = wf_sys(WF_X_PPOLL, pidfd >= 0 ? (int64_t)(uintptr_t)&f : 0, nf,
                            (int64_t)(uintptr_t)&ts, 0, 0);
        if (pr < 0 && pr != -WF_EINTR) {
            if (pidfd >= 0) {
                (void)wf_sys(WF_X_CLOSE, pidfd, 0, 0, 0, 0);
            }
            return pr;
        }
    }
}
