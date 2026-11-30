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
#define _DEFAULT_SOURCE
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <ucontext.h>
#include <sanitizer/tsan_interface.h>

#include "sched.h"
#include "fiber.h"

static ucontext_t main_uc, fib_uc;
static void *main_fiber, *fib_fiber;
static int mode;
static int yields = 800, nfib = 64;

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
    ErgoFiber *me0 = ergo_fiber_self();
    if (mode == 4 && __tsan_get_current_fiber() != me0->tsan_fiber) {
        _exit(6);
    }
    if (mode == 4 || mode == 8) {
        for (int i = 0; i < yields; i++) {
            if (mode == 4) {
                ergo_yield();
                int bad_tsan = __tsan_get_current_fiber() != me0->tsan_fiber;
                int bad_tls = ergo_fiber_self() != me0;
                if (bad_tsan || bad_tls) {
                    _exit((bad_tsan && bad_tls ? 5 : bad_tsan ? 3 : 4) + (i == 0 ? 0 : 10));
                }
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
    ErgoFiber *fs[256];
    Pong ps[64];
    for (int i = 0; i < 64; i += 2) {
        int a[2], b[2];
        if (pipe(a) != 0 || pipe(b) != 0) {
            abort();
        }
        ps[i] = (Pong){b[0], a[1], 1};
        ps[i + 1] = (Pong){a[0], b[1], 0};
    }
    for (int i = 0; i < (mode == 4 ? nfib : 64); i++) {
        fs[i] = mode >= 5 && mode <= 7 ? ergo_spawn(pong, &ps[i]) : ergo_spawn(closer, NULL);
    }
    for (int i = 0; i < (mode == 4 ? nfib : 64); i++) {
        (void)ergo_join(fs[i]);
    }
}

/* Mode 9: nothing of ours. One ucontext fiber that two pthreads take
   turns to run, 800 times, each run told to TSan; then it closes. */
#include <pthread.h>

static struct {
    ucontext_t uc;
    ucontext_t *ret;
    void *ret_tsan;
    void *tsan;
    int done;
} mf;
static pthread_mutex_t mf_mu = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t mf_cv = PTHREAD_COND_INITIALIZER;
static int mf_turn;

static void mf_back(void) {
    __tsan_switch_to_fiber(mf.ret_tsan, 0);
    swapcontext(&mf.uc, mf.ret);
}

static void mf_fn(void) {
    for (int i = 0; i < 800; i++) {
        mf_back();
    }
    int fd = dup(2);
    close(fd);
    mf.done = 1;
    mf_back();
}

static void *mf_thread(void *arg) {
    int me = (int)(intptr_t)arg;
    ucontext_t mine;
    void *my_tsan = __tsan_get_current_fiber();
    for (;;) {
        pthread_mutex_lock(&mf_mu);
        while (mf_turn != me && !mf.done) {
            pthread_cond_wait(&mf_cv, &mf_mu);
        }
        int done = mf.done;
        pthread_mutex_unlock(&mf_mu);
        if (done) {
            break;
        }
        mf.ret = &mine;
        mf.ret_tsan = my_tsan;
        __tsan_switch_to_fiber(mf.tsan, 0);
        swapcontext(&mine, &mf.uc);
        pthread_mutex_lock(&mf_mu);
        mf_turn = 1 - me;
        pthread_cond_broadcast(&mf_cv);
        pthread_mutex_unlock(&mf_mu);
    }
    return NULL;
}

static int mode_migrate(void) {
    size_t sz = 256u * 1024u;
    mf.tsan = __tsan_create_fiber(0);
    getcontext(&mf.uc);
    mf.uc.uc_stack.ss_sp = malloc(sz);
    mf.uc.uc_stack.ss_size = sz;
    mf.uc.uc_link = NULL;
    makecontext(&mf.uc, mf_fn, 0);
    pthread_t a, b;
    pthread_create(&a, NULL, mf_thread, (void *)(intptr_t)0);
    pthread_create(&b, NULL, mf_thread, (void *)(intptr_t)1);
    pthread_join(a, NULL);
    pthread_join(b, NULL);
    __tsan_destroy_fiber(mf.tsan);
    return 0;
}

/* Mode 10 Y T N: nothing of ours. N ucontext fibers in one FIFO queue
   that T pthreads take from: a thread switches to the fiber, the fiber
   switches back, the thread queues it again; each fiber does this Y times,
   then closes a descriptor and ends. Every switch is told to TSan. */
typedef struct PF {
    ucontext_t uc;
    ucontext_t *ret;
    void *ret_tsan;
    void *tsan;
    int left;
    int done;
} PF;

static PF *pf;
static int pf_n, pf_live;
static int *pf_q, pf_head, pf_tail;
static pthread_mutex_t pf_mu = PTHREAD_MUTEX_INITIALIZER;

static void pf_back(PF *f) {
    __tsan_switch_to_fiber(f->ret_tsan, 0);
    swapcontext(&f->uc, f->ret);
}

static void pf_fn(int i) {
    PF *f = &pf[i];
    while (f->left-- > 0) {
        pf_back(f);
        if (__tsan_get_current_fiber() != f->tsan) {
            _exit(3);
        }
    }
    int fd = dup(2);
    close(fd);
    f->done = 1;
    pf_back(f);
}

static void *pf_thread(void *arg) {
    (void)arg;
    ucontext_t mine;
    void *my_tsan = __tsan_get_current_fiber();
    for (;;) {
        pthread_mutex_lock(&pf_mu);
        if (pf_live == 0) {
            pthread_mutex_unlock(&pf_mu);
            return NULL;
        }
        if (pf_head == pf_tail) {
            pthread_mutex_unlock(&pf_mu);
            sched_yield();
            continue;
        }
        int i = pf_q[pf_head++ % pf_n];
        pthread_mutex_unlock(&pf_mu);
        PF *f = &pf[i];
        f->ret = &mine;
        f->ret_tsan = my_tsan;
        __tsan_switch_to_fiber(f->tsan, 0);
        swapcontext(&mine, &f->uc);
        pthread_mutex_lock(&pf_mu);
        if (f->done) {
            pf_live--;
            __tsan_destroy_fiber(f->tsan);
        } else {
            pf_q[pf_tail++ % pf_n] = i;
        }
        pthread_mutex_unlock(&pf_mu);
    }
}

static int mode_pool(int y, int t, int n) {
    size_t sz = 256u * 1024u;
    pf = calloc((size_t)n, sizeof *pf);
    pf_q = calloc((size_t)n, sizeof *pf_q);
    pf_n = pf_live = n;
    for (int i = 0; i < n; i++) {
        pf[i].tsan = __tsan_create_fiber(0);
        pf[i].left = y;
        getcontext(&pf[i].uc);
        pf[i].uc.uc_stack.ss_sp = malloc(sz);
        pf[i].uc.uc_stack.ss_size = sz;
        pf[i].uc.uc_link = NULL;
        makecontext(&pf[i].uc, (void (*)(void))pf_fn, 1, i);
        pf_q[pf_tail++] = i;
    }
    pthread_t th[16];
    for (int i = 0; i < t; i++) {
        pthread_create(&th[i], NULL, pf_thread, NULL);
    }
    for (int i = 0; i < t; i++) {
        pthread_join(th[i], NULL);
    }
    return 0;
}

int main(int argc, char **argv) {
    mode = argc > 1 ? atoi(argv[1]) : 1;
    if (mode == 1) {
        return mode_uc();
    }
    if (mode == 9) {
        return mode_migrate();
    }
    if (mode == 10 && argc == 5) {
        return mode_pool(atoi(argv[2]), atoi(argv[3]), atoi(argv[4]));
    }
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = mode == 2 || mode == 6 ? 1u : 4u;
    if (mode == 4 && argc == 5) {
        yields = atoi(argv[2]);
        c.workers = (uint32_t)atoi(argv[3]);
        nfib = atoi(argv[4]);
    }
    return ergo_sched_run(&c, root, NULL, NULL) != 0;
}
