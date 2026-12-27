/* ergo_fs.c: the file system primitives std fs's host bodies are written
   over on the native route (HOST-EXTERNS-NATIVE): a file's text, a path's
   stat, a directory's names, and a path confined to a folder. Each answers
   what the Go route's twin in runtime/v1 answers (host.go), so std's
   one Ergo body (fs.ergo) makes the same NotFound, Denied or Failed of the
   same errno on both routes; the errno's text is std's (os.ErrnoText).

   ABI (compiler/nativert.Extern): a string is two words, its bytes'
   address then its length; the results are a value and an errno word, 0
   on success, returned through memory (System V sret) as the lowering
   reads a multi-word result. A string or a slice result is a fresh
   reference-counted block (ergo_rc_alloc) the caller owns; a []string's
   elements each own one.

   Freestanding: no libc; direct system calls (ergo_sys_fs.c), or on
   macOS libSystem's (ergo_sys_fs_darwin.c), which takes and gives the
   Linux words and records this file reads. */

#include "ergo_rt.h"
#include "ergo_os.h"
#include "ergo_sysno.h"

enum {
    HOST_BYTES = 0x5354u,
    HOST_PATH_MAX = 4096,
    H_EINTR = 4,
    H_ENOTDIR = 20,
    H_EINVAL = 22,
#if defined(__APPLE__)
    /* Darwin's numbers where they differ from Linux's (<sys/errno.h>):
       the errno a body here makes itself is the host's, as std's
       darwinErrnoText reads it. */
    H_ENOSYS = 78,
    H_ENAMETOOLONG = 63,
    H_ENOTSUP_X = 45,
#else
    H_ENOSYS = 38,
    H_ENAMETOOLONG = 36,
    H_ENOTSUP_X = 95,
#endif
    H_RENAME_EXCHANGE = 2,
    H_AT_FDCWD = -100,
    H_O_RDONLY_CLOEXEC = 02000000,
#if defined(__APPLE__)
    /* ergo_sys_fs_darwin.c maps x86-64 Linux's bits (L_O_*) to Darwin's. */
    H_O_DIRECTORY = 0200000,
#elif defined(__aarch64__)
    H_O_DIRECTORY = 040000,
#elif defined(__x86_64__)
    H_O_DIRECTORY = 0200000,
#else
#error "ergo_fs: no O_DIRECTORY for this target"
#endif
    H_AT_SYMLINK_NOFOLLOW = 0x100,
    H_S_IFMT = 0170000,
    H_S_IFDIR = 0040000,
    H_S_IFLNK = 0120000,
    H_S_IFREG = 0100000,
    H_O_NONBLOCK = 04000,
    HOST_LINKS_MAX = 255
};

typedef struct ErgoHostText {
    ErgoStr v;
    int64_t err;
} ErgoHostText;

typedef struct ErgoHostNames {
    ErgoSlice v;
    int64_t err;
} ErgoHostNames;

typedef struct ErgoHostStat {
    int64_t size;
    int64_t mode;
    int64_t dev;
    int64_t ino;
    int64_t err;
} ErgoHostStat;

typedef struct ErgoHostConfined {
    ErgoStr v;
    int64_t ok;
} ErgoHostConfined;

int64_t ergo_sys_openat(int32_t dirfd, const char *path, int32_t flags, uint32_t mode);
int64_t ergo_sys_newfstatat(int32_t dirfd, const char *path, void *st, int32_t flags);
int64_t ergo_sys_fstat(int32_t fd, void *st);
int64_t ergo_sys_getdents64(int32_t fd, void *buf, size_t n);
int64_t ergo_sys_readlinkat(int32_t dirfd, const char *path, char *buf, size_t n);
int64_t ergo_sys_mkdirat(int32_t dirfd, const char *path, uint32_t mode);
int64_t ergo_sys_unlinkat(int32_t dirfd, const char *path, int32_t flags);
int64_t ergo_sys_renameat2(int32_t olddirfd, const char *oldpath, int32_t newdirfd, const char *newpath, uint32_t flags);
int64_t ergo_sys_fchmodat(int32_t dirfd, const char *path, uint32_t mode);
int64_t ergo_sys_fchmod(int32_t fd, uint32_t mode);
int64_t ergo_sys_fsync(int32_t fd);
int64_t ergo_sys_fdatasync(int32_t fd);
int64_t ergo_sys_getrandom(void *buf, size_t n, uint32_t flags);
int64_t ergo_sys_getcwd(char *buf, size_t n);
int64_t ergo_sys_lseek(int32_t fd, int64_t off, int32_t whence);
int64_t ergo_sys_symlinkat(const char *target, int32_t dirfd, const char *path);
int64_t ergo_sys_linkat(int32_t olddirfd, const char *oldpath, int32_t newdirfd, const char *newpath, int32_t flags);
int64_t ergo_sys_flock(int32_t fd, int32_t how);
int64_t ergo_sys_ioctl(int32_t fd, uint64_t req, void *arg);
int64_t ergo_sys_nanosleep(void *req, void *rem);
int64_t ergo_sys_clock_mono(void *ts);
void *ergo_sys_map_anon(size_t n);
int64_t ergo_sys_unmap(void *p, size_t n);

uint8_t *ergo_host_block(int64_t cap);
int64_t ergo_host_cpath(const uint8_t *p, int64_t n, char out[HOST_PATH_MAX]);
ErgoStr ergo_host_text(const uint8_t *p, int64_t n);
ErgoHostText ergo_fs_read_file(const uint8_t *p, int64_t n);
ErgoHostStat ergo_fs_stat(const uint8_t *p, int64_t n);
ErgoHostStat ergo_fs_lstat(const uint8_t *p, int64_t n);
ErgoHostNames ergo_fs_read_dir(const uint8_t *p, int64_t n);
ErgoHostConfined ergo_fs_confine(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n);
ErgoHostConfined ergo_fs_confine_last(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n);

/* The kernel's struct stat: only size, mode, dev and ino are read. */
#if defined(__x86_64__)
typedef struct HostKStat {
    uint64_t dev;
    uint64_t ino;
    uint64_t nlink;
    uint32_t mode;
    uint32_t uid;
    uint32_t gid;
    uint32_t pad0;
    uint64_t rdev;
    int64_t size;
    int64_t rest[12];
} HostKStat;
#elif defined(__aarch64__)
typedef struct HostKStat {
    uint64_t dev;
    uint64_t ino;
    uint32_t mode;
    uint32_t nlink;
    uint32_t uid;
    uint32_t gid;
    uint64_t rdev;
    uint64_t pad1;
    int64_t size;
    int64_t rest[12];
} HostKStat;
#else
#error "ergo_fs: no struct stat layout for this target"
#endif

/* The rest of the kernel's struct stat as both layouts hold it: blksize,
   blocks, then the access, modification and change times, each seconds
   then nanoseconds. */
enum { KST_BLOCKS = 1, KST_ATIME = 2, KST_ATIME_NSEC = 3, KST_MTIME = 4, KST_MTIME_NSEC = 5 };

static _Noreturn void host_oom(void) {
    static const char msg[] = "fatal error: runtime: out of memory\n";
    (void)ergo_write(2, (const uint8_t *)msg, (int64_t)(sizeof(msg) - 1));
    ergo_sys_exit(2);
}

/* A fresh byte block of cap bytes (at least one), the caller's to drop. */
uint8_t *ergo_host_block(int64_t cap) {
    if (cap < 0) {
        host_oom();
    }
    uint8_t *q = ergo_rc_alloc((uint64_t)(cap == 0 ? 1 : cap), HOST_BYTES, 0u);
    if (q == NULL) {
        host_oom();
    }
    return q;
}

/* A fresh string of the n bytes at p. */
ErgoStr ergo_host_text(const uint8_t *p, int64_t n) {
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
   (Go's syscall.ByteSliceFromString) and -ENAMETOOLONG for a name the
   kernel would refuse as one (PATH_MAX with its NUL). */
int64_t ergo_host_cpath(const uint8_t *p, int64_t n, char out[HOST_PATH_MAX]) {
    for (int64_t i = 0; i < n; i++) {
        if (p[i] == 0) {
            return -H_EINVAL;
        }
    }
    if (n >= HOST_PATH_MAX) {
        return -H_ENAMETOOLONG;
    }
    if (n > 0) {
        __builtin_memcpy(out, p, (size_t)n);
    }
    out[n] = 0;
    return 0;
}

static ErgoHostText text_fail(int64_t e) {
    ErgoHostText r;
    r.v = ergo_host_text((const uint8_t *)"", 0);
    r.err = e;
    return r;
}

static int64_t host_open(const char *c, int32_t flags) {
    for (;;) {
        int64_t fd = ergo_sys_openat(H_AT_FDCWD, c, H_O_RDONLY_CLOEXEC | flags, 0);
        if (fd != -H_EINTR) {
            return fd;
        }
    }
}
/* The first capacity of a read of a file whose stat size is size (Go's
   os.ReadFile: size + 1, at least 512; Go's size++ of the largest int
   wraps below 512, so it is 512). */
int64_t ergo_host_read_cap(int64_t size) {
    if (size < 0 || size == INT64_MAX) {
        return 512;
    }
    int64_t cap = size + 1;
    return cap < 512 ? 512 : cap;
}

/* The capacity after a full one, as Go's append of one byte grows a
   []byte (nextslicecap: double below 256, then by a quarter and 192
   bytes); where Go's doubling or step passes int it gives cap + 1, as Go's
   does, and a capacity no block holds is ergo_host_block's out-of-memory
   defect. */
int64_t ergo_host_read_grow(int64_t cap) {
    if (cap == INT64_MAX) {
        return cap;
    }
    if (cap >= ((int64_t)1 << 62) || cap + 1 > 2 * cap) {
        return cap + 1;
    }
    if (cap < 256) {
        return cap * 2;
    }
    uint64_t n = (uint64_t)cap + (((uint64_t)cap + 3u * 256u) >> 2);
    return n > (uint64_t)INT64_MAX ? cap + 1 : (int64_t)n;
}

/* The whole file open at fd, read into one block as Go's os.ReadFile
   reads it (its stat size + 1, at least 512, grown as append grows);
   closes fd. */
static ErgoHostText read_fd_text(int64_t fd) {
    HostKStat st;
    int64_t size = 0;
    if (ergo_sys_fstat((int32_t)fd, &st) == 0) {
        size = st.size;
    }
    int64_t cap = ergo_host_read_cap(size);
    uint8_t *buf = ergo_host_block(cap);
    int64_t len = 0;
    for (;;) {
        if (len == cap) {
            int64_t ncap = ergo_host_read_grow(cap);
            uint8_t *nb = ergo_host_block(ncap);
            __builtin_memcpy(nb, buf, (size_t)len);
            ergo_rc_drop(buf, NULL);
            buf = nb;
            cap = ncap;
        }
        int64_t r = ergo_sys_read((int32_t)fd, buf + len, (size_t)(cap - len));
        if (r == -H_EINTR) {
            continue;
        }
        if (r < 0) {
            (void)ergo_sys_close((int32_t)fd);
            ergo_rc_drop(buf, NULL);
            return text_fail(-r);
        }
        if (r == 0) {
            break;
        }
        len += r;
    }
    (void)ergo_sys_close((int32_t)fd);
    ErgoHostText out;
    out.v.ptr = buf;
    out.v.len = len;
    out.err = 0;
    return out;
}

/* Go's os.ReadFile: the whole file, read into one block, as large as
   memory allows. */
ErgoHostText ergo_fs_read_file(const uint8_t *p, int64_t n) {
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e < 0) {
        return text_fail(-e);
    }
    int64_t fd = host_open(c, 0);
    if (fd < 0) {
        return text_fail(-fd);
    }
    return read_fd_text(fd);
}

static ErgoHostStat stat_of(const uint8_t *p, int64_t n, int32_t flags) {
    ErgoHostStat r = {0, 0, 0, 0, 0};
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e == 0) {
        HostKStat st;
        do {
            e = ergo_sys_newfstatat(H_AT_FDCWD, c, &st, flags);
        } while (e == -H_EINTR);
        if (e == 0) {
            r.size = st.size;
            r.mode = (int64_t)st.mode;
            r.dev = (int64_t)st.dev;
            r.ino = (int64_t)st.ino;
        }
    }
    r.err = -e;
    return r;
}

/* The device and inode of the file open at fd (Go's f.Stat), 0 or a
   negated errno. */
int64_t ergo_host_fstat_id(int32_t fd, int64_t *dev, int64_t *ino) {
    HostKStat st;
    int64_t e;
    do {
        e = ergo_sys_fstat(fd, &st);
    } while (e == -H_EINTR);
    if (e == 0) {
        *dev = (int64_t)st.dev;
        *ino = (int64_t)st.ino;
    }
    return e;
}

/* FSHostOpenBounded's results: the text (read only for a regular file of
   at most limit bytes), the descriptor's size, mode, device and inode, the
   physical path, and the errno. */
typedef struct ErgoHostBounded {
    ErgoStr text;
    int64_t size;
    int64_t mode;
    int64_t dev;
    int64_t ino;
    ErgoStr phys;
    int64_t err;
} ErgoHostBounded;

static ErgoHostBounded bounded_fail(int64_t e) {
    ErgoHostBounded r;
    r.text = ergo_host_text((const uint8_t *)"", 0);
    r.size = 0;
    r.mode = 0;
    r.dev = 0;
    r.ino = 0;
    r.phys = ergo_host_text((const uint8_t *)"", 0);
    r.err = e;
    return r;
}

/* The path the host gives for the open descriptor fd (Go's physicalPath on
   Linux: the link /proc/self/fd/FD), or path itself where that link reads
   as no absolute path. */
static ErgoStr bounded_phys(int64_t fd, const uint8_t *p, int64_t n) {
    char link[32] = "/proc/self/fd/";
    char digits[24];
    int nd = 0;
    uint64_t v = (uint64_t)fd;
    do {
        digits[nd++] = (char)('0' + (int)(v % 10u));
        v /= 10u;
    } while (v != 0u);
    int at = 14;
    while (nd > 0) {
        link[at++] = digits[--nd];
    }
    link[at] = 0;
    char buf[HOST_PATH_MAX];
    int64_t r;
    do {
        r = ergo_sys_readlinkat(H_AT_FDCWD, link, buf, sizeof buf);
    } while (r == -H_EINTR);
    if (r > 0 && r < (int64_t)sizeof buf && buf[0] == '/') {
        return ergo_host_text((const uint8_t *)buf, r);
    }
    return ergo_host_text(p, n);
}

/* Go's FSHostOpenBounded: the file at path opened once, non-blocking (a
   pipe put at path never blocks the open), described by its open
   descriptor, and read whole only when it is a regular file of at most
   limit bytes, so the file checked is the file read. A file cut short
   since it was described gives the bytes it still holds. */
ErgoHostBounded ergo_fs_open_bounded(const uint8_t *p, int64_t n, int64_t limit) {
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e < 0) {
        return bounded_fail(-e);
    }
    int64_t fd = host_open(c, H_O_NONBLOCK);
    if (fd < 0) {
        return bounded_fail(-fd);
    }
    HostKStat st;
    do {
        e = ergo_sys_fstat((int32_t)fd, &st);
    } while (e == -H_EINTR);
    if (e < 0) {
        (void)ergo_sys_close((int32_t)fd);
        return bounded_fail(-e);
    }
    ErgoHostBounded r = bounded_fail(0);
    r.size = st.size;
    r.mode = (int64_t)st.mode;
    r.dev = (int64_t)st.dev;
    r.ino = (int64_t)st.ino;
    if (((int64_t)st.mode & H_S_IFMT) != H_S_IFREG || st.size > limit) {
        (void)ergo_sys_close((int32_t)fd);
        return r;
    }
    uint8_t *buf = ergo_host_block(st.size);
    int64_t len = 0;
    while (len < st.size) {
        int64_t k = ergo_sys_read((int32_t)fd, buf + len, (size_t)(st.size - len));
        if (k == -H_EINTR) {
            continue;
        }
        if (k < 0) {
            (void)ergo_sys_close((int32_t)fd);
            ergo_rc_drop(buf, NULL);
            r.err = -k;
            return r;
        }
        if (k == 0) {
            break;
        }
        len += k;
    }
    ergo_rc_drop((void *)r.text.ptr, NULL);
    r.text.ptr = buf;
    r.text.len = len;
    ergo_rc_drop((void *)r.phys.ptr, NULL);
    r.phys = bounded_phys(fd, p, n);
    (void)ergo_sys_close((int32_t)fd);
    return r;
}

/* Go's os.Stat: the file at path after symbolic links. */
ErgoHostStat ergo_fs_stat(const uint8_t *p, int64_t n) {
    return stat_of(p, n, 0);
}

/* Go's os.Lstat: a symbolic link at path is described itself. */
ErgoHostStat ergo_fs_lstat(const uint8_t *p, int64_t n) {
    return stat_of(p, n, H_AT_SYMLINK_NOFOLLOW);
}

static int str_cmp(ErgoStr a, ErgoStr b) {
    int64_t m = a.len < b.len ? a.len : b.len;
    for (int64_t i = 0; i < m; i++) {
        if (a.ptr[i] != b.ptr[i]) {
            return a.ptr[i] < b.ptr[i] ? -1 : 1;
        }
    }
    return a.len < b.len ? -1 : (a.len > b.len ? 1 : 0);
}

/* Sorts v[0..n) by bytes, a bottom-up merge sort through tmp. */
static void sort_names(ErgoStr *v, ErgoStr *tmp, int64_t n) {
    ErgoStr *src = v;
    ErgoStr *dst = tmp;
    for (int64_t w = 1; w < n; w *= 2) {
        for (int64_t lo = 0; lo < n; lo += 2 * w) {
            int64_t mid = lo + w < n ? lo + w : n;
            int64_t hi = lo + 2 * w < n ? lo + 2 * w : n;
            int64_t i = lo, j = mid, k = lo;
            while (i < mid && j < hi) {
                dst[k++] = str_cmp(src[j], src[i]) < 0 ? src[j++] : src[i++];
            }
            while (i < mid) {
                dst[k++] = src[i++];
            }
            while (j < hi) {
                dst[k++] = src[j++];
            }
        }
        ErgoStr *t = src;
        src = dst;
        dst = t;
    }
    if (src != v) {
        __builtin_memcpy(v, src, (size_t)n * sizeof(ErgoStr));
    }
}

static void drop_names(ErgoStr *v, int64_t n) {
    for (int64_t i = 0; i < n; i++) {
        ergo_rc_drop((void *)(uintptr_t)v[i].ptr, NULL);
    }
    ergo_rc_drop(v, NULL);
}

static ErgoHostNames names_fail(int64_t e) {
    ErgoHostNames r;
    r.v.ptr = ergo_host_block(0);
    r.v.len = 0;
    r.v.cap = 0;
    r.err = e;
    return r;
}

/* The names of the folder open at fd, as Go's (*File).ReadDir gives
   them: every getdents64 entry but ".", ".." and an inode of 0, sorted by
   bytes; closes fd. */
static ErgoHostNames read_dir_fd(int64_t fd) {
    int64_t cap = 16;
    int64_t len = 0;
    ErgoStr *v = (ErgoStr *)(void *)ergo_host_block(cap * (int64_t)sizeof(ErgoStr));
    _Alignas(8) uint8_t buf[8192];
    for (;;) {
        int64_t r = ergo_sys_getdents64((int32_t)fd, buf, sizeof buf);
        if (r == -H_EINTR) {
            continue;
        }
        if (r < 0) {
            (void)ergo_sys_close((int32_t)fd);
            drop_names(v, len);
            return names_fail(-r);
        }
        if (r == 0) {
            break;
        }
        for (int64_t at = 0; at < r;) {
            uint64_t ino;
            uint16_t reclen;
            __builtin_memcpy(&ino, buf + at, 8);
            __builtin_memcpy(&reclen, buf + at + 16, 2);
            const uint8_t *name = buf + at + 19;
            int64_t nl = 0;
            while (at + 19 + nl < at + reclen && name[nl] != 0) {
                nl++;
            }
            at += reclen;
            if (ino == 0 || (nl == 1 && name[0] == '.') || (nl == 2 && name[0] == '.' && name[1] == '.')) {
                continue;
            }
            if (len == cap) {
                int64_t ncap = cap * 2;
                ErgoStr *nv = (ErgoStr *)(void *)ergo_host_block(ncap * (int64_t)sizeof(ErgoStr));
                __builtin_memcpy(nv, v, (size_t)len * sizeof(ErgoStr));
                ergo_rc_drop(v, NULL);
                v = nv;
                cap = ncap;
            }
            v[len++] = ergo_host_text(name, nl);
        }
    }
    (void)ergo_sys_close((int32_t)fd);
    if (len > 1) {
        ErgoStr *tmp = (ErgoStr *)ergo_alloc((size_t)len * sizeof(ErgoStr));
        if (tmp == NULL) {
            host_oom();
        }
        sort_names(v, tmp, len);
        ergo_free(tmp);
    }
    ErgoHostNames out;
    out.v.ptr = v;
    out.v.len = len;
    out.v.cap = cap;
    out.err = 0;
    return out;
}

/* Go's os.ReadDir's names: open with O_DIRECTORY (os.openDir), every
   getdents64 entry but ".", ".." and an inode of 0, sorted by bytes. */
ErgoHostNames ergo_fs_read_dir(const uint8_t *p, int64_t n) {
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e < 0) {
        return names_fail(-e);
    }
    int64_t fd = host_open(c, H_O_DIRECTORY);
    if (fd < 0) {
        return names_fail(-fd);
    }
    return read_dir_fd(fd);
}

/* Confinement (runtime/v1 Confine, FSConfine, FSConfineLast): Go's
   filepath Clean, Join, Dir, Base and EvalSymlinks on Unix, over a scratch
   buffer of the allocator's, never a result until the end. */

typedef struct HBuf {
    uint8_t *p;
    int64_t n;
    int64_t cap;
} HBuf;

static void hb_reserve(HBuf *b, int64_t more) {
    if (b->n + more <= b->cap) {
        return;
    }
    int64_t c = b->cap < 64 ? 64 : b->cap;
    while (c < b->n + more) {
        c *= 2;
    }
    uint8_t *q = (uint8_t *)ergo_alloc((size_t)c);
    if (q == NULL) {
        host_oom();
    }
    if (b->n > 0) {
        __builtin_memcpy(q, b->p, (size_t)b->n);
    }
    if (b->p != NULL) {
        ergo_free(b->p);
    }
    b->p = q;
    b->cap = c;
}

static void hb_put(HBuf *b, const uint8_t *p, int64_t n) {
    hb_reserve(b, n);
    if (n > 0) {
        __builtin_memmove(b->p + b->n, p, (size_t)n);
    }
    b->n += n;
}

static void hb_byte(HBuf *b, uint8_t c) {
    hb_put(b, &c, 1);
}

static void hb_free(HBuf *b) {
    if (b->p != NULL) {
        ergo_free(b->p);
    }
    b->p = NULL;
    b->n = 0;
    b->cap = 0;
}

/* Go's filepath.Clean of p[0..n) into out (replacing it). */
static void hb_clean(HBuf *out, const uint8_t *p, int64_t n) {
    out->n = 0;
    hb_reserve(out, n + 1);
    if (n == 0) {
        hb_byte(out, '.');
        return;
    }
    bool rooted = p[0] == '/';
    int64_t r = 0, dotdot = 0;
    uint8_t *w = out->p;
    int64_t wn = 0;
    if (rooted) {
        w[wn++] = '/';
        r = 1;
        dotdot = 1;
    }
    while (r < n) {
        if (p[r] == '/') {
            r++;
        } else if (p[r] == '.' && (r + 1 == n || p[r + 1] == '/')) {
            r++;
        } else if (p[r] == '.' && p[r + 1] == '.' && (r + 2 == n || p[r + 2] == '/')) {
            r += 2;
            if (wn > dotdot) {
                wn--;
                while (wn > dotdot && w[wn] != '/') {
                    wn--;
                }
            } else if (!rooted) {
                if (wn > 0) {
                    w[wn++] = '/';
                }
                w[wn++] = '.';
                w[wn++] = '.';
                dotdot = wn;
            }
        } else {
            if ((rooted && wn != 1) || (!rooted && wn != 0)) {
                w[wn++] = '/';
            }
            for (; r < n && p[r] != '/'; r++) {
                w[wn++] = p[r];
            }
        }
    }
    if (wn == 0) {
        w[wn++] = '.';
    }
    out->n = wn;
}

/* Go's filepath.Join(a, b) into out: the non-empty ones joined by '/',
   cleaned; empty when both are. */
static void hb_join(HBuf *out, const uint8_t *a, int64_t an, const uint8_t *b, int64_t bn) {
    HBuf t = {NULL, 0, 0};
    if (an > 0) {
        hb_put(&t, a, an);
    }
    if (bn > 0) {
        if (an > 0) {
            hb_byte(&t, '/');
        }
        hb_put(&t, b, bn);
    }
    if (t.n == 0) {
        out->n = 0;
    } else {
        hb_clean(out, t.p, t.n);
    }
    hb_free(&t);
}

/* Go's filepath.Dir of p[0..n) into out. */
static void hb_dir(HBuf *out, const uint8_t *p, int64_t n) {
    int64_t i = n - 1;
    while (i >= 0 && p[i] != '/') {
        i--;
    }
    hb_clean(out, p, i + 1);
}

/* Go's filepath.Base of p[0..n): its bounds in p, or "." / "/". */
static ErgoStr base_of(const uint8_t *p, int64_t n) {
    if (n == 0) {
        return ergo_str_make(".", 1);
    }
    while (n > 0 && p[n - 1] == '/') {
        n--;
    }
    int64_t i = n - 1;
    while (i >= 0 && p[i] != '/') {
        i--;
    }
    if (n - (i + 1) == 0) {
        return ergo_str_make("/", 1);
    }
    ErgoStr s;
    s.ptr = p + i + 1;
    s.len = n - (i + 1);
    return s;
}

static bool has_root_prefix(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n) {
    int64_t k = rn;
    if (k > 0 && root[k - 1] == '/') {
        k--;
    }
    if (n < k + 1) {
        return false;
    }
    for (int64_t i = 0; i < k; i++) {
        if (p[i] != root[i]) {
            return false;
        }
    }
    return p[k] == '/';
}

static bool in_folder(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n) {
    if (n == rn) {
        bool same = true;
        for (int64_t i = 0; i < n && same; i++) {
            same = p[i] == root[i];
        }
        if (same) {
            return true;
        }
    }
    return has_root_prefix(root, rn, p, n);
}

/* lstat of b's text: its mode, or a negated errno. */
static int64_t lstat_mode(const HBuf *b) {
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(b->p, b->n, c);
    if (e < 0) {
        return e;
    }
    HostKStat st;
    do {
        e = ergo_sys_newfstatat(H_AT_FDCWD, c, &st, H_AT_SYMLINK_NOFOLLOW);
    } while (e == -H_EINTR);
    return e < 0 ? e : (int64_t)st.mode;
}

/* readlink of b's text into out (Go's os.Readlink: a buffer from 128
   bytes, doubled until the link fits); 0 or a negated errno. */
static int64_t read_link(const HBuf *b, HBuf *out) {
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(b->p, b->n, c);
    if (e < 0) {
        return e;
    }
    for (int64_t len = 128;; len *= 2) {
        out->n = 0;
        hb_reserve(out, len);
        int64_t r;
        do {
            r = ergo_sys_readlinkat(H_AT_FDCWD, c, (char *)out->p, (size_t)len);
        } while (r == -H_EINTR);
        if (r < 0) {
            return r;
        }
        if (r < len) {
            out->n = r;
            return 0;
        }
    }
}

/* Go's filepath.EvalSymlinks (walkSymlinks) of path into out: 0 when it
   resolves, else the errno of the lstat or readlink that failed, ENOTDIR
   for a component that is neither a link nor a folder with more path
   after it, and -1 past HOST_LINKS_MAX links ("EvalSymlinks: too many
   links"). Confine only asks whether it resolved. */
static int64_t eval_symlinks(HBuf *out, const uint8_t *p0, int64_t n0) {
    HBuf path = {NULL, 0, 0};
    HBuf dest = {NULL, 0, 0};
    HBuf link = {NULL, 0, 0};
    hb_put(&path, p0, n0);
    int64_t volLen = 0;
    if (path.n > 0 && path.p[0] == '/') {
        volLen = 1;
    }
    hb_put(&dest, path.p, volLen);
    int links = 0;
    int64_t err = 0;
    for (int64_t start = volLen, end = volLen; start < path.n; start = end) {
        while (start < path.n && path.p[start] == '/') {
            start++;
        }
        end = start;
        while (end < path.n && path.p[end] != '/') {
            end++;
        }
        int64_t el = end - start;
        if (el == 0) {
            break;
        }
        if (el == 1 && path.p[start] == '.') {
            continue;
        }
        if (el == 2 && path.p[start] == '.' && path.p[start + 1] == '.') {
            int64_t r = dest.n - 1;
            while (r >= volLen && dest.p[r] != '/') {
                r--;
            }
            if (r < volLen || (dest.n - (r + 1) == 2 && dest.p[r + 1] == '.' && dest.p[r + 2] == '.')) {
                if (dest.n > volLen) {
                    hb_byte(&dest, '/');
                }
                hb_put(&dest, (const uint8_t *)"..", 2);
            } else {
                dest.n = r;
            }
            continue;
        }
        if (dest.n > 0 && dest.p[dest.n - 1] != '/') {
            hb_byte(&dest, '/');
        }
        hb_put(&dest, path.p + start, el);
        int64_t mode = lstat_mode(&dest);
        if (mode < 0) {
            err = -mode;
            break;
        }
        if ((mode & H_S_IFMT) != H_S_IFLNK) {
            if ((mode & H_S_IFMT) != H_S_IFDIR && end < path.n) {
                err = H_ENOTDIR;
                break;
            }
            continue;
        }
        if (++links > HOST_LINKS_MAX) {
            err = -1;
            break;
        }
        int64_t le = read_link(&dest, &link);
        if (le < 0) {
            err = -le;
            break;
        }
        HBuf np = {NULL, 0, 0};
        hb_put(&np, link.p, link.n);
        hb_put(&np, path.p + end, path.n - end);
        hb_free(&path);
        path = np;
        if (link.n > 0 && link.p[0] == '/') {
            dest.n = 0;
            hb_byte(&dest, '/');
            end = 1;
            volLen = 1;
        } else {
            int64_t r = dest.n - 1;
            while (r >= volLen && dest.p[r] != '/') {
                r--;
            }
            dest.n = r < volLen ? volLen : r;
            end = 0;
        }
    }
    if (err == 0) {
        hb_clean(out, dest.p, dest.n);
    }
    hb_free(&path);
    hb_free(&dest);
    hb_free(&link);
    return err;
}

/* runtime/v1 Confine(root, "", path) into out; whether out is in root. */
static bool confine_into(HBuf *out, const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n) {
    HBuf head = {NULL, 0, 0};
    if (n > 0 && p[0] == '/') {
        hb_clean(&head, p, n);
    } else {
        hb_join(&head, root, rn, p, n);
    }
    HBuf rest = {NULL, 0, 0};
    HBuf real = {NULL, 0, 0};
    HBuf t = {NULL, 0, 0};
    out->n = 0;
    hb_put(out, head.p, head.n);
    for (;;) {
        if (eval_symlinks(&real, head.p, head.n) == 0) {
            hb_join(out, real.p, real.n, rest.p, rest.n);
            break;
        }
        hb_dir(&t, head.p, head.n);
        bool same = t.n == head.n && (t.n == 0 || __builtin_memcmp(t.p, head.p, (size_t)t.n) == 0);
        if (same) {
            break;
        }
        ErgoStr b = base_of(head.p, head.n);
        HBuf nr = {NULL, 0, 0};
        hb_join(&nr, b.ptr, b.len, rest.p, rest.n);
        hb_free(&rest);
        rest = nr;
        HBuf sw = head;
        head = t;
        t = sw;
    }
    bool in = in_folder(root, rn, out->p, out->n);
    hb_free(&head);
    hb_free(&rest);
    hb_free(&real);
    hb_free(&t);
    return in;
}

static ErgoHostConfined confined(const HBuf *b, bool ok) {
    ErgoHostConfined r;
    r.v = ok ? ergo_host_text(b->p, b->n) : ergo_host_text((const uint8_t *)"", 0);
    r.ok = ok ? 1 : 0;
    return r;
}

/* runtime/v1 absRoot: a relative root made absolute against the work
   directory, its links resolved, into out; an absolute or empty root is
   itself. */
static void abs_root(HBuf *out, const uint8_t *root, int64_t rn) {
    out->n = 0;
    char cwd[HOST_PATH_MAX];
    int64_t cn = rn == 0 || root[0] == '/' ? 0 : ergo_sys_getcwd(cwd, sizeof cwd);
    if (cn < 2 || cwd[0] != '/' || cwd[cn - 1] != 0) {
        hb_put(out, root, rn);
        return;
    }
    HBuf j = {NULL, 0, 0};
    hb_join(&j, (const uint8_t *)cwd, cn - 1, root, rn);
    if (eval_symlinks(out, j.p, j.n) != 0) {
        out->n = 0;
        hb_put(out, j.p, j.n);
    }
    hb_free(&j);
}

/* runtime/v1 FSConfine: path resolved in root, ok 0 when it leads out;
   the empty path stays empty. */
ErgoHostConfined ergo_fs_confine(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n) {
    HBuf ar = {NULL, 0, 0};
    abs_root(&ar, root, rn);
    HBuf out = {NULL, 0, 0};
    bool ok = n == 0 || confine_into(&out, ar.p, ar.n, p, n);
    ErgoHostConfined r = confined(&out, ok);
    hb_free(&out);
    hb_free(&ar);
    return r;
}

/* runtime/v1 FSConfineLast: the directory above path confined, path's
   last element joined as written; the folder itself is FSConfine's. */
ErgoHostConfined ergo_fs_confine_last(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n) {
    if (n == 0) {
        return ergo_fs_confine(root, rn, p, n);
    }
    HBuf ar = {NULL, 0, 0};
    abs_root(&ar, root, rn);
    root = ar.p;
    rn = ar.n;
    HBuf c = {NULL, 0, 0};
    if (p[0] == '/') {
        hb_clean(&c, p, n);
    } else {
        hb_join(&c, root, rn, p, n);
    }
    bool isRoot = c.n == rn && (rn == 0 || __builtin_memcmp(c.p, root, (size_t)rn) == 0);
    if (isRoot || !has_root_prefix(root, rn, c.p, c.n)) {
        hb_free(&c);
        ErgoHostConfined whole = ergo_fs_confine(root, rn, p, n);
        hb_free(&ar);
        return whole;
    }
    HBuf d = {NULL, 0, 0};
    hb_dir(&d, c.p, c.n);
    HBuf dir = {NULL, 0, 0};
    bool ok = confine_into(&dir, root, rn, d.p, d.n);
    HBuf out = {NULL, 0, 0};
    if (ok) {
        ErgoStr b = base_of(c.p, c.n);
        hb_join(&out, dir.p, dir.n, b.ptr, b.len);
    }
    ErgoHostConfined r = confined(&out, ok);
    hb_free(&c);
    hb_free(&d);
    hb_free(&dir);
    hb_free(&out);
    hb_free(&ar);
    return r;
}

/* fs.Writes (runtime/v1 host.go's FSHost* twins): each answers an errno,
   0 on success, so std's one Ergo body makes the same failure on both
   routes. A mode is its permission bits (Go's FileMode & ModePerm). */

enum {
    W_EEXIST = 17,
    W_ENOENT = 2,
    W_ENOTDIR = 20,
    W_EISDIR = 21,
#if defined(__APPLE__)
    W_ELOOP = 62,
#else
    W_ELOOP = 40,
#endif
    W_O_WRONLY = 01,
    W_O_CREAT = 0100,
    W_O_EXCL = 0200,
    W_O_TRUNC = 01000,
    W_O_APPEND = 02000,
    W_O_NOFOLLOW = 0400000,
    W_O_CLOEXEC = 02000000,
    W_EMFILE = 24,
    W_EBADF = 9,
    W_AT_REMOVEDIR = 0x200,
    W_LINKS_MAX = 40
};

/* Go's os.Mkdir: 0 or the errno. */
int64_t ergo_fs_mkdir(const uint8_t *p, int64_t n, int64_t perm) {
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e == 0) {
        do {
            e = ergo_sys_mkdirat(H_AT_FDCWD, c, (uint32_t)perm & 0777u);
        } while (e == -H_EINTR);
    }
    return -e;
}

/* Go's os.Chmod. */
int64_t ergo_fs_chmod(const uint8_t *p, int64_t n, int64_t perm) {
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e == 0) {
        do {
            e = ergo_sys_fchmodat(H_AT_FDCWD, c, (uint32_t)perm & 0777u);
        } while (e == -H_EINTR);
    }
    return -e;
}

static int64_t w_unlink(const char *c, int32_t flags) {
    int64_t e;
    do {
        e = ergo_sys_unlinkat(H_AT_FDCWD, c, flags);
    } while (e == -H_EINTR);
    return e;
}

/* Go's os.Remove: unlink, else rmdir; of two failures rmdir's, unless it
   is ENOTDIR (the name is no directory, so unlink's is the real one). */
int64_t ergo_fs_remove(const uint8_t *p, int64_t n) {
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e != 0) {
        return -e;
    }
    e = w_unlink(c, 0);
    if (e == 0) {
        return 0;
    }
    int64_t e1 = w_unlink(c, W_AT_REMOVEDIR);
    if (e1 == 0) {
        return 0;
    }
    return e1 != -W_ENOTDIR ? -e1 : -e;
}

static int64_t w_lstat(const char *c, HostKStat *st) {
    int64_t e;
    do {
        e = ergo_sys_newfstatat(H_AT_FDCWD, c, st, H_AT_SYMLINK_NOFOLLOW);
    } while (e == -H_EINTR);
    return e;
}

/* Go's os.Rename on Unix: a directory at to is EEXIST before the call,
   unless from is that same file under another name (from's own failure
   first); then rename(2). */
int64_t ergo_fs_rename(const uint8_t *p, int64_t n, const uint8_t *q, int64_t m) {
    char from[HOST_PATH_MAX], to[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, from);
    if (e == 0) {
        e = ergo_host_cpath(q, m, to);
    }
    if (e != 0) {
        return -e;
    }
    HostKStat nt, ot;
    if (w_lstat(to, &nt) == 0 && (nt.mode & H_S_IFMT) == H_S_IFDIR) {
        int64_t oe = w_lstat(from, &ot);
        if (oe != 0) {
            return -oe;
        }
        int same = n == m;
        for (int64_t i = 0; same && i < n; i++) {
            same = p[i] == q[i];
        }
        if (same || ot.dev != nt.dev || ot.ino != nt.ino) {
            return W_EEXIST;
        }
    }
    do {
        e = ergo_sys_renameat2(H_AT_FDCWD, from, H_AT_FDCWD, to, 0u);
    } while (e == -H_EINTR);
    return -e;
}

/* Go's os.Link on Unix: linkat(2) with no flags, so a name at to that
   exists is EEXIST and two file systems are EXDEV, never a copy. */
int64_t ergo_fs_link(const uint8_t *p, int64_t n, const uint8_t *q, int64_t m) {
    char from[HOST_PATH_MAX], to[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, from);
    if (e == 0) {
        e = ergo_host_cpath(q, m, to);
    }
    if (e != 0) {
        return -e;
    }
    do {
        e = ergo_sys_linkat(H_AT_FDCWD, from, H_AT_FDCWD, to, 0);
    } while (e == -H_EINTR);
    return -e;
}

/* runtime/v1 FSHostExchange: renameat2 with RENAME_EXCHANGE trades the two
   names' files in one call. A kernel without renameat2 (ENOSYS) or a pair
   it refuses to exchange (EINVAL) is ENOSYS, as Go's exchangePaths answers
   errNoExchange (runtime/v1 host.go). */
int64_t ergo_fs_exchange(const uint8_t *p, int64_t n, const uint8_t *q, int64_t m) {
    char a[HOST_PATH_MAX], b[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, a);
    if (e == 0) {
        e = ergo_host_cpath(q, m, b);
    }
    if (e != 0) {
        return -e;
    }
    do {
        e = ergo_sys_renameat2(H_AT_FDCWD, a, H_AT_FDCWD, b, H_RENAME_EXCHANGE);
    } while (e == -H_EINTR);
#if defined(__APPLE__)
    /* exchange_darwin.go: RENAME_SWAP unsupported is ENOTSUP too. */
    if (e == -H_ENOTSUP_X) {
        return H_ENOSYS;
    }
#endif
    if (e == -H_ENOSYS || e == -H_EINVAL) {
        return H_ENOSYS;
    }
    return -e;
}

static int64_t w_len(const char *c) {
    int64_t k = 0;
    while (c[k] != 0) {
        k++;
    }
    return k;
}

/* runtime/v1's followLink: while path's last element is a symbolic link,
   its text, read relative to the link's directory (not cleaned), at most
   40 links (then ELOOP). A name Lstat cannot read is kept as it is. */
static int64_t w_follow(char path[HOST_PATH_MAX]) {
    char text[HOST_PATH_MAX];
    for (int k = 0;; k++) {
        HostKStat st;
        if (w_lstat(path, &st) != 0 || (st.mode & H_S_IFMT) != H_S_IFLNK) {
            return 0;
        }
        if (k == W_LINKS_MAX) {
            return -W_ELOOP;
        }
        int64_t r;
        do {
            r = ergo_sys_readlinkat(H_AT_FDCWD, path, text, sizeof text);
        } while (r == -H_EINTR);
        if (r < 0) {
            return r;
        }
        if (r >= HOST_PATH_MAX) {
            return -H_ENAMETOOLONG;
        }
        int64_t dir = 0;
        if (r == 0 || text[0] != '/') {
            for (int64_t i = w_len(path); i > 0; i--) {
                if (path[i - 1] == '/') {
                    dir = i;
                    break;
                }
            }
        }
        if (dir + r >= HOST_PATH_MAX) {
            return -H_ENAMETOOLONG;
        }
        for (int64_t i = 0; i < r; i++) {
            path[dir + i] = text[i];
        }
        path[dir + r] = 0;
    }
}

static int64_t w_open_at(int64_t dirfd, const char *c, int32_t flags, uint32_t mode) {
    int64_t fd;
    do {
        fd = ergo_sys_openat((int32_t)dirfd, c, flags | W_O_CLOEXEC, mode);
    } while (fd == -H_EINTR);
    return fd;
}

static int64_t w_open(const char *c, int32_t flags, uint32_t mode) {
    return w_open_at(H_AT_FDCWD, c, flags, mode);
}

typedef struct ErgoHostClone {
    int64_t err;
    int64_t stage;
} ErgoHostClone;

enum {
#if defined(__APPLE__)
    W_EOPNOTSUPP = 102,
#else
    W_FICLONE = 0x40049409, /* _IOW(0x94, 9, int), linux/fs.h */
    W_ENOTTY = 25,
    W_EOPNOTSUPP = 95,
#endif
    W_ENOSYS = H_ENOSYS
};

#if defined(__APPLE__)
int64_t ergo_sys_clonefile(int32_t src_fd, const char *dst_path);
#endif

static ErgoHostClone clone_answer(int64_t err, int64_t stage) {
    ErgoHostClone r;
    r.err = err;
    r.stage = stage;
    return r;
}

/* runtime/v1 FSHostCloneFile (fs_clone_linux.go): open from, make to
   (O_EXCL, mode 0600 less the umask) and FICLONE it from from. The errno
   and its stage: 0 from, 1 to (nothing made), 2 the clone with to made, 3
   no clone on this file system (EOPNOTSUPP, ENOTTY, ENOSYS, EINVAL) with
   to made. The Ergo body gives to its mode or removes it.
   On macOS (fs_clone_darwin.go) one fclonefileat makes to as a clone of
   the open from: 0 from, 1 to, 4 no clone on this file system (ENOTSUP,
   EOPNOTSUPP, ENOSYS, EINVAL) with nothing made. */
ErgoHostClone ergo_fs_clone(const uint8_t *p, int64_t n, const uint8_t *q, int64_t m) {
    char from[HOST_PATH_MAX], to[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, from);
    if (e != 0) {
        return clone_answer(-e, 0);
    }
    e = ergo_host_cpath(q, m, to);
    if (e != 0) {
        return clone_answer(-e, 1);
    }
    int64_t src = w_open(from, 0, 0);
    if (src < 0) {
        return clone_answer(-src, 0);
    }
#if defined(__APPLE__)
    do {
        e = ergo_sys_clonefile((int32_t)src, to);
    } while (e == -H_EINTR);
    (void)ergo_sys_close((int32_t)src);
    if (e == 0) {
        return clone_answer(0, 0);
    }
    if (e == -H_ENOTSUP_X || e == -W_EOPNOTSUPP || e == -W_ENOSYS || e == -H_EINVAL) {
        return clone_answer(-e, 4);
    }
    return clone_answer(-e, 1);
#else
    int64_t dst = w_open(to, W_O_WRONLY | W_O_CREAT | W_O_EXCL, 0600);
    if (dst < 0) {
        (void)ergo_sys_close((int32_t)src);
        return clone_answer(-dst, 1);
    }
    do {
        e = ergo_sys_call6(ERGO_NR_IOCTL, dst, W_FICLONE, src, 0, 0, 0);
    } while (e == -H_EINTR);
    (void)ergo_sys_close((int32_t)dst);
    (void)ergo_sys_close((int32_t)src);
    if (e == 0) {
        return clone_answer(0, 0);
    }
    if (e == -W_EOPNOTSUPP || e == -W_ENOTTY || e == -W_ENOSYS || e == -H_EINVAL) {
        return clone_answer(-e, 3);
    }
    return clone_answer(-e, 2);
#endif
}

static int64_t w_write_all(int32_t fd, const uint8_t *t, int64_t tn) {
    int64_t done = 0;
    while (done < tn) {
        int64_t w = ergo_sys_write(fd, t + done, (size_t)(tn - done));
        if (w == -H_EINTR) {
            continue;
        }
        if (w < 0) {
            return w;
        }
        done += w;
    }
    return 0;
}

/* runtime/v1's createSibling: a new file beside dest named dest.tmpN for
   a random uint32 N, made with mode (less the umask); a name that exists
   is tried again, 100 times. The name is left in tmp. */
static int64_t w_sibling(const char *dest, uint32_t mode, char tmp[HOST_PATH_MAX]) {
    int64_t dn = w_len(dest);
    for (int i = 0;; i++) {
        uint32_t r = 0;
        while (ergo_sys_getrandom(&r, sizeof r, 0u) != (int64_t)sizeof r) {
        }
        char dig[12];
        int d = 0;
        do {
            dig[d++] = (char)('0' + r % 10u);
            r /= 10u;
        } while (r != 0u);
        if (dn + 4 + d >= HOST_PATH_MAX) {
            return -H_ENAMETOOLONG;
        }
        for (int64_t k = 0; k < dn; k++) {
            tmp[k] = dest[k];
        }
        tmp[dn] = '.';
        tmp[dn + 1] = 't';
        tmp[dn + 2] = 'm';
        tmp[dn + 3] = 'p';
        for (int k = 0; k < d; k++) {
            tmp[dn + 4 + k] = dig[d - 1 - k];
        }
        tmp[dn + 4 + d] = 0;
        int64_t fd = w_open(tmp, W_O_WRONLY | W_O_CREAT | W_O_EXCL, mode);
        if (fd == -W_EEXIST && i < 100) {
            continue;
        }
        return fd;
    }
}

/* The directory entry a rename or create made is made durable with a
   sync of the directory that names it: dest's parent, or ".". 0 or
   -errno. */
static int64_t w_sync_parent(const char *dest) {
    char dir[HOST_PATH_MAX];
    const char *at = ".";
    int64_t n = w_len(dest);
    int64_t cut = -1;
    for (int64_t i = n - 1; i >= 0; i--) {
        if (dest[i] == '/') {
            cut = i;
            break;
        }
    }
    if (cut == 0) {
        at = "/";
    } else if (cut > 0) {
        if (cut >= HOST_PATH_MAX) {
            return -H_ENAMETOOLONG;
        }
        __builtin_memcpy(dir, dest, (size_t)cut);
        dir[cut] = 0;
        at = dir;
    }
    int64_t fd;
    do {
        fd = ergo_sys_openat(H_AT_FDCWD, at, H_O_RDONLY_CLOEXEC | H_O_DIRECTORY, 0);
    } while (fd == -H_EINTR);
    if (fd < 0) {
        return fd;
    }
    int64_t e;
    do {
        e = ergo_sys_fsync((int32_t)fd);
    } while (e == -H_EINTR);
    int64_t ce = ergo_sys_close((int32_t)fd);
    return e != 0 ? e : ce;
}

/* WriteNewFile (how 5): create dest exclusively with exactly mode, write
   text, sync the file and its parent directory; remove it on any failure
   before the parent's sync. 0 or the errno. */
static int64_t w_write_new(const char *dest, const uint8_t *t, int64_t tn, uint32_t mode) {
    int64_t fd = w_open(dest, W_O_WRONLY | W_O_CREAT | W_O_EXCL, mode);
    if (fd < 0) {
        return -fd;
    }
    int64_t e;
    do {
        e = ergo_sys_fchmod((int32_t)fd, mode);
    } while (e == -H_EINTR);
    if (e == 0) {
        e = w_write_all((int32_t)fd, t, tn);
    }
    if (e == 0) {
        do {
            e = ergo_sys_fsync((int32_t)fd);
        } while (e == -H_EINTR);
    }
    if (e == 0) {
        int64_t ce = ergo_sys_close((int32_t)fd);
        if (ce != 0) {
            e = ce;
        }
    } else {
        (void)ergo_sys_close((int32_t)fd);
    }
    if (e != 0) {
        int64_t ue;
        do {
            ue = ergo_sys_unlinkat(H_AT_FDCWD, dest, 0);
        } while (ue == -H_EINTR);
        return -e;
    }
    e = w_sync_parent(dest);
    return e < 0 ? -e : 0;
}

/* SyncFile (how 6): sync the regular file at path, opened read-only so a
   file of mode 0400 syncs; a directory is EISDIR. 0 or the errno. */
static int64_t w_sync_file(const char *c) {
    int64_t fd = w_open(c, 0, 0);
    if (fd < 0) {
        return -fd;
    }
    HostKStat st;
    int64_t e;
    do {
        e = ergo_sys_fstat((int32_t)fd, &st);
    } while (e == -H_EINTR);
    if (e == 0 && (st.mode & H_S_IFMT) == H_S_IFDIR) {
        e = -W_EISDIR;
    }
    if (e == 0) {
        do {
            e = ergo_sys_fsync((int32_t)fd);
        } while (e == -H_EINTR);
    }
    int64_t ce = ergo_sys_close((int32_t)fd);
    if (e == 0) {
        e = ce;
    }
    return e < 0 ? -e : 0;
}

/* SyncDir (how 7): sync the directory entries of the directory at path;
   a non-directory is ENOTDIR. 0 or the errno. */
static int64_t w_sync_dir(const char *c) {
    int64_t fd = w_open(c, H_O_DIRECTORY, 0);
    if (fd < 0) {
        return -fd;
    }
    int64_t e;
    do {
        e = ergo_sys_fsync((int32_t)fd);
    } while (e == -H_EINTR);
    int64_t ce = ergo_sys_close((int32_t)fd);
    if (e == 0) {
        e = ce;
    }
    return e < 0 ? -e : 0;
}

/* fs.Host's WriteFile (how 0), WriteFileMode (how 1, exactly perm),
   AppendFile (how 2), WriteDurable (how 3), WriteDurableMode (how 4),
   WriteNewFile (how 5), SyncFile (how 6) and SyncDir (how 7): runtime/v1's
   writeFile and FSAppendFile, and the durable primitives. A write is a
   new file beside the link-followed path, synced and renamed over it;
   without how 1 or 4 it takes the mode of the file it replaces, else 0666
   less the umask. A directory there is EISDIR. A durable write also syncs
   dest's parent directory after the rename. An append opens the path with
   O_APPEND (0666 less the umask when it makes it) and writes once. */
int64_t ergo_fs_write_file(const uint8_t *p, int64_t n, const uint8_t *t, int64_t tn, int64_t perm, int64_t how) {
    char dest[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, dest);
    if (e != 0) {
        return -e;
    }
    if (how == 2) {
        int64_t fd = w_open(dest, W_O_WRONLY | W_O_APPEND | W_O_CREAT, 0666u);
        if (fd < 0) {
            return -fd;
        }
        e = w_write_all((int32_t)fd, t, tn);
        int64_t ce = ergo_sys_close((int32_t)fd);
        return e != 0 ? -e : -ce;
    }
    if (how == 5) {
        return w_write_new(dest, t, tn, (uint32_t)perm & 0777u);
    }
    if (how == 6) {
        return w_sync_file(dest);
    }
    if (how == 7) {
        return w_sync_dir(dest);
    }
    int durable = how == 3 || how == 4;
    e = w_follow(dest);
    if (e != 0) {
        return -e;
    }
    int exact = how == 1 || how == 4;
    uint32_t mode = (uint32_t)perm & 0777u;
    int keep = exact;
    HostKStat st;
    do {
        e = ergo_sys_newfstatat(H_AT_FDCWD, dest, &st, 0);
    } while (e == -H_EINTR);
    if (e == 0 && (st.mode & H_S_IFMT) == H_S_IFDIR) {
        return W_EISDIR;
    }
    if (e == 0 && !exact) {
        mode = st.mode & 0777u;
        keep = 1;
    } else if (e != 0 && e != -W_ENOENT) {
        return -e;
    }
    char tmp[HOST_PATH_MAX];
    int64_t fd = w_sibling(dest, exact ? mode : 0666u, tmp);
    if (fd < 0) {
        return -fd;
    }
    e = exact ? ergo_sys_fchmod((int32_t)fd, mode) : 0;
    if (e == 0) {
        e = w_write_all((int32_t)fd, t, tn);
        if (e == 0) {
            e = ergo_sys_fsync((int32_t)fd);
        }
        if (e == 0 && keep && !exact) {
            e = ergo_sys_fchmod((int32_t)fd, mode);
        }
        int64_t ce = ergo_sys_close((int32_t)fd);
        if (e == 0) {
            e = ce;
        }
    } else {
        (void)ergo_sys_close((int32_t)fd);
    }
    if (e == 0) {
        do {
            e = ergo_sys_renameat2(H_AT_FDCWD, tmp, H_AT_FDCWD, dest, 0u);
        } while (e == -H_EINTR);
    }
    if (e != 0) {
        (void)w_unlink(tmp, 0);
        return -e;
    }
    if (durable) {
        e = w_sync_parent(dest);
        if (e != 0) {
            return -e;
        }
    }
    return 0;
}

/* fs.Durable's File slots (FSHostFileOp): a spinlock-protected static
   table of open descriptors numbered monotonically, so a closed or stale
   handle can never write, sync or close a reused fd. Close vacates the
   entry and closes its descriptor at most once; a second Close is a
   no-op. */
typedef struct FileSlot {
    int64_t id;
    int64_t fd;
} FileSlot;

enum { FILE_SLOT_COUNT = 256 };

static FileSlot file_slots[FILE_SLOT_COUNT];
static int64_t file_slot_next;
static _Atomic uint32_t file_slots_lock;

static void file_cpu_relax(void) {
#if defined(__x86_64__)
    __builtin_ia32_pause();
#elif defined(__aarch64__)
    __asm__ __volatile__("yield");
#endif
}

static void file_lock(void) {
    while (atomic_exchange_explicit(&file_slots_lock, 1u, memory_order_acquire) != 0u) {
        while (atomic_load_explicit(&file_slots_lock, memory_order_relaxed) != 0u) {
            file_cpu_relax();
        }
    }
}

static void file_unlock(void) {
    atomic_store_explicit(&file_slots_lock, 0u, memory_order_release);
}

/* Reserves an entry and returns its monotonic slot number, or -1 when
   the table is full. */
static int64_t file_slot_reserve(void) {
    file_lock();
    if (file_slot_next == INT64_MAX) {
        file_unlock();
        return -1;
    }
    int64_t id = -1;
    for (int i = 0; i < FILE_SLOT_COUNT; i++) {
        if (file_slots[i].id == 0) {
            file_slot_next++;
            file_slots[i].id = file_slot_next;
            file_slots[i].fd = -1;
            id = file_slot_next;
            break;
        }
    }
    file_unlock();
    return id;
}

static void file_slot_bind(int64_t id, int64_t fd) {
    file_lock();
    for (int i = 0; i < FILE_SLOT_COUNT; i++) {
        if (file_slots[i].id == id) {
            file_slots[i].fd = fd;
            break;
        }
    }
    file_unlock();
}

static void file_slot_cancel(int64_t id) {
    file_lock();
    for (int i = 0; i < FILE_SLOT_COUNT; i++) {
        if (file_slots[i].id == id) {
            file_slots[i].id = 0;
            file_slots[i].fd = -1;
            break;
        }
    }
    file_unlock();
}

static int64_t file_slot_fd(int64_t slot) {
    if (slot <= 0) {
        return -1;
    }
    file_lock();
    int64_t fd = -1;
    for (int i = 0; i < FILE_SLOT_COUNT; i++) {
        if (file_slots[i].id == slot) {
            fd = file_slots[i].fd;
            break;
        }
    }
    file_unlock();
    return fd;
}

/* Removes slot and returns its descriptor, or -1 when it is unknown or
   already closed. */
static int64_t file_slot_take(int64_t slot) {
    if (slot <= 0) {
        return -1;
    }
    file_lock();
    int64_t fd = -1;
    for (int i = 0; i < FILE_SLOT_COUNT; i++) {
        if (file_slots[i].id == slot) {
            fd = file_slots[i].fd;
            file_slots[i].id = 0;
            file_slots[i].fd = -1;
            break;
        }
    }
    file_unlock();
    return fd;
}

typedef struct ErgoHostFileRes {
    int64_t slot;
    int64_t err;
} ErgoHostFileRes;

/* runtime/v1 FSHostFileOp: the File slot table's operations. how 0
   CreateNew (exact mode), 1 OpenExisting (O_WRONLY|O_TRUNC|O_NOFOLLOW,
   no O_CREAT), 2 OpenAppend (links followed, existing mode preserved, a
   missing file made O_EXCL with exact mode), 3 Write, 4 Sync, 5 SyncData
   and 6 Close. Answers the slot and an errno (0 for none). */
ErgoHostFileRes ergo_fs_file_op(int64_t slot, const uint8_t *p, int64_t n, int64_t perm, int64_t how) {
    ErgoHostFileRes r;
    r.slot = -1;
    r.err = 0;
    uint32_t mode = (uint32_t)perm & 0777u;
    if (how == 0 || how == 1 || how == 2) {
        char c[HOST_PATH_MAX];
        int64_t e = ergo_host_cpath(p, n, c);
        if (e != 0) {
            r.err = -e;
            return r;
        }
        int64_t id = file_slot_reserve();
        if (id < 0) {
            r.err = W_EMFILE;
            return r;
        }
        int64_t fd;
        if (how == 0) {
            fd = w_open(c, W_O_WRONLY | W_O_CREAT | W_O_EXCL, mode);
            if (fd < 0) {
                file_slot_cancel(id);
                r.err = -fd;
                return r;
            }
            do {
                e = ergo_sys_fchmod((int32_t)fd, mode);
            } while (e == -H_EINTR);
            if (e != 0) {
                (void)ergo_sys_close((int32_t)fd);
                (void)w_unlink(c, 0);
                file_slot_cancel(id);
                r.err = -e;
                return r;
            }
        } else if (how == 1) {
            fd = w_open(c, W_O_WRONLY | W_O_TRUNC | W_O_NOFOLLOW, 0);
            if (fd < 0) {
                file_slot_cancel(id);
                r.err = -fd;
                return r;
            }
        } else {
            e = w_follow(c);
            if (e != 0) {
                file_slot_cancel(id);
                r.err = -e;
                return r;
            }
            for (;;) {
                fd = w_open(c, W_O_WRONLY | W_O_APPEND, 0);
                if (fd >= 0) {
                    break;
                }
                if (fd != -W_ENOENT) {
                    file_slot_cancel(id);
                    r.err = -fd;
                    return r;
                }
                fd = w_open(c, W_O_WRONLY | W_O_APPEND | W_O_CREAT | W_O_EXCL, mode);
                if (fd >= 0) {
                    do {
                        e = ergo_sys_fchmod((int32_t)fd, mode);
                    } while (e == -H_EINTR);
                    if (e != 0) {
                        (void)ergo_sys_close((int32_t)fd);
                        (void)w_unlink(c, 0);
                        file_slot_cancel(id);
                        r.err = -e;
                        return r;
                    }
                    break;
                }
                int64_t ce = -fd;
                if (ce != W_EEXIST) {
                    file_slot_cancel(id);
                    r.err = ce;
                    return r;
                }
            }
        }
        file_slot_bind(id, fd);
        r.slot = id;
        return r;
    }
    if (how == 3 || how == 4 || how == 5) {
        int64_t fd = file_slot_fd(slot);
        if (fd < 0) {
            r.err = W_EBADF;
            return r;
        }
        int64_t e = 0;
        if (how == 3) {
            e = w_write_all((int32_t)fd, p, n);
        } else if (how == 4) {
            do {
                e = ergo_sys_fsync((int32_t)fd);
            } while (e == -H_EINTR);
        } else {
            do {
                e = ergo_sys_fdatasync((int32_t)fd);
            } while (e == -H_EINTR);
        }
        if (e != 0) {
            r.err = -e;
            return r;
        }
        r.slot = slot;
        return r;
    }
    if (how == 6) {
        int64_t fd = file_slot_take(slot);
        if (fd < 0) {
            return r;
        }
        int64_t ce = ergo_sys_close((int32_t)fd);
        if (ce < 0) {
            r.err = -ce;
        }
        return r;
    }
    r.err = H_EINVAL;
    return r;
}

/* Entries (fs.Entries: ReadEntry, ReadDirEntries, ReadDirPage),
   Readlink, Symlink and Resolve: each gives what its runtime/v1 twin gives (fs_raw.go), a
   failure as an errno and its path; the reason is std's text of the errno
   (os.ErrnoText), or the one Go gives that is no errno. */

typedef struct ErgoHostEntry {
    ErgoSlice f;
    int64_t err;
    ErgoStr reason;
} ErgoHostEntry;

typedef struct ErgoHostPage {
    ErgoSlice names;
    ErgoSlice f;
    int64_t next;
    int64_t more;
    int64_t err;
    ErgoStr ename;
    ErgoStr reason;
} ErgoHostPage;

typedef struct ErgoHostResolved {
    ErgoStr v;
    int64_t err;
    ErgoStr reason;
} ErgoHostResolved;

enum { ENTRY_FIELDS = 10 };

/* The ten fields of runtime/v1's FSEntry of a kernel stat at f: Kind (0
   regular, 1 folder, 2 symbolic link, 3 other), Size, AllocatedBytes (512
   per block, 0 for none), ModSec, ModNsec, AccessSec, AccessNsec, Nlink,
   Dev, Ino. */
static void entry_fields(const HostKStat *st, int64_t *f) {
    uint32_t t = st->mode & H_S_IFMT;
    f[0] = t == H_S_IFREG ? 0 : (t == H_S_IFDIR ? 1 : (t == H_S_IFLNK ? 2 : 3));
    f[1] = st->size;
    f[2] = st->rest[KST_BLOCKS] > 0 ? st->rest[KST_BLOCKS] * 512 : 0;
    f[3] = st->rest[KST_MTIME];
    f[4] = st->rest[KST_MTIME_NSEC];
    f[5] = st->rest[KST_ATIME];
    f[6] = st->rest[KST_ATIME_NSEC];
    f[7] = (int64_t)st->nlink;
    f[8] = (int64_t)st->dev;
    f[9] = (int64_t)st->ino;
}

/* Static empty string cell with an ERGO_RC_FLAG_STATIC header, matching
   compiler-emitted empty string literals: dup, share and drop are no-ops
   and returning an empty reason on success allocates nothing. */
typedef struct HostStaticEmptyStr {
    _Alignas(max_align_t) ErgoRCHeader hdr;
    uint8_t nul;
} HostStaticEmptyStr;

_Static_assert(offsetof(HostStaticEmptyStr, nul) == sizeof(ErgoRCHeader), "HostStaticEmptyStr layout");

static const HostStaticEmptyStr host_empty_str = {
    ERGO_RC_STATIC_HEADER(1u, HOST_BYTES),
    0u
};

static ErgoStr no_text(void) {
    ErgoStr s;
    s.ptr = &host_empty_str.nul;
    s.len = 0;
    return s;
}

static ErgoSlice int_block(int64_t cap) {
    ErgoSlice s;
    s.ptr = ergo_host_block(cap * 8);
    s.len = 0;
    s.cap = cap;
    return s;
}

/* runtime/v1 FSLstatEntry: path itself, never followed. */
ErgoHostEntry ergo_fs_lstat_entry(const uint8_t *p, int64_t n) {
    ErgoHostEntry r;
    r.f = int_block(ENTRY_FIELDS);
    r.reason = no_text();
    r.err = 0;
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    HostKStat st;
    if (e == 0) {
        do {
            e = ergo_sys_newfstatat(H_AT_FDCWD, c, &st, H_AT_SYMLINK_NOFOLLOW);
        } while (e == -H_EINTR);
    }
    if (e < 0) {
        r.err = -e;
        return r;
    }
    entry_fields(&st, (int64_t *)r.f.ptr);
    r.f.len = ENTRY_FIELDS;
    return r;
}

typedef struct ErgoHostOwnership {
    int64_t allocated;
    int64_t shared;
    bool measured;
    int64_t err;
} ErgoHostOwnership;

enum {
    OWN_FIEMAP_LAST = 0x00000001u,
    OWN_FIEMAP_SHARED = 0x00002000u,
    OWN_FIEMAP_BATCH = 64,
#if defined(__aarch64__) && !defined(__APPLE__)
    OWN_O_NOFOLLOW = 0100000
#else
    OWN_O_NOFOLLOW = 0400000
#endif
};

static const uint64_t OWN_FS_IOC_FIEMAP = 0xC020660Bu;

typedef struct OwnFiemapExtent {
    uint64_t logical;
    uint64_t physical;
    uint64_t length;
    uint64_t reserved64[2];
    uint32_t flags;
    uint32_t reserved[3];
} OwnFiemapExtent;

typedef struct OwnFiemap {
    uint64_t start;
    uint64_t length;
    uint32_t flags;
    uint32_t mapped_extents;
    uint32_t extent_count;
    uint32_t reserved;
    OwnFiemapExtent extents[OWN_FIEMAP_BATCH];
} OwnFiemap;

/* runtime/v1 FSHostOwnership (fs_own.go, fs_own_linux.go): lstat without
   following a trailing link; for a regular file open O_NOFOLLOW and sum
   extents flagged FIEMAP_EXTENT_SHARED via FS_IOC_FIEMAP, clamped to
   allocated bytes; unmeasured if open, fstat identity check, or ioctl fails. */
ErgoHostOwnership ergo_fs_ownership(const uint8_t *p, int64_t n) {
    ErgoHostOwnership r = {0, 0, false, 0};
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    HostKStat st;
    if (e == 0) {
        do {
            e = ergo_sys_newfstatat(H_AT_FDCWD, c, &st, H_AT_SYMLINK_NOFOLLOW);
        } while (e == -H_EINTR);
    }
    if (e < 0) {
        r.err = -e;
        return r;
    }
    int64_t allocated = st.rest[KST_BLOCKS] > 0 ? st.rest[KST_BLOCKS] * 512 : 0;
    r.allocated = allocated;
    if ((st.mode & H_S_IFMT) != H_S_IFREG) {
        return r;
    }
    int64_t fd = host_open(c, OWN_O_NOFOLLOW | H_O_NONBLOCK);
    if (fd < 0) {
        return r;
    }
    HostKStat fst;
    int64_t fe;
    do {
        fe = ergo_sys_fstat((int32_t)fd, &fst);
    } while (fe == -H_EINTR);
    if (fe < 0 || fst.dev != st.dev || fst.ino != st.ino || (fst.mode & H_S_IFMT) != H_S_IFREG) {
        (void)ergo_sys_close((int32_t)fd);
        return r;
    }
    uint64_t shared = 0;
    uint64_t start = 0;
    for (;;) {
        OwnFiemap fm = {0};
        fm.start = start;
        fm.length = ~(uint64_t)0 - start;
        fm.extent_count = OWN_FIEMAP_BATCH;
        int64_t ir;
        do {
            ir = ergo_sys_ioctl((int32_t)fd, OWN_FS_IOC_FIEMAP, &fm);
        } while (ir == -H_EINTR);
        if (ir < 0) {
            (void)ergo_sys_close((int32_t)fd);
            return r;
        }
        uint32_t m = fm.mapped_extents;
        if (m == 0) {
            break;
        }
        if (m > OWN_FIEMAP_BATCH) {
            m = OWN_FIEMAP_BATCH;
        }
        for (uint32_t i = 0; i < m; i++) {
            if ((fm.extents[i].flags & OWN_FIEMAP_SHARED) != 0) {
                shared += fm.extents[i].length;
            }
        }
        OwnFiemapExtent last = fm.extents[m - 1];
        uint64_t next = last.logical + last.length;
        if ((last.flags & OWN_FIEMAP_LAST) != 0 || next <= start) {
            break;
        }
        start = next;
    }
    (void)ergo_sys_close((int32_t)fd);
    r.shared = (allocated > 0 && shared > (uint64_t)allocated) ? allocated : (allocated <= 0 ? 0 : (int64_t)shared);
    r.measured = true;
    return r;
}

static void page_put_name(ErgoHostPage *pg, const uint8_t *name, int64_t nl) {
    if (pg->names.len == pg->names.cap) {
        int64_t ncap = pg->names.cap * 2;
        ErgoStr *nv = (ErgoStr *)(void *)ergo_host_block(ncap * (int64_t)sizeof(ErgoStr));
        __builtin_memcpy(nv, pg->names.ptr, (size_t)pg->names.len * sizeof(ErgoStr));
        ergo_rc_drop(pg->names.ptr, NULL);
        pg->names.ptr = nv;
        pg->names.cap = ncap;
    }
    ((ErgoStr *)pg->names.ptr)[pg->names.len++] = ergo_host_text(name, nl);
}

static int64_t *page_fields(ErgoHostPage *pg) {
    if (pg->f.len + ENTRY_FIELDS > pg->f.cap) {
        int64_t ncap = pg->f.cap * 2;
        void *nv = ergo_host_block(ncap * 8);
        __builtin_memcpy(nv, pg->f.ptr, (size_t)pg->f.len * 8);
        ergo_rc_drop(pg->f.ptr, NULL);
        pg->f.ptr = nv;
        pg->f.cap = ncap;
    }
    int64_t *f = (int64_t *)pg->f.ptr + pg->f.len;
    pg->f.len += ENTRY_FIELDS;
    return f;
}

/* A failed page: its names and fields dropped, err and the failing
   child's name (none for the folder's own failure). */
static ErgoHostPage page_fail(ErgoHostPage pg, int64_t fd, int64_t e, const uint8_t *name, int64_t nl) {
    if (fd >= 0) {
        (void)ergo_sys_close((int32_t)fd);
    }
    drop_names((ErgoStr *)pg.names.ptr, pg.names.len);
    pg.names.ptr = ergo_host_block(0);
    pg.names.len = 0;
    pg.names.cap = 0;
    pg.f.len = 0;
    pg.next = 0;
    pg.more = 0;
    pg.err = e;
    ergo_rc_drop((void *)(uintptr_t)pg.ename.ptr, NULL);
    pg.ename = ergo_host_text(name, nl);
    return pg;
}

/* runtime/v1 FSReadDirPage on Linux (readDirPagePlatform): open path as a
   folder, seek to the kernel offset from, and keep at most limit children
   (each with its lstat, a vanished one skipped) from getdents64's
   entries but "." and ".."; next is the offset after the last child kept
   (or skipped), and more says one more child exists. */
ErgoHostPage ergo_fs_dir_page(const uint8_t *p, int64_t n, int64_t from, int64_t limit) {
    ErgoHostPage pg;
    pg.names.ptr = ergo_host_block(16 * (int64_t)sizeof(ErgoStr));
    pg.names.len = 0;
    pg.names.cap = 16;
    pg.f = int_block(16 * ENTRY_FIELDS);
    pg.next = 0;
    pg.more = 0;
    pg.err = 0;
    pg.ename = no_text();
    pg.reason = no_text();
    if (limit < 1) {
        limit = 1;
    }
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    if (e < 0) {
        return page_fail(pg, -1, -e, NULL, 0);
    }
    int64_t fd = host_open(c, H_O_DIRECTORY); /* Go's syscall.Open(O_DIRECTORY) */
    if (fd < 0) {
        return page_fail(pg, -1, -fd, NULL, 0);
    }
    if (from != 0) {
        int64_t s = ergo_sys_lseek((int32_t)fd, from, 0);
        if (s < 0) {
            return page_fail(pg, fd, -s, NULL, 0);
        }
    }
    _Alignas(8) uint8_t buf[8192];
    for (;;) {
        int64_t r = ergo_sys_getdents64((int32_t)fd, buf, sizeof buf);
        if (r == -H_EINTR) {
            continue;
        }
        if (r < 0) {
            return page_fail(pg, fd, -r, NULL, 0);
        }
        if (r == 0) {
            break;
        }
        for (int64_t at = 0; at < r;) {
            if (at + 19 >= r) {
                return page_fail(pg, fd, H_EINVAL, NULL, 0);
            }
            int64_t next;
            uint16_t reclen;
            __builtin_memcpy(&next, buf + at + 8, 8);
            __builtin_memcpy(&reclen, buf + at + 16, 2);
            if (reclen <= 19 || at + reclen > r) {
                return page_fail(pg, fd, H_EINVAL, NULL, 0);
            }
            const uint8_t *name = buf + at + 19;
            int64_t nl = 0;
            while (19 + nl < reclen && name[nl] != 0) {
                nl++;
            }
            if (19 + nl == reclen) {
                return page_fail(pg, fd, H_EINVAL, NULL, 0);
            }
            at += reclen;
            if ((nl == 1 && name[0] == '.') || (nl == 2 && name[0] == '.' && name[1] == '.')) {
                continue;
            }
            if (pg.names.len == limit) {
                pg.more = 1;
                (void)ergo_sys_close((int32_t)fd);
                return pg;
            }
            HostKStat st;
            int64_t se = ergo_sys_newfstatat((int32_t)fd, (const char *)name, &st, H_AT_SYMLINK_NOFOLLOW);
            if (se == -2) {
                pg.next = next;
                continue;
            }
            if (se < 0) {
                return page_fail(pg, fd, -se, name, nl);
            }
            page_put_name(&pg, name, nl);
            entry_fields(&st, page_fields(&pg));
            pg.next = next;
        }
    }
    (void)ergo_sys_close((int32_t)fd);
    return pg;
}

/* runtime/v1 FSResolve: Go's filepath.EvalSymlinks of path. */
ErgoHostResolved ergo_fs_resolve(const uint8_t *p, int64_t n) {
    ErgoHostResolved r;
    HBuf out = {NULL, 0, 0};
    int64_t e = eval_symlinks(&out, p, n);
    r.err = e;
    if (e == 0) {
        r.v = ergo_host_text(out.p, out.n);
        r.reason = no_text();
    } else {
        r.v = no_text();
        static const char many[] = "EvalSymlinks: too many links";
        r.reason = e < 0 ? ergo_host_text((const uint8_t *)many, (int64_t)(sizeof(many) - 1)) : no_text();
    }
    hb_free(&out);
    return r;
}

/* runtime/v1 FSReadlink: the target of the link at path as written (Go's
   os.Readlink); a failure's errno. */
ErgoHostResolved ergo_fs_readlink(const uint8_t *p, int64_t n) {
    ErgoHostResolved r;
    HBuf path = {NULL, 0, 0};
    HBuf out = {NULL, 0, 0};
    hb_put(&path, p, n);
    int64_t e = read_link(&path, &out);
    r.err = e < 0 ? -e : 0;
    r.v = e < 0 ? no_text() : ergo_host_text(out.p, out.n);
    r.reason = no_text();
    hb_free(&path);
    hb_free(&out);
    return r;
}

typedef struct ErgoHostDone {
    int64_t err;
    ErgoStr reason;
} ErgoHostDone;

/* runtime/v1 FSSymlink: a link at path whose target is target (Go's
   os.Symlink); 0 or the errno. */
ErgoHostDone ergo_fs_symlink(const uint8_t *tp, int64_t tn, const uint8_t *p, int64_t n) {
    char t[HOST_PATH_MAX];
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(tp, tn, t);
    if (e == 0) {
        e = ergo_host_cpath(p, n, c);
    }
    if (e == 0) {
        do {
            e = ergo_sys_symlinkat(t, H_AT_FDCWD, c);
        } while (e == -H_EINTR);
    }
    ErgoHostDone r;
    r.err = e < 0 ? -e : 0;
    r.reason = no_text();
    return r;
}

/* LockFile and UnlockFile (runtime/v1 FSLockFile, FSUnlockFile): an
   exclusive flock on the file at path, made 0666 less the umask when
   missing (a folder opened read-only), numbered from 1. Within the
   process the callers of one path take it in turn (Go's lockTurns): the
   native runtime runs one task at a time, so a path whose turn is held
   is never released during a wait, and the caller waits out wait and
   gets none, as Go's takeTurn does. A lock another open holds is taken
   through the gate path+".gate" when it is there or the caller may wait,
   each try at once and then after pauses of 1 ms doubling to 32 ms until
   the deadline (Go's flockFile, flockUntil). A held lock's entry lives
   outside the counted heap (its own mapping), so a lock held at exit is
   no rc leak: Go keeps the same entry in a process-global table
   (fileLocks.held), so the leak check and Go agree on what held at exit
   means. With one task, a held turn is never handed over during a wait
   (state.md Follow-ups: NB2-SCHEDULER parks it instead). */

typedef struct LockEntry {
    struct LockEntry *next;
    int64_t n;
    int64_t fd;
    int64_t size;
    int64_t len;
    uint8_t path[];
} LockEntry;

typedef struct ErgoHostLock {
    int64_t n;
    int64_t err;
    bool gate;
    ErgoStr reason;
} ErgoHostLock;

enum {
    H_LOCK_EX = 2,
    H_LOCK_NB = 4,
    H_LOCK_UN = 8,
#if defined(__APPLE__)
    H_EWOULDBLOCK = 35,
#else
    H_EWOULDBLOCK = 11,
#endif
    H_EISDIR = 21,
    H_O_RDWR = 02,
    H_O_CREAT = 0100,
    H_O_CLOEXEC = 02000000
};

static LockEntry *held_locks;
static int64_t lock_numbers;
/* Guards both, on every worker: tasks lock and unlock files at once. Never
   held across a sleep or a wait for a file's lock. */
static ErgoLock locks_mu = ERGO_LOCK_INIT;

typedef struct HTimespec {
    int64_t sec;
    int64_t nsec;
} HTimespec;

static int64_t mono_now(void) {
    HTimespec ts = {0, 0};
    (void)ergo_sys_clock_mono(&ts);
    return ts.sec * 1000000000 + ts.nsec;
}

static void sleep_for(int64_t ns) {
    if (ns <= 0) {
        return;
    }
    ergo_stdout_flush();
    HTimespec ts = {ns / 1000000000, ns % 1000000000};
    while (ergo_sys_nanosleep(&ts, &ts) == -H_EINTR) {
    }
}

static bool turn_held(const uint8_t *p, int64_t n) {
    bool held = false;
    ergo_lock(&locks_mu);
    for (LockEntry *l = held_locks; l != NULL && !held; l = l->next) {
        held = l->len == n && (n == 0 || __builtin_memcmp(l->path, p, (size_t)n) == 0);
    }
    ergo_unlock(&locks_mu);
    return held;
}

/* Go's openLockFile: a descriptor or a negated errno. */
static int64_t open_lock(const char *c) {
    int64_t fd;
    do {
        fd = ergo_sys_openat(H_AT_FDCWD, c, H_O_RDWR | H_O_CREAT | H_O_CLOEXEC, 0666);
    } while (fd == -H_EINTR);
    if (fd == -H_EISDIR) {
        fd = host_open(c, H_O_DIRECTORY);
    }
    return fd;
}

/* Go's tryFlock: 1 taken, 0 held elsewhere, else a negated errno. */
static int64_t try_flock(int64_t fd) {
    for (;;) {
        int64_t e = ergo_sys_flock((int32_t)fd, H_LOCK_EX | H_LOCK_NB);
        if (e == 0) {
            return 1;
        }
        if (e == -H_EINTR) {
            continue;
        }
        return e == -H_EWOULDBLOCK ? 0 : e;
    }
}

/* Go's flockUntil. */
static int64_t flock_until(int64_t fd, int64_t deadline) {
    int64_t pause = 1000000;
    for (;;) {
        int64_t got = try_flock(fd);
        if (got != 0) {
            return got;
        }
        int64_t left = deadline - mono_now();
        if (left <= 0) {
            return 0;
        }
        sleep_for(pause < left ? pause : left);
        pause = pause * 2 < 32000000 ? pause * 2 : 32000000;
    }
}

/* runtime/v1 FSLockFile: the lock's number, -1 for none; or a failure's
   errno and whether it was at the gate. */
ErgoHostLock ergo_fs_lock(const uint8_t *p, int64_t n, int64_t wait) {
    ErgoHostLock r;
    r.n = -1;
    r.err = 0;
    r.gate = false;
    r.reason = no_text();
    int64_t deadline = mono_now() + wait;
    /* A task on another worker may give the path back while this waits, as
       Go's turn does. */
    for (int64_t pause = 1000000; turn_held(p, n);) {
        int64_t left = deadline - mono_now();
        if (left <= 0) {
            return r;
        }
        sleep_for(pause < left ? pause : left);
        pause = pause * 2 < 32000000 ? pause * 2 : 32000000;
    }
    char c[HOST_PATH_MAX];
    int64_t e = ergo_host_cpath(p, n, c);
    int64_t fd = e < 0 ? e : open_lock(c);
    if (fd < 0) {
        r.err = -fd;
        return r;
    }
    HostKStat st;
    char g[HOST_PATH_MAX];
    int64_t ge = n + 5 >= HOST_PATH_MAX ? -H_ENAMETOOLONG : 0;
    if (ge == 0) {
        __builtin_memcpy(g, c, (size_t)n);
        __builtin_memcpy(g + n, ".gate", 6);
    }
    int64_t se = ge;
    if (se == 0) {
        do {
            se = ergo_sys_newfstatat(H_AT_FDCWD, g, &st, H_AT_SYMLINK_NOFOLLOW);
        } while (se == -H_EINTR);
    }
    if (se < 0) {
        int64_t got = try_flock(fd);
        if (got < 0) {
            (void)ergo_sys_close((int32_t)fd);
            r.err = -got;
            return r;
        }
        if (got == 1) {
            goto take;
        }
        if (mono_now() >= deadline) {
            (void)ergo_sys_close((int32_t)fd);
            return r;
        }
    }
    {
        int64_t gfd = ge < 0 ? ge : open_lock(g);
        if (gfd < 0) {
            (void)ergo_sys_close((int32_t)fd);
            r.err = -gfd;
            r.gate = true;
            return r;
        }
        int64_t got = flock_until(gfd, deadline);
        if (got != 1) {
            (void)ergo_sys_close((int32_t)gfd);
            (void)ergo_sys_close((int32_t)fd);
            if (got < 0) {
                r.err = -got;
                r.gate = true;
            }
            return r;
        }
        got = flock_until(fd, deadline);
        (void)ergo_sys_close((int32_t)gfd);
        if (got != 1) {
            (void)ergo_sys_close((int32_t)fd);
            if (got < 0) {
                r.err = -got;
            }
            return r;
        }
    }
take:;
    int64_t size = (int64_t)sizeof(LockEntry) + n;
    /* Mapped and unmapped under the lock: the kernel may give this worker
       the page another has just given back, and the lock orders the two. */
    ergo_lock(&locks_mu);
    LockEntry *l = (LockEntry *)ergo_sys_map_anon((size_t)size);
    if (l == NULL) {
        host_oom();
    }
    l->size = size;
    l->len = n;
    l->fd = fd;
    __builtin_memcpy(l->path, p, (size_t)n);
    l->n = ++lock_numbers;
    r.n = l->n;
    l->next = held_locks;
    held_locks = l;
    ergo_unlock(&locks_mu);
    return r;
}

/* runtime/v1 FSUnlockFile: close lock n's descriptor, which releases it,
   and free its path's turn; an unknown n does nothing. */
void ergo_fs_unlock(int64_t n) {
    ergo_lock(&locks_mu);
    LockEntry **at = &held_locks;
    while (*at != NULL && (*at)->n != n) {
        at = &(*at)->next;
    }
    LockEntry *l = *at;
    if (l != NULL) {
        *at = l->next;
        /* Under the lock: a path the list no longer holds is free. */
        (void)ergo_sys_close((int32_t)l->fd);
        (void)ergo_sys_unmap(l, (size_t)l->size);
    }
    ergo_unlock(&locks_mu);
}


/* fs.HostRoot (runtime/v1 HostRoot over Go's os.Root on Linux): a handle
   (the t row kind root) whose cell holds the root's directory descriptor
   and the name it was opened by. Every read below it walks the path as
   Go's doInRoot does (os/root_openat.go): a component at a time with
   openat O_NOFOLLOW from the root's descriptor, ".." restarting the walk
   from the root with the components it removes (Escapes when it would
   leave), a symbolic link's target spliced into the path and walked again
   (a target that starts "/" escapes), at most 8 links (ELOOP) and, past
   255 steps and 8 restarts together, ENAMETOOLONG. A failure is e: an
   errno; ROOT_ESCAPES for Escapes; -1 with the reason Go gives that is no
   errno ("empty path", "file already closed"). Close (the acquire row's
   release, fs.OpenRoot's caller's exit) closes the descriptor once and
   marks the cell closed: a read after it fails "file already closed", as
   Go's closed os.Root does; the cell's drop closes a descriptor no Close
   closed. */

typedef struct ErgoRoot {
    ErgoDropFn drop;
    int64_t fd;
    int64_t closed;
    ErgoStr name;
} ErgoRoot;

enum {
    ROOT_ESCAPES = -2,
    ROOT_EMPTY = -3,
    ROOT_CLOSED = -4,
    ROOT_NOT_DIR = -6,
    ROOT_LINK = -5,
    ROOT_MAX_LINKS = 8,
    ROOT_MAX_STEPS = 255,
    ROOT_MAX_RESTARTS = 8,
#if defined(__APPLE__)
    H_ELOOP = 62,
#else
    H_ELOOP = 40,
#endif
    H_EMLINK = 31,
    H_ENOTSUP = H_ENOTSUP_X,
#if defined(__APPLE__)
    H_O_NOFOLLOW = 0400000
#elif defined(__aarch64__)
    H_O_NOFOLLOW = 0100000
#elif defined(__x86_64__)
    H_O_NOFOLLOW = 0400000
#else
#error "ergo_fs: no O_NOFOLLOW for this target"
#endif
};

void ergo_root_drop_payload(void *h) {
    ErgoRoot *r = (ErgoRoot *)h;
    if (!r->closed && r->fd >= 0) {
        (void)ergo_sys_close((int32_t)r->fd);
    }
    ergo_rc_drop((void *)(uintptr_t)r->name.ptr, NULL);
}

static ErgoRoot *root_new(int64_t fd, ErgoStr name) {
    ErgoRoot *r = (ErgoRoot *)ergo_rc_alloc((uint64_t)sizeof(ErgoRoot), 0u, ERGO_RC_FLAG_SHARED);
    if (r == NULL) {
        host_oom();
    }
    r->drop = ergo_root_drop_payload;
    r->fd = fd;
    r->closed = fd < 0;
    r->name = name;
    return r;
}

/* The errno word a primitive gives for the walk's failure w: the errno,
   or -1 when Go's error is none (its text is root_reason's). */
static int64_t root_err(int64_t w) { return w < 0 ? -1 : w; }

/* Go's text of a failure w that is no errno: "empty path" (splitPathInRoot),
   "file already closed" (os.ErrClosed), "path escapes from parent"
   (errPathEscapes, which runtime/v1's rootErr reads as Escapes) and
   "not a directory" (newRoot's error of a root that is none); "" for an
   errno. */
static ErgoStr root_reason(int64_t w) {
    const char *t = w == ROOT_EMPTY ? "empty path" : w == ROOT_CLOSED ? "file already closed" : w == ROOT_ESCAPES ? "path escapes from parent" : w == ROOT_NOT_DIR ? "not a directory" : "";
    if (t[0] == 0) {
        return no_text();
    }
    int64_t n = 0;
    while (t[n] != 0) {
        n++;
    }
    return ergo_host_text((const uint8_t *)t, n);
}


/* A path's components (Go's []string parts): spans into a pool. Typical
   paths stay inside the inline stack buffers (zero heap allocations);
   paths past those limits spill transparently to the HBufs. */
enum { ROOT_PARTS_INLINE_POOL = 512, ROOT_PARTS_INLINE_SPANS = 32 };

typedef struct RootPart {
    int64_t off;
    int64_t len;
} RootPart;

typedef struct RootParts {
    HBuf pool;
    HBuf spans;
    uint8_t inline_pool[ROOT_PARTS_INLINE_POOL];
    RootPart inline_spans[ROOT_PARTS_INLINE_SPANS];
} RootParts;

static void parts_init(RootParts *ps) {
    ps->pool.p = NULL;
    ps->pool.n = 0;
    ps->pool.cap = 0;
    ps->spans.p = NULL;
    ps->spans.n = 0;
    ps->spans.cap = 0;
}

static const uint8_t *parts_pool_ptr(const RootParts *ps) {
    return ps->pool.p != NULL ? ps->pool.p : ps->inline_pool;
}

static int64_t parts_len(const RootParts *ps) { return ps->spans.n / (int64_t)sizeof(RootPart); }

static RootPart part_at(const RootParts *ps, int64_t i) {
    if (ps->spans.p == NULL) {
        return ps->inline_spans[i];
    }
    RootPart sp;
    __builtin_memcpy(&sp, ps->spans.p + i * (int64_t)sizeof(RootPart), sizeof sp);
    return sp;
}

static const uint8_t *part_bytes(const RootParts *ps, int64_t i) { return parts_pool_ptr(ps) + part_at(ps, i).off; }

static bool part_is(const RootParts *ps, int64_t i, const char *lit, int64_t n) {
    RootPart sp = part_at(ps, i);
    return sp.len == n && __builtin_memcmp(parts_pool_ptr(ps) + sp.off, lit, (size_t)n) == 0;
}

static void parts_add(RootParts *ps, const uint8_t *s, int64_t n) {
    RootPart sp = {ps->pool.n, n};
    if (ps->pool.p == NULL) {
        if (n <= ROOT_PARTS_INLINE_POOL - ps->pool.n) {
            if (n > 0) {
                __builtin_memcpy(ps->inline_pool + ps->pool.n, s, (size_t)n);
            }
            ps->pool.n += n;
        } else {
            int64_t old_n = ps->pool.n;
            ps->pool.n = 0;
            hb_reserve(&ps->pool, old_n + n);
            if (old_n > 0) {
                __builtin_memcpy(ps->pool.p, ps->inline_pool, (size_t)old_n);
            }
            if (n > 0) {
                __builtin_memcpy(ps->pool.p + old_n, s, (size_t)n);
            }
            ps->pool.n = old_n + n;
        }
    } else {
        hb_put(&ps->pool, s, n);
    }
    int64_t sp_sz = (int64_t)sizeof sp;
    if (ps->spans.p == NULL) {
        int64_t cnt = parts_len(ps);
        if (cnt < ROOT_PARTS_INLINE_SPANS) {
            ps->inline_spans[cnt] = sp;
            ps->spans.n += sp_sz;
        } else {
            int64_t old_n = ps->spans.n;
            ps->spans.n = 0;
            hb_reserve(&ps->spans, old_n + sp_sz);
            if (old_n > 0) {
                __builtin_memcpy(ps->spans.p, ps->inline_spans, (size_t)old_n);
            }
            __builtin_memcpy(ps->spans.p + old_n, &sp, (size_t)sp_sz);
            ps->spans.n = old_n + sp_sz;
        }
    } else {
        hb_put(&ps->spans, (const uint8_t *)&sp, sp_sz);
    }
}

static void parts_pop(RootParts *ps) { ps->spans.n -= (int64_t)sizeof(RootPart); }

static void parts_free(RootParts *ps) {
    hb_free(&ps->pool);
    hb_free(&ps->spans);
}

static void parts_move(RootParts *dst, RootParts *src) {
    parts_free(dst);
    dst->pool = src->pool;
    if (src->pool.p == NULL && src->pool.n > 0) {
        __builtin_memcpy(dst->inline_pool, src->inline_pool, (size_t)src->pool.n);
    }
    dst->spans = src->spans;
    if (src->spans.p == NULL && src->spans.n > 0) {
        __builtin_memcpy(dst->inline_spans, src->inline_spans, (size_t)src->spans.n);
    }
    parts_init(src);
}

/* Go's splitPathInRoot: s's components after prefix's first k, then
   from's components from j on; 0, ROOT_EMPTY or ROOT_ESCAPES. */
static int64_t split_in_root(const uint8_t *s, int64_t sn, const RootParts *from, int64_t k, int64_t j0, RootParts *out, bool *endsInSlash) {
    *endsInSlash = false;
    if (sn == 0) {
        return ROOT_EMPTY;
    }
    if (s[0] == '/') {
        return ROOT_ESCAPES;
    }
    for (int64_t x = 0; x < k; x++) {
        RootPart sp = part_at(from, x);
        parts_add(out, part_bytes(from, x), sp.len);
    }
    int64_t i = 0;
    int64_t j = 1;
    for (;;) {
        if (j < sn && s[j] != '/') {
            j++;
            continue;
        }
        parts_add(out, s + i, j - i);
        int64_t partEnd = j;
        while (j < sn && s[j] == '/') {
            j++;
        }
        if (j == sn) {
            if (sn > partEnd) {
                *endsInSlash = true;
            }
            break;
        }
        int64_t last = parts_len(out) - 1;
        if (part_is(out, last, ".", 1)) {
            parts_pop(out);
        }
        i = j;
    }
    int64_t suffix = from == NULL ? 0 : parts_len(from) - j0;
    if (suffix > 0 && parts_len(out) > 0 && part_is(out, parts_len(out) - 1, ".", 1)) {
        parts_pop(out);
    }
    for (int64_t x = j0; from != NULL && x < parts_len(from); x++) {
        RootPart sp = part_at(from, x);
        parts_add(out, part_bytes(from, x), sp.len);
    }
    return 0;
}

/* Component i as a C string in c: 0, or the errno Go's system call
   gives the name before the kernel sees it (EINVAL for a NUL in it,
   syscall.BytePtrFromString) or the kernel's for a name longer than a
   path (ENAMETOOLONG). */
static int64_t part_cstr(const RootParts *ps, int64_t i, char *c) {
    RootPart sp = part_at(ps, i);
    const uint8_t *b = part_bytes(ps, i);
    for (int64_t k = 0; k < sp.len; k++) {
        if (b[k] == 0) {
            return H_EINVAL;
        }
    }
    if (sp.len >= HOST_PATH_MAX) {
        return H_ENAMETOOLONG;
    }
    __builtin_memcpy(c, b, (size_t)sp.len);
    c[sp.len] = 0;
    return 0;
}

/* Go's checkSymlink: the target of the link name at dirfd into link and
   ROOT_LINK, or orig when it is no link. */

static int64_t check_symlink(int64_t dirfd, const char *name, int64_t orig, HBuf *link) {
    for (int64_t len = 128;; len *= 2) {
        link->n = 0;
        hb_reserve(link, len);
        int64_t r;
        do {
            r = ergo_sys_readlinkat((int32_t)dirfd, name, (char *)link->p, (size_t)len);
        } while (r == -H_EINTR);
        if (r < 0) {
            return orig;
        }
        if (r < len) {
            link->n = r;
            return ROOT_LINK;
        }
    }
}

/* The operation at the walk's last component: open it to read (ROOT_OPEN,
   rootOpenFileNolog's O_RDONLY), stat it (ROOT_STAT, rootStat) or open it
   as a root (ROOT_SUB, openRootInRoot: a link is followed, ENOTDIR is
   not one); or, never following a link there, lstat it (ROOT_LSTAT,
   rootStat with lstat), remove it (ROOT_REMOVE, removeat) or remove it
   and all below it (ROOT_REMOVE_ALL, removeAllFrom). */
enum { ROOT_OPEN = 0, ROOT_STAT = 1, ROOT_SUB = 2, ROOT_LSTAT = 3, ROOT_REMOVE = 4, ROOT_REMOVE_ALL = 5, ROOT_WRITE_NOFOLLOW = 6, ROOT_WRITE_FOLLOW = 7 };

typedef struct RootLast {
    int64_t fd;
    HostKStat st;
    int64_t parent;
    char name[HOST_PATH_MAX];
} RootLast;

enum { H_EPERM = 1, H_ENOENT = 2, H_EACCES = 13, ROOT_RM_BATCH = 1024, ROOT_DENTS = 8192 };

static int64_t root_open_dir(int64_t dirfd, const char *name, int64_t *fd, HBuf *link);

/* unlinkat(dirfd, name, flags): 0 or the errno. */
static int64_t root_unlinkat(int64_t dirfd, const char *name, int32_t flags) {
    int64_t e;
    do {
        e = ergo_sys_unlinkat((int32_t)dirfd, name, flags);
    } while (e == -H_EINTR);
    return -e;
}

/* Go's removeat (os/root_unix.go): unlink, else rmdir; of two failures
   rmdir's, unless it is ENOTDIR (unlink's is the real one then). */
static int64_t root_removeat(int64_t dirfd, const char *name) {
    int64_t e = root_unlinkat(dirfd, name, 0);
    if (e == 0) {
        return 0;
    }
    int64_t e1 = root_unlinkat(dirfd, name, W_AT_REMOVEDIR);
    if (e1 == 0) {
        return 0;
    }
    return e1 != H_ENOTDIR ? e1 : e;
}

/* Go's removeAllFrom (os/removeall_at.go): base below parent and all
   below it, every step relative to a descriptor and none following a
   link (a link is unlinked; a directory is opened O_NOFOLLOW), so nothing
   outside parent is touched. It reads the folder in batches of 1024
   names, removing each, and reopens it until a batch is short, as Go
   does; 0, or the first failure below, else rmdir's. */
static int64_t root_remove_all_from(int64_t parent, const char *base) {
    int64_t err = root_unlinkat(parent, base, 0);
    if (err == 0 || err == H_ENOENT) {
        return 0;
    }
    if (err != H_EISDIR && err != H_EPERM && err != H_EACCES) {
        return err;
    }
    int64_t uerr = err;
    int64_t below = 0;
    int64_t out = -1;
    HBuf link = {NULL, 0, 0};
    HBuf dents = {NULL, 0, 0};
    HBuf names = {NULL, 0, 0};
    hb_reserve(&dents, ROOT_DENTS);
    for (;;) {
        int64_t fd = -1;
        int64_t oe = root_open_dir(parent, base, &fd, &link);
        if (oe != 0) {
            if (oe == H_ENOENT) {
                out = 0;
            } else if (oe == H_ENOTDIR) {
                out = uerr;
            } else {
                below = oe == ROOT_LINK ? uerr : oe;
            }
            break;
        }
        int64_t at = 0, got = 0, size = 0;
        bool eof = false;
        for (;;) {
            names.n = 0;
            int64_t count = 0, rerr = 0;
            while (count < ROOT_RM_BATCH && !eof) {
                if (at >= got) {
                    int64_t r;
                    do {
                        r = ergo_sys_getdents64((int32_t)fd, dents.p, ROOT_DENTS);
                    } while (r == -H_EINTR);
                    if (r < 0) {
                        rerr = -r;
                        break;
                    }
                    if (r == 0) {
                        eof = true;
                        break;
                    }
                    at = 0;
                    got = r;
                }
                uint64_t ino;
                uint16_t reclen;
                __builtin_memcpy(&ino, dents.p + at, 8);
                __builtin_memcpy(&reclen, dents.p + at + 16, 2);
                const uint8_t *name = dents.p + at + 19;
                int64_t nl = 0;
                while (19 + nl < reclen && name[nl] != 0) {
                    nl++;
                }
                at += reclen;
                if (ino == 0 || (nl == 1 && name[0] == '.') || (nl == 2 && name[0] == '.' && name[1] == '.')) {
                    continue;
                }
                hb_put(&names, name, nl);
                hb_byte(&names, 0);
                count++;
            }
            if (rerr != 0) {
                out = rerr == H_ENOENT ? 0 : rerr;
                break;
            }
            size = count;
            int64_t failed = 0;
            for (int64_t i = 0; i < names.n;) {
                const char *nm = (const char *)names.p + i;
                int64_t e = root_remove_all_from(fd, nm);
                if (e != 0) {
                    failed++;
                    if (below == 0) {
                        below = e;
                    }
                }
                while (names.p[i] != 0) {
                    i++;
                }
                i++;
            }
            if (failed != ROOT_RM_BATCH) {
                break;
            }
        }
        (void)ergo_sys_close((int32_t)fd);
        if (out >= 0 || size < ROOT_RM_BATCH) {
            break;
        }
    }
    hb_free(&link);
    hb_free(&dents);
    hb_free(&names);
    if (out >= 0) {
        return out;
    }
    int64_t ue = root_unlinkat(parent, base, W_AT_REMOVEDIR);
    if (ue == 0 || ue == H_ENOENT) {
        return 0;
    }
    return below != 0 ? below : ue;
}

static int64_t root_last(int op, int64_t dirfd, const char *name, RootLast *out, HBuf *link) {
    if (op == ROOT_LSTAT) {
        int64_t e;
        do {
            e = ergo_sys_newfstatat((int32_t)dirfd, name, &out->st, H_AT_SYMLINK_NOFOLLOW);
        } while (e == -H_EINTR);
        return e < 0 ? -e : 0;
    }
    if (op == ROOT_REMOVE) {
        return root_removeat(dirfd, name);
    }
    if (op == ROOT_REMOVE_ALL) {
        return root_remove_all_from(dirfd, name);
    }
    if (op == ROOT_STAT) {
        int64_t e;
        do {
            e = ergo_sys_newfstatat((int32_t)dirfd, name, &out->st, H_AT_SYMLINK_NOFOLLOW);
        } while (e == -H_EINTR);
        if (e < 0) {
            return -e;
        }
        if ((out->st.mode & H_S_IFMT) == H_S_IFLNK) {
            return check_symlink(dirfd, name, H_ELOOP, link);
        }
        return 0;
    }
    int64_t fd;
    do {
        fd = ergo_sys_openat((int32_t)dirfd, name, H_O_NOFOLLOW | H_O_RDONLY_CLOEXEC, 0);
    } while (fd == -H_EINTR);
    if (fd < 0) {
        int64_t e = -fd;
        if (e == H_ELOOP || e == H_EMLINK || (op == ROOT_OPEN && e == H_ENOTDIR)) {
            return check_symlink(dirfd, name, e, link);
        }
        return e;
    }
    out->fd = fd;
    return 0;
}

/* Go's rootOpenDir: a directory component below dirfd. */
static int64_t root_open_dir(int64_t dirfd, const char *name, int64_t *fd, HBuf *link) {
    int64_t r;
    do {
        r = ergo_sys_openat((int32_t)dirfd, name, H_O_NOFOLLOW | H_O_RDONLY_CLOEXEC | H_O_DIRECTORY, 0);
    } while (r == -H_EINTR);
    if (r >= 0) {
        *fd = r;
        return 0;
    }
    int64_t e = -r;
    if (e == H_ELOOP || e == H_EMLINK || e == H_ENOTDIR) {
        return check_symlink(dirfd, name, e, link);
    }
    if (e == H_ENOTSUP) {
        return H_ENOTDIR;
    }
    return e;
}

/* Go's doInRoot of path below the root r, with op at its last component:
   0 and out, or the failure. */
static int64_t root_walk(ErgoRoot *r, const uint8_t *p, int64_t n, int op, RootLast *out) {
    out->fd = -1;
    out->parent = -1;
    out->name[0] = 0;
    if (r->closed) {
        return ROOT_CLOSED;
    }
    RootParts parts;
    parts_init(&parts);
    bool endsInSlash = false;
    int64_t err = split_in_root(p, n, NULL, 0, 0, &parts, &endsInSlash);
    if (err != 0) {
        parts_free(&parts);
        return err;
    }
    HBuf link = {NULL, 0, 0};
    int64_t rootfd = r->fd;
    int64_t dirfd = rootfd;
    int64_t i = 0, steps = 0, restarts = 0, symlinks = 0;
    char c[HOST_PATH_MAX];
    for (;;) {
        steps++;
        if (steps > ROOT_MAX_STEPS && restarts > ROOT_MAX_RESTARTS) {
            err = H_ENAMETOOLONG;
            break;
        }
        int64_t np = parts_len(&parts);
        if (part_is(&parts, i, "..", 2)) {
            restarts++;
            int64_t end = i + 1;
            while (end < np && part_is(&parts, end, "..", 2)) {
                end++;
            }
            int64_t count = end - i;
            if (count > i) {
                err = ROOT_ESCAPES;
                break;
            }
            RootParts next;
            parts_init(&next);
            for (int64_t x = 0; x < np; x++) {
                if (x < i - count || x >= end) {
                    parts_add(&next, part_bytes(&parts, x), part_at(&parts, x).len);
                }
            }
            if (parts_len(&next) == 0) {
                parts_add(&next, (const uint8_t *)".", 1);
            }
            parts_move(&parts, &next);
            i = 0;
            if (dirfd != rootfd) {
                (void)ergo_sys_close((int32_t)dirfd);
            }
            dirfd = rootfd;
            continue;
        }
        err = part_cstr(&parts, i, c);
        if (err != 0) {
            break;
        }
        if (i == np - 1) {
            err = 0;
            if (endsInSlash) {
                HostKStat st;
                int64_t e;
                do {
                    e = ergo_sys_newfstatat((int32_t)dirfd, c, &st, H_AT_SYMLINK_NOFOLLOW);
                } while (e == -H_EINTR);
                if (e < 0) {
                    err = -e;
                    break;
                }
                uint32_t t = st.mode & H_S_IFMT;
                if (t == H_S_IFLNK) {
                    err = check_symlink(dirfd, c, H_ENOTDIR, &link);
                } else if (t != H_S_IFDIR) {
                    err = H_ENOTDIR;
                    break;
                }
            }
            if (err == 0) {
                if (op == ROOT_WRITE_NOFOLLOW) {
                    out->parent = dirfd;
                    int64_t nl = w_len(c);
                    __builtin_memcpy(out->name, c, (size_t)nl + 1);
                    err = 0;
                } else if (op == ROOT_WRITE_FOLLOW) {
                    HostKStat st;
                    int64_t le;
                    do {
                        le = ergo_sys_newfstatat((int32_t)dirfd, c, &st, H_AT_SYMLINK_NOFOLLOW);
                    } while (le == -H_EINTR);
                    if (le < 0) {
                        if (-le == H_ENOENT) {
                            out->parent = dirfd;
                            int64_t nl = w_len(c);
                            __builtin_memcpy(out->name, c, (size_t)nl + 1);
                            err = 0;
                        } else {
                            err = -le;
                        }
                    } else if ((st.mode & H_S_IFMT) == H_S_IFLNK) {
                        err = check_symlink(dirfd, c, H_ELOOP, &link);
                    } else {
                        out->parent = dirfd;
                        int64_t nl = w_len(c);
                        __builtin_memcpy(out->name, c, (size_t)nl + 1);
                        err = 0;
                    }
                } else {
                    err = root_last(op, dirfd, c, out, &link);
                }
                if (err == 0) {
                    break;
                }
            }
        } else {
            int64_t fd = -1;
            err = root_open_dir(dirfd, c, &fd, &link);
            if (err == 0) {
                if (dirfd != rootfd) {
                    (void)ergo_sys_close((int32_t)dirfd);
                }
                dirfd = fd;
            }
        }
        if (err == 0) {
            i++;
            continue;
        }
        if (err != ROOT_LINK) {
            break;
        }
        if (++symlinks > ROOT_MAX_LINKS) {
            err = H_ELOOP;
            break;
        }
        bool lastPart = i == np - 1;
        bool newEnds = false;
        RootParts next;
        parts_init(&next);
        err = split_in_root(link.p, link.n, &parts, i, i + 1, &next, &newEnds);
        if (err != 0) {
            parts_free(&next);
            break;
        }
        if (lastPart && newEnds) {
            endsInSlash = true;
        }
        bool same = parts_len(&next) >= i;
        for (int64_t x = 0; same && x < i; x++) {
            RootPart a = part_at(&parts, x);
            RootPart b = part_at(&next, x);
            same = a.len == b.len && __builtin_memcmp(part_bytes(&parts, x), part_bytes(&next, x), (size_t)a.len) == 0;
        }
        if (!same) {
            i = 0;
            if (dirfd != rootfd) {
                (void)ergo_sys_close((int32_t)dirfd);
            }
            dirfd = rootfd;
        }
        parts_move(&parts, &next);
    }
    if (out->parent < 0 && dirfd != rootfd) {
        (void)ergo_sys_close((int32_t)dirfd);
    }
    parts_free(&parts);
    hb_free(&link);
    return err;
}

/* FSHostOpenRoot's results: the root (a closed cell when it failed), the
   failure's errno word and its text. */
typedef struct ErgoRootOpen {
    void *h;
    int64_t err;
    ErgoStr reason;
} ErgoRootOpen;

typedef struct ErgoRootText {
    ErgoStr v;
    int64_t err;
    ErgoStr reason;
} ErgoRootText;

typedef struct ErgoRootNames {
    ErgoSlice v;
    int64_t err;
    ErgoStr reason;
} ErgoRootNames;

typedef struct ErgoRootStat {
    int64_t size;
    int64_t mode;
    int64_t err;
    ErgoStr reason;
} ErgoRootStat;

/* Go's os.OpenRoot(dir): open(dir, O_CLOEXEC), and a descriptor that is no
   directory is closed and refused "not a directory" (newRoot). */
ErgoRootOpen ergo_root_open(const uint8_t *p, int64_t n) {
    ErgoRootOpen r;
    char c[HOST_PATH_MAX];
    int64_t w = 0;
    int64_t fd = ergo_host_cpath(p, n, c);
    if (fd == 0) {
        do {
            fd = ergo_sys_openat(H_AT_FDCWD, c, H_O_RDONLY_CLOEXEC, 0);
        } while (fd == -H_EINTR);
    }
    if (fd < 0) {
        w = -fd;
    } else {
        HostKStat st;
        if (ergo_sys_fstat((int32_t)fd, &st) == 0 && (st.mode & H_S_IFMT) != H_S_IFDIR) {
            (void)ergo_sys_close((int32_t)fd);
            w = ROOT_NOT_DIR;
        }
    }
    r.h = root_new(w == 0 ? fd : -1, w == 0 ? ergo_host_text(p, n) : no_text());
    r.err = root_err(w);
    r.reason = root_reason(w);
    return r;
}

/* Go's Root.OpenRoot(path) below the root h: the folder the walk reaches,
   named by Go's joinPath of h's name and path, refused "not a directory"
   when it is none (newRoot). */
ErgoRootOpen ergo_root_open_root(void *h, const uint8_t *p, int64_t n) {
    ErgoRoot *parent = (ErgoRoot *)h;
    RootLast last = {-1, {0}, -1, ""};
    int64_t w = root_walk(parent, p, n, ROOT_SUB, &last);
    if (w == 0) {
        HostKStat st;
        if (ergo_sys_fstat((int32_t)last.fd, &st) == 0 && (st.mode & H_S_IFMT) != H_S_IFDIR) {
            (void)ergo_sys_close((int32_t)last.fd);
            w = ROOT_NOT_DIR;
        }
    }
    ErgoRootOpen r;
    if (w != 0) {
        r.h = root_new(-1, no_text());
    } else {
        HBuf name = {NULL, 0, 0};
        hb_put(&name, parent->name.ptr, parent->name.len);
        if (name.n == 0 || name.p[name.n - 1] != '/') {
            hb_byte(&name, '/');
        }
        hb_put(&name, p, n);
        r.h = root_new(last.fd, ergo_host_text(name.p, name.n));
        hb_free(&name);
    }
    r.err = root_err(w);
    r.reason = root_reason(w);
    return r;
}

/* Close (the acquire row's release): the descriptor closes once; every
   later read of the root fails "file already closed". */
void ergo_root_close(void *h) {
    ErgoRoot *r = (ErgoRoot *)h;
    if (!r->closed) {
        (void)ergo_sys_close((int32_t)r->fd);
    }
    r->closed = 1;
}

/* Name: the directory the root was opened at (os.Root.Name), closed or not. */
ErgoStr ergo_root_name(void *h) {
    ErgoRoot *r = (ErgoRoot *)h;
    return ergo_host_text(r->name.ptr, r->name.len);
}

/* ReadFile: the file at path below the root, read as Go's os.ReadFile
   reads it (Root.ReadFile: Root.Open, then its descriptor's whole text). */
ErgoRootText ergo_root_read_file(void *h, const uint8_t *p, int64_t n) {
    RootLast last = {-1, {0}, -1, ""};
    int64_t w = root_walk((ErgoRoot *)h, p, n, ROOT_OPEN, &last);
    ErgoRootText r;
    if (w != 0) {
        r.v = no_text();
        r.err = root_err(w);
        r.reason = root_reason(w);
        return r;
    }
    ErgoHostText t = read_fd_text(last.fd);
    r.v = t.v;
    r.err = t.err;
    r.reason = no_text();
    return r;
}

/* ReadDir: the names of the folder at path below the root (Root.Open,
   then (*File).ReadDir), sorted. */
ErgoRootNames ergo_root_read_dir(void *h, const uint8_t *p, int64_t n) {
    RootLast last = {-1, {0}, -1, ""};
    int64_t w = root_walk((ErgoRoot *)h, p, n, ROOT_OPEN, &last);
    ErgoRootNames r;
    ErgoHostNames t = w != 0 ? names_fail(root_err(w)) : read_dir_fd(last.fd);
    r.v = t.v;
    r.err = t.err;
    r.reason = root_reason(w);
    return r;
}

/* Remove: the file, link or empty folder at path below the root, a link
   that is its last element removed, never followed (Root.Remove). */
ErgoHostDone ergo_root_remove(void *h, const uint8_t *p, int64_t n) {
    RootLast last = {-1, {0}, -1, ""};
    int64_t w = root_walk((ErgoRoot *)h, p, n, ROOT_REMOVE, &last);
    ErgoHostDone r;
    r.err = root_err(w);
    r.reason = root_reason(w);
    return r;
}

/* RemoveAll (Go's rootRemoveAll): final "/"s dropped, a path that is or
   ends in "." EINVAL, then the walk to path's last element and
   removeAllFrom there; nothing at path (ENOENT anywhere) is no failure. */
ErgoHostDone ergo_root_remove_all(void *h, const uint8_t *p, int64_t n) {
    while (n > 0 && p[n - 1] == '/') {
        n--;
    }
    int64_t w;
    if ((n == 1 && p[0] == '.') || (n >= 2 && p[n - 1] == '.' && p[n - 2] == '/')) {
        w = H_EINVAL;
    } else {
        RootLast last = {-1, {0}, -1, ""};
        w = root_walk((ErgoRoot *)h, p, n, ROOT_REMOVE_ALL, &last);
        if (w == H_ENOENT) {
            w = 0;
        }
    }
    ErgoHostDone r;
    r.err = root_err(w);
    r.reason = root_reason(w);
    return r;
}

/* Stat: the size and mode of the file at path below the root, links
   followed (Root.Stat); with follow false a link that is the last element
   is described itself (Root.Lstat). */
ErgoRootStat ergo_root_stat(void *h, const uint8_t *p, int64_t n, bool follow) {
    RootLast last = {-1, {0}, -1, ""};
    int64_t w = root_walk((ErgoRoot *)h, p, n, follow ? ROOT_STAT : ROOT_LSTAT, &last);
    ErgoRootStat r;
    r.size = w == 0 ? last.st.size : 0;
    r.mode = w == 0 ? (int64_t)last.st.mode : 0;
    r.err = root_err(w);
    r.reason = root_reason(w);
    return r;
}

/* fs.RootDurable: the confined write and durability primitives. Each
   path is resolved by root_walk below the open root descriptor with
   O_NOFOLLOW and never above it; CreateNew, OpenExisting, WriteNewFile
   and Rename never follow a link at the last element, while OpenAppend,
   WriteDurable, WriteDurableMode, SyncFile and SyncDir follow in-root
   links. A path that leaves the root is Escapes ("path escapes from
   parent"). WriteDurable and WriteNewFile sync the already-open parent
   directory descriptor for the directory entry's durability. */

static void root_last_reset(RootLast *last) {
    last->fd = -1;
    last->parent = -1;
    last->name[0] = 0;
}

/* Closes the walk's temporary parent descriptor, keeping the root's own. */
static void root_last_free(ErgoRoot *r, RootLast *last) {
    if (last->parent >= 0 && last->parent != r->fd) {
        (void)ergo_sys_close((int32_t)last->parent);
    }
    last->parent = -1;
}

/* Resolves path p to its parent descriptor and last component name. */
static int64_t root_write_walk(ErgoRoot *r, const uint8_t *p, int64_t n, bool follow, RootLast *last) {
    root_last_reset(last);
    int64_t w = root_walk(r, p, n, follow ? ROOT_WRITE_FOLLOW : ROOT_WRITE_NOFOLLOW, last);
    if (w != 0) {
        return w;
    }
    return 0;
}

static int64_t root_fchmod(int32_t fd, uint32_t mode) {
    int64_t e;
    do {
        e = ergo_sys_fchmod(fd, mode);
    } while (e == -H_EINTR);
    return e;
}

static int64_t root_unlink_name(int64_t dirfd, const char *name) {
    int64_t e;
    do {
        e = ergo_sys_unlinkat((int32_t)dirfd, name, 0);
    } while (e == -H_EINTR);
    return e;
}

/* A new sibling beside name in dirfd named name.tmpN for a random uint32
   N, opened O_WRONLY|O_CREAT|O_EXCL with mode; the name is left in tmp. */
static int64_t root_sibling(int64_t dirfd, const char *name, uint32_t mode, char tmp[HOST_PATH_MAX]) {
    int64_t nl = w_len(name);
    for (int i = 0;; i++) {
        uint32_t r = 0;
        while (ergo_sys_getrandom(&r, sizeof r, 0u) != (int64_t)sizeof r) {
        }
        char dig[12];
        int d = 0;
        do {
            dig[d++] = (char)('0' + r % 10u);
            r /= 10u;
        } while (r != 0u);
        if (nl + 4 + d >= HOST_PATH_MAX) {
            return -H_ENAMETOOLONG;
        }
        __builtin_memcpy(tmp, name, (size_t)nl);
        tmp[nl] = '.';
        tmp[nl + 1] = 't';
        tmp[nl + 2] = 'm';
        tmp[nl + 3] = 'p';
        for (int k = 0; k < d; k++) {
            tmp[nl + 4 + k] = dig[d - 1 - k];
        }
        tmp[nl + 4 + d] = 0;
        int64_t fd = w_open_at(dirfd, tmp, W_O_WRONLY | W_O_CREAT | W_O_EXCL, mode);
        if (fd == -W_EEXIST && i < 100) {
            continue;
        }
        return fd;
    }
}

static int64_t root_write_create_new(ErgoRoot *r, const uint8_t *p, int64_t n, int64_t perm, int64_t *slot_out) {
    RootLast last;
    int64_t w = root_write_walk(r, p, n, false, &last);
    if (w != 0) {
        return w;
    }
    int64_t id = file_slot_reserve();
    if (id < 0) {
        root_last_free(r, &last);
        return W_EMFILE;
    }
    uint32_t mode = (uint32_t)perm & 0777u;
    int64_t fd = w_open_at(last.parent, last.name, W_O_WRONLY | W_O_CREAT | W_O_EXCL, mode);
    if (fd < 0) {
        file_slot_cancel(id);
        root_last_free(r, &last);
        return -fd;
    }
    int64_t e = root_fchmod((int32_t)fd, mode);
    if (e != 0) {
        (void)ergo_sys_close((int32_t)fd);
        (void)root_unlink_name(last.parent, last.name);
        file_slot_cancel(id);
        root_last_free(r, &last);
        return -e;
    }
    file_slot_bind(id, fd);
    root_last_free(r, &last);
    *slot_out = id;
    return 0;
}

static int64_t root_write_open_existing(ErgoRoot *r, const uint8_t *p, int64_t n, int64_t *slot_out) {
    RootLast last;
    int64_t w = root_write_walk(r, p, n, false, &last);
    if (w != 0) {
        return w;
    }
    int64_t id = file_slot_reserve();
    if (id < 0) {
        root_last_free(r, &last);
        return W_EMFILE;
    }
    int64_t fd = w_open_at(last.parent, last.name, W_O_WRONLY | W_O_TRUNC | W_O_NOFOLLOW, 0);
    if (fd < 0) {
        file_slot_cancel(id);
        root_last_free(r, &last);
        return -fd;
    }
    file_slot_bind(id, fd);
    root_last_free(r, &last);
    *slot_out = id;
    return 0;
}

static int64_t root_write_open_append(ErgoRoot *r, const uint8_t *p, int64_t n, int64_t perm, int64_t *slot_out) {
    int64_t id = file_slot_reserve();
    if (id < 0) {
        return W_EMFILE;
    }
    uint32_t mode = (uint32_t)perm & 0777u;
    int64_t result = 0;
    for (;;) {
        RootLast last;
        int64_t w = root_write_walk(r, p, n, true, &last);
        if (w != 0) {
            result = w;
            break;
        }
        int64_t fd = w_open_at(last.parent, last.name, W_O_WRONLY | W_O_APPEND | W_O_NOFOLLOW, 0);
        if (fd >= 0) {
            file_slot_bind(id, fd);
            root_last_free(r, &last);
            *slot_out = id;
            return 0;
        }
        int64_t fe = -fd;
        if (fe == H_ELOOP || fe == H_EMLINK) {
            root_last_free(r, &last);
            continue;
        }
        if (fe != W_ENOENT) {
            root_last_free(r, &last);
            result = fe;
            break;
        }
        fd = w_open_at(last.parent, last.name, W_O_WRONLY | W_O_APPEND | W_O_CREAT | W_O_EXCL, mode);
        if (fd >= 0) {
            int64_t e = root_fchmod((int32_t)fd, mode);
            if (e != 0) {
                (void)ergo_sys_close((int32_t)fd);
                (void)root_unlink_name(last.parent, last.name);
                root_last_free(r, &last);
                result = -e;
                break;
            }
            file_slot_bind(id, fd);
            root_last_free(r, &last);
            *slot_out = id;
            return 0;
        }
        int64_t ce = -fd;
        root_last_free(r, &last);
        if (ce == W_EEXIST || ce == H_ELOOP || ce == H_EMLINK) {
            continue;
        }
        result = ce;
        break;
    }
    file_slot_cancel(id);
    return result;
}

static int64_t root_write_durable(ErgoRoot *r, const uint8_t *p, int64_t n, const uint8_t *t, int64_t tn, int64_t perm, bool exact) {
    RootLast last;
    int64_t w = root_write_walk(r, p, n, true, &last);
    if (w != 0) {
        return w;
    }
    uint32_t mode = (uint32_t)perm & 0777u;
    int keep = exact;
    HostKStat st;
    int64_t e;
    do {
        e = ergo_sys_newfstatat((int32_t)last.parent, last.name, &st, H_AT_SYMLINK_NOFOLLOW);
    } while (e == -H_EINTR);
    if (e == 0) {
        if ((st.mode & H_S_IFMT) == H_S_IFDIR) {
            root_last_free(r, &last);
            return W_EISDIR;
        }
        if (!exact) {
            mode = st.mode & 0777u;
            keep = 1;
        }
    } else if (e != -W_ENOENT) {
        root_last_free(r, &last);
        return -e;
    }
    char tmp[HOST_PATH_MAX];
    int64_t fd = root_sibling(last.parent, last.name, exact ? mode : 0666u, tmp);
    if (fd < 0) {
        root_last_free(r, &last);
        return -fd;
    }
    e = 0;
    if (exact) {
        e = root_fchmod((int32_t)fd, mode);
    }
    if (e == 0) {
        e = w_write_all((int32_t)fd, t, tn);
        if (e == 0) {
            do {
                e = ergo_sys_fsync((int32_t)fd);
            } while (e == -H_EINTR);
        }
        if (e == 0 && keep && !exact) {
            e = root_fchmod((int32_t)fd, mode);
        }
    }
    if (e == 0) {
        int64_t ce = ergo_sys_close((int32_t)fd);
        if (ce != 0) {
            e = ce;
        }
    } else {
        (void)ergo_sys_close((int32_t)fd);
    }
    if (e == 0) {
        do {
            e = ergo_sys_renameat2((int32_t)last.parent, tmp, (int32_t)last.parent, last.name, 0u);
        } while (e == -H_EINTR);
    }
    if (e != 0) {
        (void)root_unlink_name(last.parent, tmp);
        root_last_free(r, &last);
        return -e;
    }
    do {
        e = ergo_sys_fsync((int32_t)last.parent);
    } while (e == -H_EINTR);
    root_last_free(r, &last);
    return e < 0 ? -e : 0;
}

static int64_t root_write_new_file(ErgoRoot *r, const uint8_t *p, int64_t n, const uint8_t *t, int64_t tn, int64_t perm) {
    RootLast last;
    int64_t w = root_write_walk(r, p, n, false, &last);
    if (w != 0) {
        return w;
    }
    uint32_t mode = (uint32_t)perm & 0777u;
    int64_t fd = w_open_at(last.parent, last.name, W_O_WRONLY | W_O_CREAT | W_O_EXCL, mode);
    if (fd < 0) {
        root_last_free(r, &last);
        return -fd;
    }
    int64_t e = root_fchmod((int32_t)fd, mode);
    if (e == 0) {
        e = w_write_all((int32_t)fd, t, tn);
    }
    if (e == 0) {
        do {
            e = ergo_sys_fsync((int32_t)fd);
        } while (e == -H_EINTR);
    }
    if (e == 0) {
        int64_t ce = ergo_sys_close((int32_t)fd);
        if (ce != 0) {
            e = ce;
        }
    } else {
        (void)ergo_sys_close((int32_t)fd);
    }
    if (e != 0) {
        (void)root_unlink_name(last.parent, last.name);
        root_last_free(r, &last);
        return -e;
    }
    do {
        e = ergo_sys_fsync((int32_t)last.parent);
    } while (e == -H_EINTR);
    root_last_free(r, &last);
    return e < 0 ? -e : 0;
}

static int64_t root_sync_file(ErgoRoot *r, const uint8_t *p, int64_t n) {
    for (;;) {
        RootLast last;
        int64_t w = root_write_walk(r, p, n, true, &last);
        if (w != 0) {
            return w;
        }
        int64_t fd = w_open_at(last.parent, last.name, W_O_NOFOLLOW, 0);
        if (fd < 0) {
            int64_t fe = -fd;
            root_last_free(r, &last);
            if (fe == H_ELOOP || fe == H_EMLINK) {
                continue;
            }
            return fe;
        }
        HostKStat st;
        int64_t e;
        do {
            e = ergo_sys_fstat((int32_t)fd, &st);
        } while (e == -H_EINTR);
        if (e == 0 && (st.mode & H_S_IFMT) == H_S_IFDIR) {
            e = -W_EISDIR;
        }
        if (e == 0) {
            do {
                e = ergo_sys_fsync((int32_t)fd);
            } while (e == -H_EINTR);
        }
        int64_t ce = ergo_sys_close((int32_t)fd);
        if (e == 0) {
            e = ce;
        }
        root_last_free(r, &last);
        return e < 0 ? -e : 0;
    }
}

static int64_t root_sync_dir(ErgoRoot *r, const uint8_t *p, int64_t n) {
    for (;;) {
        RootLast last;
        int64_t w = root_write_walk(r, p, n, true, &last);
        if (w != 0) {
            return w;
        }
        int64_t fd = w_open_at(last.parent, last.name, W_O_NOFOLLOW | H_O_DIRECTORY, 0);
        if (fd < 0) {
            int64_t fe = -fd;
            root_last_free(r, &last);
            if (fe == H_ELOOP || fe == H_EMLINK) {
                continue;
            }
            return fe;
        }
        int64_t e;
        do {
            e = ergo_sys_fsync((int32_t)fd);
        } while (e == -H_EINTR);
        int64_t ce = ergo_sys_close((int32_t)fd);
        if (e == 0) {
            e = ce;
        }
        root_last_free(r, &last);
        return e < 0 ? -e : 0;
    }
}

static int64_t root_write_rename(ErgoRoot *r, const uint8_t *p, int64_t n, const uint8_t *q, int64_t m) {
    RootLast a, b;
    int64_t w = root_write_walk(r, p, n, false, &a);
    int64_t e = 0;
    if (w == 0) {
        w = root_write_walk(r, q, m, false, &b);
        if (w == 0) {
            do {
                e = ergo_sys_renameat2((int32_t)a.parent, a.name, (int32_t)b.parent, b.name, 0u);
            } while (e == -H_EINTR);
        }
        root_last_free(r, &b);
    }
    root_last_free(r, &a);
    if (w != 0) {
        return w;
    }
    return e < 0 ? -e : 0;
}

typedef struct ErgoRootWriteRes {
    int64_t slot;
    int64_t err;
    ErgoStr reason;
} ErgoRootWriteRes;

static ErgoRootWriteRes root_write_result(int64_t w, int64_t slot) {
    ErgoRootWriteRes res;
    res.slot = w == 0 ? slot : -1;
    res.err = root_err(w);
    res.reason = root_reason(w);
    return res;
}

/* runtime/v1 FSHostRootWrite: the RootDurable primitives. how 0 CreateNew,
   1 OpenExisting, 2 OpenAppend (each in the shared File slot table), 3
   WriteDurable, 4 WriteDurableMode, 5 WriteNewFile, 6 SyncFile, 7 SyncDir
   ("." syncs the root descriptor itself) and 8 Rename. Answers the slot, an
   errno (-1 with reason when no errno) and the reason text. */
ErgoRootWriteRes ergo_root_write(void *h, const uint8_t *p, int64_t n, const uint8_t *q, int64_t m, int64_t perm, int64_t how) {
    ErgoRoot *r = (ErgoRoot *)h;
    int64_t slot = -1;
    int64_t w = 0;
    if (how == 0) {
        w = root_write_create_new(r, p, n, perm, &slot);
    } else if (how == 1) {
        w = root_write_open_existing(r, p, n, &slot);
    } else if (how == 2) {
        w = root_write_open_append(r, p, n, perm, &slot);
    } else if (how == 3) {
        w = root_write_durable(r, p, n, q, m, 0, false);
    } else if (how == 4) {
        w = root_write_durable(r, p, n, q, m, perm, true);
    } else if (how == 5) {
        w = root_write_new_file(r, p, n, q, m, perm);
    } else if (how == 6) {
        w = root_sync_file(r, p, n);
    } else if (how == 7) {
        if (n == 1 && p[0] == '.') {
            if (r->closed) {
                w = ROOT_CLOSED;
            } else {
                int64_t e;
                do {
                    e = ergo_sys_fsync((int32_t)r->fd);
                } while (e == -H_EINTR);
                w = e < 0 ? -e : 0;
            }
        } else {
            w = root_sync_dir(r, p, n);
        }
    } else if (how == 8) {
        w = root_write_rename(r, p, n, q, m);
    } else {
        w = H_EINVAL;
    }
    return root_write_result(w, slot);
}
