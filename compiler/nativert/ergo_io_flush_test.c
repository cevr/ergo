/* ergo_io_flush_test.c: a program that prints and then waits, one wait per
   mode (docs/spec/stdlib.md, io 11). host_env_io_test.ergo's
   TestALinePrintedIsWrittenBeforeTheNextRead runs it with pipes for its
   standard input and output and reads "ready" while it waits:

     read   std io's Lines: a line of standard input, answered, until its end
     sleep  std time's Sleep off a fiber (no scheduler runs)
     park   the same Sleep on a fiber, which parks
     child  std exec's Lines of a running program that writes nothing
     exec   std exec's Run of a program that does not end
     term   std exec's PTY Read, of the empty pipe at descriptor 0

   Each wait is reached through the entry the Ergo extern calls, and
   nothing here flushes: a wait that keeps the line keeps the test
   waiting. The other waits end when the test ends this process. */

#include "ergo_os.h"
#include "sched.h"

typedef struct { ErgoStr v; int64_t ok; int64_t err; } ErgoHostLine;
ErgoHostLine ergo_io_line(void);
void ergo_std_sleep(int64_t d);
int64_t ergo_exec_fd_read(int64_t fd, uint8_t *buf, int64_t cap, int64_t *nread);

#define PRINT(s) ergo_io_print((const uint8_t *)(s), (int64_t)(sizeof(s) - 1u))

static const int64_t HOUR = 3600000000000;

static void drop_text(ErgoStr s) { ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL); }

static void answer_lines(void) {
    PRINT("ready\n");
    for (;;) {
        ErgoHostLine l = ergo_io_line();
        if (l.ok == 0) {
            drop_text(l.v);
            return;
        }
        PRINT("got ");
        ergo_io_print(l.v.ptr, l.v.len);
        PRINT("\n");
        drop_text(l.v);
    }
}

static void print_and_sleep(void *arg) {
    (void)arg;
    PRINT("ready\n");
    ergo_std_sleep(HOUR);
}

/* cat with an open standard input: it writes nothing, and ends when this
   process does. */
static int wait_on_child(void) {
    static const char text[] = "1:30:1:01:10:1:08:/bin/cat0:0:0:1:0";
    ErgoStr req = {(const uint8_t *)text, (int64_t)(sizeof(text) - 1u)};
    ErgoExecStart s = ergo_exec_start((const uint8_t *)"", 0, true, 0, req);
    if (s.kind != 0) {
        return 3;
    }
    PRINT("ready\n"); /* after the start, which is a flush point itself */
    (void)ergo_exec_running_next(s.h);
    return 4;
}

/* sh becomes a cat of this process's own standard input, the test's pipe:
   it ends when the test closes it. */
static int wait_in_run(void) {
    static const char text[] = "7:/bin/sh0:0:0:1:22:-c30:exec /bin/cat /proc/$PPID/fd/0";
    PRINT("ready\n");
    (void)ergo_exec_run((const uint8_t *)text, (int64_t)(sizeof(text) - 1u));
    return 4;
}

static int wait_on_terminal(void) {
    uint8_t buf[16];
    int64_t n = 0;
    PRINT("ready\n");
    (void)ergo_exec_fd_read(0, buf, (int64_t)sizeof buf, &n);
    return 4;
}

int main(int argc, char **argv) {
    switch (argc == 2 ? argv[1][0] : 0) {
    case 'r':
        answer_lines();
        return 0;
    case 's':
        print_and_sleep(NULL);
        return 4;
    case 'p': {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.workers = 1u;
        (void)ergo_sched_run(&c, print_and_sleep, NULL, NULL);
        return 4;
    }
    case 'c':
        return wait_on_child();
    case 'e':
        return wait_in_run();
    case 't':
        return wait_on_terminal();
    default:
        return 2;
    }
}
