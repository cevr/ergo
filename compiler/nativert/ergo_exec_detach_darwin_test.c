/* ergo_exec_detach_darwin_test.c: ergo_exec_detach_darwin.c's laws on an
   Apple Silicon Mac (make test-darwin-exec), ergo_exec_detach_test.c's for
   the same calls: the identity and the buffered bytes come back, each
   descriptor is handed out once, Close and IntoDetached close only what
   nobody took, and the detached process outlives both (it ends by itself,
   with its own status, when its pipe does). A failed law prints its name
   and line, and the run exits 1. */
#include <errno.h>
#include <fcntl.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/wait.h>
#include <unistd.h>

#include "ergo_rt.h"

typedef struct ErgoDetachedRun ErgoDetachedRun;
typedef struct {
    int64_t pid, start;
    ErgoStr name;
} ErgoExecDetachedInfo;
ErgoDetachedRun *ergo_exec_detached_new(int64_t pid, int64_t start, ErgoStr name, ErgoStr buffered_stdout, ErgoStr buffered_stderr, int32_t stdin_fd, int32_t stdout_fd, int32_t stderr_fd);
ErgoExecDetachedInfo ergo_exec_detached_info(const ErgoDetachedRun *d);
ErgoStr ergo_exec_detached_buffered_stdout(const ErgoDetachedRun *d);
ErgoStr ergo_exec_detached_buffered_stderr(const ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stdin(ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stdout(ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stderr(ErgoDetachedRun *d);
ErgoExecDetachedInfo ergo_exec_detached_into_detached(ErgoDetachedRun *d);
void ergo_exec_detached_close(ErgoDetachedRun *d);

/* ergo_task.c's, which this link does not hold: Mach-O's ld refuses a weak
   declaration no linked file defines as undefined at a static link. */
void ergo_unwind_stop(void) {}

static int failures;

#define LAW(name, cond)                                                                    \
    do {                                                                                   \
        if (!(cond)) {                                                                     \
            fprintf(stderr, "ergo_exec_detach_darwin_test: LAW %s failed (line %d)\n", name, __LINE__); \
            failures++;                                                                    \
        }                                                                                  \
    } while (0)

static bool text_is(ErgoStr s, const char *want) {
    return s.len == (int64_t)strlen(want) && (s.len == 0 || memcmp(s.ptr, want, (size_t)s.len) == 0);
}

static bool fd_open(int fd) { return fcntl(fd, F_GETFD) >= 0; }
static bool fd_gone(int fd) { return fcntl(fd, F_GETFD) < 0 && errno == EBADF; }

int main(void) {
    int hold[2], in[2], out[2], err[2], err2[2];
    if (pipe(hold) != 0 || pipe(in) != 0 || pipe(out) != 0 || pipe(err) != 0 || pipe(err2) != 0) {
        perror("ergo_exec_detach_darwin_test: pipe");
        return 1;
    }
    /* The detached process: ends with status 7 when hold's writer closes. */
    pid_t child = fork();
    if (child == 0) {
        char b;
        (void)close(hold[1]);
        while (read(hold[0], &b, 1) > 0) {
        }
        _exit(7);
    }
    LAW("Fork", child > 0);

    ErgoDetachedRun *d = ergo_exec_detached_new(child, 4242, ERGO_STR_LIT("worker"), ERGO_STR_LIT("buf-out"), ERGO_STR_LIT("buf-err"), in[1], out[0], err[0]);
    ErgoExecDetachedInfo info = ergo_exec_detached_info(d);
    LAW("Info", info.pid == child && info.start == 4242 && text_is(info.name, "worker"));
    LAW("Buffered", text_is(ergo_exec_detached_buffered_stdout(d), "buf-out") && text_is(ergo_exec_detached_buffered_stderr(d), "buf-err"));
    LAW("TakeStdoutOnce", ergo_exec_detached_take_stdout(d) == out[0] && ergo_exec_detached_take_stdout(d) == -1);
    ergo_exec_detached_close(d);
    LAW("CloseClosesUntaken", fd_gone(in[1]) && fd_gone(err[0]));
    LAW("CloseLeavesTaken", fd_open(out[0]));
    LAW("TakeAfterClose", ergo_exec_detached_take_stdin(d) == -1 && ergo_exec_detached_take_stdout(d) == -1 && ergo_exec_detached_take_stderr(d) == -1);
    char buf[8] = {0};
    LAW("TakenStillReads", write(out[1], "live-out", 8) == 8 && read(out[0], buf, 8) == 8 && memcmp(buf, "live-out", 8) == 0);
    ergo_exec_detached_close(d);
    LAW("CloseTwice", fd_open(out[0]));

    ErgoDetachedRun *d2 = ergo_exec_detached_new(child, 7, ERGO_STR_LIT("w2"), ERGO_STR_LIT(""), ERGO_STR_LIT(""), -1, -1, err2[0]);
    ErgoExecDetachedInfo info2 = ergo_exec_detached_into_detached(d2);
    LAW("IntoDetached", info2.pid == child && info2.start == 7 && text_is(info2.name, "w2"));
    LAW("IntoDetachedClosesUntaken", fd_gone(err2[0]) && ergo_exec_detached_take_stderr(d2) == -1);

    (void)close(hold[1]);
    int status = 0;
    pid_t w;
    do {
        w = waitpid(child, &status, 0);
    } while (w < 0 && errno == EINTR);
    LAW("ChildOutlivesBoth", w == child && WIFEXITED(status) && WEXITSTATUS(status) == 7);
    if (failures != 0) {
        fprintf(stderr, "ergo_exec_detach_darwin_test: %d laws failed\n", failures);
        return 1;
    }
    printf("ergo_exec_detach_darwin_test: all laws hold\n");
    return 0;
}
