/* ergo_exec_test.c: the driver of ergo_exec.c's Running primitives
   (std exec's Start, its Running and Script's replay; the t row kind
   running). runtime/v1/exec's TestNativeExecRunningAgreesWithGo builds it
   under ASan and UBSan with the host driver's sources (the Makefile's
   HOST_SRCS) and compares each answer with its Go twin's on the same
   script.

   Lines "OP HEX..." on standard input, each argument hex-encoded:
     start ROOT IA GRACE REQ   ergo_exec_start (IA "1" interactive, GRACE
                               decimal nanoseconds); the new handle is the
                               current one: S kind errno which text
     replay STATUS CALLER T E...  ergo_exec_replay of the texts T, each
                               from standard error when its E is "1"
     reader                    the current handle's view (ergo_exec_running_reader),
                               which next and unread act on from then on
     next                      C ok stderr text
     drain                     next to the end: D stdout's bytes joined,
                               stderr's, the count of end chunks
     unread TEXT E             puts TEXT back (E "1" standard error)
     pid                       P whether the pid is above 0
     wait, stop                W status
     close                     Z
     await PATH                reads the fifo PATH to its end: R 1
     write TEXT, closein       I kind errno name reason
   Texts print as LEN:BYTES. Every handle is dropped at the end. */
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "ergo_rt.h"

static int hexval(int c) {
    if (c >= '0' && c <= '9') {
        return c - '0';
    }
    if (c >= 'a' && c <= 'f') {
        return c - 'a' + 10;
    }
    return -1;
}

enum { ARG_MAX_BYTES = 1 << 16, ARGS = 16 };

/* Decodes the hex text h (up to a space or the line's end) into out; its
   length, or -1. */
static int64_t unhex(const char *h, int64_t hn, uint8_t *out) {
    if (hn % 2 != 0 || hn / 2 > ARG_MAX_BYTES) {
        return -1;
    }
    for (int64_t i = 0; i < hn / 2; i++) {
        int a = hexval(h[2 * i]), b = hexval(h[2 * i + 1]);
        if (a < 0 || b < 0) {
            return -1;
        }
        out[i] = (uint8_t)(a * 16 + b);
    }
    return hn / 2;
}

static void put_text(ErgoStr s) {
    printf(" %lld:", (long long)s.len);
    fwrite(s.ptr, 1, (size_t)s.len, stdout);
}

static void drop_text(ErgoStr s) {
    if (s.ptr != NULL && s.len > 0) {
        ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL);
    }
}

static uint8_t arg[ARGS][ARG_MAX_BYTES];
static int64_t argn[ARGS];
static void *held[1024];
static int64_t nheld;

static void *keep(void *h) {
    if (nheld == (int64_t)(sizeof held / sizeof held[0])) {
        fprintf(stderr, "too many handles\n");
        exit(2);
    }
    held[nheld++] = h;
    return h;
}

static bool is1(int i) { return argn[i] == 1 && arg[i][0] == '1'; }

static int64_t num(int i) {
    char b[32];
    int64_t n = argn[i] < 31 ? argn[i] : 31;
    memcpy(b, arg[i], (size_t)n);
    b[n] = 0;
    return strtoll(b, NULL, 10);
}

static void put_stdin(ErgoExecStdin s) {
    printf("I %lld %lld", (long long)s.kind, (long long)s.errnum);
    put_text(s.name);
    put_text(s.reason);
    printf("\n");
    drop_text(s.name);
    drop_text(s.reason);
}

int main(void) {
    static char line[2 * ARGS * ARG_MAX_BYTES + 64];
    void *cur = NULL, *rd = NULL;
    while (fgets(line, sizeof line, stdin) != NULL) {
        char *op = line;
        char *p = strchr(line, ' ');
        int na = 0;
        if (p == NULL) {
            line[strcspn(line, "\n")] = 0;
        } else {
            *p++ = 0;
            while (*p != 0 && *p != '\n' && na < ARGS) {
                int64_t hn = (int64_t)strcspn(p, " \n");
                argn[na] = unhex(p, hn, arg[na]);
                if (argn[na] < 0) {
                    fprintf(stderr, "bad hex\n");
                    return 2;
                }
                na++;
                p += hn;
                if (*p == ' ') {
                    p++;
                }
            }
        }
        if (strcmp(op, "start") == 0) {
            ErgoStr req = {arg[3], argn[3]};
            ErgoExecStart s = ergo_exec_start(arg[0], argn[0], is1(1), num(2), req);
            cur = rd = keep(s.h);
            printf("S %lld %lld %lld", (long long)s.kind, (long long)s.errnum, (long long)s.which);
            put_text(s.text);
            printf("\n");
            drop_text(s.text);
        } else if (strcmp(op, "replay") == 0) {
            int64_t n = (na - 2) / 2;
            ErgoStr texts[ARGS];
            int64_t errs[ARGS];
            for (int64_t i = 0; i < n; i++) {
                texts[i].ptr = arg[2 + 2 * i];
                texts[i].len = argn[2 + 2 * i];
                errs[i] = is1((int)(3 + 2 * i)) ? 1 : 0;
            }
            cur = rd = keep(ergo_exec_replay(texts, n, n, errs, n, n, num(0), is1(1)));
            printf("R\n");
        } else if (strcmp(op, "reader") == 0) {
            rd = keep(ergo_exec_running_reader(cur));
            printf("V\n");
        } else if (strcmp(op, "next") == 0) {
            ErgoExecNext c = ergo_exec_running_next(rd);
            printf("C %d %d", c.ok ? 1 : 0, c.stderr_ ? 1 : 0);
            put_text(c.text);
            printf("\n");
            drop_text(c.text);
        } else if (strcmp(op, "drain") == 0) {
            static uint8_t got[2][ARG_MAX_BYTES];
            int64_t gn[2] = {0, 0}, ends = 0;
            for (;;) {
                ErgoExecNext c = ergo_exec_running_next(rd);
                if (!c.ok) {
                    drop_text(c.text);
                    break;
                }
                int s = c.stderr_ ? 1 : 0;
                int64_t k = c.text.len < ARG_MAX_BYTES - gn[s] ? c.text.len : ARG_MAX_BYTES - gn[s];
                if (k > 0) {
                    memcpy(got[s] + gn[s], c.text.ptr, (size_t)k);
                }
                gn[s] += k;
                ends += c.text.len == 0 ? 1 : 0;
                drop_text(c.text);
            }
            printf("D");
            for (int s = 0; s < 2; s++) {
                printf(" %lld:", (long long)gn[s]);
                fwrite(got[s], 1, (size_t)gn[s], stdout);
            }
            printf(" %lld\n", (long long)ends);
        } else if (strcmp(op, "unread") == 0) {
            ergo_exec_running_unread(rd, arg[0], argn[0], is1(1));
            printf("U\n");
        } else if (strcmp(op, "pid") == 0) {
            printf("P %d\n", ergo_exec_running_pid(cur) > 0 ? 1 : 0);
        } else if (strcmp(op, "wait") == 0) {
            printf("W %lld\n", (long long)ergo_exec_running_wait(cur));
        } else if (strcmp(op, "stop") == 0) {
            printf("W %lld\n", (long long)ergo_exec_running_stop(cur));
        } else if (strcmp(op, "await") == 0) {
            /* A fifo the program writes when it is ready: read to its end. */
            char path[4096];
            int64_t n = argn[0] < 4095 ? argn[0] : 4095;
            memcpy(path, arg[0], (size_t)n);
            path[n] = 0;
            FILE *fp = fopen(path, "r");
            if (fp != NULL) {
                while (fgetc(fp) != EOF) {
                }
                fclose(fp);
            }
            printf("R %d\n", fp != NULL ? 1 : 0);
        } else if (strcmp(op, "close") == 0) {
            ergo_exec_running_close(cur);
            printf("Z\n");
        } else if (strcmp(op, "write") == 0) {
            put_stdin(ergo_exec_running_write_stdin(cur, arg[0], argn[0]));
        } else if (strcmp(op, "closein") == 0) {
            put_stdin(ergo_exec_running_close_stdin(cur));
        } else {
            fprintf(stderr, "no op %s\n", op);
            return 2;
        }
        fflush(stdout);
    }
    for (int64_t i = nheld - 1; i >= 0; i--) {
        ergo_rc_drop(held[i], ergo_exec_running_drop_payload);
    }
    return 0;
}
