#ifndef ERGO_RT_H
#define ERGO_RT_H

#include <setjmp.h>
#include <stdalign.h>
#include <stdatomic.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

_Static_assert(sizeof(void *) == 8, "Ergo native runtime requires 64-bit pointers");
_Static_assert(sizeof(size_t) == 8, "Ergo native runtime requires 64-bit size_t");
_Static_assert(sizeof(bool) == 1 && _Alignof(bool) == 1, "bool must be 1 byte");
_Static_assert(_Alignof(max_align_t) <= 16, "max_align_t must be <= 16 bytes");

/* Flat C-ABI value contracts */

typedef struct ErgoStr {
    const uint8_t *ptr;
    int64_t len;
} ErgoStr;

_Static_assert(sizeof(ErgoStr) == 16, "ErgoStr must be 16 bytes");
_Static_assert(_Alignof(ErgoStr) == 8, "ErgoStr must be 8-byte aligned");
_Static_assert(offsetof(ErgoStr, ptr) == 0, "ErgoStr.ptr offset");
_Static_assert(offsetof(ErgoStr, len) == 8, "ErgoStr.len offset");

typedef struct ErgoBytes {
    uint8_t *ptr;
    int64_t len;
    int64_t cap;
} ErgoBytes;

_Static_assert(sizeof(ErgoBytes) == 24, "ErgoBytes must be 24 bytes");
_Static_assert(_Alignof(ErgoBytes) == 8, "ErgoBytes must be 8-byte aligned");
_Static_assert(offsetof(ErgoBytes, ptr) == 0, "ErgoBytes.ptr offset");
_Static_assert(offsetof(ErgoBytes, len) == 8, "ErgoBytes.len offset");
_Static_assert(offsetof(ErgoBytes, cap) == 16, "ErgoBytes.cap offset");

typedef struct ErgoSlice {
    void *ptr;
    int64_t len;
    int64_t cap;
} ErgoSlice;

_Static_assert(sizeof(ErgoSlice) == 24, "ErgoSlice must be 24 bytes");
_Static_assert(_Alignof(ErgoSlice) == 8, "ErgoSlice must be 8-byte aligned");
_Static_assert(offsetof(ErgoSlice, ptr) == 0, "ErgoSlice.ptr offset");
_Static_assert(offsetof(ErgoSlice, len) == 8, "ErgoSlice.len offset");
_Static_assert(offsetof(ErgoSlice, cap) == 16, "ErgoSlice.cap offset");

typedef struct ErgoError {
    uint32_t tag;
    uint32_t _pad;
    ErgoStr msg;
} ErgoError;

_Static_assert(sizeof(ErgoError) == 24, "ErgoError must be 24 bytes");
_Static_assert(_Alignof(ErgoError) == 8, "ErgoError must be 8-byte aligned");
_Static_assert(offsetof(ErgoError, tag) == 0, "ErgoError.tag offset");
_Static_assert(offsetof(ErgoError, _pad) == 4, "ErgoError._pad offset");
_Static_assert(offsetof(ErgoError, msg) == 8, "ErgoError.msg offset");

static inline ErgoStr ergo_str_make(const char *ptr, int64_t len) {
    ErgoStr s;
    s.ptr = (const uint8_t *)ptr;
    s.len = len;
    return s;
}

#define ERGO_STR_LIT(lit) ergo_str_make((lit), (int64_t)(sizeof(lit) - 1))

/* System layer: direct system calls, no libc (amd64 and arm64 Linux). Each
   returns the kernel's result, a negated errno on failure. */

enum {
    ERGO_SYS_EINTR = 4,
    ERGO_SYS_EAGAIN = 11
};

int64_t ergo_sys_write(int32_t fd, const void *p, size_t n);
int64_t ergo_sys_read(int32_t fd, void *p, size_t n);
/* Opens path (NUL-terminated) relative to the working folder; flags and mode as open(2). */
int64_t ergo_sys_open(const char *path, int32_t flags, uint32_t mode);
int64_t ergo_sys_close(int32_t fd);
/* Maps len bytes of anonymous, private, read-write memory; NULL on failure. */
void *ergo_sys_mmap(size_t len);
int64_t ergo_sys_munmap(void *p, size_t len);
_Noreturn void ergo_sys_exit(int32_t code);
/* Whether fd is a terminal (TCGETS succeeds). */
bool ergo_sys_is_terminal(int32_t fd);
/* Sleeps while *addr == expected (process-private futex); -ERGO_SYS_EAGAIN when it differs. */
int64_t ergo_sys_futex_wait(_Atomic uint32_t *addr, uint32_t expected);
/* Wakes up to count waiters on addr; returns how many woke. */
int64_t ergo_sys_futex_wake(_Atomic uint32_t *addr, uint32_t count);
/* System call n (ergo_sysno.h) with six arguments. */
int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);
/* ergo_rt_init keeps the process's arguments and environment (and, with no
   libc, sets thread 0's block: ergo_os.h); the readers give them back, 0
   and NULL before it ran (a hosted program need not call it). */
void ergo_rt_init(int argc, char **argv, char **envp);
int ergo_rt_argc(void);
char **ergo_rt_argv(void);
char **ergo_rt_envp(void);

/* Allocator: size classes over 64 KiB chunks carved from mmap'd segments,
   and a mapping of its own for a block above the largest class. A block
   finds its chunk header by masking its address, so ergo_free takes no
   size. Blocks are 16-byte aligned and uninitialized, except a block
   above the largest class: a fresh mapping, zero, which ergo_free takes
   by any address inside its first 64 KiB (the RC header's wide form puts
   its header 16 bytes in). Thread-safe: each
   thread allocates from its own heap (ergo_os.h's thread block), and a
   block another thread frees returns to its owner through its chunk's
   remote list. */

typedef struct ErgoAllocStats {
    uint64_t live_blocks;
    uint64_t live_bytes;
    uint64_t allocs;
    uint64_t frees;
    uint64_t mapped_bytes;
} ErgoAllocStats;

void *ergo_alloc(size_t size);
void ergo_free(void *p);
/* The bytes the block at p can hold: its size class, or its mapping. */
size_t ergo_alloc_usable(const void *p);
ErgoAllocStats ergo_alloc_stats(void);

/* Perceus reference-counting header and unique-reuse */

enum {
    /* The count is atomic. A cell's count is otherwise one thread's: a cell
       another thread may dup or drop (a task's capture on another worker,
       an actor message) must carry it before it crosses, else two threads'
       updates are lost (a leak or a double free; heap_test.c --flags 0).
       The lowering marks a task's captures (ergo_rc_share) and a message
       before they cross (nativeabi scope.ergo "Sharing", actor.ergo
       "Ownership at the boundary"); a runtime built with ERGO_RC_CHECK
       traps on a cell not shared touched by a second fiber while the
       fiber that owns it runs (a task's result moves: no mark). */
    ERGO_RC_FLAG_SHARED = 1u << 0,
    ERGO_RC_FLAG_STATIC = 1u << 1,
    ERGO_RC_FLAG_CAP_SHIFTED = 1u << 2,
    ERGO_RC_FLAG_WIDE = 1u << 3,
    ERGO_RC_FLAGS_MASK = 0x3Fu,
    ERGO_RC_USER_FLAGS_MASK = ERGO_RC_FLAG_SHARED | ERGO_RC_FLAG_STATIC,
    ERGO_RC_CAP_SHIFT = 6u,
    ERGO_RC_CAP_MAX_EXACT = 0x03FFFFFFu,
    ERGO_RC_CAP_PAGE_SHIFT = 12u
};

/* A block allocated with a payload of 4 GiB or more is wide: its flags
   hold ERGO_RC_FLAG_WIDE and no capacity, its payload_size holds
   ERGO_RC_WIDE_SIZE, and the two 64-bit words right before its header
   are its capacity and its size. Every other block is small and has
   neither the flag nor the words. */
#define ERGO_RC_WIDE_SIZE 0xFFFFFFFFu

typedef struct ErgoRCHeader {
    _Atomic uint32_t rc;
    uint32_t flags;
    uint32_t payload_size;
    uint32_t type_tag;
} ErgoRCHeader;

_Static_assert(sizeof(ErgoRCHeader) == 16, "ErgoRCHeader must be 16 bytes");
_Static_assert(_Alignof(ErgoRCHeader) == 4, "ErgoRCHeader must be 4-byte aligned");
_Static_assert(sizeof(ErgoRCHeader) >= _Alignof(max_align_t), "ErgoRCHeader must preserve max_align_t");
_Static_assert((sizeof(ErgoRCHeader) % 16u) == 0, "ErgoRCHeader size must be multiple of 16");
_Static_assert(offsetof(ErgoRCHeader, rc) == 0, "ErgoRCHeader.rc offset");
_Static_assert(offsetof(ErgoRCHeader, flags) == 4, "ErgoRCHeader.flags offset");
_Static_assert(offsetof(ErgoRCHeader, payload_size) == 8, "ErgoRCHeader.payload_size offset");
_Static_assert(offsetof(ErgoRCHeader, type_tag) == 12, "ErgoRCHeader.type_tag offset");

#define ERGO_RC_STATIC_HEADER(sz, tag) { 1u, ERGO_RC_FLAG_STATIC, (uint32_t)(sz), (uint32_t)(tag) }

typedef void (*ErgoDropFn)(void *payload);

void *ergo_rc_alloc(uint64_t payload_size, uint32_t type_tag, uint32_t flags);
/* Marks p's cell shared (atomic counts from now on) and returns 1, or
   returns 0 for NULL, a static cell or one already shared: where a walk
   of a value handed to another thread stops. Only the thread that holds
   the cell unshared calls it, before the hand-over publishes the cell. */
uint32_t ergo_rc_share(void *p);
void *ergo_rc_dup(void *p);
void ergo_rc_drop(void *p, ErgoDropFn drop_fn);
bool ergo_rc_is_unique(const void *p);
uint32_t ergo_rc_count(const void *p);
void *ergo_rc_reuse_or_alloc(void *old_ptr, uint64_t new_size, uint32_t new_type_tag, ErgoDropFn drop_old);

uint32_t ergo_rc_type_tag(const void *p);
uint64_t ergo_rc_payload_size(const void *p);
uint64_t ergo_rc_capacity(const void *p);
uint32_t ergo_rc_flags(const void *p);

/* Scoped O(1) chunked bump arena */

typedef struct ErgoArena ErgoArena;
typedef struct ErgoArenaChunk ErgoArenaChunk;

typedef struct ErgoArenaMark {
    ErgoArenaChunk *chunk;
    size_t offset;
    size_t total_used;
} ErgoArenaMark;

_Static_assert(sizeof(ErgoArenaMark) == 24, "ErgoArenaMark must be 24 bytes");
_Static_assert(_Alignof(ErgoArenaMark) == 8, "ErgoArenaMark must be 8-byte aligned");
_Static_assert(offsetof(ErgoArenaMark, chunk) == 0, "ErgoArenaMark.chunk offset");
_Static_assert(offsetof(ErgoArenaMark, offset) == 8, "ErgoArenaMark.offset offset");
_Static_assert(offsetof(ErgoArenaMark, total_used) == 16, "ErgoArenaMark.total_used offset");

ErgoArena *ergo_arena_create(size_t initial_cap);
void *ergo_arena_alloc(ErgoArena *a, size_t size, size_t align);
ErgoArenaMark ergo_arena_mark(const ErgoArena *a);
void ergo_arena_reset(ErgoArena *a, ErgoArenaMark mark);
void ergo_arena_destroy(ErgoArena *a);
size_t ergo_arena_used(const ErgoArena *a);

/* BEAM/OTP per-actor bounded heap and crash isolation */

typedef enum ErgoStatus {
    ERGO_STATUS_OK = 0,
    ERGO_STATUS_OVER_BYTES = 1,
    ERGO_STATUS_OVER_STEPS = 2,
    ERGO_STATUS_INVALID_ARG = 3,
    ERGO_STATUS_OOM = 4
} ErgoStatus;

typedef enum ErgoDieCode {
    ERGO_DIE_PANIC = 1,
    ERGO_DIE_OVER_BYTES = 2,
    ERGO_DIE_OVER_STEPS = 3
} ErgoDieCode;

typedef struct ErgoActorSlab ErgoActorSlab;

typedef struct ErgoActorHeap {
    ErgoActorSlab *slabs;
    ErgoActorSlab *current;
    size_t limit_bytes;
    size_t used_bytes;
    size_t peak_bytes;
} ErgoActorHeap;

_Static_assert(sizeof(ErgoActorHeap) == 40, "ErgoActorHeap must be 40 bytes");
_Static_assert(_Alignof(ErgoActorHeap) == 8, "ErgoActorHeap must be 8-byte aligned");
_Static_assert(offsetof(ErgoActorHeap, slabs) == 0, "ErgoActorHeap.slabs offset");
_Static_assert(offsetof(ErgoActorHeap, current) == 8, "ErgoActorHeap.current offset");
_Static_assert(offsetof(ErgoActorHeap, limit_bytes) == 16, "ErgoActorHeap.limit_bytes offset");
_Static_assert(offsetof(ErgoActorHeap, used_bytes) == 24, "ErgoActorHeap.used_bytes offset");
_Static_assert(offsetof(ErgoActorHeap, peak_bytes) == 32, "ErgoActorHeap.peak_bytes offset");

typedef struct ErgoActorLimits {
    size_t limit_bytes;
    uint64_t limit_steps;
} ErgoActorLimits;

_Static_assert(sizeof(ErgoActorLimits) == 16, "ErgoActorLimits must be 16 bytes");
_Static_assert(_Alignof(ErgoActorLimits) == 8, "ErgoActorLimits must be 8-byte aligned");
_Static_assert(offsetof(ErgoActorLimits, limit_bytes) == 0, "ErgoActorLimits.limit_bytes offset");
_Static_assert(offsetof(ErgoActorLimits, limit_steps) == 8, "ErgoActorLimits.limit_steps offset");

typedef struct ErgoCrashReport {
    bool panicked;
    uint32_t code;
    const char *msg;
    size_t heap_peak_bytes;
} ErgoCrashReport;

_Static_assert(sizeof(ErgoCrashReport) == 24, "ErgoCrashReport must be 24 bytes");
_Static_assert(_Alignof(ErgoCrashReport) == 8, "ErgoCrashReport must be 8-byte aligned");
_Static_assert(offsetof(ErgoCrashReport, panicked) == 0, "ErgoCrashReport.panicked offset");
_Static_assert(offsetof(ErgoCrashReport, code) == 4, "ErgoCrashReport.code offset");
_Static_assert(offsetof(ErgoCrashReport, msg) == 8, "ErgoCrashReport.msg offset");
_Static_assert(offsetof(ErgoCrashReport, heap_peak_bytes) == 16, "ErgoCrashReport.heap_peak_bytes offset");

typedef void (*ErgoActorFn)(void *arg);

typedef struct ErgoActorContext {
    ErgoActorHeap heap;
    uint64_t limit_steps;
    uint64_t steps_used;
    char *msg_buf;
    size_t msg_buf_cap;
    struct ErgoActorContext *prev;
    jmp_buf jmp;
    uint32_t die_code;
    bool panicked;
    bool active;
} ErgoActorContext;

void ergo_actor_heap_init(ErgoActorHeap *h, size_t limit_bytes);
void *ergo_actor_heap_alloc(ErgoActorHeap *h, size_t size, size_t align, ErgoStatus *out_status);
void ergo_actor_heap_destroy(ErgoActorHeap *h);

ErgoCrashReport ergo_actor_run_isolated(
    ErgoActorFn fn,
    void *arg,
    ErgoActorLimits limits,
    char *msg_buf,
    size_t msg_buf_cap
);

void ergo_actor_step(uint32_t cost);
void *ergo_actor_alloc(size_t size, size_t align);
ErgoActorHeap *ergo_actor_current_heap(void);
uint64_t ergo_actor_steps_used(void);

_Noreturn void ergo_die(uint32_t code, ErgoStr msg);

/* Writes n bytes at p to fd, retrying EINTR and short writes; returns the bytes written, -1 on a first-write error. */
int64_t ergo_write(int32_t fd, const uint8_t *p, int64_t n);

/* Profile (std profile's C half, NB-PROFILER): the counter tree a measuring
   process hands the program in ERGO_PERF_FDS ("instructions=3,cache-misses=4",
   descriptors opened disabled, inherited and enabled at exec, read format
   value, time enabled, time running) and the regions the program measures,
   written in internal/stage's regions format (each record with its parent)
   to ERGO_STAGE_REGIONS at the end of each outermost region. Off (no tree)
   a region costs one branch. The sampler is the recorder's: it samples the
   program from outside (runtime/v1/profile), so nothing here samples. One
   thread profiles. */

typedef struct ErgoProfileReading {
    uint64_t instructions;
    uint64_t cache_misses;
} ErgoProfileReading;

enum {
    ERGO_PROFILE_OK = 0,
    ERGO_PROFILE_OFF = -1,       /* no counter tree, or it could not be read */
    ERGO_PROFILE_NO_COUNTER = -2 /* never enabled, or multiplexed: the count is short */
};

/* Reads ERGO_PERF_FDS and ERGO_STAGE_REGIONS from envp (NULL-terminated);
   returns whether the profiler is on. */
bool ergo_profile_init(char *const *envp);
bool ergo_profile_on(void);
/* The counter tree's counts now: ERGO_PROFILE_OK, or why not. */
int32_t ergo_profile_read(ErgoProfileReading *out);
/* Begins the region name (copied); its span index, -1 when off. */
int32_t ergo_profile_begin(ErgoStr name);
/* Ends span, the innermost open one; at an outermost end the regions file is rewritten. */
void ergo_profile_end(int32_t span);
/* The spans in the regions format into buf (cap bytes); the length the whole text needs. */
size_t ergo_profile_text(uint8_t *buf, size_t cap);
/* Forgets every span and the tree (a test's reset). */
void ergo_profile_reset(void);

/* std io's Print (runtime/v1 IOPrint): text p of n bytes on standard output, errors ignored as Go's writeStdout ignores them; held in a buffer unless standard output is a terminal (ergo_io.c). An extern of compiler/nativert's table (Externs). */
void ergo_io_print(const uint8_t *p, int64_t n);

/* std io's IsTerminal (runtime/v1 IOIsTerminal): whether standard output is a terminal, 1 or 0 in a whole word. Not in Externs: an ExternsFile row names it (the oracle's extern-row). */
int64_t ergo_io_is_terminal(void);

/* std io's Stdin IsTerminal (runtime/v1 IOStdinIsTerminal), as ergo_io_is_terminal for standard input. Not in Externs: a row names it (the oracle's hostRows). */
int64_t ergo_io_stdin_is_terminal(void);

/* The size at which held standard output reaches the host: runtime/v1's stdoutChunk. */
#define ERGO_STDOUT_CHUNK 4096

/* Writes what standard output holds to the host: the program's exit runs it. */
void ergo_stdout_flush(void);

/* Whether held standard output reached the host in more writes than its bytes' chunks and the flush points before other writes: the counted cost a leak check's executable reports (nativelower's WriteStatus). */
int64_t ergo_stdout_over_budget(void);

/* Thread-local current isolated actor context (internal linkage hook between actor and die) */
ErgoActorContext *ergo_actor_tls_get(void);

#ifdef __cplusplus
}
#endif

#endif /* ERGO_RT_H */
