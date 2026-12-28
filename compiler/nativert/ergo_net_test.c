/* ergo_net_test.c: the law of ergo_net.c's two calls that read a socket
   into fresh texts (ergo_net_read, ergo_net_recv_fds): after the caller
   drops the texts an answer holds, the heap holds as many blocks as before
   the call, for an answer with bytes, with descriptors, with neither (the
   peer's end) and for a refusal. Run freestanding by net_read_test.ergo's
   AReadGivesItsBytesAndLeavesNoOtherBlock.

   With the argument "stopped" it is the law of the four waits a stop ends
   (ergo_net_accept, _connect, _read, _write), on the one worker a program
   runs on, over the kernel's own sockets: run by the same file's
   StoppedNetWaitGivesNothing. Each broken law writes the wait's name. */

#include "ergo_os.h"
#include "ergo_rt.h"
#include "fiber.h"

#if defined(__x86_64__)
enum { T_CONNECT = 42, T_SENDTO = 44, T_RECVFROM = 45, T_SOCKETPAIR = 53, T_GETSOCKOPT = 55 };
#elif defined(__aarch64__)
enum { T_CONNECT = 203, T_SENDTO = 206, T_RECVFROM = 207, T_SOCKETPAIR = 199, T_GETSOCKOPT = 209 };
#endif

enum { T_AF_UNIX = 1, T_AF_INET = 2, T_SOCK_STREAM_CLOEXEC = 1 | 02000000, T_EAGAIN = 11, T_EBADF = 9, T_EINVAL = 22, T_MAX = 65536 };
enum { T_SOL_SOCKET = 1, T_SO_SNDBUF = 7, T_IPPROTO_TCP = 6, T_TCP_INFO = 11, T_MSG_DONTWAIT = 0x40 };

/* TCP_INFO's first byte: the socket's state in the kernel. */
enum { T_TCP_SYN_SENT = 2 };

static int g_failures = 0;

#define OUT_LIT(s) ((void)ergo_write(2, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))

/* A failed case is named and the rest still run, so one run names every
   call that keeps a block. */
#define LAW(name, cond)                       \
    do {                                      \
        if (!(cond)) {                        \
            OUT_LIT("FAIL law " name "\n");   \
            g_failures++;                     \
        }                                     \
    } while (0)

static uint64_t live(void) { return ergo_alloc_stats().live_blocks; }

static bool text_is(ErgoStr s, const char *want, int64_t n) {
    return s.len == n && __builtin_memcmp(s.ptr, want, (size_t)n) == 0;
}

static void drop(ErgoStr s) { ergo_rc_drop((void *)s.ptr, NULL); }

/* One ergo_net_read: its bytes, its errno, and no block but its text. */
static bool reads(int64_t fd, int64_t max, const char *want, int64_t n, int64_t err) {
    uint64_t before = live();
    ErgoNetText t = ergo_net_read(fd, max);
    bool ok = text_is(t.v, want, n) && t.err == err;
    drop(t.v);
    return ok && live() == before;
}

/* One ergo_net_recv_fds: its bytes, how many descriptors came (each is
   closed), its errno, and no block but its two texts. */
static bool receives(int64_t fd, int64_t max, const char *want, int64_t n, int64_t fds, int64_t err) {
    uint64_t before = live();
    ErgoNetMsg m = ergo_net_recv_fds(fd, max, 4);
    bool ok = text_is(m.data, want, n) && m.fds.len == 4 * fds && m.err == err;
    for (int64_t i = 0; i + 4 <= m.fds.len; i += 4) {
        int32_t got;
        __builtin_memcpy(&got, m.fds.ptr + i, 4);
        ok = ergo_net_close(got) == 0 && ok;
    }
    drop(m.data);
    drop(m.fds);
    return ok && live() == before;
}

enum { STOP_ACCEPT, STOP_CONNECT, STOP_READ, STOP_WRITE };
static const char *const stop_names[] = {"Accept", "Connect", "Read", "Write"};

/* A task that makes one wait: early waits for its stop first. started and
   at say how far it came; after says that code after the wait ran, with
   what the wait gave in got. */
typedef struct NetStop {
    int wait;
    int early;
    int64_t fd;
    ErgoStr sa; /* the address a connect names, the caller's */
    int started;
    int at;
    int after;
    int64_t got;
    int64_t status;
} NetStop;

/* A closure cell as compiler/nb2/emit lays it out, with its case. */
typedef struct NetStopClo {
    void *thunk;
    int64_t (*boxed)(void *clo, const void *arg, void *out);
    const ErgoTypeDesc *desc;
    int64_t label;
    NetStop *w;
} NetStopClo;

static uint8_t stop_chunk[4096];

static void stop_law(const NetStop *w, bool ok, const char *law) {
    if (ok) {
        return;
    }
    const char *parts[] = {"FAIL law ", law, " ", stop_names[w->wait], w->early != 0 ? " (stopped before the call)\n" : " (stopped while parked)\n"};
    for (size_t i = 0; i < sizeof parts / sizeof parts[0]; i++) {
        int64_t n = 0;
        while (parts[i][n] != '\0') {
            n++;
        }
        (void)ergo_write(2, (const uint8_t *)parts[i], n);
    }
    g_failures++;
}

static int64_t stop_body(void *clo, const void *arg, void *out) {
    (void)arg;
    NetStop *w = ((NetStopClo *)clo)->w;
    w->started = 1;
    while (w->early != 0 && !ergo_fiber_stopping()) {
        ergo_yield();
    }
    w->at = 1;
    if (w->wait == STOP_ACCEPT) {
        w->got = ergo_net_accept(w->fd).fd;
    } else if (w->wait == STOP_CONNECT) {
        w->got = ergo_net_connect(w->fd, w->sa.ptr, w->sa.len);
    } else if (w->wait == STOP_READ) {
        ErgoNetText t = ergo_net_read(w->fd, T_MAX);
        w->got = t.v.len;
        drop(t.v);
    } else {
        w->got = ergo_net_write(w->fd, stop_chunk, sizeof stop_chunk).fd;
    }
    w->after = 1;
    *(int64_t *)out = 0;
    return 0;
}

/* The task, run until it is parked in its wait (one worker: this fiber
   sees at only after the task switched out, and the wait's park is its
   first switch), or until it runs, when early. */
static void *stop_start(NetStop *w) {
    NetStopClo *c = (NetStopClo *)ergo_rc_alloc(sizeof(NetStopClo), 0u, 0u);
    c->thunk = NULL;
    c->boxed = stop_body;
    c->desc = NULL;
    c->label = 0;
    c->w = w;
    void *t = ergo_task_spawn(c, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(c);
    while (w->started == 0 || (w->early == 0 && w->at == 0)) {
        ergo_yield();
    }
    return t;
}

static void stop_end(NetStop *w, void *t) {
    ergo_task_stop_join(t);
    struct {
        int64_t st;
        int64_t e;
    } ex = {7, 7};
    ergo_task_exit_contained(&ex, t, 8u);
    w->status = ex.st;
    ergo_handle_drop(t);
}

static int64_t raw_send(int64_t fd, const uint8_t *p, int64_t n) {
    return ergo_sys_call6(T_SENDTO, fd, (int64_t)(uintptr_t)p, n, T_MSG_DONTWAIT, 0, 0);
}

/* Every byte that waits on fd, read away. */
static int64_t raw_drain(int64_t fd) {
    static uint8_t buf[4096];
    int64_t sum = 0;
    for (;;) {
        int64_t r = ergo_sys_call6(T_RECVFROM, fd, (int64_t)(uintptr_t)buf, sizeof buf, T_MSG_DONTWAIT, 0, 0);
        if (r <= 0) {
            return sum;
        }
        sum += r;
    }
}

static uint8_t tcp_state(int64_t fd) {
    uint8_t info[256];
    uint32_t n = sizeof info;
    info[0] = 0;
    (void)ergo_sys_call6(T_GETSOCKOPT, fd, T_IPPROTO_TCP, T_TCP_INFO, (int64_t)(uintptr_t)info, (int64_t)(uintptr_t)&n, 0);
    return info[0];
}

/* A listener on 127.0.0.1:0, its address in *sa. */
static int64_t stop_listener(int64_t backlog, ErgoStr *sa) {
    static const uint8_t any[16] = {T_AF_INET, 0, 0, 0, 127, 0, 0, 1};
    int64_t fd = ergo_net_socket(T_AF_INET, T_SOCK_STREAM_CLOEXEC).fd;
    LAW("StopListener", ergo_net_bind(fd, any, sizeof any) == 0 && ergo_net_listen(fd, backlog) == 0);
    *sa = ergo_net_sockname(fd).v;
    return fd;
}

static int64_t raw_dial(ErgoStr sa) {
    int64_t fd = ergo_net_socket(T_AF_INET, T_SOCK_STREAM_CLOEXEC).fd;
    LAW("StopDial", ergo_sys_call6(T_CONNECT, fd, (int64_t)(uintptr_t)sa.ptr, sa.len, 0, 0, 0) == 0);
    return fd;
}

static void stop_verdict(const NetStop *w, uint64_t before) {
    stop_law(w, w->after == 0, "NoCodeRunsAfterAStoppedWait");
    stop_law(w, w->status == 3, "AStoppedWaitEndsItsTaskStopped");
    stop_law(w, live() == before, "AStoppedWaitLeavesNoBlock");
}

/* An accept nobody dials; the listener serves the next one. */
static void stopped_accept(int early) {
    NetStop w = {.wait = STOP_ACCEPT, .early = early};
    ErgoStr sa;
    w.fd = stop_listener(8, &sa);
    uint64_t before = live();
    stop_end(&w, stop_start(&w));
    stop_verdict(&w, before);
    int64_t peer = raw_dial(sa);
    int64_t got = ergo_net_accept(w.fd).fd;
    stop_law(&w, got >= 0 && ergo_net_close(got) == 0, "TheSocketServesTheNextWait");
    (void)ergo_net_close(peer);
    (void)ergo_net_close(w.fd);
    drop(sa);
}

/* A connect whose SYN is not answered: one connection fills a listener's
   queue of backlog 0. The ring submits what is queued only when no fiber
   is ready, so a yield does not send the connect: this fiber parks in a
   close of its own, queued after it, and the kernel's state of the socket
   then shows the wait. An early task yields until its stop, so this fiber
   parks in nothing before it. */
static void stopped_connect(int early) {
    NetStop w = {.wait = STOP_CONNECT, .early = early};
    int64_t l = stop_listener(0, &w.sa);
    int64_t first = raw_dial(w.sa);
    w.fd = ergo_net_socket(T_AF_INET, T_SOCK_STREAM_CLOEXEC).fd;
    int64_t spare = ergo_net_socket(T_AF_INET, T_SOCK_STREAM_CLOEXEC).fd;
    uint64_t before = live();
    void *t = stop_start(&w);
    if (early == 0) {
        stop_law(&w, ergo_net_close(spare) == 0, "TheSpareSocketCloses");
        stop_law(&w, w.after == 0 && tcp_state(w.fd) == T_TCP_SYN_SENT, "TheConnectWaits");
    }
    stop_end(&w, t);
    stop_verdict(&w, before);
    stop_law(&w, ergo_net_close(w.fd) == 0, "TheSocketIsStillItsCallers");
    if (early != 0) {
        (void)ergo_net_close(spare);
    }
    (void)ergo_net_close(first);
    (void)ergo_net_close(l);
    drop(w.sa);
}

static void stop_pair(int32_t sv[2]) {
    LAW("StopPair", ergo_sys_call6(T_SOCKETPAIR, T_AF_UNIX, T_SOCK_STREAM_CLOEXEC, 0, (int64_t)(uintptr_t)sv, 0, 0) == 0);
}

/* A read of nothing; the next read has the bytes written after it. */
static void stopped_read(int early) {
    int32_t sv[2] = {-1, -1};
    stop_pair(sv);
    NetStop w = {.wait = STOP_READ, .early = early, .fd = sv[0]};
    uint64_t before = live();
    stop_end(&w, stop_start(&w));
    stop_verdict(&w, before);
    LAW("StopPeerWrites", raw_send(sv[1], (const uint8_t *)"after", 5) == 5);
    stop_law(&w, reads(sv[0], T_MAX, "after", 5, 0), "TheSocketServesTheNextWait");
    (void)ergo_net_close(sv[0]);
    (void)ergo_net_close(sv[1]);
}

/* A write into a full socket: none of its bytes is sent, and once the
   peer read the others the next write is. */
static void stopped_write(int early) {
    int32_t sv[2] = {-1, -1};
    stop_pair(sv);
    LAW("StopSendBuffer", ergo_net_setsockopt(sv[0], T_SOL_SOCKET, T_SO_SNDBUF, 4096) == 0);
    int64_t filled = 0;
    int64_t r;
    while ((r = raw_send(sv[0], stop_chunk, sizeof stop_chunk)) > 0) {
        filled += r;
    }
    LAW("StopSocketIsFull", r == -T_EAGAIN && filled > 0);
    NetStop w = {.wait = STOP_WRITE, .early = early, .fd = sv[0]};
    uint64_t before = live();
    stop_end(&w, stop_start(&w));
    stop_verdict(&w, before);
    stop_law(&w, raw_drain(sv[1]) == filled, "AStoppedWriteSendsNothing");
    stop_law(&w, ergo_net_write(sv[0], stop_chunk, 5).fd == 5 && raw_drain(sv[1]) == 5, "TheSocketServesTheNextWait");
    (void)ergo_net_close(sv[0]);
    (void)ergo_net_close(sv[1]);
}

/* A parked read the kernel completes before its stop: the bytes it took
   are the task's, or are still on the socket, and none is lost. */
static void completed_read(void) {
    int32_t sv[2] = {-1, -1};
    stop_pair(sv);
    int64_t kept = 0;
    for (int i = 0; i < 64; i++) {
        NetStop w = {.wait = STOP_READ, .fd = sv[0]};
        uint64_t before = live();
        void *t = stop_start(&w);
        LAW("StopPeerWrites", raw_send(sv[1], stop_chunk, i + 1) == i + 1);
        stop_end(&w, t);
        kept += w.after;
        stop_law(&w, (w.after != 0 ? w.got : 0) + raw_drain(sv[0]) == i + 1, "ACompletedReadLosesNoByte");
        stop_law(&w, live() == before, "ACompletedReadLeavesNoBlock");
    }
    LAW("ACompletedReadKeepsItsResult", kept == 64);
    (void)ergo_net_close(sv[0]);
    (void)ergo_net_close(sv[1]);
}

static void stopped_laws(void *arg) {
    (void)arg;
    for (int early = 0; early <= 1; early++) {
        stopped_accept(early);
        stopped_connect(early);
        stopped_read(early);
        stopped_write(early);
    }
    completed_read();
}

int main(int argc, char **argv) {
    if (argc > 1 && argv[1][0] == 's') {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.workers = 1u;
        LAW("SchedRuns", ergo_sched_run(&c, stopped_laws, NULL, NULL) == 0);
        return g_failures != 0;
    }
    int32_t sv[2] = {-1, -1};
    LAW("SocketPair", ergo_sys_call6(T_SOCKETPAIR, T_AF_UNIX, T_SOCK_STREAM_CLOEXEC, 0, (int64_t)(uintptr_t)sv, 0, 0) == 0);
    const uint8_t *hi = (const uint8_t *)"hi";
    const uint8_t *fd = (const uint8_t *)&sv[1];

    LAW("WriteForRead", ergo_net_write(sv[1], hi, 2).fd == 2);
    LAW("ReadBytes", reads(sv[0], T_MAX, "hi", 2, 0));
    LAW("ReadRefusesNoRoom", reads(sv[0], 0, "", 0, T_EINVAL));
    LAW("ReadOfNoDescriptorFails", reads(-1, T_MAX, "", 0, T_EBADF));

    LAW("SendBytes", ergo_net_send_fds(sv[1], hi, 2, hi, 0).fd == 2);
    LAW("ReceiveBytes", receives(sv[0], T_MAX, "hi", 2, 0, 0));
    LAW("SendDescriptor", ergo_net_send_fds(sv[1], hi, 1, fd, 4).fd == 1);
    LAW("ReceiveBytesAndDescriptor", receives(sv[0], T_MAX, "h", 1, 1, 0));
    LAW("ReceiveRefusesNoRoom", receives(sv[0], 0, "", 0, 0, T_EINVAL));
    LAW("ReceiveOnNoDescriptorFails", receives(-1, T_MAX, "", 0, 0, T_EBADF));

    LAW("ClosePeer", ergo_net_close(sv[1]) == 0);
    LAW("ReadAtTheEnd", reads(sv[0], T_MAX, "", 0, 0));
    LAW("ReceiveAtTheEnd", receives(sv[0], T_MAX, "", 0, 0, 0));
    LAW("CloseOwn", ergo_net_close(sv[0]) == 0);

    if (g_failures != 0) {
        return 1;
    }
    OUT_LIT("ergo_net_test: all laws hold\n");
    return 0;
}
