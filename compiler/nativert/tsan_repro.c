/* Temporary (NB-5A r6): the smallest program that crashes TSan on macOS.
   A fiber calls close(dup(2)): TSan's close interceptor stores the stack
   (FdClose -> CurrentStackId -> StackDepotPut).
     1: ucontext, one thread, a TSan fiber; nothing of ours.
     2: our scheduler, one worker, the root fiber closes.
     3: our scheduler, four workers, 64 fibers close.
   Run one mode per process. */
#define _XOPEN_SOURCE 600
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <ucontext.h>
#include <sys/mman.h>
#include <sanitizer/tsan_interface.h>

#include "sched.h"

static ucontext_t main_uc, fib_uc;
static void *main_fiber, *fib_fiber;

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
        void *stk = mmap(NULL, sz, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
        fib_fiber = __tsan_create_fiber(0);
        getcontext(&fib_uc);
        fib_uc.uc_stack.ss_sp = stk;
        fib_uc.uc_stack.ss_size = sz;
        fib_uc.uc_link = &main_uc;
        makecontext(&fib_uc, fib_fn, 0);
        __tsan_switch_to_fiber(fib_fiber, 0);
        swapcontext(&main_uc, &fib_uc);
        __tsan_destroy_fiber(fib_fiber);
        munmap(stk, sz);
    }
    return 0;
}

static void closer(void *arg) {
    (void)arg;
    int fd = dup(2);
    close(fd);
}

static void root(void *arg) {
    int n = (int)(intptr_t)arg;
    if (n <= 1) {
        closer(NULL);
        return;
    }
    ErgoFiber *fs[64];
    for (int i = 0; i < 64; i++) {
        fs[i] = ergo_spawn(closer, NULL);
    }
    for (int i = 0; i < 64; i++) {
        (void)ergo_join(fs[i]);
    }
}

int main(int argc, char **argv) {
    int mode = argc > 1 ? atoi(argv[1]) : 1;
    if (mode == 1) {
        return mode_uc();
    }
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = mode == 2 ? 1u : 4u;
    return ergo_sched_run(&c, root, (void *)(intptr_t)(mode == 2 ? 1 : 64), NULL) != 0;
}
