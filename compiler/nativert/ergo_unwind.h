#ifndef ERGO_UNWIND_H
#define ERGO_UNWIND_H

/*
 * ergo_unwind.h: the native runtime's static table-driven frame unwinder
 * and reference-counted defect cell (compiler/nativert/ergo_unwind.c).
 *
 * The lowering emits three sorted read-only arrays in .rodata and one
 * ErgoUnwindTable header. ErgoDropSlot describes a Perceus-counted stack
 * local at [fp - fp_off]; ErgoUnwindFunc maps a pc range to its slice of
 * slots; ErgoUnwindSite maps a return pc to its live-slot bitset.
 * ergo_unwind_register installs the table once at startup. ergo_unwind_walk
 * walks the frame-pointer chain from an inner frame up to boundary->fp,
 * running per-frame LIFO cleanup callbacks before dropping each frame's
 * live slots. Freestanding: no libc headers beyond stdint/stddef/stdatomic
 * and no libc calls.
 */

#include <stdatomic.h>
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* ErgoTypeDesc is defined in ergo_rt.h; ergo_unwind.c reads its size and
   refs to copy, share and drop a typed die payload. */
typedef struct ErgoTypeDesc ErgoTypeDesc;

/* ErgoDropSlot.drop_kind: the slot word lives at [fp - fp_off].
   ERGO_DROP_DESC gives the slot's address to ergo_desc_drop(desc, slot);
   the other kinds read the cell pointer held in that word. */
enum {
    ERGO_DROP_RC = 0,
    ERGO_DROP_DESC = 1,
    ERGO_DROP_HANDLE = 2,
    ERGO_DROP_MAP = 3,
    ERGO_DROP_CLOSURE = 4
};

typedef struct ErgoDropSlot {
    int32_t fp_off;
    uint32_t drop_kind;
    const ErgoTypeDesc *desc;
} ErgoDropSlot;

_Static_assert(sizeof(ErgoDropSlot) == 16, "ErgoDropSlot must be 16 bytes");
_Static_assert(offsetof(ErgoDropSlot, fp_off) == 0, "ErgoDropSlot.fp_off offset");
_Static_assert(offsetof(ErgoDropSlot, drop_kind) == 4, "ErgoDropSlot.drop_kind offset");
_Static_assert(offsetof(ErgoDropSlot, desc) == 8, "ErgoDropSlot.desc offset");

/* Sorted by start_pc; funcs never overlap. */
typedef struct ErgoUnwindFunc {
    uintptr_t start_pc;
    uintptr_t end_pc;
    uint32_t slots_first;
    uint16_t slots_len;
    uint16_t pad;
} ErgoUnwindFunc;

_Static_assert(sizeof(ErgoUnwindFunc) == 24, "ErgoUnwindFunc must be 24 bytes");
_Static_assert(offsetof(ErgoUnwindFunc, start_pc) == 0, "ErgoUnwindFunc.start_pc offset");
_Static_assert(offsetof(ErgoUnwindFunc, end_pc) == 8, "ErgoUnwindFunc.end_pc offset");
_Static_assert(offsetof(ErgoUnwindFunc, slots_first) == 16, "ErgoUnwindFunc.slots_first offset");
_Static_assert(offsetof(ErgoUnwindFunc, slots_len) == 20, "ErgoUnwindFunc.slots_len offset");

/* Sorted by ret_pc. When the function's slots_len <= 63, bit i (0..62)
   of live_bits is 1 iff slot i is live and bit 63 is 0. When slots_len >
   63, bit 63 is 1 and bits 0..62 are an index into ErgoUnwindTable.pool
   where the function's ceil(slots_len/64) bit words begin (slot i is bit
   i%64 of pool[index + i/64]). */
typedef struct ErgoUnwindSite {
    uintptr_t ret_pc;
    uint64_t live_bits;
} ErgoUnwindSite;

_Static_assert(sizeof(ErgoUnwindSite) == 16, "ErgoUnwindSite must be 16 bytes");
_Static_assert(offsetof(ErgoUnwindSite, ret_pc) == 0, "ErgoUnwindSite.ret_pc offset");
_Static_assert(offsetof(ErgoUnwindSite, live_bits) == 8, "ErgoUnwindSite.live_bits offset");

typedef struct ErgoUnwindTable {
    const ErgoDropSlot *slots;
    const ErgoUnwindFunc *funcs;
    const ErgoUnwindSite *sites;
    const uint64_t *pool;
    uint32_t slots_len;
    uint32_t funcs_len;
    uint32_t sites_len;
    uint32_t pool_len;
} ErgoUnwindTable;

_Static_assert(sizeof(ErgoUnwindTable) == 48, "ErgoUnwindTable must be 48 bytes");
_Static_assert(offsetof(ErgoUnwindTable, slots) == 0, "ErgoUnwindTable.slots offset");
_Static_assert(offsetof(ErgoUnwindTable, funcs) == 8, "ErgoUnwindTable.funcs offset");
_Static_assert(offsetof(ErgoUnwindTable, sites) == 16, "ErgoUnwindTable.sites offset");
_Static_assert(offsetof(ErgoUnwindTable, pool) == 24, "ErgoUnwindTable.pool offset");
_Static_assert(offsetof(ErgoUnwindTable, slots_len) == 32, "ErgoUnwindTable.slots_len offset");
_Static_assert(offsetof(ErgoUnwindTable, funcs_len) == 36, "ErgoUnwindTable.funcs_len offset");
_Static_assert(offsetof(ErgoUnwindTable, sites_len) == 40, "ErgoUnwindTable.sites_len offset");
_Static_assert(offsetof(ErgoUnwindTable, pool_len) == 44, "ErgoUnwindTable.pool_len offset");

/* Freestanding callee-saved register frame: ergo_unwind_set returns 0
   when first called and restores the saved sp/callee-saved state with
   return value 1 when ergo_unwind_jump jumps to it. The fp field is the
   saved frame pointer (rbp on amd64, x29 on arm64), which is also the
   boundary address ergo_unwind_walk stops before. */
#if defined(__aarch64__)
typedef struct ErgoUnwindFrame {
    uintptr_t fp;
    uintptr_t sp;
    uintptr_t pc;
    uintptr_t x19;
    uintptr_t x20;
    uintptr_t x21;
    uintptr_t x22;
    uintptr_t x23;
    uintptr_t x24;
    uintptr_t x25;
    uintptr_t x26;
    uintptr_t x27;
    uintptr_t x28;
    uint64_t d8;
    uint64_t d9;
    uint64_t d10;
    uint64_t d11;
    uint64_t d12;
    uint64_t d13;
    uint64_t d14;
    uint64_t d15;
    uint64_t pad;
} ErgoUnwindFrame;
_Static_assert(sizeof(ErgoUnwindFrame) == 176, "ErgoUnwindFrame arm64 must be 176 bytes");
#else
typedef struct ErgoUnwindFrame {
    uintptr_t fp;
    uintptr_t sp;
    uintptr_t pc;
    uintptr_t rbx;
    uintptr_t r12;
    uintptr_t r13;
    uintptr_t r14;
    uintptr_t r15;
} ErgoUnwindFrame;
_Static_assert(sizeof(ErgoUnwindFrame) == 64, "ErgoUnwindFrame amd64 must be 64 bytes");
_Static_assert(offsetof(ErgoUnwindFrame, fp) == 0, "ErgoUnwindFrame.fp offset");
_Static_assert(offsetof(ErgoUnwindFrame, sp) == 8, "ErgoUnwindFrame.sp offset");
_Static_assert(offsetof(ErgoUnwindFrame, pc) == 16, "ErgoUnwindFrame.pc offset");
#endif

int ergo_unwind_set(ErgoUnwindFrame *frame);
_Noreturn void ergo_unwind_jump(ErgoUnwindFrame *frame);

/* Installs the program's read-only unwind tables (called once from
   entryMain before any Ergo code runs). */
void ergo_unwind_register(const ErgoUnwindTable *table);

/* Heap-owned reference-counted defect cell. The message, site, task site
   and nominal type key are copied into heap memory on creation; the die
   payload (when set) is copied into heap memory, its counted words dup'd,
   and the cells marked shared so it survives the faulting fiber and moves
   to its joiner. occurrence is a process-wide monotonic atomic id.
   defect_count and cause_count count defect/cause reasons joined into
   this first defect (in_action is 1 iff this first defect arose inside
   an exit action). */
typedef struct ErgoDefectCell {
    _Atomic uint32_t refs;
    int64_t in_action;
    int64_t defect_count;
    int64_t cause_count;
    uint64_t occurrence;
    uint8_t *msg;
    int64_t msg_len;
    uint8_t *site;
    int64_t site_len;
    uint8_t *task_site;
    int64_t task_site_len;
    uint8_t *type_key;
    int64_t type_key_len;
    const ErgoTypeDesc *payload_desc;
    void *payload;
    uint64_t payload_size;
} ErgoDefectCell;

ErgoDefectCell *ergo_defect_cell_create(const void *msg, int64_t msg_len,
                                        const void *site, int64_t site_len,
                                        const void *task_site, int64_t task_site_len,
                                        int64_t in_action);
ErgoDefectCell *ergo_defect_cell_dup(ErgoDefectCell *cell);
void ergo_defect_cell_drop(ErgoDefectCell *cell);
/* Deep-copies payload (desc->size bytes), dup's and shares its counted
   words, and stores the nominal type key. Returns 0 on success, -1 when
   the cell already has a payload or allocation fails. */
int ergo_defect_cell_set_payload(ErgoDefectCell *cell,
                                 const ErgoTypeDesc *desc,
                                 const void *payload,
                                 const void *type_key,
                                 int64_t type_key_len);
/* True when the cell carries a die payload whose nominal type matches
   type_key (or, with no key, whose descriptor is desc). */
int ergo_defect_cell_has_type(const ErgoDefectCell *cell,
                              const ErgoTypeDesc *desc,
                              const void *type_key,
                              int64_t type_key_len);
/* Copies the matching payload into out and dup's its counted words (the
   caller owns them); zeroes out and returns 0 when it does not match. */
int ergo_defect_cell_as_type(const ErgoDefectCell *cell,
                             const ErgoTypeDesc *desc,
                             const void *type_key,
                             int64_t type_key_len,
                             void *out);
/* Joins raised into *first: adopts it as the first defect (in_action = 1
   when it came from an exit action) or increments first's defect_count
   and cause_count and drops raised. */
void ergo_defect_cell_record(ErgoDefectCell **first, ErgoDefectCell *raised);

/* One pending cleanup action in a LIFO array (oldest at [0], newest at
   [len-1]) owned by the frame whose fp is owner_fp. run returns NULL on
   success, or owns and returns a new defect cell raised while running. */
typedef ErgoDefectCell *(*ErgoUnwindCleanupFn)(void *env);
typedef struct ErgoUnwindCleanup {
    uintptr_t owner_fp;
    ErgoUnwindCleanupFn run;
    void *env;
} ErgoUnwindCleanup;

/* Walks from start_fp (the frame pointer of the function whose return pc
   is start_pc) to boundary->fp (or the end of the frame chain when
   boundary is NULL): per frame, runs LIFO cleanups whose owner_fp <=
   cur_fp before dropping the frame's live slots; after the frame loop,
   runs remaining cleanups belonging to the boundary segment (owner_fp <=
   boundary->fp, or all when boundary is NULL). A cleanup's returned
   defect is recorded in *first_defect and never stops remaining cleanups
   or drops. */
void ergo_unwind_walk(const ErgoUnwindFrame *boundary,
                      uintptr_t start_fp,
                      uintptr_t start_pc,
                      ErgoUnwindCleanup *cleanups,
                      int64_t *cleanup_len,
                      ErgoDefectCell **first_defect);

#ifdef __cplusplus
}
#endif

#endif
