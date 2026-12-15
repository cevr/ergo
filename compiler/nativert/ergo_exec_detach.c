/* ergo_exec_detach.c: std exec's DetachedRun (Running.Detach's result,
   std/exec/exec.ergo and std/exec/pty.ergo; its Go twin is
   runtime/v1/exec's DetachedRun in exec_pty.go). A detached process's
   identity, the stdout and stderr bytes buffered before Detach ran, and
   its live stdin, stdout and stderr descriptors. TakeStdin, TakeStdout
   and TakeStderr each hand their descriptor to the caller at most once;
   Close and IntoDetached close only the descriptors nobody took and
   never signal the detached pid, so the child outlives both.

   Freestanding Linux only, like ergo_exec.c: direct system calls through
   ergo_sys_call6, one-shot handoff by atomic exchange on each fd slot. */

#include "ergo_rt.h"

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
uint8_t *ergo_host_block(int64_t cap);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

#if defined(__linux__) && defined(__x86_64__)
enum { XD_CLOSE = 3 };
#elif defined(__linux__) && defined(__aarch64__)
enum { XD_CLOSE = 57 };
#else
#error "ergo_exec_detach: direct system calls are Linux only; this target is not supported yet"
#endif

/* The durable identity of the detached process (std exec's Detached:
   Pid, Start, Name). */
typedef struct {
    int64_t pid, start;
    ErgoStr name;
} ErgoExecDetachedInfo;

/* A DetachedRun: the detached identity, the buffered streams, and the
   three live fd slots (-1 once taken or closed). */
typedef struct ErgoDetachedRun {
    int64_t pid;
    int64_t start;
    ErgoStr name;
    ErgoStr buffered_stdout;
    ErgoStr buffered_stderr;
    int32_t stdin_fd;
    int32_t stdout_fd;
    int32_t stderr_fd;
} ErgoDetachedRun;

static ErgoStr copy_text(ErgoStr s) {
    if (s.len <= 0) {
        ErgoStr empty = {NULL, 0};
        return empty;
    }
    return ergo_host_text(s.ptr, s.len);
}

static void sys_close_fd(int32_t fd) {
    if (fd >= 0) {
        (void)ergo_sys_call6(XD_CLOSE, fd, 0, 0, 0, 0, 0);
    }
}

/* A new DetachedRun for pid/start/name with the given buffered bytes and
   live fds (any may be -1 for absent). The texts are copied; the fds are
   adopted. */
ErgoDetachedRun *ergo_exec_detached_new(int64_t pid, int64_t start, ErgoStr name, ErgoStr buffered_stdout, ErgoStr buffered_stderr, int32_t stdin_fd, int32_t stdout_fd, int32_t stderr_fd) {
    ErgoDetachedRun *d = (ErgoDetachedRun *)ergo_alloc(sizeof(ErgoDetachedRun));
    d->pid = pid;
    d->start = start;
    d->name = copy_text(name);
    d->buffered_stdout = copy_text(buffered_stdout);
    d->buffered_stderr = copy_text(buffered_stderr);
    d->stdin_fd = stdin_fd;
    d->stdout_fd = stdout_fd;
    d->stderr_fd = stderr_fd;
    return d;
}

/* The durable Detached handle. */
ErgoExecDetachedInfo ergo_exec_detached_info(const ErgoDetachedRun *d) {
    ErgoExecDetachedInfo info = {0, 0, {NULL, 0}};
    if (d == NULL) {
        return info;
    }
    info.pid = d->pid;
    info.start = d->start;
    info.name = d->name;
    return info;
}

/* Stdout bytes buffered before Detach ran. */
ErgoStr ergo_exec_detached_buffered_stdout(const ErgoDetachedRun *d) {
    ErgoStr empty = {NULL, 0};
    return d == NULL ? empty : d->buffered_stdout;
}

/* Stderr bytes buffered before Detach ran. */
ErgoStr ergo_exec_detached_buffered_stderr(const ErgoDetachedRun *d) {
    ErgoStr empty = {NULL, 0};
    return d == NULL ? empty : d->buffered_stderr;
}

/* The child's stdin descriptor, handed out at most once and only while
   untaken: the exchange makes the first caller its owner, later callers
   (and any take after Close or IntoDetached) get -1. */
int32_t ergo_exec_detached_take_stdin(ErgoDetachedRun *d) {
    if (d == NULL) {
        return -1;
    }
    return __atomic_exchange_n(&d->stdin_fd, -1, __ATOMIC_ACQ_REL);
}

/* The child's stdout descriptor, handed out at most once, as take_stdin. */
int32_t ergo_exec_detached_take_stdout(ErgoDetachedRun *d) {
    if (d == NULL) {
        return -1;
    }
    return __atomic_exchange_n(&d->stdout_fd, -1, __ATOMIC_ACQ_REL);
}

/* The child's stderr descriptor, handed out at most once, as take_stdin. */
int32_t ergo_exec_detached_take_stderr(ErgoDetachedRun *d) {
    if (d == NULL) {
        return -1;
    }
    return __atomic_exchange_n(&d->stderr_fd, -1, __ATOMIC_ACQ_REL);
}

/* Close every fd nobody took (each slot exchanged to -1 first, so a
   racing take either wins the descriptor or gets -1, never a closed
   one the caller then uses) and touch nothing else: taken descriptors
   stay open in their caller's hands, and pid is never signalled. */
static void close_untaken(ErgoDetachedRun *d) {
    int32_t stdin_fd = __atomic_exchange_n(&d->stdin_fd, -1, __ATOMIC_ACQ_REL);
    int32_t stdout_fd = __atomic_exchange_n(&d->stdout_fd, -1, __ATOMIC_ACQ_REL);
    int32_t stderr_fd = __atomic_exchange_n(&d->stderr_fd, -1, __ATOMIC_ACQ_REL);
    sys_close_fd(stdin_fd);
    sys_close_fd(stdout_fd);
    sys_close_fd(stderr_fd);
}

/* Close any untaken descriptor; the detached process is unaffected.
   Idempotent. */
void ergo_exec_detached_close(ErgoDetachedRun *d) {
    if (d == NULL) {
        return;
    }
    close_untaken(d);
}

/* Close any untaken descriptor and give back the plain identity. */
ErgoExecDetachedInfo ergo_exec_detached_into_detached(ErgoDetachedRun *d) {
    ErgoExecDetachedInfo info = ergo_exec_detached_info(d);
    if (d != NULL) {
        close_untaken(d);
    }
    return info;
}
