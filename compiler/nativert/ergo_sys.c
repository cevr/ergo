#include "ergo_rt.h"
#include "ergo_sysno.h"

#if defined(__APPLE__)
/* The Darwin arm is ergo_sys_darwin.c, over libSystem: this file is
   empty there, so a build may list both (the Makefile's SRCS and
   FREE_SRCS do). */
#elif !defined(__linux__) || (!defined(__x86_64__) && !defined(__aarch64__))
#error "ergo_sys: the system layer makes amd64 or arm64 Linux system calls; this target is not supported yet"
#endif

#if !defined(__APPLE__)

enum {
    AT_FDCWD = -100,
    TCGETS = 0x5401,
    PROT_READ_WRITE = 0x3,
    MAP_PRIVATE_ANON = 0x22,
    MAP_NORESERVE = 0x4000,
    FUTEX_WAIT_PRIVATE = 128,
    FUTEX_WAKE_PRIVATE = 129
};

int64_t ergo_sys_call6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f) {
#if defined(__x86_64__)
    register int64_t r10 __asm__("r10") = d;
    register int64_t r8 __asm__("r8") = e;
    register int64_t r9 __asm__("r9") = f;
    int64_t ret;
    __asm__ volatile("syscall"
        : "=a"(ret)
        : "a"(n), "D"(a), "S"(b), "d"(c), "r"(r10), "r"(r8), "r"(r9)
        : "rcx", "r11", "memory");
    return ret;
#else
    register int64_t x8 __asm__("x8") = n;
    register int64_t x0 __asm__("x0") = a;
    register int64_t x1 __asm__("x1") = b;
    register int64_t x2 __asm__("x2") = c;
    register int64_t x3 __asm__("x3") = d;
    register int64_t x4 __asm__("x4") = e;
    register int64_t x5 __asm__("x5") = f;
    __asm__ volatile("svc #0"
        : "+r"(x0)
        : "r"(x8), "r"(x1), "r"(x2), "r"(x3), "r"(x4), "r"(x5)
        : "memory");
    return x0;
#endif
}

int64_t ergo_sys_write(int32_t fd, const void *p, size_t n) {
    return ergo_sys_call6(ERGO_NR_WRITE, fd, (int64_t)(uintptr_t)p, (int64_t)n, 0, 0, 0);
}

int64_t ergo_sys_read(int32_t fd, void *p, size_t n) {
    return ergo_sys_call6(ERGO_NR_READ, fd, (int64_t)(uintptr_t)p, (int64_t)n, 0, 0, 0);
}

int64_t ergo_sys_open(const char *path, int32_t flags, uint32_t mode) {
    return ergo_sys_call6(ERGO_NR_OPENAT, AT_FDCWD, (int64_t)(uintptr_t)path, flags, mode, 0, 0);
}

int64_t ergo_sys_close(int32_t fd) {
    return ergo_sys_call6(ERGO_NR_CLOSE, fd, 0, 0, 0, 0, 0);
}

void *ergo_sys_mmap(size_t len) {
    int64_t r = ergo_sys_call6(ERGO_NR_MMAP, 0, (int64_t)len, PROT_READ_WRITE, MAP_PRIVATE_ANON, -1, 0);
    if (r < 0 && r > -4096) {
        return NULL;
    }
    return (void *)(uintptr_t)r;
}

void *ergo_sys_mmap_reserve(size_t len) {
    int64_t r = ergo_sys_call6(ERGO_NR_MMAP, 0, (int64_t)len, PROT_READ_WRITE, MAP_PRIVATE_ANON | MAP_NORESERVE, -1, 0);
    if (r < 0 && r > -4096) {
        return NULL;
    }
    return (void *)(uintptr_t)r;
}

uint64_t ergo_sys_rlimit(int32_t resource) {
    uint64_t lim[2] = {~(uint64_t)0, ~(uint64_t)0};
    if (ergo_sys_call6(ERGO_NR_PRLIMIT64, 0, resource, 0, (int64_t)(uintptr_t)lim, 0, 0) != 0) {
        return ~(uint64_t)0;
    }
    return lim[0];
}

int64_t ergo_sys_munmap(void *p, size_t len) {
    return ergo_sys_call6(ERGO_NR_MUNMAP, (int64_t)(uintptr_t)p, (int64_t)len, 0, 0, 0, 0);
}

int64_t ergo_sys_give_pages(void *p, size_t len) {
    /* MADV_DONTNEED (4): the pages read zero on their next touch. */
    return ergo_sys_call6(ERGO_NR_MADVISE, (int64_t)(uintptr_t)p, (int64_t)len, 4, 0, 0, 0);
}

bool ergo_sys_is_terminal(int32_t fd) {
    uint8_t termios[64];
    return ergo_sys_call6(ERGO_NR_IOCTL, fd, TCGETS, (int64_t)(uintptr_t)termios, 0, 0, 0) == 0;
}

_Noreturn void ergo_sys_exit(int32_t code) {
    for (;;) {
        (void)ergo_sys_call6(ERGO_NR_EXIT_GROUP, code, 0, 0, 0, 0, 0);
    }
}

int64_t ergo_sys_futex_wait(_Atomic uint32_t *addr, uint32_t expected) {
    return ergo_sys_call6(ERGO_NR_FUTEX, (int64_t)(uintptr_t)addr, FUTEX_WAIT_PRIVATE, expected, 0, 0, 0);
}

int64_t ergo_sys_futex_wake(_Atomic uint32_t *addr, uint32_t count) {
    return ergo_sys_call6(ERGO_NR_FUTEX, (int64_t)(uintptr_t)addr, FUTEX_WAKE_PRIVATE, count, 0, 0, 0);
}

#endif /* !__APPLE__ */
