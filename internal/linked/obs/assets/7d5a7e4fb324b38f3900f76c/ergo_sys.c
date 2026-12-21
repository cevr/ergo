#include "ergo_rt.h"

#if !defined(__x86_64__) || !defined(__linux__)
#error "ergo_sys: the system layer makes x86-64 Linux system calls; this target is not supported yet"
#endif

enum {
    SYS_READ = 0,
    SYS_CLOSE = 3,
    SYS_OPENAT = 257,
    AT_FDCWD = -100,
    SYS_WRITE = 1,
    SYS_MMAP = 9,
    SYS_MUNMAP = 11,
    SYS_IOCTL = 16,
    TCGETS = 0x5401,
    SYS_FUTEX = 202,
    SYS_EXIT_GROUP = 231,
    PROT_READ_WRITE = 0x3,
    MAP_PRIVATE_ANON = 0x22,
    FUTEX_WAIT_PRIVATE = 128,
    FUTEX_WAKE_PRIVATE = 129
};

static inline int64_t sys6(int64_t n, int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f) {
    register int64_t r10 __asm__("r10") = d;
    register int64_t r8 __asm__("r8") = e;
    register int64_t r9 __asm__("r9") = f;
    int64_t ret;
    __asm__ volatile("syscall"
        : "=a"(ret)
        : "a"(n), "D"(a), "S"(b), "d"(c), "r"(r10), "r"(r8), "r"(r9)
        : "rcx", "r11", "memory");
    return ret;
}

int64_t ergo_sys_write(int32_t fd, const void *p, size_t n) {
    return sys6(SYS_WRITE, fd, (int64_t)(uintptr_t)p, (int64_t)n, 0, 0, 0);
}

int64_t ergo_sys_read(int32_t fd, void *p, size_t n) {
    return sys6(SYS_READ, fd, (int64_t)(uintptr_t)p, (int64_t)n, 0, 0, 0);
}

int64_t ergo_sys_open(const char *path, int32_t flags, uint32_t mode) {
    return sys6(SYS_OPENAT, AT_FDCWD, (int64_t)(uintptr_t)path, flags, mode, 0, 0);
}

int64_t ergo_sys_close(int32_t fd) {
    return sys6(SYS_CLOSE, fd, 0, 0, 0, 0, 0);
}

void *ergo_sys_mmap(size_t len) {
    int64_t r = sys6(SYS_MMAP, 0, (int64_t)len, PROT_READ_WRITE, MAP_PRIVATE_ANON, -1, 0);
    if (r < 0 && r > -4096) {
        return NULL;
    }
    return (void *)(uintptr_t)r;
}

int64_t ergo_sys_munmap(void *p, size_t len) {
    return sys6(SYS_MUNMAP, (int64_t)(uintptr_t)p, (int64_t)len, 0, 0, 0, 0);
}

bool ergo_sys_is_terminal(int32_t fd) {
    uint8_t termios[64];
    return sys6(SYS_IOCTL, fd, TCGETS, (int64_t)(uintptr_t)termios, 0, 0, 0) == 0;
}

_Noreturn void ergo_sys_exit(int32_t code) {
    for (;;) {
        (void)sys6(SYS_EXIT_GROUP, code, 0, 0, 0, 0, 0);
    }
}

int64_t ergo_sys_futex_wait(_Atomic uint32_t *addr, uint32_t expected) {
    return sys6(SYS_FUTEX, (int64_t)(uintptr_t)addr, FUTEX_WAIT_PRIVATE, expected, 0, 0, 0);
}

int64_t ergo_sys_futex_wake(_Atomic uint32_t *addr, uint32_t count) {
    return sys6(SYS_FUTEX, (int64_t)(uintptr_t)addr, FUTEX_WAKE_PRIVATE, count, 0, 0, 0);
}
