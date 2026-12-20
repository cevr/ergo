/* ergo_slots.c: ui.GroupArgs, the columnar typed-slot handle
   (runtime/v1/ui_args.go, the Go oracle), and ui's step trace hooks
   (runtime/v1/trace.go). A handle is a counted cell whose payload starts
   with its drop routine (ergo_slots_drop_payload). Logical slots are
   0-based sequential ids with a LIFO free stack; each distinct type's
   values live unboxed in a contiguous byte column with its own row free
   stack, so Same, same-type Set and Free+Put reuse no memory. The handle
   is single-task (a Frame's), so it has no lock. */

#include "ergo_rt.h"
#include "ergo_os.h"

/* Declared in ergo_rt.h once the native externs unit exports them. */
void *ergo_slots_new(void);
int64_t ergo_slots_put(void *h, const ErgoTypeDesc *desc, const void *a);
bool ergo_slots_same(void *h, const ErgoTypeDesc *desc, int64_t slot, const void *a);
void ergo_slots_set(void *h, const ErgoTypeDesc *desc, int64_t slot, const void *a);
bool ergo_slots_has(void *h, const ErgoTypeDesc *desc, int64_t slot);
void ergo_slots_at(void *out, void *h, const ErgoTypeDesc *desc, int64_t slot);
void ergo_slots_free(void *h, int64_t slot);
int64_t ergo_slots_held(void *h);
void ergo_slots_drop_payload(void *h);
bool ergo_ui_traced(void);
void ergo_ui_trace_step(ErgoStr line);

typedef struct ErgoSlotCol {
    const ErgoTypeDesc *desc;
    uint8_t *data;
    uint32_t *free;
    uint32_t len;
    uint32_t cap;
    uint32_t nfree;
    uint32_t stride;
} ErgoSlotCol;

typedef struct ErgoSlotEntry {
    const ErgoTypeDesc *desc;
    uint32_t col;
    uint32_t row;
} ErgoSlotEntry;

typedef struct ErgoSlots {
    ErgoDropFn drop;
    ErgoSlotEntry *slots;
    int64_t *free;
    ErgoSlotCol *cols;
    uint32_t nslots;
    uint32_t slots_cap;
    uint32_t nfree;
    uint32_t ncols;
    uint32_t cols_cap;
    uint32_t last_col;
} ErgoSlots;

static _Noreturn void slots_oom(void) {
    static const char msg[] = "fatal error: runtime: out of memory\n";
    (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1u));
    ergo_sys_exit(2);
}

static uint8_t *slots_col_ptr(const ErgoSlotCol *c, uint32_t row) {
    if (c->stride == 0u) {
        return NULL;
    }
    return c->data + (uint64_t)row * (uint64_t)c->stride;
}

static void slots_grow_slots(ErgoSlots *m, uint32_t need) {
    if (need <= m->slots_cap) {
        return;
    }
    uint32_t cap = m->slots_cap == 0u ? 4u : m->slots_cap;
    while (cap < need) {
        if (cap > UINT32_MAX / 2u) {
            cap = need;
            break;
        }
        cap *= 2u;
    }
    ErgoSlotEntry *ns = (ErgoSlotEntry *)ergo_alloc((size_t)cap * sizeof *ns);
    int64_t *nf = (int64_t *)ergo_alloc((size_t)cap * sizeof *nf);
    if (ns == NULL || nf == NULL) {
        slots_oom();
    }
    if (m->nslots > 0u) {
        __builtin_memcpy(ns, m->slots, (size_t)m->nslots * sizeof *ns);
    }
    if (m->nfree > 0u) {
        __builtin_memcpy(nf, m->free, (size_t)m->nfree * sizeof *nf);
    }
    if (m->slots != NULL) {
        ergo_free(m->slots);
    }
    if (m->free != NULL) {
        ergo_free(m->free);
    }
    m->slots = ns;
    m->free = nf;
    m->slots_cap = cap;
}

static uint32_t slots_col_new(ErgoSlots *m, const ErgoTypeDesc *desc) {
    if (m->ncols == m->cols_cap) {
        uint32_t cap = m->cols_cap == 0u ? 4u : m->cols_cap;
        if (cap > UINT32_MAX / 2u) {
            slots_oom();
        }
        cap *= 2u;
        ErgoSlotCol *q = (ErgoSlotCol *)ergo_alloc((size_t)cap * sizeof *q);
        if (q == NULL) {
            slots_oom();
        }
        if (m->ncols > 0u) {
            __builtin_memcpy(q, m->cols, (size_t)m->ncols * sizeof *q);
        }
        if (m->cols != NULL) {
            ergo_free(m->cols);
        }
        m->cols = q;
        m->cols_cap = cap;
    }
    uint32_t ci = m->ncols++;
    ErgoSlotCol *c = &m->cols[ci];
    c->desc = desc;
    c->data = NULL;
    c->free = NULL;
    c->len = 0u;
    c->cap = 0u;
    c->nfree = 0u;
    c->stride = desc->size;
    m->last_col = ci;
    return ci;
}

static uint32_t slots_col_find(ErgoSlots *m, const ErgoTypeDesc *desc) {
    if (m->ncols > 0u && m->last_col < m->ncols && m->cols[m->last_col].desc->id == desc->id) {
        return m->last_col;
    }
    for (uint32_t i = 0u; i < m->ncols; i++) {
        if (m->cols[i].desc->id == desc->id) {
            m->last_col = i;
            return i;
        }
    }
    return slots_col_new(m, desc);
}

static void slots_col_grow(ErgoSlotCol *c, uint32_t need) {
    if (need <= c->cap) {
        return;
    }
    uint32_t cap = c->cap == 0u ? 4u : c->cap;
    while (cap < need) {
        if (cap > UINT32_MAX / 2u) {
            cap = need;
            break;
        }
        cap *= 2u;
    }
    uint8_t *nd = NULL;
    if (c->stride > 0u) {
        uint64_t bytes = (uint64_t)cap * (uint64_t)c->stride;
        if (bytes > (uint64_t)SIZE_MAX) {
            slots_oom();
        }
        nd = (uint8_t *)ergo_alloc((size_t)bytes);
        if (nd == NULL) {
            slots_oom();
        }
        if (c->data != NULL && c->len > 0u) {
            __builtin_memcpy(nd, c->data, (size_t)((uint64_t)c->len * (uint64_t)c->stride));
        }
        if (c->data != NULL) {
            ergo_free(c->data);
        }
    }
    uint32_t *nf = (uint32_t *)ergo_alloc((size_t)cap * sizeof *nf);
    if (nf == NULL) {
        slots_oom();
    }
    if (c->free != NULL && c->nfree > 0u) {
        __builtin_memcpy(nf, c->free, (size_t)c->nfree * sizeof *nf);
    }
    if (c->free != NULL) {
        ergo_free(c->free);
    }
    c->data = nd;
    c->free = nf;
    c->cap = cap;
}

static uint32_t slots_col_take_row(ErgoSlotCol *c) {
    if (c->nfree > 0u) {
        return c->free[--c->nfree];
    }
    if (c->len == UINT32_MAX) {
        slots_oom();
    }
    uint32_t row = c->len;
    if (row >= c->cap) {
        slots_col_grow(c, row + 1u);
    }
    c->len = row + 1u;
    return row;
}

static void slots_col_give_row(ErgoSlotCol *c, uint32_t row) {
    if (c->nfree >= c->cap) {
        slots_oom();
    }
    c->free[c->nfree++] = row;
}

void *ergo_slots_new(void) {
    ErgoSlots *m = (ErgoSlots *)ergo_rc_alloc((uint64_t)sizeof(ErgoSlots), 0u, 0u);
    if (m == NULL) {
        slots_oom();
    }
    m->drop = ergo_slots_drop_payload;
    m->slots = NULL;
    m->free = NULL;
    m->cols = NULL;
    m->nslots = 0u;
    m->slots_cap = 0u;
    m->nfree = 0u;
    m->ncols = 0u;
    m->cols_cap = 0u;
    m->last_col = 0u;
    return m;
}

int64_t ergo_slots_put(void *h, const ErgoTypeDesc *desc, const void *a) {
    ErgoSlots *m = (ErgoSlots *)h;
    if (m == NULL || desc == NULL) {
        return -1;
    }
    int64_t slot;
    if (m->nfree > 0u) {
        slot = m->free[--m->nfree];
    } else {
        if (m->nslots == UINT32_MAX) {
            slots_oom();
        }
        slots_grow_slots(m, m->nslots + 1u);
        slot = (int64_t)m->nslots;
        m->nslots++;
    }
    uint32_t ci = slots_col_find(m, desc);
    ErgoSlotCol *c = &m->cols[ci];
    uint32_t row = slots_col_take_row(c);
    uint8_t *dst = slots_col_ptr(c, row);
    if (desc->size > 0u) {
        if (a != NULL) {
            __builtin_memcpy(dst, a, (size_t)desc->size);
        } else {
            __builtin_memset(dst, 0, (size_t)desc->size);
        }
    }
    ergo_desc_dup(desc, dst);
    ErgoSlotEntry *e = &m->slots[slot];
    e->desc = desc;
    e->col = ci;
    e->row = row;
    return slot;
}

bool ergo_slots_same(void *h, const ErgoTypeDesc *desc, int64_t slot, const void *a) {
    const ErgoSlots *m = (const ErgoSlots *)h;
    if (m == NULL || desc == NULL || slot < 0 || (uint64_t)slot >= (uint64_t)m->nslots) {
        return false;
    }
    const ErgoSlotEntry *e = &m->slots[slot];
    if (e->desc == NULL) {
        return false;
    }
    if (!(e->desc == desc || e->desc->id == desc->id)) {
        return false;
    }
    if (desc->size == 0u) {
        uint8_t z = 0u;
        return ergo_desc_equal(desc, &z, &z);
    }
    if (a == NULL) {
        return false;
    }
    const uint8_t *stored = slots_col_ptr(&m->cols[e->col], e->row);
    return ergo_desc_equal(desc, stored, a);
}

void ergo_slots_set(void *h, const ErgoTypeDesc *desc, int64_t slot, const void *a) {
    ErgoSlots *m = (ErgoSlots *)h;
    if (m == NULL || desc == NULL || slot < 0 || (uint64_t)slot >= (uint64_t)m->nslots) {
        return;
    }
    ErgoSlotEntry *e = &m->slots[slot];
    if (e->desc != NULL && e->desc->id == desc->id) {
        uint8_t *dst = slots_col_ptr(&m->cols[e->col], e->row);
        ergo_desc_dup(desc, (void *)a);
        ergo_desc_drop(e->desc, dst);
        if (desc->size > 0u && a != dst) {
            __builtin_memmove(dst, a, (size_t)desc->size);
        }
        return;
    }
    if (e->desc != NULL) {
        uint32_t old_ci = e->col;
        uint32_t old_row = e->row;
        uint8_t *old = slots_col_ptr(&m->cols[old_ci], old_row);
        uint32_t ci = slots_col_find(m, desc);
        ErgoSlotCol *c = &m->cols[ci];
        uint32_t row = slots_col_take_row(c);
        uint8_t *dst = slots_col_ptr(c, row);
        if (desc->size > 0u) {
            if (a != NULL) {
                __builtin_memcpy(dst, a, (size_t)desc->size);
            } else {
                __builtin_memset(dst, 0, (size_t)desc->size);
            }
        }
        ergo_desc_dup(desc, dst);
        ergo_desc_drop(e->desc, old);
        slots_col_give_row(&m->cols[old_ci], old_row);
        e->desc = desc;
        e->col = ci;
        e->row = row;
        return;
    }
    for (uint32_t i = 0u; i < m->nfree; i++) {
        if (m->free[i] == slot) {
            m->free[i] = m->free[m->nfree - 1u];
            m->nfree--;
            break;
        }
    }
    uint32_t ci = slots_col_find(m, desc);
    ErgoSlotCol *c = &m->cols[ci];
    uint32_t row = slots_col_take_row(c);
    uint8_t *dst = slots_col_ptr(c, row);
    if (desc->size > 0u) {
        if (a != NULL) {
            __builtin_memcpy(dst, a, (size_t)desc->size);
        } else {
            __builtin_memset(dst, 0, (size_t)desc->size);
        }
    }
    ergo_desc_dup(desc, dst);
    e->desc = desc;
    e->col = ci;
    e->row = row;
}

bool ergo_slots_has(void *h, const ErgoTypeDesc *desc, int64_t slot) {
    const ErgoSlots *m = (const ErgoSlots *)h;
    if (m == NULL || desc == NULL || slot < 0 || (uint64_t)slot >= (uint64_t)m->nslots) {
        return false;
    }
    const ErgoSlotEntry *e = &m->slots[slot];
    return e->desc != NULL && (e->desc == desc || e->desc->id == desc->id);
}

void ergo_slots_at(void *out, void *h, const ErgoTypeDesc *desc, int64_t slot) {
    uint8_t *o = (uint8_t *)out;
    if (desc != NULL && desc->size > 0u && o != NULL) {
        __builtin_memset(o, 0, (size_t)desc->size);
    }
    const ErgoSlots *m = (const ErgoSlots *)h;
    if (m == NULL || desc == NULL || o == NULL || slot < 0 || (uint64_t)slot >= (uint64_t)m->nslots) {
        return;
    }
    const ErgoSlotEntry *e = &m->slots[slot];
    if (e->desc == NULL || !(e->desc == desc || e->desc->id == desc->id)) {
        return;
    }
    if (desc->size > 0u) {
        const uint8_t *src = slots_col_ptr(&m->cols[e->col], e->row);
        __builtin_memcpy(o, src, (size_t)desc->size);
    }
    ergo_desc_dup(desc, o);
}

void ergo_slots_free(void *h, int64_t slot) {
    ErgoSlots *m = (ErgoSlots *)h;
    if (m == NULL || slot < 0 || (uint64_t)slot >= (uint64_t)m->nslots) {
        return;
    }
    ErgoSlotEntry *e = &m->slots[slot];
    if (e->desc == NULL) {
        return;
    }
    ErgoSlotCol *c = &m->cols[e->col];
    uint8_t *p = slots_col_ptr(c, e->row);
    ergo_desc_drop(e->desc, p);
    slots_col_give_row(c, e->row);
    e->desc = NULL;
    e->col = 0u;
    e->row = 0u;
    if (m->nfree >= m->slots_cap) {
        slots_oom();
    }
    m->free[m->nfree++] = slot;
}

int64_t ergo_slots_held(void *h) {
    const ErgoSlots *m = (const ErgoSlots *)h;
    if (m == NULL) {
        return 0;
    }
    return (int64_t)m->nslots - (int64_t)m->nfree;
}

void ergo_slots_drop_payload(void *h) {
    ErgoSlots *m = (ErgoSlots *)h;
    if (m == NULL) {
        return;
    }
    for (uint32_t i = 0u; i < m->nslots; i++) {
        ErgoSlotEntry *e = &m->slots[i];
        if (e->desc == NULL) {
            continue;
        }
        uint8_t *p = slots_col_ptr(&m->cols[e->col], e->row);
        ergo_desc_drop(e->desc, p);
        e->desc = NULL;
    }
    for (uint32_t i = 0u; i < m->ncols; i++) {
        ErgoSlotCol *c = &m->cols[i];
        if (c->data != NULL) {
            ergo_free(c->data);
        }
        if (c->free != NULL) {
            ergo_free(c->free);
        }
        c->data = NULL;
        c->free = NULL;
    }
    if (m->cols != NULL) {
        ergo_free(m->cols);
    }
    if (m->slots != NULL) {
        ergo_free(m->slots);
    }
    if (m->free != NULL) {
        ergo_free(m->free);
    }
    m->cols = NULL;
    m->slots = NULL;
    m->free = NULL;
    m->ncols = 0u;
    m->nslots = 0u;
    m->nfree = 0u;
}

/* ---- ui step trace ---- */

static _Atomic int32_t slots_trace_state = 0;
static ErgoLock slots_trace_lock = ERGO_LOCK_INIT;
static int32_t slots_trace_fd = -1;
static bool slots_trace_opened = false;

bool ergo_ui_traced(void) {
    int32_t s = atomic_load_explicit(&slots_trace_state, memory_order_relaxed);
    if (s == 0) {
        const char *p = ergo_os_env("ERGO_TRACE");
        s = (p != NULL && p[0] != '\0') ? 2 : 1;
        atomic_store_explicit(&slots_trace_state, s, memory_order_relaxed);
    }
    return s == 2;
}

static void slots_trace_write(int32_t fd, const uint8_t *p, int64_t n) {
    int64_t off = 0;
    while (off < n) {
        int64_t r = ergo_sys_write(fd, p + off, (size_t)(n - off));
        if (r == -ERGO_SYS_EINTR) {
            continue;
        }
        if (r <= 0) {
            return;
        }
        off += r;
    }
}

static int64_t slots_trace_json(uint8_t *out, ErgoStr line) {
    static const char prefix[] = "{\"kind\":\"step\",\"step\":\"";
    static const char suffix[] = "\"}\n";
    static const char hex[] = "0123456789abcdef";
    int64_t k = 0;
    for (size_t i = 0; i + 1u < sizeof prefix; i++) {
        out[k++] = (uint8_t)prefix[i];
    }
    for (int64_t i = 0; i < line.len; i++) {
        uint8_t b = line.ptr[i];
        switch (b) {
        case '"':
            out[k++] = '\\';
            out[k++] = '"';
            break;
        case '\\':
            out[k++] = '\\';
            out[k++] = '\\';
            break;
        case '\b':
            out[k++] = '\\';
            out[k++] = 'b';
            break;
        case '\f':
            out[k++] = '\\';
            out[k++] = 'f';
            break;
        case '\n':
            out[k++] = '\\';
            out[k++] = 'n';
            break;
        case '\r':
            out[k++] = '\\';
            out[k++] = 'r';
            break;
        case '\t':
            out[k++] = '\\';
            out[k++] = 't';
            break;
        default:
            if (b < 0x20u) {
                out[k++] = '\\';
                out[k++] = 'u';
                out[k++] = '0';
                out[k++] = '0';
                out[k++] = (uint8_t)hex[b >> 4];
                out[k++] = (uint8_t)hex[b & 0x0fu];
            } else {
                out[k++] = b;
            }
            break;
        }
    }
    for (size_t i = 0; i + 1u < sizeof suffix; i++) {
        out[k++] = (uint8_t)suffix[i];
    }
    return k;
}

void ergo_ui_trace_step(ErgoStr line) {
    if (!ergo_ui_traced()) {
        return;
    }
    if (line.len < 0 || (line.len > 0 && line.ptr == NULL)) {
        return;
    }
    uint64_t cap = 64u + (uint64_t)line.len * 6u;
    uint8_t *buf = (uint8_t *)ergo_alloc((size_t)cap);
    if (buf == NULL) {
        return;
    }
    int64_t n = slots_trace_json(buf, line);
    ergo_lock(&slots_trace_lock);
    if (!slots_trace_opened) {
        const char *path = ergo_os_env("ERGO_TRACE");
        if (path != NULL && path[0] != '\0') {
            int64_t fd = ergo_sys_open(path, 1 | 0100 | 02000 | 02000000, 0666u);
            if (fd >= 0) {
                static const char head[] = "{\"dropped\":0}\n";
                slots_trace_write((int32_t)fd, (const uint8_t *)head, (int64_t)(sizeof head - 1u));
                slots_trace_fd = (int32_t)fd;
                slots_trace_opened = true;
            }
        }
    }
    if (slots_trace_fd >= 0) {
        slots_trace_write(slots_trace_fd, buf, n);
    }
    ergo_unlock(&slots_trace_lock);
    ergo_free(buf);
}
