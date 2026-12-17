/* ergo_sys_fs.c: the direct system calls the host externs read files,
   directories, links and the working directory by (HOST-EXTERNS-NATIVE),
   and write them by (fs.Writes: make and remove a directory, change a
   mode, rename, sync).
   Each returns the kernel's result, a negated errno on failure. They make
   their calls through ergo_sys.c's one raw primitive, ergo_sys_call6, so
   no assembly is repeated here. None blocks on a disk long enough to need
   the reactor: io_uring has no getdents, readlinkat or getcwd op on the
   kernels we run. The arm64 numbers are not run on this host. */

#include "ergo_rt.h"

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f);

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

#if defined(__linux__) && defined(__x86_64__)
enum {
    NR_FSYNC = 74,
    NR_FDATASYNC = 75,
    NR_FCHMOD = 91,
    NR_MKDIRAT = 258,
    NR_UNLINKAT = 263,
    NR_FCHMODAT = 268,
    NR_RENAMEAT2 = 316,
    NR_GETRANDOM = 318,
    NR_FSTAT = 5,
    NR_GETDENTS64 = 217,
    NR_GETCWD = 79,
    NR_OPENAT = 257,
    NR_NEWFSTATAT = 262,
    NR_READLINKAT = 267,
    NR_LSEEK = 8,
    NR_SYMLINKAT = 266,
    NR_LINKAT = 265,
    NR_FLOCK = 73,
    NR_IOCTL = 16,
    NR_NANOSLEEP = 35,
    NR_CLOCK_GETTIME = 228,
    NR_MMAP = 9,
    NR_MUNMAP = 11
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    NR_FSYNC = 82,
    NR_FDATASYNC = 83,
    NR_FCHMOD = 52,
    NR_MKDIRAT = 34,
    NR_UNLINKAT = 35,
    NR_FCHMODAT = 53,
    NR_RENAMEAT2 = 276,
    NR_GETRANDOM = 278,
    NR_FSTAT = 80,
    NR_GETDENTS64 = 61,
    NR_GETCWD = 17,
    NR_OPENAT = 56,
    NR_NEWFSTATAT = 79,
    NR_READLINKAT = 78,
    NR_LSEEK = 62,
    NR_SYMLINKAT = 36,
    NR_LINKAT = 37,
    NR_FLOCK = 32,
    NR_IOCTL = 29,
    NR_NANOSLEEP = 101,
    NR_CLOCK_GETTIME = 113,
    NR_MMAP = 222,
    NR_MUNMAP = 215
};
#else
#error "ergo_sys_fs: direct system calls are Linux only; this target is not supported yet"
#endif

int64_t ergo_sys_openat(int32_t dirfd, const char *path, int32_t flags, uint32_t mode) {
    return ergo_sys_call6(NR_OPENAT, dirfd, (int64_t)(uintptr_t)path, flags, mode, 0, 0);
}

int64_t ergo_sys_newfstatat(int32_t dirfd, const char *path, void *st, int32_t flags) {
    return ergo_sys_call6(NR_NEWFSTATAT, dirfd, (int64_t)(uintptr_t)path, (int64_t)(uintptr_t)st, flags, 0, 0);
}

int64_t ergo_sys_fstat(int32_t fd, void *st) {
    return ergo_sys_call6(NR_FSTAT, fd, (int64_t)(uintptr_t)st, 0, 0, 0, 0);
}

int64_t ergo_sys_getdents64(int32_t fd, void *buf, size_t n) {
    return ergo_sys_call6(NR_GETDENTS64, fd, (int64_t)(uintptr_t)buf, (int64_t)n, 0, 0, 0);
}

int64_t ergo_sys_readlinkat(int32_t dirfd, const char *path, char *buf, size_t n) {
    return ergo_sys_call6(NR_READLINKAT, dirfd, (int64_t)(uintptr_t)path, (int64_t)(uintptr_t)buf, (int64_t)n, 0, 0);
}

int64_t ergo_sys_getcwd(char *buf, size_t n) {
    return ergo_sys_call6(NR_GETCWD, (int64_t)(uintptr_t)buf, (int64_t)n, 0, 0, 0, 0);
}

int64_t ergo_sys_mkdirat(int32_t dirfd, const char *path, uint32_t mode) {
    return ergo_sys_call6(NR_MKDIRAT, dirfd, (int64_t)(uintptr_t)path, mode, 0, 0, 0);
}

int64_t ergo_sys_unlinkat(int32_t dirfd, const char *path, int32_t flags) {
    return ergo_sys_call6(NR_UNLINKAT, dirfd, (int64_t)(uintptr_t)path, flags, 0, 0, 0);
}

int64_t ergo_sys_linkat(int32_t olddirfd, const char *oldpath, int32_t newdirfd, const char *newpath, int32_t flags) {
    return ergo_sys_call6(NR_LINKAT, olddirfd, (int64_t)(uintptr_t)oldpath, newdirfd, (int64_t)(uintptr_t)newpath, flags, 0);
}

int64_t ergo_sys_renameat2(int32_t olddirfd, const char *oldpath, int32_t newdirfd, const char *newpath, uint32_t flags) {
    return ergo_sys_call6(NR_RENAMEAT2, olddirfd, (int64_t)(uintptr_t)oldpath, newdirfd, (int64_t)(uintptr_t)newpath, flags, 0);
}

int64_t ergo_sys_fchmodat(int32_t dirfd, const char *path, uint32_t mode) {
    return ergo_sys_call6(NR_FCHMODAT, dirfd, (int64_t)(uintptr_t)path, mode, 0, 0, 0);
}

int64_t ergo_sys_fchmod(int32_t fd, uint32_t mode) {
    return ergo_sys_call6(NR_FCHMOD, fd, mode, 0, 0, 0, 0);
}

int64_t ergo_sys_fsync(int32_t fd) {
    return ergo_sys_call6(NR_FSYNC, fd, 0, 0, 0, 0, 0);
}

int64_t ergo_sys_fdatasync(int32_t fd) {
    return ergo_sys_call6(NR_FDATASYNC, fd, 0, 0, 0, 0, 0);
}

int64_t ergo_sys_getrandom(void *buf, size_t n, uint32_t flags) {
    return ergo_sys_call6(NR_GETRANDOM, (int64_t)(uintptr_t)buf, (int64_t)n, flags, 0, 0, 0);
}

int64_t ergo_sys_lseek(int32_t fd, int64_t off, int32_t whence) {
    return ergo_sys_call6(NR_LSEEK, fd, off, whence, 0, 0, 0);
}

int64_t ergo_sys_symlinkat(const char *target, int32_t dirfd, const char *path) {
    return ergo_sys_call6(NR_SYMLINKAT, (int64_t)(uintptr_t)target, dirfd, (int64_t)(uintptr_t)path, 0, 0, 0);
}

int64_t ergo_sys_flock(int32_t fd, int32_t how) {
    return ergo_sys_call6(NR_FLOCK, fd, how, 0, 0, 0, 0);
}

int64_t ergo_sys_ioctl(int32_t fd, uint64_t req, void *arg) {
    return ergo_sys_call6(NR_IOCTL, fd, (int64_t)req, (int64_t)(uintptr_t)arg, 0, 0, 0);
}

int64_t ergo_sys_nanosleep(void *req, void *rem) {
    return ergo_sys_call6(NR_NANOSLEEP, (int64_t)(uintptr_t)req, (int64_t)(uintptr_t)rem, 0, 0, 0, 0);
}

/* CLOCK_MONOTONIC (1). */
int64_t ergo_sys_clock_mono(void *ts) {
    return ergo_sys_call6(NR_CLOCK_GETTIME, 1, (int64_t)(uintptr_t)ts, 0, 0, 0, 0);
}

/* n bytes of fresh zeroed private memory outside the counted heap, or
   NULL: PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS. */
void *ergo_sys_map_anon(size_t n) {
    int64_t r = ergo_sys_call6(NR_MMAP, 0, (int64_t)n, 3, 0x22, -1, 0);
    return (r < 0 && r > -4096) ? NULL : (void *)(uintptr_t)r;
}

int64_t ergo_sys_unmap(void *p, size_t n) {
    return ergo_sys_call6(NR_MUNMAP, (int64_t)(uintptr_t)p, (int64_t)n, 0, 0, 0, 0);
}
