/* ergo_exec_waitfor_darwin_test.c: ergo_exec_waitfor_darwin.c's laws on an
   Apple Silicon Mac (make test-darwin-exec): ergo_exec_waitfor_test.c's two
   cases, a wait with no practical bound that only the child's end can
   finish, and a pid that is no child. Each wait is for an event (a pipe, a
   process's end or its sleep); the alarm only stops a hung run and names
   it. A failed law prints its name and line, and the run exits 1. */
#include <errno.h>
#include <libproc.h>
#include <sched.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <sys/proc_info.h>
#include <sys/wait.h>
#include <unistd.h>

int64_t ergo_exec_wait_pid_within(int64_t pid, int64_t timeout_ns, int64_t *out_status);

/* ergo_task.c's, which this link does not hold (ergo_exec_pipe_darwin_test.c). */
void ergo_unwind_stop(void) {}

static int failures;

#define LAW(name, cond)                                                                       \
    do {                                                                                      \
        if (!(cond)) {                                                                        \
            fprintf(stderr, "ergo_exec_waitfor_darwin_test: LAW %s failed (line %d)\n", name, __LINE__); \
            failures++;                                                                       \
        }                                                                                     \
    } while (0)

static void hung(int sig) {
    static const char msg[] = "ergo_exec_waitfor_darwin_test: hung: a wait missed the child's end\n";
    (void)sig;
    (void)write(2, msg, sizeof msg - 1);
    _exit(1);
}

/* A child that has ended is reaped by a wait with no time left. */
static void law_immediate(void) {
    pid_t pid = fork();
    if (pid == 0) {
        _exit(7);
    }
    siginfo_t si;
    LAW("ImmediateEnded", pid > 0 && waitid(P_PID, (id_t)pid, &si, WEXITED | WNOWAIT) == 0);
    int64_t st = -1;
    LAW("Immediate", ergo_exec_wait_pid_within(pid, 0, &st) == 0 && st == 7);
    LAW("NoChild", ergo_exec_wait_pid_within(pid, 0, &st) == -ECHILD);
}

/* The deadline leaves the child alive and unreaped. */
static void law_expired(void) {
    int gate[2] = {-1, -1};
    LAW("ExpiredPipe", pipe(gate) == 0);
    pid_t pid = fork();
    if (pid == 0) {
        char b = 0;
        (void)close(gate[1]);
        (void)read(gate[0], &b, 1);
        _exit(9);
    }
    (void)close(gate[0]);
    int64_t st = -1;
    LAW("Expired", pid > 0 && ergo_exec_wait_pid_within(pid, 1000000, &st) == 1 && st == -1);
    (void)close(gate[1]);
    int raw = 0;
    LAW("ExpiredLeftAlive", waitpid(pid, &raw, 0) == pid && WIFEXITED(raw) && WEXITSTATUS(raw) == 9);
}

/* The child ends only once no thread of this process runs, so this process
   is inside the wait: the end alone may finish it. */
static void law_end_wakes_the_longest_wait(void) {
    int gate[2] = {-1, -1};
    LAW("LongestPipe", pipe(gate) == 0);
    pid_t parent = getpid();
    pid_t pid = fork();
    if (pid == 0) {
        char b = 0;
        (void)alarm(120);
        (void)signal(SIGALRM, SIG_DFL);
        (void)read(gate[0], &b, 1);
        for (;;) {
            struct proc_taskinfo ti;
            if (proc_pidinfo(parent, PROC_PIDTASKINFO, 0, &ti, sizeof ti) != (int)sizeof ti) {
                _exit(3);
            }
            if (ti.pti_numrunning == 0) {
                _exit(5);
            }
            (void)sched_yield();
        }
    }
    int64_t st = -1;
    LAW("LongestGate", pid > 0 && write(gate[1], "g", 1) == 1);
    LAW("EndWakesTheLongestWait", ergo_exec_wait_pid_within(pid, INT64_MAX, &st) == 0 && st == 5);
    (void)close(gate[0]);
    (void)close(gate[1]);
}

int main(void) {
    (void)signal(SIGALRM, hung);
    (void)alarm(60);
    law_immediate();
    law_expired();
    law_end_wakes_the_longest_wait();
    if (failures != 0) {
        fprintf(stderr, "ergo_exec_waitfor_darwin_test: %d laws failed\n", failures);
        return 1;
    }
    printf("ergo_exec_waitfor_darwin_test: all laws hold\n");
    return 0;
}
