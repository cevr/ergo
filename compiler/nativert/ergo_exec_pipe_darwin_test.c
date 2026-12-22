/* ergo_exec_pipe_darwin_test.c: ergo_exec_pipe_darwin.c's laws on an Apple
   Silicon Mac (make test-darwin-exec): ergo_exec_pipe_test.c's answers for
   the same calls, then the three Darwin would give otherwise. A count
   above INT_MAX still reads and writes, and a write to a pipe whose reader
   has gone gives EPIPE and raises no SIGPIPE on any thread. A failed law
   prints its name and line, and the run exits 1. */
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <pthread.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>

int64_t ergo_exec_pipe_open(int64_t *out_r, int64_t *out_w);
int64_t ergo_exec_pipe_reattach(int64_t fd);
int64_t ergo_exec_pipe_dup(int64_t fd, int64_t *out_fd);
int64_t ergo_exec_pipe_read(int64_t fd, uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_write(int64_t fd, const uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_close(int64_t fd);

/* ergo_task.c's, which this link does not hold: Mach-O's ld refuses a weak
   declaration no linked file defines as undefined at a static link. */
void ergo_unwind_stop(void) {}

static int failures;

#define LAW(name, cond)                                                                    \
    do {                                                                                   \
        if (!(cond)) {                                                                     \
            fprintf(stderr, "ergo_exec_pipe_darwin_test: LAW %s failed (line %d)\n", name, __LINE__); \
            failures++;                                                                    \
        }                                                                                  \
    } while (0)

static bool cloexec(int64_t fd) {
    int f = fcntl((int)fd, F_GETFD);
    return f >= 0 && (f & FD_CLOEXEC) != 0;
}

static void laws_open_dup_reattach(void) {
    int64_t r = -1, w = -1, d = -1;
    uint8_t buf[8] = {0};
    LAW("Open", ergo_exec_pipe_open(&r, &w) == 0 && r >= 0 && w >= 0 && r != w);
    LAW("OpenCloexec", cloexec(r) && cloexec(w));
    LAW("RoundTrip", ergo_exec_pipe_write(w, (const uint8_t *)"abc", 3) == 3 &&
                         ergo_exec_pipe_read(r, buf, 3) == 3 && memcmp(buf, "abc", 3) == 0);
    LAW("Dup", ergo_exec_pipe_dup(r, &d) == 0 && d >= 3 && d != r && cloexec(d));

    /* The dup loses the flag and the original goes; reattach gives it back. */
    LAW("ClearCloexec", fcntl((int)d, F_SETFD, 0) == 0 && !cloexec(d));
    LAW("CloseOriginal", ergo_exec_pipe_close(r) == 0);
    LAW("CloseClosed", ergo_exec_pipe_close(r) == EBADF);
    LAW("ReattachClosed", ergo_exec_pipe_reattach(r) == EBADF);
    LAW("ReattachNegative", ergo_exec_pipe_reattach(-1) == EBADF);
    LAW("ReattachCloexec", ergo_exec_pipe_reattach(d) == 0 && cloexec(d));
    LAW("RoundTripAfterReattach", ergo_exec_pipe_write(w, (const uint8_t *)"xy", 2) == 2 &&
                                      ergo_exec_pipe_read(d, buf, 2) == 2 && memcmp(buf, "xy", 2) == 0);
    LAW("CloseWrite", ergo_exec_pipe_close(w) == 0);
    LAW("ReadAtTheEnd", ergo_exec_pipe_read(d, buf, 1) == 0);
    LAW("CloseDup", ergo_exec_pipe_close(d) == 0);
    LAW("CloseNegative", ergo_exec_pipe_close(-1) == EBADF);
    LAW("DupClosed", ergo_exec_pipe_dup(d, &r) == EBADF);
    LAW("WriteClosed", ergo_exec_pipe_write(d, buf, 1) == -EBADF);
}

/* The buffer is mapped, never touched but for the bytes the pipe held. */
static void laws_count_above_int_max(void) {
    int64_t n = (int64_t)INT_MAX + 16, r = -1, w = -1;
    uint8_t *big = mmap(NULL, (size_t)n, PROT_READ | PROT_WRITE, MAP_ANON | MAP_PRIVATE, -1, 0);
    LAW("BigMap", big != MAP_FAILED);
    if (big == MAP_FAILED) {
        return;
    }
    LAW("BigOpen", ergo_exec_pipe_open(&r, &w) == 0 && ergo_exec_pipe_write(w, (const uint8_t *)"abc", 3) == 3);
    LAW("ReadAboveIntMax", ergo_exec_pipe_read(r, big, n) == 3 && memcmp(big, "abc", 3) == 0);
    int null = open("/dev/null", O_WRONLY | O_CLOEXEC);
    LAW("WriteAboveIntMax", null >= 0 && ergo_exec_pipe_write(null, big, n) == n);
    LAW("BigClose", ergo_exec_pipe_close(null) == 0 && ergo_exec_pipe_close(r) == 0 && ergo_exec_pipe_close(w) == 0);
    (void)munmap(big, (size_t)n);
}

static atomic_int sigpipes;

static void on_sigpipe(int s) {
    (void)s;
    atomic_fetch_add(&sigpipes, 1);
}

/* A thread that takes any signal, until its pipe ends. */
static void *bystander(void *arg) {
    int64_t r = *(int64_t *)arg;
    uint8_t b;
    while (ergo_exec_pipe_read(r, &b, 1) > 0) {
    }
    return NULL;
}

static void laws_broken_pipe(void) {
    struct sigaction sa = {0}, old;
    sa.sa_handler = on_sigpipe;
    int64_t hold_r = -1, hold_w = -1, r = -1, w = -1;
    pthread_t t;
    LAW("BrokenPipeSetup", sigaction(SIGPIPE, &sa, &old) == 0 && ergo_exec_pipe_open(&hold_r, &hold_w) == 0 &&
                               ergo_exec_pipe_open(&r, &w) == 0 && pthread_create(&t, NULL, bystander, &hold_r) == 0);
    if (failures != 0) {
        return;
    }
    LAW("CloseReader", ergo_exec_pipe_close(r) == 0);
    LAW("BrokenPipe", ergo_exec_pipe_write(w, (const uint8_t *)"z", 1) == -EPIPE);
    /* The bystander takes a signal sent to it before it can end. */
    LAW("BystanderEnds", ergo_exec_pipe_close(hold_w) == 0 && pthread_join(t, NULL) == 0);
    LAW("NoSigpipeOnAnyThread", atomic_load(&sigpipes) == 0);
    LAW("BrokenPipeClose", ergo_exec_pipe_close(w) == 0 && ergo_exec_pipe_close(hold_r) == 0);
    (void)sigaction(SIGPIPE, &old, NULL);
}

int main(void) {
    laws_open_dup_reattach();
    laws_count_above_int_max();
    laws_broken_pipe();
    if (failures != 0) {
        fprintf(stderr, "ergo_exec_pipe_darwin_test: %d laws failed\n", failures);
        return 1;
    }
    printf("ergo_exec_pipe_darwin_test: all laws hold\n");
    return 0;
}
