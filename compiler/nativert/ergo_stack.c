#include "ergo_rt.h"
#include "ergo_os.h"

/* Main's stack (NB2-MAIN-STACK; docs/specs/native-backend/architecture.md,
   "Fiber stacks and actor density"). Main runs on one region the entry
   maps with no commit charge, so pages commit only as they are touched.
   Its size: 1 GiB (Go's goroutine limit, 1e9 bytes, rounded to a power
   of two), or a quarter of RLIMIT_AS when that is smaller, so the heap
   keeps the rest; below 8 MiB no region is mapped and Main stays on the
   kernel's stack, its limit taken from RLIMIT_STACK. The limit is the
   thread block's ErgoSchedTLS.stack_limit, the word every prologue reads
   (%fs:16; a fiber's is set at each switch). Overflow is caught by
   the limit compare in the prologue of every comparing function (no guard
   page, no signal handler): the limit sits STACK_MARGIN above the low end,
   which holds the exempt leaves, the overflow report and the deepest
   runtime C path a call from Ergo code takes. */

enum {
    RLIMIT_STACK_ID = 3,
    RLIMIT_AS_ID = 9
};

#define STACK_RESERVE ((uint64_t)1 << 30)
#define STACK_FLOOR ((uint64_t)8 << 20)
/* MARGIN, measured (gcc -fcallgraph-info=su over Freestanding(), at
   FreestandingFlags): the deepest runtime C path from a function Ergo
   code calls is ergo_os_getcwd > ergo_fs_stat > stat_of >
   ergo_sys_newfstatat > ergo_sys_call6, 20,288 bytes; doubled, 40,576,
   rounded up to a 64 KiB step. */
#define STACK_MARGIN ((uint64_t)64 << 10)
/* Above the kernel stack's sp: argv, envp and their strings, which
   RLIMIT_STACK counts. */
#define STACK_ABOVE ((uint64_t)256 << 10)

static uint64_t stack_reserve(void) {
    uint64_t as = ergo_sys_rlimit(RLIMIT_AS_ID);
    uint64_t r = STACK_RESERVE;
    if (as / 4u < r) {
        r = (as / 4u) & ~(uint64_t)0xfff;
    }
    return r;
}

void *ergo_stack_start(void) {
    uint64_t r = stack_reserve();
    if (r < STACK_FLOOR) {
        uint64_t sp = (uint64_t)(uintptr_t)__builtin_frame_address(0);
        uint64_t lim = ergo_sys_rlimit(RLIMIT_STACK_ID);
        if (lim > r * 4u) {
            lim = r * 4u;
        }
        uint64_t low = sp > lim ? sp - lim : 0u;
        ERGO_TB_FIELD(sched).stack_limit = (uintptr_t)(low + STACK_ABOVE + STACK_MARGIN);
        return NULL;
    }
    uint8_t *base = (uint8_t *)ergo_sys_mmap_reserve((size_t)r);
    if (base == NULL) {
        static const char text[] = "fatal error: nb2: cannot map Main's stack\n";
        (void)ergo_write(2, (const uint8_t *)text, (int64_t)(sizeof(text) - 1u));
        ergo_sys_exit(2);
    }
    ERGO_TB_FIELD(sched).stack_limit = (uintptr_t)base + (uintptr_t)STACK_MARGIN;
    return base + r;
}

/* Main's region for the scheduler's root fiber (a program that spawns:
   ergo_main_on_fiber): ergo_stack_start's mapping and limit, its low end
   answered and its size at *size; NULL when no region is mapped. *margin
   is the bytes a fiber's limit keeps above its stack's low end, the same
   STACK_MARGIN for Main and for every task, mapped or not. */
uint8_t *ergo_stack_region(uint64_t *size, uint64_t *margin) {
    uint64_t r = stack_reserve();
    uint8_t *top = (uint8_t *)ergo_stack_start();
    *margin = STACK_MARGIN;
    if (top == NULL) {
        *size = 0u;
        return NULL;
    }
    *size = r;
    return top - r;
}

/* Go's report of a goroutine past its stack's limit is "runtime:
   goroutine stack exceeds 1000000000-byte limit", then "fatal error:
   stack overflow" and the goroutine's trace, exit status 2; a fatal error
   runs no deferred call, so no exit action runs here either (they would
   run on the exhausted stack). The held standard output is written first,
   as Go's reached the host already. The message is static (ergo_rt.h's
   rule for ergo_exit_defect). */
_Noreturn void ergo_stack_overflow(void) {
    static const char text[] = "runtime: goroutine stack exceeds the stack limit\nfatal error: stack overflow\n";
    ergo_stdout_flush();
    (void)ergo_write(2, (const uint8_t *)text, (int64_t)(sizeof(text) - 1u));
    ergo_sys_exit(2);
}
