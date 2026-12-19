/* ergo_sys_fs_darwin.c: ergo_sys_fs.c's interface (the system calls the
   host externs read and write files, directories, links and the working
   directory by) over libSystem, for macOS. macOS has no stable
   system-call numbers a program may make, so each wrapper is the C
   library call of the same name, its failure the negated errno.

   ergo_fs.c and ergo_os.c pass the Linux words (AT_FDCWD -100,
   AT_SYMLINK_NOFOLLOW 0x100, AT_REMOVEDIR 0x200, the asm-generic O_*
   flags, RENAME_EXCHANGE) and read the Linux arm64 struct stat and
   getdents64 records; this file translates both ways at the one seam,
   as ergo_sys_darwin.c does for open(2). On any other target this file
   is empty, so a build may list it beside ergo_sys_fs.c. */
#if defined(__APPLE__)
#include "ergo_rt.h"

#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/clonefile.h>
#include <sys/file.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <sys/param.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

int64_t ergo_sys_openat(int32_t dirfd, const char *path, int32_t flags, uint32_t mode);
int64_t ergo_sys_newfstatat(int32_t dirfd, const char *path, void *st, int32_t flags);
int64_t ergo_sys_fstat(int32_t fd, void *st);
int64_t ergo_sys_getdents64(int32_t fd, void *buf, size_t n);
int64_t ergo_sys_readlinkat(int32_t dirfd, const char *path, char *buf, size_t n);
int64_t ergo_sys_getcwd(char *buf, size_t n);
int64_t ergo_sys_mkdirat(int32_t dirfd, const char *path, uint32_t mode);
int64_t ergo_sys_unlinkat(int32_t dirfd, const char *path, int32_t flags);
int64_t ergo_sys_renameat2(int32_t olddirfd, const char *oldpath, int32_t newdirfd, const char *newpath, uint32_t flags);
int64_t ergo_sys_fchmodat(int32_t dirfd, const char *path, uint32_t mode);
int64_t ergo_sys_fchmod(int32_t fd, uint32_t mode);
int64_t ergo_sys_fsync(int32_t fd);
int64_t ergo_sys_fdatasync(int32_t fd);
int64_t ergo_sys_getrandom(void *buf, size_t n, uint32_t flags);
int64_t ergo_sys_lseek(int32_t fd, int64_t off, int32_t whence);
int64_t ergo_sys_symlinkat(const char *target, int32_t dirfd, const char *path);
int64_t ergo_sys_linkat(int32_t olddirfd, const char *oldpath, int32_t newdirfd, const char *newpath, int32_t flags);
int64_t ergo_sys_flock(int32_t fd, int32_t how);
int64_t ergo_sys_ioctl(int32_t fd, uint64_t req, void *arg);
int64_t ergo_sys_nanosleep(void *req, void *rem);
int64_t ergo_sys_clock_mono(void *ts);
void *ergo_sys_map_anon(size_t n);
int64_t ergo_sys_unmap(void *p, size_t n);
int64_t ergo_sys_clonefile(int32_t src_fd, const char *dst_path);

enum {
    L_AT_FDCWD = -100,
    L_AT_SYMLINK_NOFOLLOW = 0x100,
    L_AT_REMOVEDIR = 0x200,
    L_AT_SYMLINK_FOLLOW = 0x400,
    L_O_CREAT = 0100,
    L_O_EXCL = 0200,
    L_O_NOCTTY = 0400,
    L_O_TRUNC = 01000,
    L_O_APPEND = 02000,
    L_O_NONBLOCK = 04000,
    L_O_DIRECTORY = 0200000,
    L_O_NOFOLLOW = 0400000,
    L_O_CLOEXEC = 02000000,
    L_RENAME_NOREPLACE = 1,
    L_RENAME_EXCHANGE = 2,
    /* getdents64's record: ino, off, reclen, type, then the name. */
    DENT_NAME = 19
};

/* FS_IOC_FIEMAP (linux/fs.h): Darwin has no extent map. */
static const uint64_t L_FS_IOC_FIEMAP = 0xC020660Bu;

/* The Linux arm64 struct stat (asm-generic/stat.h, 128 bytes), the
   layout ergo_fs.c's HostKStat reads on an aarch64 target. */
typedef struct LinuxStat {
    uint64_t dev;
    uint64_t ino;
    uint32_t mode;
    uint32_t nlink;
    uint32_t uid;
    uint32_t gid;
    uint64_t rdev;
    uint64_t pad1;
    int64_t size;
    int32_t blksize;
    int32_t pad2;
    int64_t blocks;
    int64_t atime;
    int64_t atime_nsec;
    int64_t mtime;
    int64_t mtime_nsec;
    int64_t ctime;
    int64_t ctime_nsec;
    uint32_t unused[2];
} LinuxStat;

_Static_assert(sizeof(LinuxStat) == 128, "Linux arm64 struct stat is 128 bytes");

static int64_t neg_errno(int64_t r) {
    return r < 0 ? -(int64_t)errno : r;
}

static int dir_fd(int32_t dirfd) {
    return dirfd == L_AT_FDCWD ? AT_FDCWD : dirfd;
}

static int open_flags(int32_t flags) {
    /* The access mode (0, 1, 2) is the same on both. */
    int f = flags & 03;
    if ((flags & L_O_CREAT) != 0) f |= O_CREAT;
    if ((flags & L_O_EXCL) != 0) f |= O_EXCL;
    if ((flags & L_O_NOCTTY) != 0) f |= O_NOCTTY;
    if ((flags & L_O_TRUNC) != 0) f |= O_TRUNC;
    if ((flags & L_O_APPEND) != 0) f |= O_APPEND;
    if ((flags & L_O_NONBLOCK) != 0) f |= O_NONBLOCK;
    if ((flags & L_O_DIRECTORY) != 0) f |= O_DIRECTORY;
    if ((flags & L_O_NOFOLLOW) != 0) f |= O_NOFOLLOW;
    if ((flags & L_O_CLOEXEC) != 0) f |= O_CLOEXEC;
    return f;
}

/* The *at flags the callers pass: AT_SYMLINK_NOFOLLOW, AT_REMOVEDIR,
   AT_SYMLINK_FOLLOW; another bit is EINVAL, as the kernel answers. */
static int at_flags(int32_t flags, int *out) {
    int f = 0;
    if ((flags & L_AT_SYMLINK_NOFOLLOW) != 0) f |= AT_SYMLINK_NOFOLLOW;
    if ((flags & L_AT_REMOVEDIR) != 0) f |= AT_REMOVEDIR;
    if ((flags & L_AT_SYMLINK_FOLLOW) != 0) f |= AT_SYMLINK_FOLLOW;
    if ((flags & ~(L_AT_SYMLINK_NOFOLLOW | L_AT_REMOVEDIR | L_AT_SYMLINK_FOLLOW)) != 0) {
        return -1;
    }
    *out = f;
    return 0;
}

static void pack_stat(const struct stat *s, void *out) {
    LinuxStat k;
    memset(&k, 0, sizeof k);
    /* dev_t is a signed 32-bit word here; Go's Stat_t widens it so too. */
    k.dev = (uint64_t)(int64_t)s->st_dev;
    k.ino = (uint64_t)s->st_ino;
    k.mode = (uint32_t)s->st_mode;
    k.nlink = (uint32_t)s->st_nlink;
    k.uid = (uint32_t)s->st_uid;
    k.gid = (uint32_t)s->st_gid;
    k.rdev = (uint64_t)(int64_t)s->st_rdev;
    k.size = (int64_t)s->st_size;
    k.blksize = (int32_t)s->st_blksize;
    k.blocks = (int64_t)s->st_blocks;
    k.atime = (int64_t)s->st_atimespec.tv_sec;
    k.atime_nsec = (int64_t)s->st_atimespec.tv_nsec;
    k.mtime = (int64_t)s->st_mtimespec.tv_sec;
    k.mtime_nsec = (int64_t)s->st_mtimespec.tv_nsec;
    k.ctime = (int64_t)s->st_ctimespec.tv_sec;
    k.ctime_nsec = (int64_t)s->st_ctimespec.tv_nsec;
    memcpy(out, &k, sizeof k);
}

int64_t ergo_sys_openat(int32_t dirfd, const char *path, int32_t flags, uint32_t mode) {
    return neg_errno((int64_t)openat(dir_fd(dirfd), path, open_flags(flags), (mode_t)mode));
}

int64_t ergo_sys_newfstatat(int32_t dirfd, const char *path, void *st, int32_t flags) {
    int f;
    if (at_flags(flags, &f) != 0) {
        return -(int64_t)EINVAL;
    }
    struct stat s;
    if (fstatat(dir_fd(dirfd), path, &s, f) != 0) {
        return -(int64_t)errno;
    }
    pack_stat(&s, st);
    return 0;
}

int64_t ergo_sys_fstat(int32_t fd, void *st) {
    struct stat s;
    if (fstat(fd, &s) != 0) {
        return -(int64_t)errno;
    }
    pack_stat(&s, st);
    return 0;
}

/* ---- getdents64 over a directory stream ----
   Darwin's directory offsets are cookies of its own, so the offset a
   record carries (and lseek restores) is the count of entries read
   before it: the descriptor's own file offset holds that count (lseek on
   a directory stores any non-negative word), and a read reads from a
   second descriptor of the same directory (openat(fd, ".")), skipping
   that many entries. A stream is kept for the next read while the
   descriptor names the same directory, unchanged (device, inode, change
   and modification times) and at the count the stream stands at, so a
   read to the end costs one pass; a descriptor reused, rewound
   (lseek(fd, 0, SEEK_SET)) or sought elsewhere, or a directory changed,
   reads afresh. A stream read to its end is closed. */

enum { DENT_STREAMS = 16 };

typedef struct DentStream {
    DIR *dir;
    int32_t fd;
    int64_t dev;
    uint64_t ino;
    struct timespec mtime;
    struct timespec ctime;
    int64_t pos;
    uint64_t used;
    /* The entry readdir gave that did not fit the caller's buffer. */
    struct dirent *held;
    /* The stream reads through a duplicate of fd, sharing its offset:
       never kept past the read. */
    bool shared;
} DentStream;

static DentStream dent_streams[DENT_STREAMS];
static uint64_t dent_clock;
static pthread_mutex_t dent_lock = PTHREAD_MUTEX_INITIALIZER;

static bool same_dir(const DentStream *d, int32_t fd, const struct stat *s, int64_t pos) {
    return d->dir != NULL && d->fd == fd && d->dev == (int64_t)s->st_dev && d->ino == (uint64_t)s->st_ino &&
           d->mtime.tv_sec == s->st_mtimespec.tv_sec && d->mtime.tv_nsec == s->st_mtimespec.tv_nsec &&
           d->ctime.tv_sec == s->st_ctimespec.tv_sec && d->ctime.tv_nsec == s->st_ctimespec.tv_nsec && d->pos == pos;
}

static void dent_close(DentStream *d) {
    if (d->dir != NULL) {
        (void)closedir(d->dir);
    }
    memset(d, 0, sizeof *d);
}

/* A stream of fd's directory standing at pos: a kept one, or a fresh one
   read past pos entries; NULL with errno set. */
static DIR *dent_open(int32_t fd, int64_t pos, bool *shared) {
    *shared = false;
    int dfd = openat(fd, ".", O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    if (dfd < 0 && errno == EACCES) {
        *shared = true;
        /* A folder that can be read but not searched: a duplicate shares
           fd's offset, which the caller restores after the read. */
        dfd = dup(fd);
        if (dfd >= 0 && (lseek(dfd, 0, SEEK_SET) < 0 || fcntl(dfd, F_SETFD, FD_CLOEXEC) < 0)) {
            int e = errno;
            (void)close(dfd);
            errno = e;
            return NULL;
        }
    }
    if (dfd < 0) {
        return NULL;
    }
    DIR *dir = fdopendir(dfd);
    if (dir == NULL) {
        int e = errno;
        (void)close(dfd);
        errno = e;
        return NULL;
    }
    for (int64_t i = 0; i < pos; i++) {
        errno = 0;
        if (readdir(dir) == NULL) {
            if (errno != 0) {
                int e = errno;
                (void)closedir(dir);
                errno = e;
                return NULL;
            }
            break;
        }
    }
    return dir;
}

/* One record of e at buf + at with next as its offset, or 0 when it
   does not fit in n. */
static size_t dent_put(uint8_t *buf, size_t at, size_t n, const struct dirent *e, int64_t next) {
    size_t nl = (size_t)e->d_namlen;
    size_t reclen = (DENT_NAME + nl + 1 + 7) & ~(size_t)7;
    if (at + reclen > n) {
        return 0;
    }
    uint64_t ino = (uint64_t)e->d_ino;
    uint16_t rl = (uint16_t)reclen;
    uint8_t type = (uint8_t)e->d_type;
    memcpy(buf + at, &ino, 8);
    memcpy(buf + at + 8, &next, 8);
    memcpy(buf + at + 16, &rl, 2);
    buf[at + 18] = type;
    memcpy(buf + at + DENT_NAME, e->d_name, nl);
    memset(buf + at + DENT_NAME + nl, 0, reclen - DENT_NAME - nl);
    return reclen;
}

int64_t ergo_sys_getdents64(int32_t fd, void *buf, size_t n) {
    struct stat s;
    if (fstat(fd, &s) != 0) {
        return -(int64_t)errno;
    }
    if ((s.st_mode & S_IFMT) != S_IFDIR) {
        return -(int64_t)ENOTDIR;
    }
    off_t pos = lseek(fd, 0, SEEK_CUR);
    if (pos < 0) {
        return -(int64_t)errno;
    }
    (void)pthread_mutex_lock(&dent_lock);
    DentStream *d = NULL;
    DentStream *spare = &dent_streams[0];
    for (int i = 0; i < DENT_STREAMS; i++) {
        DentStream *c = &dent_streams[i];
        if (c->dir != NULL && c->fd == fd && !same_dir(c, fd, &s, (int64_t)pos)) {
            dent_close(c);
        }
        if (same_dir(c, fd, &s, (int64_t)pos)) {
            d = c;
        }
        if (c->dir == NULL || (spare->dir != NULL && c->used < spare->used)) {
            spare = c;
        }
    }
    if (d == NULL) {
        bool shared;
        DIR *dir = dent_open(fd, (int64_t)pos, &shared);
        if (dir == NULL) {
            int e = errno;
            (void)pthread_mutex_unlock(&dent_lock);
            return -(int64_t)e;
        }
        d = spare;
        dent_close(d);
        d->dir = dir;
        d->fd = fd;
        d->dev = (int64_t)s.st_dev;
        d->ino = (uint64_t)s.st_ino;
        d->mtime = s.st_mtimespec;
        d->ctime = s.st_ctimespec;
        d->pos = (int64_t)pos;
        d->shared = shared;
    }
    d->used = ++dent_clock;
    size_t at = 0;
    int64_t err = 0;
    bool eof = false;
    for (;;) {
        struct dirent *e = d->held;
        d->held = NULL;
        if (e == NULL) {
            errno = 0;
            e = readdir(d->dir);
        }
        if (e == NULL) {
            if (errno != 0) {
                err = -(int64_t)errno;
            } else {
                eof = true;
            }
            break;
        }
        size_t w = dent_put((uint8_t *)buf, at, n, e, d->pos + 1);
        if (w == 0) {
            /* readdir's entry stays valid until the next readdir. */
            d->held = e;
            break;
        }
        at += w;
        d->pos++;
    }
    int64_t pos2 = d->pos;
    if (eof || err != 0 || d->shared) {
        dent_close(d);
    }
    (void)pthread_mutex_unlock(&dent_lock);
    if (lseek(fd, (off_t)pos2, SEEK_SET) < 0 && err == 0) {
        err = -(int64_t)errno;
    }
    if (at == 0 && err != 0) {
        return err;
    }
    if (at == 0 && !eof) {
        /* The next entry needs more than n bytes. */
        return -(int64_t)EINVAL;
    }
    return (int64_t)at;
}

/* The descriptor N of a path /proc/self/fd/N, or -1: macOS has no
   /proc, and ergo_fs.c's bounded_phys reads an open file's path there. */
static int proc_fd(int32_t dirfd, const char *path) {
    static const char pre[] = "/proc/self/fd/";
    if (dirfd != L_AT_FDCWD || strncmp(path, pre, sizeof pre - 1) != 0) {
        return -1;
    }
    const char *d = path + sizeof pre - 1;
    int64_t v = 0;
    if (*d == 0) {
        return -1;
    }
    for (; *d != 0; d++) {
        if (*d < '0' || *d > '9' || v > INT32_MAX / 10) {
            return -1;
        }
        v = v * 10 + (*d - '0');
    }
    return v > INT32_MAX ? -1 : (int)v;
}

/* readlinkat; /proc/self/fd/N reads as the path macOS holds for the
   open N (fcntl F_GETPATH, as Go's physicalPath on darwin asks). */
int64_t ergo_sys_readlinkat(int32_t dirfd, const char *path, char *buf, size_t n) {
    int pfd = proc_fd(dirfd, path);
    if (pfd >= 0) {
        char p[MAXPATHLEN];
        if (fcntl(pfd, F_GETPATH, p) != 0) {
            return -(int64_t)errno;
        }
        size_t k = strlen(p);
        if (k > n) {
            k = n;
        }
        memcpy(buf, p, k);
        return (int64_t)k;
    }
    return neg_errno((int64_t)readlinkat(dir_fd(dirfd), path, buf, n));
}

/* The length of the path with its NUL, as Linux's getcwd answers. */
int64_t ergo_sys_getcwd(char *buf, size_t n) {
    if (getcwd(buf, n) == NULL) {
        return -(int64_t)errno;
    }
    return (int64_t)strlen(buf) + 1;
}

int64_t ergo_sys_mkdirat(int32_t dirfd, const char *path, uint32_t mode) {
    return neg_errno((int64_t)mkdirat(dir_fd(dirfd), path, (mode_t)mode));
}

int64_t ergo_sys_unlinkat(int32_t dirfd, const char *path, int32_t flags) {
    int f;
    if (at_flags(flags, &f) != 0) {
        return -(int64_t)EINVAL;
    }
    return neg_errno((int64_t)unlinkat(dir_fd(dirfd), path, f));
}

int64_t ergo_sys_linkat(int32_t olddirfd, const char *oldpath, int32_t newdirfd, const char *newpath, int32_t flags) {
    int f;
    if (at_flags(flags, &f) != 0) {
        return -(int64_t)EINVAL;
    }
    return neg_errno((int64_t)linkat(dir_fd(olddirfd), oldpath, dir_fd(newdirfd), newpath, f));
}

/* renameat2: no flag is renameat; RENAME_EXCHANGE is renameatx_np's
   RENAME_SWAP and RENAME_NOREPLACE its RENAME_EXCL. */
int64_t ergo_sys_renameat2(int32_t olddirfd, const char *oldpath, int32_t newdirfd, const char *newpath, uint32_t flags) {
    int od = dir_fd(olddirfd), nd = dir_fd(newdirfd);
    if (flags == 0u) {
        return neg_errno((int64_t)renameat(od, oldpath, nd, newpath));
    }
    if (flags == (uint32_t)L_RENAME_EXCHANGE) {
        return neg_errno((int64_t)renameatx_np(od, oldpath, nd, newpath, RENAME_SWAP));
    }
    if (flags == (uint32_t)L_RENAME_NOREPLACE) {
        return neg_errno((int64_t)renameatx_np(od, oldpath, nd, newpath, RENAME_EXCL));
    }
    return -(int64_t)EINVAL;
}

int64_t ergo_sys_fchmodat(int32_t dirfd, const char *path, uint32_t mode) {
    return neg_errno((int64_t)fchmodat(dir_fd(dirfd), path, (mode_t)mode, 0));
}

int64_t ergo_sys_fchmod(int32_t fd, uint32_t mode) {
    return neg_errno((int64_t)fchmod(fd, (mode_t)mode));
}

/* Go's File.Sync and SyncData on darwin (internal/poll): F_FULLFSYNC, which
   flushes the drive's cache as fsync(2) here does not; fsync where the file
   system has no full sync (ENOTSUP, an SMB mount). */
int64_t ergo_sys_fsync(int32_t fd) {
    if (fcntl(fd, F_FULLFSYNC, 0) == 0) {
        return 0;
    }
    if (errno != ENOTSUP) {
        return -(int64_t)errno;
    }
    return neg_errno((int64_t)fsync(fd));
}

int64_t ergo_sys_fdatasync(int32_t fd) {
    return ergo_sys_fsync(fd);
}

/* arc4random_buf never fails and never blocks. */
int64_t ergo_sys_getrandom(void *buf, size_t n, uint32_t flags) {
    (void)flags;
    arc4random_buf(buf, n);
    return (int64_t)n;
}

int64_t ergo_sys_lseek(int32_t fd, int64_t off, int32_t whence) {
    return neg_errno((int64_t)lseek(fd, (off_t)off, whence));
}

int64_t ergo_sys_symlinkat(const char *target, int32_t dirfd, const char *path) {
    return neg_errno((int64_t)symlinkat(target, dir_fd(dirfd), path));
}

/* LOCK_SH 1, LOCK_EX 2, LOCK_NB 4, LOCK_UN 8 on both. */
int64_t ergo_sys_flock(int32_t fd, int32_t how) {
    return neg_errno((int64_t)flock(fd, how));
}

int64_t ergo_sys_ioctl(int32_t fd, uint64_t req, void *arg) {
    if (req == L_FS_IOC_FIEMAP) {
        return -(int64_t)ENOTSUP;
    }
    return neg_errno((int64_t)ioctl(fd, (unsigned long)req, arg));
}

/* struct timespec is two 64-bit words on both. */
int64_t ergo_sys_nanosleep(void *req, void *rem) {
    return neg_errno((int64_t)nanosleep((const struct timespec *)req, (struct timespec *)rem));
}

int64_t ergo_sys_clock_mono(void *ts) {
    return neg_errno((int64_t)clock_gettime(CLOCK_MONOTONIC, (struct timespec *)ts));
}

void *ergo_sys_map_anon(size_t n) {
    void *m = mmap(NULL, n, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    return m == MAP_FAILED ? NULL : m;
}

int64_t ergo_sys_unmap(void *p, size_t n) {
    return neg_errno((int64_t)munmap(p, n));
}

/* macOS's clone of the file open at src_fd, made at dst_path (relative
   to the working directory): fclonefileat(2), which makes dst_path, a
   clone with src's mode, and fails EEXIST when anything is there;
   ENOTSUP on a file system without clones, which makes nothing. */
int64_t ergo_sys_clonefile(int32_t src_fd, const char *dst_path) {
    return neg_errno((int64_t)fclonefileat(src_fd, AT_FDCWD, dst_path, 0));
}

#endif /* __APPLE__ */
