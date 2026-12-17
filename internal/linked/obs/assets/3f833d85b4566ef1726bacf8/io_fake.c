/* The fake reactor of the deterministic mode: the same interface as
   io_linux_uring.c and io_darwin_kqueue.c, with no kernel behind it. An
   operation waits in a list until the deterministic loop's pick completes
   it (sched.c, find_work_det), with the hook's scripted result, so a test
   replays the model's orders of completions, cancels and timers. Only
   the kick is real: a pipe, which an outside waker writes. */

#include "fiber.h"

typedef struct Fake {
    int32_t pipe[2];
    ErgoIoOp **ops;
    uint32_t n;
    uint32_t cap;
    uint64_t sys;
} Fake;

static int fake_init(ErgoWorker *w, void **state) {
    (void)w;
    Fake *f = (Fake *)ergo_os_calloc(1, sizeof(Fake));
    if (f == NULL) {
        return -ENOMEM;
    }
    /* Its write end does not block: a full pipe already holds a kick. */
    int64_t e = ergo_os_pipe(f->pipe);
    if (e != 0) {
        ergo_os_free(f);
        return (int)e;
    }
    *state = f;
    return 0;
}

static void fake_destroy(void *state) {
    Fake *f = (Fake *)state;
    (void)ergo_os_close(f->pipe[0]);
    (void)ergo_os_close(f->pipe[1]);
    ergo_os_free(f->ops);
    ergo_os_free(f);
}

static void fake_submit(void *state, ErgoIoOp *op) {
    Fake *f = (Fake *)state;
    if (f->n == f->cap) {
        uint32_t cap = f->cap == 0u ? 16u : f->cap * 2u;
        ErgoIoOp **ops = (ErgoIoOp **)ergo_os_realloc(f->ops, cap * sizeof(ErgoIoOp *));
        if (ops == NULL) {
            ergo_os_abort();
        }
        f->ops = ops;
        f->cap = cap;
    }
    f->ops[f->n++] = op;
}

/* The cancel is op->cancel_sent (sched.c sets it): the pick that
   completes op gives it -ECANCELED. */
static void fake_cancel(void *state, ErgoIoOp *op) {
    (void)state;
    (void)op;
}

static bool fake_poll(void *state, bool force) {
    (void)state;
    (void)force;
    return false;
}

static bool fake_ready(void *state) {
    (void)state;
    return false;
}

static void fake_wait(void *state, int64_t timeout_ns) {
    (void)timeout_ns;
    Fake *f = (Fake *)state;
    char b[64];
    f->sys++;
    while (ergo_os_read(f->pipe[0], b, sizeof b) == -EINTR) {
    }
}

static void fake_kick(void *state) {
    Fake *f = (Fake *)state;
    char one = 1;
    while (ergo_os_write(f->pipe[1], &one, 1) == -EINTR) {
    }
}

static uint64_t fake_syscalls(void *state) {
    return ((Fake *)state)->sys;
}

uint32_t ergo_fake_pending(void *state) {
    return ((Fake *)state)->n;
}

ErgoIoOp *ergo_fake_take(void *state, uint32_t i) {
    Fake *f = (Fake *)state;
    ErgoIoOp *op = f->ops[i];
    for (uint32_t j = i + 1u; j < f->n; j++) {
        f->ops[j - 1u] = f->ops[j];
    }
    f->n--;
    return op;
}

const ErgoReactorOps ergo_reactor_fake = {
    "fake", fake_init, fake_destroy, fake_submit, fake_cancel, fake_poll, fake_ready, fake_wait, fake_kick, fake_syscalls,
};
