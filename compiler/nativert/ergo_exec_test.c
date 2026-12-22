/* ergo_exec_test.c: the driver of ergo_exec.c's Running primitives
   (std exec's Start, its Running and Script's replay; the t row kind
   running). The Makefile's test-exec-running builds it under ASan and
   UBSan with the host driver's sources (HOST_SRCS) and compares its
   answers on testdata/exec-running/script with the ones recorded from the
   Go twins (testdata/exec-running/want). runtime/v1/exec's
   TestNativeExecRunningAgreesWithGo compares the two live.

   Lines "OP HEX..." on standard input, each argument hex-encoded:
     start ROOT IA GRACE REQ   ergo_exec_start (IA "1" interactive, GRACE
                               decimal nanoseconds); the new handle is the
                               current one: S kind errno which text
     replay STATUS CALLER T E...  ergo_exec_replay of the texts T, each
                               from standard error when its E is "1"
     reader                    the current handle's view (ergo_exec_running_reader),
                               which next and unread act on from then on
     next                      C ok stderr text
     drain                     next to the end: D stdout's bytes joined,
                               stderr's, the count of end chunks
     unread TEXT E             puts TEXT back (E "1" standard error)
     pid                       P whether the pid is above 0
     wait, stop                W status
     close                     Z
     await PATH                reads the fifo PATH to its end: R 1
     write TEXT, closein       I kind errno name reason
   Texts print as LEN:BYTES. Every handle is dropped at the end. */
#ifndef ERGO_EXEC_FREESTANDING
#include <errno.h>
#include <fcntl.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include "ergo_rt.h"

extern int64_t ergo_exec_pty_open(int64_t *master_fd, char *slave_path, int64_t slave_cap);
extern int64_t ergo_exec_pty_size(int64_t fd, int64_t *rows, int64_t *cols, int64_t *xpixels, int64_t *ypixels);
extern int64_t ergo_exec_pty_resize(int64_t fd, int64_t rows, int64_t cols, int64_t xpixels, int64_t ypixels);
extern int64_t ergo_exec_fd_read(int64_t fd, uint8_t *buf, int64_t cap, int64_t *nread);
extern int64_t ergo_exec_fd_write(int64_t fd, const uint8_t *buf, int64_t len, int64_t *nwritten);
extern int64_t ergo_exec_fd_dup(int64_t fd, int64_t *new_fd);
extern int64_t ergo_exec_fd_close(int64_t fd);

#define LAW(name, cond)                                                                 \
    do {                                                                                \
        if (!(cond)) {                                                                  \
            fprintf(stderr, "ergo_exec_test: LAW %s failed (line %d)\n", name, __LINE__); \
            failures++;                                                                 \
        }                                                                               \
    } while (0)

static int read_exact_fd(int64_t fd, uint8_t *buf, int64_t want) {
    int64_t got = 0;
    while (got < want) {
        int64_t nr = 0;
        int64_t err = ergo_exec_fd_read(fd, buf + got, want - got, &nr);
        if (err != 0 || nr <= 0) {
            return -1;
        }
        got += nr;
    }
    return 0;
}

static int test_pty_laws(void) {
    int failures = 0;
    int64_t master = -1;
    char slave_path[128];
    char tiny[4];

    LAW("PtyOpenRejectsSmallBuffer", ergo_exec_pty_open(&master, tiny, (int64_t)sizeof tiny) == ERANGE && master == -1);
    LAW("PtyOpenRejectsNullArgs", ergo_exec_pty_open(NULL, slave_path, (int64_t)sizeof slave_path) == EINVAL);

    int64_t err = ergo_exec_pty_open(&master, slave_path, (int64_t)sizeof slave_path);
    LAW("PtyOpenGivesMasterAndDevPtsPath", err == 0 && master >= 0 && strncmp(slave_path, "/dev/pts/", 9) == 0);
    if (err != 0 || master < 0) {
        return 1;
    }

    int mflags = fcntl((int)master, F_GETFD);
    LAW("PtyOpenSetsCloexecOnMaster", mflags >= 0 && (mflags & FD_CLOEXEC) != 0);

    LAW("PtyResizeRejectsOutOfBounds",
        ergo_exec_pty_resize(master, 0, 80, 0, 0) == EINVAL &&
        ergo_exec_pty_resize(master, 24, 0, 0, 0) == EINVAL &&
        ergo_exec_pty_resize(master, 24, 65536, 0, 0) == EINVAL &&
        ergo_exec_pty_resize(master, 24, 80, -1, 0) == EINVAL);

    err = ergo_exec_pty_resize(master, 43, 132, 1056, 688);
    LAW("PtyResizeAcceptsNonSquareDimensions", err == 0);

    int64_t rows = 0, cols = 0, xp = 0, yp = 0;
    err = ergo_exec_pty_size(master, &rows, &cols, &xp, &yp);
    LAW("PtySizeMatchesResizedRowsColsAndPixels",
        err == 0 && rows == 43 && cols == 132 && xp == 1056 && yp == 688);

    int64_t slave = (int64_t)open(slave_path, O_RDWR | O_NOCTTY);
    LAW("PtySlavePathOpens", slave >= 0);
    if (slave < 0) {
        (void)ergo_exec_fd_close(master);
        return 1;
    }

    int64_t srows = 0, scols = 0, sxp = 0, syp = 0;
    err = ergo_exec_pty_size(slave, &srows, &scols, &sxp, &syp);
    LAW("PtySlaveObservesResizedWinsize",
        err == 0 && srows == 43 && scols == 132 && sxp == 1056 && syp == 688);

    static const uint8_t msg[] = "pty-echo";
    int64_t nw = 0;
    err = ergo_exec_fd_write(slave, msg, (int64_t)(sizeof msg - 1), &nw);
    LAW("PtySlaveWriteSucceeds", err == 0 && nw == (int64_t)(sizeof msg - 1));

    uint8_t rbuf[32];
    LAW("PtyMasterReadsEchoedSlaveBytes",
        read_exact_fd(master, rbuf, (int64_t)(sizeof msg - 1)) == 0 &&
        memcmp(rbuf, msg, sizeof msg - 1) == 0);

    int64_t dup_fd = -1;
    err = ergo_exec_fd_dup(master, &dup_fd);
    LAW("FdDupDuplicatesWithValidDescriptor", err == 0 && dup_fd >= 0 && dup_fd != master);
    int dflags = dup_fd >= 0 ? fcntl((int)dup_fd, F_GETFD) : -1;
    LAW("FdDupSetsCloexecFlag", dflags >= 0 && (dflags & FD_CLOEXEC) != 0);

    err = ergo_exec_fd_close(master);
    LAW("FdCloseSucceedsOnOpenMaster", err == 0);

    int64_t bad_nr = 0, bad_nw = 0, bad_dup = -1;
    LAW("ClosedMasterReturnsEbadf",
        ergo_exec_fd_close(master) == EBADF &&
        ergo_exec_pty_size(master, &rows, &cols, &xp, &yp) == EBADF &&
        ergo_exec_pty_resize(master, 24, 80, 0, 0) == EBADF &&
        ergo_exec_fd_read(master, rbuf, 1, &bad_nr) == EBADF &&
        ergo_exec_fd_write(master, msg, 1, &bad_nw) == EBADF &&
        ergo_exec_fd_dup(master, &bad_dup) == EBADF);

    static const uint8_t msg2[] = "via-dup";
    nw = 0;
    err = ergo_exec_fd_write(slave, msg2, (int64_t)(sizeof msg2 - 1), &nw);
    LAW("PtyDupSurvivesOriginalClose",
        err == 0 && nw == (int64_t)(sizeof msg2 - 1) &&
        read_exact_fd(dup_fd, rbuf, (int64_t)(sizeof msg2 - 1)) == 0 &&
        memcmp(rbuf, msg2, sizeof msg2 - 1) == 0);

    LAW("FdCloseSucceedsOnSlaveAndDup",
        ergo_exec_fd_close(slave) == 0 &&
        ergo_exec_fd_close(dup_fd) == 0);

    LAW("ClosedDupAndSlaveReturnEbadf",
        ergo_exec_fd_read(dup_fd, rbuf, 1, &bad_nr) == EBADF &&
        ergo_exec_fd_close(dup_fd) == EBADF &&
        ergo_exec_pty_size(dup_fd, &rows, &cols, &xp, &yp) == EBADF &&
        ergo_exec_fd_close(slave) == EBADF);

    return failures != 0 ? 1 : 0;
}

static int hexval(int c) {
    if (c >= '0' && c <= '9') {
        return c - '0';
    }
    if (c >= 'a' && c <= 'f') {
        return c - 'a' + 10;
    }
    return -1;
}

enum { ARG_MAX_BYTES = 1 << 16, ARGS = 16 };

/* Decodes the hex text h (up to a space or the line's end) into out; its
   length, or -1. */
static int64_t unhex(const char *h, int64_t hn, uint8_t *out) {
    if (hn % 2 != 0 || hn / 2 > ARG_MAX_BYTES) {
        return -1;
    }
    for (int64_t i = 0; i < hn / 2; i++) {
        int a = hexval(h[2 * i]), b = hexval(h[2 * i + 1]);
        if (a < 0 || b < 0) {
            return -1;
        }
        out[i] = (uint8_t)(a * 16 + b);
    }
    return hn / 2;
}

static void put_text(ErgoStr s) {
    printf(" %lld:", (long long)s.len);
    fwrite(s.ptr, 1, (size_t)s.len, stdout);
}

static void drop_text(ErgoStr s) {
    if (s.ptr != NULL) {
        ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL);
    }
}

static uint8_t arg[ARGS][ARG_MAX_BYTES];
static int64_t argn[ARGS];
static void *held[1024];
static int64_t nheld;

static void *keep(void *h) {
    if (nheld == (int64_t)(sizeof held / sizeof held[0])) {
        fprintf(stderr, "too many handles\n");
        exit(2);
    }
    held[nheld++] = h;
    return h;
}

static bool is1(int i) { return argn[i] == 1 && arg[i][0] == '1'; }

static int64_t num(int i) {
    char b[32];
    int64_t n = argn[i] < 31 ? argn[i] : 31;
    memcpy(b, arg[i], (size_t)n);
    b[n] = 0;
    return strtoll(b, NULL, 10);
}

static void put_stdin(ErgoExecStdin s) {
    printf("I %lld %lld", (long long)s.kind, (long long)s.errnum);
    put_text(s.name);
    put_text(s.reason);
    printf("\n");
    drop_text(s.name);
    drop_text(s.reason);
}

int main(void) {
    static char line[2 * ARGS * ARG_MAX_BYTES + 64];
    void *cur = NULL, *rd = NULL;
    while (fgets(line, sizeof line, stdin) != NULL) {
        char *op = line;
        char *p = strchr(line, ' ');
        int na = 0;
        if (p == NULL) {
            line[strcspn(line, "\n")] = 0;
        } else {
            *p++ = 0;
            while (*p != 0 && *p != '\n' && na < ARGS) {
                int64_t hn = (int64_t)strcspn(p, " \n");
                argn[na] = unhex(p, hn, arg[na]);
                if (argn[na] < 0) {
                    fprintf(stderr, "bad hex\n");
                    return 2;
                }
                na++;
                p += hn;
                if (*p == ' ') {
                    p++;
                }
            }
        }
        if (strcmp(op, "start") == 0) {
            ErgoStr req = {arg[3], argn[3]};
            ErgoExecStart s = ergo_exec_start(arg[0], argn[0], is1(1), num(2), req);
            cur = rd = keep(s.h);
            printf("S %lld %lld %lld", (long long)s.kind, (long long)s.errnum, (long long)s.which);
            put_text(s.text);
            printf("\n");
            drop_text(s.text);
        } else if (strcmp(op, "replay") == 0) {
            int64_t n = (na - 2) / 2;
            ErgoStr texts[ARGS];
            int64_t errs[ARGS];
            for (int64_t i = 0; i < n; i++) {
                texts[i].ptr = arg[2 + 2 * i];
                texts[i].len = argn[2 + 2 * i];
                errs[i] = is1((int)(3 + 2 * i)) ? 1 : 0;
            }
            cur = rd = keep(ergo_exec_replay(texts, n, n, errs, n, n, num(0), is1(1)));
            printf("R\n");
        } else if (strcmp(op, "reader") == 0) {
            rd = keep(ergo_exec_running_reader(cur));
            printf("V\n");
        } else if (strcmp(op, "next") == 0) {
            ErgoExecNext c = ergo_exec_running_next(rd);
            printf("C %d %d", c.ok ? 1 : 0, c.stderr_ ? 1 : 0);
            put_text(c.text);
            printf("\n");
            drop_text(c.text);
        } else if (strcmp(op, "drain") == 0) {
            static uint8_t got[2][ARG_MAX_BYTES];
            int64_t gn[2] = {0, 0}, ends = 0;
            for (;;) {
                ErgoExecNext c = ergo_exec_running_next(rd);
                if (!c.ok) {
                    drop_text(c.text);
                    break;
                }
                int s = c.stderr_ ? 1 : 0;
                int64_t k = c.text.len < ARG_MAX_BYTES - gn[s] ? c.text.len : ARG_MAX_BYTES - gn[s];
                if (k > 0) {
                    memcpy(got[s] + gn[s], c.text.ptr, (size_t)k);
                }
                gn[s] += k;
                ends += c.text.len == 0 ? 1 : 0;
                drop_text(c.text);
            }
            printf("D");
            for (int s = 0; s < 2; s++) {
                printf(" %lld:", (long long)gn[s]);
                fwrite(got[s], 1, (size_t)gn[s], stdout);
            }
            printf(" %lld\n", (long long)ends);
        } else if (strcmp(op, "unread") == 0) {
            ergo_exec_running_unread(rd, arg[0], argn[0], is1(1));
            printf("U\n");
        } else if (strcmp(op, "pid") == 0) {
            printf("P %d\n", ergo_exec_running_pid(cur) > 0 ? 1 : 0);
        } else if (strcmp(op, "wait") == 0) {
            printf("W %lld\n", (long long)ergo_exec_running_wait(cur));
        } else if (strcmp(op, "stop") == 0) {
            printf("W %lld\n", (long long)ergo_exec_running_stop(cur));
        } else if (strcmp(op, "await") == 0) {
            /* A fifo the program writes when it is ready: read to its end. */
            char path[4096];
            int64_t n = argn[0] < 4095 ? argn[0] : 4095;
            memcpy(path, arg[0], (size_t)n);
            path[n] = 0;
            FILE *fp = fopen(path, "r");
            if (fp != NULL) {
                while (fgetc(fp) != EOF) {
                }
                fclose(fp);
            }
            printf("R %d\n", fp != NULL ? 1 : 0);
        } else if (strcmp(op, "close") == 0) {
            ergo_exec_running_close(cur);
            printf("Z\n");
        } else if (strcmp(op, "write") == 0) {
            put_stdin(ergo_exec_running_write_stdin(cur, arg[0], argn[0]));
        } else if (strcmp(op, "closein") == 0) {
            put_stdin(ergo_exec_running_close_stdin(cur));
        } else {
            fprintf(stderr, "no op %s\n", op);
            return 2;
        }
        fflush(stdout);
    }
    for (int64_t i = nheld - 1; i >= 0; i--) {
        ergo_rc_drop(held[i], ergo_exec_running_drop_payload);
    }
    return test_pty_laws();
}
#else /* ERGO_EXEC_FREESTANDING */

/* Freestanding: the laws of ergo_exec.c's detached program primitives
   that runtime/v1/exec's TestNativeExecPrimitivesAgreeWithGo held to their
   Go twins, run by compiler/nativert's ErgoExecTermPrimitivesHold. It
   spawns a sleeping program, checks Alive with its start and with another
   start, kills it with a positive grace and checks that it ended by
   SIGTERM (15, status 143) and that Alive then answers 0. */
#include "ergo_rt.h"

static int g_failures = 0;

static int64_t slen(const char *s) {
    int64_t n = 0;
    while (s[n] != 0) {
        n++;
    }
    return n;
}

static void say(const char *s) { (void)ergo_write(2, (const uint8_t *)s, slen(s)); }

#define LAW(name, cond)                \
    do {                               \
        if (!(cond)) {                 \
            say("ergo_exec_test: " name "\n"); \
            g_failures++;              \
        }                              \
    } while (0)

/* Request fields, as std exec writes them: decimal length, ':', bytes. */
typedef struct {
    uint8_t p[1024];
    int64_t n;
} Buf;

static void add(Buf *b, const char *s) {
    int64_t len = slen(s);
    char d[24];
    int k = 24;
    if (len == 0) {
        d[--k] = '0';
    } else {
        for (int64_t v = len; v > 0; v /= 10) {
            d[--k] = (char)('0' + v % 10);
        }
    }
    int64_t dn = 24 - k;
    __builtin_memcpy(b->p + b->n, d + k, (size_t)dn);
    b->n += dn;
    b->p[b->n++] = ':';
    __builtin_memcpy(b->p + b->n, s, (size_t)len);
    b->n += len;
}

/* Spawns sleep 5 with both sinks discarded and no standard input. */
static ErgoExecSpawn spawn_sleep(void) {
    Buf b = {{0}, 0};
    add(&b, "1");
    add(&b, "");
    add(&b, "0");
    add(&b, "1");
    add(&b, "");
    add(&b, "0");
    add(&b, "sleep");
    add(&b, "");
    add(&b, "");
    add(&b, "/usr/bin:/bin");
    add(&b, "1");
    add(&b, "5");
    add(&b, "PATH=/usr/bin:/bin");
    return ergo_exec_spawn(b.p, b.n);
}

/* ---- ergo_exec_running_exited, and a Wait on a fiber ----
   Each program below ends only when the test ends it, and each wait of
   the test is for an event (/proc/PID/comm's change at an exec, a fiber's
   word, a program's end); SIGALRM only ends a hung run. */
#include "sched.h"
#include "ergo_sysno.h"

/* sh -c script, standard output ToCaller, standard error discarded; the
   standard input a pipe when interactive. */
static void *start_sh(const char *script, bool interactive) {
    Buf b = {{0}, 0};
    add(&b, "3");
    add(&b, "");
    add(&b, "0");
    add(&b, "1");
    add(&b, "");
    add(&b, "0");
    add(&b, "sh");
    add(&b, "");
    add(&b, "");
    add(&b, "/usr/bin:/bin");
    add(&b, "2");
    add(&b, "-c");
    add(&b, script);
    add(&b, "PATH=/usr/bin:/bin");
    ErgoStr req = {b.p, b.n};
    ErgoExecStart s = ergo_exec_start(NULL, 0, interactive, 0, req);
    LAW("running-starts", s.kind == 0 && ergo_exec_running_pid(s.h) > 0);
    ergo_rc_drop((void *)(uintptr_t)s.text.ptr, NULL);
    return s.h;
}

/* Waits until h's program is sleep: its shell has written what stands
   before the exec. */
static void await_sleep(void *h) {
    char path[40] = "/proc/";
    int64_t pid = ergo_exec_running_pid(h), at = 6, div = 1;
    while (pid / div >= 10) {
        div *= 10;
    }
    for (; div > 0; div /= 10) {
        path[at++] = (char)('0' + pid / div % 10);
    }
    __builtin_memcpy(path + at, "/comm", 6);
    char c[8] = {0};
    while (__builtin_memcmp(c, "sleep\n", 6) != 0) {
        int64_t fd = ergo_sys_call6(ERGO_NR_OPENAT, -100, (int64_t)(uintptr_t)path, 0, 0, 0, 0);
        if (fd < 0) {
            return;
        }
        (void)ergo_sys_read((int32_t)fd, (uint8_t *)c, 7);
        (void)ergo_sys_close((int32_t)fd);
    }
}

/* Whether h's next chunk is stdout's and begins with want. */
static bool next_begins(void *h, const char *want) {
    ErgoExecNext c = ergo_exec_running_next(h);
    int64_t n = slen(want);
    bool ok = c.ok && !c.stderr_ && c.text.len >= n && __builtin_memcmp(c.text.ptr, want, (size_t)n) == 0;
    ergo_rc_drop((void *)(uintptr_t)c.text.ptr, NULL);
    return ok;
}

static void laws_exited(void) {
    /* A live program: 0 at once, and what it wrote stays its owner's. */
    void *h = start_sh("echo one; exec sleep 1000", false);
    await_sleep(h);
    LAW("exited-of-a-live-program", ergo_exec_running_exited(h) == 0 && ergo_exec_running_exited(h) == 0);
    LAW("exited-keeps-the-unread-bytes", next_begins(h, "one\n"));
    LAW("stop-after-exited", ergo_exec_running_stop(h) == 137);
    LAW("exited-after-stop", ergo_exec_running_exited(h) == 1);
    ergo_rc_drop(h, ergo_exec_running_drop_payload);

    /* A program that always writes: each look returns, and the chunks kept
       are Go's 64 at most (the run's address space is bounded). */
    h = start_sh("exec yes", false);
    for (int k = 0; k < 100000; k++) {
        LAW("exited-of-a-writer", ergo_exec_running_exited(h) == 0);
    }
    LAW("exited-keeps-a-writers-bytes", next_begins(h, "y\n"));
    LAW("stop-of-a-writer", ergo_exec_running_stop(h) == 137);
    ergo_rc_drop(h, ergo_exec_running_drop_payload);

    /* The end is seen without a Wait, and Wait then gives the status. */
    h = start_sh("exit 7", false);
    while (ergo_exec_running_exited(h) == 0) {
    }
    LAW("wait-after-exited", ergo_exec_running_wait(h) == 7 && ergo_exec_running_exited(h) == 1);
    ergo_rc_drop(h, ergo_exec_running_drop_payload);

    h = ergo_exec_replay(NULL, 0, 0, NULL, 0, 0, 5, false);
    LAW("exited-of-a-replay", ergo_exec_running_exited(h) == 1);
    ergo_rc_drop(h, ergo_exec_running_drop_payload);
}

/* A closure cell as compiler/nb2/emit lays it out, then the task's
   program and what its Wait came to. */
typedef struct WaitClo {
    void *thunk;
    int64_t (*boxed)(void *clo, const void *arg, void *out);
    const ErgoTypeDesc *desc;
    void *h;
} WaitClo;

static int64_t wait_at, wait_status;

static int64_t wait_body(void *clo, const void *arg, void *out) {
    (void)arg;
    ergo_exit_enter();
    wait_at = 1;
    wait_status = ergo_exec_running_wait(((WaitClo *)clo)->h);
    wait_at = 2;
    ergo_exit_leave();
    *(int64_t *)out = wait_status;
    return 0;
}

static void *spawn_wait(void *h) {
    WaitClo *c = (WaitClo *)ergo_rc_alloc(sizeof(WaitClo), 0u, 0u);
    c->thunk = NULL;
    c->boxed = wait_body;
    c->desc = NULL;
    c->h = h;
    wait_at = 0;
    wait_status = -1;
    void *t = ergo_task_spawn(c, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(c);
    /* The one worker comes back here only once Wait parked. */
    while (wait_at == 0) {
        ergo_yield();
    }
    return t;
}

static void wait_main(void *arg) {
    (void)arg;
    /* The other fibers of the worker run while a task waits: this one
       ends the program that is waited for. */
    void *h = start_sh("cat; exit 3", true);
    void *t = spawn_wait(h);
    LAW("a-wait-parks", wait_at == 1);
    ErgoExecStdin e = ergo_exec_running_close_stdin(h);
    ergo_rc_drop((void *)(uintptr_t)e.name.ptr, NULL);
    ergo_rc_drop((void *)(uintptr_t)e.reason.ptr, NULL);
    ergo_task_join(t);
    LAW("a-parked-wait-gives-the-status", wait_at == 2 && wait_status == 3);
    ergo_handle_drop(t);
    ergo_rc_drop(h, ergo_exec_running_drop_payload);

    /* A stop ends the wait where it stands; the program goes on and its
       bytes stay the owner's. */
    h = start_sh("echo one; exec sleep 1000", false);
    await_sleep(h);
    t = spawn_wait(h);
    ergo_task_stop_join(t);
    LAW("a-stop-ends-the-wait", wait_at == 1);
    LAW("a-stopped-wait-leaves-the-program", ergo_exec_running_exited(h) == 0);
    LAW("a-stopped-wait-leaves-the-bytes", next_begins(h, "one\n"));
    ergo_handle_drop(t);
    LAW("stop-after-a-stopped-wait", ergo_exec_running_stop(h) == 137);
    ergo_rc_drop(h, ergo_exec_running_drop_payload);

    /* A program that ended while the wait stood parked: the stop still
       ends the task at the wait, and no line after it runs (this fiber
       does not switch out between the two). */
    h = start_sh("exec sleep 1000", false);
    t = spawn_wait(h);
    LAW("stop-under-a-parked-wait", ergo_exec_running_stop(h) == 137);
    ergo_task_stop_join(t);
    LAW("a-stopped-wait-looks-no-more", wait_at == 1);
    ergo_handle_drop(t);
    ergo_rc_drop(h, ergo_exec_running_drop_payload);
}

static void laws_wait_parks(void) {
    ErgoSchedConfig c = {0};
    c.workers = 1;
    LAW("scheduler-runs", ergo_sched_run(&c, wait_main, NULL, NULL) == 0);
}

int main(void) {
#if defined(__x86_64__)
    (void)ergo_sys_call6(37 /* alarm */, 60, 0, 0, 0, 0, 0);
#endif
    ErgoExecSpawn s = spawn_sleep();
    LAW("spawn", s.kind == 0 && s.pid > 0 && s.start > 0);
    if (s.kind != 0 || s.pid <= 0 || s.start <= 0) {
        say("ergo_exec_test: failed laws\n");
        return 1;
    }
    LAW("alive-while-running", ergo_exec_alive(s.pid, s.start) == 1);
    LAW("alive-other-start", ergo_exec_alive(s.pid, s.start + 1) == 0);
    ergo_exec_kill(s.pid, s.start, 2000000000); /* 2s grace */
    ErgoExecOutcome o = ergo_exec_wait_detached(s.pid, s.start);
    LAW("kill-grace-ends-by-sigterm", o.kind == 1 && o.signal == 15 && o.status == 143);
    LAW("alive-after-end", ergo_exec_alive(s.pid, s.start) == 0);
    if (o.reason.ptr != NULL) {
        ergo_rc_drop((void *)(uintptr_t)o.reason.ptr, NULL);
    }
    laws_exited();
    laws_wait_parks();
    if (g_failures != 0) {
        say("ergo_exec_test: failed laws\n");
        return 1;
    }
    return 0;
}

#endif /* ERGO_EXEC_FREESTANDING */
