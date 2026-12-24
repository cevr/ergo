/* ergo_exec_pipe_test.c: the laws of ergo_exec_pipe.c (std/exec Pipe's
   freestanding primitives): open gives both ends FD_CLOEXEC, bytes round
   trip, dup gives a close-on-exec descriptor at 3 or above, reattach
   sets FD_CLOEXEC on a live descriptor and refuses a negative, a closed
   and an O_PATH one, and a write to a pipe whose reader has gone gives
   EPIPE without ending the process; and of ergo_exec.c's syscall.Open
   body: a path that holds a NUL is EINVAL and opens nothing. Run freestanding by
   exec_pipe_test.ergo's ExecPipeFreestandingOpenDupReattachAndBrokenPipe. */

#include "ergo_os.h"
#include "ergo_sysno.h"

int64_t ergo_exec_pipe_open(int64_t *out_r, int64_t *out_w);
int64_t ergo_exec_pipe_reattach(int64_t fd);
int64_t ergo_exec_pipe_dup(int64_t fd, int64_t *out_fd);
int64_t ergo_exec_pipe_read(int64_t fd, uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_write(int64_t fd, const uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_close(int64_t fd);
int64_t ergo_exec_pipe_sys_open(const uint8_t *p, int64_t n, int64_t flags, uint32_t perm);

static int g_failures = 0;

#define OUT_LIT(s) ((void)ergo_write(2, (const uint8_t *)(s), (int64_t)(sizeof(s) - 1u)))

static void out_u64(uint64_t v) {
    uint8_t buf[20];
    int i = 20;
    do {
        buf[--i] = (uint8_t)('0' + (v % 10u));
        v /= 10u;
    } while (v != 0u);
    (void)ergo_write(2, buf + i, (int64_t)(20 - i));
}
#define LAW(name, k, cond)                                  \
    do {                                                    \
        if (!(cond)) {                                      \
            OUT_LIT("FAIL law " name " case ");             \
            out_u64((uint64_t)(k));                         \
            OUT_LIT(" line ");                              \
            out_u64((uint64_t)__LINE__);                    \
            OUT_LIT("\n");                                 \
            g_failures++;                                   \
            return;                                         \
        }                                                   \
    } while (0)

enum {
    T_EBADF = 9, T_EINVAL = 22, T_EPIPE = 32,
    T_F_GETFD = 1, T_F_SETFD = 2,
    T_O_PATH = 010000000, T_O_CLOEXEC = 02000000, T_AT_FDCWD = -100
};

static int64_t fd_flags(int64_t fd) {
    return ergo_sys_call6(ERGO_NR_FCNTL, fd, T_F_GETFD, 0, 0, 0, 0);
}

static bool cloexec(int64_t fd) {
    int64_t f = fd_flags(fd);
    return f >= 0 && (f & 1) != 0;
}

static void law_open_dup_reattach(void) {
    int64_t r = -1, w = -1;
    LAW("Open", 0, ergo_exec_pipe_open(&r, &w) == 0);
    LAW("OpenCloexec", 0, cloexec(r) && cloexec(w));
    LAW("OpenDistinct", 0, r >= 0 && w >= 0 && r != w);

    uint8_t buf[8] = {0};
    LAW("Write", 0, ergo_exec_pipe_write(w, (const uint8_t *)"abc", 3) == 3);
    LAW("Read", 0, ergo_exec_pipe_read(r, buf, 3) == 3);
    LAW("RoundTrip", 0, buf[0] == 'a' && buf[1] == 'b' && buf[2] == 'c');

    int64_t d = -1;
    LAW("Dup", 0, ergo_exec_pipe_dup(r, &d) == 0);
    LAW("DupAtLeast3", 0, d >= 3 && d != r);
    LAW("DupCloexec", 0, cloexec(d));

    /* Clear the flag on the dup, close the original, then reattach:
       the descriptor lives on and regains FD_CLOEXEC. */
    LAW("ClearCloexec", 0, ergo_sys_call6(ERGO_NR_FCNTL, d, T_F_SETFD, 0, 0, 0, 0) == 0);
    LAW("CloseOriginal", 0, ergo_exec_pipe_close(r) == 0);
    LAW("ReattachClosed", 0, ergo_exec_pipe_reattach(r) == 9);
    LAW("Reattach", 0, ergo_exec_pipe_reattach(d) == 0);
    LAW("ReattachCloexec", 0, cloexec(d));
    LAW("ReattachNegative", 0, ergo_exec_pipe_reattach(-1) == T_EBADF);

    uint8_t b2[4] = {0};
    LAW("WriteAfterReattach", 0, ergo_exec_pipe_write(w, (const uint8_t *)"xy", 2) == 2);
    LAW("ReadAfterReattach", 0, ergo_exec_pipe_read(d, b2, 2) == 2);
    LAW("RoundTripAfterReattach", 0, b2[0] == 'x' && b2[1] == 'y');

    int64_t pfd = ergo_sys_call6(ERGO_NR_OPENAT, T_AT_FDCWD, (int64_t)(uintptr_t)"/dev/null", T_O_PATH | T_O_CLOEXEC, 0, 0, 0);
    LAW("OpenOPath", 0, pfd >= 0);
    LAW("ReattachOPath", 0, ergo_exec_pipe_reattach(pfd) == T_EINVAL);
    LAW("CloseOPath", 0, ergo_exec_pipe_close(pfd) == 0);

    LAW("CloseDup", 0, ergo_exec_pipe_close(d) == 0);
    LAW("CloseWrite", 0, ergo_exec_pipe_close(w) == 0);
    LAW("CloseNegative", 0, ergo_exec_pipe_close(-1) == T_EBADF);
}

static void law_broken_pipe(void) {
    int64_t r = -1, w = -1;
    LAW("Open", 1, ergo_exec_pipe_open(&r, &w) == 0);
    LAW("CloseReader", 1, ergo_exec_pipe_close(r) == 0);
    LAW("BrokenPipe", 1, ergo_exec_pipe_write(w, (const uint8_t *)"z", 1) == -T_EPIPE);
    LAW("CloseWrite", 1, ergo_exec_pipe_close(w) == 0);
}

/* The path before the NUL opens, so a body that cuts there answers a
   descriptor; a path too long to open is EINVAL too, since Go looks for
   the NUL before the kernel sees a length. */
static void law_open_path_nul(void) {
    static const uint8_t cut[] = "/dev/null\0b";
    int64_t fd = ergo_exec_pipe_sys_open(cut, 9, T_O_CLOEXEC, 0);
    LAW("OpenPath", 0, fd >= 0 && ergo_exec_pipe_close(fd) == 0);
    LAW("OpenPathNul", 0, ergo_exec_pipe_sys_open(cut, (int64_t)sizeof(cut) - 1, T_O_CLOEXEC, 0) == -T_EINVAL);
    static uint8_t longer[5000];
    for (int64_t i = 0; i < (int64_t)sizeof(longer); i++) {
        longer[i] = 'a';
    }
    longer[4999] = 0;
    LAW("OpenPathNul", 1, ergo_exec_pipe_sys_open(longer, (int64_t)sizeof(longer), T_O_CLOEXEC, 0) == -T_EINVAL);
    OUT_LIT("an_open_of_a_path_with_a_nul_is_einval=1\n");
}

int main(void) {
    law_open_dup_reattach();
    law_broken_pipe();
    law_open_path_nul();
    if (g_failures != 0) {
        OUT_LIT("ergo_exec_pipe_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_exec_pipe_test: all laws hold\n");
    return 0;
}
