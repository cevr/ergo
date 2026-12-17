/* ergo_term_test.c: the laws of ergo_os.c's term primitives over Linux's
   pty and pipe calls: entering raw mode clears ISIG in the terminal's
   c_lflag (ergo_term_enter 0), a 100x30 window reads cols 100 then rows 30
   (ergo_term_size), and a pipe whose write end is closed reports end on its
   first and its second peek (ergo_term_peek). The laws open /dev/ptmx
   (TIOCSPTLCK, TIOCGPTN), set and read the window (TIOCSWINSZ, TIOCGWINSZ),
   read the modes (TCGETS) and make a pipe (pipe2). Run freestanding by
   TermPrimitivesMatchKernelContracts, linked with every Freestanding()
   object. */

#include "ergo_rt.h"
#include "ergo_sysno.h"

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

#define LAW(name, cond)                                     \
    do {                                                    \
        if (!(cond)) {                                      \
            OUT_LIT("FAIL law " name " line ");             \
            out_u64((uint64_t)__LINE__);                    \
            OUT_LIT(": " #cond "\n");                      \
            g_failures++;                                   \
            return;                                         \
        }                                                   \
    } while (0)

/* The kernel's struct termios (TCGETS), with room past its 36 bytes, as
   ergo_os.c's HTermios. */
typedef struct {
    uint32_t iflag, oflag, cflag, lflag;
    uint8_t line;
    uint8_t cc[19];
    uint8_t pad[28];
} TermTermios;

typedef struct {
    uint16_t row, col, x, y;
} TermWinsize;

enum {
    T_TCGETS = 0x5401, T_TIOCGWINSZ = 0x5413, T_TIOCSWINSZ = 0x5414,
    T_TIOCGPTN = 0x80045430, T_TIOCSPTLCK = 0x40045431,
    T_ISIG = 01,
    T_AT_FDCWD = -100, T_O_RDWR = 02, T_O_NOCTTY = 0400, T_F_DUPFD = 0
};

/* Makes fd standard input: closes 0 and duplicates fd into it (F_DUPFD
   gives the lowest free descriptor, which is 0). */
static int64_t stdin_from(int64_t fd) {
    if (fd == 0) {
        return 0;
    }
    (void)ergo_sys_close(0);
    int64_t n = ergo_sys_call6(ERGO_NR_FCNTL, fd, T_F_DUPFD, 0, 0, 0, 0);
    (void)ergo_sys_close((int32_t)fd);
    return n == 0 ? 0 : -1;
}

/* Opens a Linux pty pair: /dev/ptmx, unlocked, and its slave /dev/pts/N. */
static int64_t open_pty(int64_t *master_out, int64_t *slave_out) {
    int64_t master = ergo_sys_call6(ERGO_NR_OPENAT, T_AT_FDCWD,
        (int64_t)(uintptr_t)"/dev/ptmx", T_O_RDWR | T_O_NOCTTY, 0, 0, 0);
    if (master < 0) {
        return -1;
    }
    int32_t unlock = 0;
    if (ergo_sys_call6(ERGO_NR_IOCTL, master, T_TIOCSPTLCK,
            (int64_t)(uintptr_t)&unlock, 0, 0, 0) != 0) {
        (void)ergo_sys_close((int32_t)master);
        return -1;
    }
    uint32_t n = 0;
    if (ergo_sys_call6(ERGO_NR_IOCTL, master, T_TIOCGPTN,
            (int64_t)(uintptr_t)&n, 0, 0, 0) != 0) {
        (void)ergo_sys_close((int32_t)master);
        return -1;
    }
    char path[32];
    __builtin_memcpy(path, "/dev/pts/", 9);
    char digits[10];
    int nd = 0;
    uint32_t x = n;
    do {
        digits[nd++] = (char)('0' + x % 10u);
        x /= 10u;
    } while (x != 0u);
    int at = 9;
    while (nd > 0) {
        path[at++] = digits[--nd];
    }
    path[at] = '\0';
    int64_t slave = ergo_sys_call6(ERGO_NR_OPENAT, T_AT_FDCWD,
        (int64_t)(uintptr_t)path, T_O_RDWR | T_O_NOCTTY, 0, 0, 0);
    if (slave < 0) {
        (void)ergo_sys_close((int32_t)master);
        return -1;
    }
    *master_out = master;
    *slave_out = slave;
    return 0;
}

static void law_raw_clears_isig(void) {
    int64_t master = -1, slave = -1;
    LAW("RawPtyOpens", open_pty(&master, &slave) == 0);
    LAW("RawStdinIsSlave", stdin_from(slave) == 0);
    TermTermios before;
    __builtin_memset(&before, 0, sizeof before);
    LAW("RawBeforeReadable", ergo_sys_call6(ERGO_NR_IOCTL, 0, T_TCGETS,
        (int64_t)(uintptr_t)&before, 0, 0, 0) == 0);
    LAW("RawStartsWithISIG", (before.lflag & T_ISIG) != 0);
    LAW("RawEnters", ergo_term_enter(0) == 1);
    TermTermios after;
    __builtin_memset(&after, 0, sizeof after);
    LAW("RawAfterReadable", ergo_sys_call6(ERGO_NR_IOCTL, 0, T_TCGETS,
        (int64_t)(uintptr_t)&after, 0, 0, 0) == 0);
    LAW("RawClearsISIG", (after.lflag & T_ISIG) == 0);
    ergo_term_leave();
    TermTermios left;
    __builtin_memset(&left, 0, sizeof left);
    LAW("LeaveReadable", ergo_sys_call6(ERGO_NR_IOCTL, 0, T_TCGETS,
        (int64_t)(uintptr_t)&left, 0, 0, 0) == 0);
    LAW("LeaveRestoresISIG", (left.lflag & T_ISIG) == (before.lflag & T_ISIG));
    (void)ergo_sys_close((int32_t)master);
}

static void law_size_cols_then_rows(void) {
    int64_t master = -1, slave = -1;
    LAW("SizePtyOpens", open_pty(&master, &slave) == 0);
    TermWinsize w = {30, 100, 0, 0};
    LAW("SizeSetsWindow", ergo_sys_call6(ERGO_NR_IOCTL, master, T_TIOCSWINSZ,
        (int64_t)(uintptr_t)&w, 0, 0, 0) == 0);
    ErgoTermSize s = ergo_term_size(slave);
    LAW("SizeOk", s.ok);
    LAW("SizeCols100", s.cols == 100);
    LAW("SizeRows30", s.rows == 30);
    (void)ergo_sys_close((int32_t)master);
    (void)ergo_sys_close((int32_t)slave);
}

static void law_peek_keeps_end(void) {
    int32_t fds[2] = {-1, -1};
    LAW("PeekPipe", ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)fds,
        0, 0, 0, 0, 0) == 0);
    LAW("PeekClosesWrite", ergo_sys_close((int32_t)fds[1]) == 0);
    LAW("PeekStdinIsReadEnd", stdin_from(fds[0]) == 0);
    ErgoTermPeek p1 = ergo_term_peek(0);
    LAW("PeekFirstEnds", p1.end && !p1.resized && p1.err == 0);
    ErgoTermPeek p2 = ergo_term_peek(0);
    LAW("PeekSecondEnds", p2.end && !p2.resized && p2.err == 0);
}

int main(void) {
    law_raw_clears_isig();
    law_size_cols_then_rows();
    law_peek_keeps_end();
    if (g_failures != 0) {
        OUT_LIT("ergo_term_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_term_test: all laws hold\n");
    return 0;
}
