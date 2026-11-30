/* The libc subset the scheduler's C tests call, for their freestanding
   twins (NB-5A r7): the tests are written against libc and pthreads, the
   runtime under them is the freestanding one. Test-only: the runtime links
   none of it (nativert.Freestanding and FreeScheduler do not list it).
   Each function is the smallest that serves the tests: formatted output
   for the conversions they use, pthreads over ergo_thread_start, and the
   rest one raw system call each. The prototypes are glibc's headers'. */
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <sched.h>
#include <signal.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/resource.h>
#include <sys/signalfd.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

#include "ergo_os.h"
#include "ergo_sysno.h"

/* ---- errno ---- */

/* One per thread would need TLS; the tests read errno only on the thread
   whose call failed, right after it, and the twins accept the race. */
static int g_errno;

int *__errno_location(void) {
    return &g_errno;
}

static long sys_ret(int64_t r) {
    if (r < 0 && r > -4096) {
        g_errno = (int)-r;
        return -1;
    }
    return (long)r;
}

#define SYS(n, a, b, c, d, e, f) sys_ret(ergo_sys_call6((n), (int64_t)(a), (int64_t)(b), (int64_t)(c), (int64_t)(d), (int64_t)(e), (int64_t)(f)))

/* Numbers not in ergo_sysno.h, which holds only the runtime's. */
#if defined(__x86_64__)
enum {
    NR_SOCKET = 41, NR_CONNECT = 42, NR_ACCEPT = 43, NR_SENDTO = 44, NR_RECVFROM = 45, NR_SHUTDOWN = 48,
    NR_BIND = 49, NR_LISTEN = 50, NR_GETSOCKNAME = 51, NR_SOCKETPAIR = 53, NR_SETSOCKOPT = 54,
    NR_FCNTL = 72, NR_FTRUNCATE = 77, NR_UNLINKAT = 263, NR_KILL = 62, NR_RT_SIGPROCMASK = 14,
    NR_RT_SIGACTION = 13, NR_NANOSLEEP = 35, NR_PRLIMIT64 = 302, NR_SIGNALFD4 = 289, NR_FSTAT = 5,
    NR_LSEEK = 8, NR_DUP = 32, NR_DUP3 = 292, NR_PREAD = 17, NR_PWRITE = 18, NR_MINCORE = 27
};
#else
enum {
    NR_SOCKET = 198, NR_CONNECT = 203, NR_ACCEPT = 202, NR_SENDTO = 206, NR_RECVFROM = 207, NR_SHUTDOWN = 210,
    NR_BIND = 200, NR_LISTEN = 201, NR_GETSOCKNAME = 204, NR_SOCKETPAIR = 199, NR_SETSOCKOPT = 208,
    NR_FCNTL = 25, NR_FTRUNCATE = 46, NR_UNLINKAT = 35, NR_KILL = 129, NR_RT_SIGPROCMASK = 135,
    NR_RT_SIGACTION = 134, NR_NANOSLEEP = 101, NR_PRLIMIT64 = 261, NR_SIGNALFD4 = 74, NR_FSTAT = 80,
    NR_LSEEK = 62, NR_DUP = 23, NR_DUP3 = 24, NR_PREAD = 67, NR_PWRITE = 68, NR_MINCORE = 232
};
#endif

/* ---- Formatted output ---- */

typedef struct Out {
    char *p;
    size_t cap;
    size_t n;
} Out;

static void put(Out *o, char c) {
    if (o->n + 1u < o->cap) {
        o->p[o->n] = c;
    }
    o->n++;
}

static void put_pad(Out *o, const char *s, size_t len, int width, bool left, char padc) {
    int pad = width > (int)len ? width - (int)len : 0;
    if (!left) {
        for (int i = 0; i < pad; i++) {
            put(o, padc);
        }
    }
    for (size_t i = 0; i < len; i++) {
        put(o, s[i]);
    }
    if (left) {
        for (int i = 0; i < pad; i++) {
            put(o, ' ');
        }
    }
}

static size_t utoa(char *buf, unsigned long long v, unsigned base, bool upper) {
    char tmp[24];
    size_t n = 0;
    do {
        unsigned d = (unsigned)(v % base);
        tmp[n++] = (char)(d < 10u ? '0' + d : (upper ? 'A' : 'a') + d - 10u);
        v /= base;
    } while (v != 0u);
    for (size_t i = 0; i < n; i++) {
        buf[i] = tmp[n - 1u - i];
    }
    return n;
}

int vsnprintf(char *restrict dst, size_t cap, const char *restrict f, va_list ap) {
    Out o = {dst, cap, 0};
    for (; *f != '\0'; f++) {
        if (*f != '%') {
            put(&o, *f);
            continue;
        }
        f++;
        bool left = false;
        char padc = ' ';
        for (;; f++) {
            if (*f == '-') {
                left = true;
            } else if (*f == '0') {
                padc = '0';
            } else if (*f == '+' || *f == ' ' || *f == '#') {
            } else {
                break;
            }
        }
        int width = 0;
        if (*f == '*') {
            width = va_arg(ap, int);
            f++;
        }
        while (*f >= '0' && *f <= '9') {
            width = width * 10 + (*f++ - '0');
        }
        int prec = -1;
        if (*f == '.') {
            f++;
            prec = 0;
            if (*f == '*') {
                prec = va_arg(ap, int);
                f++;
            }
            while (*f >= '0' && *f <= '9') {
                prec = prec * 10 + (*f++ - '0');
            }
        }
        int lng = 0;
        while (*f == 'l' || *f == 'z' || *f == 'j' || *f == 'h' || *f == 't') {
            if (*f == 'l' || *f == 'z' || *f == 'j' || *f == 't') {
                lng++;
            }
            f++;
        }
        char buf[64];
        size_t len = 0;
        switch (*f) {
        case 'd':
        case 'i': {
            long long v = lng >= 1 ? (lng >= 2 ? va_arg(ap, long long) : va_arg(ap, long)) : va_arg(ap, int);
            unsigned long long u = v < 0 ? (unsigned long long)0 - (unsigned long long)v : (unsigned long long)v;
            if (v < 0) {
                buf[len++] = '-';
            }
            len += utoa(buf + len, u, 10u, false);
            put_pad(&o, buf, len, width, left, padc);
            break;
        }
        case 'u':
        case 'x':
        case 'X': {
            unsigned long long v = lng >= 1 ? (lng >= 2 ? va_arg(ap, unsigned long long) : va_arg(ap, unsigned long)) : va_arg(ap, unsigned);
            len = utoa(buf, v, *f == 'u' ? 10u : 16u, *f == 'X');
            put_pad(&o, buf, len, width, left, padc);
            break;
        }
        case 'p': {
            buf[0] = '0';
            buf[1] = 'x';
            len = 2u + utoa(buf + 2, (unsigned long long)(uintptr_t)va_arg(ap, void *), 16u, false);
            put_pad(&o, buf, len, width, left, ' ');
            break;
        }
        case 'c':
            buf[0] = (char)va_arg(ap, int);
            put_pad(&o, buf, 1u, width, left, ' ');
            break;
        case 's': {
            const char *s = va_arg(ap, const char *);
            if (s == NULL) {
                s = "(null)";
            }
            size_t n = 0;
            while (s[n] != '\0' && (prec < 0 || n < (size_t)prec)) {
                n++;
            }
            put_pad(&o, s, n, width, left, ' ');
            break;
        }
        case 'f':
        case 'g': {
            double v = va_arg(ap, double);
            if (prec < 0) {
                prec = 6;
            }
            if (v < 0) {
                buf[len++] = '-';
                v = -v;
            }
            double scale = 1.0;
            for (int i = 0; i < prec; i++) {
                scale *= 10.0;
            }
            unsigned long long all = (unsigned long long)(v * scale + 0.5);
            unsigned long long ip = all / (unsigned long long)scale;
            unsigned long long fp = all % (unsigned long long)scale;
            len += utoa(buf + len, ip, 10u, false);
            if (prec > 0) {
                buf[len++] = '.';
                char fb[24];
                size_t fn = utoa(fb, fp, 10u, false);
                for (int i = (int)fn; i < prec; i++) {
                    buf[len++] = '0';
                }
                for (size_t i = 0; i < fn; i++) {
                    buf[len++] = fb[i];
                }
            }
            put_pad(&o, buf, len, width, left, padc);
            break;
        }
        case '%':
            put(&o, '%');
            break;
        default:
            put(&o, '?');
            break;
        }
    }
    if (cap != 0u) {
        o.p[o.n < cap ? o.n : cap - 1u] = '\0';
    }
    return (int)o.n;
}

int snprintf(char *restrict dst, size_t cap, const char *restrict f, ...) {
    va_list ap;
    va_start(ap, f);
    int n = vsnprintf(dst, cap, f, ap);
    va_end(ap);
    return n;
}

/* A FILE is its descriptor plus one, so NULL stays apart; stdout and
   stderr write at once (no buffer to flush). */
FILE *stdout = (FILE *)(uintptr_t)2;
FILE *stderr = (FILE *)(uintptr_t)3;

static int file_fd(FILE *f) {
    return (int)(uintptr_t)f - 1;
}

static void write_all(int fd, const char *p, size_t n) {
    while (n > 0u) {
        int64_t w = ergo_sys_write(fd, p, n);
        if (w == -EINTR) {
            continue;
        }
        if (w <= 0) {
            return;
        }
        p += w;
        n -= (size_t)w;
    }
}

int vfprintf(FILE *restrict f, const char *restrict fmt, va_list ap) {
    char buf[1024];
    int n = vsnprintf(buf, sizeof buf, fmt, ap);
    write_all(file_fd(f), buf, n < (int)sizeof buf ? (size_t)n : sizeof buf - 1u);
    return n;
}

int fprintf(FILE *restrict f, const char *restrict fmt, ...) {
    va_list ap;
    va_start(ap, fmt);
    int n = vfprintf(f, fmt, ap);
    va_end(ap);
    return n;
}

int printf(const char *restrict fmt, ...) {
    va_list ap;
    va_start(ap, fmt);
    int n = vfprintf(stdout, fmt, ap);
    va_end(ap);
    return n;
}

int puts(const char *s) {
    write_all(1, s, strlen(s));
    write_all(1, "\n", 1u);
    return 0;
}

int putchar(int c) {
    char b = (char)c;
    write_all(1, &b, 1u);
    return c;
}

int fflush(FILE *f) {
    (void)f;
    return 0;
}

int setvbuf(FILE *restrict f, char *restrict buf, int mode, size_t size) {
    (void)f;
    (void)buf;
    (void)mode;
    (void)size;
    return 0;
}

/* fopen for reading a small file whole; fscanf of "%lu %lu". */
FILE *fopen(const char *restrict path, const char *restrict mode) {
    (void)mode;
    int64_t fd = ergo_sys_open(path, O_RDONLY | O_CLOEXEC, 0u);
    return fd < 0 ? NULL : (FILE *)(uintptr_t)(fd + 1);
}

int fclose(FILE *f) {
    return (int)ergo_sys_close(file_fd(f));
}

int fscanf(FILE *restrict f, const char *restrict fmt, ...) {
    char buf[256];
    int64_t n = ergo_sys_read(file_fd(f), buf, sizeof buf - 1u);
    if (n <= 0) {
        return -1;
    }
    buf[n] = '\0';
    va_list ap;
    va_start(ap, fmt);
    int got = 0;
    const char *p = buf;
    for (const char *q = fmt; *q != '\0'; q++) {
        if (q[0] == '%' && q[1] == 'l' && q[2] == 'u') {
            while (*p == ' ' || *p == '\n') {
                p++;
            }
            if (*p < '0' || *p > '9') {
                break;
            }
            unsigned long v = 0;
            while (*p >= '0' && *p <= '9') {
                v = v * 10u + (unsigned long)(*p++ - '0');
            }
            *va_arg(ap, unsigned long *) = v;
            got++;
            q += 2;
        }
    }
    va_end(ap);
    return got;
}

/* ---- Strings and numbers ---- */

size_t strlen(const char *s) {
    size_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    return n;
}

int strcmp(const char *a, const char *b) {
    while (*a != '\0' && *a == *b) {
        a++;
        b++;
    }
    return (unsigned char)*a - (unsigned char)*b;
}

int strncmp(const char *a, const char *b, size_t n) {
    for (size_t i = 0; i < n; i++) {
        if (a[i] != b[i] || a[i] == '\0') {
            return (unsigned char)a[i] - (unsigned char)b[i];
        }
    }
    return 0;
}

unsigned long long strtoull(const char *restrict s, char **restrict end, int base) {
    while (*s == ' ' || *s == '\t' || *s == '\n') {
        s++;
    }
    if (base == 0) {
        base = 10;
        if (s[0] == '0' && (s[1] == 'x' || s[1] == 'X')) {
            base = 16;
            s += 2;
        }
    }
    unsigned long long v = 0;
    for (;; s++) {
        int d;
        if (*s >= '0' && *s <= '9') {
            d = *s - '0';
        } else if (*s >= 'a' && *s <= 'f') {
            d = *s - 'a' + 10;
        } else if (*s >= 'A' && *s <= 'F') {
            d = *s - 'A' + 10;
        } else {
            break;
        }
        if (d >= base) {
            break;
        }
        v = v * (unsigned)base + (unsigned)d;
    }
    if (end != NULL) {
        *end = (char *)s;
    }
    return v;
}

unsigned long strtoul(const char *restrict s, char **restrict end, int base) {
    return (unsigned long)strtoull(s, end, base);
}

long long strtoll(const char *restrict s, char **restrict end, int base) {
    while (*s == ' ') {
        s++;
    }
    bool neg = *s == '-';
    if (*s == '-' || *s == '+') {
        s++;
    }
    unsigned long long v = strtoull(s, end, base);
    return neg ? -(long long)v : (long long)v;
}

long strtol(const char *restrict s, char **restrict end, int base) {
    return (long)strtoll(s, end, base);
}

int atoi(const char *s) {
    return (int)strtol(s, NULL, 10);
}

/* ---- Memory ---- */

void *malloc(size_t n) {
    return ergo_os_alloc(n);
}

void *calloc(size_t n, size_t size) {
    return ergo_os_calloc(n, size);
}

void *realloc(void *p, size_t n) {
    return ergo_os_realloc(p, n);
}

void free(void *p) {
    ergo_os_free(p);
}

void *mmap(void *addr, size_t len, int prot, int flags, int fd, off_t off) {
    int64_t r = ergo_sys_call6(ERGO_NR_MMAP, (int64_t)(uintptr_t)addr, (int64_t)len, prot, flags, fd, off);
    if (r < 0 && r > -4096) {
        g_errno = (int)-r;
        return MAP_FAILED;
    }
    return (void *)(uintptr_t)r;
}

int munmap(void *p, size_t len) {
    return (int)SYS(ERGO_NR_MUNMAP, p, len, 0, 0, 0, 0);
}

int mincore(void *p, size_t len, unsigned char *vec) {
    return (int)SYS(NR_MINCORE, p, len, vec, 0, 0, 0);
}

/* ---- Process and time ---- */

_Noreturn void abort(void) {
    ergo_os_abort();
}

_Noreturn void exit(int code) {
    ergo_sys_exit(code);
}

_Noreturn void _exit(int code) {
    ergo_sys_exit(code);
}

pid_t getpid(void) {
    return (pid_t)ergo_sys_call6(ERGO_NR_GETPID, 0, 0, 0, 0, 0, 0);
}

int kill(pid_t pid, int sig) {
    return (int)SYS(NR_KILL, pid, sig, 0, 0, 0, 0);
}

char *getenv(const char *name) {
    return (char *)ergo_os_getenv(name);
}

long sysconf(int name) {
    if (name == _SC_PAGESIZE) {
        return 4096;
    }
    if (name == _SC_NPROCESSORS_ONLN) {
        return (long)ergo_os_cpus();
    }
    return -1;
}

int sched_yield(void) {
    ergo_os_yield();
    return 0;
}

int clock_gettime(clockid_t id, struct timespec *ts) {
    return (int)SYS(ERGO_NR_CLOCK_GETTIME, id, ts, 0, 0, 0, 0);
}

int nanosleep(const struct timespec *req, struct timespec *rem) {
    return (int)SYS(NR_NANOSLEEP, req, rem, 0, 0, 0, 0);
}

unsigned sleep(unsigned s) {
    struct timespec ts = {(time_t)s, 0};
    (void)nanosleep(&ts, NULL);
    return 0;
}

int usleep(useconds_t us) {
    struct timespec ts = {(time_t)(us / 1000000u), (long)(us % 1000000u) * 1000};
    return nanosleep(&ts, NULL);
}

int getrlimit(__rlimit_resource_t res, struct rlimit *r) {
    return (int)SYS(NR_PRLIMIT64, 0, res, 0, r, 0, 0);
}

int setrlimit(__rlimit_resource_t res, const struct rlimit *r) {
    return (int)SYS(NR_PRLIMIT64, 0, res, r, 0, 0, 0);
}

/* ---- Descriptors ---- */

ssize_t read(int fd, void *p, size_t n) {
    return (ssize_t)SYS(ERGO_NR_READ, fd, p, n, 0, 0, 0);
}

ssize_t write(int fd, const void *p, size_t n) {
    return (ssize_t)SYS(ERGO_NR_WRITE, fd, p, n, 0, 0, 0);
}

ssize_t pread(int fd, void *p, size_t n, off_t off) {
    return (ssize_t)SYS(NR_PREAD, fd, p, n, off, 0, 0);
}

ssize_t pwrite(int fd, const void *p, size_t n, off_t off) {
    return (ssize_t)SYS(NR_PWRITE, fd, p, n, off, 0, 0);
}

int close(int fd) {
    return (int)SYS(ERGO_NR_CLOSE, fd, 0, 0, 0, 0, 0);
}

int open(const char *path, int flags, ...) {
    va_list ap;
    va_start(ap, flags);
    unsigned mode = (flags & O_CREAT) != 0 ? va_arg(ap, unsigned) : 0u;
    va_end(ap);
    return (int)sys_ret(ergo_sys_open(path, flags, mode));
}

int unlink(const char *path) {
    return (int)SYS(NR_UNLINKAT, -100, path, 0, 0, 0, 0);
}

int ftruncate(int fd, off_t len) {
    return (int)SYS(NR_FTRUNCATE, fd, len, 0, 0, 0, 0);
}

off_t lseek(int fd, off_t off, int whence) {
    return (off_t)SYS(NR_LSEEK, fd, off, whence, 0, 0, 0);
}

int dup(int fd) {
    return (int)SYS(NR_DUP, fd, 0, 0, 0, 0, 0);
}

int dup2(int fd, int to) {
    return (int)SYS(NR_DUP3, fd, to, 0, 0, 0, 0);
}

int fcntl(int fd, int cmd, ...) {
    va_list ap;
    va_start(ap, cmd);
    long arg = va_arg(ap, long);
    va_end(ap);
    return (int)SYS(NR_FCNTL, fd, cmd, arg, 0, 0, 0);
}

int pipe(int p[2]) {
    return (int)SYS(ERGO_NR_PIPE2, p, 0, 0, 0, 0, 0);
}

int pipe2(int p[2], int flags) {
    return (int)SYS(ERGO_NR_PIPE2, p, flags, 0, 0, 0, 0);
}

int socket(int domain, int type, int proto) {
    return (int)SYS(NR_SOCKET, domain, type, proto, 0, 0, 0);
}

int socketpair(int domain, int type, int proto, int sv[2]) {
    return (int)SYS(NR_SOCKETPAIR, domain, type, proto, sv, 0, 0);
}

int bind(int fd, const struct sockaddr *a, socklen_t n) {
    return (int)SYS(NR_BIND, fd, a, n, 0, 0, 0);
}

int listen(int fd, int backlog) {
    return (int)SYS(NR_LISTEN, fd, backlog, 0, 0, 0, 0);
}

int connect(int fd, const struct sockaddr *a, socklen_t n) {
    return (int)SYS(NR_CONNECT, fd, a, n, 0, 0, 0);
}

int accept(int fd, struct sockaddr *restrict a, socklen_t *restrict n) {
    return (int)SYS(NR_ACCEPT, fd, a, n, 0, 0, 0);
}

int getsockname(int fd, struct sockaddr *restrict a, socklen_t *restrict n) {
    return (int)SYS(NR_GETSOCKNAME, fd, a, n, 0, 0, 0);
}

int setsockopt(int fd, int level, int name, const void *v, socklen_t n) {
    return (int)SYS(NR_SETSOCKOPT, fd, level, name, v, n, 0);
}

int shutdown(int fd, int how) {
    return (int)SYS(NR_SHUTDOWN, fd, how, 0, 0, 0, 0);
}

ssize_t send(int fd, const void *p, size_t n, int flags) {
    return (ssize_t)SYS(NR_SENDTO, fd, p, n, flags, 0, 0);
}

ssize_t recv(int fd, void *p, size_t n, int flags) {
    return (ssize_t)SYS(NR_RECVFROM, fd, p, n, flags, 0, 0);
}

int fstat(int fd, struct stat *st) {
    return (int)SYS(NR_FSTAT, fd, st, 0, 0, 0, 0);
}

/* ---- Signals ---- */

int sigemptyset(sigset_t *s) {
    memset(s, 0, sizeof *s);
    return 0;
}

int sigfillset(sigset_t *s) {
    memset(s, 0xff, sizeof *s);
    return 0;
}

int sigaddset(sigset_t *s, int sig) {
    ((unsigned long *)(void *)s)[(sig - 1) / (8 * (int)sizeof(unsigned long))] |= 1ul << ((sig - 1) % (8 * (int)sizeof(unsigned long)));
    return 0;
}

int pthread_sigmask(int how, const sigset_t *restrict set, sigset_t *restrict old) {
    /* The kernel's set is 8 bytes; glibc's sigset_t is larger. */
    if (old != NULL) {
        memset(old, 0, sizeof *old);
    }
    int64_t r = ergo_sys_call6(NR_RT_SIGPROCMASK, how, (int64_t)(uintptr_t)set, (int64_t)(uintptr_t)old, 8, 0, 0);
    return r < 0 ? (int)-r : 0;
}

int sigprocmask(int how, const sigset_t *restrict set, sigset_t *restrict old) {
    int e = pthread_sigmask(how, set, old);
    if (e != 0) {
        g_errno = e;
        return -1;
    }
    return 0;
}

int signalfd(int fd, const sigset_t *mask, int flags) {
    return (int)SYS(NR_SIGNALFD4, fd, mask, 8, flags, 0, 0);
}

/* ---- pthreads over ergo_thread_start ---- */

typedef struct Started {
    ErgoThread t;
    void *(*fn)(void *);
    void *arg;
    void *ret;
} Started;

static void started(void *p) {
    Started *s = (Started *)p;
    s->ret = s->fn(s->arg);
}

int pthread_create(pthread_t *restrict t, const pthread_attr_t *restrict attr, void *(*fn)(void *), void *restrict arg) {
    (void)attr;
    Started *s = (Started *)ergo_os_calloc(1u, sizeof *s);
    if (s == NULL) {
        return ENOMEM;
    }
    s->fn = fn;
    s->arg = arg;
    int e = ergo_thread_start(&s->t, started, s);
    if (e != 0) {
        ergo_os_free(s);
        return -e;
    }
    *t = (pthread_t)(uintptr_t)s;
    return 0;
}

int pthread_join(pthread_t t, void **ret) {
    Started *s = (Started *)(uintptr_t)t;
    ergo_thread_join(&s->t);
    if (ret != NULL) {
        *ret = s->ret;
    }
    ergo_os_free(s);
    return 0;
}

/* A detached thread's stack and record stay: the process ends first. */
int pthread_detach(pthread_t t) {
    (void)t;
    return 0;
}
