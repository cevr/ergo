/* ergo_net.c: std net's host primitives (NET-HOST-NATIVE): the checks a
   provider makes of an address before it asks the host for a socket, so a
   program whose provider binds them links no socket code. Each answers
   what its Go route twin in runtime/v1/net answers, and the law that holds
   them equal is compiler/nativert/kernelcheck's
   TestNativeHostKernelsAgreeWithGo.

   A string is two words (ergo_rt.h's ErgoStr), a bool is 0 or 1, and a
   fresh string is a reference-counted block the caller owns. */

#include "ergo_rt.h"

enum { NET_BYTES = 0x5354u };

/* The index of the m bytes at sep in p[from..n), -1 when absent: Go's
   strings.Index, the Cut the Go body reads an address with. */
static int64_t net_find(const uint8_t *p, int64_t from, int64_t n, const char *sep, int64_t m) {
    for (int64_t i = from; i + m <= n; i++) {
        int64_t k = 0;
        while (k < m && p[i + k] == (uint8_t)sep[k]) {
            k++;
        }
        if (k == m) {
            return i;
        }
    }
    return -1;
}

static int64_t net_is(const uint8_t *p, int64_t n, const char *s) {
    int64_t m = 0;
    while (s[m] != '\0') {
        m++;
    }
    if (n != m) {
        return 0;
    }
    for (int64_t i = 0; i < n; i++) {
        if (p[i] != (uint8_t)s[i]) {
            return 0;
        }
    }
    return 1;
}

/* Go's net.LoopbackAddress (runtime/v1/net/loopback.go): the address is
   the host "127.0.0.1" or, in brackets, "::1", then ':' and a decimal port
   of 0 to 65535. The host is cut at the first ':' ("[["-less) or at the
   first "]:" after the '['. */
int64_t ergo_net_loopback_address(const uint8_t *p, int64_t n);

int64_t ergo_net_loopback_address(const uint8_t *p, int64_t n) {
    int64_t port = 0;
    if (n > 0 && p[0] == '[') {
        int64_t end = net_find(p, 1, n, "]:", 2);
        if (end < 0 || !net_is(p + 1, end - 1, "::1")) {
            return 0;
        }
        port = end + 2;
    } else {
        int64_t colon = net_find(p, 0, n, ":", 1);
        if (colon < 0 || !net_is(p, colon, "127.0.0.1")) {
            return 0;
        }
        port = colon + 1;
    }
    if (port >= n) {
        return 0;
    }
    uint32_t v = 0;
    for (int64_t i = port; i < n; i++) {
        uint8_t c = p[i];
        if (c < (uint8_t)'0' || c > (uint8_t)'9') {
            return 0;
        }
        v = v * 10u + (uint32_t)(c - (uint8_t)'0');
        if (v > 65535u) {
            return 0;
        }
    }
    return 1;
}
