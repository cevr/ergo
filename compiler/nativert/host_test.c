/* host_test.c: the driver the host primitives' laws run (ergo_os.c,
   ergo_fs.c, ergo_sys_fs.c). internal/selfhostcheck's
   TestNativeHostPrimitivesAgreeWithGo builds it under ASan and UBSan and
   compares every answer with the Go route's on a seeded tree; make
   test-host runs its own laws (--laws).

   Modes:
     batch            lines "OP HEX [HEX]" on stdin, OP one of readfile,
                      stat, lstat, readdir, confine, confinelast, and the
                      writes: mkdir and chmod (PATH, octal PERM), remove,
                      rename (FROM, TO), write, writemode (perm 0640) and
                      append (PATH, TEXT), perm (lstat's mode bits), exec
                      (REQUEST, ergo_exec_run's: status, kind, errno, out,
                      err), runin (ROOT, REQUEST: the same, or "sandbox"),
                      spawn (REQUEST, ergo_exec_spawn's), then on the
                      program it started alive, alivebad (a start not its
                      own), kill (GRACE nanoseconds), poll and wait; and
                      pollpid (PID, START); each
                      argument hex-encoded (a path may hold any byte)
     args A...        the arguments after "args"
     has ENVHEX KEYHEX   get ENVHEX KEYHEX   environ ENVHEX
                      (ENVHEX: the entries joined by NUL, the envp)
     getwd            stdin-all        stdin-lines
     stdin-read N     chunks of at most N bytes until the end
     eprint HEX       "out" on standard output, then HEX's text on
                      standard error (std io's Eprint)
     term OP...       std term's primitives on standard input (term_ops)
     replace HEX      ergo_exec_replace of the request HEX
     --laws           the laws that need no Go
     --big            ReadFile of a 5 GiB sparse file (full tier)

   A text is written as its length, ':', its bytes. The arguments and
   environment the primitives read are the ones it gives ergo_rt_init: the
   process's own, or a mode's (has, get, environ). */

#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/wait.h>
#include <unistd.h>

#include "ergo_rt.h"

typedef struct { ErgoStr v; int64_t err; } ErgoHostText;
typedef struct { ErgoSlice v; int64_t err; } ErgoHostNames;
typedef struct { int64_t size, mode, dev, ino, err; } ErgoHostStat;
typedef struct { ErgoStr v; int64_t ok; } ErgoHostConfined;
typedef struct { ErgoStr v; int64_t ok; int64_t err; } ErgoHostLine;

ErgoHostText ergo_fs_read_file(const uint8_t *p, int64_t n);
ErgoHostStat ergo_fs_stat(const uint8_t *p, int64_t n);
ErgoHostStat ergo_fs_lstat(const uint8_t *p, int64_t n);
ErgoHostNames ergo_fs_read_dir(const uint8_t *p, int64_t n);
ErgoHostConfined ergo_fs_confine(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n);
ErgoHostConfined ergo_fs_confine_last(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n);
ErgoSlice ergo_os_args(void);
int64_t ergo_os_has_env(const uint8_t *k, int64_t kn);
ErgoStr ergo_os_getenv(const uint8_t *k, int64_t kn);
ErgoSlice ergo_os_env_entries(void);
ErgoHostText ergo_os_getcwd(void);
ErgoHostText ergo_io_read_all(void);
int64_t ergo_fs_mkdir(const uint8_t *p, int64_t n, int64_t perm);
int64_t ergo_fs_chmod(const uint8_t *p, int64_t n, int64_t perm);
int64_t ergo_fs_remove(const uint8_t *p, int64_t n);
int64_t ergo_fs_rename(const uint8_t *p, int64_t n, const uint8_t *q, int64_t m);
int64_t ergo_fs_write_file(const uint8_t *p, int64_t n, const uint8_t *t, int64_t tn, int64_t perm, int64_t how);
ErgoHostLine ergo_io_line(void);
ErgoHostText ergo_io_read_chunk(int64_t max);
int64_t ergo_host_read_cap(int64_t size);
int64_t ergo_host_read_grow(int64_t cap);

static void put_text(ErgoStr s) {
    printf("%lld:", (long long)s.len);
    fwrite(s.ptr, 1, (size_t)s.len, stdout);
}

static void drop_text(ErgoStr s) { ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL); }

static void drop_names(ErgoSlice v) {
    ErgoStr *e = (ErgoStr *)v.ptr;
    for (int64_t i = 0; i < v.len; i++) {
        drop_text(e[i]);
    }
    ergo_rc_drop(v.ptr, NULL);
}

static void put_names(ErgoSlice v) {
    ErgoStr *e = (ErgoStr *)v.ptr;
    printf("%lld\n", (long long)v.len);
    for (int64_t i = 0; i < v.len; i++) {
        put_text(e[i]);
        printf("\n");
    }
}

static int hexval(int c) {
    if (c >= '0' && c <= '9') {
        return c - '0';
    }
    if (c >= 'a' && c <= 'f') {
        return c - 'a' + 10;
    }
    return -1;
}

/* Decodes the hex text h into out; its length, or -1. */
static int64_t unhex(const char *h, uint8_t *out, int64_t cap) {
    int64_t n = (int64_t)strlen(h);
    if (n % 2 != 0 || n / 2 > cap) {
        return -1;
    }
    for (int64_t i = 0; i < n / 2; i++) {
        int a = hexval(h[2 * i]), b = hexval(h[2 * i + 1]);
        if (a < 0 || b < 0) {
            return -1;
        }
        out[i] = (uint8_t)(a * 16 + b);
    }
    return n / 2;
}

enum { ARG_MAX_BYTES = 1 << 16 };
static uint8_t a1[ARG_MAX_BYTES], a2[ARG_MAX_BYTES];

/* The program the batch's last spawn started (spawn, alive, kill, poll,
   wait). */
static ErgoExecSpawn last_spawn;

static int batch(void) {
    static char line[4 * ARG_MAX_BYTES + 64];
    while (fgets(line, sizeof line, stdin) != NULL) {
        line[strcspn(line, "\n")] = 0;
        char *op = strtok(line, " ");
        char *h1 = strtok(NULL, " ");
        char *h2 = strtok(NULL, " ");
        if (op == NULL) {
            continue;
        }
        int64_t n1 = h1 == NULL ? 0 : unhex(h1, a1, ARG_MAX_BYTES);
        int64_t n2 = h2 == NULL ? 0 : unhex(h2, a2, ARG_MAX_BYTES);
        if (n1 < 0 || n2 < 0) {
            fprintf(stderr, "host_test: bad hex in %s\n", op);
            return 2;
        }
        if (strcmp(op, "readfile") == 0) {
            ErgoHostText r = ergo_fs_read_file(a1, n1);
            printf("T %lld ", (long long)r.err);
            put_text(r.v);
            printf("\n");
            drop_text(r.v);
        } else if (strcmp(op, "stat") == 0 || strcmp(op, "lstat") == 0) {
            ErgoHostStat s = op[0] == 's' ? ergo_fs_stat(a1, n1) : ergo_fs_lstat(a1, n1);
            printf("S %lld %lld %lld %lld %lld\n", (long long)s.err, (long long)s.size, (long long)s.mode, (long long)s.dev, (long long)s.ino);
        } else if (strcmp(op, "readdir") == 0) {
            ErgoHostNames r = ergo_fs_read_dir(a1, n1);
            printf("D %lld ", (long long)r.err);
            put_names(r.v);
            drop_names(r.v);
        } else if (strcmp(op, "confine") == 0 || strcmp(op, "confinelast") == 0) {
            ErgoHostConfined c = strcmp(op, "confine") == 0 ? ergo_fs_confine(a1, n1, a2, n2) : ergo_fs_confine_last(a1, n1, a2, n2);
            printf("C %lld ", (long long)c.ok);
            put_text(c.v);
            printf("\n");
            drop_text(c.v);
        } else if (strcmp(op, "mkdir") == 0 || strcmp(op, "chmod") == 0) {
            char pb[24] = {0};
            memcpy(pb, a2, (size_t)(n2 < 23 ? n2 : 23));
            int64_t perm = strtoll(pb, NULL, 8);
            printf("E %lld\n", (long long)(op[0] == 'm' ? ergo_fs_mkdir(a1, n1, perm) : ergo_fs_chmod(a1, n1, perm)));
        } else if (strcmp(op, "remove") == 0) {
            printf("E %lld\n", (long long)ergo_fs_remove(a1, n1));
        } else if (strcmp(op, "rename") == 0) {
            printf("E %lld\n", (long long)ergo_fs_rename(a1, n1, a2, n2));
        } else if (strcmp(op, "write") == 0 || strcmp(op, "writemode") == 0 || strcmp(op, "append") == 0) {
            int64_t how = op[0] == 'a' ? 2 : op[5] == 'm' ? 1 : 0;
            printf("E %lld\n", (long long)ergo_fs_write_file(a1, n1, a2, n2, 0640, how));
        } else if (strcmp(op, "exec") == 0) {
            ErgoExecRun r = ergo_exec_run(a1, n1);
            printf("X %lld %lld %lld ", (long long)r.status, (long long)r.kind, (long long)r.errnum);
            put_text(r.out);
            printf(" ");
            put_text(r.err);
            printf("\n");
            drop_text(r.out);
            drop_text(r.err);
            printf("Z %d\n", waitpid(-1, NULL, WNOHANG) < 0 ? errno : 0);
        } else if (strcmp(op, "runin") == 0) {
            /* A sandbox that fails is the same failure on both routes, in
               two forms (ergo_exec_run_in's step, Go's text): named alike. */
            ErgoExecRun r = ergo_exec_run_in(a1, n1, a2, n2);
            if (r.kind == 5) {
                printf("X sandbox\n");
            } else {
                printf("X %lld %lld %lld ", (long long)r.status, (long long)r.kind, (long long)r.errnum);
                put_text(r.out);
                printf(" ");
                put_text(r.err);
                printf("\n");
            }
            drop_text(r.out);
            drop_text(r.err);
        } else if (strcmp(op, "spawn") == 0) {
            last_spawn = ergo_exec_spawn(a1, n1);
            printf("N %lld %lld %lld %d %d\n", (long long)last_spawn.kind, (long long)last_spawn.errnum, (long long)last_spawn.which, last_spawn.pid > 0, last_spawn.start > 0);
        } else if (strcmp(op, "alive") == 0 || strcmp(op, "alivebad") == 0) {
            printf("A %lld\n", (long long)ergo_exec_alive(last_spawn.pid, last_spawn.start + (op[5] == 'b')));
        } else if (strcmp(op, "kill") == 0) {
            a1[n1] = 0;
            ergo_exec_kill(last_spawn.pid, last_spawn.start, strtoll((const char *)a1, NULL, 10));
            printf("K\n");
        } else if (strcmp(op, "poll") == 0 || strcmp(op, "wait") == 0 || strcmp(op, "pollpid") == 0) {
            int64_t pid = last_spawn.pid, start = last_spawn.start;
            if (op[4] == 'p') {
                a1[n1] = 0;
                a2[n2] = 0;
                pid = strtoll((const char *)a1, NULL, 10);
                start = strtoll((const char *)a2, NULL, 10);
            }
            ErgoExecOutcome o = op[0] == 'w' ? ergo_exec_wait_detached(pid, start) : ergo_exec_poll_detached(pid, start);
            printf("O %lld %lld %lld %d ", (long long)o.kind, (long long)o.status, (long long)o.signal, o.not_child);
            put_text(o.reason);
            printf("\n");
            drop_text(o.reason);
        } else if (strcmp(op, "await") == 0) {
            /* A FIFO the spawned program writes once it is ready: read to
               its end, so the next op sees that program's state. */
            char buf[64];
            a1[n1] = 0;
            int fd = open((const char *)a1, O_RDONLY);
            while (fd >= 0 && read(fd, buf, sizeof buf) > 0) {
            }
            if (fd >= 0) {
                close(fd);
            }
            printf("R %d\n", fd >= 0);
        } else if (strcmp(op, "perm") == 0) {
            ErgoHostStat s = ergo_fs_lstat(a1, n1);
            printf("P %lld %llo\n", (long long)s.err, (unsigned long long)(s.mode & 07777));
        } else {
            fprintf(stderr, "host_test: no op %s\n", op);
            return 2;
        }
    }
    return 0;
}

/* A sparse file of size bytes, 'A' first and 'Z' last, read whole as Go's
   os.ReadFile reads it: its length, both ends and a zero from the hole;
   1 when any differs. read(2) writes the hole's zeros into the block, so
   the run holds size bytes resident (--big: 5 GiB). */
static int sparse_read(int64_t size) {
    char path[] = "/tmp/ergo_host_test_sparseXXXXXX";
    int fd = mkstemp(path);
    if (fd < 0) {
        return 1;
    }
    int bad = ftruncate(fd, (off_t)size) != 0;
    bad |= pwrite(fd, "A", 1, 0) != 1 || pwrite(fd, "Z", 1, (off_t)(size - 1)) != 1;
    close(fd);
    ErgoHostText r = ergo_fs_read_file((const uint8_t *)path, (int64_t)strlen(path));
    unlink(path);
    bad |= r.err != 0 || r.v.len != size;
    bad |= r.v.len == size && (r.v.ptr[0] != 'A' || r.v.ptr[size - 1] != 'Z' || r.v.ptr[size / 2] != 0);
    drop_text(r.v);
    return bad;
}

/* StaticArgsAreNoLeak: the process's arguments and environment, kept for
   its life as Go keeps os.Args, are static storage, never a counted block:
   after os.Process.Args and the environment's entries are read and the
   slices given are dropped, the leak check counts nothing live; each
   string is a static cell (a dup and a drop leave it); and a slice given
   and not dropped is one live block, so the check still sees a program
   that leaks what it was given. Mutant nativert-os-args-counted (the
   strings in counted blocks again). */
static int static_args_law(void) {
    char *av[] = {"prog", "a", "", "b c", NULL};
    char *ev[] = {"K=v", "E=", NULL};
    ergo_rt_init(4, av, ev);
    uint64_t live0 = ergo_alloc_stats().live_blocks;
    ErgoSlice a = ergo_os_args();
    ErgoSlice e = ergo_os_env_entries();
    int bad = a.len != 3 || e.len != 2;
    const ErgoStr *as = (const ErgoStr *)a.ptr;
    for (int64_t i = 0; i < a.len && !bad; i++) {
        bad |= (ergo_rc_flags(as[i].ptr) & ERGO_RC_FLAG_STATIC) == 0;
        bad |= as[i].len != (int64_t)strlen(av[i + 1]) || memcmp(as[i].ptr, av[i + 1], (size_t)as[i].len) != 0;
        ergo_rc_drop(ergo_rc_dup((void *)(uintptr_t)as[i].ptr), NULL);
    }
    bad |= ergo_alloc_stats().live_blocks != live0 + 2;
    ergo_rc_drop(a.ptr, NULL);
    ergo_rc_drop(e.ptr, NULL);
    bad |= ergo_alloc_stats().live_blocks != live0;
    /* A second read makes no table again; a slice kept is one live block. */
    ErgoSlice kept = ergo_os_args();
    bad |= ergo_alloc_stats().live_blocks != live0 + 1;
    ergo_rc_drop(kept.ptr, NULL);
    bad |= ergo_alloc_stats().live_blocks != live0;
    if (bad) {
        fprintf(stderr, "host_test: StaticArgsAreNoLeak failed\n");
    }
    return bad;
}

static int laws(void) {
    int bad = 0;
    /* ReadFile of an empty name and of one with a NUL: ENOENT, EINVAL. */
    ErgoHostText r = ergo_fs_read_file((const uint8_t *)"", 0);
    bad |= r.err != 2;
    drop_text(r.v);
    r = ergo_fs_read_file((const uint8_t *)"a\0b", 3);
    bad |= r.err != 22;
    drop_text(r.v);
    /* Confine: an empty path stays empty; ".." out of the root is refused. */
    ErgoHostConfined c = ergo_fs_confine((const uint8_t *)"/nonexistent/loop-probe-x", 25, (const uint8_t *)"", 0);
    bad |= c.ok != 1 || c.v.len != 0;
    drop_text(c.v);
    c = ergo_fs_confine((const uint8_t *)"/nonexistent/loop-probe-x", 25, (const uint8_t *)"../y", 4);
    bad |= c.ok != 0;
    drop_text(c.v);
    c = ergo_fs_confine((const uint8_t *)"/nonexistent/loop-probe-x", 25, (const uint8_t *)"a//b/./../c/", 12);
    bad |= c.ok != 1 || c.v.len != 29 || memcmp(c.v.ptr, "/nonexistent/loop-probe-x/a/c", 29) != 0;
    drop_text(c.v);
    /* The read's size arithmetic around 2^31, 2^32 (the RC block's wide
       form), 2^62 (where Go's doubling passes int) and the largest int:
       Go's os.ReadFile first capacity, and a growth that always grows and
       never wraps: past int it is cap + 1, as Go's nextslicecap. */
    const int64_t bases[] = {(int64_t)1 << 31, (int64_t)1 << 32, (int64_t)1 << 62, INT64_MAX - 3};
    for (int b = 0; b < 4; b++) {
        for (int64_t d = -3; d <= 3; d++) {
            int64_t s = bases[b] + d;
            if (d > 0 && s < bases[b]) {
                continue;
            }
            int64_t cap = ergo_host_read_cap(s);
            bad |= s == INT64_MAX ? cap != 512 : cap != s + 1;
            int64_t g = ergo_host_read_grow(s);
            bad |= s < INT64_MAX && g <= s;
            bad |= s >= ((int64_t)1 << 62) && s < INT64_MAX && g != s + 1;
        }
    }
    bad |= ergo_host_read_cap(-1) != 512 || ergo_host_read_cap(0) != 512 || ergo_host_read_grow(1024) != 1024 + 448 || ergo_host_read_grow(0) != 1;
    bad |= sparse_read((int64_t)3 << 20);
    bad |= static_args_law();
    /* Every block the laws made is dropped. */
    ErgoAllocStats st = ergo_alloc_stats();
    bad |= st.live_blocks != 0;
    if (bad) {
        fprintf(stderr, "host_test: a law failed (live blocks %llu)\n", (unsigned long long)st.live_blocks);
        return 1;
    }
    printf("host laws pass\n");
    return 0;
}

/* term OP...: std term's primitives on standard input's terminal, one
   line each, flushed (the test acts on the terminal between them):
   enter0, enter1 (E entered), leave (L), state (S: TCGETS's iflag, lflag,
   cflag, VMIN, VTIME), sizeFD (W cols rows ok), peekHAVE (P hex of the
   bytes, end, resized, errno), dropN (D). */
static int term_ops(int n, char **ops) {
    for (int i = 0; i < n; i++) {
        const char *op = ops[i];
        if (strncmp(op, "enter", 5) == 0) {
            printf("E %lld\n", (long long)ergo_term_enter(atoll(op + 5)));
        } else if (strcmp(op, "leave") == 0) {
            ergo_term_leave();
            printf("L\n");
        } else if (strcmp(op, "state") == 0) {
            struct { uint32_t iflag, oflag, cflag, lflag; uint8_t line, cc[19]; uint8_t pad[28]; } t;
            memset(&t, 0, sizeof t);
            int bad = ioctl(0, 0x5401, &t);
            printf("S %d %o %o %o %d %d\n", bad, t.iflag, t.lflag, t.cflag, t.cc[6], t.cc[5]);
        } else if (strncmp(op, "size", 4) == 0) {
            ErgoTermSize w = ergo_term_size(atoll(op + 4));
            printf("W %lld %lld %d\n", (long long)w.cols, (long long)w.rows, w.ok);
        } else if (strncmp(op, "peek", 4) == 0) {
            ErgoTermPeek p = ergo_term_peek(atoll(op + 4));
            printf("P ");
            for (int64_t k = 0; k < p.bytes.len; k++) {
                printf("%02x", p.bytes.ptr[k]);
            }
            printf(" %d %d %lld\n", p.end, p.resized, (long long)p.err);
            drop_text(p.bytes);
        } else if (strncmp(op, "drop", 4) == 0) {
            ergo_term_drop(atoll(op + 4));
            printf("D\n");
        } else {
            fprintf(stderr, "host_test: no term op %s\n", op);
            return 2;
        }
        fflush(stdout);
    }
    return 0;
}

int main(int argc, char **argv, char **envp) {
    ergo_rt_init(argc, argv, envp);
    if (argc < 2) {
        fprintf(stderr, "host_test: no mode\n");
        return 2;
    }
    ergo_rt_init(argc - 1, argv + 1, envp);
    const char *m = argv[1];
    if (strcmp(m, "batch") == 0) {
        return batch();
    }
    if (strcmp(m, "--laws") == 0) {
        return laws();
    }
    if (strcmp(m, "term") == 0) {
        return term_ops(argc - 2, argv + 2);
    }
    if (strcmp(m, "replace") == 0 && argc == 3) {
        /* Exec's Replace: on success the program's output is the
           driver's; a failure prints R kind errno. */
        int64_t n = unhex(argv[2], a1, ARG_MAX_BYTES);
        fflush(stdout);
        ErgoExecReplace r = ergo_exec_replace(a1, n);
        printf("R %lld %lld\n", (long long)r.kind, (long long)r.errnum);
        return 0;
    }
    if (strcmp(m, "--big") == 0) {
        /* A 5 GiB sparse file read whole (full tier: 5 GiB resident). */
        int bad = sparse_read((int64_t)5 << 30);
        bad |= ergo_alloc_stats().live_blocks != 0;
        printf(bad ? "host_test --big: FAIL\n" : "host_test --big: 5 GiB read\n");
        return bad;
    }
    if (strcmp(m, "bench") == 0 && argc == 5) {
        /* bench OP HEX N: OP N times, for an instruction count per call. */
        int64_t n = unhex(argv[3], a1, ARG_MAX_BYTES);
        long times = atol(argv[4]);
        for (long i = 0; i < times; i++) {
            if (strcmp(argv[2], "readfile") == 0) {
                drop_text(ergo_fs_read_file(a1, n).v);
            } else if (strcmp(argv[2], "readdir") == 0) {
                drop_names(ergo_fs_read_dir(a1, n).v);
            } else if (strcmp(argv[2], "stat") == 0) {
                (void)ergo_fs_stat(a1, n);
            } else if (strcmp(argv[2], "args") == 0) {
                ergo_rc_drop(ergo_os_args().ptr, NULL);
            } else if (strcmp(argv[2], "has") == 0) {
                (void)ergo_os_has_env(a1, n);
            }
        }
        return 0;
    }
    if (strcmp(m, "args") == 0) {
        ErgoSlice v = ergo_os_args();
        put_names(v);
        ergo_rc_drop(v.ptr, NULL);
        return 0;
    }
    if ((strcmp(m, "environ") == 0 && argc == 3) || ((strcmp(m, "has") == 0 || strcmp(m, "get") == 0) && argc == 4)) {
        /* The environment, hex of its entries joined by NUL, as envp. */
        static uint8_t raw[ARG_MAX_BYTES + 1];
        static char *ev[1024];
        int64_t rn = unhex(argv[2], raw, ARG_MAX_BYTES);
        if (rn < 0) {
            return 2;
        }
        raw[rn] = 0;
        int k = 0;
        for (int64_t at = 0; at <= rn && k < 1023;) {
            ev[k++] = (char *)raw + at;
            at += (int64_t)strlen((char *)raw + at) + 1;
        }
        ev[k] = NULL;
        ergo_rt_init(ergo_rt_argc(), ergo_rt_argv(), rn == 0 ? ev + k : ev);
    }
    if (strcmp(m, "environ") == 0 && argc == 3) {
        ErgoSlice v = ergo_os_env_entries();
        put_names(v);
        ergo_rc_drop(v.ptr, NULL);
        return 0;
    }
    if ((strcmp(m, "has") == 0 || strcmp(m, "get") == 0) && argc == 4) {
        int64_t n = unhex(argv[3], a1, ARG_MAX_BYTES);
        if (m[0] == 'h') {
            printf("%lld\n", (long long)ergo_os_has_env(a1, n));
        } else {
            put_text(ergo_os_getenv(a1, n));
            printf("\n");
        }
        return 0;
    }
    if (strcmp(m, "tty") == 0) {
        printf("T %lld %lld\n", (long long)ergo_io_stdin_is_terminal(), (long long)ergo_io_stderr_is_terminal());
        return 0;
    }
    if (strcmp(m, "eprint") == 0 && argc == 3) {
        int64_t n = unhex(argv[2], a1, ARG_MAX_BYTES);
        ergo_io_print((const uint8_t *)"out", 3);
        ergo_io_eprint(a1, n);
        return 0;
    }
    if (strcmp(m, "getwd") == 0) {
        /* getwd [--] DIR...: into each DIR in turn, so the folder may be
           deeper than one path can name. */
        for (int i = 2; i < argc; i++) {
            if (strcmp(argv[i], "--") != 0 && chdir(argv[i]) != 0) {
                perror(argv[i]);
                return 1;
            }
        }
        ErgoHostText r = ergo_os_getcwd();
        printf("T %lld ", (long long)r.err);
        put_text(r.v);
        printf("\n");
        drop_text(r.v);
        return 0;
    }
    if (strcmp(m, "stdin-all") == 0) {
        ErgoHostText r = ergo_io_read_all();
        printf("T %lld ", (long long)r.err);
        put_text(r.v);
        printf("\n");
        drop_text(r.v);
        return 0;
    }
    if (strcmp(m, "stdin-lines") == 0) {
        for (;;) {
            ErgoHostLine l = ergo_io_line();
            if (!l.ok) {
                printf("E %lld\n", (long long)l.err);
                drop_text(l.v);
                return 0;
            }
            printf("L ");
            put_text(l.v);
            printf("\n");
            drop_text(l.v);
        }
    }
    if (strcmp(m, "stdin-read") == 0 && argc > 2) {
        int64_t max = (int64_t)strtoll(argv[2], NULL, 10);
        for (;;) {
            ErgoHostText r = ergo_io_read_chunk(max);
            printf("T %lld ", (long long)r.err);
            put_text(r.v);
            printf("\n");
            int end = r.v.len == 0;
            drop_text(r.v);
            if (end) {
                return 0;
            }
        }
    }
    fprintf(stderr, "host_test: no mode %s\n", m);
    return 2;
}
