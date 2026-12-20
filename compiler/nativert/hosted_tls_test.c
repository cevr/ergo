/* The hosted Linux form's thread block (compiler/nativeabi/thread.ergo,
   the hosted Linux form), run: hosted_main.c's main calls ergo_rt_init
   and then this ergo_main, as it calls a program's entry. Thread 0 finds
   its block at the thread pointer plus ergo_linux_tb_offset before any
   other runtime call; two threads ergo_thread_start began, alive at once,
   each find a block of their own the same way; and errno, which lives in
   libc's thread-local storage behind the same thread pointer, is intact
   after the thread writes its block's sched words through the slot (as a
   prologue does) and calls the runtime. */
#define _GNU_SOURCE
#include "ergo_os.h"

#include <errno.h>
#include <pthread.h>
#include <stdio.h>
#include <unistd.h>

static ErgoThreadBlock *through_slot(void) {
    return *(ErgoThreadBlock **)(ergo_linux_tp() + (uintptr_t)ergo_linux_tb_offset);
}

static pthread_barrier_t g_both;

typedef struct Probe {
    ErgoThreadBlock *seen;
    int ok;
} Probe;

static void probe(void *p) {
    Probe *r = (Probe *)p;
    ErgoThreadBlock *b = through_slot();
    /* Both threads hold their blocks here at once: neither has given its
       block back to the pool. */
    (void)pthread_barrier_wait(&g_both);
    errno = 0;
    int bad = close(-1);
    int e = errno;
    if (b != NULL) {
        b->sched.steps_remaining = 7;
        b->sched.steps_remaining -= 1;
    }
    (void)ergo_os_mono_ns();
    r->seen = b;
    r->ok = b != NULL && b == ergo_tb() && b->self == b && b->sched.steps_remaining == 6 &&
            bad == -1 && e == EBADF && errno == EBADF;
}

int ergo_main(int argc, char **argv, char **envp) {
    (void)argc;
    (void)argv;
    (void)envp;
    ErgoThreadBlock *m = through_slot();
    if (m == NULL || m != ergo_tb() || m->self != m) {
        fprintf(stderr, "hosted_tls: thread 0's slot does not hold its block\n");
        return 1;
    }
    if (pthread_barrier_init(&g_both, NULL, 2) != 0) {
        fprintf(stderr, "hosted_tls: barrier\n");
        return 1;
    }
    ErgoThread t1;
    ErgoThread t2;
    Probe p1 = {NULL, 0};
    Probe p2 = {NULL, 0};
    if (ergo_thread_start(&t1, probe, &p1) != 0 || ergo_thread_start(&t2, probe, &p2) != 0) {
        fprintf(stderr, "hosted_tls: ergo_thread_start\n");
        return 1;
    }
    ergo_thread_join(&t1);
    ergo_thread_join(&t2);
    if (!p1.ok || !p2.ok || p1.seen == p2.seen || p1.seen == m || p2.seen == m) {
        fprintf(stderr, "hosted_tls: ok %d %d, blocks %p %p main %p\n", p1.ok, p2.ok, (void *)p1.seen, (void *)p2.seen, (void *)m);
        return 1;
    }
    printf("hosted_tls ok\n");
    return 0;
}
