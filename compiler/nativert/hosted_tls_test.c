/* The hosted Linux form's scheduler words (compiler/nativeabi/thread.ergo,
   the hosted Linux form), run: hosted_main.c's main publishes
   ergo_linux_sched_offset, calls ergo_rt_init and then this ergo_main, as
   it calls a program's entry. On thread 0 and on two threads
   ergo_thread_start began (pthreads), alive at once: the thread pointer
   plus the published word is that thread's ergo_sched_tls; a write
   through it is read back from ergo_sched_tls on that thread and not seen
   on the other; and errno, libc's thread-local word behind the same
   thread pointer, survives the write and a runtime call. */
#define _GNU_SOURCE
#include "ergo_os.h"
#include "sched.h"

#include <errno.h>
#include <pthread.h>
#include <stdio.h>
#include <unistd.h>

extern uint64_t ergo_linux_sched_offset;

static uintptr_t test_tp(void) {
    uintptr_t tp;
#if defined(__x86_64__)
    __asm__("mov %%fs:0, %0" : "=r"(tp));
#else
    __asm__("mrs %0, tpidr_el0" : "=r"(tp));
#endif
    return tp;
}

static ErgoSchedTLS *through_slot(void) {
    return (ErgoSchedTLS *)(test_tp() + (uintptr_t)ergo_linux_sched_offset);
}

static pthread_barrier_t g_both;

typedef struct Probe {
    int64_t mark;
    int ok;
} Probe;

static void probe(void *p) {
    Probe *r = (Probe *)p;
    ErgoSchedTLS *s = through_slot();
    int at = s == &ergo_sched_tls &&
             (uint64_t)((uintptr_t)&ergo_sched_tls - test_tp()) == ergo_linux_sched_offset;
    s->steps_remaining = r->mark;
    s->stack_limit = (uintptr_t)r->mark;
    /* Both threads have written their own words here. */
    (void)pthread_barrier_wait(&g_both);
    errno = 0;
    int bad = close(-1);
    int e = errno;
    (void)ergo_os_mono_ns();
    /* Neither thread has seen the other's write when both pass. */
    (void)pthread_barrier_wait(&g_both);
    r->ok = at && ergo_sched_tls.steps_remaining == r->mark && ergo_sched_tls.stack_limit == (uintptr_t)r->mark &&
            bad == -1 && e == EBADF && errno == EBADF;
}

int ergo_main(int argc, char **argv, char **envp) {
    (void)argc;
    (void)argv;
    (void)envp;
    if (through_slot() != &ergo_sched_tls) {
        fprintf(stderr, "hosted_tls: thread 0's published offset does not reach ergo_sched_tls\n");
        return 1;
    }
    if (pthread_barrier_init(&g_both, NULL, 2) != 0) {
        fprintf(stderr, "hosted_tls: barrier\n");
        return 1;
    }
    ErgoThread t1;
    ErgoThread t2;
    Probe p1 = {101, 0};
    Probe p2 = {202, 0};
    if (ergo_thread_start(&t1, probe, &p1) != 0 || ergo_thread_start(&t2, probe, &p2) != 0) {
        fprintf(stderr, "hosted_tls: ergo_thread_start\n");
        return 1;
    }
    ergo_thread_join(&t1);
    ergo_thread_join(&t2);
    if (!p1.ok || !p2.ok || ergo_sched_tls.steps_remaining == 101 || ergo_sched_tls.steps_remaining == 202) {
        fprintf(stderr, "hosted_tls: ok %d %d\n", p1.ok, p2.ok);
        return 1;
    }
    printf("hosted_tls ok\n");
    return 0;
}
