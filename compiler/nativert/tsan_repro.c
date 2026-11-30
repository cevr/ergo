/* Temporary (NB-5A r6): the smallest program that crashes TSan on macOS.
   A fiber calls close: TSan's close interceptor stores the stack
   (FdClose -> CurrentStackId -> StackDepotPut). One mode per process.
     1: ucontext, one thread, a TSan fiber; nothing of ours.
     2: our scheduler, one worker, the root fiber closes.
     3: our scheduler, four workers, 64 fibers close.
     4: four workers, 64 fibers each yield 800 times, then close.
     5: four workers, 32 pairs of fibers ping-pong 200 bytes over a pipe
        pair with ergo_io_read/ergo_io_write, then ergo_io_close.
     6: as 5 with one worker.
     7: as 5, but each fiber closes with close(2) itself.
     8: as 4, but each fiber sleeps 0 ns (ergo_sleep) 800 times. */
#define _XOPEN_SOURCE 600
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <ucontext.h>
#include <sanitizer/tsan_interface.h>

#include "sched.h"

static ucontext_t main_uc, fib_uc;
static void *main_fiber, *fib_fiber;
static int mode;

static void fib_fn(void) {
    int fd = dup(2);
    close(fd);
    __tsan_switch_to_fiber(main_fiber, 0);
    swapcontext(&fib_uc, &main_uc);
}

static int mode_uc(void) {
    main_fiber = __tsan_get_current_fiber();
    for (int i = 0; i < 100; i++) {
        size_t sz = 256u * 1024u;
        void *stk = malloc(sz);
        fib_fiber = __tsan_create_fiber(0);
        getcontext(&fib_uc);
        fib_uc.uc_stack.ss_sp = stk;
        fib_uc.uc_stack.ss_size = sz;
        fib_uc.uc_link = &main_uc;
        makecontext(&fib_uc, fib_fn, 0);
        __tsan_switch_to_fiber(fib_fiber, 0);
        swapcontext(&main_uc, &fib_uc);
        __tsan_destroy_fiber(fib_fiber);
        free(stk);
    }
    return 0;
}

static void closer(void *arg) {
    (void)arg;
    if (mode == 4 || mode == 8) {
        for (int i = 0; i < 800; i++) {
            if (mode == 4) {
                ergo_yield();
            } else {
                (void)ergo_sleep(0u);
            }
        }
    }
    int fd = dup(2);
    close(fd);
}

typedef struct Pong {
    int rfd, wfd;
    int lead;
} Pong;

static void pong(void *arg) {
    Pong *p = (Pong *)arg;
    char b = 'x';
    for (int i = 0; i < 200; i++) {
        if (p->lead) {
            (void)ergo_io_write(p->wfd, &b, 1u, -1);
            (void)ergo_io_read(p->rfd, &b, 1u, -1);
        } else {
            (void)ergo_io_read(p->rfd, &b, 1u, -1);
            (void)ergo_io_write(p->wfd, &b, 1u, -1);
        }
    }
    if (mode == 7) {
        close(p->rfd);
        close(p->wfd);
    } else {
        (void)ergo_io_close(p->rfd);
        (void)ergo_io_close(p->wfd);
    }
}

static void root(void *arg) {
    (void)arg;
    if (mode == 2) {
        closer(NULL);
        return;
    }
    ErgoFiber *fs[64];
    Pong ps[64];
    for (int i = 0; i < 64; i += 2) {
        int a[2], b[2];
        if (pipe(a) != 0 || pipe(b) != 0) {
            abort();
        }
        ps[i] = (Pong){b[0], a[1], 1};
        ps[i + 1] = (Pong){a[0], b[1], 0};
    }
    for (int i = 0; i < 64; i++) {
        fs[i] = mode >= 5 && mode <= 7 ? ergo_spawn(pong, &ps[i]) : ergo_spawn(closer, NULL);
    }
    for (int i = 0; i < 64; i++) {
        (void)ergo_join(fs[i]);
    }
}

int main(int argc, char **argv) {
    mode = argc > 1 ? atoi(argv[1]) : 1;
    if (mode == 1) {
        return mode_uc();
    }
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = mode == 2 || mode == 6 ? 1u : 4u;
    return ergo_sched_run(&c, root, NULL, NULL) != 0;
}
