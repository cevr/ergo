/* ergo_net_test.c: the law of ergo_net.c's two calls that read a socket
   into fresh texts (ergo_net_read, ergo_net_recv_fds): after the caller
   drops the texts an answer holds, the heap holds as many blocks as before
   the call, for an answer with bytes, with descriptors, with neither (the
   peer's end) and for a refusal. Run freestanding by net_read_test.ergo's
   AReadGivesItsBytesAndLeavesNoOtherBlock. */

#include "ergo_os.h"
#include "ergo_rt.h"

#if defined(__x86_64__)
enum { T_SOCKETPAIR = 53 };
#elif defined(__aarch64__)
enum { T_SOCKETPAIR = 199 };
#endif

enum { T_AF_UNIX = 1, T_SOCK_STREAM_CLOEXEC = 1 | 02000000, T_EBADF = 9, T_EINVAL = 22, T_MAX = 65536 };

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

int main(void) {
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
