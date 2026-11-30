#include "ergo_rt.h"

/* Standard output as runtime/v1's writeStdout keeps it (stdout.go;
   stdlib.md io 11): direct on a terminal, else held in one buffer of
   ERGO_STDOUT_CHUNK bytes that reaches the host when it would pass that
   size, before any other write (standard error's included), and at the
   program's exit (ergo_stdout_flush). One thread: no lock. */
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

void ergo_stdout_flush(void) {
    if (out.len > 0) {
        stdout_write(out.buf, out.len);
        out.len = 0;
    }
}

int64_t ergo_write(int32_t fd, const uint8_t *p, int64_t n) {
    if (out.len > 0) {
        out.points++;
    }
    ergo_stdout_flush();
    return host_write(fd, p, n);
}

int64_t ergo_io_stdin_is_terminal(void) {
    return ergo_sys_is_terminal(0) ? 1 : 0;
}

int64_t ergo_io_is_terminal(void) {
    return ergo_sys_is_terminal(1) ? 1 : 0;
}

void ergo_io_print(const uint8_t *p, int64_t n) {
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
        ergo_stdout_flush();
        if (n >= ERGO_STDOUT_CHUNK) {
            stdout_write(p, n);
            return;
        }
    }
    for (int64_t i = 0; i < n; i++) {
        out.buf[out.len + i] = p[i];
    }
    out.len += n;
}

int64_t ergo_stdout_over_budget(void) {
    return !out.direct && out.writes > out.bytes / ERGO_STDOUT_CHUNK + out.points + 1u;
}
