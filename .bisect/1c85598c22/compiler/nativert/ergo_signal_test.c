/* ergo_signal_test.c: the laws of std signal's host provider (ergo_os.c;
   runtime/v1/signal SignalNumber, SignalWatch and SignalUnwatch), each
   held to Go's binding. SignalNumber is Go's: 1 SIGINT 2, 2 SIGTERM 15,
   3 SIGHUP 1, 4 SIGUSR1 10, any other SIGUSR2 12 (amd64 and arm64
   Linux). A signal this process sends itself from its main thread is
   taken there before kill returns, so the forwarding thread reads the
   pipe's codes in the order sent: once SIGUSR2's stop is in its queue,
   SIGUSR1's offer has happened or never will. Each wait is for an event
   (a queue's length), never a time. Run freestanding by nativert's
   FreestandingCTests. */

#include "ergo_os.h"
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

/* The kernel's struct sigaction. */
typedef struct {
    void (*handler)(int);
    uint64_t flags;
    void (*restorer)(void);
    uint64_t mask;
} SigActionT;

/* SIGTERM's handler now: NULL is SIG_DFL. */
static void *sigterm_handler(void) {
    SigActionT old;
    __builtin_memset(&old, 0, sizeof old);
    (void)ergo_sys_call6(ERGO_NR_RT_SIGACTION, 15, 0, (int64_t)(uintptr_t)&old, 8, 0, 0);
    return (void *)(uintptr_t)old.handler;
}

static void raise_self(int64_t s) {
    (void)ergo_sys_call6(ERGO_NR_KILL, ergo_sys_call6(ERGO_NR_GETPID, 0, 0, 0, 0, 0, 0), s, 0, 0, 0, 0);
}

static void wait_len(void *q, int64_t n) {
    while (ergo_queue_len(q) < n) {
        ergo_os_yield();
    }
}

/* The int Poll takes, or -1 when there is none. */
static int64_t poll_int(void *q) {
    struct {
        int64_t st;
        int64_t v;
    } p;
    ergo_queue_poll(&p, q, 8u);
    return p.st == 0 ? p.v : -1;
}

static void law_signal_number(void) {
    static const int64_t want[8][2] = {{1, 2}, {2, 15}, {3, 1}, {4, 10}, {5, 12}, {0, 12}, {7, 12}, {-1, 12}};
    for (int k = 0; k < 8; k++) {
        LAW("SignalNumberIsGos", k, ergo_signal_number(want[k][0]) == want[k][1]);
    }
}

static void law_signal_watch(void) {
    void *q1 = ergo_queue_new(&ergo_desc_int64, 8);
    void *q2 = ergo_queue_new(&ergo_desc_int64, 8);
    void *q3 = ergo_queue_new(&ergo_desc_int64, 8);
    int64_t k1[1] = {4};
    int64_t k2[1] = {5};
    int64_t k3[1] = {2};
    int64_t w1 = ergo_signal_watch(q1, k1, 1, 1);
    int64_t w2 = ergo_signal_watch(q2, k2, 1, 1);
    LAW("WatchNumbersDiffer", 0, w1 != w2);
    raise_self(10);
    raise_self(12);
    wait_len(q2, 1);
    LAW("User1Delivered", 0, poll_int(q1) == 4);
    LAW("User2Delivered", 0, poll_int(q2) == 5);
    ergo_signal_unwatch(w1);
    ergo_signal_unwatch(w1);
    raise_self(10);
    raise_self(12);
    wait_len(q2, 1);
    LAW("UnwatchedGetsNone", 0, ergo_queue_len(q1) == 0);
    LAW("User2StillDelivered", 0, poll_int(q2) == 5);
    ergo_signal_unwatch(w2);
    int64_t w3 = ergo_signal_watch(q3, k3, 1, 1);
    LAW("TerminateCaught", 0, sigterm_handler() != NULL);
    ergo_signal_unwatch(w3);
    LAW("TerminateDefaultAgain", 0, sigterm_handler() == NULL);
    ergo_handle_drop(q1);
    ergo_handle_drop(q2);
    ergo_handle_drop(q3);
}

int main(void) {
    law_signal_number();
    law_signal_watch();
    if (g_failures != 0) {
        OUT_LIT("ergo_signal_test: ");
        out_u64((uint64_t)g_failures);
        OUT_LIT(" law case(s) failed\n");
        return 1;
    }
    OUT_LIT("ergo_signal_test: all laws hold\n");
    return 0;
}
