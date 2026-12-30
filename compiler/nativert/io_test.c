#define _GNU_SOURCE
#include <arpa/inet.h>
#include <errno.h>
#include <fcntl.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <unistd.h>

#include "fiber.h"

/* Linux and macOS (NB-5A r5): the five calls Linux has and macOS has not
   take their portable form here, so "make test" has one shape on both. A
   socket and a pipe get FD_CLOEXEC by fcntl, accept takes O_CLOEXEC (the
   kqueue reactor sets it), a stat replaces statx, a self-pipe its
   signal handler writes replaces signalfd, and recvmsg takes no
   MSG_CMSG_CLOEXEC. */
#if defined(__linux__)
#include <sys/signalfd.h>
#define ACCEPT_CLOEXEC SOCK_CLOEXEC
#define RECV_CLOEXEC MSG_CMSG_CLOEXEC
static int cloexec_socket(int domain, int type, int proto) { return socket(domain, type | SOCK_CLOEXEC, proto); }
static int cloexec_socketpair(int domain, int type, int proto, int sv[2]) { return socketpair(domain, type | SOCK_CLOEXEC, proto, sv); }
static int cloexec_pipe(int p[2]) { return pipe2(p, O_CLOEXEC); }
#else
#define ACCEPT_CLOEXEC O_CLOEXEC
#define RECV_CLOEXEC 0
static int set_cloexec(int fd) { return fd < 0 ? fd : (fcntl(fd, F_SETFD, FD_CLOEXEC) == 0 ? fd : -1); }
static int cloexec_socket(int domain, int type, int proto) { return set_cloexec(socket(domain, type, proto)); }
static int cloexec_socketpair(int domain, int type, int proto, int sv[2]) {
    if (socketpair(domain, type, proto, sv) != 0 || set_cloexec(sv[0]) < 0 || set_cloexec(sv[1]) < 0) {
        return -1;
    }
    return 0;
}
static int cloexec_pipe(int p[2]) {
    if (pipe(p) != 0 || set_cloexec(p[0]) < 0 || set_cloexec(p[1]) < 0) {
        return -1;
    }
    return 0;
}
#endif

/* The reactor's tests (make -C compiler/nativert test-io, and its ASan and
   TSan builds), against the runtime API: echo servers over loopback TCP
   and socketpairs, a pipe relay, the file and descriptor-passing
   operations, signalfd, cancel storms, I1 (a stop cancels a blocked
   socket read), and in the deterministic mode the timer ordering law on
   the virtual clock and every schedule of the fake ring's scripted
   completions against a stop (models/sched, IoDesign). No test waits on
   real time. With --echo C M W it runs C loopback clients of M 64-byte
   messages on W workers, for the receipt (docs/receipts/native-io.md). */

static int failures = 0;

#define CHECK(cond)                                                                                \
    do {                                                                                           \
        if (!(cond)) {                                                                             \
            fprintf(stderr, "io_test: %s:%d: check failed: %s\n", __FILE__, __LINE__, #cond);     \
            failures++;                                                                            \
        }                                                                                          \
    } while (0)

/* The test in progress, and a deadline that only stops a hung one and
   names it (a wait that never ends prints nothing else). */
static const char *_Atomic io_phase = "start";
static _Atomic uint32_t io_phase_seq;

static void phase(const char *what) {
    atomic_store(&io_phase, what);
    atomic_fetch_add(&io_phase_seq, 1u);
}

static void *watchdog(void *arg) {
    (void)arg;
    /* The signal test's SIGUSR1 is for the scheduler's threads. */
    sigset_t all;
    sigfillset(&all);
    pthread_sigmask(SIG_BLOCK, &all, NULL);
    uint32_t seen = UINT32_MAX;
    unsigned still = 0;
    for (;;) {
        sleep(1u);
        uint32_t now = atomic_load(&io_phase_seq);
        still = now == seen ? still + 1u : 0u;
        seen = now;
        if (still == 600u) {
            fprintf(stderr, "io_test: hung in %s\n", atomic_load(&io_phase));
            printf("io_test: hung in %s\n", atomic_load(&io_phase));
            fflush(stdout);
            _exit(3);
        }
    }
    return NULL;
}

static ErgoSchedConfig config(uint32_t workers) {
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = workers;
    return c;
}

static uint64_t seed_next(uint64_t *s) {
    uint64_t x = *s;
    x ^= x << 13;
    x ^= x >> 7;
    x ^= x << 17;
    *s = x;
    return x;
}

static bool write_all(int fd, const uint8_t *p, uint32_t n) {
    while (n > 0u) {
        ErgoIoResult r = ergo_io_write(fd, p, n, -1);
        if (r.status != ERGO_IO_OK || r.res <= 0) {
            return false;
        }
        p += r.res;
        n -= (uint32_t)r.res;
    }
    return true;
}

static bool read_all(int fd, uint8_t *p, uint32_t n) {
    while (n > 0u) {
        ErgoIoResult r = ergo_io_read(fd, p, n, -1);
        if (r.status != ERGO_IO_OK || r.res <= 0) {
            return false;
        }
        p += r.res;
        n -= (uint32_t)r.res;
    }
    return true;
}

/* ---- echo: a handler per connection writes back what it reads ---- */

enum { MSG = 64u };

static void echo_handler(void *arg) {
    int fd = (int)(intptr_t)arg;
    uint8_t buf[4096];
    for (;;) {
        ErgoIoResult r = ergo_io_read(fd, buf, sizeof buf, -1);
        if (r.status != ERGO_IO_OK || r.res <= 0) {
            break;
        }
        if (!write_all(fd, buf, (uint32_t)r.res)) {
            break;
        }
    }
    ergo_io_close(fd);
}

typedef struct EchoClient {
    int fd;
    uint32_t id;
    uint32_t msgs;
    const struct sockaddr_in *addr;
    bool ok;
} EchoClient;

static void echo_client(void *arg) {
    EchoClient *c = (EchoClient *)arg;
    if (c->addr != NULL) {
        c->fd = cloexec_socket(AF_INET, SOCK_STREAM, 0);
        int one = 1;
        setsockopt(c->fd, IPPROTO_TCP, TCP_NODELAY, &one, sizeof one);
        ErgoIoResult r = ergo_io_connect(c->fd, c->addr, sizeof *c->addr);
        if (r.status != ERGO_IO_OK || r.res != 0) {
            c->ok = false;
            close(c->fd);
            return;
        }
    }
    uint8_t out[MSG], in[MSG];
    c->ok = true;
    for (uint32_t m = 0; m < c->msgs && c->ok; m++) {
        for (uint32_t i = 0; i < MSG; i++) {
            out[i] = (uint8_t)(c->id * 31u + m * 7u + i);
        }
        c->ok = write_all(c->fd, out, MSG) && read_all(c->fd, in, MSG) && memcmp(in, out, MSG) == 0;
    }
    ergo_io_close(c->fd);
}

typedef struct EchoRun {
    uint32_t clients;
    uint32_t msgs;
    bool tcp;
    bool ok;
} EchoRun;

typedef struct Server {
    int lfd;
    uint32_t n;
    bool ok;
} Server;

static void echo_server(void *arg) {
    Server *s = (Server *)arg;
    ErgoFiber **hs = (ErgoFiber **)calloc(s->n, sizeof(ErgoFiber *));
    s->ok = true;
    for (uint32_t i = 0; i < s->n; i++) {
        ErgoIoResult r = ergo_io_accept(s->lfd, NULL, NULL, ACCEPT_CLOEXEC);
        if (r.status != ERGO_IO_OK || r.res < 0) {
            s->ok = false;
            break;
        }
        int one = 1;
        setsockopt((int)r.res, IPPROTO_TCP, TCP_NODELAY, &one, sizeof one);
        hs[i] = ergo_spawn(echo_handler, (void *)(intptr_t)r.res);
    }
    for (uint32_t i = 0; i < s->n; i++) {
        if (hs[i] != NULL) {
            ergo_join(hs[i]);
        }
    }
    free(hs);
}

static void echo_main(void *arg) {
    EchoRun *e = (EchoRun *)arg;
    EchoClient *cs = (EchoClient *)calloc(e->clients, sizeof(EchoClient));
    ErgoFiber **fs = (ErgoFiber **)calloc(e->clients, sizeof(ErgoFiber *));
    struct sockaddr_in addr;
    Server srv = { -1, e->clients, true };
    ErgoFiber *server = NULL;
    if (e->tcp) {
        memset(&addr, 0, sizeof addr);
        addr.sin_family = AF_INET;
        addr.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
        srv.lfd = cloexec_socket(AF_INET, SOCK_STREAM, 0);
        socklen_t len = sizeof addr;
        CHECK(bind(srv.lfd, (struct sockaddr *)&addr, sizeof addr) == 0);
        CHECK(listen(srv.lfd, 1024) == 0);
        CHECK(getsockname(srv.lfd, (struct sockaddr *)&addr, &len) == 0);
        server = ergo_spawn(echo_server, &srv);
    }
    ErgoFiber **hs = (ErgoFiber **)calloc(e->clients, sizeof(ErgoFiber *));
    for (uint32_t i = 0; i < e->clients; i++) {
        cs[i].id = i;
        cs[i].msgs = e->msgs;
        if (e->tcp) {
            cs[i].addr = &addr;
        } else {
            int sv[2];
            CHECK(cloexec_socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);
            cs[i].fd = sv[0];
            hs[i] = ergo_spawn(echo_handler, (void *)(intptr_t)sv[1]);
        }
        fs[i] = ergo_spawn(echo_client, &cs[i]);
    }
    e->ok = true;
    for (uint32_t i = 0; i < e->clients; i++) {
        ergo_join(fs[i]);
        e->ok = e->ok && cs[i].ok;
        if (hs[i] != NULL) {
            ergo_join(hs[i]);
        }
    }
    if (server != NULL) {
        ergo_join(server);
        e->ok = e->ok && srv.ok;
        close(srv.lfd);
    }
    free(hs);
    free(fs);
    free(cs);
}

static void test_echo(uint32_t workers, uint32_t clients, uint32_t msgs, bool tcp) {
    EchoRun e = { clients, msgs, tcp, false };
    ErgoSchedConfig c = config(workers);
    ErgoSchedStats st;
    CHECK(ergo_sched_run(&c, echo_main, &e, &st) == 0);
    CHECK(e.ok);
    CHECK(st.io_ops >= (uint64_t)clients * msgs * 2u);
}

/* ---- a pipe relay: a chain of pipes, a fiber per stage ---- */

enum { STAGES = 8u, CHUNKS = 2000u, CHUNK = 512u };

static int relay_fds[STAGES + 1u][2];
static uint64_t relay_sum;

static void relay_stage(void *arg) {
    uint32_t i = (uint32_t)(uintptr_t)arg;
    uint8_t buf[CHUNK];
    for (;;) {
        ErgoIoResult r = ergo_io_read(relay_fds[i][0], buf, sizeof buf, -1);
        if (r.status != ERGO_IO_OK || r.res <= 0) {
            break;
        }
        if (!write_all(relay_fds[i + 1u][1], buf, (uint32_t)r.res)) {
            break;
        }
    }
    ergo_io_close(relay_fds[i][0]);
    ergo_io_close(relay_fds[i + 1u][1]);
}

static void relay_producer(void *arg) {
    (void)arg;
    uint8_t buf[CHUNK];
    for (uint32_t c = 0; c < CHUNKS; c++) {
        for (uint32_t i = 0; i < CHUNK; i++) {
            buf[i] = (uint8_t)(c + i);
        }
        CHECK(write_all(relay_fds[0][1], buf, CHUNK));
    }
    ergo_io_close(relay_fds[0][1]);
}

static void relay_main(void *arg) {
    (void)arg;
    for (uint32_t i = 0; i <= STAGES; i++) {
        CHECK(cloexec_pipe(relay_fds[i]) == 0);
    }
    ErgoFiber *st[STAGES];
    for (uint32_t i = 0; i < STAGES; i++) {
        st[i] = ergo_spawn(relay_stage, (void *)(uintptr_t)i);
    }
    ErgoFiber *p = ergo_spawn(relay_producer, NULL);
    uint8_t buf[CHUNK * 2u];
    uint64_t sum = 0u, n = 0u;
    for (;;) {
        ErgoIoResult r = ergo_io_read(relay_fds[STAGES][0], buf, sizeof buf, -1);
        if (r.status != ERGO_IO_OK || r.res <= 0) {
            break;
        }
        for (int64_t i = 0; i < r.res; i++) {
            sum += buf[i] * ((n + (uint64_t)i) % 251u + 1u);
        }
        n += (uint64_t)r.res;
    }
    ergo_io_close(relay_fds[STAGES][0]);
    ergo_join(p);
    for (uint32_t i = 0; i < STAGES; i++) {
        ergo_join(st[i]);
    }
    CHECK(n == (uint64_t)CHUNKS * CHUNK);
    relay_sum = sum;
}

static void test_relay(uint32_t workers) {
    uint64_t want = 0u, n = 0u;
    for (uint32_t c = 0; c < CHUNKS; c++) {
        for (uint32_t i = 0; i < CHUNK; i++, n++) {
            want += (uint8_t)(c + i) * (n % 251u + 1u);
        }
    }
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, relay_main, NULL, NULL) == 0);
    CHECK(relay_sum == want);
}

/* ---- files, descriptor passing, the kernel timeout, signalfd ---- */

static void files_main(void *arg) {
    (void)arg;
    char path[128];
#if defined(__linux__)
    snprintf(path, sizeof path, "/tmp/opencode/nb5a-io-%d", (int)getpid());
#else
    snprintf(path, sizeof path, "/tmp/nb5a-io-%d", (int)getpid());
#endif
    ErgoIoResult o = ergo_io_openat(AT_FDCWD, path, O_CREAT | O_RDWR | O_TRUNC | O_CLOEXEC, 0600u);
    CHECK(o.status == ERGO_IO_OK && o.res >= 0);
    int fd = (int)o.res;
    const char msg[] = "ergo reactor";
    ErgoIoResult w = ergo_io_write(fd, msg, sizeof msg, 0);
    CHECK(w.status == ERGO_IO_OK && w.res == (int64_t)sizeof msg);
    CHECK(ergo_io_fsync(fd).res == 0);
#if defined(__linux__)
    struct statx sx;
    memset(&sx, 0, sizeof sx);
    ErgoIoResult s = ergo_io_statx(AT_FDCWD, path, 0, STATX_SIZE, &sx);
    uint64_t size = sx.stx_size;
#else
    struct stat sx;
    memset(&sx, 0, sizeof sx);
    ErgoIoResult s = ergo_io_statx(AT_FDCWD, path, 0, 0u, &sx);
    uint64_t size = (uint64_t)sx.st_size;
#endif
    CHECK(s.status == ERGO_IO_OK && s.res == 0 && size == sizeof msg);
    char back[sizeof msg];
    ErgoIoResult r = ergo_io_read(fd, back, sizeof back, 0);
    CHECK(r.res == (int64_t)sizeof msg && memcmp(back, msg, sizeof msg) == 0);
    CHECK(ergo_io_close(fd).res == 0);
    CHECK(ergo_io_close(fd).res == -EBADF);
    unlink(path);

    /* SCM_RIGHTS: a pipe's write end through a unix socket. */
    int sv[2], p[2];
    CHECK(cloexec_socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);
    CHECK(cloexec_pipe(p) == 0);
    char one = 'f';
    struct iovec iov = { &one, 1 };
    union {
        char buf[CMSG_SPACE(sizeof(int))];
        struct cmsghdr align;
    } ctl;
    memset(&ctl, 0, sizeof ctl);
    struct msghdr mh;
    memset(&mh, 0, sizeof mh);
    mh.msg_iov = &iov;
    mh.msg_iovlen = 1;
    mh.msg_control = ctl.buf;
    mh.msg_controllen = sizeof ctl.buf;
    struct cmsghdr *cm = CMSG_FIRSTHDR(&mh);
    cm->cmsg_level = SOL_SOCKET;
    cm->cmsg_type = SCM_RIGHTS;
    cm->cmsg_len = CMSG_LEN(sizeof(int));
    memcpy(CMSG_DATA(cm), &p[1], sizeof(int));
    CHECK(ergo_io_sendmsg(sv[0], &mh, 0).res == 1);
    char got = 0;
    struct iovec iov2 = { &got, 1 };
    union {
        char buf[CMSG_SPACE(sizeof(int))];
        struct cmsghdr align;
    } ctl2;
    memset(&ctl2, 0, sizeof ctl2);
    struct msghdr mh2;
    memset(&mh2, 0, sizeof mh2);
    mh2.msg_iov = &iov2;
    mh2.msg_iovlen = 1;
    mh2.msg_control = ctl2.buf;
    mh2.msg_controllen = sizeof ctl2.buf;
    CHECK(ergo_io_recvmsg(sv[1], &mh2, RECV_CLOEXEC).res == 1 && got == 'f');
    struct cmsghdr *cm2 = CMSG_FIRSTHDR(&mh2);
    CHECK(cm2 != NULL && cm2->cmsg_type == SCM_RIGHTS);
    if (cm2 != NULL) {
        int q;
        memcpy(&q, CMSG_DATA(cm2), sizeof q);
        CHECK(ergo_io_write(q, "hi", 2u, -1).res == 2);
        char hi[2];
        CHECK(ergo_io_read(p[0], hi, 2u, -1).res == 2 && hi[0] == 'h' && hi[1] == 'i');
        ergo_io_close(q);
    }
    ergo_io_close(p[0]);
    ergo_io_close(p[1]);
    ergo_io_close(sv[0]);
    ergo_io_close(sv[1]);

    /* The kernel's timeout of zero expires; a sleep to a past deadline
       returns at once. */
    ErgoIoResult t = ergo_io_timeout(0u);
    CHECK(t.status == ERGO_IO_OK && t.res == 0);
    ErgoIoResult sl = ergo_sleep_until(ergo_now() - 1u);
    CHECK(sl.status == ERGO_IO_OK && sl.res == 0);
}

/* ---- a wait for readiness ---- */

#if defined(__linux__)
typedef struct Polled {
    int fd;
    uint32_t events;
    ErgoIoResult r;
} Polled;

static void poll_body(void *arg) {
    Polled *p = (Polled *)arg;
    p->r = ergo_io_poll(p->fd, p->events);
}

/* The write end of a pipe with no reader answers a poll for output with
   both its states (a poll for other events gets the error alone, and
   waits for nothing); a poll that waits is woken by a write and ended by
   a stop, and takes no byte. */
static void poll_main(void *arg) {
    (void)arg;
    int p[2];
    CHECK(cloexec_pipe(p) == 0);
    ergo_io_close(p[0]);
    ErgoIoResult w = ergo_io_poll(p[1], POLLOUT);
    CHECK(w.status == ERGO_IO_OK && w.res == (POLLOUT | POLLERR));
    ergo_io_close(p[1]);
    CHECK(cloexec_pipe(p) == 0);
    Polled a = { p[0], POLLIN, { 0, 0, 0 } }, b = a;
    ErgoFiber *fa = ergo_spawn(poll_body, &a);
    ErgoFiber *fb = ergo_spawn(poll_body, &b);
    ergo_yield();
    ergo_fiber_stop(fb);
    CHECK(ergo_join(fb).status == ERGO_FIBER_STOPPED && b.r.status == ERGO_IO_CANCELED);
    CHECK(ergo_io_write(p[1], "x", 1u, -1).res == 1);
    ergo_join(fa);
    CHECK(a.r.status == ERGO_IO_OK && a.r.res == POLLIN);
    char x = 0;
    CHECK(ergo_io_read(p[0], &x, 1u, -1).res == 1 && x == 'x');
    ergo_io_close(p[0]);
    ergo_io_close(p[1]);
}

static void test_poll(uint32_t workers) {
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, poll_main, NULL, NULL) == 0);
}
#endif

static int signal_fd;

#if defined(__linux__)
static void signal_reader(void *arg) {
    (void)arg;
    struct signalfd_siginfo si;
    ErgoIoResult r = ergo_io_read(signal_fd, &si, sizeof si, -1);
    CHECK(r.status == ERGO_IO_OK && r.res == (int64_t)sizeof si && si.ssi_signo == SIGUSR1);
}
#else
/* macOS: the handler writes the signal's number to a self-pipe. */
static int signal_pipe[2];

static void on_signal(int sig) {
    unsigned char b = (unsigned char)sig;
    (void)!write(signal_pipe[1], &b, 1u);
}

static void signal_reader(void *arg) {
    (void)arg;
    unsigned char b = 0;
    ErgoIoResult r = ergo_io_read(signal_fd, &b, 1u, -1);
    CHECK(r.status == ERGO_IO_OK && r.res == 1 && b == (unsigned char)SIGUSR1);
}
#endif

static void signal_main(void *arg) {
    (void)arg;
    ErgoFiber *r = ergo_spawn(signal_reader, NULL);
    ergo_yield();
    CHECK(kill(getpid(), SIGUSR1) == 0);
    ergo_join(r);
}

static void test_files_and_signals(uint32_t workers) {
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, files_main, NULL, NULL) == 0);
#if defined(__linux__)
    sigset_t set, old;
    sigemptyset(&set);
    sigaddset(&set, SIGUSR1);
    CHECK(pthread_sigmask(SIG_BLOCK, &set, &old) == 0);
    signal_fd = signalfd(-1, &set, SFD_CLOEXEC);
    CHECK(signal_fd >= 0);
    CHECK(ergo_sched_run(&c, signal_main, NULL, NULL) == 0);
    close(signal_fd);
    CHECK(pthread_sigmask(SIG_SETMASK, &old, NULL) == 0);
#else
    CHECK(cloexec_pipe(signal_pipe) == 0);
    signal_fd = signal_pipe[0];
    struct sigaction sa, olds;
    memset(&sa, 0, sizeof sa);
    sa.sa_handler = on_signal;
    sigemptyset(&sa.sa_mask);
    CHECK(sigaction(SIGUSR1, &sa, &olds) == 0);
    CHECK(ergo_sched_run(&c, signal_main, NULL, NULL) == 0);
    CHECK(sigaction(SIGUSR1, &olds, NULL) == 0);
    close(signal_pipe[0]);
    close(signal_pipe[1]);
#endif
}

/* ---- I1: a stop cancels a blocked socket read and the fiber unwinds ---- */

typedef struct Blocked {
    int fd;
    uint8_t buf[64];
    ErgoIoResult r;
    _Atomic uint32_t returns;
    _Atomic uint32_t in_read;
} Blocked;

static void blocked_reader(void *arg) {
    Blocked *b = (Blocked *)arg;
    memset(b->buf, 0xAA, sizeof b->buf);
    atomic_store(&b->in_read, 1u);
    b->r = ergo_io_read(b->fd, b->buf, sizeof b->buf, -1);
    atomic_fetch_add(&b->returns, 1u);
    /* A read that completed before the stop waits for it. */
    while (!ergo_fiber_stopping()) {
        ergo_park();
    }
}

static bool untouched(const uint8_t *p, uint32_t n) {
    for (uint32_t i = 0; i < n; i++) {
        if (p[i] != 0xAA) {
            return false;
        }
    }
    return true;
}

static void i1_main(void *arg) {
    (void)arg;
    int sv[2];
    CHECK(cloexec_socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);
    Blocked b;
    memset(&b, 0, sizeof b);
    b.fd = sv[0];
    ErgoFiber *f = ergo_spawn(blocked_reader, &b);
    while (atomic_load(&b.in_read) == 0u) {
        ergo_yield();
    }
    /* Let it reach the kernel: yields until its worker has parked it. */
    while (atomic_load(&f->state) != ERGO_FIBER_PARKED) {
        ergo_yield();
    }
    ergo_fiber_stop(f);
    ErgoFiberResult fr = ergo_join(f);
    CHECK(fr.status == ERGO_FIBER_STOPPED);
    CHECK(atomic_load(&b.returns) == 1u);
    CHECK(b.r.status == ERGO_IO_CANCELED && b.r.res == -ECANCELED);
    CHECK(untouched(b.buf, sizeof b.buf));
    /* The cancelled read consumed nothing: a byte sent after it waits. */
    CHECK(write(sv[1], "z", 1) == 1);
    char z = 0;
    CHECK(ergo_io_read(sv[0], &z, 1u, -1).res == 1 && z == 'z');
    ergo_io_close(sv[0]);
    ergo_io_close(sv[1]);
}

static void test_I1StopCancelsBlockedSocketRead(uint32_t workers) {
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, i1_main, NULL, NULL) == 0);
}

/* A long kernel timeout and a long sleep, ended by a stop. */

static ErgoIoResult long_r[2];

static void long_timeout(void *arg) {
    (void)arg;
    long_r[0] = ergo_io_timeout(3600ull * 1000000000ull);
}

static void long_sleep(void *arg) {
    (void)arg;
    long_r[1] = ergo_sleep(3600ull * 1000000000ull);
}

static void long_main(void *arg) {
    (void)arg;
    ErgoFiber *a = ergo_spawn(long_timeout, NULL);
    ErgoFiber *b = ergo_spawn(long_sleep, NULL);
    while (atomic_load(&a->state) != ERGO_FIBER_PARKED || atomic_load(&b->state) != ERGO_FIBER_PARKED) {
        ergo_yield();
    }
    ergo_fiber_stop(a);
    ergo_fiber_stop(b);
    CHECK(ergo_join(a).status == ERGO_FIBER_STOPPED);
    CHECK(ergo_join(b).status == ERGO_FIBER_STOPPED);
    CHECK(long_r[0].status == ERGO_IO_CANCELED && long_r[0].res == -ECANCELED);
    CHECK(long_r[1].status == ERGO_IO_CANCELED && long_r[1].res == -ECANCELED);
}

static void test_long_waits_stop(uint32_t workers) {
    ErgoSchedConfig c = config(workers);
    CHECK(ergo_sched_run(&c, long_main, NULL, NULL) == 0);
}

/* ---- a cancel storm: stops race completions on many sockets ---- */

enum { STORM = 256u };

typedef struct Storm {
    Blocked b[STORM];
    int peer[STORM];
} Storm;

static void storm_main(void *arg) {
    Storm *s = (Storm *)arg;
    ErgoFiber *f[STORM];
    for (uint32_t i = 0; i < STORM; i++) {
        int sv[2];
        CHECK(cloexec_socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);
        memset(&s->b[i], 0, sizeof s->b[i]);
        s->b[i].fd = sv[0];
        s->peer[i] = sv[1];
        f[i] = ergo_spawn(blocked_reader, &s->b[i]);
    }
    for (uint32_t i = 0; i < STORM; i++) {
        if (i % 2u == 0u) {
            /* Races the stop: the read may complete with it first. */
            CHECK(write(s->peer[i], "x", 1) == 1);
        }
        if (i % 3u == 0u) {
            ergo_yield();
        }
        ergo_fiber_stop(f[i]);
    }
    for (uint32_t i = 0; i < STORM; i++) {
        ErgoFiberResult fr = ergo_join(f[i]);
        Blocked *b = &s->b[i];
        CHECK(fr.status == ERGO_FIBER_STOPPED);
        CHECK(atomic_load(&b->returns) == 1u);
        if (b->r.res == 1) {
            CHECK(i % 2u == 0u && b->buf[0] == 'x' && untouched(b->buf + 1, sizeof b->buf - 1u));
        } else {
            CHECK(b->r.status == ERGO_IO_CANCELED && b->r.res == -ECANCELED);
            CHECK(untouched(b->buf, sizeof b->buf));
            if (i % 2u == 0u) {
                char x = 0;
                CHECK(recv(b->fd, &x, 1, MSG_DONTWAIT) == 1 && x == 'x');
            }
        }
        close(b->fd);
        close(s->peer[i]);
    }
}

static void test_cancel_storm(uint32_t workers, uint32_t rounds) {
    Storm *s = (Storm *)calloc(1, sizeof(Storm));
    for (uint32_t r = 0; r < rounds; r++) {
        ErgoSchedConfig c = config(workers);
        CHECK(ergo_sched_run(&c, storm_main, s, NULL) == 0);
    }
    free(s);
}

/* ---- the deterministic mode: timers on the virtual clock ---- */

enum { TIMER_FIBERS = 400u, TIMER_ROUNDS = 5u, TICK = 1000u };

static _Atomic uint32_t timer_bad;
static _Atomic uint32_t timer_fired;
static _Atomic uint32_t timer_cancelled;

static void timer_fiber(void *arg) {
    uint64_t s = (uint64_t)(uintptr_t)arg;
    for (uint32_t r = 0; r < TIMER_ROUNDS; r++) {
        uint64_t now = ergo_now();
        uint64_t t = now + 1u + seed_next(&s) % 20000u;
        ErgoIoResult res = ergo_sleep_until(t);
        uint64_t at = ergo_now();
        if (res.status == ERGO_IO_CANCELED) {
            atomic_fetch_add(&timer_cancelled, 1u);
            if (at >= t || !ergo_fiber_stopping()) {
                atomic_fetch_add(&timer_bad, 1u);
            }
            return;
        }
        /* Never before t, and woken by the first tick at or after t. */
        if (at < t || at != (t + TICK - 1u) / TICK * TICK) {
            atomic_fetch_add(&timer_bad, 1u);
        }
        atomic_fetch_add(&timer_fired, 1u);
        if (seed_next(&s) % 4u == 0u) {
            ergo_yield();
        }
    }
}

static void timer_main(void *arg) {
    uint64_t seed = (uint64_t)(uintptr_t)arg;
    ErgoFiber *f[TIMER_FIBERS];
    for (uint32_t i = 0; i < TIMER_FIBERS; i++) {
        f[i] = ergo_spawn(timer_fiber, (void *)(uintptr_t)(seed * 7919u + i * 104729u + 1u));
    }
    /* A stopper that wakes mid-run and stops every seventh. */
    ergo_sleep(30000u);
    for (uint32_t i = 0; i < TIMER_FIBERS; i += 7u) {
        ergo_fiber_stop(f[i]);
    }
    for (uint32_t i = 0; i < TIMER_FIBERS; i++) {
        ergo_join(f[i]);
    }
}

typedef struct Log {
    ErgoSchedEvent ev[1u << 15];
    uint32_t n;
    uint32_t ticks;
} Log;

static void log_event(void *ctx, const ErgoSchedEvent *ev) {
    Log *l = (Log *)ctx;
    if (ev->kind == ERGO_EV_TICK) {
        l->ticks++;
    }
    if (l->n < (1u << 15)) {
        l->ev[l->n++] = *ev;
    }
}

static void timer_run(uint64_t seed, Log *l) {
    l->n = 0u;
    l->ticks = 0u;
    ErgoSchedConfig c = config(0u);
    c.deterministic = true;
    c.seed = seed;
    c.tick_ns = TICK;
    c.hooks.event = log_event;
    c.hooks.ctx = l;
    CHECK(ergo_sched_run(&c, timer_main, (void *)(uintptr_t)seed, NULL) == 0);
}

static void test_timer_stress(void) {
    static Log a, b;
    for (uint64_t seed = 1; seed <= 4; seed++) {
        atomic_store(&timer_bad, 0u);
        atomic_store(&timer_fired, 0u);
        atomic_store(&timer_cancelled, 0u);
        timer_run(seed, &a);
        CHECK(atomic_load(&timer_bad) == 0u);
        CHECK(atomic_load(&timer_cancelled) > 0u);
        CHECK(atomic_load(&timer_fired) + atomic_load(&timer_cancelled) > TIMER_FIBERS);
        CHECK(a.ticks > 0u);
        /* The same seed replays the same events. */
        timer_run(seed, &b);
        CHECK(a.n == b.n && memcmp(a.ev, b.ev, a.n * sizeof(ErgoSchedEvent)) == 0);
    }
}

/* ---- the deterministic mode: every schedule of a read, its scripted
   completion and a stop (models/sched, IoDesign: ExactlyOnce,
   BufferSafe, StopReturns) ---- */

typedef struct Explore {
    uint32_t choice[64];
    uint32_t width[64];
    uint32_t len;
    uint32_t depth;
    bool overflow;
} Explore;

static uint32_t explore_pick(void *ctx, uint32_t n) {
    Explore *e = (Explore *)ctx;
    uint32_t d = e->depth++;
    if (d >= 64u) {
        e->overflow = true;
        return 0u;
    }
    if (d >= e->len) {
        e->choice[d] = 0u;
        e->len = d + 1u;
    }
    e->width[d] = n;
    return e->choice[d] < n ? e->choice[d] : n - 1u;
}

/* The next schedule: the last choice with a sibling left moves on. */
static bool explore_next(Explore *e) {
    e->len = e->depth < e->len ? e->depth : e->len;
    while (e->len > 0u) {
        uint32_t d = e->len - 1u;
        if (e->choice[d] + 1u < e->width[d]) {
            e->choice[d]++;
            e->depth = 0u;
            return true;
        }
        e->len--;
    }
    return false;
}

static const uint8_t script[8] = { 's', 'c', 'r', 'i', 'p', 't', 'e', 'd' };

static int64_t scripted(void *ctx, const ErgoIoDesc *op) {
    (void)ctx;
    if (op->kind == ERGO_OP_READ) {
        memcpy(op->buf, script, sizeof script);
        return (int64_t)sizeof script;
    }
    if (op->kind == ERGO_OP_SLEEP) {
        return 0;
    }
    return op->len;
}

typedef struct Scene {
    Blocked b;
    bool timer;
    ErgoIoResult sr;
} Scene;

static void scene_sleeper(void *arg) {
    Scene *s = (Scene *)arg;
    s->sr = ergo_sleep_until(5000u);
    atomic_fetch_add(&s->b.returns, 1u);
    while (!ergo_fiber_stopping()) {
        ergo_park();
    }
}

static uint64_t scene_stop_at;

static void scene_stopper(void *arg) {
    if (scene_stop_at != 0u) {
        /* Due at the sleeper's tick: the timer fires first. */
        ergo_sleep_until(scene_stop_at);
    }
    ergo_fiber_stop((ErgoFiber *)arg);
}

static void scene_main(void *arg) {
    Scene *s = (Scene *)arg;
    ErgoFiber *a = s->timer ? ergo_spawn(scene_sleeper, s) : ergo_spawn(blocked_reader, &s->b);
    ErgoFiber *b = ergo_spawn(scene_stopper, a);
    CHECK(ergo_join(a).status == ERGO_FIBER_STOPPED);
    ergo_join(b);
}

static void test_scripted_schedules(bool timer) {
    static Explore e;
    memset(&e, 0, sizeof e);
    uint32_t runs = 0u, cancelled = 0u, completed = 0u;
    for (uint32_t variant = 0; variant < (timer ? 2u : 1u); variant++) {
        scene_stop_at = variant == 0u ? 0u : 5000u;
        memset(&e, 0, sizeof e);
        do {
            e.depth = 0u;
            Scene s;
            memset(&s, 0, sizeof s);
            s.b.fd = 100;
            s.timer = timer;
            ErgoSchedConfig c = config(0u);
            c.deterministic = true;
            c.tick_ns = TICK;
            c.hooks.pick = explore_pick;
            c.hooks.complete = scripted;
            c.hooks.ctx = &e;
            CHECK(ergo_sched_run(&c, scene_main, &s, NULL) == 0);
            CHECK(!e.overflow);
            CHECK(atomic_load(&s.b.returns) == 1u);
            ErgoIoResult r = timer ? s.sr : s.b.r;
            if (r.res == -ECANCELED) {
                cancelled++;
                CHECK(r.status == ERGO_IO_CANCELED);
                CHECK(timer || untouched(s.b.buf, sizeof s.b.buf));
            } else {
                completed++;
                CHECK(timer ? r.res == 0 : (r.res == 8 && memcmp(s.b.buf, script, sizeof script) == 0));
            }
            runs++;
        } while (explore_next(&e) && runs < 100000u);
    }
    CHECK(runs < 100000u);
    CHECK(cancelled > 0u && completed > 0u);
    printf("io_test: %s schedules %u (cancelled %u, completed %u)\n", timer ? "sleep/stop" : "read/stop", runs, cancelled, completed);
}

/* ---- the benchmark ---- */

int main(int argc, char **argv) {
    if (argc == 5 && strcmp(argv[1], "--echo") == 0) {
        EchoRun e = { (uint32_t)strtoul(argv[2], NULL, 10), (uint32_t)strtoul(argv[3], NULL, 10), true, false };
        ErgoSchedConfig c = config((uint32_t)strtoul(argv[4], NULL, 10));
        ErgoSchedStats st;
        CHECK(ergo_sched_run(&c, echo_main, &e, &st) == 0);
        CHECK(e.ok);
        printf("echo: %u clients x %u messages, %u workers: %llu io ops, %llu reactor syscalls, %llu sleeps\n", e.clients, e.msgs,
               st.workers, (unsigned long long)st.io_ops, (unsigned long long)st.syscalls, (unsigned long long)st.sleeps);
        return failures != 0;
    }
    /* The cancel storm holds 512 descriptors at once; macOS starts a
       process at 256. */
    struct rlimit nofile;
    if (getrlimit(RLIMIT_NOFILE, &nofile) == 0 && nofile.rlim_cur < 4096u) {
        nofile.rlim_cur = nofile.rlim_max < 4096u ? nofile.rlim_max : 4096u;
        (void)setrlimit(RLIMIT_NOFILE, &nofile);
    }
    pthread_t dog;
    if (pthread_create(&dog, NULL, watchdog, NULL) == 0) {
        pthread_detach(dog);
    }
    phase("echo tcp 1");
    test_echo(1u, 16u, 200u, true);
    phase("echo tcp 4");
    test_echo(4u, 64u, 200u, true);
    phase("echo socketpair 1");
    test_echo(1u, 16u, 200u, false);
    phase("echo socketpair 4");
    test_echo(4u, 64u, 200u, false);
    phase("relay 1");
    test_relay(1u);
    phase("relay 4");
    test_relay(4u);
    phase("files and signals");
    test_files_and_signals(2u);
#if defined(__linux__)
    phase("poll 1");
    test_poll(1u);
    phase("poll 3");
    test_poll(3u);
#endif
    phase("I1 1");
    test_I1StopCancelsBlockedSocketRead(1u);
    phase("I1 3");
    test_I1StopCancelsBlockedSocketRead(3u);
    phase("long waits 1");
    test_long_waits_stop(1u);
    phase("long waits 3");
    test_long_waits_stop(3u);
    phase("cancel storm 1");
    test_cancel_storm(1u, 2u);
    phase("cancel storm 4");
    test_cancel_storm(4u, 4u);
    phase("timer stress");
    test_timer_stress();
    phase("scripted schedules");
    test_scripted_schedules(false);
    phase("scripted schedules det");
    test_scripted_schedules(true);
    if (failures != 0) {
        fprintf(stderr, "io_test: %d check(s) failed\n", failures);
        return 1;
    }
    printf("io_test: all checks passed\n");
    return 0;
}
