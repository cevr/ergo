/* ergo_desc.c: type descriptors (ergo_rt.h): dropping, dup'ing and
   sharing a value by its counted words, hashing and comparing it; the
   cells of elements; and slices of any element type. */

#include "ergo_rc_check.h"

static uint64_t desc_hash_str(const void *v, uint64_t seed);
static bool desc_equal_str(const void *a, const void *b);
static uint64_t desc_hash_f64(const void *v, uint64_t seed);
static bool desc_equal_f64(const void *a, const void *b);
static uint64_t desc_hash_f32(const void *v, uint64_t seed);
static bool desc_equal_f32(const void *a, const void *b);

/* IEEE 754 floats: -0.0 equals +0.0 and hashes as +0.0; NaN equals no
   value, itself included. */
const ErgoTypeDesc ergo_desc_int64 = {1u, 8u, 8u, 0u, 0u, NULL, NULL, NULL, NULL};
const ErgoTypeDesc ergo_desc_uint8 = {2u, 1u, 1u, 0u, 0u, NULL, NULL, NULL, NULL};
const ErgoTypeDesc ergo_desc_bool = {3u, 1u, 1u, 0u, 0u, NULL, NULL, NULL, NULL};
const ErgoTypeDesc ergo_desc_float64 = {4u, 8u, 8u, 0u, 0u, NULL, desc_hash_f64, desc_equal_f64, NULL};
const ErgoTypeDesc ergo_desc_float32 = {6u, 4u, 4u, 0u, 0u, NULL, desc_hash_f32, desc_equal_f32, NULL};
static const ErgoTypeRef desc_str_refs[1] = {{0u, ERGO_REF_CELL, NULL}};
const ErgoTypeDesc ergo_desc_string = {5u, 16u, 8u, 1u, 0u, desc_str_refs, desc_hash_str, desc_equal_str, NULL};

static void *desc_word(void *v, uint32_t off) {
    return *(void **)(void *)((uint8_t *)v + off);
}

void ergo_rc_drop_elems(void *p, const ErgoTypeDesc *elem) {
    if (elem == NULL || elem->nrefs == 0u) {
        ergo_rc_drop(p, NULL);
        return;
    }
    if (p == NULL || !ergo_rc_release(p)) {
        return;
    }
    uint64_t n = ergo_rc_payload_size(p) / elem->size;
    for (uint64_t i = 0; i < n; i++) {
        ergo_desc_drop(elem, (uint8_t *)p + i * elem->size);
    }
    ergo_rc_free(p);
}

/* Every handle cell's payload starts with the routine that drops what it
   holds (ergo_ref.c, ergo_queue.c). */
void ergo_handle_drop(void *h) {
    if (h != NULL) {
        ergo_rc_drop(h, *(ErgoDropFn *)h);
    }
}

/* Closure cell layout (compiler/nb2/emit/call.ergo): word 0 thunk, word 1
   boxed entry, word 2 captures ErgoTypeDesc* (NULL if none counted),
   bytes 24+ the captures tuple. */
static void closure_drop_payload(void *clo) {
    const ErgoTypeDesc *desc = ((const ErgoTypeDesc *const *)clo)[2];
    if (desc != NULL) {
        ergo_desc_drop(desc, (uint8_t *)clo + 24u);
    }
}

void ergo_closure_drop(void *clo) {
    ergo_rc_drop(clo, closure_drop_payload);
}

uint32_t ergo_closure_share(void *clo) {
    if (!ergo_rc_share(clo)) {
        return 0u;
    }
    const ErgoTypeDesc *desc = ((const ErgoTypeDesc *const *)clo)[2];
    if (desc != NULL) {
        (void)ergo_desc_share(desc, (uint8_t *)clo + 24u);
    }
    return 1u;
}

void ergo_desc_drop(const ErgoTypeDesc *d, void *v) {
    for (uint32_t r = 0; r < d->nrefs; r++) {
        const ErgoTypeRef *ref = &d->refs[r];
        uint32_t k = ref->kind & 0xffu;
        if (k == ERGO_REF_UNION) {
            uint8_t tag = *((const uint8_t *)v + ref->offset);
            if (tag == ((ref->kind >> 8) & 0xffu) && ref->elem != NULL) {
                uint32_t pay = (ref->kind >> 16) & 0xffu;
                ergo_desc_drop(ref->elem, (uint8_t *)v + ref->offset + pay);
            }
            continue;
        }
        void *w = desc_word(v, ref->offset);
        switch (k) {
        case ERGO_REF_CELL:
            ergo_rc_drop(w, NULL);
            break;
        case ERGO_REF_ELEMS:
            ergo_rc_drop_elems(w, ref->elem);
            break;
        case ERGO_REF_IFACE:
            /* The box holds one value of the type word 0 names. */
            if (w != NULL) {
                ergo_rc_drop_elems(desc_word(v, ref->offset + 8u), (const ErgoTypeDesc *)w);
            }
            break;
        case ERGO_REF_MAP:
            ergo_map_drop((ErgoMap *)w);
            break;
        case ERGO_REF_HANDLE:
            ergo_handle_drop(w);
            break;
        case ERGO_REF_CLOSURE:
            ergo_closure_drop(w);
            break;
        default:
            break;
        }
    }
}

void ergo_desc_dup(const ErgoTypeDesc *d, void *v) {
    for (uint32_t r = 0; r < d->nrefs; r++) {
        const ErgoTypeRef *ref = &d->refs[r];
        uint32_t k = ref->kind & 0xffu;
        if (k == ERGO_REF_UNION) {
            uint8_t tag = *((const uint8_t *)v + ref->offset);
            if (tag == ((ref->kind >> 8) & 0xffu) && ref->elem != NULL) {
                uint32_t pay = (ref->kind >> 16) & 0xffu;
                ergo_desc_dup(ref->elem, (uint8_t *)v + ref->offset + pay);
            }
            continue;
        }
        uint32_t off = k == ERGO_REF_IFACE ? ref->offset + 8u : ref->offset;
        (void)ergo_rc_dup(desc_word(v, off));
    }
}

/* Marks the cell p shared and, when it was not yet, walks its n values of
   type elem: a cell already shared was walked when it was marked. */
static uint32_t desc_share_cell(void *p, const ErgoTypeDesc *elem) {
    if (!ergo_rc_share(p)) {
        return 0u;
    }
    if (elem != NULL && elem->nrefs != 0u) {
        uint64_t n = ergo_rc_payload_size(p) / elem->size;
        for (uint64_t i = 0; i < n; i++) {
            (void)ergo_desc_share(elem, (uint8_t *)p + i * elem->size);
        }
    }
    return 1u;
}

uint32_t ergo_desc_share(const ErgoTypeDesc *d, void *v) {
    uint32_t any = 0u;
    for (uint32_t r = 0; r < d->nrefs; r++) {
        const ErgoTypeRef *ref = &d->refs[r];
        uint32_t k = ref->kind & 0xffu;
        if (k == ERGO_REF_UNION) {
            uint8_t tag = *((const uint8_t *)v + ref->offset);
            if (tag == ((ref->kind >> 8) & 0xffu) && ref->elem != NULL) {
                uint32_t pay = (ref->kind >> 16) & 0xffu;
                any |= ergo_desc_share(ref->elem, (uint8_t *)v + ref->offset + pay);
            }
            continue;
        }
        void *w = desc_word(v, ref->offset);
        switch (k) {
        case ERGO_REF_CELL:
            any |= desc_share_cell(w, NULL);
            break;
        case ERGO_REF_ELEMS:
            any |= desc_share_cell(w, ref->elem);
            break;
        case ERGO_REF_IFACE:
            if (w != NULL) {
                any |= desc_share_cell(desc_word(v, ref->offset + 8u), (const ErgoTypeDesc *)w);
            }
            break;
        case ERGO_REF_MAP:
            any |= ergo_map_share((ErgoMap *)w);
            break;
        case ERGO_REF_HANDLE:
            /* A handle's cell is shared from its birth (ergo_ref.c). */
            break;
        case ERGO_REF_CLOSURE:
            any |= ergo_closure_share(w);
            break;
        default:
            break;
        }
    }
    return any;
}

/* wyhash's mix: the 128-bit product's halves folded. */
static uint64_t desc_mix(uint64_t a, uint64_t b) {
    __uint128_t r = (__uint128_t)a * (__uint128_t)b;
    return (uint64_t)r ^ (uint64_t)(r >> 64);
}

static uint64_t desc_hash_bytes(const uint8_t *p, uint64_t n, uint64_t seed) {
    uint64_t h = seed ^ desc_mix(n ^ 0xa0761d6478bd642full, 0xe7037ed1a0b428dbull);
    uint64_t i = 0;
    for (; i + 8u <= n; i += 8u) {
        uint64_t w;
        __builtin_memcpy(&w, p + i, 8u);
        h = desc_mix(h ^ w, 0x8ebc6af09c88c6e3ull);
    }
    uint64_t t = 0;
    for (uint64_t k = 0; i + k < n; k++) {
        t |= (uint64_t)p[i + k] << (8u * k);
    }
    return desc_mix(h ^ t, 0x589965cc75374cc3ull);
}

static uint64_t desc_hash_str(const void *v, uint64_t seed) {
    const ErgoStr *s = (const ErgoStr *)v;
    return desc_hash_bytes(s->ptr, (uint64_t)s->len, seed);
}

static bool desc_equal_str(const void *a, const void *b) {
    const ErgoStr *x = (const ErgoStr *)a;
    const ErgoStr *y = (const ErgoStr *)b;
    if (x->len != y->len) {
        return false;
    }
    return x->len == 0 || x->ptr == y->ptr || __builtin_memcmp(x->ptr, y->ptr, (size_t)x->len) == 0;
}

static uint64_t desc_hash_f64(const void *v, uint64_t seed) {
    uint64_t bits = 0u;
    __builtin_memcpy(&bits, v, 8u);
    if (bits == 0x8000000000000000ull) {
        bits = 0u;
    }
    return desc_hash_bytes((const uint8_t *)&bits, 8u, seed);
}

static bool desc_equal_f64(const void *a, const void *b) {
    double x = 0.0, y = 0.0;
    __builtin_memcpy(&x, a, 8u);
    __builtin_memcpy(&y, b, 8u);
    return x == y;
}

static uint64_t desc_hash_f32(const void *v, uint64_t seed) {
    uint32_t bits = 0u;
    __builtin_memcpy(&bits, v, 4u);
    if (bits == 0x80000000u) {
        bits = 0u;
    }
    return desc_hash_bytes((const uint8_t *)&bits, 4u, seed);
}

static bool desc_equal_f32(const void *a, const void *b) {
    float x = 0.0f, y = 0.0f;
    __builtin_memcpy(&x, a, 4u);
    __builtin_memcpy(&y, b, 4u);
    return x == y;
}

uint64_t ergo_desc_hash(const ErgoTypeDesc *d, const void *v, uint64_t seed) {
    if (d->hash != NULL) {
        return d->hash(v, seed);
    }
    return desc_hash_bytes((const uint8_t *)v, d->size, seed);
}

bool ergo_desc_equal(const ErgoTypeDesc *d, const void *a, const void *b) {
    if (d->equal != NULL) {
        return d->equal(a, b);
    }
    return __builtin_memcmp(a, b, d->size) == 0;
}

/* Slices */

static __attribute__((noreturn, cold)) void slice_defect(const char *msg) {
    int64_t n = 0;
    while (msg[n] != 0) {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)msg, n);
    ergo_sys_exit(2);
}

static int slice_itoa(int64_t v, char *out) {
    char buf[24];
    int n = 0;
    uint64_t u = v < 0 ? (uint64_t)0 - (uint64_t)v : (uint64_t)v;
    do {
        buf[n++] = (char)('0' + (u % 10u));
        u /= 10u;
    } while (u != 0u);
    int k = 0;
    if (v < 0) {
        out[k++] = '-';
    }
    while (n > 0) {
        out[k++] = buf[--n];
    }
    return k;
}

static int64_t desc_fmt_bytes(const uint8_t *src, int64_t n, uint8_t *buf, int64_t cap) {
    if (buf != NULL && cap > 0) {
        int64_t take = n < cap ? n : cap;
        if (take > 0) {
            __builtin_memcpy(buf, src, (size_t)take);
        }
    }
    return n;
}

int64_t ergo_desc_format(const ErgoTypeDesc *d, const void *v, uint8_t *buf, int64_t cap) {
    if (d == NULL) {
        return desc_fmt_bytes((const uint8_t *)"<nil>", 5, buf, cap);
    }
    if ((d->flags & ERGO_DESC_FLAG_REDACTED) != 0u) {
        return desc_fmt_bytes((const uint8_t *)ERGO_REDACTED_TEXT, 10, buf, cap);
    }
    if (v == NULL) {
        return desc_fmt_bytes((const uint8_t *)"<nil>", 5, buf, cap);
    }
    if (d->id == 1u) {
        char tmp[24];
        int64_t n = (int64_t)slice_itoa(*(const int64_t *)v, tmp);
        return desc_fmt_bytes((const uint8_t *)tmp, n, buf, cap);
    }
    if (d->id == 2u) {
        char tmp[24];
        int64_t n = (int64_t)slice_itoa((int64_t)(*(const uint8_t *)v), tmp);
        return desc_fmt_bytes((const uint8_t *)tmp, n, buf, cap);
    }
    if (d->id == 3u) {
        if (*(const uint8_t *)v != 0u) {
            return desc_fmt_bytes((const uint8_t *)"true", 4, buf, cap);
        }
        return desc_fmt_bytes((const uint8_t *)"false", 5, buf, cap);
    }
    if (d->id == 5u) {
        const ErgoStr *s = (const ErgoStr *)v;
        return desc_fmt_bytes(s->ptr, s->len, buf, cap);
    }
    if (d->nrefs == 1u && (d->refs[0].kind & 0xffu) == ERGO_REF_IFACE && d->refs[0].offset == 0u) {
        const ErgoTypeDesc *inner = *(const ErgoTypeDesc *const *)v;
        const void *box = *(const void *const *)((const uint8_t *)v + 8u);
        return ergo_desc_format(inner, box, buf, cap);
    }
    return desc_fmt_bytes((const uint8_t *)"{...}", 5, buf, cap);
}

/* Go's message: "slice bounds out of range [:j] with capacity c" when j
   passes the capacity, else "[i:j]". */
static __attribute__((noreturn, cold)) void slice_bounds(int64_t i, int64_t j, int64_t cap) {
    char msg[160];
    int k = 0;
    const char *head = "panic: runtime error: slice bounds out of range [";
    for (const char *c = head; *c != 0; c++) {
        msg[k++] = *c;
    }
    if (j < 0 || j > cap) {
        msg[k++] = ':';
        k += slice_itoa(j, msg + k);
        const char *mid = "] with capacity ";
        for (const char *c = mid; *c != 0; c++) {
            msg[k++] = *c;
        }
        k += slice_itoa(cap, msg + k);
    } else {
        k += slice_itoa(i, msg + k);
        msg[k++] = ':';
        k += slice_itoa(j, msg + k);
        msg[k++] = ']';
    }
    msg[k++] = '\n';
    msg[k] = 0;
    ergo_exit_defect((const uint8_t *)msg, (int64_t)k);
}

static void *slice_block(int64_t cap, const ErgoTypeDesc *elem) {
    uint64_t bytes;
    if (cap < 0 || __builtin_mul_overflow((uint64_t)cap, (uint64_t)elem->size, &bytes)) {
        slice_defect("fatal error: runtime: out of memory\n");
    }
    void *p = ergo_rc_alloc(bytes == 0u ? 1u : bytes, 0u, 0u);
    if (p == NULL) {
        slice_defect("fatal error: runtime: out of memory\n");
    }
    return p;
}

/* Copies n values of elem from src to dst, each dup'd. */
static void slice_copy_dup(uint8_t *dst, const uint8_t *src, int64_t n, const ErgoTypeDesc *elem) {
    if (n <= 0) {
        return;
    }
    __builtin_memcpy(dst, src, (size_t)n * elem->size);
    if (elem->nrefs != 0u) {
        for (int64_t i = 0; i < n; i++) {
            ergo_desc_dup(elem, dst + (uint64_t)i * elem->size);
        }
    }
}

/* Drops the values of the block p from slot len to its end. */
static void slice_drop_tail(uint8_t *p, int64_t len, const ErgoTypeDesc *elem) {
    if (elem->nrefs == 0u) {
        return;
    }
    uint64_t n = ergo_rc_payload_size(p) / elem->size;
    for (uint64_t i = (uint64_t)len; i < n; i++) {
        ergo_desc_drop(elem, p + i * elem->size);
    }
}

ErgoSlice ergo_slice_append(ErgoSlice s, const ErgoTypeDesc *elem, const void *src, int64_t n) {
    if (n <= 0) {
        return s;
    }
    uint64_t size = elem->size;
    bool unique = s.ptr != NULL && ergo_rc_is_unique(s.ptr);
    if (!(unique && n <= ergo_slice_room(s.ptr, s.cap, size) - s.len)) {
        int64_t need;
        if (__builtin_add_overflow(s.len, n, &need)) {
            slice_defect("fatal error: runtime: out of memory\n");
        }
        /* A slice of an element of no size grows to exactly need, as
           Go's growslice gives it (et.Size_ == 0: cap newLen): it takes
           no memory (std/dense's Put is written on this rule). */
        int64_t c = (n <= s.cap - s.len) ? s.cap : (size == 0u ? need : ergo_std_grown(s.cap, need));
        uint8_t *q = slice_block(c, elem);
        if (unique) {
            /* The values move: the old block is freed without dropping
               them, after the values past s's length (a longer view's,
               dropped since) are dropped. */
            __builtin_memcpy(q, s.ptr, (size_t)s.len * size);
            (void)ergo_rc_release(s.ptr);
            slice_drop_tail((uint8_t *)s.ptr, s.len, elem);
            ergo_rc_free(s.ptr);
        } else {
            slice_copy_dup(q, (const uint8_t *)s.ptr, s.len, elem);
            ergo_rc_drop_elems(s.ptr, elem);
        }
        s.ptr = q;
        s.cap = c;
    }
    uint8_t *at = (uint8_t *)s.ptr + (uint64_t)s.len * size;
    if (elem->nrefs != 0u) {
        /* A slot past the length holds zero, or a value a longer view of
           this block left (that view since dropped): it goes now. */
        for (int64_t k = 0; k < n; k++) {
            ergo_desc_drop(elem, at + (uint64_t)k * size);
        }
    }
    __builtin_memmove(at, src, (size_t)n * size);
    if (elem->nrefs != 0u && (ergo_rc_flags(s.ptr) & ERGO_RC_FLAG_SHARED) != 0u) {
        /* A share walk stops at a cell already marked, so what a marked
           block takes in is marked here, where it is stored. */
        for (int64_t k = 0; k < n; k++) {
            (void)ergo_desc_share(elem, at + (uint64_t)k * size);
        }
    }
    s.len += n;
    return s;
}

ErgoSlice ergo_slice_sub(ErgoSlice s, const ErgoTypeDesc *elem, int64_t i, int64_t j) {
    if (j < 0 || j > s.cap || i < 0 || i > j) {
        slice_bounds(i, j, s.cap);
    }
    ErgoSlice r;
    if (i == 0) {
        r.ptr = ergo_rc_dup(s.ptr);
        r.len = j;
        r.cap = s.cap;
        return r;
    }
    /* The block holds the j - i values alone; the capacity stays s.cap - i
       (ergo_slice_room). */
    r.len = j - i;
    r.cap = s.cap - i;
    if (j == i) {
        r.ptr = NULL;
        return r;
    }
    uint8_t *q = slice_block(j - i, elem);
    slice_copy_dup(q, (const uint8_t *)s.ptr + (uint64_t)i * elem->size, j - i, elem);
    r.ptr = q;
    return r;
}