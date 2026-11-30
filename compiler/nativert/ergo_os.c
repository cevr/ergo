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

   One thread: the native program runs on one worker (NB-4); the scheduler
   lane's freestanding port owns making these lazy tables thread-safe. */

#include "ergo_rt.h"

enum {
    HOST_BYTES = 0x5354u,
    H_EINTR = 4,
    H_ENOENT = 2,
    H_EINVAL = 22,
    HOST_CWD_MAX = 4096,
    HOST_READ_CHUNK = 65536
};

typedef struct ErgoHostText {
    ErgoStr v;
    int64_t err;
} ErgoHostText;

typedef struct ErgoHostLine {
    ErgoStr v;
    int64_t ok;
    int64_t err;
} ErgoHostLine;

int64_t ergo_rt_argc(void);
char **ergo_rt_argv(void);
char **ergo_rt_envp(void);
int64_t ergo_sys_getcwd(char *buf, size_t n);
uint8_t *ergo_host_block(int64_t cap);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

ErgoSlice ergo_os_args(void);
int64_t ergo_os_has_env(const uint8_t *k, int64_t kn);
ErgoStr ergo_os_getenv(const uint8_t *k, int64_t kn);
ErgoSlice ergo_os_env_entries(void);
ErgoHostText ergo_os_getcwd(void);
ErgoHostText ergo_io_read_all(void);
ErgoHostLine ergo_io_line(void);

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

/* A static block holding the n bytes at p: its dup and drop do nothing. */
static ErgoStr static_text(const uint8_t *p, int64_t n) {
    if (n > (int64_t)0x7FFFFFFF) {
        os_oom();
    }
    uint8_t *q = ergo_rc_alloc((uint32_t)(n == 0 ? 1 : n), HOST_BYTES, ERGO_RC_FLAG_STATIC);
    if (q == NULL) {
        os_oom();
    }
    if (n > 0) {
        __builtin_memcpy(q, p, (size_t)n);
    }
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

static ErgoStr *static_table(int64_t n) {
    ErgoStr *t = (ErgoStr *)ergo_alloc((size_t)(n == 0 ? 1 : n) * sizeof(ErgoStr));
    if (t == NULL) {
        os_oom();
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

/* Go's os.Args[1:] in a fresh slice: empty when argc < 2. */
ErgoSlice ergo_os_args(void) {
    if (!args.made) {
        int64_t argc = ergo_rt_argc();
        char **argv = ergo_rt_argv();
        args.n = argc > 1 ? argc - 1 : 0;
        args.v = static_table(args.n);
        for (int64_t i = 0; i < args.n; i++) {
            args.v[i] = static_text((const uint8_t *)argv[i + 1], cstr_len(argv[i + 1]));
        }
        args.made = true;
    }
    return fresh_slice(args.v, args.n);
}

/* The environment as Go's syscall package reads it (env_unix.go copyenv):
   every entry, and for each the length of its name (-1 when it has no
   '=') and its value; a name's first entry is the one Getenv reads. */
static struct {
    bool made;
    int64_t n;
    ErgoStr *entry;
    ErgoStr *value;
    int64_t *name;
} env;

static void env_make(void) {
    if (env.made) {
        return;
    }
    char **envp = ergo_rt_envp();
    int64_t n = 0;
    while (envp != NULL && envp[n] != NULL) {
        n++;
    }
    env.n = n;
    env.entry = static_table(n);
    env.value = static_table(n);
    env.name = (int64_t *)ergo_alloc((size_t)(n == 0 ? 1 : n) * sizeof(int64_t));
    if (env.name == NULL) {
        os_oom();
    }
    for (int64_t i = 0; i < n; i++) {
        int64_t len = cstr_len(envp[i]);
        env.entry[i] = static_text((const uint8_t *)envp[i], len);
        int64_t eq = -1;
        for (int64_t j = 0; j < len; j++) {
            if (envp[i][j] == '=') {
                eq = j;
                break;
            }
        }
        env.name[i] = eq;
        env.value[i] = eq < 0 ? env.entry[i] : static_text((const uint8_t *)envp[i] + eq + 1, len - eq - 1);
    }
    env.made = true;
}

/* The index of key's first entry, or -1: an empty key is never set. */
static int64_t env_find(const uint8_t *k, int64_t kn) {
    env_make();
    if (kn == 0) {
        return -1;
    }
    for (int64_t i = 0; i < env.n; i++) {
        if (env.name[i] == kn && __builtin_memcmp(env.entry[i].ptr, k, (size_t)kn) == 0) {
            return i;
        }
    }
    return -1;
}

/* Go's os.LookupEnv(key) found, even when its value is empty. */
int64_t ergo_os_has_env(const uint8_t *k, int64_t kn) {
    return env_find(k, kn) >= 0 ? 1 : 0;
}

/* Go's os.Getenv(key): "" when unset. */
ErgoStr ergo_os_getenv(const uint8_t *k, int64_t kn) {
    static ErgoStr unset;
    int64_t i = env_find(k, kn);
    if (i >= 0) {
        return env.value[i];
    }
    if (unset.ptr == NULL) {
        unset = static_text((const uint8_t *)"", 0);
    }
    return unset;
}

/* Every entry of the environment as the process started with it, in
   order, duplicates and entries with no '=' included: std os's Environ
   keeps a name's first and skips the rest, as Go's syscall does. */
ErgoSlice ergo_os_env_entries(void) {
    env_make();
    return fresh_slice(env.entry, env.n);
}

/* Go's syscall.Getwd: getcwd into a PATH_MAX buffer; EINVAL for a result
   with no NUL, ENOENT for one that is not absolute ("(unreachable)"). */
ErgoHostText ergo_os_getcwd(void) {
    char buf[HOST_CWD_MAX];
    int64_t n;
    do {
        n = ergo_sys_getcwd(buf, sizeof buf);
    } while (n == -H_EINTR);
    ErgoHostText r;
    r.err = 0;
    if (n < 0) {
        r.err = -n;
    } else if (n < 1 || n > HOST_CWD_MAX || buf[n - 1] != 0) {
        r.err = H_EINVAL;
    } else if (buf[0] != '/') {
        r.err = H_ENOENT;
    }
    r.v = r.err == 0 ? ergo_host_text((const uint8_t *)buf, n - 1) : ergo_host_text((const uint8_t *)"", 0);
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
    int64_t r;
    do {
        r = ergo_sys_read(0, in.buf + in.end, HOST_READ_CHUNK);
    } while (r == -H_EINTR);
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
        in.start = in.end = 0;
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
                r.ok = 1;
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
    if (in.end > in.start) {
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
