#ifndef ERGO_SYSNO_H
#define ERGO_SYSNO_H

/* Linux system-call numbers the runtime makes, by architecture: amd64's
   own table, arm64's the generic one (asm-generic/unistd.h). arm64 has no
   open, pipe or arch_prctl: openat, pipe2, and the thread pointer is
   TPIDR_EL0, which user code sets itself. Darwin has no numbers to
   define: ergo_sys_darwin.c makes each call as the libSystem function
   of the same name, and nothing there goes through a number. */

#if defined(__x86_64__) && !defined(__APPLE__)
enum {
    ERGO_NR_READ = 0,
    ERGO_NR_WRITE = 1,
    ERGO_NR_CLOSE = 3,
    ERGO_NR_RT_SIGPROCMASK = 14,
    ERGO_NR_MMAP = 9,
    ERGO_NR_MPROTECT = 10,
    ERGO_NR_MUNMAP = 11,
    ERGO_NR_IOCTL = 16,
    ERGO_NR_SCHED_YIELD = 24,
    ERGO_NR_MADVISE = 28,
    ERGO_NR_GETPID = 39,
    ERGO_NR_CLONE = 56,
    ERGO_NR_EXIT = 60,
    ERGO_NR_ARCH_PRCTL = 158,
    ERGO_NR_GETTID = 186,
    ERGO_NR_FUTEX = 202,
    ERGO_NR_SCHED_SETAFFINITY = 203,
    ERGO_NR_SCHED_GETAFFINITY = 204,
    ERGO_NR_CLOCK_GETTIME = 228,
    ERGO_NR_EXIT_GROUP = 231,
    ERGO_NR_TGKILL = 234,
    ERGO_NR_OPENAT = 257,
    ERGO_NR_PPOLL = 271,
    ERGO_NR_SIGNALFD4 = 289,
    ERGO_NR_EVENTFD2 = 290,
    ERGO_NR_PIPE2 = 293,
    ERGO_NR_PRLIMIT64 = 302,
    ERGO_NR_IO_URING_SETUP = 425,
    ERGO_NR_IO_URING_ENTER = 426,
    ERGO_NR_IO_URING_REGISTER = 427,
    ERGO_NR_RT_SIGACTION = 13,
    ERGO_NR_KILL = 62,
    ERGO_NR_FCNTL = 72,
    ERGO_NR_FTRUNCATE = 77,
    ERGO_NR_MEMFD_CREATE = 319
};
#elif defined(__aarch64__) && !defined(__APPLE__)
enum {
    ERGO_NR_EVENTFD2 = 19,
    ERGO_NR_IOCTL = 29,
    ERGO_NR_OPENAT = 56,
    ERGO_NR_CLOSE = 57,
    ERGO_NR_PIPE2 = 59,
    ERGO_NR_PPOLL = 73,
    ERGO_NR_SIGNALFD4 = 74,
    ERGO_NR_READ = 63,
    ERGO_NR_WRITE = 64,
    ERGO_NR_EXIT = 93,
    ERGO_NR_EXIT_GROUP = 94,
    ERGO_NR_FUTEX = 98,
    ERGO_NR_CLOCK_GETTIME = 113,
    ERGO_NR_SCHED_SETAFFINITY = 122,
    ERGO_NR_SCHED_GETAFFINITY = 123,
    ERGO_NR_SCHED_YIELD = 124,
    ERGO_NR_TGKILL = 131,
    ERGO_NR_RT_SIGPROCMASK = 135,
    ERGO_NR_GETPID = 172,
    ERGO_NR_GETTID = 178,
    ERGO_NR_MUNMAP = 215,
    ERGO_NR_CLONE = 220,
    ERGO_NR_MMAP = 222,
    ERGO_NR_MPROTECT = 226,
    ERGO_NR_MADVISE = 233,
    ERGO_NR_PRLIMIT64 = 261,
    ERGO_NR_IO_URING_SETUP = 425,
    ERGO_NR_IO_URING_ENTER = 426,
    ERGO_NR_IO_URING_REGISTER = 427,
    ERGO_NR_RT_SIGACTION = 134,
    ERGO_NR_KILL = 129,
    ERGO_NR_FCNTL = 25,
    ERGO_NR_FTRUNCATE = 46,
    ERGO_NR_MEMFD_CREATE = 279
};
#endif

#endif /* ERGO_SYSNO_H */
