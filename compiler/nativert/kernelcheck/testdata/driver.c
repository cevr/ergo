/* driver.c: the C half of compiler/nativert/kernelcheck's law (the other
   half is kernelcheck_test.go): one line of commands in, one line of
   answers out, over the host kernels net, rpc and rand link. A string
   crosses as the hex of its bytes, so an address, a tag or a payload with
   any byte round-trips; a command's answer is one line.

     loopback HEXADDR            -> "0" or "1"
     nextid                      -> the next id in decimal
     request HEXID HEXTAG HEXPAY -> the hex of the Request's text
     uint64 COUNT                -> COUNT words, each 16 hex digits
     intn N COUNT                -> COUNT draws, each in decimal
     float64 COUNT               -> COUNT draws, each %a
     secure N                    -> the hex of N bytes
     intn0                       -> Go's panic of an IntN of zero (exit 2)
     secureneg                   -> Go's panic of a negative length (exit 2)

   It is a test program of the repository, not part of the runtime: the
   runtime links none of it. */

/* getline reads a line of any length (a payload may be long). */
#define _POSIX_C_SOURCE 200809L

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "ergo_rt.h"

int64_t ergo_net_loopback_address(const uint8_t *p, int64_t n);
ErgoStr ergo_rpc_next_id(void);
ErgoStr ergo_rpc_request(const uint8_t *id, int64_t idn, const uint8_t *tag, int64_t tagn, const uint8_t *payload, int64_t pn);
uint64_t ergo_rand_host_uint64(void);
int64_t ergo_rand_host_intn(int64_t n);
double ergo_rand_host_float64(void);
ErgoStr ergo_rand_secure_bytes(int64_t n);

static int hexval(int c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

/* hex_decode makes a buffer of the hex text, "-" for the empty string (an
   empty word would end the line's tokens); *n gets its length. */
static uint8_t *hex_decode(const char *s, int64_t *n) {
    int64_t m = strcmp(s, "-") == 0 ? 0 : (int64_t)strlen(s);
    if (m % 2 != 0) {
        fprintf(stderr, "driver: odd hex %s\n", s);
        exit(3);
    }
    uint8_t *p = (uint8_t *)malloc((size_t)(m / 2 == 0 ? 1 : m / 2));
    if (p == NULL) {
        exit(3);
    }
    for (int64_t i = 0; i < m / 2; i++) {
        int hi = hexval(s[2 * i]);
        int lo = hexval(s[2 * i + 1]);
        if (hi < 0 || lo < 0) {
            fprintf(stderr, "driver: bad hex %s\n", s);
            exit(3);
        }
        p[i] = (uint8_t)((hi << 4) | lo);
    }
    *n = m / 2;
    return p;
}

static void hex_print(const uint8_t *p, int64_t n) {
    static const char hex[] = "0123456789abcdef";
    for (int64_t i = 0; i < n; i++) {
        putchar(hex[(p[i] >> 4) & 0xFu]);
        putchar(hex[p[i] & 0xFu]);
    }
    putchar('\n');
}

int main(void) {
    char *line = NULL;
    size_t cap = 0;
    while (getline(&line, &cap, stdin) > 0) {
        char *nl = strchr(line, '\n');
        if (nl != NULL) {
            *nl = '\0';
        }
        char *cmd = strtok(line, " ");
        if (cmd == NULL) {
            continue;
        }
        if (strcmp(cmd, "loopback") == 0) {
            char *a = strtok(NULL, " ");
            int64_t n = 0;
            uint8_t *p = hex_decode(a == NULL ? "" : a, &n);
            printf("%d\n", ergo_net_loopback_address(p, n) != 0 ? 1 : 0);
            free(p);
        } else if (strcmp(cmd, "nextid") == 0) {
            ErgoStr s = ergo_rpc_next_id();
            hex_print(s.ptr, s.len);
        } else if (strcmp(cmd, "request") == 0) {
            char *a = strtok(NULL, " ");
            char *b = strtok(NULL, " ");
            char *c = strtok(NULL, " ");
            int64_t an = 0;
            int64_t bn = 0;
            int64_t cn = 0;
            uint8_t *ap = hex_decode(a == NULL ? "" : a, &an);
            uint8_t *bp = hex_decode(b == NULL ? "" : b, &bn);
            uint8_t *cp = hex_decode(c == NULL ? "" : c, &cn);
            ErgoStr s = ergo_rpc_request(ap, an, bp, bn, cp, cn);
            hex_print(s.ptr, s.len);
            free(ap);
            free(bp);
            free(cp);
        } else if (strcmp(cmd, "uint64") == 0) {
            char *a = strtok(NULL, " ");
            long count = a == NULL ? 0 : strtol(a, NULL, 10);
            for (long i = 0; i < count; i++) {
                printf("%016llx\n", (unsigned long long)ergo_rand_host_uint64());
            }
        } else if (strcmp(cmd, "intn") == 0) {
            char *a = strtok(NULL, " ");
            char *b = strtok(NULL, " ");
            int64_t n = a == NULL ? 0 : strtoll(a, NULL, 10);
            long count = b == NULL ? 0 : strtol(b, NULL, 10);
            for (long i = 0; i < count; i++) {
                printf("%lld\n", (long long)ergo_rand_host_intn(n));
            }
        } else if (strcmp(cmd, "float64") == 0) {
            char *a = strtok(NULL, " ");
            long count = a == NULL ? 0 : strtol(a, NULL, 10);
            for (long i = 0; i < count; i++) {
                printf("%a\n", ergo_rand_host_float64());
            }
        } else if (strcmp(cmd, "secure") == 0) {
            char *a = strtok(NULL, " ");
            int64_t n = a == NULL ? 0 : strtoll(a, NULL, 10);
            ErgoStr s = ergo_rand_secure_bytes(n);
            hex_print(s.ptr, s.len);
        } else if (strcmp(cmd, "intn0") == 0) {
            (void)ergo_rand_host_intn(0);
        } else if (strcmp(cmd, "secureneg") == 0) {
            (void)ergo_rand_secure_bytes(-1);
        } else {
            fprintf(stderr, "driver: unknown command %s\n", cmd);
            return 3;
        }
        fflush(stdout);
    }
    free(line);
    return 0;
}
