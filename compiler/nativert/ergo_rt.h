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

/* ERGO_TSAN: built under ThreadSanitizer. GCC names it by macro; clang
   (macOS's cc) by __has_feature, and some clang releases define no
   __SANITIZE_THREAD__: without this the macOS TSan build told TSan of no
   fiber switch, so every fiber ran on its worker's TSan state and that
   shadow stack overflowed (NB-5A r6). fiber.h and ergo_rc.c read it. */
#if defined(__SANITIZE_THREAD__)
#define ERGO_TSAN 1
#endif
#if defined(__has_feature)
#if __has_feature(thread_sanitizer) && !defined(ERGO_TSAN)
#define ERGO_TSAN 1
#endif
#endif
/* The Makefile's TSan targets say so: a build that asks for TSan and is
   not seen as one stops here, not as a crash inside TSan. */
#if defined(ERGO_WANT_TSAN) && !defined(ERGO_TSAN)
#error "built with -fsanitize=thread, but ergo_rt.h does not see TSan"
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

/* A slice's block (an ErgoBytes' too) may hold fewer values than its cap (a sub-slice keeps
   cap - i but copies only its j - i values: ergo_slice_sub), so a write
   in place past len asks ergo_slice_room, never cap alone. */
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
/* Gives the pages of [p, p+len) back to the system and keeps the mapping
   (madvise: MADV_DONTNEED on Linux, MADV_FREE on macOS); p and len are
   page-aligned. 0 or a negated errno. */
int64_t ergo_sys_give_pages(void *p, size_t len);
/* Reserves len bytes as ergo_sys_mmap does, with no commit charge
   (MAP_NORESERVE): pages commit as they are touched; NULL on failure. */
void *ergo_sys_mmap_reserve(size_t len);
/* The soft limit of resource (RLIMIT_STACK 3, RLIMIT_AS 9); all ones
   when unlimited or unreadable. */
uint64_t ergo_sys_rlimit(int32_t resource);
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
/* Std pace's reading (runtime/v1 PaceReading): the free bytes the calling
   thread's heap holds, its spare chunks whose pages it has not given back
   and the blocks other threads freed into its chunks and it has not yet
   taken back (docs/spec/stdlib.md, Pacing on the native runtime 3). */
int64_t ergo_alloc_reading(void);
/* Std pace's give-back (runtime/v1 PaceGiveBack): the calling thread takes
   back what other threads freed into its chunks, then gives the pages of
   every spare chunk back to the system; the chunks stay on its spare list,
   so a later allocation reuses them with no new mapping. The reading is 0
   after it while no other thread frees into this one's chunks. */
void ergo_alloc_give_back(void);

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
/* ergo_rc_drop in two halves, for a caller that walks the payload itself:
   ergo_rc_release drops one reference and says it was the last (never for
   NULL or a static cell); then the caller drops what the payload holds
   and frees the cell with ergo_rc_free. */
bool ergo_rc_release(void *p);
void ergo_rc_free(void *p);
bool ergo_rc_is_unique(const void *p);
uint32_t ergo_rc_count(const void *p);
void *ergo_rc_reuse_or_alloc(void *old_ptr, uint64_t new_size, uint32_t new_type_tag, ErgoDropFn drop_old);

uint32_t ergo_rc_type_tag(const void *p);
uint64_t ergo_rc_payload_size(const void *p);
uint64_t ergo_rc_capacity(const void *p);
uint32_t ergo_rc_flags(const void *p);

/* Type descriptors (NB2-RT): one read-only record per type, emitted by
   the compiler as a weak symbol named after the type's identity, so the
   same type in two objects links to one address. A value's counted words
   are listed by byte offset in refs; the runtime drops, dups and shares a
   value by walking them. hash and equal are NULL for a type compared by
   its bytes (no counted word and no padding the compiler leaves
   unwritten): ergo_desc_hash and ergo_desc_equal then read its size
   bytes. methods is the interface method table, or NULL. */

typedef struct ErgoTypeDesc ErgoTypeDesc;

enum {
    /* A cell of plain bytes (a string's data, a []int's block). */
    ERGO_REF_CELL = 0,
    /* A cell of elements of type elem (a []string's, a []Rec's block);
       its slots past any slice's length are zero. */
    ERGO_REF_ELEMS = 1,
    /* An interface: the word at offset is the descriptor of the boxed
       value's type (NULL for a nil interface), the next word its box, a
       cell whose payload is one value of that type. */
    ERGO_REF_IFACE = 2,
    /* A map (ErgoMap). */
    ERGO_REF_MAP = 3,
    /* A tagged union variant: byte at offset is the uint8 tag; when it
       equals (kind >> 8) & 0xff, the variant payload at offset +
       ((kind >> 16) & 0xff) is walked with descriptor elem. Low 8 bits
       of kind hold ERGO_REF_UNION. */
    ERGO_REF_UNION = 4,
    /* A handle (sync.Ref, a queue: ergo_ref.c, ergo_queue.c): a shared
       cell whose payload starts with the drop routine of what it holds
       (ergo_handle_drop). */
    ERGO_REF_HANDLE = 5,
    /* A closure cell (compiler/nb2/emit/call.ergo: cloThunk, cloBoxed,
       cloDesc, cloCaps): word 2 holds the captures' ErgoTypeDesc* (NULL
       when no capture is counted), bytes 24+ hold the captures tuple
       (ergo_closure_drop, ergo_closure_share). */
    ERGO_REF_CLOSURE = 6
};

typedef struct ErgoTypeRef {
    uint32_t offset;
    uint32_t kind;
    const ErgoTypeDesc *elem;
} ErgoTypeRef;

_Static_assert(sizeof(ErgoTypeRef) == 16, "ErgoTypeRef must be 16 bytes");
_Static_assert(offsetof(ErgoTypeRef, offset) == 0, "ErgoTypeRef.offset offset");
_Static_assert(offsetof(ErgoTypeRef, kind) == 4, "ErgoTypeRef.kind offset");
_Static_assert(offsetof(ErgoTypeRef, elem) == 8, "ErgoTypeRef.elem offset");

typedef uint64_t (*ErgoHashFn)(const void *v, uint64_t seed);
typedef bool (*ErgoEqualFn)(const void *a, const void *b);

enum {
    /* The value is a config.Redacted secret: no descriptor-driven
       printer or formatter may render its payload; it writes
       ERGO_REDACTED_TEXT ("<redacted>"). */
    ERGO_DESC_FLAG_REDACTED = 1u << 0
};

#define ERGO_REDACTED_TEXT "<redacted>"

struct ErgoTypeDesc {
    uint64_t id;
    uint32_t size;
    uint32_t align;
    uint32_t nrefs;
    uint32_t flags;
    const ErgoTypeRef *refs;
    ErgoHashFn hash;
    ErgoEqualFn equal;
    const void *const *methods;
};

_Static_assert(sizeof(ErgoTypeDesc) == 56, "ErgoTypeDesc must be 56 bytes");
_Static_assert(offsetof(ErgoTypeDesc, id) == 0, "ErgoTypeDesc.id offset");
_Static_assert(offsetof(ErgoTypeDesc, size) == 8, "ErgoTypeDesc.size offset");
_Static_assert(offsetof(ErgoTypeDesc, align) == 12, "ErgoTypeDesc.align offset");
_Static_assert(offsetof(ErgoTypeDesc, nrefs) == 16, "ErgoTypeDesc.nrefs offset");
_Static_assert(offsetof(ErgoTypeDesc, flags) == 20, "ErgoTypeDesc.flags offset");
_Static_assert(offsetof(ErgoTypeDesc, refs) == 24, "ErgoTypeDesc.refs offset");
_Static_assert(offsetof(ErgoTypeDesc, hash) == 32, "ErgoTypeDesc.hash offset");
_Static_assert(offsetof(ErgoTypeDesc, equal) == 40, "ErgoTypeDesc.equal offset");
_Static_assert(offsetof(ErgoTypeDesc, methods) == 48, "ErgoTypeDesc.methods offset");

/* The descriptors of the types the runtime itself names. */
extern const ErgoTypeDesc ergo_desc_int64;
extern const ErgoTypeDesc ergo_desc_uint8;
extern const ErgoTypeDesc ergo_desc_bool;
extern const ErgoTypeDesc ergo_desc_float64;
extern const ErgoTypeDesc ergo_desc_float32;
extern const ErgoTypeDesc ergo_desc_string;

/* Drops, dups and shares the counted words of the value at v of type d
   (the value itself is not a cell: it lives in a frame, a block or a
   box). ergo_desc_share returns 1 when it marked any cell shared. */
void ergo_desc_drop(const ErgoTypeDesc *d, void *v);
void ergo_desc_dup(const ErgoTypeDesc *d, void *v);
uint32_t ergo_desc_share(const ErgoTypeDesc *d, void *v);
uint64_t ergo_desc_hash(const ErgoTypeDesc *d, const void *v, uint64_t seed);
bool ergo_desc_equal(const ErgoTypeDesc *d, const void *a, const void *b);

/* ui.GroupArgs (ergo_slots.c): the columnar typed-slot handle. Slots
   are sequential 0-based ids with LIFO reuse; Put borrows its value (the
   handle dups what it keeps) and returns the slot id, Same compares in
   place, Set overwrites in place or across types, Has tests the slot's
   type, At gives a dup'd copy or zeroes out on mismatch, Free releases
   a slot, Held counts the live slots and DropPayload is the handle
   cell's drop. A handle is single-task. */
void *ergo_slots_new(void);
int64_t ergo_slots_put(void *h, const ErgoTypeDesc *desc, const void *v);
bool ergo_slots_same(void *h, const ErgoTypeDesc *desc, int64_t slot, const void *v);
void ergo_slots_set(void *h, const ErgoTypeDesc *desc, int64_t slot, const void *v);
bool ergo_slots_has(void *h, const ErgoTypeDesc *desc, int64_t slot);
void ergo_slots_at(void *out, void *h, const ErgoTypeDesc *desc, int64_t slot);
void ergo_slots_free(void *h, int64_t slot);
int64_t ergo_slots_held(void *h);
void ergo_slots_drop_payload(void *h);

/* ui's step trace (ergo_slots.c): ergo_ui_traced reports whether
   ERGO_TRACE is set (read once); ergo_ui_trace_step writes one JSONL
   step line to it when traced. */
bool ergo_ui_traced(void);
void ergo_ui_trace_step(ErgoStr line);

/* sync.Ref[T] (ergo_ref.c): a shared cell of one T, known by its
   descriptor. T crosses by address: init and v are borrowed (the cell
   dups what it keeps), Get's out is the caller's (dup'd). Update and
   Modify call the closure f under the lock (ergo_call_closure1), giving
   it the held value and keeping f's result; Modify's f gives a pair
   (R, T) of pair_size bytes, T at byte t_off, and Modify gives R (r_size
   bytes) at out. A poisoned cell (a defect in f) raises a defect on every
   operation. */
void *ergo_ref_new(const ErgoTypeDesc *desc, const void *init);
void ergo_ref_get(void *out, void *ref);
void ergo_ref_set(void *ref, const void *v);
void ergo_ref_update(void *ref, void *clo);
void ergo_ref_modify(void *out, void *ref, void *clo, uint64_t r_size, uint64_t t_off, uint64_t pair_size);
void ergo_ref_drop_payload(void *ref);

/* std/atomic's Int64 and Bool (ergo_atomic.c): shared cells of one scalar,
   sequentially consistent as Go's sync/atomic. Each copy of a handle names
   the same cell. New gives the handle; Add gives the sum it made; Swap the
   value it replaced; CompareAndSwap whether it replaced old with v. */
void *ergo_atomic_new_int64(int64_t v);
int64_t ergo_atomic_int64_load(void *h);
void ergo_atomic_int64_store(void *h, int64_t v);
int64_t ergo_atomic_int64_add(void *h, int64_t d);
int64_t ergo_atomic_int64_swap(void *h, int64_t v);
bool ergo_atomic_int64_compare_and_swap(void *h, int64_t old, int64_t v);
void *ergo_atomic_new_bool(bool v);
bool ergo_atomic_bool_load(void *h);
void ergo_atomic_bool_store(void *h, bool v);
bool ergo_atomic_bool_swap(void *h, bool v);
bool ergo_atomic_bool_compare_and_swap(void *h, bool old, bool v);

/* std/queue's Queue[T] (ergo_queue.c): a shared cell of up to cap values
   of T. A value going in is borrowed (the cell dups it); one coming out
   moves to the caller. Failures are status words: push 0 in / 1 Closed;
   offer 0 / 1 Closed / 2 Full; pop and poll write the pair (int, T) at
   out, the status at byte 0 (pop 0 a value / 1 Closed; poll 0 / 1 none)
   and T at t_off (zero when none); slide likewise with 0 none evicted /
   1 the evicted T / 2 Closed. drain ends the queue and gives its values.
   Push on a full queue and Pop on an open, empty one are defects while
   one task runs (an interim limit). */
void *ergo_queue_new(const ErgoTypeDesc *desc, int64_t cap);
int64_t ergo_queue_push(void *h, const void *v);
int64_t ergo_queue_offer(void *h, const void *v);
void ergo_queue_pop(void *out, void *h, uint64_t t_off);
void ergo_queue_pop_or(void *out, void *h, uint64_t t_off, int64_t (*fired)(void *ctx), void *ctx);
void ergo_queue_poll(void *out, void *h, uint64_t t_off);
void ergo_queue_slide(void *out, void *h, const void *v, uint64_t t_off);
void ergo_queue_end(void *h);
int64_t ergo_queue_cap(void *h);

/* ergo_timeline.c: time.Manual's Timeline (touched for CORE: handles from
   rows). new gives the handle; read writes the Reading {Sec, Nsec, Mono}
   at out, three int64s; wait, advance and sleepers are Wait, Advance and
   Sleepers on the single-task runtime (touched for CALL). */
void *ergo_timeline_new(int64_t sec, int64_t nsec);
void ergo_timeline_read(int64_t *out, void *h);
void ergo_timeline_wait(void *h, int64_t d);
void ergo_timeline_advance(void *h, int64_t d);
int64_t ergo_timeline_sleepers(void *h);

/* ergo_mapped.c: std/fs's Mapped (touched for CORE: handles from rows). */
void *ergo_mapped_new(const uint8_t *p, int64_t n);
ErgoStr ergo_mapped_text(void *h);
int64_t ergo_mapped_size(void *h);
ErgoStr ergo_mapped_physical_path(void *h);
void ergo_mapped_close(void *h);
ErgoStr ergo_mapped_clone(const uint8_t *p, int64_t n);
void ergo_mapped_drop_payload(void *h);
void *ergo_mapped_of(const uint8_t *p, int64_t n, int64_t dev, int64_t ino, const uint8_t *pp, int64_t pn);

/* ergo_mapped.c: anonymous shared memory (memfd_create, ftruncate,
   MAP_SHARED, read-write). The handle owns the descriptor and mapping;
   Close unmaps and closes it once, and the cell's drop closes one Close
   did not. Resize, Write and Read give 0 on success and a negated errno on
   failure; Fd a close-on-exec descriptor; Create the handle or NULL.
   WriteBGRA copies a cols x rows RGBA rectangle from src (rows src_stride
   bytes apart) into the shared mapping at pixel (x, y) with rows
   dst_stride bytes apart, swapping each pixel [R,G,B,A] to [B,G,R,A] in
   place. */
void *ergo_shm_create(int64_t size);
int64_t ergo_shm_resize(void *h, int64_t size);
int64_t ergo_shm_fd(void *h);
int64_t ergo_shm_write(void *h, int64_t off, const uint8_t *p, int64_t n);
int64_t ergo_shm_write_bgra(void *h, int64_t x, int64_t y, int64_t cols, int64_t rows, const uint8_t *src, int64_t src_stride, int64_t dst_stride);
int64_t ergo_shm_read(void *h, int64_t off, uint8_t *p, int64_t n);
void ergo_shm_close(void *h);

/* ergo_tokens.c: the prelude's AlarmClock and TestDirectory (touched for
   CORE: handles from rows). */
void ergo_alarms_drop_payload(void *h);
void *ergo_alarms_host(void);
void *ergo_timeline_alarms(void *tl);
int64_t ergo_alarms_now(void *h);
void *ergo_vtimeline_new(int64_t sec, int64_t nsec);
void ergo_deadline_drop_payload(void *h);
void *ergo_deadline_new(void *alarms);
void ergo_deadline_arm(void *h, int64_t d);
int64_t ergo_deadline_armed(void *h);
void ergo_deadline_stop(void *h);
int64_t ergo_deadline_take_fired(void *h);
void ergo_deadline_pop(void *out, void *h, void *q, uint64_t t_off);
void ergo_machine_firing_on(void);
void ergo_machine_firing_off(void);
int64_t ergo_machine_firing_now(void);
int64_t ergo_qended(void *h);
void ergo_testdir_drop_payload(void *h);
ErgoStr ergo_testdir_name(void *h);
/* std/task's Alarm (ergo_tokens.c): StopAfter's cell on a token; cancel
   is 1 iff it was still armed. settle fires the armed alarms on timeline
   tl (NULL: the host's timers) due by now, in arming order (how many);
   next is the earliest fire of those still armed (0: none). */
void ergo_task_alarm_drop_payload(void *h);
void *ergo_task_alarm_arm(void *alarms, void *task, int64_t d);
int64_t ergo_task_alarm_cancel(void *h);
int64_t ergo_task_alarm_settle(void *tl, int64_t now);
int ergo_task_alarm_next(void *tl, int64_t *at);
void ergo_timeline_alarm_armed(void *tl);
void ergo_timeline_alarm_left(void *tl);
void ergo_task_alarm_settle_ended(void);
int64_t ergo_queue_len(void *h);
void ergo_queue_drain(ErgoSlice *out, void *h);
void ergo_queue_drop_payload(void *h);

/* The native test runner's TestDirectory of a case's folder (ergo_tokens.c). */
void *ergo_testdir_open(ErgoStr path);

/* std/config's Redacted[T]: a sync.Ref cell nothing writes after new. */
void *ergo_redacted_new(const ErgoTypeDesc *desc, const void *v);
void ergo_redacted_reveal(void *out, void *h);

/* Drops one reference to the handle cell h (a sync.Ref, a queue): every
   handle's payload starts with the ErgoDropFn of what it holds. */
void ergo_handle_drop(void *h);

/* Drops one reference to the closure cell clo: when the count hits zero,
   drops its captures (at byte 24) by the descriptor in word 2 when
   non-NULL, then frees the cell. */
void ergo_closure_drop(void *clo);

/* Marks the closure cell clo shared and, when it was not yet and word 2
   holds a captures descriptor, marks its captures shared too. */
uint32_t ergo_closure_share(void *clo);

/* Calls the Ergo closure clo (a cell compiler/nb2/emit makes, of at most
   one own parameter) on the argument at arg (none: unused), writing its
   value or failure at out, through the cell's boxed entry (word 1): the
   failure tag, 0 for the value, i+1 for failure i. The argument is taken
   over by the closure. ergo_call_closure1 is it for a closure that cannot
   fail. */
int64_t ergo_call_closure(void *clo, const void *arg, void *out);
void ergo_call_closure1(void *clo, const void *arg, void *out);

/* std/tasks on the single-task runtime (ergo_task.c): a member runs
   inline where Go starts it. A Set's policy is kind: FailFast 0,
   LogFailures 1, Restart 2 (no decide here: a defect ends it as
   FailFast's). It keeps its first member failure (of descriptor fail): go
   is 0 run, 1 Closed; wait writes the pair (int, E) at out: 0 and E's
   words zero, or 1 and the failure at e_off, and raises a member's
   defect the Set kept. transform
   writes (int, []B, E) at out: 0 and the slice at s_off, or f's failure
   tag and the failure (fail_size bytes) at e_off. A failure is kept as
   E: when E is a union (poff, its payload offset, >= 0) its tag is byte
   i of tags for the closure's failure i + 1, its payload the failure;
   else (poff -1) E is the closure's one failure. */
void *ergo_set_new(const ErgoTypeDesc *fail, int64_t kind, int64_t poff);
int64_t ergo_set_go(void *h, void *body, uint64_t tags);
/* The parts of a Set's Go (ergo_task.c): the zeroed buffer a member's
   value or failure is written in, and the record of the member's end
   (its closure tag; the buffer is freed), which closes admission at a
   failure and keeps the first; whether the Set is closed; the word of
   its members running on a fiber and of the fibers waiting for none
   (ergo_task_fiber.c). ergo_set_len is that count. */
uint8_t *ergo_set_member_buf(void *h);
void ergo_set_member_end(void *h, uint8_t *buf, int64_t tag, uint64_t tags);
int32_t ergo_set_closed(void *h);
int64_t *ergo_set_running_word(void *h);
void **ergo_set_waiters_word(void *h);
/* The head word of the Set's member fibers still running (ergo_task_fiber.c's
   SetRun list), which a member whose end closed the Set stops. */
void **ergo_set_members_word(void *h);
/* A Set's member on its own fiber (ergo_task_fiber.c): spawn is Go's twin
   (1 Closed, 0 started), inline when no scheduler runs; join parks until
   no member runs, after which ergo_set_wait reads the Set as Go's. */
int64_t ergo_set_spawn(void *h, void *body, uint64_t tags);
void ergo_set_join(void *h);
/* Parks until every task and Set member started on a fiber has ended
   (nothing outside the scheduler): a counted program's Main calls it
   before it drops its globals and counts the blocks still live, as
   tasks nothing joined may still run (INTERIM, until an owner's return
   stops its unconsumed tasks). */
void ergo_task_drain(void);
/* A Set member fiber's entry; its argument's first word is its exit
   stack. */
void ergo_set_fiber_main(void *arg);
void ergo_set_wait(void *out, void *h, uint64_t e_off);
void ergo_set_stop(void *h);
int64_t ergo_set_len(void *h);
void ergo_set_drop_payload(void *h);
/* std/task's Task (ergo_task.c): Go runs body inline and keeps its end;
   exit writes (int, E) at out: 0 done (E's words zero), 1 and the
   failure at e_off, or a status a fiber ended with (3 Stopped, 4
   OverSteps, set by ergo_task_set_status) with E's words zero; a task
   that defected raises its defect in the caller (Wait's re-raise);
   value moves the value (of descriptor t) out. */
void *ergo_task_go(void *body, const ErgoTypeDesc *t, const ErgoTypeDesc *e, uint64_t tags, int64_t poff);
void ergo_task_exit(void *out, void *h, uint64_t e_off);
void ergo_task_value(void *out, void *h);
void ergo_task_drop_payload(void *h);
/* std/task's LimitSteps on the running task: a step budget of n more
   unmasked reductions from this call (a nonpositive n, or one outside a
   fiber and an active actor context, does nothing). */
void ergo_task_limit_steps(int64_t n);
/* Marks a task whose fiber ended with that status instead of its body's
   tag: exitOf reports status and drops nothing uninitialized. */
void ergo_task_set_status(void *h, int64_t status);
/* Ends the task Defected with cell (owned; an exit action's defect while
   a joiner unwound the task's fiber), over any status it had. */
void ergo_task_set_defect(void *h, void *cell);
/* The parts of Go (ergo_task.c): the cell of a task of value t and
   failure e, the body run into it (its tag and value or failure), and the
   cell's fiber word, which a task on a fiber holds until it is joined. */
void *ergo_task_cell(const ErgoTypeDesc *t, const ErgoTypeDesc *e);
void ergo_task_run(void *h, void *body, uint64_t tags, int64_t poff);
void **ergo_task_fiber_word(void *h);
/* A task on its own fiber (ergo_task_fiber.c, over the M:N scheduler):
   spawn is Go's twin that runs body on a pooled fiber, inline when no
   scheduler runs (outside ergo_sched_run); join waits for its end, after
   which ergo_task_exit and ergo_task_value read the cell as Go's. Join
   is idempotent; a task that ran past its stack ends the run as Go's
   goroutine does (ergo_stack_overflow). */
void *ergo_task_spawn(void *body, const ErgoTypeDesc *t, const ErgoTypeDesc *e, uint64_t tags, int64_t poff);
void ergo_task_join(void *h);
/* Task.Stop and Close: stops the task's fiber unless it has ended (it
   sees the stop at its next interruption point; a parked one is woken
   with it), then joins it, so it returns after the task's exit actions;
   a task that stops itself is stopped, not joined. The Set's: after
   ergo_set_stop, ergo_set_stop_members stops every member still on its
   fiber, and ergo_set_join waits for them (ergo_task_fiber.c). */
void ergo_task_stop_join(void *h);
void ergo_set_stop_members(void *h);
/* A task fiber's entry; its argument's first word is its exit stack. */
void ergo_task_fiber_main(void *arg);
/* A frame-exit stack (ergo_task.c): Main's, or a task fiber's own. It
   is the running task's record, so it also holds the task's context
   chain head (ergo_task_ctx_get). */
struct ErgoExitBoundary;
/* Inline exit-stack slots in ErgoExits before spilling to the heap: covers
   shallow sync.Ref guards and nested scopes without allocating on enter/leave. */
#define ERGO_EXITS_INLINE 8u
typedef struct ErgoExits {
    void **stack;
    uint64_t len;
    uint64_t cap;
    int64_t in_action;
    void *ctx_head;
    /* The innermost open defect boundary of this fiber (ergo_task.c's
       ErgoExitBoundary: a task's run, a Set member's run, or one exit
       action), NULL outside every one (Main's top). */
    struct ErgoExitBoundary *boundary;
    /* Why this fiber unwinds: 0 it does not, 1 a defect, 2 a stop. */
    int64_t unwinding;
    /* Inline backing used while stack == NULL (entries [0..len)). */
    void *inline_buf[ERGO_EXITS_INLINE];
} ErgoExits;
/* The context-value chain's head of the running task (ergo_task.c): a
   word per task, never one per process, so tasks running at once each
   read the chain their own pushes made, as each Go goroutine reads the
   context.Context it was handed. A task starts with the head its spawner
   had at ergo_task_go or ergo_task_spawn; what it sets after is its own
   and never reaches its spawner or its siblings. Main, and a fiber that
   is no task's, share the root word. The head is NULL or a shared handle
   cell (ergo_handle_drop): get borrows it; set holds a reference to the
   new head and drops the one to the old; a task's cell holds one to the
   head it starts with until it runs, and its run drops the one it ends
   with. */
void *ergo_task_ctx_get(void);
void ergo_task_ctx_set(void *head);
/* scope.OnExit on the single-task runtime (ergo_task.c): enter opens the
   calling frame's segment of the exit stack, on_exit puts the closure
   action on the innermost segment (holding a reference of its own), and
   leave runs the segment's actions, last registered first, and closes it.
   unwind runs every open segment's actions, innermost first.
   Each action runs masked (I2) under a defect boundary of its own, so a
   defect inside one ends only that action: it joins the fiber's first
   defect (DefectCount and CauseCount grow) and the remaining actions run.
   ergo_exit_defect is every panic's end: the text (n bytes, copied at
   once into a heap ErgoDefectCell, so a stack buffer serves) is raised
   on the running fiber: the actions pending inside its innermost
   boundary run, innermost first, and the fiber resumes at that boundary
   (a task's or Set member's run, which then ends Defected). Outside every
   boundary (Main's top), held standard output is written, then the
   report of the FIRST defect (one an exit action raised ends
   " (in an exit action)", as the Go route's), and exit status 2.
   ergo_exit_unwinding is whether the running fiber unwinds. */
void ergo_exit_enter(void);
void ergo_on_exit(void *body);
void ergo_exit_leave(void);
void ergo_exit_unwind(void);
/* Unwinds x's actions, innermost first, on the running fiber: a task
   fiber's stack whose fiber ended without running its own unwind
   (ergo_task_join on OverSteps). It answers the first defect an action
   raised (an owned ErgoDefectCell), or NULL. */
void *ergo_exit_unwind_of(ErgoExits *x);
_Noreturn void ergo_exit_defect(const uint8_t *text, int64_t n);
int ergo_exit_unwinding(void);
/* ergo_raise_recorded_defect raises an owned ErgoDefectCell as
   ergo_exit_defect raises its text (a joined task's or Set's defect
   raised again in its joiner). ergo_die_raise is `die payload`: the text,
   and a deep-shared copy of payload (of descriptor desc, nominal type
   key type_key: "pkg.Name") the cell keeps for DefectHas and DefectAs,
   and the die site at ("file:line:col", at_len bytes) its Position reads.
   ergo_unwind_stop unwinds the running fiber for its unmasked stop (I1)
   to its innermost boundary, which ends Stopped; it returns when no stop
   is pending or no boundary is open. */
_Noreturn void ergo_raise_recorded_defect(void *cell);
_Noreturn void ergo_die_raise(const uint8_t *text, int64_t n, const ErgoTypeDesc *desc, const void *payload, const uint8_t *type_key, int64_t type_key_len, const uint8_t *at, int64_t at_len);
void ergo_unwind_stop(void);
/* std/task's contained defect (ergo_task.c). exit_contained is ExitOf's
   and OutcomeOf's read of a joined task: ergo_task_exit's pair, with a
   defect given as status 2 (Defected) and not raised; ergo_task_exit
   (Wait) raises it in the joiner. A defect no join observed is raised
   when the task's last reference drops (an unconsumed task's release).
   ergo_task_defect answers the Defect handle of OutcomeOf's Crashed and
   TaskDefect (a shared handle cell under ergo_handle_drop holding a
   reference to the task's defect cell, the caller's) or NULL;
   ergo_defect_drop drops one. ergo_defect_has is DefectHas[P]: 1
   when the cell's die payload is of nominal type key (or, with no key,
   of descriptor desc); ergo_defect_as is DefectAs[P]: that payload
   copied at out (its counted words dup'd, the caller's) and 1, else out
   zeroed and 0. ergo_defect_count is the cell's DefectCount (the first
   defect and every one joined to it). Defect's other reads, as
   runtime/v1's Defect gives them: ergo_defect_text is Text, the first
   defect's report without "panic: " and its last newline (a fresh string,
   the caller's, made as ergo_testdir_name makes one); ergo_defect_position
   is Position, the die site ergo_die_raise recorded, "" for a foreign
   defect; ergo_defect_occurrence is Occurrence, the first defect's id from
   the runtime's one monotonic counter; ergo_defect_cause_count is
   CauseCount, every reason joined into the first. */
void ergo_task_exit_contained(void *out, void *h, uint64_t e_off);
void *ergo_task_defect(void *h);
void ergo_defect_drop(void *cell);
int64_t ergo_defect_has(void *cell, const ErgoTypeDesc *desc, const uint8_t *key, int64_t key_len);
int64_t ergo_defect_as(void *out, void *cell, const ErgoTypeDesc *desc, const uint8_t *key, int64_t key_len);
int64_t ergo_defect_count(void *cell);
ErgoStr ergo_defect_text(void *d);
ErgoStr ergo_defect_position(void *d);
int64_t ergo_defect_occurrence(void *d);
int64_t ergo_defect_cause_count(void *d);
/* A failed assert (compiler/nb2/fromcheck assertStmt): the run ends as the
   Go route's panic of its assertion does, "panic: " and the report text
   (msg, n bytes: "assert failed at FILE:LINE:COL: SOURCE", with
   ": left L, right R" for a shown comparison) on standard error after the
   pending exit actions and held output, exit status 2 (ergo_exit_defect). */
_Noreturn void ergo_assert_failed(const uint8_t *msg, int64_t n);
/* Main's stack (NB2-MAIN-STACK, ergo_stack.c). The running thread
   block's sched.stack_limit (ERGO_TB_FIELD) is the lowest stack address
   an Ergo frame may reach: every comparing function's prologue compares
   sp minus its use against it and below it calls ergo_stack_overflow.
   ergo_stack_start maps Main's stack and sets Main's limit there; it
   answers the stack's top, or NULL when Main stays on the kernel's stack
   (the limit then from RLIMIT_STACK). */
void *ergo_stack_start(void);
/* The bytes a stack's limit keeps above its low end (ergo_stack.c's
   STACK_MARGIN): Main's, and every task fiber's under ergo_main_on_fiber. */
#define ERGO_STACK_MARGIN (64u << 10)
/* The C main of a program that spawns a task (nb2 emit's mainOnStack):
   body (the entry) runs on argc as the root fiber of a one-worker
   scheduler, on Main's region; its status is answered when every fiber
   has ended. */
int64_t ergo_main_on_fiber(int64_t (*body)(int64_t), int64_t argc);
_Noreturn void ergo_stack_overflow(void);
void ergo_tasks_transform(void *out, const ErgoTypeDesc *a, const ErgoTypeDesc *b, const ErgoSlice *xs, int64_t limit, void *f, uint64_t s_off, uint64_t e_off, uint64_t fail_size, uint64_t tags, int64_t poff);
/* tasks.Transform as nb2 emits it (ergo_task_fiber.c): its calls on
   fibers, at most limit at once, on a scheduler started for it outside
   one; e is E's descriptor, which drops a failure after the first. A
   limit of 1 or one element is ergo_tasks_transform's inline loop. */
void ergo_tasks_transform_spawn(void *out, const ErgoTypeDesc *a, const ErgoTypeDesc *b, const ErgoSlice *xs, int64_t limit, void *f, uint64_t s_off, uint64_t e_off, uint64_t fail_size, uint64_t tags, int64_t poff, const ErgoTypeDesc *e);
/* A Transform call's fiber entry; its argument's first word is its exit
   stack. */
void ergo_transform_fiber_main(void *arg);

/* Descriptor-driven formatting into buf (cap bytes), returning the full
   byte length (without NUL). When d->flags carries ERGO_DESC_FLAG_REDACTED,
   writes ERGO_REDACTED_TEXT ("<redacted>") without reading v's payload. */
int64_t ergo_desc_format(const ErgoTypeDesc *d, const void *v, uint8_t *buf, int64_t cap);

/* Drops one reference to the cell p whose payload holds values of type
   elem (elem NULL: plain bytes); the last one drops each value, then
   frees the cell. */
void ergo_rc_drop_elems(void *p, const ErgoTypeDesc *elem);

/* Slices of any element type (NB2-RT). An ErgoSlice's ptr is its block's
   payload (NULL for an empty slice with no block). */

/* append(s, src[0:n]...): the n values at src move in (the caller gives
   up their references). s's block is written in place when it is unique
   and has room; else the result is a fresh block of Go's grown capacity,
   and s's values move into it (unique) or are dup'd (shared, static). */
ErgoSlice ergo_slice_append(ErgoSlice s, const ErgoTypeDesc *elem, const void *src, int64_t n);
/* s[i:j], Go's bounds defects. s is borrowed. i == 0 shares s's block
   (one dup); else the j - i values are copied into a fresh block (each
   dup'd; none and no block when j == i), and the result's capacity is
   s.cap - i as in Go: more than its block holds. */
ErgoSlice ergo_slice_sub(ErgoSlice s, const ErgoTypeDesc *elem, int64_t i, int64_t j);
/* The values of size bytes the block p holds from its start, at most cap
   (ergo_std.c): what an append may write in place, up to it. 0 for NULL.
   Every in-place writer (ergo_slice_append, the bytes appends' std_room,
   the emitted concat) asks it. */
int64_t ergo_slice_room(const void *p, int64_t cap, uint64_t size);
/* Go's growslice capacity (nextslicecap, in elements) for a slice of cap
   that must hold need (ergo_std.c). */
int64_t ergo_std_grown(int64_t cap, int64_t need);

/* Maps (NB2-RT): a cell holding an ErgoMap; NULL is the empty map. Keys
   and values are stored by their descriptors' sizes, hashed and compared
   through the key's descriptor, and iterate in insertion order (a key
   put again keeps its place; a deleted key put again goes last). A
   function that changes a map takes it (one reference) and returns the
   map to use from then on: the same cell when it was unique, else a copy
   (Perceus's copy on write). */

typedef struct ErgoMap ErgoMap;

ErgoMap *ergo_map_make(const ErgoTypeDesc *key, const ErgoTypeDesc *val, int64_t hint);
int64_t ergo_map_len(const ErgoMap *m);
/* The value of key in m, borrowed, or NULL. */
void *ergo_map_find(const ErgoMap *m, const void *key);
/* m[key] = val: key and val move in. A key already present keeps its
   place; the key passed is dropped and the old value with it. */
ErgoMap *ergo_map_put(ErgoMap *m, const ErgoTypeDesc *key_desc, const ErgoTypeDesc *val_desc, const void *key, const void *val);
/* delete(m, key): key is borrowed. */
ErgoMap *ergo_map_delete(ErgoMap *m, const void *key);
/* Iteration: the first live entry at or after i, or -1; its key and
   value, borrowed. */
/* ergo_map_key_at and ergo_map_val_at return NULL when m is NULL or i is
   out of range or refers to a deleted slot. */
int64_t ergo_map_next(const ErgoMap *m, int64_t i);
void *ergo_map_key_at(const ErgoMap *m, int64_t i);
void *ergo_map_val_at(const ErgoMap *m, int64_t i);
/* Drops one reference to m (NULL is a no-op). */
void ergo_map_drop(ErgoMap *m);
/* Marks m and what it holds shared: ergo_rc_share's walk for a map. */
uint32_t ergo_map_share(ErgoMap *m);
/* The seed every map's keys are hashed with: 8 bytes of the system's
   random source, read when the process makes its first map; a failed read
   ends the process. Nothing a program prints depends on it (iteration is
   insertion order). The two entries below are for ergo_map_test.c only:
   ergo_map_seed_from forgets the seed and the count and reads the next
   one from source (NULL is the system's), so a map made before it answers
   no lookup until its own seed is back; ergo_map_seed_read gives the seed
   (0: not drawn yet) and how often a source was read. */
typedef int64_t (*ErgoMapSeedSource)(void *buf, size_t n);
void ergo_map_seed_from(ErgoMapSeedSource source);
uint64_t ergo_map_seed_read(uint32_t *reads);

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
/* std profile's host counter read and child sample (ergo_profile.c); both
   return tagged structs whose full definitions sit in ergo_profile.c and
   ergo_profile_test.c. */
struct ErgoProfileHostRead;
struct ErgoProfileSample;
struct ErgoProfileHostRead ergo_profile_host_read(void);
struct ErgoProfileSample ergo_profile_sample(const uint8_t *req, int64_t req_len);

/* std io's Print (runtime/v1 IOPrint): text p of n bytes on standard output, errors ignored as Go's writeStdout ignores them; held in a buffer unless standard output is a terminal (ergo_io.c). An extern of compiler/nativert's table (Externs). */
void ergo_io_print(const uint8_t *p, int64_t n);

/* std io's IsTerminal (runtime/v1 IOIsTerminal): whether standard output is a terminal, 1 or 0 in a whole word. Not in Externs: an ExternsFile row names it (the oracle's extern-row). */
int64_t ergo_io_is_terminal(void);

/* std io's Stdin IsTerminal (runtime/v1 IOStdinIsTerminal), as ergo_io_is_terminal for standard input. Not in Externs: a row names it (the oracle's hostRows). */
int64_t ergo_io_stdin_is_terminal(void);

/* std io's Errors: Eprint (runtime/v1 IOEprint) writes text on standard
   error after flushing standard output; IsTerminal (IOStderrIsTerminal). */
void ergo_io_eprint(const uint8_t *p, int64_t n);
_Noreturn void ergo_io_lines_failed(const uint8_t *p, int64_t n);
int64_t ergo_io_stderr_is_terminal(void);

/* std net's TCP primitives (ergo_net.c; their Go twins are runtime/v1/net's
   NetHost*): one system call each, its result and errno (0 on success);
   an address is the kernel's sockaddr bytes. */
typedef struct {
    int64_t fd, err;
} ErgoNetFD;
typedef struct {
    ErgoStr v;
    int64_t err;
} ErgoNetText;
ErgoNetFD ergo_net_socket(int64_t family, int64_t typ);
int64_t ergo_net_setsockopt(int64_t fd, int64_t level, int64_t opt, int64_t value);
int64_t ergo_net_bind(int64_t fd, const uint8_t *sa, int64_t n);
int64_t ergo_net_listen(int64_t fd, int64_t backlog);
ErgoNetFD ergo_net_accept(int64_t fd);
int64_t ergo_net_connect(int64_t fd, const uint8_t *sa, int64_t n);
ErgoNetText ergo_net_read(int64_t fd, int64_t max);
ErgoNetFD ergo_net_write(int64_t fd, const uint8_t *p, int64_t n);
int64_t ergo_net_close(int64_t fd);
ErgoNetText ergo_net_sockname(int64_t fd);
ErgoNetText ergo_net_peername(int64_t fd);
/* A Unix socket's message: its bytes, the descriptors it carried (4
   bytes each, little-endian), recvmsg's flags and the errno. */
typedef struct {
    ErgoStr data;
    ErgoStr fds;
    int64_t flags, err;
} ErgoNetMsg;
ErgoNetFD ergo_net_send_fds(int64_t fd, const uint8_t *p, int64_t n, const uint8_t *fds, int64_t fn);
ErgoNetMsg ergo_net_recv_fds(int64_t fd, int64_t max, int64_t maxfds);

/* std exec's Run on the host (runtime/v1/exec ExecHostRun): the program's
   status and output, or the kind and errno of the failure (ergo_exec.c). */
typedef struct {
    int64_t status;
    ErgoStr out;
    ErgoStr err;
    int64_t kind;
    int64_t errnum;
} ErgoExecRun;
ErgoExecRun ergo_exec_run(const uint8_t *p, int64_t n);

/* std exec's host primitives past Run (ergo_exec.c; their Go twins are
   runtime/v1/exec's ExecHost*). A result's fields lie as the tuple's in
   compiler/nb2's mir: each at its natural alignment, a bool one byte. */
ErgoExecRun ergo_exec_run_in(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n);
typedef struct {
    int64_t pid, start, kind, errnum, which;
} ErgoExecSpawn;
ErgoExecSpawn ergo_exec_spawn(const uint8_t *p, int64_t n);
int64_t ergo_exec_alive(int64_t pid, int64_t start);
void ergo_exec_kill(int64_t pid, int64_t start, int64_t grace);
typedef struct {
    int64_t kind, status, signal;
    bool not_child;
    ErgoStr reason;
} ErgoExecOutcome;
ErgoExecOutcome ergo_exec_poll_detached(int64_t pid, int64_t start);
ErgoExecOutcome ergo_exec_wait_detached(int64_t pid, int64_t start);
typedef struct {
    int64_t kind, errnum;
} ErgoExecReplace;
ErgoExecReplace ergo_exec_replace(const uint8_t *p, int64_t n);

/* std exec's Running (ergo_exec.c; the t row kind running): a started
   program's handle and its operations (runtime/v1/exec's Running and the
   ExecHost twins). */
typedef struct {
    void *h;
    int64_t kind, errnum, which;
    ErgoStr text;
} ErgoExecStart;
ErgoExecStart ergo_exec_start(const uint8_t *root, int64_t rn, bool interactive, int64_t grace, ErgoStr req);
void *ergo_exec_replay(const ErgoStr *texts, int64_t tn, int64_t tc, const int64_t *errs, int64_t en, int64_t ec, int64_t status, bool caller);
typedef struct {
    ErgoStr text;
    bool stderr_, ok;
} ErgoExecNext;
ErgoExecNext ergo_exec_running_next(void *h);
void *ergo_exec_running_reader(void *h);
void ergo_exec_running_unread(void *h, const uint8_t *p, int64_t n, bool stderr_);
int64_t ergo_exec_running_pid(void *h);
int64_t ergo_exec_running_wait(void *h);
int64_t ergo_exec_running_exited(void *h);
int64_t ergo_exec_running_stop(void *h);
void ergo_exec_running_close(void *h);
typedef struct {
    int64_t kind, errnum;
    ErgoStr name, reason;
} ErgoExecStdin;
ErgoExecStdin ergo_exec_running_write_stdin(void *h, const uint8_t *p, int64_t n);
ErgoExecStdin ergo_exec_running_close_stdin(void *h);
void ergo_exec_running_drop_payload(void *h);

/* std exec's Pipe primitives (ergo_exec_pipe.c, direct Linux system calls;
   runtime/v1/exec's ExecOpenPipe, ExecReattachPipe and Pipe). Each returns
   0 and sets its out parameters on success, or the errno; read and write
   return the bytes moved or -errno. */
int64_t ergo_exec_pipe_open(int64_t *out_r, int64_t *out_w);
int64_t ergo_exec_pipe_reattach(int64_t fd);
int64_t ergo_exec_pipe_dup(int64_t fd, int64_t *out_fd);
int64_t ergo_exec_pipe_read(int64_t fd, uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_write(int64_t fd, const uint8_t *buf, int64_t n);
int64_t ergo_exec_pipe_close(int64_t fd);

/* std exec's WaitFor (ergo_exec_waitfor.c, direct Linux system calls): waits
   for a child up to timeout_ns, 0 reaped into *out_status, 1 expired while
   the child stays alive and unsignaled, or a negative wait4/ppoll errno. */
int64_t ergo_exec_wait_pid_within(int64_t pid, int64_t timeout_ns, int64_t *out_status);

/* std exec's PTY child primitives (ergo_exec_ptyproc.c, direct Linux
   system calls; runtime/v1/exec's exec_pty.go): allocate a PTY pair, spawn
   a session leader with the slave as controlling terminal, and reap it.
   Each returns 0 and sets its out parameters, or an errno. */
int64_t ergo_exec_pty_alloc(uint8_t *slave_path, int64_t slave_cap, int64_t *slave_len, int64_t *out_master, int64_t *out_err);
int64_t ergo_exec_pty_spawn(const uint8_t *slave_path, int64_t slave_len, const uint8_t *prog, int64_t prog_len, const char *const *argv, const char *const *envp, const uint8_t *dir, int64_t dir_len, int64_t *out_pid, int64_t *out_start, int64_t *out_err);
int64_t ergo_exec_pty_reap(int64_t pid, int64_t *out_status, int64_t *out_sig, int64_t *out_err);

/* std exec's DetachedRun (ergo_exec_detach.c; runtime/v1/exec's
   exec_pty.go): the pid/start identity, the stdout and stderr buffered
   before Detach, and the live descriptors taken at most once. (The
   ErgoExecDetachedInfo-returning ergo_exec_detached_info and
   ergo_exec_detached_into_detached are declared beside their anonymous
   struct in ergo_exec_detach.c.) */
typedef struct ErgoDetachedRun ErgoDetachedRun;
ErgoDetachedRun *ergo_exec_detached_new(int64_t pid, int64_t start, ErgoStr name, ErgoStr buffered_stdout, ErgoStr buffered_stderr, int32_t stdin_fd, int32_t stdout_fd, int32_t stderr_fd);
ErgoStr ergo_exec_detached_buffered_stdout(const ErgoDetachedRun *d);
ErgoStr ergo_exec_detached_buffered_stderr(const ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stdin(ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stdout(ErgoDetachedRun *d);
int32_t ergo_exec_detached_take_stderr(ErgoDetachedRun *d);
void ergo_exec_detached_close(ErgoDetachedRun *d);

/* std testing's Script operations (ergo_script.c; runtime/v1/script.go):
   testing.Op[A, F] as a counted handle and ScriptUnanswered. Call's
   (bool, F) result is declared beside its struct in ergo_script.c and
   ergo_script_test.c (ScriptCallRes) because both define it by value. */
void *ergo_script_new_op(const ErgoTypeDesc *desc, ErgoStr script, ErgoStr op);
void ergo_script_answer(void *h, void *f);
void ergo_script_hold(void *h);
void ergo_script_release(void *h, void *f);
ErgoSlice ergo_script_calls(void *h);
ErgoSlice ergo_script_unread(void *h);
ErgoSlice ergo_script_held(void *h);
void ergo_script_wait_call(void *h);
ErgoStr ergo_script_unanswered(void);

/* std term's host primitives (ergo_os.c; runtime/v1 term.go and
   runtime/v1/signal term.go have their Go twins). */
int64_t ergo_term_enter(int64_t mode);
void ergo_term_leave(void);
typedef struct {
    int64_t cols, rows;
    bool ok;
} ErgoTermSize;
ErgoTermSize ergo_term_size(int64_t fd);
void ergo_term_drop(int64_t n);
typedef struct {
    ErgoStr bytes;
    bool end, resized;
    int64_t err;
} ErgoTermPeek;
ErgoTermPeek ergo_term_peek(int64_t have);
typedef struct {
    bool ready, resized, woke, stopped;
} ErgoTermPoll;
ErgoTermPoll ergo_term_poll(int64_t have, int64_t timeout_ns);
void ergo_term_wake(void);

/* The size at which held standard output reaches the host: runtime/v1's stdoutChunk. */
#define ERGO_STDOUT_CHUNK 4096

/* Writes what standard output holds to the host: the program's exit runs it. */
void ergo_stdout_flush(void);

/* Whether held standard output reached the host in more writes than its bytes' chunks and the flush points before other writes: the counted cost a leak check's executable reports (nativelower's WriteStatus). */
int64_t ergo_stdout_over_budget(void);

/* Thread-local current isolated actor context (internal linkage hook between actor and die) */
ErgoActorContext *ergo_actor_tls_get(void);

/* std signal's host provider (ergo_os.c; runtime/v1/signal SignalNumber,
   SignalWatch, SignalUnwatch): a stop code's host signal number; a watch
   offering each signal of kinds (codes, a []int's three words) to the
   OpenQueue[int] q until its unwatch; the unwatch (a second does nothing). */
int64_t ergo_signal_number(int64_t code);
int64_t ergo_signal_watch(void *q, const int64_t *kinds, int64_t n, int64_t cap);
void ergo_signal_unwatch(int64_t id);

#ifdef __cplusplus
}
#endif

#endif /* ERGO_RT_H */
