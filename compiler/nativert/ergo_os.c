/* ergo_os.c: the process primitives std os's and io's host bodies are
   written over on the native route (HOST-EXTERNS-NATIVE): the arguments,
   the environment, the working directory, and standard input's one shared
   reader. Each answers what its Go route twin in runtime/v1 answers
   (host.go). The ABI is ergo_fs.c's: a string is two words, a
   multi-word result goes back through memory, an errno word is 0 on
   success, and a fresh string or slice is a reference-counted block the
   caller owns.

   argc, argv and envp are the runtime's (ergo_rt_init keeps them at
   _start and ergo_rt_argc, ergo_rt_argv and ergo_rt_envp read them): the
   runtime core never calls in here, so a program that uses no host
   primitive does not link this file. The arguments and the environment
   are copied once, at their first use, into static blocks (no count, no
   drop), so Args and Environ allocate only their slice, as Go's do.

   Tasks on every worker call in here, so each table made at its first use
   is made under its lock. Not so yet: standard input's one reader (in). */

#include "ergo_os.h"
#include "ergo_sysno.h"

enum {
    HOST_BYTES = 0x5354u,
    H_EINTR = 4,
    H_ECANCELED = 125,
    H_ENOENT = 2,
    H_EINVAL = 22,
    H_ENOMEM = 12,
    H_ERANGE = 34,
    H_ENAMETOOLONG = 36,
    H_AT_FDCWD = -100,
    H_O_RDONLY_CLOEXEC = 02000000,
    H_O_DIRECTORY = 0200000,
    HOST_CWD_MAX = 4096,
    HOST_READ_CHUNK = 65536,
    HOST_CPU_MASK_BYTES = 128
};

/* statfs's number: amd64's own table, arm64's the generic one. */
#if defined(__aarch64__)
enum { HOST_NR_STATFS = 43 };
#else
enum { HOST_NR_STATFS = 137 };
#endif

typedef struct ErgoHostStat {
    int64_t size;
    int64_t mode;
    int64_t dev;
    int64_t ino;
    int64_t err;
} ErgoHostStat;

ErgoHostStat ergo_fs_stat(const uint8_t *p, int64_t n);
ErgoHostStat ergo_fs_lstat(const uint8_t *p, int64_t n);
int64_t ergo_host_fstat_id(int32_t fd, int64_t *dev, int64_t *ino);
int64_t ergo_sys_openat(int32_t dirfd, const char *path, int32_t flags, uint32_t mode);
int64_t ergo_sys_getdents64(int32_t fd, void *buf, size_t n);

typedef struct ErgoHostText {
    ErgoStr v;
    int64_t err;
} ErgoHostText;

typedef struct ErgoHostLine {
    ErgoStr v;
    int64_t ok;
    int64_t err;
} ErgoHostLine;

int ergo_rt_argc(void);
char **ergo_rt_argv(void);
char **ergo_rt_envp(void);
int64_t ergo_sys_getcwd(char *buf, size_t n);
int64_t ergo_sys_readlinkat(int32_t dirfd, const char *path, char *buf, size_t n);
int64_t ergo_sys_getrandom(void *buf, size_t n, uint32_t flags);
uint8_t *ergo_host_block(int64_t cap);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

ErgoSlice ergo_os_args(void);
int64_t ergo_os_has_env(const uint8_t *k, int64_t kn);
ErgoStr ergo_os_getenv(const uint8_t *k, int64_t kn);
ErgoSlice ergo_os_env_entries(void);
ErgoHostText ergo_os_getcwd(void);
ErgoHostText ergo_io_read_all(void);
ErgoHostLine ergo_io_line(void);
ErgoHostText ergo_io_read_chunk(int64_t max);
uint64_t ergo_rand_u64(void);
ErgoStr ergo_rand_bytes(int64_t n);

static _Noreturn void os_oom(void) {
    static const char msg[] = "fatal error: runtime: out of memory\n";
    (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1));
    ergo_sys_exit(2);
}

static int64_t cstr_len(const char *s) {
    int64_t n = 0;
    while (s[n] != 0) {
        n++;
    }
    return n;
}

static size_t round16(size_t n) { return (n + 15u) & ~(size_t)15u; }

/* The process's strings s[0..n) copied once into static storage, the
   form a string literal has in the binary: one mapping outside the
   allocator holding the table of n headers and each string's cell, a
   static RC header (ERGO_RC_STATIC_HEADER) then its bytes, so a dup or a
   drop of one does nothing. Like Go's os.Args and environment, which the
   runtime keeps for the process's life and never frees, it is not a
   counted allocation: the allocator's leak check (ergo_alloc_stats)
   counts the blocks a program makes and must drop, and these it never
   may. A slice of them a program is given is a counted block
   (fresh_slice). The mapping is the kernel's to reclaim at exit. */
static ErgoStr *static_strings(char *const *s, int64_t n) {
    size_t total = round16((size_t)n * sizeof(ErgoStr));
    for (int64_t i = 0; i < n; i++) {
        total += sizeof(ErgoRCHeader) + round16((size_t)cstr_len(s[i]) + 1u);
    }
    uint8_t *m = ergo_sys_mmap(total == 0 ? 16u : total);
    if (m == NULL) {
        os_oom();
    }
    ErgoStr *t = (ErgoStr *)(void *)m;
    uint8_t *at = m + round16((size_t)n * sizeof(ErgoStr));
    for (int64_t i = 0; i < n; i++) {
        int64_t len = cstr_len(s[i]);
        ErgoRCHeader h = ERGO_RC_STATIC_HEADER(len == 0 ? 1 : len, HOST_BYTES);
        __builtin_memcpy(at, &h, sizeof h);
        uint8_t *p = at + sizeof(ErgoRCHeader);
        if (len > 0) {
            __builtin_memcpy(p, s[i], (size_t)len);
        }
        t[i].ptr = p;
        t[i].len = len;
        at = p + round16((size_t)len + 1u);
    }
    return t;
}

/* A fresh []string of v[0..n): one block of its headers; the elements are
   static, so the slice's drop of each does nothing. */
static ErgoSlice fresh_slice(const ErgoStr *v, int64_t n) {
    ErgoStr *q = (ErgoStr *)(void *)ergo_host_block(n * (int64_t)sizeof(ErgoStr));
    if (n > 0) {
        __builtin_memcpy(q, v, (size_t)n * sizeof(ErgoStr));
    }
    ErgoSlice s;
    s.ptr = q;
    s.len = n;
    s.cap = n;
    return s;
}

static struct {
    bool made;
    int64_t n;
    ErgoStr *v;
} args;

/* Held where args is made, at its first read on any worker. */
static ErgoLock args_mu = ERGO_LOCK_INIT;

/* Go's os.Args[1:] in a fresh slice: empty when argc < 2. */
ErgoSlice ergo_os_args(void) {
    ergo_lock(&args_mu);
    if (!args.made) {
        int64_t argc = ergo_rt_argc();
        char **argv = ergo_rt_argv();
        args.n = argc > 1 ? argc - 1 : 0;
        args.v = static_strings(argc > 1 ? argv + 1 : argv, args.n);
        args.made = true;
    }
    ergo_unlock(&args_mu);
    return fresh_slice(args.v, args.n);
}

/* The environment's entries as the process started with them, copied once
   into static blocks (Environ's map is built from them in Ergo). A lookup
   is the runtime's one reader, ergo_os_env_n (ergo_thread.c), by Go's
   syscall rules: first entry wins, an empty name is never set. */
static struct {
    _Atomic(bool) made;
    int64_t n;
    ErgoStr *entry;
} env;

static ErgoLock env_lock = ERGO_LOCK_INIT;

static void env_make(void) {
    if (atomic_load_explicit(&env.made, memory_order_acquire)) {
        return;
    }
    ergo_lock(&env_lock);
    if (!atomic_load_explicit(&env.made, memory_order_relaxed)) {
        char **envp = ergo_rt_envp();
        int64_t n = 0;
        while (envp != NULL && envp[n] != NULL) {
            n++;
        }
        env.n = n;
        env.entry = static_strings(envp, n);
        atomic_store_explicit(&env.made, true, memory_order_release);
    }
    ergo_unlock(&env_lock);
}

/* Go's os.LookupEnv(key) found, even when its value is empty. */
int64_t ergo_os_has_env(const uint8_t *k, int64_t kn) {
    return ergo_os_env_n(k, kn) != NULL ? 1 : 0;
}

/* Go's os.Getenv(key): "" when unset. */
ErgoStr ergo_os_getenv(const uint8_t *k, int64_t kn) {
    const char *v = ergo_os_env_n(k, kn);
    if (v == NULL) {
        return ergo_host_text((const uint8_t *)"", 0);
    }
    return ergo_host_text((const uint8_t *)v, cstr_len(v));
}

/* Every entry of the environment as the process started with it, in
   order, duplicates and entries with no '=' included: std os's Environ
   keeps a name's first and skips the rest, as Go's syscall does. */
ErgoSlice ergo_os_env_entries(void) {
    env_make();
    return fresh_slice(env.entry, env.n);
}

/* A failure of Getwd: the operation as Go's error names it ("getwd",
   "open ../..", "stat /") and its errno; std os writes "op: text". */
static ErgoHostText getwd_fail(const char *op, int64_t on, int64_t e) {
    ErgoHostText r;
    r.v = ergo_host_text((const uint8_t *)op, on);
    r.err = e;
    return r;
}

typedef struct HostId {
    int64_t dev;
    int64_t ino;
    int64_t err;
} HostId;

static HostId id_of(const char *p, int64_t n, bool link) {
    ErgoHostStat s = link ? ergo_fs_lstat((const uint8_t *)p, n) : ergo_fs_stat((const uint8_t *)p, n);
    HostId r = {s.dev, s.ino, s.err};
    return r;
}

/* The path Getwd's walk found last (Go's getwdCache), a hint. */
static struct {
    char *dir;
    int64_t n;
} wd_cache;
static ErgoLock wd_lock = ERGO_LOCK_INIT;

/* Go's os.Getwd past its getcwd failing with ENAMETOOLONG (a working
   directory over PATH_MAX): the cached answer if it still names ".";
   else "/" or the walk up "..", "../..", ..., each step finding in the
   parent the name whose lstat is the folder below (getdents64 order), to
   the root. Its errors are Go's: "stat ." or "stat /", "open PARENT",
   "stat PARENT" (the opened parent's fstat), and ENAMETOOLONG as "getwd"
   for a name not found or a parent path of 1024 bytes. */
static ErgoHostText getwd_walk(void) {
    HostId dot = id_of(".", 1, false);
    if (dot.err != 0) {
        return getwd_fail("stat .", 6, dot.err);
    }
    ergo_lock(&wd_lock);
    if (wd_cache.dir != NULL) {
        HostId d = id_of(wd_cache.dir, wd_cache.n, false);
        if (d.err == 0 && d.dev == dot.dev && d.ino == dot.ino) {
            ErgoHostText r;
            r.v = ergo_host_text((const uint8_t *)wd_cache.dir, wd_cache.n);
            r.err = 0;
            ergo_unlock(&wd_lock);
            return r;
        }
    }
    ergo_unlock(&wd_lock);
    HostId root = id_of("/", 1, false);
    if (root.err != 0) {
        return getwd_fail("stat /", 6, root.err);
    }
    if (root.dev == dot.dev && root.ino == dot.ino) {
        ErgoHostText r;
        r.v = ergo_host_text((const uint8_t *)"/", 1);
        r.err = 0;
        return r;
    }
    char parent[1024 + 8];
    char probe[1024 + 8 + 256 + 2];
    int64_t pn = 0;
    /* dir is built from its end: [at, cap) of buf. */
    int64_t cap = 8192;
    char *buf = (char *)ergo_alloc((size_t)cap);
    if (buf == NULL) {
        os_oom();
    }
    int64_t at = cap;
    for (;;) {
        if (pn == 0) {
            parent[0] = '.';
            parent[1] = '.';
            pn = 2;
        } else {
            __builtin_memmove(parent + 3, parent, (size_t)pn);
            parent[0] = '.';
            parent[1] = '.';
            parent[2] = '/';
            pn += 3;
        }
        if (pn >= 1024) {
            ergo_free(buf);
            return getwd_fail("getwd", 5, H_ENAMETOOLONG);
        }
        parent[pn] = 0;
        int64_t fd;
        do {
            fd = ergo_sys_openat(H_AT_FDCWD, parent, H_O_RDONLY_CLOEXEC | H_O_DIRECTORY, 0);
        } while (fd == -H_EINTR);
        if (fd < 0) {
            char op[1024 + 8];
            __builtin_memcpy(op, "open ", 5);
            __builtin_memcpy(op + 5, parent, (size_t)pn);
            ergo_free(buf);
            return getwd_fail(op, pn + 5, -fd);
        }
        bool found = false;
        _Alignas(8) uint8_t ents[8192];
        while (!found) {
            int64_t r = ergo_sys_getdents64((int32_t)fd, ents, sizeof ents);
            if (r == -H_EINTR) {
                continue;
            }
            if (r <= 0) {
                break;
            }
            for (int64_t e = 0; e < r && !found;) {
                uint64_t ino;
                uint16_t reclen;
                __builtin_memcpy(&ino, ents + e, 8);
                __builtin_memcpy(&reclen, ents + e + 16, 2);
                const char *name = (const char *)ents + e + 19;
                int64_t nl = 0;
                while (19 + nl < reclen && name[nl] != 0) {
                    nl++;
                }
                e += reclen;
                if (ino == 0 || (nl == 1 && name[0] == '.') || (nl == 2 && name[0] == '.' && name[1] == '.')) {
                    continue;
                }
                __builtin_memcpy(probe, parent, (size_t)pn);
                probe[pn] = '/';
                __builtin_memcpy(probe + pn + 1, name, (size_t)nl);
                HostId d = id_of(probe, pn + 1 + nl, true);
                if (d.err == 0 && d.dev == dot.dev && d.ino == dot.ino) {
                    if (at < nl + 1) {
                        int64_t ncap = cap * 2;
                        char *nb = (char *)ergo_alloc((size_t)ncap);
                        if (nb == NULL) {
                            os_oom();
                        }
                        __builtin_memcpy(nb + ncap - (cap - at), buf + at, (size_t)(cap - at));
                        at = ncap - (cap - at);
                        ergo_free(buf);
                        buf = nb;
                        cap = ncap;
                    }
                    at -= nl;
                    __builtin_memcpy(buf + at, name, (size_t)nl);
                    buf[--at] = '/';
                    found = true;
                }
            }
        }
        if (!found) {
            (void)ergo_sys_close((int32_t)fd);
            ergo_free(buf);
            return getwd_fail("getwd", 5, H_ENAMETOOLONG);
        }
        int64_t pdev = 0;
        int64_t pino = 0;
        int64_t se = ergo_host_fstat_id((int32_t)fd, &pdev, &pino);
        (void)ergo_sys_close((int32_t)fd);
        if (se != 0) {
            char op[1024 + 8];
            __builtin_memcpy(op, "stat ", 5);
            __builtin_memcpy(op + 5, parent, (size_t)pn);
            ergo_free(buf);
            return getwd_fail(op, pn + 5, -se);
        }
        if (pdev == root.dev && pino == root.ino) {
            break;
        }
        dot.dev = pdev;
        dot.ino = pino;
    }
    ErgoHostText r;
    r.v = ergo_host_text((const uint8_t *)buf + at, cap - at);
    r.err = 0;
    ergo_lock(&wd_lock);
    char *keep = (char *)ergo_alloc((size_t)(cap - at));
    if (keep != NULL) {
        __builtin_memcpy(keep, buf + at, (size_t)(cap - at));
        if (wd_cache.dir != NULL) {
            ergo_free(wd_cache.dir);
        }
        wd_cache.dir = keep;
        wd_cache.n = cap - at;
    }
    ergo_unlock(&wd_lock);
    ergo_free(buf);
    return r;
}

/* Go's os.Getwd after its $PWD step (std os's body takes that step):
   getcwd into a PATH_MAX buffer, retried on EINTR; EINVAL for a result
   with no NUL, ENOENT for one that is not absolute ("(unreachable)");
   on ENAMETOOLONG (a working directory longer than PATH_MAX) Go's walk.
   A failure's v is the operation Go's error names. */
ErgoHostText ergo_os_getcwd(void) {
    char buf[HOST_CWD_MAX];
    int64_t n;
    do {
        n = ergo_sys_getcwd(buf, sizeof buf);
    } while (n == -H_EINTR);
    int64_t e = 0;
    if (n < 0) {
        e = -n;
    } else if (n < 1 || n > HOST_CWD_MAX || buf[n - 1] != 0) {
        e = H_EINVAL;
    } else if (buf[0] != '/') {
        e = H_ENOENT;
    }
    if (e == H_ENAMETOOLONG || e == H_EINVAL || e == H_ERANGE || e == H_ENOMEM) {
        return getwd_walk();
    }
    if (e != 0) {
        return getwd_fail("getwd", 5, e);
    }
    ErgoHostText r;
    r.v = ergo_host_text((const uint8_t *)buf, n - 1);
    r.err = 0;
    return r;
}

/* Standard input's one reader (runtime/v1's lineReader): the bytes read
   and not taken, then the read error after them (EOF included), taken
   once. Every read of standard input takes from here, so each starts
   where the one before stopped. */
static struct {
    uint8_t *buf;
    int64_t start;
    int64_t end;
    int64_t cap;
    bool ended;
    int64_t err;
} in;

/* The scheduler's read and running fiber, weak: a program that links no
   scheduler resolves both to 0 (objfmt and the system linker alike) and
   pulls no scheduler object for standard input. Their types are sched.h's,
   restated: a freestanding build writes only Headers() beside this file
   (compiler/nativert/nativert.ergo); host_sched_test.c, which includes
   sched.h, holds the two to one layout by reading through them. */
typedef struct ErgoFiber ErgoFiber;
typedef struct ErgoIoResult {
    int64_t res;
    uint32_t status;
    uint32_t _pad;
} ErgoIoResult;
enum { ERGO_IO_OK = 0, ERGO_IO_CANCELED = 1, ERGO_IO_UNSUPPORTED = 2 };
__attribute__((weak)) ErgoFiber *ergo_fiber_current(void);
__attribute__((weak)) ErgoIoResult ergo_io_read(int32_t fd, void *buf, uint32_t len, int64_t off);

/* One read of standard input into buf (HOST_READ_CHUNK bytes free): the
   bytes read, 0 at the end, or a negated errno. On a fiber it is the
   reactor's read (io_uring), so the fiber's stop cancels it: -ECANCELED,
   no byte lost (a read that completed before the cancel gives its
   bytes; the next read of a stopped fiber cancels at once). Off a fiber,
   or with no reactor, the read system call, EINTR retried. */
static int64_t in_read_once(uint8_t *buf) {
    ergo_stdout_flush(); /* a prompt shows before the read that waits */
    if (ergo_io_read != NULL && ergo_fiber_current != NULL && ergo_fiber_current() != NULL) {
        ErgoIoResult x = ergo_io_read(0, buf, HOST_READ_CHUNK, -1);
        if (x.status != ERGO_IO_UNSUPPORTED) {
            if (x.status == ERGO_IO_CANCELED && x.res <= 0) {
                return -H_ECANCELED;
            }
            return x.res == -H_EINTR ? in_read_once(buf) : x.res;
        }
    }
    int64_t r;
    do {
        r = ergo_sys_read(0, buf, HOST_READ_CHUNK);
    } while (r == -H_EINTR);
    return r;
}

/* One read of at most HOST_READ_CHUNK bytes onto the end of in.buf. */
static void in_read(void) {
    if (in.cap - in.end < HOST_READ_CHUNK) {
        int64_t held = in.end - in.start;
        int64_t c = in.cap;
        while (c - held < HOST_READ_CHUNK) {
            c = c < HOST_READ_CHUNK ? 2 * HOST_READ_CHUNK : 2 * c;
        }
        if (c != in.cap) {
            uint8_t *q = (uint8_t *)ergo_alloc((size_t)c);
            if (q == NULL) {
                os_oom();
            }
            if (held > 0) {
                __builtin_memcpy(q, in.buf + in.start, (size_t)held);
            }
            if (in.buf != NULL) {
                ergo_free(in.buf);
            }
            in.buf = q;
            in.cap = c;
        } else if (held > 0) {
            __builtin_memmove(in.buf, in.buf + in.start, (size_t)held);
        }
        in.start = 0;
        in.end = held;
    }
    int64_t r = in_read_once(in.buf + in.end);
    if (r > 0) {
        in.end += r;
    } else {
        in.ended = true;
        in.err = r < 0 ? -r : 0;
    }
}

/* The rest of standard input; a read failure fails the whole (its bytes
   are dropped) and is taken. */
ErgoHostText ergo_io_read_all(void) {
    while (!in.ended) {
        in_read();
    }
    ErgoHostText r;
    r.err = in.err;
    in.ended = false;
    in.err = 0;
    if (r.err != 0) {
        /* A stopped read keeps what it read for the next reader; any
           other failure fails the whole. */
        if (r.err != H_ECANCELED) {
            in.start = in.end = 0;
        }
        r.v = ergo_host_text((const uint8_t *)"", 0);
        return r;
    }
    r.v = ergo_host_text(in.buf + in.start, in.end - in.start);
    in.start = in.end = 0;
    return r;
}

/* The next line of standard input without its line feed (ok 1); at the
   end of the input the rest is the last line; then ok 0 and err the read
   error (0 at the end), taken once. */
ErgoHostLine ergo_io_line(void) {
    ErgoHostLine r;
    int64_t scanned = in.start;
    for (;;) {
        for (int64_t i = scanned; i < in.end; i++) {
            if (in.buf[i] == '\n') {
                r.v = ergo_host_text(in.buf + in.start, i - in.start);
                r.ok = true;
                r.err = 0;
                in.start = i + 1;
                return r;
            }
        }
        if (in.ended) {
            break;
        }
        int64_t held = in.end - in.start;
        in_read();
        scanned = in.start + held;
    }
    /* A stopped read is no end: the unfinished line stays held. */
    if (in.end > in.start && in.err != H_ECANCELED) {
        r.v = ergo_host_text(in.buf + in.start, in.end - in.start);
        r.ok = 1;
        r.err = 0;
        in.start = in.end = 0;
        return r;
    }
    r.v = ergo_host_text((const uint8_t *)"", 0);
    r.ok = 0;
    r.err = in.err;
    in.ended = false;
    in.err = 0;
    return r;
}

/* The next chunk of standard input, at most max bytes (65536, std io's
   DefaultChunk, when max is not positive), as runtime/v1's IOHostRead
   answers it for std io's readBody (touched for CALL: POLY's rows): what
   the buffer holds, or what the next read lands, without waiting to fill
   max; at the end "" and the read error (0 at the end), taken once. */
ErgoHostText ergo_io_read_chunk(int64_t max) {
    ErgoHostText r;
    if (max <= 0) {
        max = 65536;
    }
    for (;;) {
        int64_t held = in.end - in.start;
        if (held > 0) {
            int64_t n = held < max ? held : max;
            r.v = ergo_host_text(in.buf + in.start, n);
            r.err = 0;
            in.start += n;
            if (in.start == in.end) {
                in.start = in.end = 0;
            }
            return r;
        }
        if (in.ended) {
            break;
        }
        in_read();
    }
    r.v = ergo_host_text((const uint8_t *)"", 0);
    r.err = in.err;
    in.ended = false;
    in.err = 0;
    return r;
}

/* ---- std term (runtime/v1 term.go, term_unix.go; signal/term.go) ---- */

/* The kernel's struct termios (TCGETS), with room past its 36 bytes. */
typedef struct {
    uint32_t iflag, oflag, cflag, lflag;
    uint8_t line;
    uint8_t cc[19];
    uint8_t pad[28];
} HTermios;

enum {
    H_TCGETS = 0x5401, H_TCSETS = 0x5402, H_TIOCGWINSZ = 0x5413,
    /* c_iflag, c_lflag, c_cflag bits and c_cc indexes (asm-generic/termbits.h) */
    H_IGNBRK = 01, H_BRKINT = 02, H_PARMRK = 010, H_ISTRIP = 040, H_INLCR = 0100,
    H_IGNCR = 0200, H_ICRNL = 0400, H_IXON = 02000,
    H_ISIG = 01, H_ICANON = 02, H_ECHO = 010, H_ECHOE = 020, H_ECHOK = 040,
    H_ECHONL = 0100, H_IEXTEN = 0100000,
    H_CSIZE = 060, H_CS8 = 060, H_PARENB = 0400,
    H_VTIME = 5, H_VMIN = 6,
    H_SIGWINCH = 28, H_POLLIN = 1, H_SFD_NONBLOCK = 04000, H_SFD_CLOEXEC = 02000000
};

/* The states each Enter saved, latest last (Go's termStack), under
   term_mu with the terminal's own state: Enters and Leaves on two workers
   take turns. */
static struct {
    HTermios *saved;
    int64_t n, cap;
} term;

static ErgoLock term_mu = ERGO_LOCK_INIT;

static bool term_get(HTermios *t) {
    __builtin_memset(t, 0, sizeof *t);
    return ergo_sys_call6(ERGO_NR_IOCTL, 0, H_TCGETS, (int64_t)(uintptr_t)t, 0, 0, 0) == 0;
}

static bool term_set(const HTermios *t) {
    return ergo_sys_call6(ERGO_NR_IOCTL, 0, H_TCSETS, (int64_t)(uintptr_t)t, 0, 0, 0) == 0;
}

/* std term's Enter (runtime/v1 TermHostEnter): mode 0 raw (cfmakeraw
   without its output change: Go's rawState), 1 no echo (noEchoState),
   on standard input's terminal; 1 when it was entered and its state
   before is pushed, 0 when standard input is no terminal. */
int64_t ergo_term_enter(int64_t mode) {
    HTermios before;
    ergo_lock(&term_mu);
    if (!term_get(&before)) {
        ergo_unlock(&term_mu);
        return 0;
    }
    HTermios next = before;
    if (mode == 0) {
        next.iflag &= ~(uint32_t)(H_IGNBRK | H_BRKINT | H_PARMRK | H_ISTRIP | H_INLCR | H_IGNCR | H_ICRNL | H_IXON);
        next.lflag &= ~(uint32_t)(H_ECHO | H_ECHONL | H_ICANON | H_ISIG | H_IEXTEN);
        next.cflag &= ~(uint32_t)(H_CSIZE | H_PARENB);
        next.cflag |= H_CS8;
        next.cc[H_VMIN] = 1;
        next.cc[H_VTIME] = 0;
    } else {
        next.lflag &= ~(uint32_t)(H_ECHO | H_ECHOE | H_ECHOK | H_ECHONL);
    }
    if (!term_set(&next)) {
        ergo_unlock(&term_mu);
        return 0;
    }
    if (term.n == term.cap) {
        int64_t c = term.cap == 0 ? 4 : 2 * term.cap;
        HTermios *q = (HTermios *)ergo_alloc((size_t)c * sizeof(HTermios));
        if (q == NULL) {
            os_oom();
        }
        if (term.n > 0) {
            __builtin_memcpy(q, term.saved, (size_t)term.n * sizeof(HTermios));
            ergo_free(term.saved);
        }
        term.saved = q;
        term.cap = c;
    }
    term.saved[term.n++] = before;
    ergo_unlock(&term_mu);
    return 1;
}

/* std term's Leave (runtime/v1 TermLeave): standard input's terminal
   back to the state the latest Enter not yet left saved; with none,
   nothing. */
void ergo_term_leave(void) {
    ergo_lock(&term_mu);
    if (term.n > 0) {
        term.n--;
        (void)term_set(&term.saved[term.n]);
    }
    ergo_unlock(&term_mu);
}

/* The size of fd's terminal (runtime/v1 TermHostSize). */
ErgoTermSize ergo_term_size(int64_t fd) {
    struct { uint16_t row, col, x, y; } w = {0, 0, 0, 0};
    ErgoTermSize r = {0, 0, false};
    if (ergo_sys_call6(ERGO_NR_IOCTL, fd, H_TIOCGWINSZ, (int64_t)(uintptr_t)&w, 0, 0, 0) == 0) {
        r.cols = w.col;
        r.rows = w.row;
        r.ok = 1;
    }
    return r;
}

/* std term's ReadKey's take (runtime/v1 TermDrop): the first n bytes of
   standard input's buffer dropped (all of them when it holds fewer). */
void ergo_term_drop(int64_t n) {
    int64_t held = in.end - in.start;
    in.start += n < 0 ? 0 : (n < held ? n : held);
    if (in.start == in.end) {
        in.start = in.end = 0;
    }
}

/* The descriptor a change of the window's size (SIGWINCH) makes readable,
   made at the first peek (Go's signal.Notify at its first): the signal is
   blocked and taken through a signalfd, so one that came while no peek
   waited stays pending for the next, as Go's channel of one keeps it. A
   child exec starts unblocks every signal before its execve. -1 when the
   host gives none: the peek then waits on the input alone. */
static int64_t winch = -2;
static int64_t wake_efd = -2;
/* Held where either is made, at its first use on any worker. */
static ErgoLock term_fd_mu = ERGO_LOCK_INIT;

__attribute__((weak)) bool ergo_fiber_stopping(void);

static bool term_stopping(void) {
    return ergo_fiber_stopping != NULL && ergo_fiber_stopping();
}

static int64_t term_winch_fd(void) {
    ergo_lock(&term_fd_mu);
    if (winch == -2) {
        uint64_t set = 1ull << (H_SIGWINCH - 1);
        winch = ergo_sys_call6(ERGO_NR_RT_SIGPROCMASK, 0 /* SIG_BLOCK */, (int64_t)(uintptr_t)&set, 0, 8, 0, 0);
        if (winch == 0) {
            winch = ergo_sys_call6(ERGO_NR_SIGNALFD4, -1, (int64_t)(uintptr_t)&set, 8, H_SFD_NONBLOCK | H_SFD_CLOEXEC, 0, 0);
        }
        winch = winch < 0 ? -1 : winch;
    }
    int64_t fd = winch;
    ergo_unlock(&term_fd_mu);
    return fd;
}

/* The descriptor an async ergo_term_wake makes readable, made at its
   first wake or poll: -1 when the host gives none. */
static int64_t term_wake_fd(void) {
    ergo_lock(&term_fd_mu);
    if (wake_efd == -2) {
        wake_efd = ergo_sys_call6(ERGO_NR_EVENTFD2, 0, H_SFD_NONBLOCK | H_SFD_CLOEXEC, 0, 0, 0, 0);
        wake_efd = wake_efd < 0 ? -1 : wake_efd;
    }
    int64_t fd = wake_efd;
    ergo_unlock(&term_fd_mu);
    return fd;
}

/* std term's Wake (runtime/v1 TermWake): marks the poller woken; the
   waiting or next poll drains the eventfd and answers woke=true. */
void ergo_term_wake(void) {
    int64_t fd = term_wake_fd();
    if (fd >= 0) {
        uint64_t one = 1;
        (void)ergo_sys_write((int32_t)fd, &one, sizeof one);
    }
}

static void term_clock(int64_t *sec, int64_t *nsec) {
    struct { int64_t sec, nsec; } t = {0, 0};
    if (ergo_sys_call6(ERGO_NR_CLOCK_GETTIME, 1 /* CLOCK_MONOTONIC */, (int64_t)(uintptr_t)&t, 0, 0, 0, 0) != 0) {
        t.sec = 0;
        t.nsec = 0;
    }
    *sec = t.sec;
    *nsec = t.nsec;
}

static ErgoTermPeek peeked(bool end, bool resized) {
    ErgoTermPeek r;
    r.bytes = ergo_host_text(in.buf + in.start, in.end - in.start);
    r.end = end;
    r.resized = resized;
    r.err = 0;
    return r;
}

/* std term's ReadKey's wait (runtime/v1/signal TermHostPeek): until
   standard input's buffer holds more than have bytes, the input ended, or
   the window's size changed, then the buffer, not taken. The end of the
   input stays, so every later peek sees it; a read failure is given once,
   as its errno. One task: the wait has no stop. */
ErgoTermPeek ergo_term_peek(int64_t have) {
    int64_t winch_fd = term_winch_fd();
    for (;;) {
        if (in.end - in.start > have || in.ended) {
            if (in.ended && in.err != 0) {
                ErgoTermPeek r;
                r.bytes = ergo_host_text((const uint8_t *)"", 0);
                r.end = false;
                r.resized = false;
                r.err = in.err;
                in.ended = false;
                in.err = 0;
                return r;
            }
            return peeked(in.ended, false);
        }
        struct { int32_t fd; int16_t events, revents; } fds[2] = {{0, H_POLLIN, 0}, {(int32_t)winch_fd, H_POLLIN, 0}};
        ergo_stdout_flush();
        int64_t r = ergo_sys_call6(ERGO_NR_PPOLL, (int64_t)(uintptr_t)fds, winch_fd >= 0 ? 2 : 1, 0, 0, 8, 0);
        if (r == -H_EINTR) {
            continue;
        }
        if (r > 0 && winch_fd >= 0 && fds[1].revents != 0) {
            uint8_t info[128 * 4]; /* struct signalfd_siginfo is 128 bytes */
            while (ergo_sys_read((int32_t)winch_fd, info, sizeof info) > 0) {
            }
            return peeked(false, true);
        }
        in_read();
    }
}

/* std term's PollKey's wait (runtime/v1 TermPoll): until standard input's
   buffer holds more than have bytes or ended (ready), a window change
   (resized), an async wake (woke), or timeout_ns nanoseconds pass (all
   false), then the flags; a stopping fiber reports stopped at once or
   after its wait. timeout_ns 0 polls the descriptors without waiting and
   a negative one waits with no deadline. */
ErgoTermPoll ergo_term_poll(int64_t have, int64_t timeout_ns) {
    ErgoTermPoll r = {false, false, false, false};
    if (term_stopping()) {
        r.stopped = true;
        return r;
    }
    int64_t winch_fd = term_winch_fd();
    int64_t wake_fd = term_wake_fd();
    bool timed = timeout_ns >= 0;
    int64_t deadline_s = 0, deadline_ns = 0;
    if (timed && timeout_ns > 0) {
        int64_t now_s, now_ns;
        term_clock(&now_s, &now_ns);
        deadline_s = now_s + timeout_ns / 1000000000;
        deadline_ns = now_ns + timeout_ns % 1000000000;
        if (deadline_ns >= 1000000000) {
            deadline_ns -= 1000000000;
            deadline_s += 1;
        }
    }
    for (;;) {
        if (term_stopping()) {
            r.stopped = true;
            return r;
        }
        if (in.end - in.start > have || in.ended) {
            r.ready = true;
            return r;
        }
        int64_t winch_at = -1, wake_at = -1;
        struct { int32_t fd; int16_t events, revents; } fds[3] = {{0, H_POLLIN, 0}, {0, 0, 0}, {0, 0, 0}};
        int64_t nfds = 1;
        if (winch_fd >= 0) {
            fds[nfds].fd = (int32_t)winch_fd;
            fds[nfds].events = H_POLLIN;
            winch_at = nfds;
            nfds++;
        }
        if (wake_fd >= 0) {
            fds[nfds].fd = (int32_t)wake_fd;
            fds[nfds].events = H_POLLIN;
            wake_at = nfds;
            nfds++;
        }
        struct { int64_t sec, nsec; } ts = {0, 0};
        if (timed && timeout_ns > 0) {
            int64_t now_s, now_ns;
            term_clock(&now_s, &now_ns);
            ts.sec = deadline_s - now_s;
            ts.nsec = deadline_ns - now_ns;
            if (ts.nsec < 0) {
                ts.nsec += 1000000000;
                ts.sec -= 1;
            }
            if (ts.sec < 0) {
                r.stopped = term_stopping();
                return r;
            }
        }
        if (timeout_ns != 0) {
            ergo_stdout_flush();
        }
        int64_t pr = ergo_sys_call6(ERGO_NR_PPOLL, (int64_t)(uintptr_t)fds, nfds, timed ? (int64_t)(uintptr_t)&ts : 0, 0, 8, 0);
        if (pr == -H_EINTR) {
            continue;
        }
        if (pr == 0) {
            r.stopped = term_stopping();
            return r;
        }
        if (pr < 0) {
            r.stopped = term_stopping();
            return r;
        }
        if (winch_at >= 0 && fds[winch_at].revents != 0) {
            uint8_t info[128 * 4]; /* struct signalfd_siginfo is 128 bytes */
            while (ergo_sys_read((int32_t)winch_fd, info, sizeof info) > 0) {
            }
            r.resized = true;
        }
        if (wake_at >= 0 && fds[wake_at].revents != 0) {
            uint64_t n = 0;
            while (ergo_sys_read((int32_t)wake_fd, &n, sizeof n) > 0) {
            }
            r.woke = true;
        }
        if (fds[0].revents != 0) {
            if (term_stopping()) {
                r.stopped = true;
                return r;
            }
            in_read();
            if (term_stopping() && in.ended && in.err == H_ECANCELED) {
                in.ended = false;
                in.err = 0;
                r.stopped = true;
                return r;
            }
        }
        if (r.resized || r.woke || term_stopping()) {
            if (in.end - in.start > have || in.ended) {
                r.ready = true;
            }
            if (term_stopping()) {
                r.stopped = true;
            }
            return r;
        }
    }
}

/* The page size, as Go's os.Getpagesize reads it: the AT_PAGESZ entry
   (6) of the auxiliary vector the kernel gave the process, read from
   /proc/self/auxv (the runtime keeps argv and envp, not the vector),
   else 4096. Read once; a second read gives the same answer. */
int64_t ergo_os_pagesize(void) {
    static _Atomic int64_t page;
    int64_t p = atomic_load_explicit(&page, memory_order_relaxed);
    if (p > 0) {
        return p;
    }
    p = 4096;
    int64_t fd = ergo_sys_openat(H_AT_FDCWD, "/proc/self/auxv", H_O_RDONLY_CLOEXEC, 0);
    if (fd >= 0) {
        uint64_t v[64];
        uint8_t *b = (uint8_t *)v;
        int64_t have = 0;
        bool done = false;
        while (!done) {
            int64_t n = ergo_sys_call6(ERGO_NR_READ, fd, (int64_t)(uintptr_t)(b + have), (int64_t)sizeof v - have, 0, 0, 0);
            if (n == -H_EINTR) {
                continue;
            }
            if (n <= 0) {
                break;
            }
            have += n;
            int64_t i = 0;
            for (; i + 1 < have / 8; i += 2) {
                if (v[i] == 0) {
                    done = true;
                    break;
                }
                if (v[i] == 6 && v[i + 1] > 0) {
                    p = (int64_t)v[i + 1];
                    done = true;
                    break;
                }
            }
            if (!done) {
                /* Keep the bytes of an entry not yet whole. */
                int64_t keep = have - i * 8;
                __builtin_memmove(b, b + i * 8, (size_t)keep);
                have = keep;
            }
        }
        (void)ergo_sys_call6(ERGO_NR_CLOSE, fd, 0, 0, 0, 0, 0);
    }
    atomic_store_explicit(&page, p, memory_order_relaxed);
    return p;
}

/* The kernel's struct statfs on a 64-bit Linux (amd64's and the generic
   one arm64 uses are the same words). */
typedef struct HostKStatfs {
    int64_t type;
    int64_t bsize;
    uint64_t blocks;
    uint64_t bfree;
    uint64_t bavail;
    uint64_t files;
    uint64_t ffree;
    int32_t fsid[2];
    int64_t namelen;
    int64_t frsize;
    int64_t flags;
    int64_t spare[4];
} HostKStatfs;

typedef struct ErgoHostStatfs {
    int64_t blocks;
    int64_t bfree;
    int64_t bavail;
    int64_t unit;
    int64_t err;
} ErgoHostStatfs;

/* getfsstat's packed answer for std os/host's rawGetfsstat (runtime/v1's
   OSHostGetfsstat): three strings and seven kernel words per mounted
   filesystem, flat, and the errno. The Darwin body is
   ergo_os_darwin.c's; this file's is the stub below. */
typedef struct ErgoHostMounts {
    ErgoSlice texts;
    ErgoSlice counts;
    int64_t err;
} ErgoHostMounts;

int64_t ergo_host_cpath(const uint8_t *p, int64_t n, char out[4096]);

/* runtime/v1's OSHostStatfs, std os/host's rawStatfs: the statfs system
   call's raw answer for the path, its blocks, free and available blocks
   as the kernel's unsigned words, the byte size of one block (the
   fragment size when the kernel gives one, else the block size, as
   hostfs.Statfs reads it) and the errno, 0 on success. Like Go's
   syscall.Statfs it makes the call once (no retry on EINTR); a name with
   a NUL fails EINVAL before the call. */
ErgoHostStatfs ergo_os_statfs(const uint8_t *p, int64_t n) {
    ErgoHostStatfs r = {0, 0, 0, 0, 0};
    char c[HOST_CWD_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e == 0) {
        HostKStatfs st;
        e = ergo_sys_call6(HOST_NR_STATFS, (int64_t)(uintptr_t)c, (int64_t)(uintptr_t)&st, 0, 0, 0, 0);
        if (e == 0) {
            r.blocks = (int64_t)st.blocks;
            r.bfree = (int64_t)st.bfree;
            r.bavail = (int64_t)st.bavail;
            r.unit = st.frsize > 0 ? st.frsize : st.bsize;
        }
    }
    r.err = -e;
    return r;
}

/* runtime/v1's OSHostGetfsstat, std os/host's rawGetfsstat, off Darwin:
   there is no getfsstat call to make, so the packed answer is empty
   and the errno is ENOSYS, as hostfs.Getfsstat fails on this OS (Linux
   reads /proc/self/mountinfo instead). */
ErgoHostMounts ergo_os_getfsstat(void) {
    ErgoHostMounts r;
    r.texts = fresh_slice(NULL, 0);
    r.counts.ptr = ergo_host_block(0);
    r.counts.len = 0;
    r.counts.cap = 0;
    r.err = ENOSYS;
    return r;
}

/* Go's os.Getpid (std os's hostPid; touched for CALL: POLY's rows). */
int64_t ergo_os_getpid(void) { return ergo_sys_call6(ERGO_NR_GETPID, 0, 0, 0, 0, 0, 0); }

/* The count of processors this process may run on, as std os's NumCPU
   reads it: the set bits of the affinity mask sched_getaffinity writes,
   which returns the mask's bytes. A failed call answers 0; std os's
   numCPUFloor makes NumCPU's answer at least 1. */
int64_t ergo_os_num_cpu(void) {
    uint64_t m[HOST_CPU_MASK_BYTES / 8] = {0};
    int64_t r = ergo_sys_call6(ERGO_NR_SCHED_GETAFFINITY, 0, HOST_CPU_MASK_BYTES, (int64_t)(uintptr_t)m, 0, 0, 0);
    if (r <= 0) {
        return 0;
    }
    int64_t n = 0;
    for (int64_t i = 0; i < r / 8; i++) {
        /* No __builtin_popcountll: without -mpopcnt it calls libgcc. */
        for (uint64_t x = m[i]; x != 0u; x &= x - 1u) {
            n++;
        }
    }
    return n;
}

/* Go's os.Executable on Linux, raw, as runtime/v1's OSHostExecutable
   answers it for std os's executableBody: os.Readlink("/proc/self/exe")
   with a " (deleted)" suffix trimmed; a failure's v is the operation and
   path Go's error names ("readlink /proc/self/exe") and err its errno.
   Go doubles its buffer until the link fits; the kernel writes at most
   PATH_MAX (4096) bytes for this link, so one buffer past that holds
   every answer. */
ErgoHostText ergo_os_executable(void) {
    static const char proc[] = "/proc/self/exe";
    static const char op[] = "readlink /proc/self/exe";
    static const char deleted[] = " (deleted)";
    char buf[HOST_CWD_MAX + 1];
    ErgoHostText r;
    int64_t n;
    do {
        n = ergo_sys_readlinkat(H_AT_FDCWD, proc, buf, sizeof buf);
    } while (n == -H_EINTR);
    if (n < 0) {
        r.v = ergo_host_text((const uint8_t *)op, (int64_t)(sizeof(op) - 1u));
        r.err = -n;
        return r;
    }
    int64_t d = (int64_t)(sizeof(deleted) - 1u);
    if (n >= d) {
        int64_t i = 0;
        while (i < d && buf[n - d + i] == deleted[i]) {
            i++;
        }
        if (i == d) {
            n -= d;
        }
    }
    r.v = ergo_host_text((const uint8_t *)buf, n);
    r.err = 0;
    return r;
}

/* time.Host's clocks (runtime/v1 TimeHostNow and TimeHostMono; touched for
   CALL: POLY's rows). A Reading is the wall clock's Unix seconds and
   nanoseconds and the monotonic nanoseconds since the program's first
   read: Go's are since its start (hostStart), and a Mono is only ever
   compared with another of the same run, so the two starts read alike. */
typedef struct ErgoReading {
    int64_t sec;
    int64_t nsec;
    int64_t mono;
} ErgoReading;

uint64_t ergo_os_mono_ns(void);

/* The origin plus one (0: not yet read), set once by the run's first read
   with one compare-and-set: two workers' first reads at once agree on the
   winner's origin, with no lock on the read (ergo_host_clock_test.c). The
   read is one plain load where no thread races it. A reading taken before
   the winner's origin is 0, so none is below zero or falls. */
static uint64_t mono0;

int64_t ergo_time_host_mono(void) {
    uint64_t o = __atomic_load_n(&mono0, __ATOMIC_RELAXED);
    uint64_t now = ergo_os_mono_ns();
    if (o == 0u) {
        uint64_t want = now + 1u;
        if (__atomic_compare_exchange_n(&mono0, &o, want, false, __ATOMIC_RELAXED, __ATOMIC_RELAXED)) {
            o = want;
        }
    }
    uint64_t start = o - 1u;
    return now >= start ? (int64_t)(now - start) : 0;
}

ErgoReading ergo_time_host_now(void) {
    int64_t ts[2] = {0, 0};
    (void)ergo_sys_call6(ERGO_NR_CLOCK_GETTIME, 0 /* CLOCK_REALTIME */, (int64_t)(uintptr_t)ts, 0, 0, 0, 0);
    ErgoReading r;
    r.mono = ergo_time_host_mono();
    r.sec = ts[0];
    r.nsec = ts[1];
    return r;
}

static void rand_fill(uint8_t *buf, int64_t n) {
    int64_t done = 0;
    while (done < n) {
        int64_t chunk = n - done;
        if (chunk > 256) {
            chunk = 256;
        }
        int64_t r = ergo_sys_getrandom(buf + done, (size_t)chunk, 0u);
        if (r == -H_EINTR) {
            continue;
        }
        if (r <= 0) {
            static const char msg[] = "fatal error: crypto/rand: failed to read random data (see https://go.dev/issue/66821)\n";
            (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1u));
            ergo_sys_exit(2);
        }
        done += r;
    }
}

/* rand.Host's 64-bit kernel draw (runtime/v1/rand RandHostUint64). */
uint64_t ergo_rand_u64(void) {
    uint64_t v = 0;
    rand_fill((uint8_t *)&v, (int64_t)sizeof v);
    return v;
}

/* rand.SecureHost's n bytes of kernel randomness (runtime/v1/rand
   RandSecureBytes): filled in chunks of at most 256 bytes, matching Go's
   makeslice panic on a negative count. */
ErgoStr ergo_rand_bytes(int64_t n) {
    if (n < 0) {
        /* A defect, as Go's makeslice panic: it unwinds the running
           fiber to its boundary, Main's top ending the run. */
        static const char msg[] = "panic: runtime error: makeslice: len out of range\n";
        ergo_exit_defect((const uint8_t *)msg, (int64_t)(sizeof(msg) - 1u));
    }
    if (n == 0) {
        return ergo_host_text((const uint8_t *)"", 0);
    }
    uint8_t *q = ergo_host_block(n);
    rand_fill(q, n);
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

/* ---- std signal's host provider (runtime/v1/signal SignalNumber,
   SignalWatch and SignalUnwatch) ----

   A code names a stop: 1 SIGINT, 2 SIGTERM, 3 SIGHUP, 4 SIGUSR1, any
   other SIGUSR2 (std signal's codeOf, Go's signalOfCode). A watch is a
   queue (std signal's OpenQueue[int], a reference this table holds until
   the unwatch) and the codes it takes. The first watch of a signal
   installs sig_caught, which writes the signal's code, one byte, to the
   write end of a non-blocking pipe and nothing else: one system call, no
   lock and no allocation, so it is async-signal-safe; a full pipe drops
   the byte, as the host coalesces pending signals of one kind. One
   forwarding thread, started at the first watch, reads the pipe and
   offers each code to every watch that takes it (Go's forwarding
   goroutine's q.Offer): an Offer never waits, and a stop that finds a
   queue full is dropped. The last unwatch of a signal gives it the action
   Go's os/signal leaves after signal.Stop: the default, ending the
   process, for SIGINT, SIGTERM and SIGHUP; caught and dropped for SIGUSR1
   and SIGUSR2 (Go's runtime catches them and takes no action), with a
   handler rather than SIG_IGN so an exec'd child starts with the default,
   as Go's does. */

enum {
    SIG_HUP = 1, SIG_INT = 2, SIG_USR1 = 10, SIG_USR2 = 12, SIG_TERM = 15,
    SIG_SA_RESTORER = 0x04000000, SIG_SA_RESTART = 0x10000000,
    SIG_O_NONBLOCK = 04000, SIG_O_CLOEXEC = 02000000,
    SIG_F_GETFL = 3, SIG_F_SETFL = 4
};

/* The kernel's struct sigaction (amd64 and arm64 alike). */
typedef struct {
    void (*handler)(int);
    uint64_t flags;
    void (*restorer)(void);
    uint64_t mask;
} SigAction;

#if defined(__x86_64__)
/* The return from a handler (amd64 needs SA_RESTORER: no libc gives it). */
void ergo_signal_restorer(void);
__asm__(
    ".text\n"
    ".globl ergo_signal_restorer\n"
    ".hidden ergo_signal_restorer\n"
    ".type ergo_signal_restorer,@function\n"
    "ergo_signal_restorer:\n"
    "\tmovq $15, %rax\n"
    "\tsyscall\n"
    "\thlt\n");
#endif

typedef struct SigWatch {
    struct SigWatch *next;
    int64_t id;
    void *q;
    uint32_t codes;
    /* The scheduler that counts this watch as a wake to come
       (ergo_sched_hold): this file's thread may wake a fiber of it. */
    void *held_by;
} SigWatch;

/* sched.c's, weak: a program with no task links no scheduler, and its
   watch is counted nowhere. */
__attribute__((weak)) void *ergo_sched_hold(void);
__attribute__((weak)) void ergo_sched_unhold(void *sched);

static struct {
    ErgoLock lock;
    SigWatch *watches;
    int64_t next;
    int64_t held[6];
    bool started;
    ErgoThread thread;
    int32_t rd;
} sig = {ERGO_LOCK_INIT, NULL, 0, {0}, false, {0}, -1};

/* The write end sig_caught writes; set before any handler is. */
static _Atomic int32_t sig_wr = -1;

static int64_t sig_of_code(int64_t code) {
    switch (code) {
    case 1:
        return SIG_INT;
    case 2:
        return SIG_TERM;
    case 3:
        return SIG_HUP;
    case 4:
        return SIG_USR1;
    default:
        return SIG_USR2;
    }
}

static int64_t code_of_sig(int64_t s) {
    switch (s) {
    case SIG_INT:
        return 1;
    case SIG_TERM:
        return 2;
    case SIG_HUP:
        return 3;
    case SIG_USR1:
        return 4;
    default:
        return 5;
    }
}

static void sig_caught(int s) {
    uint8_t c = (uint8_t)code_of_sig(s);
    (void)ergo_sys_call6(ERGO_NR_WRITE, atomic_load_explicit(&sig_wr, memory_order_relaxed), (int64_t)(uintptr_t)&c, 1, 0, 0, 0);
}

static void sig_set(int64_t code, void (*h)(int)) {
    SigAction a;
    a.handler = h;
    a.flags = SIG_SA_RESTART;
    a.restorer = NULL;
    a.mask = 0u;
#if defined(__x86_64__)
    a.flags |= SIG_SA_RESTORER;
    a.restorer = ergo_signal_restorer;
#endif
    (void)ergo_sys_call6(ERGO_NR_RT_SIGACTION, sig_of_code(code), (int64_t)(uintptr_t)&a, 0, 8, 0, 0);
}

/* The forwarding thread: each code the pipe gives goes to every watch of
   it, by Offer. Under the table's lock, so an unwatch that returned has
   no Offer to its queue left. */
static void sig_forward(void *arg) {
    (void)arg;
    uint8_t buf[64];
    for (;;) {
        int64_t n = ergo_sys_read(sig.rd, buf, sizeof buf);
        if (n <= 0) {
            continue;
        }
        ergo_lock(&sig.lock);
        for (int64_t i = 0; i < n; i++) {
            int64_t code = (int64_t)buf[i];
            for (SigWatch *w = sig.watches; w != NULL; w = w->next) {
                if ((w->codes & (1u << code)) != 0u) {
                    (void)ergo_queue_offer(w->q, &code);
                }
            }
        }
        ergo_unlock(&sig.lock);
    }
}

#define SIG_DEFECT(lit) ergo_exit_defect((const uint8_t *)(lit), (int64_t)(sizeof(lit) - 1u))

/* The pipe and the forwarding thread, at the first watch (the lock held). */
static void sig_start(void) {
    int32_t fds[2];
    if (ergo_sys_call6(ERGO_NR_PIPE2, (int64_t)(uintptr_t)fds, SIG_O_CLOEXEC, 0, 0, 0, 0) != 0) {
        SIG_DEFECT("fatal error: signal: no pipe for the signal watch\n");
    }
    int64_t fl = ergo_sys_call6(ERGO_NR_FCNTL, fds[1], SIG_F_GETFL, 0, 0, 0, 0);
    (void)ergo_sys_call6(ERGO_NR_FCNTL, fds[1], SIG_F_SETFL, (fl < 0 ? 0 : fl) | SIG_O_NONBLOCK, 0, 0, 0);
    sig.rd = fds[0];
    atomic_store_explicit(&sig_wr, fds[1], memory_order_release);
    if (ergo_thread_start(&sig.thread, sig_forward, NULL) != 0) {
        SIG_DEFECT("fatal error: signal: no thread for the signal watch\n");
    }
    sig.started = true;
}

/* The host number of a stop code's signal (Go's SignalNumber). */
int64_t ergo_signal_number(int64_t code) { return sig_of_code(code); }

/* std signal's Watch (Go's SignalWatch): from now until
   ergo_signal_unwatch of the number it returns, each signal of kinds
   (codes) is offered to q as its code instead of taking its action. */
int64_t ergo_signal_watch(void *q, const int64_t *kinds, int64_t n, int64_t cap) {
    (void)cap;
    SigWatch *w = (SigWatch *)ergo_alloc(sizeof *w);
    w->q = ergo_rc_dup(q);
    w->codes = 0u;
    /* Before the thread can offer to it. */
    w->held_by = ergo_sched_hold != NULL ? ergo_sched_hold() : NULL;
    for (int64_t i = 0; i < n; i++) {
        w->codes |= 1u << code_of_sig(sig_of_code(kinds[i]));
    }
    ergo_lock(&sig.lock);
    if (!sig.started) {
        sig_start();
    }
    w->id = ++sig.next;
    w->next = sig.watches;
    sig.watches = w;
    for (int64_t c = 1; c <= 5; c++) {
        if ((w->codes & (1u << c)) != 0u && sig.held[c]++ == 0) {
            sig_set(c, sig_caught);
        }
    }
    ergo_unlock(&sig.lock);
    return w->id;
}

/* std signal's Unwatch (Go's SignalUnwatch): the kinds watch id took get
   back Go's action after signal.Stop unless another watch still takes
   them, and its queue gets no more stops. A second call does nothing. */
void ergo_signal_unwatch(int64_t id) {
    ergo_lock(&sig.lock);
    SigWatch **at = &sig.watches;
    while (*at != NULL && (*at)->id != id) {
        at = &(*at)->next;
    }
    SigWatch *w = *at;
    if (w != NULL) {
        *at = w->next;
        for (int64_t c = 1; c <= 5; c++) {
            if ((w->codes & (1u << c)) != 0u && --sig.held[c] == 0 && c <= 3) {
                sig_set(c, NULL);
            }
        }
    }
    ergo_unlock(&sig.lock);
    if (w != NULL) {
        /* After the lock: no offer to its queue is under way. */
        if (ergo_sched_unhold != NULL) {
            ergo_sched_unhold(w->held_by);
        }
        ergo_handle_drop(w->q);
        ergo_free(w);
    }
}
