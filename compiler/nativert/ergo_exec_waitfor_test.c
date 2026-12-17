/* ergo_exec_waitfor_test.c: the freestanding driver of
   ergo_exec_waitfor.c's ergo_exec_wait_pid_within (std exec's WaitFor
   deadline, runtime/v1/exec's ExecWaitFor). Run by
   ExecWaitForFreestandingImmediateAndExpiredLeaveChildAlive
   (exec_waitfor_test.ergo), linked with no libc under prlimit.

   (a) Immediate: a child that has already exited is reaped with
   status 7 by a zero-timeout wait, because the WNOHANG check runs
   before the deadline. The parent knows the child ended from its
   pipe reaching EOF (its write end closed as it exited); a bounded
   number of looks only names a hung child.
   (b) Expired: a child blocked reading a pipe, under a 1 ms wait,
   returns 1 and is left alive and unreaped; closing the pipe then
   lets a second wait reap it with status 9. Every wait here waits
   for an event (a pipe, a child end), never for a duration asserted
   by the test: the deadlines only bound the waits. */

#include "ergo_os.h"
#include "ergo_sysno.h"

int64_t ergo_exec_wait_pid_within(int64_t pid, int64_t timeout_ns, int64_t *out_status);

static int g_failures = 0;

#define OUT_LIT(s) ((void)ergo_write(2, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))

#define CHECK(cond)                        \
    do {                                   \
        if (!(cond)) {                     \
            OUT_LIT("FAIL waitfor line "); \
            g_failures++;                  \
        }                                  \
    } while (0)

enum { WF_SIGCHLD = 17 };

static int64_t wf_clone(void) {
    return ergo_sys_call6(ERGO_NR_CLONE, WF_SIGCHLD, 0, 0, 0, 0, 0);
}

static void wf_pipe(int32_t p[2]) {
    CHECK(ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)p, 0, 0, 0, 0, 0) == 0);
}

/* Reads one byte, retrying on EINTR; its result is the read's. */
static int64_t wf_read1(int32_t fd, uint8_t *b) {
    int64_t r;
    do {
        r = ergo_sys_read(fd, b, 1);
    } while (r == -4);
    return r;
}

static void case_immediate(void) {
    int32_t ex[2] = {-1, -1};
    wf_pipe(ex);
    if (g_failures != 0) {
        return;
    }
    int64_t pid = wf_clone();
    CHECK(pid > 0);
    if (pid == 0) {
        (void)ergo_sys_close(ex[0]);
        (void)ergo_sys_write(ex[1], "x", 1);
        ergo_sys_exit(7);
    }
    if (pid < 0) {
        return;
    }
    (void)ergo_sys_close(ex[1]);
    uint8_t b = 0;
    CHECK(wf_read1(ex[0], &b) == 1);
    /* EOF: the child's write end closed as it exited. */
    CHECK(wf_read1(ex[0], &b) == 0);
    (void)ergo_sys_close(ex[0]);
    /* Already exited: even a zero timeout reaps it at once. The
       bounded looks cover the child's last step into a zombie. */
    int64_t st = -1, r = 1;
    for (int64_t i = 0; i < 1000000 && r == 1; i++) {
        r = ergo_exec_wait_pid_within(pid, 0, &st);
    }
    CHECK(r == 0);
    CHECK(st == 7);
}

static void case_expired(void) {
    int32_t ready[2] = {-1, -1};
    int32_t gate[2] = {-1, -1};
    wf_pipe(ready);
    wf_pipe(gate);
    if (g_failures != 0) {
        return;
    }
    int64_t pid = wf_clone();
    CHECK(pid > 0);
    if (pid == 0) {
        (void)ergo_sys_close(ready[0]);
        (void)ergo_sys_close(gate[1]);
        (void)ergo_sys_write(ready[1], "r", 1);
        (void)ergo_sys_close(ready[1]);
        uint8_t ch = 0;
        (void)wf_read1(gate[0], &ch);
        (void)ergo_sys_close(gate[0]);
        ergo_sys_exit(9);
    }
    if (pid < 0) {
        return;
    }
    (void)ergo_sys_close(ready[1]);
    (void)ergo_sys_close(gate[0]);
    uint8_t b = 0;
    /* The child is blocked on the gate pipe now. */
    CHECK(wf_read1(ready[0], &b) == 1);
    (void)ergo_sys_close(ready[0]);
    int64_t st = -1;
    CHECK(ergo_exec_wait_pid_within(pid, 1000000, &st) == 1);
    /* Expired leaves the child alive and unreaped: opening the gate
       lets it end, and a second wait (for that event) reaps it. */
    (void)ergo_sys_close(gate[1]);
    CHECK(ergo_exec_wait_pid_within(pid, 5000000000, &st) == 0);
    CHECK(st == 9);
}

int main(void) {
    case_immediate();
    case_expired();
    if (g_failures != 0) {
        return 1;
    }
    OUT_LIT("ergo_exec_waitfor_test: all cases hold\n");
    return 0;
}
