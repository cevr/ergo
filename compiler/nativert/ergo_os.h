#ifndef ERGO_OS_H
#define ERGO_OS_H

/* The runtime's operating-system seam (NB-5A r7): threads, locks, the
   thread block, time, memory mappings, the environment and abort. The
   scheduler, the reactors, scopes and actors call only these, so the
   same sources build twice:

   - freestanding (ERGO_FREESTANDING; ergo_thread.c over ergo_sys.c on
     Linux, ergo_sys_darwin.c on Darwin): on Linux no libc and no
     pthreads at all (threads by clone, locks by futex, the thread block
     behind the thread pointer, %fs on amd64 and TPIDR_EL0 on arm64,
     memory from ergo_alloc); on Darwin the same sources over
     libSystem, which is the only system layer macOS offers (threads by
     pthread_create, the futex pair by a mutex and condition, the
     thread block by a thread-local pointer). This is what
     nativelower.LinkProgram links;
   - hosted (the default): libc and pthreads, so ASan and TSan, which need
     libc, check the same code; it also runs on macOS.

   The thread block's form is compiler/nativeabi/thread.ergo's: one block a
   thread, its own address at offset 0, the scheduler's ErgoSchedTLS at 8,
   no ELF thread-local section. */

#include "ergo_rt.h"

#if defined(ERGO_FREESTANDING) && !defined(__APPLE__)
#include <linux/errno.h>
#else
#include <errno.h>
#include <pthread.h>
#include <string.h>
#endif

#ifdef __cplusplus
extern "C" {
#endif

#if defined(ERGO_FREESTANDING) && !defined(__APPLE__)
/* ergo_mem.c's; no libc header declares them here. On Darwin the
   string.h included above declares them, and its fortify macros would
   rewrite these declarations out of shape. */
void *memcpy(void *restrict dst, const void *restrict src, size_t n);
void *memmove(void *dst, const void *src, size_t n);
void *memset(void *dst, int c, size_t n);
int memcmp(const void *a, const void *b, size_t n);
#endif

/* ---- The thread block ---- */

/* The words a lowered prologue may read: compiler/nativeabi/sched.ergo. */
typedef struct ErgoSchedTLS {
    int64_t steps_remaining;
    uintptr_t stack_limit;
    struct ErgoFiber *fiber;
    struct ErgoWorker *worker;
} ErgoSchedTLS;

_Static_assert(sizeof(ErgoSchedTLS) == 32, "ErgoSchedTLS must be 32 bytes");
_Static_assert(offsetof(ErgoSchedTLS, steps_remaining) == 0, "ErgoSchedTLS.steps_remaining offset");
_Static_assert(offsetof(ErgoSchedTLS, stack_limit) == 8, "ErgoSchedTLS.stack_limit offset");
_Static_assert(offsetof(ErgoSchedTLS, fiber) == 16, "ErgoSchedTLS.fiber offset");
_Static_assert(offsetof(ErgoSchedTLS, worker) == 24, "ErgoSchedTLS.worker offset");

/* ergo_alloc's size classes. */
enum { ERGO_ALLOC_CLASSES = 36 };

struct ErgoAllocChunk;

/* A thread's heap (ergo_alloc.c): it owns the chunks it carved; a block
   another thread frees goes to its chunk's remote list, and the chunk to
   pending, which the owner collects. */
typedef struct ErgoHeap {
    struct ErgoAllocChunk *avail[ERGO_ALLOC_CLASSES];
    struct ErgoAllocChunk *spare;
    uint8_t *seg_next;
    uint8_t *seg_end;
    _Atomic(struct ErgoAllocChunk *) pending;
    ErgoAllocStats stats;
} ErgoHeap;

/* One a thread. Blocks are never unmapped: a thread that ends gives its
   block back to a pool, and the next thread takes it with its heap's
   chunks, so a chunk's owner pointer never dangles. */
typedef struct ErgoThreadBlock {
    struct ErgoThreadBlock *self;
    ErgoSchedTLS sched;
    /* actor.c's per-thread pool of small records. */
    void *actor_pool;
    struct ErgoThreadBlock *all_next;
    struct ErgoThreadBlock *pool_next;
    ErgoHeap heap;
} ErgoThreadBlock;

_Static_assert(offsetof(ErgoThreadBlock, self) == 0, "ErgoThreadBlock.self is at 0");
_Static_assert(offsetof(ErgoThreadBlock, sched) == 8, "ErgoThreadBlock.sched is at 8");
_Static_assert(offsetof(ErgoThreadBlock, heap) % 64 == 0, "the heap starts a cache line");
/* A read before the pointer is set uses a thread pointer of 0, so it reads
   below 4096: page zero, never mapped (vm.mmap_min_addr), so it traps. */
_Static_assert(sizeof(ErgoThreadBlock) < 4096, "every field is below page one");

#if defined(ERGO_FREESTANDING)
#if defined(__APPLE__)
/* Darwin reserves the thread pointer (TPIDR_EL0 is libSystem's) and a
   freestanding program sets no %fs base of its own: the block is a
   pooled one a thread-local pointer names, taken at a thread's first
   use, as in the hosted arm below. A lowered prologue therefore reads
   the sched words through that pointer (ergo_tb_cur, then +8/+16),
   never through the thread pointer. */
ErgoThreadBlock *ergo_tb_slow(void);
extern _Thread_local ErgoThreadBlock *ergo_tb_cur;
/* The byte offset of ergo_tb_slow's pthread TSD slot in libpthread's
   TSD array (TPIDRRO_EL0 & ~7), published once by ergo_darwin_tb_init
   before any emitted code runs: emitted prologues read the sched
   words by loading this offset and indexing the array, as Go's
   load_g indexes runtime.tls_g on darwin/arm64. */
extern uint64_t ergo_darwin_tb_offset;
void ergo_darwin_tb_init(void);
static inline ErgoThreadBlock *ergo_tb(void) {
    ErgoThreadBlock *b = ergo_tb_cur;
    return b != NULL ? b : ergo_tb_slow();
}
#define ERGO_TB_FIELD(f) (ergo_tb()->f)
#elif defined(__x86_64__)
#if defined(__SEG_FS)
/* A field of the running thread's block in one %fs-relative access (GNU C's
   named address space; nativert.FreestandingFlags is -std=gnu11). A call
   may change any memory, %fs-relative too, so no read is kept across one:
   a fiber that resumes on another thread reads that thread's block. */
#define ERGO_TB_FIELD(f) (((__seg_fs ErgoThreadBlock *)0)->f)
/* The block's address: its self word, a plain load (no clobber, so the
   compiler keeps what it knows of other memory). */
static inline ErgoThreadBlock *ergo_tb(void) {
    return ERGO_TB_FIELD(self);
}
#else
/* The block's address, read again at every call: a fiber may resume on
   another thread. */
static inline ErgoThreadBlock *ergo_tb(void) {
    ErgoThreadBlock *b;
    __asm__ __volatile__("mov %%fs:0, %0" : "=r"(b)::"memory");
    return b;
}
#define ERGO_TB_FIELD(f) (ergo_tb()->f)
#endif
#elif defined(__aarch64__)
static inline ErgoThreadBlock *ergo_tb(void) {
    ErgoThreadBlock *b;
    __asm__ __volatile__("mrs %0, tpidr_el0" : "=r"(b)::"memory");
    return b;
}
#define ERGO_TB_FIELD(f) (ergo_tb()->f)
#else
#error "ergo_os: the freestanding runtime is amd64 and arm64 Linux, or arm64 Darwin"
#endif
#else
/* Hosted: libc owns the thread pointer; the block is a pooled one a
   thread-local pointer names, taken at the thread's first use. */
ErgoThreadBlock *ergo_tb_slow(void);
extern _Thread_local ErgoThreadBlock *ergo_tb_cur __attribute__((tls_model("initial-exec")));
#if defined(__linux__)
/* The byte offset of ergo_tb_cur's initial-exec slot from the thread
   pointer, modulo 2^64 (compiler/nativeabi/thread.ergo's hosted Linux
   form, HostedLinuxThreadBlockSymbol): ergo_rt_init publishes it before
   any emitted code runs, and a hosted prologue reads the block at the
   thread pointer plus this offset, as a darwin prologue reads it through
   ergo_darwin_tb_offset. */
extern uint64_t ergo_linux_tb_offset;
/* The thread pointer's value: %fs:0 on amd64 (the TLS ABI's self
   pointer), TPIDR_EL0 on arm64. */
static inline uintptr_t ergo_linux_tp(void) {
    uintptr_t tp;
#if defined(__x86_64__)
    __asm__("mov %%fs:0, %0" : "=r"(tp));
#elif defined(__aarch64__)
    __asm__("mrs %0, tpidr_el0" : "=r"(tp));
#else
#error "ergo_os: the hosted Linux thread block is amd64 and arm64"
#endif
    return tp;
}
#endif
static inline ErgoThreadBlock *ergo_tb(void) {
    ErgoThreadBlock *b = ergo_tb_cur;
    return b != NULL ? b : ergo_tb_slow();
}
#define ERGO_TB_FIELD(f) (ergo_tb()->f)
#endif

/* Blocks for new threads; every block, for stats. */
ErgoThreadBlock *ergo_tb_take(void);
void ergo_tb_give(ErgoThreadBlock *b);
ErgoThreadBlock *ergo_tb_all(void);

/* ---- Locks ---- */

#if defined(ERGO_FREESTANDING)
/* 0 free, 1 held, 2 held with waiters (Drepper, "Futexes Are Tricky"). */
typedef struct ErgoLock {
    _Atomic uint32_t w;
} ErgoLock;
#define ERGO_LOCK_INIT {0}
void ergo_lock_slow(ErgoLock *l);
void ergo_unlock_slow(ErgoLock *l);
static inline void ergo_lock_init(ErgoLock *l) { atomic_init(&l->w, 0u); }
static inline void ergo_lock_destroy(ErgoLock *l) { (void)l; }
static inline void ergo_lock(ErgoLock *l) {
    uint32_t z = 0u;
    if (!atomic_compare_exchange_strong_explicit(&l->w, &z, 1u, memory_order_acquire, memory_order_relaxed)) {
        ergo_lock_slow(l);
    }
}
static inline void ergo_unlock(ErgoLock *l) {
    if (atomic_fetch_sub_explicit(&l->w, 1u, memory_order_release) != 1u) {
        ergo_unlock_slow(l);
    }
}
#else
typedef struct ErgoLock {
    pthread_mutex_t m;
} ErgoLock;
#define ERGO_LOCK_INIT {PTHREAD_MUTEX_INITIALIZER}
static inline void ergo_lock_init(ErgoLock *l) { pthread_mutex_init(&l->m, NULL); }
static inline void ergo_lock_destroy(ErgoLock *l) { pthread_mutex_destroy(&l->m); }
static inline void ergo_lock(ErgoLock *l) { pthread_mutex_lock(&l->m); }
static inline void ergo_unlock(ErgoLock *l) { pthread_mutex_unlock(&l->m); }
#endif

/* ---- Threads ---- */

typedef struct ErgoThread {
#if defined(ERGO_FREESTANDING) && !defined(__APPLE__)
    /* The kernel clears it, and wakes its futex, when the thread is gone
       (CLONE_CHILD_CLEARTID). */
    _Atomic uint32_t tid;
    uint32_t pad;
    uint8_t *stack;
    size_t stack_len;
#else
    pthread_t t;
#endif
    ErgoThreadBlock *block;
    void (*fn)(void *);
    void *arg;
} ErgoThread;

/* Starts fn(arg) on a new thread with a block of its own; 0 or a negated
   errno. */
int ergo_thread_start(ErgoThread *t, void (*fn)(void *), void *arg);
/* Waits for the thread's end and gives its block back. */
void ergo_thread_join(ErgoThread *t);

/* ---- The rest ---- */

/* Process entry: the thread-0 block (freestanding: the thread pointer),
   argv and envp. nativelower's _start calls it before main; a hosted
   program need not. */
void ergo_rt_init(int argc, char **argv, char **envp);
const char *ergo_os_env(const char *name);
/* The environment's one reader: the value of the n-byte name by Go's
   rules (an entry's name ends at its first '=', first entry wins, an empty
   name is never set), or NULL; NULL before ergo_rt_init. */
const char *ergo_os_env_n(const uint8_t *name, int64_t n);

uint64_t ergo_os_mono_ns(void);
_Noreturn void ergo_os_abort(void);
void ergo_os_yield(void);

void *ergo_os_alloc(size_t n);
void *ergo_os_calloc(size_t n, size_t size);
void *ergo_os_realloc(void *p, size_t n);
void ergo_os_free(void *p);
/* n bytes at a 64-byte boundary, freed by ergo_os_free; NULL when none. */
void *ergo_os_alloc64(size_t n);
/* The blocks ergo_os_alloc and its kin hold (freestanding: kept out of
   ergo_alloc_stats' live_blocks, the program's count). */
int64_t ergo_os_live_blocks(void);

/* Anonymous private memory: committed on touch (noreserve: no commit
   charge either); NULL when none. */
void *ergo_os_map(size_t len, bool noreserve);
void ergo_os_unmap(void *p, size_t len);
/* Address space no page of which may be touched (PROT_NONE): no commit
   charge, and on Linux outside RLIMIT_DATA, which counts writable private
   mappings only (RLIMIT_AS counts it); NULL when none, and on Darwin,
   whose stacks do not grow (ergo_task_fiber.c). */
void *ergo_os_reserve(size_t len);
/* [p, p+len) becomes readable and writable (rw), or untouchable again;
   0, else a negated errno: -ENOMEM past RLIMIT_DATA. */
int64_t ergo_os_protect(void *p, size_t len, bool rw);
/* The pages of [p, p+len) are dropped; they read as zero again. */
void ergo_os_drop_pages(void *p, size_t len);

/* The CPUs this thread may run on; pins it to the i-th of them (modulo
   their count), true when done. */
uint32_t ergo_os_cpus(void);
bool ergo_os_pin(uint32_t i);

/* Descriptors (negated errno on failure). */
int64_t ergo_os_open_read(const char *path);
int64_t ergo_os_read(int32_t fd, void *p, size_t n);
int64_t ergo_os_write(int32_t fd, const void *p, size_t n);
int64_t ergo_os_close(int32_t fd);
/* A pipe whose ends are close-on-exec and non-blocking. */
int64_t ergo_os_pipe(int32_t fds[2]);

#if defined(__linux__)
/* Linux's open flags (the same on amd64 and arm64), for eventfd. */
enum { ERGO_O_NONBLOCK = 04000, ERGO_O_CLOEXEC = 02000000 };

/* Raw Linux calls the io_uring reactor makes (negated errno on failure). */
int64_t ergo_os_eventfd(uint32_t init, int32_t flags);
/* Sleeps until fd is readable or timeout_ns passed (negative: none). */
int64_t ergo_os_wait_readable(int32_t fd, int64_t timeout_ns);
int64_t ergo_os_uring_setup(uint32_t entries, void *params);
int64_t ergo_os_uring_enter(int32_t fd, uint32_t submit, uint32_t min, uint32_t flags, const void *sig, size_t sigsz);
int64_t ergo_os_uring_register(int32_t fd, uint32_t op, void *arg, uint32_t n);
/* A shared mapping of fd at off (io_uring's rings); NULL when none. */
void *ergo_os_map_fd(size_t len, int32_t fd, int64_t off);
#endif

#ifdef __cplusplus
}
#endif

#endif /* ERGO_OS_H */
