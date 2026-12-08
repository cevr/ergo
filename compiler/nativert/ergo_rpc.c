/* ergo_rpc.c: std rpc's request text (RPC-HOST-NATIVE): the id counter
   and the body of one Request, Effect RPC's wire envelope. Each answers
   what its Go route twin in runtime/v1/rpc answers, and the law that
   holds them equal is compiler/nativert/kernelcheck's
   TestNativeHostKernelsAgreeWithGo.

   A string is two words (ergo_rt.h's ErgoStr), a fresh string is a
   reference-counted block the caller owns, and a panic is
   ergo_assert_failed's report. */

#include "ergo_rt.h"

enum { RPC_BYTES = 0x5354u };

/* Go's strconv.FormatUint(v, 10) of a uint64 in an ASCII decimal string:
   the digits are written back to front at out[0..24). */
static int64_t rpc_uitoa(uint64_t v, uint8_t out[24]) {
    uint8_t tmp[24];
    int k = 0;
    do {
        tmp[k++] = (uint8_t)('0' + (uint8_t)(v % 10u));
        v /= 10u;
    } while (v != 0u);
    for (int i = 0; i < k; i++) {
        out[i] = tmp[k - 1 - i];
    }
    return k;
}

/* A fatal error is written as it is and runs no exit action, as Go's:
   ergo_std.c's std_defect of a "fatal error" text. */
static _Noreturn void rpc_oom(void) {
    static const char msg[] = "fatal error: runtime: out of memory\n";
    (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1u));
    ergo_sys_exit(2);
}

static uint8_t *rpc_block(int64_t cap) {
    if (cap < 0) {
        rpc_oom();
    }
    uint8_t *q = ergo_rc_alloc((uint64_t)(cap == 0 ? 1 : cap), RPC_BYTES, 0u);
    if (q == NULL) {
        rpc_oom();
    }
    return q;
}

static ErgoStr rpc_text(const uint8_t *p, int64_t n) {
    uint8_t *q = rpc_block(n);
    for (int64_t i = 0; i < n; i++) {
        q[i] = p[i];
    }
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

/* rpcIDs numbers the Requests of this process's clients, from 0, as
   Effect's default id generator counts (runtime/v1/rpc/rpc.go). */
static _Atomic(uint64_t) rpc_ids;

/* Go's RPCNextID: the next id in decimal, counted from 0. */
ErgoStr ergo_rpc_next_id(void);

ErgoStr ergo_rpc_next_id(void) {
    uint64_t v = atomic_fetch_add_explicit(&rpc_ids, 1u, memory_order_seq_cst);
    uint8_t dig[24];
    int64_t n = rpc_uitoa(v, dig);
    return rpc_text(dig, n);
}

/* rpc_decode_rune is Go's utf8.DecodeRuneInString: the rune at p[0..n),
   its size in bytes, and (0xFFFD, 1) for the first byte when the bytes
   there are not UTF-8 (an overlong form, a surrogate, a value past
   U+10FFFF, a lead with no continuations). */
static int64_t rpc_decode_rune(const uint8_t *p, int64_t n, int32_t *r) {
    uint8_t c = p[0];
    if (c < 0x80u) {
        *r = (int32_t)c;
        return 1;
    }
    int64_t size = 0;
    uint8_t lo = 0x80u;
    uint8_t hi = 0xBFu;
    int32_t v = 0;
    if (c >= 0xC2u && c <= 0xDFu) {
        size = 2;
        v = (int32_t)(c & 0x1Fu);
    } else if (c >= 0xE0u && c <= 0xEFu) {
        size = 3;
        v = (int32_t)(c & 0x0Fu);
        if (c == 0xE0u) {
            lo = 0xA0u;
        } else if (c == 0xEDu) {
            hi = 0x9Fu;
        }
    } else if (c >= 0xF0u && c <= 0xF4u) {
        size = 4;
        v = (int32_t)(c & 0x07u);
        if (c == 0xF0u) {
            lo = 0x90u;
        } else if (c == 0xF4u) {
            hi = 0x8Fu;
        }
    } else {
        *r = 0xFFFD;
        return 1;
    }
    if (size > n) {
        *r = 0xFFFD;
        return 1;
    }
    uint8_t b = p[1];
    if (b < lo || b > hi) {
        *r = 0xFFFD;
        return 1;
    }
    v = (v << 6) | (int32_t)(b & 0x3Fu);
    for (int64_t i = 2; i < size; i++) {
        uint8_t k = p[i];
        if (k < 0x80u || k > 0xBFu) {
            *r = 0xFFFD;
            return 1;
        }
        v = (v << 6) | (int32_t)(k & 0x3Fu);
    }
    *r = v;
    return size;
}

/* rpc_quote writes s quoted as Go's JSONAppendString writes it
   (runtime/v1/json_append.go, JSONAppendQuoted with html false): '"' and
   '\' escaped, a control byte below 0x20 as \n, \r, \t or \u00XX,
   U+2028 and U+2029 as \u2028 and \u2029, and each byte that is not
   UTF-8 as the lone surrogate \udcXX of the byte, so every byte of an
   Ergo string round-trips. It returns the bytes written; out holds room
   for 6 bytes a byte. */
static int64_t rpc_quote(const uint8_t *s, int64_t n, uint8_t *out) {
    static const char hex[] = "0123456789abcdef";
    int64_t w = 0;
    out[w++] = (uint8_t)'"';
    for (int64_t i = 0; i < n;) {
        uint8_t c = s[i];
        if (c < 0x80u) {
            if (c >= 0x20u && c != (uint8_t)'"' && c != (uint8_t)'\\') {
                out[w++] = c;
                i++;
                continue;
            }
            out[w++] = (uint8_t)'\\';
            if (c == (uint8_t)'"' || c == (uint8_t)'\\') {
                out[w++] = c;
            } else if (c == (uint8_t)'\n') {
                out[w++] = (uint8_t)'n';
            } else if (c == (uint8_t)'\r') {
                out[w++] = (uint8_t)'r';
            } else if (c == (uint8_t)'\t') {
                out[w++] = (uint8_t)'t';
            } else {
                out[w++] = (uint8_t)'u';
                out[w++] = (uint8_t)'0';
                out[w++] = (uint8_t)'0';
                out[w++] = (uint8_t)hex[(c >> 4) & 0xFu];
                out[w++] = (uint8_t)hex[c & 0xFu];
            }
            i++;
            continue;
        }
        int32_t r = 0;
        int64_t size = rpc_decode_rune(s + i, n - i, &r);
        if (r == 0xFFFD && size == 1) {
            out[w++] = (uint8_t)'\\';
            out[w++] = (uint8_t)'u';
            out[w++] = (uint8_t)'d';
            out[w++] = (uint8_t)'c';
            out[w++] = (uint8_t)hex[(c >> 4) & 0xFu];
            out[w++] = (uint8_t)hex[c & 0xFu];
            i++;
            continue;
        }
        if (r == 0x2028 || r == 0x2029) {
            out[w++] = (uint8_t)'\\';
            out[w++] = (uint8_t)'u';
            out[w++] = (uint8_t)'2';
            out[w++] = (uint8_t)'0';
            out[w++] = (uint8_t)'2';
            out[w++] = (uint8_t)hex[r & 0xF];
            i += size;
            continue;
        }
        for (int64_t k = 0; k < size; k++) {
            out[w++] = s[i + k];
        }
        i += size;
    }
    out[w++] = (uint8_t)'"';
    return w;
}

/* Go's RPCRequest: one Request envelope's text, the id's JSON token as
   sent, the tag quoted, the payload's JSON text as sent. */
ErgoStr ergo_rpc_request(const uint8_t *id, int64_t idn, const uint8_t *tag, int64_t tagn, const uint8_t *payload, int64_t pn);

ErgoStr ergo_rpc_request(const uint8_t *id, int64_t idn, const uint8_t *tag, int64_t tagn, const uint8_t *payload, int64_t pn) {
    static const char head[] = "{\"_tag\":\"Request\",\"id\":";
    static const char mid[] = ",\"tag\":";
    static const char body[] = ",\"payload\":";
    static const char tail[] = ",\"headers\":[]}";
    const int64_t h = (int64_t)(sizeof(head) - 1u);
    const int64_t m = (int64_t)(sizeof(mid) - 1u);
    const int64_t b = (int64_t)(sizeof(body) - 1u);
    const int64_t t = (int64_t)(sizeof(tail) - 1u);
    int64_t cap = h + idn + m + 6 * tagn + 2 + b + pn + t;
    uint8_t *q = rpc_block(cap);
    int64_t w = 0;
    for (int64_t i = 0; i < h; i++) {
        q[w++] = (uint8_t)head[i];
    }
    for (int64_t i = 0; i < idn; i++) {
        q[w++] = id[i];
    }
    for (int64_t i = 0; i < m; i++) {
        q[w++] = (uint8_t)mid[i];
    }
    w += rpc_quote(tag, tagn, q + w);
    for (int64_t i = 0; i < b; i++) {
        q[w++] = (uint8_t)body[i];
    }
    for (int64_t i = 0; i < pn; i++) {
        q[w++] = payload[i];
    }
    for (int64_t i = 0; i < t; i++) {
        q[w++] = (uint8_t)tail[i];
    }
    ErgoStr s;
    s.ptr = q;
    s.len = w;
    return s;
}
