/* ergo_exec_ptyproc_darwin_test.c: ergo_exec_ptyproc_darwin.c's laws on an
   Apple Silicon Mac (make test-darwin-exec): ergo_exec_ptyproc_test.c's
   answers for the same calls, started with descriptors 0 and 1 closed, as
   a daemon has them, so the child finds its slave and its report pipe
   there; then the start token and the signal mask. Every wait is a read to
   the slave's end or a child's end; the alarm only stops a hung run and
   names it. A failed law prints its name and line, and the run exits 1. */
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/wait.h>
#include <unistd.h>

int64_t ergo_exec_pty_alloc(uint8_t *slave_path, int64_t slave_cap, int64_t *slave_len, int64_t *out_master, int64_t *out_err);
int64_t ergo_exec_pty_spawn(const uint8_t *slave_path, int64_t slave_len, const uint8_t *prog, int64_t prog_len, const char *const *argv, const char *const *envp, const uint8_t *dir, int64_t dir_len, int64_t *out_pid, int64_t *out_start, int64_t *out_err);
int64_t ergo_exec_pty_reap(int64_t pid, int64_t *out_status, int64_t *out_sig, int64_t *out_err);
int64_t ergo_exec_alive(int64_t pid, int64_t start);

/* ergo_task.c's, which this link does not hold (ergo_exec_pipe_darwin_test.c). */
void ergo_unwind_stop(void) {}

static int failures;

#define LAW(name, cond)                                                                       \
    do {                                                                                      \
        if (!(cond)) {                                                                        \
            fprintf(stderr, "ergo_exec_ptyproc_darwin_test: LAW %s failed (line %d)\n", name, __LINE__); \
            failures++;                                                                       \
        }                                                                                     \
    } while (0)

static void hung(int sig) {
    static const char msg[] = "ergo_exec_ptyproc_darwin_test: hung: a child or its terminal did not end\n";
    (void)sig;
    (void)write(2, msg, sizeof msg - 1);
    _exit(1);
}

static uint8_t slave[64];
static int64_t slave_len, master = -1;

static int64_t spawn(const char *prog, const char *const *argv, int64_t *pid, int64_t *start, int64_t *err) {
    static const char *const env[] = {"PATH=/usr/bin:/bin", NULL};
    return ergo_exec_pty_spawn(slave, slave_len, (const uint8_t *)prog, (int64_t)strlen(prog), argv, env, NULL, 0, pid, start, err);
}

/* The master's bytes to the slave's end, as text. */
static void read_all(char *buf, size_t cap) {
    size_t n = 0;
    while (n < cap - 1) {
        ssize_t k = read((int)master, buf + n, cap - 1 - n);
        if (k < 0 && errno == EINTR) {
            continue;
        }
        if (k <= 0) {
            break;
        }
        n += (size_t)k;
    }
    buf[n] = 0;
}

static void law_echo(void) {
    static const char *const argv[] = {"sh", "-c", "test -t 0 && test -t 1 && read x && echo ok:$x", NULL};
    char out[4096];
    int64_t pid = 0, start = 0, err = 0, st = -1, sig = -1;
    LAW("EchoSpawn", spawn("/bin/sh", argv, &pid, &start, &err) == 0 && pid > 0);
    if (pid <= 0) {
        return;
    }
    /* The child waits for its line, so it is alive: its start is the token
       std exec's Alive takes. */
    LAW("StartIsAlivesToken", start > 0 && ergo_exec_alive(pid, start) == 1);
    LAW("EchoWrite", write((int)master, "hello\n", 6) == 6);
    read_all(out, sizeof out);
    LAW("Echo", strstr(out, "ok:hello") != NULL);
    LAW("EchoReap", ergo_exec_pty_reap(pid, &st, &sig, &err) == 0 && st == 0 && sig == 0);
    LAW("ReapTwice", ergo_exec_pty_reap(pid, &st, &sig, &err) == -1 && err == ECHILD);
}

/* /dev/tty opens in the child. dd asks, not sh: macOS's sh opens its
   standard input's terminal by name when /dev/tty does not open, and a
   session leader takes a terminal it opens so. */
static void law_controlling_terminal(void) {
    static const char *const argv[] = {"dd", "if=/dev/null", "of=/dev/tty", NULL};
    char out[4096];
    int64_t pid = 0, start = 0, err = 0, st = -1, sig = -1;
    LAW("TerminalSpawn", spawn("/bin/dd", argv, &pid, &start, &err) == 0 && pid > 0);
    if (pid <= 0) {
        return;
    }
    read_all(out, sizeof out);
    LAW("ControllingTerminal", ergo_exec_pty_reap(pid, &st, &sig, &err) == 0 && st == 0 && sig == 0);
}

static void law_missing_program(void) {
    static const char *const argv[] = {"/nonexistent_ergo_bin", NULL};
    int64_t pid = -1, start = -1, err = 0;
    LAW("MissingProgram", spawn(argv[0], argv, &pid, &start, &err) == -1 && err == ENOENT && pid == 0);
    LAW("MissingProgramReaped", waitpid(-1, NULL, WNOHANG) == -1 && errno == ECHILD);
}

/* A signal the starting thread blocks still ends the child. */
static void law_no_signal_blocked(void) {
    static const char *const argv[] = {"sh", "-c", "kill -TERM $$; exit 0", NULL};
    sigset_t term, old;
    int64_t pid = 0, start = 0, err = 0, st = -1, sig = -1;
    sigemptyset(&term);
    sigaddset(&term, SIGTERM);
    (void)sigprocmask(SIG_BLOCK, &term, &old);
    LAW("SignalSpawn", spawn("/bin/sh", argv, &pid, &start, &err) == 0);
    (void)sigprocmask(SIG_SETMASK, &old, NULL);
    LAW("NoSignalBlocked", pid > 0 && ergo_exec_pty_reap(pid, &st, &sig, &err) == 0 && st == 128 + SIGTERM && sig == SIGTERM);
}

int main(void) {
    int64_t err = 0;
    (void)signal(SIGALRM, hung);
    (void)alarm(60);
    if (ergo_exec_pty_alloc(slave, (int64_t)sizeof slave, &slave_len, &master, &err) != 0) {
        fprintf(stderr, "ergo_exec_ptyproc_darwin_test: LAW Alloc failed (errno %lld)\n", (long long)err);
        return 1;
    }
    int f = fcntl((int)master, F_GETFD);
    LAW("MasterCloexec", f >= 0 && (f & FD_CLOEXEC) != 0);
    (void)close(0);
    (void)close(1);
    law_echo();
    law_controlling_terminal();
    law_missing_program();
    law_no_signal_blocked();
    (void)close((int)master);
    if (failures != 0) {
        fprintf(stderr, "ergo_exec_ptyproc_darwin_test: %d laws failed\n", failures);
        return 1;
    }
    fprintf(stderr, "ergo_exec_ptyproc_darwin_test: all laws hold\n");
    return 0;
}
