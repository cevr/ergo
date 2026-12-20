/* ergo_os.h's implementation (NB-5A r7): the thread block, threads, locks
   and the few system services the scheduler uses. Freestanding: raw Linux
   system calls (ergo_sys.c), no libc. Hosted: libc and pthreads. */
#if !defined(ERGO_FREESTANDING)
#define _GNU_SOURCE
#endif

#include "ergo_os.h"

#if defined(ERGO_FREESTANDING)
#if defined(__APPLE__)
#include <fcntl.h>
#include <sched.h>
#include <signal.h>
#include <stdlib.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>
#endif
#include "ergo_sysno.h"
#else
#include <fcntl.h>
#include <sched.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>
#if defined(__linux__)
#include <poll.h>
#include <sys/eventfd.h>
#include <sys/syscall.h>
#endif
#endif

/* ---- Blocks ---- */

static ErgoLock g_tb_mu = ERGO_LOCK_INIT;
static ErgoThreadBlock *g_tb_pool;
static _Atomic(ErgoThreadBlock *) g_tb_all;

static void tb_register(ErgoThreadBlock *b) {
    b->all_next = atomic_load_explicit(&g_tb_all, memory_order_relaxed);
    atomic_store_explicit(&g_tb_all, b, memory_order_release);
}

ErgoThreadBlock *ergo_tb_all(void) {
    return atomic_load_explicit(&g_tb_all, memory_order_acquire);
}

ErgoThreadBlock *ergo_tb_take(void) {
    ergo_lock(&g_tb_mu);
    ErgoThreadBlock *b = g_tb_pool;
    if (b != NULL) {
        g_tb_pool = b->pool_next;
    } else {
        /* Its own mapping: the allocator's heap lives in it. */
        b = (ErgoThreadBlock *)ergo_os_map((sizeof(ErgoThreadBlock) + 4095u) & ~(size_t)4095u, false);
        if (b == NULL) {
            ergo_unlock(&g_tb_mu);
            return NULL;
        }
        b->self = b;
        tb_register(b);
    }
    ergo_unlock(&g_tb_mu);
    b->pool_next = NULL;
    b->sched = (ErgoSchedTLS){0};
    return b;
}

void ergo_tb_give(ErgoThreadBlock *b) {
    ergo_lock(&g_tb_mu);
    b->pool_next = g_tb_pool;
    g_tb_pool = b;
    ergo_unlock(&g_tb_mu);
}

static int g_argc;
static char **g_argv;
static char **g_envp;

int ergo_rt_argc(void) {
    return g_argc;
}

char **ergo_rt_argv(void) {
    return g_argv;
}

char **ergo_rt_envp(void) {
    return g_envp;
}

/* The environment's one reader, by Go's syscall rules (env_unix.go
   copyenv): an entry's name ends at its first '=', a name's first entry
   wins, an empty name is never set. The value of the n bytes at name, or
   NULL. */
const char *ergo_os_env_n(const uint8_t *name, int64_t n) {
    if (g_envp == NULL || n <= 0) {
        return NULL;
    }
    for (char **e = g_envp; *e != NULL; e++) {
        const char *a = *e;
        int64_t i = 0;
        while (i < n && a[i] != '\0' && a[i] != '=' && (uint8_t)a[i] == name[i]) {
            i++;
        }
        if (i == n && a[i] == '=') {
            return a + n + 1;
        }
    }
    return NULL;
}

const char *ergo_os_env(const char *name) {
#if !defined(ERGO_FREESTANDING) || defined(__APPLE__)
    /* Darwin freestanding still links libSystem, so getenv is there;
       before ergo_rt_init it is the environment reader. */
    if (g_envp == NULL) {
        return getenv(name);
    }
#endif
    int64_t n = 0;
    while (name[n] != '\0') {
        n++;
    }
    return ergo_os_env_n((const uint8_t *)name, n);
}

#if defined(ERGO_FREESTANDING)

/* ---- Freestanding ---- */

enum {
#if !defined(__APPLE__)
    /* Linux values the raw-call arm below makes; on Darwin the
       libSystem headers already macro-define MADV_DONTNEED,
       CLOCK_MONOTONIC, SIGABRT and F_SETFL, so constants of those
       names would not compile there. */
    ARCH_SET_FS = 0x1002,
    FUTEX_WAIT_SHARED = 0,
    PROT_RW = 0x3,
    MAP_PRIVATE_ANON = 0x22,
    MAP_SHARED_POPULATE = 0x01 | 0x8000,
    MAP_NORESERVE = 0x4000,
    MADV_DONTNEED = 4,
    CLOCK_MONOTONIC = 1,
    SIGABRT = 6,
    F_SETFL = 4,
#endif
    O_NONBLOCK_ = 04000,
    O_CLOEXEC_ = 02000000,
    /* A worker's own stack: the scheduler's loop and its system calls;
       fibers run on their own. Committed on touch. */
    THREAD_STACK = 256u * 1024u,
    /* clone: share the address space, files, signal handlers and thread
       group; set the thread pointer; tell the parent the tid; clear it and
       wake its futex when the thread is gone. */
    CLONE_FLAGS = 0x100 | 0x200 | 0x400 | 0x800 | 0x10000 | 0x40000 | 0x80000 | 0x100000 | 0x200000
};

#if defined(__x86_64__)
enum { NR_FCNTL = 72 };
#else
enum { NR_FCNTL = 25 };
#endif

#if defined(__APPLE__)
/* The thread block on Darwin: macOS owns TPIDR_EL0, so no program sets
   the thread pointer. The block is the pooled one ergo_tb_slow takes,
   named by the thread-local ergo_tb_cur (ergo_os.h's Apple arm) and
   given back by a pthread key destructor at the thread's end, as in
   the hosted arm below. */
_Thread_local ErgoThreadBlock *ergo_tb_cur;

static pthread_key_t g_tb_key;
static pthread_once_t g_tb_once = PTHREAD_ONCE_INIT;

static void tb_gone(void *p) {
    ergo_tb_cur = NULL;
    ergo_tb_give((ErgoThreadBlock *)p);
}

static void tb_once(void) {
    (void)pthread_key_create(&g_tb_key, tb_gone);
}

ErgoThreadBlock *ergo_tb_slow(void) {
    pthread_once(&g_tb_once, tb_once);
    ErgoThreadBlock *b = ergo_tb_take();
    if (b == NULL) {
        abort();
    }
    ergo_tb_cur = b;
    (void)pthread_setspecific(g_tb_key, b);
    return b;
}

void ergo_rt_init(int argc, char **argv, char **envp) {
    g_argc = argc;
    g_argv = argv;
    g_envp = envp;
    if (ergo_tb_cur == NULL) {
        (void)ergo_tb_slow();
    }
}
#else
static ErgoThreadBlock g_tb0 __attribute__((aligned(64)));

void ergo_rt_init(int argc, char **argv, char **envp) {
    g_argc = argc;
    g_argv = argv;
    g_envp = envp;
    if (g_tb0.self == NULL) {
        g_tb0.self = &g_tb0;
        tb_register(&g_tb0);
    }
#if defined(__x86_64__)
    (void)ergo_sys_call6(ERGO_NR_ARCH_PRCTL, ARCH_SET_FS, (int64_t)(uintptr_t)&g_tb0, 0, 0, 0, 0);
#else
    __asm__ __volatile__("msr tpidr_el0, %0" ::"r"(&g_tb0) : "memory");
#endif
}
#endif /* __APPLE__ */

void ergo_lock_slow(ErgoLock *l) {
    uint32_t c = atomic_exchange_explicit(&l->w, 2u, memory_order_acquire);
    while (c != 0u) {
        (void)ergo_sys_futex_wait(&l->w, 2u);
        c = atomic_exchange_explicit(&l->w, 2u, memory_order_acquire);
    }
}

void ergo_unlock_slow(ErgoLock *l) {
    atomic_store_explicit(&l->w, 0u, memory_order_release);
    (void)ergo_sys_futex_wake(&l->w, 1u);
}

#if !defined(__APPLE__)
/* clone(2) on a new stack: the child pops fn and its argument, calls
   fn(arg) with a zero frame pointer, then exits the thread (not the
   group). The parent returns the tid or a negated errno. Arguments: amd64
   flags rdi, stack rsi, ptid rdx, ctid rcx, tls r8, fn r9, arg on the
   stack; arm64 x0..x6 in that order. */
int64_t ergo_clone_thread(uint64_t flags, uint8_t *stack, _Atomic uint32_t *ptid, _Atomic uint32_t *ctid, void *tls, void (*fn)(void *), void *arg);

#if defined(__x86_64__)
__asm__(
    ".text\n"
    ".globl ergo_clone_thread\n"
    ".type ergo_clone_thread,@function\n"
    "ergo_clone_thread:\n"
    "\tmov 8(%rsp), %rax\n"
    "\tsub $16, %rsi\n"
    "\tmov %rax, 8(%rsi)\n"
    "\tmov %r9, (%rsi)\n"
    "\tmov %rcx, %r10\n"
    "\tmov $56, %eax\n"
    "\tsyscall\n"
    "\ttest %rax, %rax\n"
    "\tjnz 1f\n"
    "\txor %ebp, %ebp\n"
    "\tpop %rax\n"
    "\tpop %rdi\n"
    "\tcall *%rax\n"
    "\tmov $60, %eax\n"
    "\txor %edi, %edi\n"
    "\tsyscall\n"
    "\thlt\n"
    "1:\tret\n"
    ".size ergo_clone_thread, .-ergo_clone_thread\n");
#else
__asm__(
    ".text\n"
    ".globl ergo_clone_thread\n"
    ".type ergo_clone_thread,%function\n"
    "ergo_clone_thread:\n"
    "\tstp x5, x6, [x1, #-16]!\n"
    "\tmov x9, x3\n"
    "\tmov x3, x4\n"
    "\tmov x4, x9\n"
    "\tmov x8, #220\n"
    "\tsvc #0\n"
    "\tcbnz x0, 1f\n"
    "\tldp x5, x0, [sp], #16\n"
    "\tmov x29, #0\n"
    "\tmov x30, #0\n"
    "\tblr x5\n"
    "\tmov x0, #0\n"
    "\tmov x8, #93\n"
    "\tsvc #0\n"
    "\tbrk #0\n"
    "1:\tret\n"
    ".size ergo_clone_thread, .-ergo_clone_thread\n");
#endif
#endif /* !__APPLE__: clone is Linux's */

#if defined(__APPLE__)
static void *thread_entry(void *p) {
    ErgoThread *t = (ErgoThread *)p;
    /* Take the block eagerly, before the thread's function runs: a
       lowered prologue reads the block through the published TSD slot
       (ergo_darwin_tb_offset) with no C call of its own, so the slot
       must already hold the block when emitted code is entered first
       on this thread, never only after a C helper took it. */
    (void)ergo_tb();
    t->fn(t->arg);
    return NULL;
}

int ergo_thread_start(ErgoThread *t, void (*fn)(void *), void *arg) {
    /* Its block is taken at thread_entry, before fn runs, and given
       back by the key destructor, as in the hosted arm. */
    t->block = NULL;
    t->fn = fn;
    t->arg = arg;
    int e = pthread_create(&t->t, NULL, thread_entry, t);
    return e == 0 ? 0 : -e;
}

void ergo_thread_join(ErgoThread *t) {
    (void)pthread_join(t->t, NULL);
}
#else
static void thread_entry(void *p) {
    ErgoThread *t = (ErgoThread *)p;
    t->fn(t->arg);
}

int ergo_thread_start(ErgoThread *t, void (*fn)(void *), void *arg) {
    ErgoThreadBlock *b = ergo_tb_take();
    if (b == NULL) {
        return -ENOMEM;
    }
    uint8_t *stack = (uint8_t *)ergo_os_map(THREAD_STACK, true);
    if (stack == NULL) {
        ergo_tb_give(b);
        return -ENOMEM;
    }
    t->block = b;
    t->fn = fn;
    t->arg = arg;
    t->stack = stack;
    t->stack_len = THREAD_STACK;
    atomic_store_explicit(&t->tid, 0u, memory_order_relaxed);
    int64_t r = ergo_clone_thread(CLONE_FLAGS, stack + THREAD_STACK, &t->tid, &t->tid, b, thread_entry, t);
    if (r < 0) {
        ergo_os_unmap(stack, THREAD_STACK);
        ergo_tb_give(b);
        return (int)r;
    }
    return 0;
}

void ergo_thread_join(ErgoThread *t) {
    for (;;) {
        uint32_t v = atomic_load_explicit(&t->tid, memory_order_acquire);
        if (v == 0u) {
            break;
        }
        /* The kernel's wake at the thread's end is a shared futex's. */
        (void)ergo_sys_call6(ERGO_NR_FUTEX, (int64_t)(uintptr_t)&t->tid, FUTEX_WAIT_SHARED, v, 0, 0, 0);
    }
    ergo_os_unmap(t->stack, t->stack_len);
    ergo_tb_give(t->block);
}
#endif /* __APPLE__ */

#if defined(__APPLE__)
uint64_t ergo_os_mono_ns(void) {
    struct timespec ts;
    (void)clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint64_t)ts.tv_sec * 1000000000u + (uint64_t)ts.tv_nsec;
}

_Noreturn void ergo_os_abort(void) {
    (void)raise(SIGABRT);
    ergo_sys_exit(134);
}

void ergo_os_yield(void) {
    (void)sched_yield();
}

void *ergo_os_map(size_t len, bool noreserve) {
    /* Darwin has no MAP_NORESERVE and no commit charge to waive. */
    (void)noreserve;
    return ergo_sys_mmap(len);
}

/* A Darwin stack does not grow (ergo_task_fiber.c sets no commit), so
   nothing reserves or protects here. */
void *ergo_os_reserve(size_t len) {
    (void)len;
    return NULL;
}

int64_t ergo_os_protect(void *p, size_t len, bool rw) {
    (void)p;
    (void)len;
    (void)rw;
    return -38;
}

void ergo_os_unmap(void *p, size_t len) {
    (void)ergo_sys_munmap(p, len);
}

void ergo_os_drop_pages(void *p, size_t len) {
    (void)madvise(p, len, MADV_DONTNEED);
}

uint32_t ergo_os_cpus(void) {
    long c = sysconf(_SC_NPROCESSORS_ONLN);
    return c > 0 ? (uint32_t)c : 1u;
}

bool ergo_os_pin(uint32_t i) {
    /* macOS has no hard CPU affinity (sched.c refuses pinning here). */
    (void)i;
    return false;
}
#else
uint64_t ergo_os_mono_ns(void) {
    int64_t ts[2] = {0, 0};
    (void)ergo_sys_call6(ERGO_NR_CLOCK_GETTIME, CLOCK_MONOTONIC, (int64_t)(uintptr_t)ts, 0, 0, 0, 0);
    return (uint64_t)ts[0] * 1000000000u + (uint64_t)ts[1];
}

_Noreturn void ergo_os_abort(void) {
    int64_t pid = ergo_sys_call6(ERGO_NR_GETPID, 0, 0, 0, 0, 0, 0);
    int64_t tid = ergo_sys_call6(ERGO_NR_GETTID, 0, 0, 0, 0, 0, 0);
    (void)ergo_sys_call6(ERGO_NR_TGKILL, pid, tid, SIGABRT, 0, 0, 0);
    ergo_sys_exit(134);
}

void ergo_os_yield(void) {
    (void)ergo_sys_call6(ERGO_NR_SCHED_YIELD, 0, 0, 0, 0, 0, 0);
}

static void *map_result(int64_t r) {
    return r < 0 && r > -4096 ? NULL : (void *)(uintptr_t)r;
}

void *ergo_os_map(size_t len, bool noreserve) {
    int64_t flags = MAP_PRIVATE_ANON | (noreserve ? MAP_NORESERVE : 0);
    return map_result(ergo_sys_call6(ERGO_NR_MMAP, 0, (int64_t)len, PROT_RW, flags, -1, 0));
}

void *ergo_os_reserve(size_t len) {
    return map_result(ergo_sys_call6(ERGO_NR_MMAP, 0, (int64_t)len, 0, MAP_PRIVATE_ANON | MAP_NORESERVE, -1, 0));
}

int64_t ergo_os_protect(void *p, size_t len, bool rw) {
    return ergo_sys_call6(ERGO_NR_MPROTECT, (int64_t)(uintptr_t)p, (int64_t)len, rw ? PROT_RW : 0, 0, 0, 0);
}

void ergo_os_unmap(void *p, size_t len) {
    (void)ergo_sys_munmap(p, len);
}

void ergo_os_drop_pages(void *p, size_t len) {
    (void)ergo_sys_call6(ERGO_NR_MADVISE, (int64_t)(uintptr_t)p, (int64_t)len, MADV_DONTNEED, 0, 0, 0);
}

enum { CPU_MASK_BYTES = 128 };

uint32_t ergo_os_cpus(void) {
    uint64_t m[CPU_MASK_BYTES / 8] = {0};
    int64_t r = ergo_sys_call6(ERGO_NR_SCHED_GETAFFINITY, 0, CPU_MASK_BYTES, (int64_t)(uintptr_t)m, 0, 0, 0);
    if (r <= 0) {
        return 1u;
    }
    uint32_t n = 0u;
    for (int64_t i = 0; i < r / 8; i++) {
        /* No __builtin_popcountll: without -mpopcnt it calls libgcc. */
        for (uint64_t x = m[i]; x != 0u; x &= x - 1u) {
            n++;
        }
    }
    return n > 0u ? n : 1u;
}

bool ergo_os_pin(uint32_t i) {
    uint64_t m[CPU_MASK_BYTES / 8] = {0};
    int64_t r = ergo_sys_call6(ERGO_NR_SCHED_GETAFFINITY, 0, CPU_MASK_BYTES, (int64_t)(uintptr_t)m, 0, 0, 0);
    if (r <= 0) {
        return false;
    }
    uint32_t count = ergo_os_cpus();
    uint32_t want = i % count;
    for (uint32_t c = 0, k = 0; c < (uint32_t)r * 8u; c++) {
        if ((m[c / 64u] >> (c % 64u)) & 1u) {
            if (k == want) {
                uint64_t one[CPU_MASK_BYTES / 8] = {0};
                one[c / 64u] = (uint64_t)1u << (c % 64u);
                return ergo_sys_call6(ERGO_NR_SCHED_SETAFFINITY, 0, CPU_MASK_BYTES, (int64_t)(uintptr_t)one, 0, 0, 0) == 0;
            }
            k++;
        }
    }
    return false;
}
#endif /* __APPLE__ */

int64_t ergo_os_open_read(const char *path) {
    return ergo_sys_open(path, O_CLOEXEC_, 0u);
}

int64_t ergo_os_read(int32_t fd, void *p, size_t n) {
    return ergo_sys_read(fd, p, n);
}

int64_t ergo_os_write(int32_t fd, const void *p, size_t n) {
    return ergo_sys_write(fd, p, n);
}

int64_t ergo_os_close(int32_t fd) {
    return ergo_sys_close(fd);
}

#if defined(__APPLE__)
int64_t ergo_os_pipe(int32_t fds[2]) {
    int p[2];
    if (pipe(p) != 0) {
        return -(int64_t)errno;
    }
    (void)fcntl(p[0], F_SETFD, FD_CLOEXEC);
    (void)fcntl(p[1], F_SETFD, FD_CLOEXEC);
    (void)fcntl(p[1], F_SETFL, O_NONBLOCK);
    fds[0] = p[0];
    fds[1] = p[1];
    return 0;
}
#else
int64_t ergo_os_pipe(int32_t fds[2]) {
    int64_t r = ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)fds, O_CLOEXEC_, 0, 0, 0, 0);
    if (r < 0) {
        return r;
    }
    return ergo_sys_call6(NR_FCNTL, fds[1], F_SETFL, O_NONBLOCK_, 0, 0, 0);
}
#endif /* __APPLE__ */

#if defined(__linux__)

int64_t ergo_os_eventfd(uint32_t init, int32_t flags) {
    return ergo_sys_call6(ERGO_NR_EVENTFD2, init, flags, 0, 0, 0, 0);
}

int64_t ergo_os_wait_readable(int32_t fd, int64_t timeout_ns) {
    struct {
        int32_t fd;
        int16_t events;
        int16_t revents;
    } p = {fd, 1 /* POLLIN */, 0};
    int64_t ts[2] = {timeout_ns / 1000000000, timeout_ns % 1000000000};
    return ergo_sys_call6(ERGO_NR_PPOLL, (int64_t)(uintptr_t)&p, 1, timeout_ns < 0 ? 0 : (int64_t)(uintptr_t)ts, 0, 0, 0);
}

int64_t ergo_os_uring_setup(uint32_t entries, void *params) {
    return ergo_sys_call6(ERGO_NR_IO_URING_SETUP, entries, (int64_t)(uintptr_t)params, 0, 0, 0, 0);
}

int64_t ergo_os_uring_enter(int32_t fd, uint32_t submit, uint32_t min, uint32_t flags, const void *sig, size_t sigsz) {
    return ergo_sys_call6(ERGO_NR_IO_URING_ENTER, fd, submit, min, flags, (int64_t)(uintptr_t)sig, (int64_t)sigsz);
}

int64_t ergo_os_uring_register(int32_t fd, uint32_t op, void *arg, uint32_t n) {
    return ergo_sys_call6(ERGO_NR_IO_URING_REGISTER, fd, op, (int64_t)(uintptr_t)arg, n, 0, 0);
}

void *ergo_os_map_fd(size_t len, int32_t fd, int64_t off) {
    return map_result(ergo_sys_call6(ERGO_NR_MMAP, 0, (int64_t)len, PROT_RW, MAP_SHARED_POPULATE, fd, off));
}
#endif /* __linux__: eventfd, ppoll and io_uring have no Darwin form here */

#else

/* ---- Hosted ---- */

_Thread_local ErgoThreadBlock *ergo_tb_cur __attribute__((tls_model("initial-exec")));

#if defined(__linux__)
/* ergo_os.h's: published by ergo_rt_init, read by hosted prologues. */
uint64_t ergo_linux_tb_offset;
#endif

static pthread_key_t g_tb_key;
static pthread_once_t g_tb_once = PTHREAD_ONCE_INIT;

static void tb_gone(void *p) {
    ergo_tb_cur = NULL;
    ergo_tb_give((ErgoThreadBlock *)p);
}

static void tb_once(void) {
    (void)pthread_key_create(&g_tb_key, tb_gone);
}

ErgoThreadBlock *ergo_tb_slow(void) {
    pthread_once(&g_tb_once, tb_once);
    ErgoThreadBlock *b = ergo_tb_take();
    if (b == NULL) {
        abort();
    }
    ergo_tb_cur = b;
    (void)pthread_setspecific(g_tb_key, b);
    return b;
}

void ergo_rt_init(int argc, char **argv, char **envp) {
    g_argc = argc;
    g_argv = argv;
    g_envp = envp;
#if defined(__linux__)
    /* The slot is initial-exec, so its offset from the thread pointer is
       one for every thread: publish it, and take thread 0's block, before
       the hosted main enters emitted code. */
    ergo_linux_tb_offset = (uint64_t)((uintptr_t)&ergo_tb_cur - ergo_linux_tp());
    (void)ergo_tb();
#endif
}

static void *thread_entry(void *p) {
    ErgoThread *t = (ErgoThread *)p;
#if defined(__linux__)
    /* Take the block before fn runs: a hosted prologue reads the slot
       with no C call of its own (as the darwin arm's thread_entry). */
    (void)ergo_tb();
#endif
    t->fn(t->arg);
    return NULL;
}

int ergo_thread_start(ErgoThread *t, void (*fn)(void *), void *arg) {
    t->block = NULL;
    t->fn = fn;
    t->arg = arg;
    int e = pthread_create(&t->t, NULL, thread_entry, t);
    return e == 0 ? 0 : -e;
}

void ergo_thread_join(ErgoThread *t) {
    (void)pthread_join(t->t, NULL);
}

uint64_t ergo_os_mono_ns(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint64_t)ts.tv_sec * 1000000000u + (uint64_t)ts.tv_nsec;
}

_Noreturn void ergo_os_abort(void) {
    abort();
}

void ergo_os_yield(void) {
    (void)sched_yield();
}

void *ergo_os_map(size_t len, bool noreserve) {
    int flags = MAP_PRIVATE | MAP_ANONYMOUS;
#if defined(MAP_NORESERVE)
    if (noreserve) {
        flags |= MAP_NORESERVE;
    }
#else
    (void)noreserve;
#endif
    void *m = mmap(NULL, len, PROT_READ | PROT_WRITE, flags, -1, 0);
    return m == MAP_FAILED ? NULL : m;
}

void *ergo_os_reserve(size_t len) {
    int flags = MAP_PRIVATE | MAP_ANONYMOUS;
#if defined(MAP_NORESERVE)
    flags |= MAP_NORESERVE;
#endif
    void *m = mmap(NULL, len, PROT_NONE, flags, -1, 0);
    return m == MAP_FAILED ? NULL : m;
}

int64_t ergo_os_protect(void *p, size_t len, bool rw) {
    return mprotect(p, len, rw ? PROT_READ | PROT_WRITE : PROT_NONE) == 0 ? 0 : -12;
}

void ergo_os_unmap(void *p, size_t len) {
    (void)munmap(p, len);
}

void ergo_os_drop_pages(void *p, size_t len) {
    (void)madvise(p, len, MADV_DONTNEED);
}

uint32_t ergo_os_cpus(void) {
#if defined(__linux__)
    cpu_set_t set;
    if (sched_getaffinity(0, sizeof set, &set) == 0) {
        uint32_t n = (uint32_t)CPU_COUNT(&set);
        return n > 0u ? n : 1u;
    }
    return 1u;
#else
    long c = sysconf(_SC_NPROCESSORS_ONLN);
    return c > 0 ? (uint32_t)c : 1u;
#endif
}

bool ergo_os_pin(uint32_t i) {
#if defined(__linux__)
    cpu_set_t set;
    if (sched_getaffinity(0, sizeof set, &set) != 0) {
        return false;
    }
    uint32_t count = (uint32_t)CPU_COUNT(&set);
    uint32_t want = count == 0u ? 0u : i % count;
    for (uint32_t c = 0, k = 0; c < CPU_SETSIZE; c++) {
        if (CPU_ISSET(c, &set)) {
            if (k == want) {
                cpu_set_t one;
                CPU_ZERO(&one);
                CPU_SET(c, &one);
                return pthread_setaffinity_np(pthread_self(), sizeof one, &one) == 0;
            }
            k++;
        }
    }
    return false;
#else
    (void)i;
    return false;
#endif
}

static int64_t neg(int64_t r) {
    return r < 0 ? -(int64_t)errno : r;
}

int64_t ergo_os_open_read(const char *path) {
    return neg((int64_t)open(path, O_RDONLY | O_CLOEXEC));
}

int64_t ergo_os_read(int32_t fd, void *p, size_t n) {
    return neg((int64_t)read(fd, p, n));
}

int64_t ergo_os_write(int32_t fd, const void *p, size_t n) {
    return neg((int64_t)write(fd, p, n));
}

int64_t ergo_os_close(int32_t fd) {
    return neg((int64_t)close(fd));
}

int64_t ergo_os_pipe(int32_t fds[2]) {
    int p[2];
    if (pipe(p) != 0) {
        return -(int64_t)errno;
    }
    fcntl(p[0], F_SETFD, FD_CLOEXEC);
    fcntl(p[1], F_SETFD, FD_CLOEXEC);
    fcntl(p[1], F_SETFL, O_NONBLOCK);
    fds[0] = p[0];
    fds[1] = p[1];
    return 0;
}

#if defined(__linux__)
int64_t ergo_os_eventfd(uint32_t init, int32_t flags) {
    return neg((int64_t)eventfd(init, flags));
}

int64_t ergo_os_wait_readable(int32_t fd, int64_t timeout_ns) {
    struct pollfd p = {fd, POLLIN, 0};
    int ms = timeout_ns < 0 ? -1 : (int)((timeout_ns + 999999) / 1000000);
    return neg((int64_t)poll(&p, 1, ms));
}

int64_t ergo_os_uring_setup(uint32_t entries, void *params) {
    return neg((int64_t)syscall(__NR_io_uring_setup, entries, params));
}

int64_t ergo_os_uring_enter(int32_t fd, uint32_t submit, uint32_t min, uint32_t flags, const void *sig, size_t sigsz) {
    return neg((int64_t)syscall(__NR_io_uring_enter, fd, submit, min, flags, sig, sigsz));
}

int64_t ergo_os_uring_register(int32_t fd, uint32_t op, void *arg, uint32_t n) {
    return neg((int64_t)syscall(__NR_io_uring_register, fd, op, arg, n));
}

void *ergo_os_map_fd(size_t len, int32_t fd, int64_t off) {
    void *m = mmap(NULL, len, PROT_READ | PROT_WRITE, MAP_SHARED | MAP_POPULATE, fd, off);
    return m == MAP_FAILED ? NULL : m;
}
#endif

#endif
