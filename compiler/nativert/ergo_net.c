/* ergo_net.c: std net's socket primitives (runtime/v1/net's NetHost*
   twins, std net's native.ergo): socket, setsockopt, bind, listen,
   accept, connect, read, write, close, getsockname and getpeername, and
   for Unix sockets sendmsg and recvmsg carrying descriptors (SCM_RIGHTS),
   each one system call, its result and the errno (0 on success). Every
   decision is std net's Ergo body: the address parse, the family, the
   socket options, the loops over short writes and the failures' texts.
   An address crosses as the kernel's sockaddr bytes, which the body
   writes and reads.

   On a fiber the calls that wait (accept, connect, read, write, close)
   are the reactor's (sched.h's ergo_io_*): the fiber parks on the
   operation, and a stop cancels it and unwinds the fiber there
   (net_stopped), after the call freed what it held; a result the
   operation had before the cancel is still the caller's. A close is a
   release and runs to its end. Off a fiber, or with
   no reactor linked (the scheduler's symbols are weak, as ergo_os.c's
   standard input read has them), the same call is the system call made
   here, EINTR retried for the waits. Sockets are blocking descriptors,
   so both ways wait the same. A write is sendmsg with MSG_NOSIGNAL: a
   peer that reset gives EPIPE, never the signal (Go ignores SIGPIPE on
   a socket). Linux only, as ergo_exec.c. */

#include "ergo_rt.h"

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);
int64_t ergo_host_cpath(const uint8_t *p, int64_t n, char out[4096]);

#if defined(__linux__) && defined(__x86_64__)
enum {
    N_READ = 0, N_CLOSE = 3, N_SOCKET = 41, N_CONNECT = 42, N_SENDMSG = 46, N_RECVMSG = 47,
    N_BIND = 49, N_LISTEN = 50, N_GETSOCKNAME = 51, N_GETPEERNAME = 52,
    N_SETSOCKOPT = 54, N_ACCEPT4 = 288, N_FCNTL = 72, N_GETSOCKOPT = 55, N_OPENAT = 257,
    N_FSTAT = 5, NET_ST_MODE = 24
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    N_READ = 63, N_CLOSE = 57, N_SOCKET = 198, N_CONNECT = 203, N_SENDMSG = 211, N_RECVMSG = 212,
    N_BIND = 200, N_LISTEN = 201, N_GETSOCKNAME = 204, N_GETPEERNAME = 205,
    N_SETSOCKOPT = 208, N_ACCEPT4 = 242, N_FCNTL = 25, N_GETSOCKOPT = 209, N_OPENAT = 56,
    N_FSTAT = 80, NET_ST_MODE = 16
};
#else
#error "ergo_net: direct system calls are Linux only; this target is not supported yet"
#endif

enum {
    NET_EINTR = 4,
    NET_EINVAL = 22,
    NET_ENOMEM = 12,
    NET_SOCK_CLOEXEC = 02000000,
    NET_MSG_NOSIGNAL = 0x4000,
    NET_MSG_CMSG_CLOEXEC = 0x40000000,
    NET_SOL_SOCKET = 1,
    NET_SO_TYPE = 3,
    NET_F_DUPFD_CLOEXEC = 1030,
    NET_AT_FDCWD = -100,
    NET_O_RDONLY_CLOEXEC = 02000000,
    NET_S_IFMT = 0170000,
    NET_S_IFREG = 0100000,
    NET_SCM_RIGHTS = 1,
    /* The most descriptors one message carries (Go's MaxControlFDs). */
    NET_FDS_MAX = 64,
    /* The largest sockaddr the kernel gives (sockaddr_storage). */
    NET_ADDR_MAX = 128,
    NET_READ_MAX = 65536
};

/* The reactor's calls and the running fiber, weak: a program that links
   no scheduler resolves them to 0 (sched.h's types, restated as
   ergo_os.c restates them). */
typedef struct ErgoFiber ErgoFiber;
typedef struct NetIo {
    int64_t res;
    uint32_t status;
    uint32_t _pad;
} NetIo;
enum { NET_IO_CANCELED = 1, NET_IO_UNSUPPORTED = 2 };
__attribute__((weak)) ErgoFiber *ergo_fiber_current(void);
__attribute__((weak)) void ergo_unwind_stop(void);
__attribute__((weak)) NetIo ergo_io_read(int32_t fd, void *buf, uint32_t len, int64_t off);
__attribute__((weak)) NetIo ergo_io_accept(int32_t fd, void *addr, void *addrlen, int32_t flags);
__attribute__((weak)) NetIo ergo_io_connect(int32_t fd, const void *addr, uint32_t addrlen);
__attribute__((weak)) NetIo ergo_io_close(int32_t fd);
__attribute__((weak)) NetIo ergo_io_sendmsg(int32_t fd, const void *msg, int32_t flags);
__attribute__((weak)) NetIo ergo_io_recvmsg(int32_t fd, void *msg, int32_t flags);

typedef struct NetIov {
    const void *base;
    uint64_t len;
} NetIov;

typedef struct NetMsg {
    void *name;
    uint32_t namelen;
    NetIov *iov;
    uint64_t iovlen;
    void *control;
    uint64_t controllen;
    int32_t flags;
} NetMsg;

static bool on_fiber(void) { return ergo_fiber_current != NULL && ergo_fiber_current() != NULL; }

/* Whether the reactor served the call; its result in *r when it did. */
static bool reactor(NetIo x, int64_t *r) {
    if (x.status == NET_IO_UNSUPPORTED) {
        return false;
    }
    *r = x.res;
    return true;
}

/* reactor for a wait a stop ends: *cut says that the stop ended it with no
   result. The cancel's own error is not always ECANCELED, so the sign is
   read: a descriptor or a count the operation had when the stop came is
   the caller's, whose next wait takes the stop. */
static bool stoppable(NetIo x, int64_t *r, bool *cut) {
    *cut = x.status == NET_IO_CANCELED && x.res < 0;
    return reactor(x, r);
}

/* A wait its fiber's stop ended, holding nothing: the fiber unwinds here
   as Go's raises rt.Interrupted. It returns only with no boundary open,
   and the caller answers the errno. */
__attribute__((noinline, cold)) static void net_stopped(void) {
    if (ergo_unwind_stop != NULL) {
        ergo_unwind_stop();
    }
}

static ErgoNetFD fd_result(int64_t r) {
    ErgoNetFD out;
    out.fd = r < 0 ? -1 : r;
    out.err = r < 0 ? -r : 0;
    return out;
}

static int64_t err_of(int64_t r) { return r < 0 ? -r : 0; }

/* socket(family, typ, 0): typ is the body's (SOCK_STREAM and its flags). */
ErgoNetFD ergo_net_socket(int64_t family, int64_t typ) {
    return fd_result(ergo_sys_call6(N_SOCKET, family, typ, 0, 0, 0, 0));
}

/* setsockopt(fd, level, opt, &value, 4) of an int option. */
int64_t ergo_net_setsockopt(int64_t fd, int64_t level, int64_t opt, int64_t value) {
    int32_t v = (int32_t)value;
    return err_of(ergo_sys_call6(N_SETSOCKOPT, fd, level, opt, (int64_t)(uintptr_t)&v, (int64_t)sizeof v, 0));
}

int64_t ergo_net_bind(int64_t fd, const uint8_t *sa, int64_t n) {
    if (n <= 0 || n > NET_ADDR_MAX) {
        return NET_EINVAL;
    }
    return err_of(ergo_sys_call6(N_BIND, fd, (int64_t)(uintptr_t)sa, n, 0, 0, 0));
}

int64_t ergo_net_listen(int64_t fd, int64_t backlog) {
    return err_of(ergo_sys_call6(N_LISTEN, fd, backlog, 0, 0, 0, 0));
}

/* accept4(fd, NULL, NULL, SOCK_CLOEXEC): the body reads the peer with
   getpeername. */
ErgoNetFD ergo_net_accept(int64_t fd) {
    int64_t r;
    bool cut = false;
    if (!(on_fiber() && ergo_io_accept != NULL && stoppable(ergo_io_accept((int32_t)fd, NULL, NULL, NET_SOCK_CLOEXEC), &r, &cut))) {
        ergo_stdout_flush();
        do {
            r = ergo_sys_call6(N_ACCEPT4, fd, 0, 0, NET_SOCK_CLOEXEC, 0, 0);
        } while (r == -NET_EINTR);
    }
    if (cut) {
        net_stopped();
    }
    return fd_result(r);
}

/* connect(fd, sa): a blocking socket's connect waits for the handshake. */
int64_t ergo_net_connect(int64_t fd, const uint8_t *sa, int64_t n) {
    if (n <= 0 || n > NET_ADDR_MAX) {
        return NET_EINVAL;
    }
    int64_t r;
    bool cut = false;
    if (!(on_fiber() && ergo_io_connect != NULL && stoppable(ergo_io_connect((int32_t)fd, sa, (uint32_t)n), &r, &cut))) {
        ergo_stdout_flush();
        r = ergo_sys_call6(N_CONNECT, fd, (int64_t)(uintptr_t)sa, n, 0, 0, 0);
    }
    if (cut) {
        net_stopped();
    }
    return err_of(r);
}

/* An answer that gives no bytes: the empty text is a block of its own, so
   it is made only where it is returned. */
static ErgoNetText read_failed(int64_t err) {
    ErgoNetText out;
    out.v = ergo_host_text((const uint8_t *)"", 0);
    out.err = err;
    return out;
}

/* One read of at most max bytes (max in 1..64 KiB, else EINVAL), into a
   block of the allocator: the bytes, "" at the end. */
ErgoNetText ergo_net_read(int64_t fd, int64_t max) {
    if (max <= 0 || max > NET_READ_MAX) {
        return read_failed(NET_EINVAL);
    }
    uint8_t *p = (uint8_t *)ergo_alloc((size_t)max);
    if (p == NULL) {
        return read_failed(NET_ENOMEM);
    }
    int64_t r;
    bool cut = false;
    if (!(on_fiber() && ergo_io_read != NULL && stoppable(ergo_io_read((int32_t)fd, p, (uint32_t)max, -1), &r, &cut))) {
        ergo_stdout_flush();
        do {
            r = ergo_sys_call6(N_READ, fd, (int64_t)(uintptr_t)p, max, 0, 0, 0);
        } while (r == -NET_EINTR);
    }
    if (cut) {
        ergo_free(p);
        net_stopped();
        return read_failed(-r);
    }
    ErgoNetText out;
    out.v = ergo_host_text(p, r > 0 ? r : 0);
    out.err = err_of(r);
    ergo_free(p);
    return out;
}

/* One write of data (sendmsg, MSG_NOSIGNAL): the bytes written. */
ErgoNetFD ergo_net_write(int64_t fd, const uint8_t *p, int64_t n) {
    NetIov iov = {p, (uint64_t)n};
    NetMsg msg;
    __builtin_memset(&msg, 0, sizeof msg);
    msg.iov = &iov;
    msg.iovlen = 1;
    int64_t r;
    bool cut = false;
    if (!(on_fiber() && ergo_io_sendmsg != NULL && stoppable(ergo_io_sendmsg((int32_t)fd, &msg, NET_MSG_NOSIGNAL), &r, &cut))) {
        ergo_stdout_flush();
        do {
            r = ergo_sys_call6(N_SENDMSG, fd, (int64_t)(uintptr_t)&msg, NET_MSG_NOSIGNAL, 0, 0, 0);
        } while (r == -NET_EINTR);
    }
    if (cut) {
        net_stopped();
    }
    return fd_result(r);
}

int64_t ergo_net_close(int64_t fd) {
    int64_t r;
    if (!(on_fiber() && ergo_io_close != NULL && reactor(ergo_io_close((int32_t)fd), &r))) {
        r = ergo_sys_call6(N_CLOSE, fd, 0, 0, 0, 0, 0);
    }
    return err_of(r);
}

static ErgoNetText name_of(int64_t nr, int64_t fd) {
    uint8_t sa[NET_ADDR_MAX];
    uint32_t n = NET_ADDR_MAX;
    ErgoNetText out;
    int64_t r = ergo_sys_call6(nr, fd, (int64_t)(uintptr_t)sa, (int64_t)(uintptr_t)&n, 0, 0, 0);
    if (r < 0) {
        out.v = ergo_host_text((const uint8_t *)"", 0);
        out.err = -r;
        return out;
    }
    out.v = ergo_host_text(sa, n < NET_ADDR_MAX ? (int64_t)n : NET_ADDR_MAX);
    out.err = 0;
    return out;
}

/* fcntl(fd, F_DUPFD_CLOEXEC, 0): the duplicate (std net's FD Dup and
   AdoptFD). */
ErgoNetFD ergo_net_dup(int64_t fd) {
    return fd_result(ergo_sys_call6(N_FCNTL, fd, NET_F_DUPFD_CLOEXEC, 0, 0, 0, 0));
}

/* getsockopt(fd, SOL_SOCKET, SO_TYPE): the socket's type, which with the
   family of its sockaddr is what the body checks before it turns an FD
   into a listener or a connection. */
ErgoNetFD ergo_net_kind(int64_t fd) {
    int32_t v = 0;
    uint32_t n = sizeof v;
    ErgoNetFD out;
    int64_t r = ergo_sys_call6(N_GETSOCKOPT, fd, NET_SOL_SOCKET, NET_SO_TYPE, (int64_t)(uintptr_t)&v, (int64_t)(uintptr_t)&n, 0);
    out.fd = r < 0 ? 0 : v;
    out.err = err_of(r);
    return out;
}

/* openat(AT_FDCWD, path, O_RDONLY|O_CLOEXEC), EINTR retried as os.Open,
   then fstat: the descriptor (-1 when the open failed), the errno of the
   open or else of the fstat, and 1 when the file is a regular one. */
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
        r = ergo_sys_call6(N_OPENAT, NET_AT_FDCWD, (int64_t)(uintptr_t)path, NET_O_RDONLY_CLOEXEC, 0, 0, 0);
    } while (r == -NET_EINTR);
    if (r < 0) {
        out.err = -r;
        return out;
    }
    out.fd = r;
    uint64_t st[32];
    int64_t s = ergo_sys_call6(N_FSTAT, r, (int64_t)(uintptr_t)st, 0, 0, 0, 0);
    if (s < 0) {
        out.err = -s;
        return out;
    }
    uint32_t mode;
    __builtin_memcpy(&mode, (const uint8_t *)st + NET_ST_MODE, sizeof mode);
    out.regular = (mode & NET_S_IFMT) == NET_S_IFREG ? 1 : 0;
    return out;
}

/* getsockname(fd) and getpeername(fd): the kernel's sockaddr bytes. */
ErgoNetText ergo_net_sockname(int64_t fd) { return name_of(N_GETSOCKNAME, fd); }

ErgoNetText ergo_net_peername(int64_t fd) { return name_of(N_GETPEERNAME, fd); }


/* A control message's header (struct cmsghdr) and the room it takes
   with n bytes of data (CMSG_SPACE): Linux 64-bit's layout. */
typedef struct NetCmsg {
    uint64_t len;
    int32_t level;
    int32_t type;
} NetCmsg;

static uint64_t cmsg_space(uint64_t n) { return sizeof(NetCmsg) + ((n + 7) & ~(uint64_t)7); }

/* The descriptors a body names cross as 4 bytes each, little-endian. */
static int32_t fd_at(const uint8_t *p) {
    return (int32_t)((uint32_t)p[0] | (uint32_t)p[1] << 8 | (uint32_t)p[2] << 16 | (uint32_t)p[3] << 24);
}

/* One sendmsg of data (MSG_NOSIGNAL) carrying the descriptors fds names
   in one SCM_RIGHTS message (none for ""): the bytes written. More than
   64 descriptors, or a length not a multiple of 4, is EINVAL. */
ErgoNetFD ergo_net_send_fds(int64_t fd, const uint8_t *p, int64_t n, const uint8_t *fds, int64_t fn) {
    if (fn < 0 || fn % 4 != 0 || fn / 4 > NET_FDS_MAX) {
        return fd_result(-NET_EINVAL);
    }
    uint64_t control[(sizeof(NetCmsg) + NET_FDS_MAX * 4) / 8];
    NetIov iov = {p, (uint64_t)n};
    NetMsg msg;
    __builtin_memset(&msg, 0, sizeof msg);
    msg.iov = &iov;
    msg.iovlen = 1;
    if (fn > 0) {
        __builtin_memset(control, 0, sizeof control);
        NetCmsg *h = (NetCmsg *)control;
        h->len = sizeof(NetCmsg) + (uint64_t)fn;
        h->level = NET_SOL_SOCKET;
        h->type = NET_SCM_RIGHTS;
        uint8_t *at = (uint8_t *)(h + 1);
        for (int64_t i = 0; i < fn / 4; i++) {
            int32_t v = fd_at(fds + 4 * i);
            __builtin_memcpy(at + 4 * i, &v, 4);
        }
        msg.control = control;
        msg.controllen = cmsg_space((uint64_t)fn);
    }
    int64_t r;
    if (!(on_fiber() && ergo_io_sendmsg != NULL && reactor(ergo_io_sendmsg((int32_t)fd, &msg, NET_MSG_NOSIGNAL), &r))) {
        ergo_stdout_flush();
        do {
            r = ergo_sys_call6(N_SENDMSG, fd, (int64_t)(uintptr_t)&msg, NET_MSG_NOSIGNAL, 0, 0, 0);
        } while (r == -NET_EINTR);
    }
    return fd_result(r);
}

static ErgoNetMsg recv_failed(int64_t err) {
    ErgoNetMsg out;
    out.data = ergo_host_text((const uint8_t *)"", 0);
    out.fds = ergo_host_text((const uint8_t *)"", 0);
    out.flags = 0;
    out.err = err;
    return out;
}

/* One recvmsg of at most max bytes (1..64 KiB, else EINVAL) with room
   for maxfds descriptors (at least one, at most 64; MSG_CMSG_CLOEXEC):
   the bytes ("" at the end), the descriptors received (4 bytes each,
   little-endian), the message's flags (MSG_CTRUNC when more came than
   the room) and the errno. */
ErgoNetMsg ergo_net_recv_fds(int64_t fd, int64_t max, int64_t maxfds) {
    if (max <= 0 || max > NET_READ_MAX || maxfds < 0 || maxfds > NET_FDS_MAX) {
        return recv_failed(NET_EINVAL);
    }
    uint8_t *p = (uint8_t *)ergo_alloc((size_t)max);
    if (p == NULL) {
        return recv_failed(NET_ENOMEM);
    }
    uint64_t control[(sizeof(NetCmsg) + NET_FDS_MAX * 4) / 8];
    __builtin_memset(control, 0, sizeof control);
    NetIov iov = {p, (uint64_t)max};
    NetMsg msg;
    __builtin_memset(&msg, 0, sizeof msg);
    msg.iov = &iov;
    msg.iovlen = 1;
    msg.control = control;
    msg.controllen = cmsg_space((uint64_t)(maxfds > 0 ? maxfds : 1) * 4);
    int64_t r;
    if (!(on_fiber() && ergo_io_recvmsg != NULL && reactor(ergo_io_recvmsg((int32_t)fd, &msg, NET_MSG_CMSG_CLOEXEC), &r))) {
        ergo_stdout_flush();
        do {
            r = ergo_sys_call6(N_RECVMSG, fd, (int64_t)(uintptr_t)&msg, NET_MSG_CMSG_CLOEXEC, 0, 0, 0);
        } while (r == -NET_EINTR);
    }
    if (r < 0) {
        ergo_free(p);
        return recv_failed(-r);
    }
    ErgoNetMsg out;
    out.data = ergo_host_text(p, r);
    out.flags = msg.flags;
    out.err = 0;
    ergo_free(p);
    uint8_t got[NET_FDS_MAX * 4];
    int64_t n = 0;
    uint64_t off = 0;
    while (off + sizeof(NetCmsg) <= msg.controllen) {
        NetCmsg *h = (NetCmsg *)((uint8_t *)control + off);
        if (h->len < sizeof(NetCmsg) || off + h->len > msg.controllen) {
            break;
        }
        if (h->level == NET_SOL_SOCKET && h->type == NET_SCM_RIGHTS) {
            const uint8_t *d = (const uint8_t *)(h + 1);
            for (uint64_t i = 0; i + 4 <= h->len - sizeof(NetCmsg) && n + 4 <= (int64_t)sizeof got; i += 4) {
                __builtin_memcpy(got + n, d + i, 4);
                n += 4;
            }
        }
        off += cmsg_space(h->len - sizeof(NetCmsg));
    }
    out.fds = ergo_host_text(got, n);
    return out;
}
