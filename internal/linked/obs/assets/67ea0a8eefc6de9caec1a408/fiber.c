#include "fiber.h"

#if defined(ERGO_ASAN)
#include <sanitizer/asan_interface.h>
#endif

enum { SLOT_PAGE = 4096u, RECORD_SPAN = 704u };

_Static_assert(sizeof(ErgoFiber) <= RECORD_SPAN - 96u, "the record and the first frame fit in RECORD_SPAN");

int ergo_stack_pool_init(ErgoStackPool *p, size_t reserve, size_t commit) {
    if (commit == 0u) {
        commit = reserve;
    }
    if (reserve < 65536u || (reserve & (reserve - 1u)) != 0u || commit < 65536u || (commit & (commit - 1u)) != 0u || commit > reserve) {
        return -22;
    }
    ergo_lock_init(&p->mu);
    p->reserve = reserve;
    p->commit = commit;
    p->free_list = NULL;
    p->bump = NULL;
    p->bump_left = 0u;
    p->nregions = 0u;
    p->slots = 0u;
    return 0;
}

void ergo_stack_pool_destroy(ErgoStackPool *p) {
    for (uint32_t i = 0; i < p->nregions; i++) {
        ergo_os_unmap(p->regions[i], p->region_bytes[i]);
    }
    p->nregions = 0u;
    p->free_list = NULL;
    ergo_lock_destroy(&p->mu);
}

ErgoFiber *ergo_slot_fiber(const ErgoStackPool *p, uint8_t *slot) {
    return (ErgoFiber *)(void *)(slot + p->reserve - RECORD_SPAN);
}

ErgoFiber *ergo_region_fiber(uint8_t *low, size_t size) {
    return (ErgoFiber *)(void *)(low + size - RECORD_SPAN);
}

/* A free slot links to the next through the first word of its top page,
   which stays committed. */
static uint8_t **slot_link(const ErgoStackPool *p, uint8_t *slot) {
    return (uint8_t **)(void *)(slot + p->reserve - SLOT_PAGE);
}

static bool pool_grows(const ErgoStackPool *p) {
    return p->commit < p->reserve;
}

/* The low end of a slot's writable top when it is taken. */
static uint8_t *slot_keep(const ErgoStackPool *p, uint8_t *slot) {
    return slot + (p->reserve - p->commit);
}

/* A new region, its slots taken by bump: writable (committed on touch),
   or untouchable when the pool grows its stacks. */
static bool pool_grow(ErgoStackPool *p) {
    if (p->nregions == 64u) {
        return false;
    }
    uint64_t n = (uint64_t)ERGO_REGION_FIRST_SLOTS << p->nregions;
    if (n > ERGO_REGION_MAX_SLOTS) {
        n = ERGO_REGION_MAX_SLOTS;
    }
    size_t bytes = (size_t)n * p->reserve;
    void *m = pool_grows(p) ? ergo_os_reserve(bytes) : ergo_os_map(bytes, true);
    if (m == NULL) {
        return false;
    }
    p->regions[p->nregions] = (uint8_t *)m;
    p->region_bytes[p->nregions] = bytes;
    p->nregions++;
    p->slots += n;
    p->bump = (uint8_t *)m;
    p->bump_left = n;
    return true;
}

/* The next untaken slot, its top made writable when the pool grows; NULL
   when no region can be mapped or the kernel refuses the pages. Under
   the pool's lock. */
static uint8_t *pool_bump(ErgoStackPool *p) {
    if (p->bump_left == 0u && !pool_grow(p)) {
        return NULL;
    }
    uint8_t *slot = p->bump;
    if (pool_grows(p) && ergo_os_protect(slot_keep(p, slot), p->commit, true) != 0) {
        return NULL;
    }
    p->bump += p->reserve;
    p->bump_left--;
    return slot;
}

uint8_t *ergo_slot_get(ErgoStackPool *p, ErgoSlotCache *c) {
    uint8_t *slot = NULL;
    if (c != NULL && c->n > 0u) {
        slot = c->slots[--c->n];
    } else {
        ergo_lock(&p->mu);
        if (p->free_list != NULL) {
            slot = p->free_list;
            p->free_list = *slot_link(p, slot);
        } else {
            slot = pool_bump(p);
        }
        ergo_unlock(&p->mu);
        if (slot == NULL) {
            return NULL;
        }
    }
#if defined(ERGO_ASAN)
    /* A fiber that ended mid-function left its frames' poison behind. */
    __asan_unpoison_memory_region(slot, p->reserve);
#endif
    return slot;
}

static void slot_release(ErgoStackPool *p, uint8_t *slot) {
    ergo_os_drop_pages(slot_keep(p, slot), p->commit - SLOT_PAGE);
    ergo_lock(&p->mu);
    *slot_link(p, slot) = p->free_list;
    p->free_list = slot;
    ergo_unlock(&p->mu);
}

void ergo_slot_put(ErgoStackPool *p, ErgoSlotCache *c, uint8_t *slot, uint8_t *lo) {
    /* What the fiber grew goes back at once, cached or not: its pages and
       their charge against RLIMIT_DATA. */
    uint8_t *keep = slot_keep(p, slot);
    if (lo < keep) {
        ergo_os_drop_pages(lo, (size_t)(keep - lo));
        (void)ergo_os_protect(lo, (size_t)(keep - lo), false);
    }
    if (c != NULL && c->n < ERGO_SLOT_CACHE) {
        c->slots[c->n++] = slot;
        return;
    }
    slot_release(p, slot);
}

void ergo_slot_drain(ErgoStackPool *p, ErgoSlotCache *c) {
    while (c->n > 0u) {
        slot_release(p, c->slots[--c->n]);
    }
}

#if defined(__x86_64__)

/* The frame ergo_ctx_switch pops, low to high: MXCSR and the x87 control
   word, r15, r14, r13, r12, rbx, rbp, the return address. */
void *ergo_ctx_init(ErgoFiber *f) {
    uintptr_t top = (uintptr_t)(void *)f & ~(uintptr_t)15u;
    uint64_t *sp = (uint64_t *)(top - 80u);
    sp[0] = 0x1F80u | ((uint64_t)0x037Fu << 32);
    sp[1] = 0u;
    sp[2] = 0u;
    sp[3] = 0u;
    sp[4] = (uint64_t)(uintptr_t)f;
    sp[5] = 0u;
    sp[6] = 0u;
    extern void ergo_fiber_entry(void);
    sp[7] = (uint64_t)(uintptr_t)ergo_fiber_entry;
    return sp;
}

__asm__(
    ".text\n"
    ".globl ergo_ctx_switch\n"
    ".type ergo_ctx_switch,@function\n"
    "ergo_ctx_switch:\n"
    "\tpushq %rbp\n"
    "\tpushq %rbx\n"
    "\tpushq %r12\n"
    "\tpushq %r13\n"
    "\tpushq %r14\n"
    "\tpushq %r15\n"
    "\tsubq $8, %rsp\n"
    "\tstmxcsr (%rsp)\n"
    "\tfnstcw 4(%rsp)\n"
    "\tmovq %rsp, (%rdi)\n"
    "\tmovq %rsi, %rsp\n"
    "\tldmxcsr (%rsp)\n"
    "\tfldcw 4(%rsp)\n"
    "\taddq $8, %rsp\n"
    "\tpopq %r15\n"
    "\tpopq %r14\n"
    "\tpopq %r13\n"
    "\tpopq %r12\n"
    "\tpopq %rbx\n"
    "\tpopq %rbp\n"
    "\tret\n"
    ".size ergo_ctx_switch,.-ergo_ctx_switch\n"
    ".globl ergo_fiber_entry\n"
    ".type ergo_fiber_entry,@function\n"
    "ergo_fiber_entry:\n"
    "\tmovq %r12, %rdi\n"
    "\tcall ergo_fiber_main\n"
    "\tud2\n"
    ".size ergo_fiber_entry,.-ergo_fiber_entry\n"
    /* ergo_steps_trap: the slow path's entry for lowered code. It keeps
       every general register and xmm0-15 (the flags are dead after the
       js that called it) and aligns the stack for the C call. */
    ".globl ergo_steps_trap\n"
    ".type ergo_steps_trap,@function\n"
    "ergo_steps_trap:\n"
    "\tpushq %rbp\n"
    "\tmovq %rsp, %rbp\n"
    "\tandq $-16, %rsp\n"
    "\tsubq $336, %rsp\n"
    "\tmovq %rax, 256(%rsp)\n"
    "\tmovq %rcx, 264(%rsp)\n"
    "\tmovq %rdx, 272(%rsp)\n"
    "\tmovq %rsi, 280(%rsp)\n"
    "\tmovq %rdi, 288(%rsp)\n"
    "\tmovq %r8, 296(%rsp)\n"
    "\tmovq %r9, 304(%rsp)\n"
    "\tmovq %r10, 312(%rsp)\n"
    "\tmovq %r11, 320(%rsp)\n"
    "\tmovdqa %xmm0, 0(%rsp)\n"
    "\tmovdqa %xmm1, 16(%rsp)\n"
    "\tmovdqa %xmm2, 32(%rsp)\n"
    "\tmovdqa %xmm3, 48(%rsp)\n"
    "\tmovdqa %xmm4, 64(%rsp)\n"
    "\tmovdqa %xmm5, 80(%rsp)\n"
    "\tmovdqa %xmm6, 96(%rsp)\n"
    "\tmovdqa %xmm7, 112(%rsp)\n"
    "\tmovdqa %xmm8, 128(%rsp)\n"
    "\tmovdqa %xmm9, 144(%rsp)\n"
    "\tmovdqa %xmm10, 160(%rsp)\n"
    "\tmovdqa %xmm11, 176(%rsp)\n"
    "\tmovdqa %xmm12, 192(%rsp)\n"
    "\tmovdqa %xmm13, 208(%rsp)\n"
    "\tmovdqa %xmm14, 224(%rsp)\n"
    "\tmovdqa %xmm15, 240(%rsp)\n"
    "\tcall ergo_steps_slow\n"
    "\tmovdqa 0(%rsp), %xmm0\n"
    "\tmovdqa 16(%rsp), %xmm1\n"
    "\tmovdqa 32(%rsp), %xmm2\n"
    "\tmovdqa 48(%rsp), %xmm3\n"
    "\tmovdqa 64(%rsp), %xmm4\n"
    "\tmovdqa 80(%rsp), %xmm5\n"
    "\tmovdqa 96(%rsp), %xmm6\n"
    "\tmovdqa 112(%rsp), %xmm7\n"
    "\tmovdqa 128(%rsp), %xmm8\n"
    "\tmovdqa 144(%rsp), %xmm9\n"
    "\tmovdqa 160(%rsp), %xmm10\n"
    "\tmovdqa 176(%rsp), %xmm11\n"
    "\tmovdqa 192(%rsp), %xmm12\n"
    "\tmovdqa 208(%rsp), %xmm13\n"
    "\tmovdqa 224(%rsp), %xmm14\n"
    "\tmovdqa 240(%rsp), %xmm15\n"
    "\tmovq 256(%rsp), %rax\n"
    "\tmovq 264(%rsp), %rcx\n"
    "\tmovq 272(%rsp), %rdx\n"
    "\tmovq 280(%rsp), %rsi\n"
    "\tmovq 288(%rsp), %rdi\n"
    "\tmovq 296(%rsp), %r8\n"
    "\tmovq 304(%rsp), %r9\n"
    "\tmovq 312(%rsp), %r10\n"
    "\tmovq 320(%rsp), %r11\n"
    "\tmovq %rbp, %rsp\n"
    "\tpopq %rbp\n"
    "\tret\n"
    ".size ergo_steps_trap,.-ergo_steps_trap\n"
    ".section .note.GNU-stack,\"\",@progbits\n"
    ".text\n");

#elif defined(__aarch64__)

/* Written for AAPCS64 (ELF and Mach-O symbol names); not assembled on the NB-5A
   host, which has no arm64 toolchain. The frame ergo_ctx_switch pops,
   low to high: x19-x28, x29, x30, d8-d15, FPCR, padding (176 bytes). */
void *ergo_ctx_init(ErgoFiber *f) {
    uintptr_t top = (uintptr_t)(void *)f & ~(uintptr_t)15u;
    uint64_t *sp = (uint64_t *)(top - 176u);
    for (int i = 0; i < 22; i++) {
        sp[i] = 0u;
    }
    extern void ergo_fiber_entry(void);
    sp[0] = (uint64_t)(uintptr_t)f;
    sp[11] = (uint64_t)(uintptr_t)ergo_fiber_entry;
    return sp;
}

/* The symbol directives by object format: Mach-O (macOS) prefixes C names
   with an underscore and has no .type, .size or GNU-stack note. */
#if defined(__APPLE__)
#define ASM_NAME(s) "_" #s
#define ASM_TYPE(s) ""
#define ASM_SIZE(s) ""
#define ASM_NOTE ""
#else
#define ASM_NAME(s) #s
#define ASM_TYPE(s) ".type " #s ",%function\n"
#define ASM_SIZE(s) ".size " #s ",.-" #s "\n"
#define ASM_NOTE ".section .note.GNU-stack,\"\",%progbits\n"
#endif
#define ASM_GLOBL(s) ".globl " ASM_NAME(s) "\n"
#define ASM_LABEL(s) ASM_NAME(s) ":\n"

__asm__(
    ".text\n"
    ASM_GLOBL(ergo_ctx_switch)
    ASM_TYPE(ergo_ctx_switch)
    ASM_LABEL(ergo_ctx_switch)
    "\tsub sp, sp, #176\n"
    "\tstp x19, x20, [sp, #0]\n"
    "\tstp x21, x22, [sp, #16]\n"
    "\tstp x23, x24, [sp, #32]\n"
    "\tstp x25, x26, [sp, #48]\n"
    "\tstp x27, x28, [sp, #64]\n"
    "\tstp x29, x30, [sp, #80]\n"
    "\tstp d8, d9, [sp, #96]\n"
    "\tstp d10, d11, [sp, #112]\n"
    "\tstp d12, d13, [sp, #128]\n"
    "\tstp d14, d15, [sp, #144]\n"
    "\tmrs x9, fpcr\n"
    "\tstr x9, [sp, #160]\n"
    "\tmov x9, sp\n"
    "\tstr x9, [x0]\n"
    "\tmov sp, x1\n"
    "\tldp x19, x20, [sp, #0]\n"
    "\tldp x21, x22, [sp, #16]\n"
    "\tldp x23, x24, [sp, #32]\n"
    "\tldp x25, x26, [sp, #48]\n"
    "\tldp x27, x28, [sp, #64]\n"
    "\tldp x29, x30, [sp, #80]\n"
    "\tldp d8, d9, [sp, #96]\n"
    "\tldp d10, d11, [sp, #112]\n"
    "\tldp d12, d13, [sp, #128]\n"
    "\tldp d14, d15, [sp, #144]\n"
    "\tldr x9, [sp, #160]\n"
    "\tmsr fpcr, x9\n"
    "\tadd sp, sp, #176\n"
    "\tret\n"
    ASM_SIZE(ergo_ctx_switch)
    ASM_GLOBL(ergo_fiber_entry)
    ASM_TYPE(ergo_fiber_entry)
    ASM_LABEL(ergo_fiber_entry)
    "\tmov x0, x19\n"
    "\tbl " ASM_NAME(ergo_fiber_main) "\n"
    "\tbrk #0\n"
    ASM_SIZE(ergo_fiber_entry)
    /* ergo_steps_trap keeps x0-x18, x30 and v0-v7, v16-v31 (the
       caller-saved registers) around the C slow path. */
    ASM_GLOBL(ergo_steps_trap)
    ASM_TYPE(ergo_steps_trap)
    ASM_LABEL(ergo_steps_trap)
    "\tsub sp, sp, #560\n"
    "\tstp x0, x1, [sp, #0]\n"
    "\tstp x2, x3, [sp, #16]\n"
    "\tstp x4, x5, [sp, #32]\n"
    "\tstp x6, x7, [sp, #48]\n"
    "\tstp x8, x9, [sp, #64]\n"
    "\tstp x10, x11, [sp, #80]\n"
    "\tstp x12, x13, [sp, #96]\n"
    "\tstp x14, x15, [sp, #112]\n"
    "\tstp x16, x17, [sp, #128]\n"
    "\tstp x18, x30, [sp, #144]\n"
    "\tstp q0, q1, [sp, #160]\n"
    "\tstp q2, q3, [sp, #192]\n"
    "\tstp q4, q5, [sp, #224]\n"
    "\tstp q6, q7, [sp, #256]\n"
    "\tstp q16, q17, [sp, #288]\n"
    "\tstp q18, q19, [sp, #320]\n"
    "\tstp q20, q21, [sp, #352]\n"
    "\tstp q22, q23, [sp, #384]\n"
    "\tstp q24, q25, [sp, #416]\n"
    "\tstp q26, q27, [sp, #448]\n"
    "\tstp q28, q29, [sp, #480]\n"
    "\tstp q30, q31, [sp, #512]\n"
    "\tbl " ASM_NAME(ergo_steps_slow) "\n"
    "\tldp q0, q1, [sp, #160]\n"
    "\tldp q2, q3, [sp, #192]\n"
    "\tldp q4, q5, [sp, #224]\n"
    "\tldp q6, q7, [sp, #256]\n"
    "\tldp q16, q17, [sp, #288]\n"
    "\tldp q18, q19, [sp, #320]\n"
    "\tldp q20, q21, [sp, #352]\n"
    "\tldp q22, q23, [sp, #384]\n"
    "\tldp q24, q25, [sp, #416]\n"
    "\tldp q26, q27, [sp, #448]\n"
    "\tldp q28, q29, [sp, #480]\n"
    "\tldp q30, q31, [sp, #512]\n"
    "\tldp x0, x1, [sp, #0]\n"
    "\tldp x2, x3, [sp, #16]\n"
    "\tldp x4, x5, [sp, #32]\n"
    "\tldp x6, x7, [sp, #48]\n"
    "\tldp x8, x9, [sp, #64]\n"
    "\tldp x10, x11, [sp, #80]\n"
    "\tldp x12, x13, [sp, #96]\n"
    "\tldp x14, x15, [sp, #112]\n"
    "\tldp x16, x17, [sp, #128]\n"
    "\tldp x18, x30, [sp, #144]\n"
    "\tadd sp, sp, #560\n"
    "\tret\n"
    ASM_SIZE(ergo_steps_trap)
    ASM_NOTE
    ".text\n");

#else
#error "the fiber context switch is written for x86_64 and arm64"
#endif
