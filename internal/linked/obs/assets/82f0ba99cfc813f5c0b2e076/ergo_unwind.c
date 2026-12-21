/* ergo_unwind.c: static table-driven frame unwinding and the heap-owned
   ErgoDefectCell (compiler/nativert/ergo_unwind.h). Freestanding: no
   libc calls; ergo_unwind_set/jump save and restore the callee-saved
   registers with freestanding assembly on amd64 and arm64. */

#include "ergo_unwind.h"
#include "ergo_rt.h"

/* ---- freestanding set/jump ---- */

#if defined(__x86_64__)

__asm__(
    ".text\n"
    ".globl ergo_unwind_set\n"
    ".type ergo_unwind_set,@function\n"
    "ergo_unwind_set:\n"
    "\tmovq %rbx, 24(%rdi)\n"
    "\tmovq %rbp, 0(%rdi)\n"
    "\tmovq %r12, 32(%rdi)\n"
    "\tmovq %r13, 40(%rdi)\n"
    "\tmovq %r14, 48(%rdi)\n"
    "\tmovq %r15, 56(%rdi)\n"
    "\tleaq 8(%rsp), %rax\n"
    "\tmovq %rax, 8(%rdi)\n"
    "\tmovq (%rsp), %rax\n"
    "\tmovq %rax, 16(%rdi)\n"
    "\txorl %eax, %eax\n"
    "\tret\n"
    ".size ergo_unwind_set,.-ergo_unwind_set\n"
    ".globl ergo_unwind_jump\n"
    ".type ergo_unwind_jump,@function\n"
    "ergo_unwind_jump:\n"
    "\tmovq 16(%rdi), %rcx\n"
    "\tmovq 0(%rdi), %rbp\n"
    "\tmovq 24(%rdi), %rbx\n"
    "\tmovq 32(%rdi), %r12\n"
    "\tmovq 40(%rdi), %r13\n"
    "\tmovq 48(%rdi), %r14\n"
    "\tmovq 56(%rdi), %r15\n"
    "\tmovq 8(%rdi), %rsp\n"
    "\tmovl $1, %eax\n"
    "\tjmp *%rcx\n"
    ".size ergo_unwind_jump,.-ergo_unwind_jump\n"
    ".section .note.GNU-stack,\"\",@progbits\n"
    ".text\n");

#elif defined(__aarch64__)

#if defined(__APPLE__)
#define EU_NAME(s) "_" #s
#define EU_TYPE(s) ""
#define EU_SIZE(s) ""
#else
#define EU_NAME(s) #s
#define EU_TYPE(s) ".type " #s ",%function\n"
#define EU_SIZE(s) ".size " #s ",.-" #s "\n"
#endif

__asm__(
    ".text\n"
    ".globl " EU_NAME(ergo_unwind_set) "\n"
    EU_TYPE(ergo_unwind_set)
    EU_NAME(ergo_unwind_set) ":\n"
    "\tmov x9, sp\n"
    "\tstr x9, [x0, #8]\n"
    "\tstr x29, [x0, #0]\n"
    "\tstr x30, [x0, #16]\n"
    "\tstp x19, x20, [x0, #24]\n"
    "\tstp x21, x22, [x0, #40]\n"
    "\tstp x23, x24, [x0, #56]\n"
    "\tstp x25, x26, [x0, #72]\n"
    "\tstp x27, x28, [x0, #88]\n"
    "\tstp d8, d9, [x0, #104]\n"
    "\tstp d10, d11, [x0, #120]\n"
    "\tstp d12, d13, [x0, #136]\n"
    "\tstp d14, d15, [x0, #152]\n"
    "\tmov x0, #0\n"
    "\tret\n"
    EU_SIZE(ergo_unwind_set)
    ".globl " EU_NAME(ergo_unwind_jump) "\n"
    EU_TYPE(ergo_unwind_jump)
    EU_NAME(ergo_unwind_jump) ":\n"
    "\tldp x19, x20, [x0, #24]\n"
    "\tldp x21, x22, [x0, #40]\n"
    "\tldp x23, x24, [x0, #56]\n"
    "\tldp x25, x26, [x0, #72]\n"
    "\tldp x27, x28, [x0, #88]\n"
    "\tldp d8, d9, [x0, #104]\n"
    "\tldp d10, d11, [x0, #120]\n"
    "\tldp d12, d13, [x0, #136]\n"
    "\tldp d14, d15, [x0, #152]\n"
    "\tldr x29, [x0, #0]\n"
    "\tldr x30, [x0, #16]\n"
    "\tldr x9, [x0, #8]\n"
    "\tmov sp, x9\n"
    "\tmov x0, #1\n"
    "\tret\n"
    EU_SIZE(ergo_unwind_jump));

#else
#error "ergo_unwind.c supports amd64 and arm64 only"
#endif

/* ---- unwind table ---- */

static _Atomic(const ErgoUnwindTable *) g_unwind_table = NULL;

void ergo_unwind_register(const ErgoUnwindTable *table) {
    atomic_store_explicit(&g_unwind_table, table, memory_order_release);
}

static const ErgoUnwindSite *unwind_find_site(const ErgoUnwindTable *t, uintptr_t pc) {
    if (t == NULL || t->sites == NULL) {
        return NULL;
    }
    uint32_t lo = 0u;
    uint32_t hi = t->sites_len;
    while (lo < hi) {
        uint32_t mid = lo + (hi - lo) / 2u;
        uintptr_t key = t->sites[mid].ret_pc;
        if (key == pc) {
            return &t->sites[mid];
        }
        if (key < pc) {
            lo = mid + 1u;
        } else {
            hi = mid;
        }
    }
    return NULL;
}

static const ErgoUnwindFunc *unwind_find_func(const ErgoUnwindTable *t, uintptr_t pc) {
    if (t == NULL || t->funcs == NULL) {
        return NULL;
    }
    uint32_t lo = 0u;
    uint32_t hi = t->funcs_len;
    while (lo < hi) {
        uint32_t mid = lo + (hi - lo) / 2u;
        if (t->funcs[mid].start_pc <= pc) {
            lo = mid + 1u;
        } else {
            hi = mid;
        }
    }
    if (lo == 0u) {
        return NULL;
    }
    const ErgoUnwindFunc *f = &t->funcs[lo - 1u];
    if (pc < f->start_pc || pc >= f->end_pc) {
        return NULL;
    }
    return f;
}

static int unwind_slot_live(const ErgoUnwindTable *t, const ErgoUnwindSite *site,
                            const ErgoUnwindFunc *f, uint32_t i) {
    if (i >= f->slots_len) {
        return 0;
    }
    if (f->slots_len <= 63u) {
        return (int)((site->live_bits >> i) & 1u);
    }
    if ((site->live_bits & (1ULL << 63)) == 0u || t->pool == NULL) {
        return 0;
    }
    uint64_t at = site->live_bits & 0x7fffffffffffffffULL;
    uint64_t word = at + (uint64_t)(i / 64u);
    if (at > (uint64_t)t->pool_len || word >= (uint64_t)t->pool_len) {
        return 0;
    }
    return (int)((t->pool[word] >> (i & 63u)) & 1u);
}

static void unwind_drop_slot(uintptr_t fp, const ErgoDropSlot *slot) {
    uintptr_t addr = fp - (uintptr_t)(int64_t)slot->fp_off;
    uintptr_t raw = *(const uintptr_t *)addr;
    switch (slot->drop_kind) {
    case ERGO_DROP_RC:
        if (raw != 0u) {
            ergo_rc_drop((void *)raw, NULL);
        }
        break;
    case ERGO_DROP_DESC:
        if (slot->desc != NULL) {
            ergo_desc_drop(slot->desc, (void *)addr);
        }
        break;
    case ERGO_DROP_HANDLE:
        if (raw != 0u) {
            ergo_handle_drop((void *)raw);
        }
        break;
    case ERGO_DROP_MAP:
        if (raw != 0u) {
            ergo_map_drop((ErgoMap *)raw);
        }
        break;
    case ERGO_DROP_CLOSURE:
        if (raw != 0u) {
            ergo_closure_drop((void *)raw);
        }
        break;
    default:
        break;
    }
    if (slot->drop_kind == ERGO_DROP_DESC && slot->desc != NULL) {
        for (uint32_t j = 0u; j < slot->desc->size; j++) {
            ((uint8_t *)addr)[j] = 0u;
        }
    } else {
        *(uintptr_t *)addr = 0u;
    }
}

static void unwind_drop_frame(const ErgoUnwindTable *t, uintptr_t cur_fp,
                              uintptr_t cur_pc) {
    if (t == NULL || cur_pc == 0u) {
        return;
    }
    const ErgoUnwindSite *site = unwind_find_site(t, cur_pc);
    if (site == NULL) {
        return;
    }
    const ErgoUnwindFunc *f = unwind_find_func(t, cur_pc - 1u);
    if (f == NULL) {
        return;
    }
    for (uint32_t i = 0u; i < f->slots_len; i++) {
        if (!unwind_slot_live(t, site, f, i)) {
            continue;
        }
        uint32_t at = f->slots_first + i;
        if (at >= t->slots_len) {
            continue;
        }
        unwind_drop_slot(cur_fp, &t->slots[at]);
    }
}

/* ---- defect cell ---- */

static _Atomic uint64_t g_defect_occurrence = 0u;

static uint8_t *defect_copy(const void *ptr, int64_t len, int64_t *out_len) {
    if (len < 0 || ptr == NULL) {
        len = 0;
    }
    *out_len = len;
    if (len == 0) {
        return NULL;
    }
    uint8_t *b = (uint8_t *)ergo_alloc((size_t)len + 1u);
    if (b == NULL) {
        *out_len = 0;
        return NULL;
    }
    __builtin_memcpy(b, ptr, (size_t)len);
    b[len] = 0u;
    return b;
}

ErgoDefectCell *ergo_defect_cell_create(const void *msg, int64_t msg_len,
                                        const void *site, int64_t site_len,
                                        const void *task_site, int64_t task_site_len,
                                        int64_t in_action) {
    ErgoDefectCell *cell = (ErgoDefectCell *)ergo_alloc(sizeof(ErgoDefectCell));
    if (cell == NULL) {
        return NULL;
    }
    __builtin_memset(cell, 0, sizeof(ErgoDefectCell));
    atomic_init(&cell->refs, 1u);
    cell->in_action = in_action;
    cell->defect_count = 1;
    cell->cause_count = 1;
    cell->occurrence = atomic_fetch_add_explicit(&g_defect_occurrence, 1u, memory_order_relaxed) + 1u;
    cell->msg = defect_copy(msg, msg_len, &cell->msg_len);
    cell->site = defect_copy(site, site_len, &cell->site_len);
    cell->task_site = defect_copy(task_site, task_site_len, &cell->task_site_len);
    return cell;
}

ErgoDefectCell *ergo_defect_cell_dup(ErgoDefectCell *cell) {
    if (cell == NULL) {
        return NULL;
    }
    (void)atomic_fetch_add_explicit(&cell->refs, 1u, memory_order_relaxed);
    return cell;
}

void ergo_defect_cell_drop(ErgoDefectCell *cell) {
    if (cell == NULL) {
        return;
    }
    uint32_t prev = atomic_fetch_sub_explicit(&cell->refs, 1u, memory_order_acq_rel);
    if (prev != 1u) {
        return;
    }
    if (cell->payload != NULL && cell->payload_desc != NULL) {
        ergo_desc_drop(cell->payload_desc, cell->payload);
    }
    if (cell->payload != NULL) {
        ergo_free(cell->payload);
    }
    if (cell->msg != NULL) {
        ergo_free(cell->msg);
    }
    if (cell->site != NULL) {
        ergo_free(cell->site);
    }
    if (cell->task_site != NULL) {
        ergo_free(cell->task_site);
    }
    if (cell->type_key != NULL) {
        ergo_free(cell->type_key);
    }
    ergo_free(cell);
}

int ergo_defect_cell_set_payload(ErgoDefectCell *cell,
                                 const ErgoTypeDesc *desc,
                                 const void *payload,
                                 const void *type_key,
                                 int64_t type_key_len) {
    if (cell == NULL || desc == NULL || cell->payload_desc != NULL) {
        return -1;
    }
    cell->payload_desc = desc;
    cell->payload_size = desc->size;
    cell->type_key = defect_copy(type_key, type_key_len, &cell->type_key_len);
    if (desc->size > 0u && payload != NULL) {
        cell->payload = ergo_alloc((size_t)desc->size);
        if (cell->payload == NULL) {
            return -1;
        }
        __builtin_memcpy(cell->payload, payload, (size_t)desc->size);
        ergo_desc_dup(desc, cell->payload);
        (void)ergo_desc_share(desc, cell->payload);
    }
    return 0;
}

static int defect_text_eq(const uint8_t *a, int64_t an, const void *b, int64_t bn) {
    if (an < 0) {
        an = 0;
    }
    if (bn < 0) {
        bn = 0;
    }
    if (an != bn) {
        return 0;
    }
    if (an == 0 || b == NULL) {
        return an == 0;
    }
    return __builtin_memcmp(a, b, (size_t)an) == 0;
}

int ergo_defect_cell_has_type(const ErgoDefectCell *cell,
                              const ErgoTypeDesc *desc,
                              const void *type_key,
                              int64_t type_key_len) {
    if (cell == NULL || cell->payload_desc == NULL) {
        return 0;
    }
    if (type_key != NULL || type_key_len > 0) {
        return defect_text_eq(cell->type_key, cell->type_key_len, type_key, type_key_len);
    }
    return desc != NULL && cell->payload_desc == desc;
}

int ergo_defect_cell_as_type(const ErgoDefectCell *cell,
                             const ErgoTypeDesc *desc,
                             const void *type_key,
                             int64_t type_key_len,
                             void *out) {
    if (out == NULL) {
        return ergo_defect_cell_has_type(cell, desc, type_key, type_key_len);
    }
    if (!ergo_defect_cell_has_type(cell, desc, type_key, type_key_len)) {
        if (desc != NULL && desc->size > 0u) {
            __builtin_memset(out, 0, (size_t)desc->size);
        }
        return 0;
    }
    uint64_t n = cell->payload_size;
    if (n > 0u && cell->payload != NULL) {
        __builtin_memcpy(out, cell->payload, (size_t)n);
        if (desc != NULL && desc->nrefs > 0u) {
            ergo_desc_dup(desc, out);
        }
    }
    return 1;
}

void ergo_defect_cell_record(ErgoDefectCell **first, ErgoDefectCell *raised) {
    if (raised == NULL) {
        return;
    }
    if (first == NULL) {
        ergo_defect_cell_drop(raised);
        return;
    }
    if (*first == NULL) {
        if (raised->in_action == 0) {
            raised->in_action = 1;
        }
        *first = raised;
        return;
    }
    if (*first == raised) {
        return;
    }
    (*first)->defect_count += 1;
    (*first)->cause_count += 1;
    ergo_defect_cell_drop(raised);
}

/* ---- frame walk ---- */

static void unwind_run_cleanups(ErgoUnwindCleanup *cleanups, int64_t *len,
                                uintptr_t limit_fp, ErgoDefectCell **first_defect) {
    while (len != NULL && *len > 0) {
        ErgoUnwindCleanup *top = &cleanups[*len - 1];
        if (top->owner_fp > limit_fp) {
            break;
        }
        (*len)--;
        if (top->run == NULL) {
            continue;
        }
        ErgoDefectCell *raised = top->run(top->env);
        if (raised != NULL) {
            ergo_defect_cell_record(first_defect, raised);
        }
    }
}

void ergo_unwind_walk(const ErgoUnwindFrame *boundary,
                      uintptr_t start_fp,
                      uintptr_t start_pc,
                      ErgoUnwindCleanup *cleanups,
                      int64_t *cleanup_len,
                      ErgoDefectCell **first_defect) {
    const ErgoUnwindTable *table =
        atomic_load_explicit(&g_unwind_table, memory_order_acquire);
    uintptr_t cur_fp = start_fp;
    uintptr_t cur_pc = start_pc;
    while (cur_fp != 0u) {
        if ((cur_fp & (uintptr_t)7u) != 0u) {
            break;
        }
        if (boundary != NULL && cur_fp >= boundary->fp) {
            break;
        }
        unwind_run_cleanups(cleanups, cleanup_len, cur_fp, first_defect);
        unwind_drop_frame(table, cur_fp, cur_pc);
        const uintptr_t *saved = (const uintptr_t *)cur_fp;
        uintptr_t next_fp = saved[0];
        uintptr_t next_pc = saved[1];
        if (next_fp <= cur_fp) {
            break;
        }
        cur_pc = next_pc;
        cur_fp = next_fp;
    }
    uintptr_t tail_fp = boundary != NULL ? boundary->fp : UINTPTR_MAX;
    unwind_run_cleanups(cleanups, cleanup_len, tail_fp, first_defect);
}
