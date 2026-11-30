/* The Linux reactor: one io_uring per worker (models/sched, IoDesign).

   One ring per worker, not one shared: only the owner submits
   (IORING_SETUP_SINGLE_ISSUER, which the kernel binds to the thread that
   enables the ring, hence IORING_SETUP_R_DISABLED and the enable on the
   owner's first round), so a submission takes no lock and no atomic
   beyond the ring's own tail store; a completion lands in its owner's
   queue, the queue the fiber's worker reaps, so the wake needs no
   cross-worker hand-off. A stop from another thread goes through the
   owner's inbox (sched.c) and this ring's eventfd.

   Submissions are batched: an operation's SQE waits in the ring until the
   owner's scheduler round submits it with one io_uring_enter for all of
   them (or the ring is full). Completions are reaped from the CQ tail
   with no system call; the default task-run mode posts them while the
   owner runs. The owner sleeps in io_uring_enter(GETEVENTS, min 1) with
   the timeout of its earliest timer (EXT_ARG): a completion ends the
   sleep, and so does a notify or a stop, whose eventfd write completes
   the read this ring keeps pending on the eventfd. That is the one wait
   the model's RingLostWake fault refutes splitting in two. */
#if defined(__linux__)
#define _GNU_SOURCE
#include <errno.h>
#include <linux/io_uring.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <sys/eventfd.h>
#include <sys/mman.h>
#include <sys/syscall.h>
#include <unistd.h>

#include "fiber.h"

enum { RING_ENTRIES = 256u, CQ_ENTRIES = 4096u, BATCH = 32u };

/* user_data tags: an ASYNC_CANCEL's own completion, the eventfd read;
   an operation's is its ErgoIoOp's address (aligned, so never 0 or 1). */
enum { TAG_CANCEL = 0u, TAG_KICK = 1u };

typedef struct Uring {
    int fd;
    int efd;
    bool enabled;
    uint32_t to_submit;
    void *sq_map;
    size_t sq_size;
    void *cq_map;
    size_t cq_size;
    struct io_uring_sqe *sqes;
    size_t sqes_size;
    _Atomic uint32_t *sq_head;
    _Atomic uint32_t *sq_tail;
    uint32_t sq_mask;
    uint32_t *sq_array;
    _Atomic uint32_t *cq_head;
    _Atomic uint32_t *cq_tail;
    uint32_t cq_mask;
    struct io_uring_cqe *cqes;
    uint64_t efd_buf;
    ErgoWorker *w;
    uint64_t sys;
    _Atomic uint64_t kicks;
} Uring;

static int sys_setup(unsigned entries, struct io_uring_params *p) {
    return (int)syscall(__NR_io_uring_setup, entries, p);
}

static int sys_enter(Uring *u, unsigned submit, unsigned min, unsigned flags, const void *arg, size_t argsz) {
    u->sys++;
    return (int)syscall(__NR_io_uring_enter, u->fd, submit, min, flags, arg, argsz);
}

static void uring_destroy(void *state) {
    Uring *u = (Uring *)state;
    if (u == NULL) {
        return;
    }
    if (u->sqes != NULL) {
        munmap(u->sqes, u->sqes_size);
    }
    if (u->cq_map != NULL && u->cq_map != u->sq_map) {
        munmap(u->cq_map, u->cq_size);
    }
    if (u->sq_map != NULL) {
        munmap(u->sq_map, u->sq_size);
    }
    if (u->fd >= 0) {
        close(u->fd);
    }
    if (u->efd >= 0) {
        close(u->efd);
    }
    free(u);
}

static int uring_init(ErgoWorker *w, void **state) {
    Uring *u = (Uring *)calloc(1, sizeof(Uring));
    if (u == NULL) {
        return -ENOMEM;
    }
    u->fd = -1;
    u->w = w;
    u->efd = eventfd(0, EFD_CLOEXEC);
    if (u->efd < 0) {
        int e = -errno;
        free(u);
        return e;
    }
    struct io_uring_params p;
    memset(&p, 0, sizeof p);
    p.flags = IORING_SETUP_SINGLE_ISSUER | IORING_SETUP_R_DISABLED | IORING_SETUP_CQSIZE | IORING_SETUP_SUBMIT_ALL;
    p.cq_entries = CQ_ENTRIES;
    u->fd = sys_setup(RING_ENTRIES, &p);
    if (u->fd < 0) {
        int e = -errno;
        uring_destroy(u);
        return e;
    }
    u->sq_size = p.sq_off.array + p.sq_entries * sizeof(uint32_t);
    u->cq_size = p.cq_off.cqes + p.cq_entries * sizeof(struct io_uring_cqe);
    if ((p.features & IORING_FEAT_SINGLE_MMAP) != 0u && u->cq_size > u->sq_size) {
        u->sq_size = u->cq_size;
    }
    u->sq_map = mmap(NULL, u->sq_size, PROT_READ | PROT_WRITE, MAP_SHARED | MAP_POPULATE, u->fd, IORING_OFF_SQ_RING);
    if (u->sq_map == MAP_FAILED) {
        u->sq_map = NULL;
        uring_destroy(u);
        return -ENOMEM;
    }
    if ((p.features & IORING_FEAT_SINGLE_MMAP) != 0u) {
        u->cq_map = u->sq_map;
    } else {
        u->cq_map = mmap(NULL, u->cq_size, PROT_READ | PROT_WRITE, MAP_SHARED | MAP_POPULATE, u->fd, IORING_OFF_CQ_RING);
        if (u->cq_map == MAP_FAILED) {
            u->cq_map = NULL;
            uring_destroy(u);
            return -ENOMEM;
        }
    }
    u->sqes_size = p.sq_entries * sizeof(struct io_uring_sqe);
    u->sqes = (struct io_uring_sqe *)mmap(NULL, u->sqes_size, PROT_READ | PROT_WRITE, MAP_SHARED | MAP_POPULATE, u->fd, IORING_OFF_SQES);
    if (u->sqes == MAP_FAILED) {
        u->sqes = NULL;
        uring_destroy(u);
        return -ENOMEM;
    }
    uint8_t *sq = (uint8_t *)u->sq_map;
    uint8_t *cq = (uint8_t *)u->cq_map;
    u->sq_head = (_Atomic uint32_t *)(void *)(sq + p.sq_off.head);
    u->sq_tail = (_Atomic uint32_t *)(void *)(sq + p.sq_off.tail);
    u->sq_mask = *(uint32_t *)(void *)(sq + p.sq_off.ring_mask);
    u->sq_array = (uint32_t *)(void *)(sq + p.sq_off.array);
    u->cq_head = (_Atomic uint32_t *)(void *)(cq + p.cq_off.head);
    u->cq_tail = (_Atomic uint32_t *)(void *)(cq + p.cq_off.tail);
    u->cq_mask = *(uint32_t *)(void *)(cq + p.cq_off.ring_mask);
    u->cqes = (struct io_uring_cqe *)(void *)(cq + p.cq_off.cqes);
    *state = u;
    return 0;
}

static void flush(Uring *u, unsigned min, unsigned flags, const void *arg, size_t argsz) {
    unsigned n = u->to_submit;
    u->to_submit = 0u;
    for (;;) {
        int r = sys_enter(u, n, min, flags, arg, argsz);
        if (r >= 0 || errno == ETIME || errno == EINTR) {
            return;
        }
        if (errno != EAGAIN && errno != EBUSY) {
            abort();
        }
        /* The CQ is full: reap is the caller's next step; submit again. */
        return;
    }
}

static struct io_uring_sqe *get_sqe(Uring *u) {
    uint32_t tail = atomic_load_explicit(u->sq_tail, memory_order_relaxed);
    uint32_t head = atomic_load_explicit(u->sq_head, memory_order_acquire);
    if (tail - head >= RING_ENTRIES) {
        flush(u, 0u, 0u, NULL, 0u);
        head = atomic_load_explicit(u->sq_head, memory_order_acquire);
        if (tail - head >= RING_ENTRIES) {
            abort();
        }
    }
    uint32_t i = tail & u->sq_mask;
    struct io_uring_sqe *e = &u->sqes[i];
    memset(e, 0, sizeof *e);
    u->sq_array[i] = i;
    return e;
}

static void put_sqe(Uring *u) {
    uint32_t tail = atomic_load_explicit(u->sq_tail, memory_order_relaxed);
    atomic_store_explicit(u->sq_tail, tail + 1u, memory_order_release);
    u->to_submit++;
}

static void arm_kick(Uring *u) {
    struct io_uring_sqe *e = get_sqe(u);
    e->opcode = IORING_OP_READ;
    e->fd = u->efd;
    e->addr = (uint64_t)(uintptr_t)&u->efd_buf;
    e->len = sizeof u->efd_buf;
    e->off = (uint64_t)-1;
    e->user_data = TAG_KICK;
    put_sqe(u);
}

static void enable(Uring *u) {
    if (u->enabled) {
        return;
    }
    u->sys++;
    if (syscall(__NR_io_uring_register, u->fd, IORING_REGISTER_ENABLE_RINGS, NULL, 0) < 0) {
        abort();
    }
    u->enabled = true;
    arm_kick(u);
}

static void uring_submit(void *state, ErgoIoOp *op) {
    Uring *u = (Uring *)state;
    enable(u);
    struct io_uring_sqe *e = get_sqe(u);
    e->fd = op->fd;
    e->user_data = (uint64_t)(uintptr_t)op;
    switch (op->kind) {
    case ERGO_OP_READ:
        e->opcode = IORING_OP_READ;
        e->addr = (uint64_t)(uintptr_t)op->buf;
        e->len = op->len;
        e->off = op->off;
        break;
    case ERGO_OP_WRITE:
        e->opcode = IORING_OP_WRITE;
        e->addr = (uint64_t)(uintptr_t)op->buf;
        e->len = op->len;
        e->off = op->off;
        break;
    case ERGO_OP_ACCEPT:
        e->opcode = IORING_OP_ACCEPT;
        e->addr = (uint64_t)(uintptr_t)op->buf;
        e->addr2 = (uint64_t)(uintptr_t)op->addr2;
        e->accept_flags = (uint32_t)op->flags;
        break;
    case ERGO_OP_CONNECT:
        e->opcode = IORING_OP_CONNECT;
        e->addr = (uint64_t)(uintptr_t)op->addr;
        e->off = op->len;
        break;
    case ERGO_OP_CLOSE:
        e->opcode = IORING_OP_CLOSE;
        break;
    case ERGO_OP_OPENAT:
        e->opcode = IORING_OP_OPENAT;
        e->addr = (uint64_t)(uintptr_t)op->addr;
        e->len = op->mode;
        e->open_flags = (uint32_t)op->flags;
        break;
    case ERGO_OP_STATX:
        e->opcode = IORING_OP_STATX;
        e->addr = (uint64_t)(uintptr_t)op->addr;
        e->len = op->mode;
        e->addr2 = (uint64_t)(uintptr_t)op->buf;
        e->statx_flags = (uint32_t)op->flags;
        break;
    case ERGO_OP_FSYNC:
        e->opcode = IORING_OP_FSYNC;
        break;
    case ERGO_OP_SENDMSG:
        e->opcode = IORING_OP_SENDMSG;
        e->addr = (uint64_t)(uintptr_t)op->addr;
        e->len = 1u;
        e->msg_flags = (uint32_t)op->flags;
        break;
    case ERGO_OP_RECVMSG:
        e->opcode = IORING_OP_RECVMSG;
        e->addr = (uint64_t)(uintptr_t)op->buf;
        e->len = 1u;
        e->msg_flags = (uint32_t)op->flags;
        break;
    case ERGO_OP_TIMEOUT:
        e->opcode = IORING_OP_TIMEOUT;
        e->fd = -1;
        e->addr = (uint64_t)(uintptr_t)op->ts;
        e->len = 1u;
        break;
    default:
        e->opcode = IORING_OP_NOP;
        break;
    }
    put_sqe(u);
    if (u->to_submit >= BATCH) {
        flush(u, 0u, 0u, NULL, 0u);
    }
}

static void uring_cancel(void *state, ErgoIoOp *op) {
    Uring *u = (Uring *)state;
    struct io_uring_sqe *e = get_sqe(u);
    e->opcode = IORING_OP_ASYNC_CANCEL;
    e->fd = -1;
    e->addr = (uint64_t)(uintptr_t)op;
    e->user_data = TAG_CANCEL;
    put_sqe(u);
}

static bool reap(Uring *u) {
    bool any = false;
    uint32_t head = atomic_load_explicit(u->cq_head, memory_order_relaxed);
    for (;;) {
        uint32_t tail = atomic_load_explicit(u->cq_tail, memory_order_acquire);
        if (head == tail) {
            break;
        }
        while (head != tail) {
            struct io_uring_cqe *c = &u->cqes[head & u->cq_mask];
            uint64_t tag = c->user_data;
            int64_t res = c->res;
            head++;
            atomic_store_explicit(u->cq_head, head, memory_order_release);
            if (tag == TAG_KICK) {
                arm_kick(u);
            } else if (tag != TAG_CANCEL) {
                ergo_op_complete(u->w, (ErgoIoOp *)(uintptr_t)tag, res);
                any = true;
            }
        }
    }
    return any;
}

static bool uring_poll(void *state, bool force) {
    Uring *u = (Uring *)state;
    enable(u);
    if (u->to_submit != 0u && (force || u->to_submit >= BATCH)) {
        flush(u, 0u, 0u, NULL, 0u);
    }
    return reap(u);
}

static bool uring_ready(void *state) {
    Uring *u = (Uring *)state;
    return atomic_load_explicit(u->cq_head, memory_order_relaxed) != atomic_load_explicit(u->cq_tail, memory_order_acquire);
}

static void uring_wait(void *state, int64_t timeout_ns) {
    Uring *u = (Uring *)state;
    enable(u);
    if (!uring_ready(u)) {
        struct __kernel_timespec ts;
        struct io_uring_getevents_arg arg;
        memset(&arg, 0, sizeof arg);
        if (timeout_ns >= 0) {
            ts.tv_sec = timeout_ns / 1000000000;
            ts.tv_nsec = timeout_ns % 1000000000;
            arg.ts = (uint64_t)(uintptr_t)&ts;
        }
        flush(u, 1u, IORING_ENTER_GETEVENTS | IORING_ENTER_EXT_ARG, &arg, sizeof arg);
    } else if (u->to_submit != 0u) {
        flush(u, 0u, 0u, NULL, 0u);
    }
    reap(u);
}

static void uring_kick(void *state) {
    Uring *u = (Uring *)state;
    uint64_t one = 1u;
    atomic_fetch_add_explicit(&u->kicks, 1u, memory_order_relaxed);
    while (write(u->efd, &one, sizeof one) < 0 && errno == EINTR) {
    }
}

static uint64_t uring_syscalls(void *state) {
    Uring *u = (Uring *)state;
    return u->sys + atomic_load_explicit(&u->kicks, memory_order_relaxed);
}

const ErgoReactorOps ergo_reactor_uring = {
    "io_uring", uring_init, uring_destroy, uring_submit, uring_cancel, uring_poll, uring_ready, uring_wait, uring_kick, uring_syscalls,
};

/* ---- No io_uring (io_uring_disabled, a seccomp filter): the round-1
   eventfd sleep; every operation completes at once with -ENOSYS, which
   sched.c reports as ERGO_IO_UNSUPPORTED. ---- */

typedef struct NoRing {
    int efd;
    ErgoWorker *w;
    ErgoIoOp *done;
    uint64_t sys;
} NoRing;

static int none_init(ErgoWorker *w, void **state) {
    NoRing *n = (NoRing *)calloc(1, sizeof(NoRing));
    if (n == NULL) {
        return -ENOMEM;
    }
    n->w = w;
    n->efd = eventfd(0, EFD_CLOEXEC | EFD_NONBLOCK);
    if (n->efd < 0) {
        free(n);
        return -errno;
    }
    *state = n;
    return 0;
}

static void none_destroy(void *state) {
    NoRing *n = (NoRing *)state;
    close(n->efd);
    free(n);
}

static void none_submit(void *state, ErgoIoOp *op) {
    NoRing *n = (NoRing *)state;
    op->next = n->done;
    n->done = op;
}

static void none_cancel(void *state, ErgoIoOp *op) {
    (void)state;
    (void)op;
}

static bool none_poll(void *state, bool force) {
    (void)force;
    NoRing *n = (NoRing *)state;
    bool any = n->done != NULL;
    while (n->done != NULL) {
        ErgoIoOp *op = n->done;
        n->done = op->next;
        ergo_op_complete(n->w, op, -ENOSYS);
    }
    return any;
}

static bool none_ready(void *state) {
    return ((NoRing *)state)->done != NULL;
}

static void none_wait(void *state, int64_t timeout_ns) {
    NoRing *n = (NoRing *)state;
    if (n->done == NULL) {
        struct pollfd p = { n->efd, POLLIN, 0 };
        int ms = timeout_ns < 0 ? -1 : (int)((timeout_ns + 999999) / 1000000);
        n->sys++;
        poll(&p, 1, ms);
        uint64_t got;
        n->sys++;
        if (read(n->efd, &got, sizeof got) < 0) {
            got = 0u;
        }
    }
    none_poll(n, true);
}

static void none_kick(void *state) {
    NoRing *n = (NoRing *)state;
    uint64_t one = 1u;
    while (write(n->efd, &one, sizeof one) < 0 && errno == EINTR) {
    }
}

static uint64_t none_syscalls(void *state) {
    return ((NoRing *)state)->sys;
}

const ErgoReactorOps ergo_reactor_none = {
    "none", none_init, none_destroy, none_submit, none_cancel, none_poll, none_ready, none_wait, none_kick, none_syscalls,
};

const ErgoReactorOps *ergo_reactor_native(void) {
    return &ergo_reactor_uring;
}
#endif
