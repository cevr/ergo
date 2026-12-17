/* ergo_net_darwin.c: ergo_net.c's sixteen socket primitives for macOS,
   over libSystem (macOS has no stable system-call numbers a program may
   make, as ergo_sys_darwin.c says). The interface is ergo_net.c's,
   unchanged: one call each, its result and the errno (0 on success), the
   errno libSystem's, since std net's body (native.ergo) passes and reads
   Darwin's numbers when built for Darwin (AF_INET6 30, SOL_SOCKET
   0xffff, MSG_CTRUNC 0x20, the BSD sockaddr with its length byte).

   Linux's atomic flags have no Darwin twin, so each is a call after the
   descriptor is made: FD_CLOEXEC by fcntl(F_SETFD) on what socket,
   accept, dup and SCM_RIGHTS recvmsg give (where Linux has SOCK_CLOEXEC,
   accept4, F_DUPFD_CLOEXEC and MSG_CMSG_CLOEXEC), and SO_NOSIGPIPE on each
   socket among them (where Linux writes with MSG_NOSIGNAL): a write to a
   peer that reset gives EPIPE, never the signal. A sockaddr whose length
   byte is 0 has it set to the length given before bind and connect.

   On a fiber the calls that wait (accept, connect, read, write, close,
   sendmsg, recvmsg) are the reactor's (sched.h's ergo_io_*, kqueue's
   here): the fiber parks on the operation. The kqueue connect makes the
   socket nonblocking to wait for its handshake; its flags are put back
   after, so the socket stays the blocking descriptor both ways expect.
   Off a fiber, or with no scheduler linked (its symbols are weak, as in
   ergo_net.c), the call is made here, EINTR retried for the waits. On any
   other target this file is empty. */
#if defined(__APPLE__)
#include "ergo_rt.h"

#include <errno.h>
#include <fcntl.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/uio.h>
#include <unistd.h>

enum {
    /* The most descriptors one message carries (Go's MaxControlFDs). */
    NET_FDS_MAX = 64,
    /* The largest sockaddr the kernel gives (sockaddr_storage). */
    NET_ADDR_MAX = 128,
    NET_READ_MAX = 65536,
    NET_PATH_MAX = 1024
};

/* The reactor's calls and the running fiber, weak (sched.h's types,
   restated as ergo_net.c restates them). */
typedef struct ErgoFiber ErgoFiber;
typedef struct NetIo {
    int64_t res;
    uint32_t status;
    uint32_t _pad;
} NetIo;
enum { NET_IO_UNSUPPORTED = 2 };
__attribute__((weak)) ErgoFiber *ergo_fiber_current(void);
__attribute__((weak)) NetIo ergo_io_read(int32_t fd, void *buf, uint32_t len, int64_t off);
__attribute__((weak)) NetIo ergo_io_accept(int32_t fd, void *addr, void *addrlen, int32_t flags);
__attribute__((weak)) NetIo ergo_io_connect(int32_t fd, const void *addr, uint32_t addrlen);
__attribute__((weak)) NetIo ergo_io_close(int32_t fd);
__attribute__((weak)) NetIo ergo_io_sendmsg(int32_t fd, const void *msg, int32_t flags);
__attribute__((weak)) NetIo ergo_io_recvmsg(int32_t fd, void *msg, int32_t flags);

/* ergo_fs.c's two helpers, weak: a program that links ergo_fs.c takes
   its own; a test of this file alone takes these, the same blocks
   (ergo_fs.c's HOST_BYTES tag). */
__attribute__((weak)) ErgoStr ergo_host_text(const uint8_t *p, int64_t n) {
    uint8_t *q = ergo_rc_alloc((uint64_t)(n <= 0 ? 1 : n), 0x5354u, 0u);
    if (q == NULL) {
        static const char msg[] = "fatal error: runtime: out of memory\n";
        (void)ergo_sys_write(2, msg, sizeof msg - 1);
        ergo_sys_exit(2);
    }
    if (n > 0) {
        __builtin_memcpy(q, p, (size_t)n);
    }
    ErgoStr s;
    s.ptr = q;
    s.len = n < 0 ? 0 : n;
    return s;
}

__attribute__((weak)) int64_t ergo_host_cpath(const uint8_t *p, int64_t n, char out[4096]) {
    for (int64_t i = 0; i < n; i++) {
        if (p[i] == 0) {
            return -EINVAL;
        }
    }
    if (n >= NET_PATH_MAX) {
        return -ENAMETOOLONG;
    }
    if (n > 0) {
        __builtin_memcpy(out, p, (size_t)n);
    }
    out[n] = 0;
    return 0;
}

static bool on_fiber(void) { return ergo_fiber_current != NULL && ergo_fiber_current() != NULL; }

/* Whether the reactor served the call; its result in *r when it did. */
static bool reactor(NetIo x, int64_t *r) {
    if (x.status == NET_IO_UNSUPPORTED) {
        return false;
    }
    *r = x.res;
    return true;
}

static int64_t neg(int64_t r) { return r < 0 ? -(int64_t)errno : r; }

static ErgoNetFD fd_result(int64_t r) {
    ErgoNetFD out;
    out.fd = r < 0 ? -1 : r;
    out.err = r < 0 ? -r : 0;
    return out;
}

static int64_t err_of(int64_t r) { return r < 0 ? -r : 0; }

/* A fresh descriptor made close-on-exec and, a socket, quiet on a reset
   peer (SO_NOSIGPIPE; ENOTSOCK on another kind is no failure). */
static void seal(int fd) {
    fcntl(fd, F_SETFD, FD_CLOEXEC);
    int one = 1;
    setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, sizeof one);
}

/* sa's bytes in buf with the length byte set (BSD sockaddr): n when sa
   gave 0 there. */
static const uint8_t *with_len(const uint8_t *sa, int64_t n, uint8_t buf[NET_ADDR_MAX]) {
    if (sa[0] != 0) {
        return sa;
    }
    __builtin_memcpy(buf, sa, (size_t)n);
    buf[0] = (uint8_t)n;
    return buf;
}

/* socket(family, typ, 0): typ is the body's (SOCK_STREAM). */
ErgoNetFD ergo_net_socket(int64_t family, int64_t typ) {
    int64_t r = neg(socket((int)family, (int)typ, 0));
    if (r >= 0) {
        seal((int)r);
    }
    return fd_result(r);
}

/* setsockopt(fd, level, opt, &value, 4) of an int option. */
int64_t ergo_net_setsockopt(int64_t fd, int64_t level, int64_t opt, int64_t value) {
    int v = (int)value;
    return err_of(neg(setsockopt((int)fd, (int)level, (int)opt, &v, sizeof v)));
}

int64_t ergo_net_bind(int64_t fd, const uint8_t *sa, int64_t n) {
    if (n <= 0 || n > NET_ADDR_MAX) {
        return EINVAL;
    }
    uint8_t buf[NET_ADDR_MAX];
    return err_of(neg(bind((int)fd, (const struct sockaddr *)with_len(sa, n, buf), (socklen_t)n)));
}

int64_t ergo_net_listen(int64_t fd, int64_t backlog) {
    return err_of(neg(listen((int)fd, (int)backlog)));
}

/* accept(fd, NULL, NULL), then sealed: the body reads the peer with
   getpeername. */
ErgoNetFD ergo_net_accept(int64_t fd) {
    int64_t r;
    if (!(on_fiber() && ergo_io_accept != NULL && reactor(ergo_io_accept((int32_t)fd, NULL, NULL, O_CLOEXEC), &r))) {
        do {
            r = neg(accept((int)fd, NULL, NULL));
        } while (r == -EINTR);
    }
    if (r >= 0) {
        seal((int)r);
    }
    return fd_result(r);
}

/* connect(fd, sa): a blocking socket's connect waits for the handshake;
   the reactor's waits on the fiber, its socket's flags put back after. */
int64_t ergo_net_connect(int64_t fd, const uint8_t *sa, int64_t n) {
    if (n <= 0 || n > NET_ADDR_MAX) {
        return EINVAL;
    }
    uint8_t buf[NET_ADDR_MAX];
    const uint8_t *a = with_len(sa, n, buf);
    int64_t r;
    bool served = false;
    if (on_fiber() && ergo_io_connect != NULL) {
        int fl = fcntl((int)fd, F_GETFL);
        served = reactor(ergo_io_connect((int32_t)fd, a, (uint32_t)n), &r);
        if (fl >= 0) {
            fcntl((int)fd, F_SETFL, fl);
        }
    }
    if (!served) {
        r = neg(connect((int)fd, (const struct sockaddr *)a, (socklen_t)n));
    }
    return err_of(r);
}

/* One read of at most max bytes (max in 1..64 KiB, else EINVAL), into a
   block of the allocator: the bytes, "" at the end. */
ErgoNetText ergo_net_read(int64_t fd, int64_t max) {
    ErgoNetText out;
    out.v = ergo_host_text((const uint8_t *)"", 0);
    out.err = 0;
    if (max <= 0 || max > NET_READ_MAX) {
        out.err = EINVAL;
        return out;
    }
    uint8_t *p = (uint8_t *)ergo_alloc((size_t)max);
    if (p == NULL) {
        out.err = ENOMEM;
        return out;
    }
    int64_t r;
    if (!(on_fiber() && ergo_io_read != NULL && reactor(ergo_io_read((int32_t)fd, p, (uint32_t)max, -1), &r))) {
        do {
            r = neg(read((int)fd, p, (size_t)max));
        } while (r == -EINTR);
    }
    if (r < 0) {
        out.err = -r;
    } else if (r > 0) {
        out.v = ergo_host_text(p, r);
    }
    ergo_free(p);
    return out;
}

static int64_t send_msg(int64_t fd, struct msghdr *msg) {
    int64_t r;
    if (!(on_fiber() && ergo_io_sendmsg != NULL && reactor(ergo_io_sendmsg((int32_t)fd, msg, 0), &r))) {
        do {
            r = neg(sendmsg((int)fd, msg, 0));
        } while (r == -EINTR);
    }
    return r;
}

/* One write of data (sendmsg; the socket's SO_NOSIGPIPE keeps a reset
   peer to EPIPE): the bytes written. */
ErgoNetFD ergo_net_write(int64_t fd, const uint8_t *p, int64_t n) {
    struct iovec iov = {(void *)(uintptr_t)p, (size_t)n};
    struct msghdr msg;
    __builtin_memset(&msg, 0, sizeof msg);
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    return fd_result(send_msg(fd, &msg));
}

int64_t ergo_net_close(int64_t fd) {
    int64_t r;
    if (!(on_fiber() && ergo_io_close != NULL && reactor(ergo_io_close((int32_t)fd), &r))) {
        r = neg(close((int)fd));
    }
    return err_of(r);
}

static ErgoNetText name_of(bool peer, int64_t fd) {
    uint8_t sa[NET_ADDR_MAX];
    socklen_t n = NET_ADDR_MAX;
    ErgoNetText out;
    int r = peer ? getpeername((int)fd, (struct sockaddr *)sa, &n) : getsockname((int)fd, (struct sockaddr *)sa, &n);
    if (r < 0) {
        out.err = errno;
        out.v = ergo_host_text((const uint8_t *)"", 0);
        return out;
    }
    out.v = ergo_host_text(sa, n < NET_ADDR_MAX ? (int64_t)n : NET_ADDR_MAX);
    out.err = 0;
    return out;
}

/* fcntl(fd, F_DUPFD_CLOEXEC, 0), quiet on a reset peer as the sockets
   made here: the duplicate (std net's FD Dup and AdoptFD). */
ErgoNetFD ergo_net_dup(int64_t fd) {
    int64_t r = neg(fcntl((int)fd, F_DUPFD_CLOEXEC, 0));
    if (r >= 0) {
        seal((int)r);
    }
    return fd_result(r);
}

/* getsockopt(fd, SOL_SOCKET, SO_TYPE): the socket's type. */
ErgoNetFD ergo_net_kind(int64_t fd) {
    int v = 0;
    socklen_t n = sizeof v;
    ErgoNetFD out;
    int64_t r = neg(getsockopt((int)fd, SOL_SOCKET, SO_TYPE, &v, &n));
    out.fd = r < 0 ? 0 : v;
    out.err = err_of(r);
    return out;
}

/* open(path, O_RDONLY|O_CLOEXEC), EINTR retried as os.Open, then fstat:
   the descriptor (-1 when the open failed), the errno of the open or else
   of the fstat, and 1 when the file is a regular one. */
typedef struct {
    int64_t fd, err, regular;
} ErgoNetOpen;

ErgoNetOpen ergo_net_open_file(const uint8_t *p, int64_t n) {
    ErgoNetOpen out = {-1, 0, 0};
    char path[4096];
    int64_t e = ergo_host_cpath(p, n, path);
    if (e < 0) {
        out.err = -e;
        return out;
    }
    int64_t r;
    do {
        r = neg(open(path, O_RDONLY | O_CLOEXEC));
    } while (r == -EINTR);
    if (r < 0) {
        out.err = -r;
        return out;
    }
    out.fd = r;
    struct stat st;
    if (fstat((int)r, &st) < 0) {
        out.err = errno;
        return out;
    }
    out.regular = S_ISREG(st.st_mode) ? 1 : 0;
    return out;
}

/* getsockname(fd) and getpeername(fd): the kernel's sockaddr bytes. */
ErgoNetText ergo_net_sockname(int64_t fd) { return name_of(false, fd); }

ErgoNetText ergo_net_peername(int64_t fd) { return name_of(true, fd); }

/* The descriptors a body names cross as 4 bytes each, little-endian. */
static int32_t fd_at(const uint8_t *p) {
    return (int32_t)((uint32_t)p[0] | (uint32_t)p[1] << 8 | (uint32_t)p[2] << 16 | (uint32_t)p[3] << 24);
}

/* Room for one SCM_RIGHTS message of NET_FDS_MAX descriptors. */
typedef union NetControl {
    struct cmsghdr h;
    uint8_t b[CMSG_SPACE(NET_FDS_MAX * sizeof(int))];
} NetControl;

/* One sendmsg of data carrying the descriptors fds names in one
   SCM_RIGHTS message (none for ""): the bytes written. More than 64
   descriptors, or a length not a multiple of 4, is EINVAL. */
ErgoNetFD ergo_net_send_fds(int64_t fd, const uint8_t *p, int64_t n, const uint8_t *fds, int64_t fn) {
    if (fn < 0 || fn % 4 != 0 || fn / 4 > NET_FDS_MAX) {
        return fd_result(-EINVAL);
    }
    NetControl control;
    struct iovec iov = {(void *)(uintptr_t)p, (size_t)n};
    struct msghdr msg;
    __builtin_memset(&msg, 0, sizeof msg);
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    if (fn > 0) {
        __builtin_memset(&control, 0, sizeof control);
        msg.msg_control = &control;
        msg.msg_controllen = (socklen_t)CMSG_SPACE((size_t)fn);
        struct cmsghdr *h = CMSG_FIRSTHDR(&msg);
        h->cmsg_len = (socklen_t)CMSG_LEN((size_t)fn);
        h->cmsg_level = SOL_SOCKET;
        h->cmsg_type = SCM_RIGHTS;
        uint8_t *at = CMSG_DATA(h);
        for (int64_t i = 0; i < fn / 4; i++) {
            int32_t v = fd_at(fds + 4 * i);
            __builtin_memcpy(at + 4 * i, &v, 4);
        }
    }
    return fd_result(send_msg(fd, &msg));
}

/* One recvmsg of at most max bytes (1..64 KiB, else EINVAL) with room
   for maxfds descriptors (at most 64): the bytes ("" at the end), the
   descriptors received (4 bytes each, little-endian, each sealed), the
   message's flags (MSG_CTRUNC when more came than the room) and the
   errno. */
ErgoNetMsg ergo_net_recv_fds(int64_t fd, int64_t max, int64_t maxfds) {
    ErgoNetMsg out;
    out.data = ergo_host_text((const uint8_t *)"", 0);
    out.fds = ergo_host_text((const uint8_t *)"", 0);
    out.flags = 0;
    out.err = 0;
    if (max <= 0 || max > NET_READ_MAX || maxfds < 0 || maxfds > NET_FDS_MAX) {
        out.err = EINVAL;
        return out;
    }
    uint8_t *p = (uint8_t *)ergo_alloc((size_t)max);
    if (p == NULL) {
        out.err = ENOMEM;
        return out;
    }
    NetControl control;
    __builtin_memset(&control, 0, sizeof control);
    struct iovec iov = {p, (size_t)max};
    struct msghdr msg;
    __builtin_memset(&msg, 0, sizeof msg);
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    msg.msg_control = &control;
    msg.msg_controllen = (socklen_t)CMSG_SPACE((size_t)(maxfds > 0 ? maxfds : 1) * sizeof(int));
    int64_t r;
    if (!(on_fiber() && ergo_io_recvmsg != NULL && reactor(ergo_io_recvmsg((int32_t)fd, &msg, 0), &r))) {
        do {
            r = neg(recvmsg((int)fd, &msg, 0));
        } while (r == -EINTR);
    }
    if (r < 0) {
        out.err = -r;
        ergo_free(p);
        return out;
    }
    if (r > 0) {
        out.data = ergo_host_text(p, r);
    }
    ergo_free(p);
    out.flags = msg.msg_flags;
    /* A truncated message's header may claim more descriptors than the
       room held (MSG_CTRUNC): only those within msg_controllen are read. */
    const uint8_t *end = (const uint8_t *)msg.msg_control + msg.msg_controllen;
    uint8_t got[NET_FDS_MAX * 4];
    int64_t k = 0;
    for (struct cmsghdr *h = CMSG_FIRSTHDR(&msg); h != NULL; h = CMSG_NXTHDR(&msg, h)) {
        if (h->cmsg_level != SOL_SOCKET || h->cmsg_type != SCM_RIGHTS || h->cmsg_len < CMSG_LEN(0)) {
            continue;
        }
        const uint8_t *d = CMSG_DATA(h);
        size_t room = d <= end ? (size_t)(end - d) : 0;
        size_t dn = h->cmsg_len - CMSG_LEN(0);
        if (dn > room) {
            dn = room;
        }
        for (size_t i = 0; i + 4 <= dn && k + 4 <= (int64_t)sizeof got; i += 4) {
            int32_t v;
            __builtin_memcpy(&v, d + i, 4);
            seal(v);
            __builtin_memcpy(got + k, &v, 4);
            k += 4;
        }
    }
    if (k > 0) {
        out.fds = ergo_host_text(got, k);
    }
    return out;
}
#endif
