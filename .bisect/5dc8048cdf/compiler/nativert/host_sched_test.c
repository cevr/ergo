/* host_sched_test.c: standard input under the scheduler (make
   test-host-sched). A read of standard input on a fiber is the reactor's
   read, so the fiber's stop cancels it.

   Law StdinReadStopsWithItsFiber: a fiber whose line read waits on an
   empty pipe at fd 0 (two bytes of an unfinished line already held) is
   stopped; it joins ERGO_FIBER_STOPPED, its read answers no line with
   ECANCELED, and no byte is lost: after the scheduler ends, the line
   finished later reads whole, every block dropped. */

#define _GNU_SOURCE
#include <errno.h>
#include <stdatomic.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

#include "fiber.h"

typedef struct { ErgoStr v; int64_t ok; int64_t err; } ErgoHostLine;
ErgoHostLine ergo_io_line(void);

static int bad;

#define CHECK(c)                                                       \
    do {                                                               \
        if (!(c)) {                                                    \
            fprintf(stderr, "%s:%d: CHECK(%s)\n", __FILE__, __LINE__, #c); \
            bad = 1;                                                   \
        }                                                              \
    } while (0)

static void drop_text(ErgoStr s) { ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL); }

typedef struct {
    _Atomic uint32_t started;
    ErgoHostLine line;
} Reader;

static void reader(void *arg) {
    Reader *r = arg;
    atomic_store(&r->started, 1u);
    r->line = ergo_io_line();
}

static void stop_main(void *arg) {
    (void)arg;
    Reader r;
    memset(&r, 0, sizeof r);
    ErgoFiber *f = ergo_spawn(reader, &r);
    while (atomic_load(&r.started) == 0u) {
        ergo_yield();
    }
    /* Until its worker has parked it in the read of the empty pipe. */
    while (atomic_load(&f->state) != ERGO_FIBER_PARKED) {
        ergo_yield();
    }
    ergo_fiber_stop(f);
    ErgoFiberResult fr = ergo_join(f);
    CHECK(fr.status == ERGO_FIBER_STOPPED);
    CHECK(r.line.ok == 0 && r.line.err == ECANCELED && r.line.v.len == 0);
    drop_text(r.line.v);
}

int main(void) {
    int p[2];
    CHECK(pipe(p) == 0);
    CHECK(dup2(p[0], 0) == 0);
    close(p[0]);
    CHECK(write(p[1], "ab", 2) == 2);
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = 2;
    CHECK(ergo_sched_run(&c, stop_main, NULL, NULL) == 0);
    /* Off a fiber: the read system call, which finds the held bytes. */
    CHECK(write(p[1], "c\nd", 3) == 3);
    close(p[1]);
    ErgoHostLine l = ergo_io_line();
    CHECK(l.ok == 1 && l.v.len == 3 && memcmp(l.v.ptr, "abc", 3) == 0);
    drop_text(l.v);
    l = ergo_io_line();
    CHECK(l.ok == 1 && l.v.len == 1 && l.v.ptr[0] == 'd');
    drop_text(l.v);
    l = ergo_io_line();
    CHECK(l.ok == 0 && l.err == 0);
    drop_text(l.v);
    if (bad) {
        fprintf(stderr, "host sched laws fail\n");
        return 1;
    }
    printf("host sched laws pass\n");
    return 0;
}
