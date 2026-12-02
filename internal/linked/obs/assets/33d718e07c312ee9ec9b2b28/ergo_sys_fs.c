/* ergo_sys_fs.c: the direct system calls the host externs read files,
   directories, links and the working directory by (HOST-EXTERNS-NATIVE).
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

#if defined(__linux__) && defined(__x86_64__)
enum {
    NR_FSTAT = 5,
    NR_GETDENTS64 = 217,
    NR_GETCWD = 79,
    NR_OPENAT = 257,
    NR_NEWFSTATAT = 262,
    NR_READLINKAT = 267
};
#elif defined(__linux__) && defined(__aarch64__)
enum {
    NR_FSTAT = 80,
    NR_GETDENTS64 = 61,
    NR_GETCWD = 17,
    NR_OPENAT = 56,
    NR_NEWFSTATAT = 79,
    NR_READLINKAT = 78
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
