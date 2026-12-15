/* ergo_net_darwin.c's laws on macOS: each primitive over loopback TCP
   and a Unix socketpair, off a fiber (the direct calls) and on a
   scheduler fiber (io_darwin_kqueue.c's reactor). What each catches:

   - a socket, an accepted socket and a received descriptor are
     close-on-exec, and the sockets quiet on a reset peer: a write to a
     closed peer answers EPIPE, and the process lives (SIGPIPE keeps its
     default action here, so a missing SO_NOSIGPIPE ends the test);
   - a sockaddr with a length byte of 0 binds and connects (the length
     set before the call);
   - sockname and peername cross the kernel's bytes: the client's
     sockname is the accepted socket's peername;
   - SCM_RIGHTS carries descriptors that work on the far side, and a
     message with more than the room sets MSG_CTRUNC;
   - a connect on a fiber leaves its socket blocking, as off one.

   No wait is timed: the EPIPE loop is bounded by a count of writes. */
#include <errno.h>
#include <fcntl.h>
#include <netinet/in.h>
#include <stdio.h>
#include <string.h>
#include <sys/socket.h>
#include <unistd.h>

#include "fiber.h"

typedef struct {
    int64_t fd, err, regular;
} ErgoNetOpen;
ErgoNetFD ergo_net_dup(int64_t fd);
ErgoNetFD ergo_net_kind(int64_t fd);
ErgoNetOpen ergo_net_open_file(const uint8_t *p, int64_t n);

static int failures = 0;

#define CHECK(cond)                                                                                     \
    do {                                                                                                \
        if (!(cond)) {                                                                                  \
            fprintf(stderr, "ergo_net_darwin_test: %s:%d: check failed: %s\n", __FILE__, __LINE__, #cond); \
            failures++;                                                                                 \
        }                                                                                               \
    } while (0)

static bool cloexec(int64_t fd) { return (fcntl((int)fd, F_GETFD) & FD_CLOEXEC) != 0; }

static bool nosigpipe(int64_t fd) {
    int v = 0;
    socklen_t n = sizeof v;
    return getsockopt((int)fd, SOL_SOCKET, SO_NOSIGPIPE, &v, &n) == 0 && v != 0;
}

static bool same(ErgoStr s, const char *t) { return s.len == (int64_t)strlen(t) && memcmp(s.ptr, t, (size_t)s.len) == 0; }

/* 127.0.0.1:port as std net's body writes it, its length byte 0. */
static void loopback(uint8_t sa[16], uint16_t port) {
    memset(sa, 0, 16);
    sa[1] = AF_INET;
    sa[2] = (uint8_t)(port >> 8);
    sa[3] = (uint8_t)port;
    sa[4] = 127;
    sa[7] = 1;
}

/* A listening socket on an ephemeral loopback port: its fd, its port. */
static int64_t listener(uint16_t *port) {
    ErgoNetFD l = ergo_net_socket(AF_INET, SOCK_STREAM);
    CHECK(l.err == 0 && l.fd >= 0);
    CHECK(cloexec(l.fd));
    CHECK(nosigpipe(l.fd));
    CHECK(ergo_net_setsockopt(l.fd, SOL_SOCKET, SO_REUSEADDR, 1) == 0);
    uint8_t sa[16];
    loopback(sa, 0);
    CHECK(ergo_net_bind(l.fd, sa, 16) == 0);
    CHECK(ergo_net_listen(l.fd, 16) == 0);
    ErgoNetText name = ergo_net_sockname(l.fd);
    CHECK(name.err == 0 && name.v.len == 16);
    CHECK(name.v.ptr[0] == 16 && name.v.ptr[1] == AF_INET && name.v.ptr[4] == 127 && name.v.ptr[7] == 1);
    *port = (uint16_t)(name.v.ptr[2] << 8 | name.v.ptr[3]);
    CHECK(*port != 0);
    return l.fd;
}

static int64_t dial(uint16_t port) {
    ErgoNetFD c = ergo_net_socket(AF_INET, SOCK_STREAM);
    CHECK(c.err == 0);
    CHECK(cloexec(c.fd) && nosigpipe(c.fd));
    uint8_t sa[16];
    loopback(sa, port);
    int64_t e = ergo_net_connect(c.fd, sa, 16);
    CHECK(e == 0);
    if (e != 0) {
        /* No peer to accept: the caller's accept would block for ever. */
        ergo_net_close(c.fd);
        return -1;
    }
    CHECK((fcntl((int)c.fd, F_GETFL) & O_NONBLOCK) == 0);
    return c.fd;
}

/* Writes to fd until one fails other than with the peer's reset (which
   a write may meet first, as the RST lands), at most limit of them: its
   errno. */
static int64_t write_until_failure(int64_t fd, int limit) {
    for (int i = 0; i < limit; i++) {
        ErgoNetFD w = ergo_net_write(fd, (const uint8_t *)"after", 5);
        if (w.err != 0 && w.err != ECONNRESET) {
            return w.err;
        }
    }
    return 0;
}

static void tcp_off_fiber(void) {
    uint16_t port;
    int64_t l = listener(&port);
    int64_t c = dial(port);
    if (c < 0) {
        return;
    }
    ErgoNetFD a = ergo_net_accept(l);
    CHECK(a.err == 0 && cloexec(a.fd) && nosigpipe(a.fd));
    ErgoNetText local = ergo_net_sockname(c);
    ErgoNetText peer = ergo_net_peername(a.fd);
    CHECK(local.err == 0 && peer.err == 0 && local.v.len == peer.v.len && memcmp(local.v.ptr, peer.v.ptr, (size_t)local.v.len) == 0);
    ErgoNetText back = ergo_net_peername(c);
    CHECK(back.err == 0 && back.v.len == 16 && (back.v.ptr[2] << 8 | back.v.ptr[3]) == port);
    ErgoNetFD k = ergo_net_kind(a.fd);
    CHECK(k.err == 0 && k.fd == SOCK_STREAM);
    ErgoNetFD w = ergo_net_write(c, (const uint8_t *)"hello", 5);
    CHECK(w.err == 0 && w.fd == 5);
    ErgoNetText r = ergo_net_read(a.fd, 64);
    CHECK(r.err == 0 && same(r.v, "hello"));
    ErgoNetFD d = ergo_net_dup(a.fd);
    CHECK(d.err == 0 && d.fd != a.fd && cloexec(d.fd));
    CHECK(ergo_net_close(d.fd) == 0);
    CHECK(ergo_net_close(c) == 0);
    r = ergo_net_read(a.fd, 64);
    CHECK(r.err == 0 && r.v.len == 0);
    CHECK(write_until_failure(a.fd, 1 << 16) == EPIPE);
    CHECK(ergo_net_close(a.fd) == 0);
    CHECK(ergo_net_close(l) == 0);
    CHECK(ergo_net_close(l) == EBADF);
    CHECK(ergo_net_read(l, 0).err == EINVAL);
    CHECK(ergo_net_bind(l, (const uint8_t *)"", 0) == EINVAL);
}

static void unix_pair(int sv[2]) {
    CHECK(socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);
}

static int64_t fds_of(ErgoStr s, int i) {
    int32_t v;
    memcpy(&v, s.ptr + 4 * i, 4);
    return v;
}

static const char *self_path;

static void unix_off_fiber(void) {
    int sv[2];
    unix_pair(sv);
    int p[2];
    CHECK(pipe(p) == 0);
    /* The test's own binary: a regular file wherever it runs from. */
    const char *self = self_path;
    ErgoNetOpen f = ergo_net_open_file((const uint8_t *)self, (int64_t)strlen(self));
    CHECK(f.err == 0 && f.fd >= 0 && f.regular == 1 && cloexec(f.fd));
    ErgoNetOpen dir = ergo_net_open_file((const uint8_t *)".", 1);
    CHECK(dir.err == 0 && dir.regular == 0);
    CHECK(ergo_net_open_file((const uint8_t *)"a\0b", 3).err == EINVAL);
    uint8_t fds[8];
    int32_t a = p[0], b = (int32_t)f.fd;
    memcpy(fds, &a, 4);
    memcpy(fds + 4, &b, 4);
    ErgoNetFD s = ergo_net_send_fds(sv[0], (const uint8_t *)"fds", 3, fds, 8);
    CHECK(s.err == 0 && s.fd == 3);
    if (s.err != 0) {
        /* No message to wait for: the rest would block for ever. */
        return;
    }
    ErgoNetMsg m = ergo_net_recv_fds(sv[1], 64, 4);
    CHECK(m.err == 0 && same(m.data, "fds") && m.fds.len == 8 && (m.flags & MSG_CTRUNC) == 0);
    if (m.fds.len == 8) {
        int64_t pr = fds_of(m.fds, 0), fr = fds_of(m.fds, 1);
        CHECK(pr != p[0] && fr != f.fd && cloexec(pr) && cloexec(fr));
        CHECK(write(p[1], "pipe", 4) == 4);
        ErgoNetText r = ergo_net_read(pr, 64);
        CHECK(r.err == 0 && same(r.v, "pipe"));
        r = ergo_net_read(fr, 4);
        CHECK(r.err == 0 && r.v.len == 4 && memcmp(r.v.ptr, "\xcf\xfa\xed\xfe", 4) == 0);
        CHECK(ergo_net_close(pr) == 0 && ergo_net_close(fr) == 0);
    }
    /* A received socket is sealed as a made one. */
    int inner[2];
    unix_pair(inner);
    a = inner[0];
    memcpy(fds, &a, 4);
    s = ergo_net_send_fds(sv[0], (const uint8_t *)"s", 1, fds, 4);
    CHECK(s.err == 0);
    if (s.err != 0) {
        return;
    }
    m = ergo_net_recv_fds(sv[1], 64, 1);
    CHECK(m.err == 0 && m.fds.len == 4);
    if (m.fds.len == 4) {
        int64_t got = fds_of(m.fds, 0);
        CHECK(cloexec(got) && nosigpipe(got));
        CHECK(ergo_net_close(got) == 0);
    }
    close(inner[0]);
    close(inner[1]);
    /* Three descriptors into the room of one: MSG_CTRUNC. */
    int32_t three[3] = {p[0], p[1], (int32_t)f.fd};
    s = ergo_net_send_fds(sv[0], (const uint8_t *)"t", 1, (const uint8_t *)three, 12);
    CHECK(s.err == 0);
    if (s.err != 0) {
        return;
    }
    m = ergo_net_recv_fds(sv[1], 64, 1);
    CHECK(m.err == 0 && (m.flags & MSG_CTRUNC) != 0);
    for (int64_t i = 0; i < m.fds.len / 4; i++) {
        CHECK(ergo_net_close(fds_of(m.fds, (int)i)) == 0);
    }
    CHECK(ergo_net_send_fds(sv[0], (const uint8_t *)"x", 1, fds, 3).err == EINVAL);
    CHECK(ergo_net_recv_fds(sv[1], 64, 65).err == EINVAL);
    /* A closed peer: EPIPE, no signal. */
    int64_t keep = sv[0];
    int one = 1;
    CHECK(setsockopt(sv[0], SOL_SOCKET, SO_NOSIGPIPE, &one, sizeof one) == 0);
    CHECK(ergo_net_close(sv[1]) == 0);
    CHECK(ergo_net_write(keep, (const uint8_t *)"x", 1).err == EPIPE);
    CHECK(ergo_net_close(keep) == 0);
    close(p[0]);
    close(p[1]);
    close((int)f.fd);
    close((int)dir.fd);
}

/* ---- on a scheduler fiber ---- */

typedef struct {
    int64_t l;
    bool ok;
} Server;

static void serve(void *arg) {
    Server *s = (Server *)arg;
    ErgoNetFD a = ergo_net_accept(s->l);
    CHECK(a.err == 0 && cloexec(a.fd) && nosigpipe(a.fd));
    ErgoNetText r = ergo_net_read(a.fd, 64);
    CHECK(r.err == 0 && same(r.v, "ping"));
    ErgoNetFD w = ergo_net_write(a.fd, (const uint8_t *)"pong", 4);
    CHECK(w.err == 0 && w.fd == 4);
    r = ergo_net_read(a.fd, 64);
    CHECK(r.err == 0 && r.v.len == 0);
    CHECK(write_until_failure(a.fd, 1 << 16) == EPIPE);
    CHECK(ergo_net_close(a.fd) == 0);
    s->ok = true;
}

typedef struct {
    int64_t fd;
    bool ok;
} Receiver;

static void receive(void *arg) {
    Receiver *rv = (Receiver *)arg;
    ErgoNetMsg m = ergo_net_recv_fds(rv->fd, 64, 2);
    CHECK(m.err == 0 && same(m.data, "fd") && m.fds.len == 4);
    if (m.fds.len == 4) {
        int64_t got = fds_of(m.fds, 0);
        CHECK(cloexec(got));
        ErgoNetText r = ergo_net_read(got, 64);
        CHECK(r.err == 0 && same(r.v, "through"));
        CHECK(ergo_net_close(got) == 0);
    }
    rv->ok = true;
}

static void fiber_main(void *arg) {
    (void)arg;
    CHECK(ergo_fiber_current() != NULL);
    uint16_t port;
    Server s = {listener(&port), false};
    ErgoFiber *srv = ergo_spawn(serve, &s);
    int64_t c = dial(port);
    if (c < 0) {
        /* The server's accept is canceled, not left waiting. */
        ergo_fiber_stop(srv);
        ergo_join(srv);
        return;
    }
    ErgoNetFD w = ergo_net_write(c, (const uint8_t *)"ping", 4);
    CHECK(w.err == 0 && w.fd == 4);
    ErgoNetText r = ergo_net_read(c, 64);
    CHECK(r.err == 0 && same(r.v, "pong"));
    CHECK(ergo_net_close(c) == 0);
    ergo_join(srv);
    CHECK(s.ok);
    CHECK(ergo_net_close(s.l) == 0);

    int sv[2];
    unix_pair(sv);
    Receiver rv = {sv[1], false};
    ErgoFiber *rf = ergo_spawn(receive, &rv);
    int p[2];
    CHECK(pipe(p) == 0);
    CHECK(write(p[1], "through", 7) == 7);
    int32_t pr = p[0];
    ErgoNetFD s2 = ergo_net_send_fds(sv[0], (const uint8_t *)"fd", 2, (const uint8_t *)&pr, 4);
    CHECK(s2.err == 0);
    if (s2.err != 0) {
        /* The receiver's recv ends at the peer's close, not never. */
        shutdown(sv[0], SHUT_RDWR);
    }
    ergo_join(rf);
    CHECK(rv.ok);
    close(p[0]);
    close(p[1]);
    CHECK(ergo_net_close(sv[0]) == 0 && ergo_net_close(sv[1]) == 0);
}

static void on_fiber(void) {
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = 2;
    ErgoSchedStats st;
    memset(&st, 0, sizeof st);
    CHECK(ergo_sched_run(&c, fiber_main, NULL, &st) == 0);
    /* The waits went through the reactor. */
    CHECK(st.io_ops > 0);
}

int main(int argc, char **argv) {
    (void)argc;
    self_path = argv[0];
    CHECK(ergo_fiber_current() == NULL);
    tcp_off_fiber();
    unix_off_fiber();
    on_fiber();
    if (failures != 0) {
        fprintf(stderr, "ergo_net_darwin_test: %d failures\n", failures);
        return 1;
    }
    printf("ergo_net_darwin_test: ok\n");
    return 0;
}
