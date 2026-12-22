#include "ergo_os.h"

/* Standard output as runtime/v1's writeStdout keeps it (stdout.go;
   stdlib.md io 11): direct on a terminal, else held in one buffer of
   ERGO_STDOUT_CHUNK bytes that reaches the host when it would pass that
   size, before any other write (standard error's included), before the
   program waits (a read of standard input, a sleep, a fiber's park, the
   network, a lock), and at its exit (ergo_stdout_flush). Workers share it
   under one lock (NB-5A r7): a print is whole, and prints keep their
   order per thread. */
static struct {
    bool decided;
    bool direct;
    int64_t len;
    uint64_t bytes;
    uint64_t writes;
    uint64_t points;
    uint8_t buf[ERGO_STDOUT_CHUNK];
} out;

static int64_t host_write(int32_t fd, const uint8_t *p, int64_t n) {
    int64_t done = 0;
    while (done < n) {
        int64_t w = ergo_sys_write(fd, p + done, (size_t)(n - done));
        if (w == -ERGO_SYS_EINTR) {
            continue;
        }
        if (w < 0) {
            return done > 0 ? done : -1;
        }
        if (w == 0) {
            break;
        }
        done += w;
    }
    return done;
}

static void stdout_write(const uint8_t *p, int64_t n) {
    out.writes++;
    (void)host_write(1, p, n);
}

static ErgoLock out_mu = ERGO_LOCK_INIT;

/* 1 while the buffer holds bytes (rt.OutputHeld): a flush point with
   nothing held is one load. A thread sees its own prints; a print on
   another worker is flushed by that worker's own wait. */
static _Atomic uint32_t out_held;

static void flush_locked(void) {
    if (out.len > 0) {
        stdout_write(out.buf, out.len);
        out.len = 0;
    }
    atomic_store_explicit(&out_held, 0u, memory_order_relaxed);
}

/* A flush point: call it before a wait of the program, never from a
   signal handler. */
void ergo_stdout_flush(void) {
    if (atomic_load_explicit(&out_held, memory_order_relaxed) == 0u) {
        return;
    }
    ergo_lock(&out_mu);
    if (out.len > 0) {
        out.points++;
    }
    flush_locked();
    ergo_unlock(&out_mu);
}

int64_t ergo_write(int32_t fd, const uint8_t *p, int64_t n) {
    ergo_lock(&out_mu);
    if (out.len > 0) {
        out.points++;
    }
    flush_locked();
    int64_t r = host_write(fd, p, n);
    ergo_unlock(&out_mu);
    return r;
}

/* std io's Errors Eprint (runtime/v1 IOEprint): text on standard error,
   after what standard output holds (ergo_write flushes it first). */
void ergo_io_eprint(const uint8_t *p, int64_t n) { (void)ergo_write(2, p, n); }

/* std io's Errors IsTerminal (runtime/v1 IOStderrIsTerminal). */
int64_t ergo_io_stderr_is_terminal(void) {
    return ergo_sys_is_terminal(2) ? 1 : 0;
}

int64_t ergo_io_stdin_is_terminal(void) {
    return ergo_sys_is_terminal(0) ? 1 : 0;
}

int64_t ergo_io_is_terminal(void) {
    return ergo_sys_is_terminal(1) ? 1 : 0;
}

static void print_locked(const uint8_t *p, int64_t n) {
    if (!out.decided) {
        out.direct = ergo_sys_is_terminal(1);
        out.decided = true;
    }
    out.bytes += (uint64_t)n;
    if (out.direct) {
        stdout_write(p, n);
        return;
    }
    if (out.len + n > ERGO_STDOUT_CHUNK) {
        flush_locked();
        if (n >= ERGO_STDOUT_CHUNK) {
            stdout_write(p, n);
            return;
        }
    }
    for (int64_t i = 0; i < n; i++) {
        out.buf[out.len + i] = p[i];
    }
    out.len += n;
    if (out.len > 0) {
        atomic_store_explicit(&out_held, 1u, memory_order_relaxed);
    }
}

void ergo_io_print(const uint8_t *p, int64_t n) {
    ergo_lock(&out_mu);
    print_locked(p, n);
    ergo_unlock(&out_mu);
}

int64_t ergo_stdout_over_budget(void) {
    ergo_lock(&out_mu);
    int64_t over = !out.direct && out.writes > out.bytes / ERGO_STDOUT_CHUNK + out.points + 1u;
    ergo_unlock(&out_mu);
    return over;
}
