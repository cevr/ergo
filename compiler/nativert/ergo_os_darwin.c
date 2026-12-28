/* ergo_os_darwin.c: ergo_os.c's process primitives on Darwin, over
   libSystem (macOS has no stable system-call numbers a program may
   make, so each operation is the C library call Go's darwin port makes
   or its libSystem twin). The exported ABI is ergo_os.c's, entry for
   entry: the arguments, the environment, the working directory,
   standard input's one reader, std term, the page size, statfs, the
   pid, the CPU count, the executable, time.Host's clocks, rand.Host's
   draws and std signal's host provider. An errno word is Darwin's own
   number (std os's ErrnoText reads darwin's table when Current().OS is
   "darwin"); a signal number is Darwin's.

   The split matches io_darwin_kqueue.c's: on any other target this file
   is empty, so ergo_os.c (Linux) and its prebuilt digests do not move.
   The floor is ergo_sys_darwin.c's, macOS 14.4. */
#if defined(__APPLE__)
#include "ergo_os.h"

#include <errno.h>
#include <fcntl.h>
#include <mach-o/dyld.h>
#include <signal.h>
#include <stdlib.h>
#include <sys/event.h>
#include <sys/ioctl.h>
#include <sys/mount.h>
#include <sys/sysctl.h>
#include <sys/time.h>
#include <termios.h>
#include <time.h>
#include <unistd.h>

enum {
    HOST_BYTES = 0x5354u,
    H_EINTR = EINTR,
    H_ECANCELED = ECANCELED,
    HOST_PATH_MAX = 4096,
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

typedef struct ErgoHostStatfs {
    int64_t blocks;
    int64_t bfree;
    int64_t bavail;
    int64_t unit;
    int64_t err;
} ErgoHostStatfs;

/* getfsstat's packed answer for std os/host's rawGetfsstat (runtime/v1's
   OSHostGetfsstat): three strings and seven kernel words per mounted
   filesystem, flat, and the errno. */
typedef struct ErgoHostMounts {
    ErgoSlice texts;
    ErgoSlice counts;
    int64_t err;
} ErgoHostMounts;

typedef struct ErgoReading {
    int64_t sec;
    int64_t nsec;
    int64_t mono;
} ErgoReading;

uint8_t *ergo_host_block(int64_t cap);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);
int64_t ergo_host_cpath(const uint8_t *p, int64_t n, char out[HOST_PATH_MAX]);

ErgoSlice ergo_os_args(void);
int64_t ergo_os_has_env(const uint8_t *k, int64_t kn);
ErgoStr ergo_os_getenv(const uint8_t *k, int64_t kn);
ErgoSlice ergo_os_env_entries(void);
ErgoHostText ergo_os_getcwd(void);
ErgoHostText ergo_io_read_all(void);
ErgoHostLine ergo_io_line(void);
ErgoHostText ergo_io_read_chunk(int64_t max);
int64_t ergo_os_pagesize(void);
ErgoHostStatfs ergo_os_statfs(const uint8_t *p, int64_t n);
int64_t ergo_os_getpid(void);
int64_t ergo_os_num_cpu(void);
ErgoHostText ergo_os_executable(void);
int64_t ergo_time_host_mono(void);
ErgoReading ergo_time_host_now(void);
uint64_t ergo_rand_u64(void);
ErgoStr ergo_rand_bytes(int64_t n);
int64_t ergo_signal_number(int64_t code);
int64_t ergo_signal_watch(void *q, const int64_t *kinds, int64_t n, int64_t cap);
void ergo_signal_unwatch(int64_t id);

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

/* ---- ergo_fs.c's string blocks, weak ----
   ergo_fs.c's definitions win when it is linked; these let a program (or
   a test) that links no ergo_fs.c, and ergo_tokens.c and ergo_mapped.c
   beside it, take this file alone. The same bodies. */

/* A fresh counted block of cap bytes (one when cap is 0). */
__attribute__((weak)) uint8_t *ergo_host_block(int64_t cap) {
    if (cap < 0) {
        os_oom();
    }
    uint8_t *q = ergo_rc_alloc((uint64_t)(cap == 0 ? 1 : cap), HOST_BYTES, 0u);
    if (q == NULL) {
        os_oom();
    }
    return q;
}

/* A fresh string of the n bytes at p. */
__attribute__((weak)) ErgoStr ergo_host_text(const uint8_t *p, int64_t n) {
    uint8_t *q = ergo_host_block(n);
    if (n > 0) {
        __builtin_memcpy(q, p, (size_t)n);
    }
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

/* path as a NUL-terminated name in out: 0, or -EINVAL for an embedded NUL
   (Go's syscall.ByteSliceFromString) and -ENAMETOOLONG for a name that
   does not fit out with its NUL. */
__attribute__((weak)) int64_t ergo_host_cpath(const uint8_t *p, int64_t n, char out[HOST_PATH_MAX]) {
    for (int64_t i = 0; i < n; i++) {
        if (p[i] == 0) {
            return -EINVAL;
        }
    }
    if (n >= HOST_PATH_MAX) {
        return -ENAMETOOLONG;
    }
    if (n > 0) {
        __builtin_memcpy(out, p, (size_t)n);
    }
    out[n] = 0;
    return 0;
}

/* ---- The arguments and the environment (ergo_os.c's, word for word) ---- */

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

/* Go's os.Getwd after its $PWD step (std os's getwdWith takes that step
   and checks the answer names "."): getcwd(3), whose libSystem body
   finds a working directory of any length itself (F_GETPATH, then its
   own walk up ".."), so no walk of ours follows it; retried on EINTR.
   A failure's v is "getwd" and err its errno. */
ErgoHostText ergo_os_getcwd(void) {
    char *d;
    do {
        errno = 0;
        d = getcwd(NULL, 0);
    } while (d == NULL && errno == EINTR);
    ErgoHostText r;
    if (d == NULL) {
        r.v = ergo_host_text((const uint8_t *)"getwd", 5);
        r.err = errno != 0 ? errno : ENOENT;
        return r;
    }
    if (d[0] != '/') {
        free(d);
        r.v = ergo_host_text((const uint8_t *)"getwd", 5);
        r.err = ENOENT;
        return r;
    }
    r.v = ergo_host_text((const uint8_t *)d, cstr_len(d));
    r.err = 0;
    free(d);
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

/* The states each Enter saved, latest last (Go's termStack), under
   term_mu with the terminal's own state: Enters and Leaves on two workers
   take turns. */
static struct {
    struct termios *saved;
    int64_t n, cap;
} term;

static ErgoLock term_mu = ERGO_LOCK_INIT;

static bool term_get(struct termios *t) {
    __builtin_memset(t, 0, sizeof *t);
    return tcgetattr(0, t) == 0;
}

/* x/term's ioctl TIOCSETA: tcsetattr's TCSANOW. */
static bool term_set(const struct termios *t) {
    return tcsetattr(0, TCSANOW, t) == 0;
}

/* std term's Enter (runtime/v1 TermHostEnter): mode 0 raw (cfmakeraw
   without its output change: Go's rawState), 1 no echo (noEchoState),
   on standard input's terminal; 1 when it was entered and its state
   before is pushed, 0 when standard input is no terminal. */
int64_t ergo_term_enter(int64_t mode) {
    struct termios before;
    ergo_lock(&term_mu);
    if (!term_get(&before)) {
        ergo_unlock(&term_mu);
        return 0;
    }
    struct termios next = before;
    if (mode == 0) {
        next.c_iflag &= ~(tcflag_t)(IGNBRK | BRKINT | PARMRK | ISTRIP | INLCR | IGNCR | ICRNL | IXON);
        next.c_lflag &= ~(tcflag_t)(ECHO | ECHONL | ICANON | ISIG | IEXTEN);
        next.c_cflag &= ~(tcflag_t)(CSIZE | PARENB);
        next.c_cflag |= CS8;
        next.c_cc[VMIN] = 1;
        next.c_cc[VTIME] = 0;
    } else {
        next.c_lflag &= ~(tcflag_t)(ECHO | ECHOE | ECHOK | ECHONL);
    }
    if (!term_set(&next)) {
        ergo_unlock(&term_mu);
        return 0;
    }
    if (term.n == term.cap) {
        int64_t c = term.cap == 0 ? 4 : 2 * term.cap;
        struct termios *q = (struct termios *)ergo_alloc((size_t)c * sizeof(struct termios));
        if (q == NULL) {
            os_oom();
        }
        if (term.n > 0) {
            __builtin_memcpy(q, term.saved, (size_t)term.n * sizeof(struct termios));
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
    struct winsize w;
    __builtin_memset(&w, 0, sizeof w);
    ErgoTermSize r = {0, 0, false};
    if (ioctl((int)fd, TIOCGWINSZ, &w) == 0) {
        r.cols = w.ws_col;
        r.rows = w.ws_row;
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

/* The kqueue a change of the window's size (SIGWINCH) wakes, made at the
   first peek (Go's signal.Notify at its first): EVFILT_SIGNAL counts every
   SIGWINCH from then on, waited or not, so one that came while no peek
   waited stays pending for the next, as Go's channel of one keeps it
   (Linux's arm blocks the signal and reads a signalfd; kqueue sees the
   signal without blocking it, and SIGWINCH's default action is none).
   -1 when the host gives none: the peek then reads the input alone. */
static int winch = -2;
/* Held where it is made, at its first use on any worker. */
static ErgoLock term_fd_mu = ERGO_LOCK_INIT;

static ErgoTermPeek peeked(bool end, bool resized) {
    ErgoTermPeek r;
    r.bytes = ergo_host_text(in.buf + in.start, in.end - in.start);
    r.end = end;
    r.resized = resized;
    r.err = 0;
    return r;
}

/* Waits on winch until standard input is readable (or its filter cannot
   be had: the read then waits instead) or the window's size changed:
   true for a change. */
static bool term_wait(void) {
    for (;;) {
        struct kevent ch;
        struct kevent ev[2];
        EV_SET(&ch, 0, EVFILT_READ, EV_ADD | EV_ONESHOT | EV_RECEIPT, 0, 0, NULL);
        int n = kevent(winch, &ch, 1, ev, 1, NULL);
        if (n < 0 && errno == EINTR) {
            continue;
        }
        if (n < 0 || (ev[0].flags & EV_ERROR) == 0 || ev[0].data != 0) {
            /* The read filter was refused (a descriptor kqueue cannot
               watch): the read waits. */
            return false;
        }
        ergo_stdout_flush();
        n = kevent(winch, NULL, 0, ev, 2, NULL);
        if (n < 0) {
            if (errno == EINTR) {
                continue;
            }
            return false;
        }
        bool resized = false;
        bool readable = false;
        for (int i = 0; i < n; i++) {
            if (ev[i].filter == EVFILT_SIGNAL) {
                resized = true;
            } else if (ev[i].filter == EVFILT_READ) {
                readable = true;
            }
        }
        if (resized) {
            if (!readable) {
                EV_SET(&ch, 0, EVFILT_READ, EV_DELETE, 0, 0, NULL);
                (void)kevent(winch, &ch, 1, NULL, 0, NULL);
            }
            return true;
        }
        if (readable) {
            return false;
        }
    }
}

/* std term's ReadKey's wait (runtime/v1/signal TermHostPeek): until
   standard input's buffer holds more than have bytes, the input ended, or
   the window's size changed, then the buffer, not taken. The end of the
   input stays, so every later peek sees it; a read failure is given once,
   as its errno. One task: the wait has no stop. */
ErgoTermPeek ergo_term_peek(int64_t have) {
    ergo_lock(&term_fd_mu);
    if (winch == -2) {
        winch = kqueue();
        if (winch >= 0) {
            (void)fcntl(winch, F_SETFD, FD_CLOEXEC);
            struct kevent ch;
            EV_SET(&ch, SIGWINCH, EVFILT_SIGNAL, EV_ADD | EV_CLEAR, 0, 0, NULL);
            if (kevent(winch, &ch, 1, NULL, 0, NULL) != 0) {
                (void)close(winch);
                winch = -1;
            }
        } else {
            winch = -1;
        }
    }
    ergo_unlock(&term_fd_mu);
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
        if (winch >= 0 && term_wait()) {
            return peeked(false, true);
        }
        in_read();
    }
}

/* The page size, as Go's os.Getpagesize answers it on Darwin (the
   kernel's, 16384 on Apple silicon): getpagesize(3). */
int64_t ergo_os_pagesize(void) { return (int64_t)getpagesize(); }

/* runtime/v1's OSHostStatfs, std os/host's rawStatfs: statfs(2)'s raw
   answer for the path, its blocks, free and available blocks as the
   kernel's unsigned words, the byte size of one block (Darwin's
   f_bsize, the unit its counts are in) and the errno, 0 on success.
   Like Go's syscall.Statfs it makes the call once (no retry on EINTR);
   a name with a NUL fails EINVAL before the call. */
ErgoHostStatfs ergo_os_statfs(const uint8_t *p, int64_t n) {
    ErgoHostStatfs r = {0, 0, 0, 0, 0};
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e == 0) {
        struct statfs st;
        if (statfs(c, &st) == 0) {
            r.blocks = (int64_t)st.f_blocks;
            r.bfree = (int64_t)st.f_bfree;
            r.bavail = (int64_t)st.f_bavail;
            r.unit = (int64_t)st.f_bsize;
        } else {
            e = -(int64_t)errno;
        }
    }
    r.err = -e;
    return r;
}

/* The length of a getfsstat name s in an array of cap bytes, at most
   cap: the kernel NUL-terminates each name inside its array, as Go's
   cString reads it to the first NUL. */
static int64_t mount_name_len(const char *s, int64_t cap) {
    int64_t n = 0;
    while (n < cap && s[n] != 0) {
        n++;
    }
    return n;
}

/* A fresh counted slice of the int64s v[0..n). */
static ErgoSlice fresh_counts(const int64_t *v, int64_t n) {
    int64_t *q = (int64_t *)(void *)ergo_host_block(n * (int64_t)sizeof(int64_t));
    if (n > 0) {
        __builtin_memcpy(q, v, (size_t)n * sizeof(int64_t));
    }
    ErgoSlice s;
    s.ptr = q;
    s.len = n;
    s.cap = n;
    return s;
}

/* runtime/v1's OSHostGetfsstat, std os/host's rawGetfsstat: getfsstat(2)
   without waiting (MNT_NOWAIT), its kernel words packed unshaped — per
   mounted filesystem three strings (mount point, source device, fs
   type) and seven int64 words (flags, block size, blocks, free blocks,
   available blocks, file system id words as unsigned values) — and the
   errno, 0 on success. The count is asked first, the buffer holds four
   more than it, and the copy is retried whole up to three times while
   it fills the buffer, as Go's GetfsstatRaw does. Scaling, clamping,
   options and device id text are the caller's shaping. */
ErgoHostMounts ergo_os_getfsstat(void) {
    ErgoHostMounts r;
    r.texts.ptr = NULL;
    r.texts.len = 0;
    r.texts.cap = 0;
    r.counts.ptr = NULL;
    r.counts.len = 0;
    r.counts.cap = 0;
    r.err = 0;
    struct statfs *buf = NULL;
    int64_t count = 0;
    int64_t room = 0;
    for (int64_t attempt = 0; attempt < 3; attempt++) {
        int n = getfsstat(NULL, 0, MNT_NOWAIT);
        if (n < 0) {
            r.err = (int64_t)errno;
            free(buf);
            return r;
        }
        if (n <= 0) {
            count = 0;
            room = 0;
            break;
        }
        free(buf);
        room = (int64_t)n + 4;
        buf = (struct statfs *)malloc((size_t)room * sizeof(struct statfs));
        if (buf == NULL) {
            r.err = ENOMEM;
            return r;
        }
        int copied = getfsstat(buf, (int)room, MNT_NOWAIT);
        if (copied < 0) {
            r.err = (int64_t)errno;
            free(buf);
            return r;
        }
        count = (int64_t)copied;
        if (count < room) {
            break;
        }
    }
    if (count > room) {
        count = room;
    }
    if (count <= 0) {
        free(buf);
        r.texts = fresh_slice(NULL, 0);
        r.counts = fresh_counts(NULL, 0);
        return r;
    }
    ErgoStr *texts = (ErgoStr *)(void *)ergo_host_block(count * 3 * (int64_t)sizeof(ErgoStr));
    int64_t *counts = (int64_t *)(void *)ergo_host_block(count * 7 * (int64_t)sizeof(int64_t));
    for (int64_t i = 0; i < count; i++) {
        struct statfs *st = &buf[i];
        counts[7 * i] = (int64_t)(uint64_t)st->f_flags;
        counts[7 * i + 1] = (int64_t)(uint64_t)st->f_bsize;
        counts[7 * i + 2] = (int64_t)(uint64_t)st->f_blocks;
        counts[7 * i + 3] = (int64_t)(uint64_t)st->f_bfree;
        counts[7 * i + 4] = (int64_t)(uint64_t)st->f_bavail;
        counts[7 * i + 5] = (int64_t)(uint32_t)st->f_fsid.val[0];
        counts[7 * i + 6] = (int64_t)(uint32_t)st->f_fsid.val[1];
        texts[3 * i] = ergo_host_text((const uint8_t *)st->f_mntonname, mount_name_len(st->f_mntonname, (int64_t)sizeof(st->f_mntonname)));
        texts[3 * i + 1] = ergo_host_text((const uint8_t *)st->f_mntfromname, mount_name_len(st->f_mntfromname, (int64_t)sizeof(st->f_mntfromname)));
        texts[3 * i + 2] = ergo_host_text((const uint8_t *)st->f_fstypename, mount_name_len(st->f_fstypename, (int64_t)sizeof(st->f_fstypename)));
    }
    free(buf);
    r.texts.ptr = texts;
    r.texts.len = count * 3;
    r.texts.cap = count * 3;
    r.counts.ptr = counts;
    r.counts.len = count * 7;
    r.counts.cap = count * 7;
    return r;
}

/* Go's os.Getpid. */
int64_t ergo_os_getpid(void) { return (int64_t)getpid(); }

/* The count of processors, as Go's runtime reads it on Darwin
   (getncpu: sysctl hw.ncpu). A failed call answers 0; std os's
   numCPUFloor makes NumCPU's answer at least 1. */
int64_t ergo_os_num_cpu(void) {
    int mib[2] = {CTL_HW, HW_NCPU};
    int32_t out = 0;
    size_t nout = sizeof out;
    if (sysctl(mib, 2, &out, &nout, NULL, 0) != 0 || out <= 0) {
        return 0;
    }
    return out;
}

/* Go's os.Executable on Darwin: the path the kernel gave the program at
   its exec (_NSGetExecutablePath reads the same executable_path Go's
   runtime keeps), made absolute against the working directory when it
   is relative, a leading "./" dropped (os/executable_darwin.go); not a
   realpath, as Go's is not. A failure's v is "executable" and err its
   errno. */
ErgoHostText ergo_os_executable(void) {
    static const char op[] = "executable";
    char path[HOST_PATH_MAX];
    uint32_t size = sizeof path;
    ErgoHostText r;
    if (_NSGetExecutablePath(path, &size) != 0 || path[0] == 0) {
        r.v = ergo_host_text((const uint8_t *)op, (int64_t)(sizeof(op) - 1u));
        r.err = ENAMETOOLONG;
        return r;
    }
    int64_t n = cstr_len(path);
    if (path[0] == '/') {
        r.v = ergo_host_text((const uint8_t *)path, n);
        r.err = 0;
        return r;
    }
    const char *rel = path;
    if (n > 2 && rel[0] == '.' && rel[1] == '/') {
        rel += 2;
        n -= 2;
    }
    char *wd = getcwd(NULL, 0);
    if (wd == NULL) {
        r.v = ergo_host_text((const uint8_t *)op, (int64_t)(sizeof(op) - 1u));
        r.err = errno;
        return r;
    }
    int64_t wn = cstr_len(wd);
    uint8_t *q = ergo_host_block(wn + 1 + n);
    __builtin_memcpy(q, wd, (size_t)wn);
    q[wn] = '/';
    __builtin_memcpy(q + wn + 1, rel, (size_t)n);
    free(wd);
    r.v.ptr = q;
    r.v.len = wn + 1 + n;
    r.err = 0;
    return r;
}

/* time.Host's clocks (runtime/v1 TimeHostNow and TimeHostMono). A Reading
   is the wall clock's Unix seconds and nanoseconds and the monotonic
   nanoseconds since the program's first read: Go's are since its start
   (hostStart), and a Mono is only ever compared with another of the same
   run, so the two starts read alike. */
static struct {
    bool made;
    uint64_t start;
} mono0;

int64_t ergo_time_host_mono(void) {
    uint64_t now = ergo_os_mono_ns();
    if (!mono0.made) {
        mono0.made = true;
        mono0.start = now;
    }
    return (int64_t)(now - mono0.start);
}

ErgoReading ergo_time_host_now(void) {
    struct timespec ts = {0, 0};
    (void)clock_gettime(CLOCK_REALTIME, &ts);
    ErgoReading r;
    r.mono = ergo_time_host_mono();
    r.sec = (int64_t)ts.tv_sec;
    r.nsec = (int64_t)ts.tv_nsec;
    return r;
}

/* rand.Host's 64-bit kernel draw (runtime/v1/rand RandHostUint64): Go's
   darwin crypto/rand reads arc4random_buf, which cannot fail. */
uint64_t ergo_rand_u64(void) {
    uint64_t v = 0;
    arc4random_buf(&v, sizeof v);
    return v;
}

/* rand.SecureHost's n bytes of kernel randomness (runtime/v1/rand
   RandSecureBytes), matching Go's makeslice panic on a negative count. */
ErgoStr ergo_rand_bytes(int64_t n) {
    if (n < 0) {
        static const char msg[] = "panic: runtime error: makeslice: len out of range\n";
        (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1u));
        ergo_sys_exit(2);
    }
    if (n == 0) {
        return ergo_host_text((const uint8_t *)"", 0);
    }
    uint8_t *q = ergo_host_block(n);
    arc4random_buf(q, (size_t)n);
    ErgoStr s;
    s.ptr = q;
    s.len = n;
    return s;
}

/* ---- std signal's host provider (runtime/v1/signal SignalNumber,
   SignalWatch and SignalUnwatch) ----

   ergo_os.c's design over sigaction(2) and pipe(2): a code names a stop
   (1 SIGINT, 2 SIGTERM, 3 SIGHUP, 4 SIGUSR1, any other SIGUSR2, Darwin's
   numbers); the first watch of a signal installs sig_caught, which writes
   the code, one byte, to the non-blocking write end of a close-on-exec
   pipe (one async-signal-safe write, no lock, no allocation; a full pipe
   drops the byte); one forwarding thread offers each code read to every
   watch that takes it. The last unwatch gives SIGINT, SIGTERM and SIGHUP
   the default action back and leaves SIGUSR1 and SIGUSR2 caught and
   dropped, as Go's os/signal does after signal.Stop. */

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

static int sig_of_code(int64_t code) {
    switch (code) {
    case 1:
        return SIGINT;
    case 2:
        return SIGTERM;
    case 3:
        return SIGHUP;
    case 4:
        return SIGUSR1;
    default:
        return SIGUSR2;
    }
}

static int64_t code_of_sig(int s) {
    switch (s) {
    case SIGINT:
        return 1;
    case SIGTERM:
        return 2;
    case SIGHUP:
        return 3;
    case SIGUSR1:
        return 4;
    default:
        return 5;
    }
}

static void sig_caught(int s) {
    int saved = errno;
    uint8_t c = (uint8_t)code_of_sig(s);
    (void)write(atomic_load_explicit(&sig_wr, memory_order_relaxed), &c, 1);
    errno = saved;
}

static void sig_set(int64_t code, void (*h)(int)) {
    struct sigaction a;
    __builtin_memset(&a, 0, sizeof a);
    a.sa_handler = h == NULL ? SIG_DFL : h;
    a.sa_flags = SA_RESTART;
    sigemptyset(&a.sa_mask);
    (void)sigaction(sig_of_code(code), &a, NULL);
}

/* The forwarding thread: each code the pipe gives goes to every watch of
   it, by Offer. Under the table's lock, so an unwatch that returned has
   no Offer to its queue left. */
static void sig_forward(void *arg) {
    (void)arg;
    uint8_t buf[64];
    for (;;) {
        ssize_t n = read(sig.rd, buf, sizeof buf);
        if (n <= 0) {
            continue;
        }
        ergo_lock(&sig.lock);
        for (ssize_t i = 0; i < n; i++) {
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
    int fds[2];
    if (pipe(fds) != 0) {
        SIG_DEFECT("fatal error: signal: no pipe for the signal watch\n");
    }
    (void)fcntl(fds[0], F_SETFD, FD_CLOEXEC);
    (void)fcntl(fds[1], F_SETFD, FD_CLOEXEC);
    int fl = fcntl(fds[1], F_GETFL);
    (void)fcntl(fds[1], F_SETFL, (fl < 0 ? 0 : fl) | O_NONBLOCK);
    sig.rd = fds[0];
    atomic_store_explicit(&sig_wr, fds[1], memory_order_release);
    if (ergo_thread_start(&sig.thread, sig_forward, NULL) != 0) {
        SIG_DEFECT("fatal error: signal: no thread for the signal watch\n");
    }
    sig.started = true;
}

/* The host number of a stop code's signal (Go's SignalNumber; Darwin's
   numbers: SIGUSR1 30, SIGUSR2 31). */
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

/* ergo_darwin_tb_offset is the byte offset of the slot ergo_tb_slow
   sets with pthread_setspecific (its key is static in ergo_thread.c,
   so the slot is found by scanning this thread's TSD array for the
   block pointer, as Go's tlsinit finds tls_g; every later thread
   gets the same slot from ergo_tb_slow). Published once, before any
   emitted code runs: the start object calls this right after
   ergo_rt_init (which took the main thread's block and set its slot).
   A block found nowhere, or in two slots, is a fatal startup error
   naming the cause, never a silent zero offset. */
uint64_t ergo_darwin_tb_offset;

void ergo_darwin_tb_init(void) {
    ErgoThreadBlock *tb = ergo_tb();
    uintptr_t tp;
    __asm__ volatile("mrs %0, TPIDRRO_EL0" : "=r"(tp));
    uintptr_t *slots = (uintptr_t *)(tp & ~(uintptr_t)7);
    int found = -1;
    for (int i = 0; i < 512; i++) {
        if (slots[i] == (uintptr_t)tb) {
            if (found >= 0) {
                static const char msg[] = "fatal error: nb2: darwin thread block found in more than one pthread TSD slot\n";
                (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1));
                ergo_sys_exit(2);
            }
            found = i;
        }
    }
    if (found < 0) {
        static const char msg[] = "fatal error: nb2: darwin thread block not found in any pthread TSD slot (ergo_tb_slow's key is past slot 512)\n";
        (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1));
        ergo_sys_exit(2);
    }
    ergo_darwin_tb_offset = (uint64_t)found * 8u;
}

#if defined(__aarch64__)
/* ergo_stack_grow_trap: the steps prologue's slow path on darwin/arm64
   (nb2 emit/frame.ergo stackGuard, in a program that spawns). A Darwin
   stack does not grow (ergo_os_reserve returns NULL, ergo_os_protect
   fails), so below the limit is Go's stack overflow, as on the
   non-spawning path: the trap keeps every caller-saved register around
   the C slow path, mirroring ergo_steps_trap (fiber.c), and never
   returns. */
_Noreturn void ergo_stack_overflow(void);

_Noreturn void ergo_stack_grow_slow(void) {
    ergo_stack_overflow();
}

__asm__(
    ".text\n"
    ".globl _ergo_stack_grow_trap\n"
    "_ergo_stack_grow_trap:\n"
    "\tsub sp, sp, #560\n"
    "\tstp x0, x1, [sp, #0]\n"
    "\tstp x2, x3, [sp, #16]\n"
    "\tstp x4, x5, [sp, #32]\n"
    "\tstp x6, x7, [sp, #48]\n"
    "\tstp x8, x9, [sp, #64]\n"
    "\tstp x10, x11, [sp, #80]\n"
    "\tstp x12, x13, [sp, #96]\n"
    "\tstp x14, x15, [sp, #112]\n"
    "\tstp x16, x17, [sp, #128]\n"
    "\tstp x18, x30, [sp, #144]\n"
    "\tstp q0, q1, [sp, #160]\n"
    "\tstp q2, q3, [sp, #192]\n"
    "\tstp q4, q5, [sp, #224]\n"
    "\tstp q6, q7, [sp, #256]\n"
    "\tstp q16, q17, [sp, #288]\n"
    "\tstp q18, q19, [sp, #320]\n"
    "\tstp q20, q21, [sp, #352]\n"
    "\tstp q22, q23, [sp, #384]\n"
    "\tstp q24, q25, [sp, #416]\n"
    "\tstp q26, q27, [sp, #448]\n"
    "\tstp q28, q29, [sp, #480]\n"
    "\tstp q30, q31, [sp, #512]\n"
    "\tbl _ergo_stack_grow_slow\n"
    "\tldp q0, q1, [sp, #160]\n"
    "\tldp q2, q3, [sp, #192]\n"
    "\tldp q4, q5, [sp, #224]\n"
    "\tldp q6, q7, [sp, #256]\n"
    "\tldp q16, q17, [sp, #288]\n"
    "\tldp q18, q19, [sp, #320]\n"
    "\tldp q20, q21, [sp, #352]\n"
    "\tldp q22, q23, [sp, #384]\n"
    "\tldp q24, q25, [sp, #416]\n"
    "\tldp q26, q27, [sp, #448]\n"
    "\tldp q28, q29, [sp, #480]\n"
    "\tldp q30, q31, [sp, #512]\n"
    "\tldp x0, x1, [sp, #0]\n"
    "\tldp x2, x3, [sp, #16]\n"
    "\tldp x4, x5, [sp, #32]\n"
    "\tldp x6, x7, [sp, #48]\n"
    "\tldp x8, x9, [sp, #64]\n"
    "\tldp x10, x11, [sp, #80]\n"
    "\tldp x12, x13, [sp, #96]\n"
    "\tldp x14, x15, [sp, #112]\n"
    "\tldp x16, x17, [sp, #128]\n"
    "\tldp x18, x30, [sp, #144]\n"
    "\tadd sp, sp, #560\n"
    "\tret\n"
    ".text\n");
#endif /* __aarch64__ */

/* ergo_darwin_call_on_thread runs a lowered closure body on a fresh
   ErgoThread and joins it before returning. The thread's entry
   (ergo_thread.c thread_entry) takes the thread block eagerly, before
   this entry runs, so the body's first lowered prologue reads its
   block through the published TSD slot on a thread that has never run
   lowered code: the shape the thread-block tests exercise. The result
   buffer is task_buf's shape (zeroed, fail-sized): this helper's
   bodies fail with the two-word Busy record the tests spawn, so 256
   zeroed bytes cover it. */
int64_t ergo_call_closure(void *clo, const void *arg, void *out);
void *ergo_alloc(size_t size);

static void darwin_closure_entry(void *p) {
    uint8_t *buf = (uint8_t *)ergo_alloc(256);
    for (int i = 0; i < 256; i++) {
        buf[i] = 0;
    }
    (void)ergo_call_closure(p, NULL, buf);
}

void ergo_darwin_call_on_thread(void *body) {
    ErgoThread t;
    if (ergo_thread_start(&t, darwin_closure_entry, body) != 0) {
        static const char msg[] = "fatal error: nb2: darwin: cannot start a thread\n";
        (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1));
        ergo_sys_exit(2);
    }
    ergo_thread_join(&t);
}

/* ergo_darwin_limit_steps gives emitted darwin code std/task's LimitSteps
   (ergo_task_limit_steps, ergo_task.c): nb2's extern.ergo treats every
   ergo_task_ symbol as a handle operation (byAddress), so the native.externs
   row names this generic wrapper instead. */
void ergo_task_limit_steps(int64_t n);
void ergo_darwin_limit_steps(int64_t n) {
    ergo_task_limit_steps(n);
}

#endif /* __APPLE__ */
