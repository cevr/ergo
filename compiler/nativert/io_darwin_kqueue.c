/* The macOS reactor: one kqueue per worker, behind the interface of
   io_linux_uring.c (fiber.h, ErgoReactorOps). kqueue reports readiness,
   not completion, so an operation on a descriptor registers a one-shot
   filter (EVFILT_READ or EVFILT_WRITE, udata the operation) and runs its
   system call, nonblocking, when the filter fires; an operation with no
   readiness (openat, fstatat, fsync, close) runs at submission and
   completes in the next round. A timer is EVFILT_TIMER, the kick
   EVFILT_USER. A cancel deletes the operation's filter and completes it
   with -ECANCELED; a filter that already fired completes as it is. The
   owner sleeps in one kevent call, which returns on any of them: the
   one wait the model's RingLostWake fault refutes splitting in two.

   Registrations ride on the sleep's or the round's kevent call: a change
   list is flushed with the events it returns, one call for both. A descriptor has one read and one write filter, so
   two fibers reading one descriptor at once are not served here (a
   socket has one reader in the runtime's use). */
#if defined(__APPLE__)
#include <errno.h>
#include <fcntl.h>
#include <stdlib.h>
#include <string.h>
#include <sys/event.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <unistd.h>

#include "fiber.h"

enum { CHANGES = 64, EVENTS = 64, KICK_IDENT = 0 };

typedef struct Kq {
    int kq;
    ErgoWorker *w;
    struct kevent changes[CHANGES];
    int nchanges;
    ErgoIoOp *done;
    ErgoIoOp *done_tail;
    uint64_t sys;
    _Atomic uint64_t kicks;
} Kq;

static int kq_init(ErgoWorker *w, void **state) {
    Kq *k = (Kq *)calloc(1, sizeof(Kq));
    if (k == NULL) {
        return -ENOMEM;
    }
    k->w = w;
    k->kq = kqueue();
    if (k->kq < 0) {
        int e = -errno;
        free(k);
        return e;
    }
    struct kevent ev;
    EV_SET(&ev, KICK_IDENT, EVFILT_USER, EV_ADD | EV_CLEAR, 0, 0, NULL);
    if (kevent(k->kq, &ev, 1, NULL, 0, NULL) < 0) {
        int e = -errno;
        close(k->kq);
        free(k);
        return e;
    }
    *state = k;
    return 0;
}

static void kq_destroy(void *state) {
    Kq *k = (Kq *)state;
    close(k->kq);
    free(k);
}

static void finish(Kq *k, ErgoIoOp *op, int64_t res) {
    op->res = res;
    op->next = NULL;
    if (k->done_tail == NULL) {
        k->done = op;
    } else {
        k->done_tail->next = op;
    }
    k->done_tail = op;
}

static void change(Kq *k, uintptr_t ident, int16_t filter, uint16_t flags, uint32_t fflags, intptr_t data, void *udata) {
    if (k->nchanges == CHANGES) {
        k->sys++;
        kevent(k->kq, k->changes, k->nchanges, NULL, 0, NULL);
        k->nchanges = 0;
    }
    EV_SET(&k->changes[k->nchanges], ident, filter, flags, fflags, data, udata);
    k->nchanges++;
}

static int64_t neg(ssize_t r) {
    return r < 0 ? -(int64_t)errno : (int64_t)r;
}

/* The operation's system call, once its descriptor is ready; -EAGAIN when
   it is not ready after all. */
static int64_t perform(ErgoIoOp *op) {
    switch (op->kind) {
    case ERGO_OP_READ:
        return neg(op->off == (uint64_t)-1 ? read(op->fd, op->buf, op->len) : pread(op->fd, op->buf, op->len, (off_t)op->off));
    case ERGO_OP_WRITE:
        return neg(op->off == (uint64_t)-1 ? write(op->fd, op->buf, op->len) : pwrite(op->fd, op->buf, op->len, (off_t)op->off));
    case ERGO_OP_ACCEPT: {
        int fd = accept(op->fd, (struct sockaddr *)op->buf, (socklen_t *)op->addr2);
        if (fd >= 0 && (op->flags & O_CLOEXEC) != 0) {
            fcntl(fd, F_SETFD, FD_CLOEXEC);
        }
        return neg(fd);
    }
    case ERGO_OP_CONNECT: {
        int err = 0;
        socklen_t len = sizeof err;
        if (getsockopt(op->fd, SOL_SOCKET, SO_ERROR, &err, &len) < 0) {
            return -(int64_t)errno;
        }
        return -(int64_t)err;
    }
    case ERGO_OP_SENDMSG:
        return neg(sendmsg(op->fd, (const struct msghdr *)op->addr, op->flags | MSG_DONTWAIT));
    case ERGO_OP_RECVMSG:
        return neg(recvmsg(op->fd, (struct msghdr *)op->buf, op->flags | MSG_DONTWAIT));
    default:
        return -ENOSYS;
    }
}

static int16_t filter_of(uint32_t kind) {
    switch (kind) {
    case ERGO_OP_WRITE:
    case ERGO_OP_CONNECT:
    case ERGO_OP_SENDMSG:
        return EVFILT_WRITE;
    default:
        return EVFILT_READ;
    }
}

static void kq_submit(void *state, ErgoIoOp *op) {
    Kq *k = (Kq *)state;
    switch (op->kind) {
    case ERGO_OP_CLOSE:
        finish(k, op, neg(close(op->fd)));
        return;
    case ERGO_OP_OPENAT:
        finish(k, op, neg(openat(op->fd, (const char *)op->addr, op->flags, (mode_t)op->mode)));
        return;
    case ERGO_OP_STATX:
        finish(k, op, neg(fstatat(op->fd, (const char *)op->addr, (struct stat *)op->buf, op->flags)));
        return;
    case ERGO_OP_FSYNC: {
        int64_t r = neg(fcntl(op->fd, F_FULLFSYNC, 0));
        if (r == -ENOTSUP) {
            r = neg(fsync(op->fd));
        }
        finish(k, op, r);
        return;
    }
    case ERGO_OP_TIMEOUT: {
        int64_t ns = op->ts[0] * 1000000000 + op->ts[1];
        change(k, (uintptr_t)op, EVFILT_TIMER, EV_ADD | EV_ONESHOT, NOTE_NSECONDS, (intptr_t)ns, op);
        return;
    }
    case ERGO_OP_CONNECT: {
        int fl = fcntl(op->fd, F_GETFL);
        fcntl(op->fd, F_SETFL, fl | O_NONBLOCK);
        if (connect(op->fd, (const struct sockaddr *)op->addr, (socklen_t)op->len) == 0) {
            finish(k, op, 0);
            return;
        }
        if (errno != EINPROGRESS) {
            finish(k, op, -(int64_t)errno);
            return;
        }
        break;
    }
    default:
        break;
    }
    change(k, (uintptr_t)op->fd, filter_of(op->kind), EV_ADD | EV_ONESHOT, 0, 0, op);
}

static void round_trip(Kq *k, const struct timespec *ts);

static void kq_cancel(void *state, ErgoIoOp *op) {
    Kq *k = (Kq *)state;
    if (k->nchanges != 0) {
        /* The filter may still be in the change list. */
        struct timespec zero = { 0, 0 };
        round_trip(k, &zero);
    }
    if (op->kind == ERGO_OP_TIMEOUT) {
        struct kevent ev;
        EV_SET(&ev, (uintptr_t)op, EVFILT_TIMER, EV_DELETE, 0, 0, NULL);
        k->sys++;
        if (kevent(k->kq, &ev, 1, NULL, 0, NULL) == 0) {
            finish(k, op, -ECANCELED);
        }
        return;
    }
    for (ErgoIoOp *d = k->done; d != NULL; d = d->next) {
        if (d == op) {
            return;
        }
    }
    struct kevent ev;
    EV_SET(&ev, (uintptr_t)op->fd, filter_of(op->kind), EV_DELETE, 0, 0, NULL);
    k->sys++;
    if (kevent(k->kq, &ev, 1, NULL, 0, NULL) == 0) {
        finish(k, op, -ECANCELED);
    }
}

static void handle(Kq *k, const struct kevent *ev) {
    if (ev->filter == EVFILT_USER) {
        return;
    }
    ErgoIoOp *op = (ErgoIoOp *)ev->udata;
    if (ev->filter == EVFILT_TIMER) {
        finish(k, op, 0);
        return;
    }
    if ((ev->flags & EV_ERROR) != 0) {
        finish(k, op, -(int64_t)ev->data);
        return;
    }
    int64_t r = perform(op);
    if (r == -EAGAIN) {
        change(k, (uintptr_t)op->fd, filter_of(op->kind), EV_ADD | EV_ONESHOT, 0, 0, op);
        return;
    }
    finish(k, op, r);
}

static bool complete_done(Kq *k) {
    bool any = k->done != NULL;
    while (k->done != NULL) {
        ErgoIoOp *op = k->done;
        k->done = op->next;
        if (k->done == NULL) {
            k->done_tail = NULL;
        }
        ergo_op_complete(k->w, op, op->res);
    }
    return any;
}

static void round_trip(Kq *k, const struct timespec *ts) {
    struct kevent evs[EVENTS];
    k->sys++;
    int n = kevent(k->kq, k->changes, k->nchanges, evs, EVENTS, ts);
    k->nchanges = 0;
    for (int i = 0; i < n; i++) {
        handle(k, &evs[i]);
    }
}

static bool kq_poll(void *state, bool force) {
    Kq *k = (Kq *)state;
    if (k->nchanges != 0 && (force || k->nchanges >= CHANGES / 2)) {
        struct timespec zero = { 0, 0 };
        round_trip(k, &zero);
    }
    return complete_done(k);
}

static bool kq_ready(void *state) {
    return ((Kq *)state)->done != NULL;
}

static void kq_wait(void *state, int64_t timeout_ns) {
    Kq *k = (Kq *)state;
    if (k->done == NULL) {
        struct timespec ts = { (time_t)(timeout_ns / 1000000000), (long)(timeout_ns % 1000000000) };
        round_trip(k, timeout_ns < 0 ? NULL : &ts);
    }
    complete_done(k);
}

static void kq_kick(void *state) {
    Kq *k = (Kq *)state;
    struct kevent ev;
    EV_SET(&ev, KICK_IDENT, EVFILT_USER, 0, NOTE_TRIGGER, 0, NULL);
    atomic_fetch_add_explicit(&k->kicks, 1u, memory_order_relaxed);
    kevent(k->kq, &ev, 1, NULL, 0, NULL);
}

static uint64_t kq_syscalls(void *state) {
    Kq *k = (Kq *)state;
    return k->sys + atomic_load_explicit(&k->kicks, memory_order_relaxed);
}

const ErgoReactorOps ergo_reactor_kqueue = {
    "kqueue", kq_init, kq_destroy, kq_submit, kq_cancel, kq_poll, kq_ready, kq_wait, kq_kick, kq_syscalls,
};

const ErgoReactorOps *ergo_reactor_native(void) {
    return &ergo_reactor_kqueue;
}
#endif
