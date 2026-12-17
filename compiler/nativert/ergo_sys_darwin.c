/* The Darwin system layer: ergo_sys.c's interface (ergo_rt.h) over
   libSystem. macOS has no stable system-call numbers a program may make,
   so every operation is the C library call of the same name. The futex
   pair is libSystem's own wait-on-address (os_sync_wait_on_address,
   <os/os_sync_wait_on_address.h>), which needs macOS 14.4 or later:
   the Makefile's Darwin target builds with
   -mmacosx-version-min=14.4, the deployment floor of this file. The
   kernel compares and sleeps atomically there, so unlike a
   condition-variable table no wake can be lost between check and sleep and no
   capacity can be exhausted. On any other target this file is empty,
   so a build may list it beside ergo_sys.c (the Makefile's SRCS and
   FREE_SRCS do). */
#if defined(__APPLE__)
#include "ergo_rt.h"

#include <errno.h>
#include <fcntl.h>
#include <os/os_sync_wait_on_address.h>
#include <sys/mman.h>
#include <sys/resource.h>
#include <unistd.h>

enum {
    /* The flag and resource bits the freestanding runtime's callers pass
       are asm-generic Linux values (ergo_profile.c's, ergo_thread.c's
       O_CLOEXEC_, ergo_stack.c's RLIMIT_AS_ID): the same words open(2)
       and getrlimit take on Linux, not on Darwin. Translated here, at
       the one seam both arms share. */
    L_O_CREAT = 0100,
    L_O_EXCL = 0200,
    L_O_NOCTTY = 0400,
    L_O_TRUNC = 01000,
    L_O_APPEND = 02000,
    L_O_NONBLOCK = 04000,
    L_O_DIRECTORY = 0200000,
    L_O_NOFOLLOW = 0400000,
    L_O_CLOEXEC = 02000000,
    L_RLIMIT_AS = 9
};

static int64_t neg_errno(int64_t r) {
    return r < 0 ? -(int64_t)errno : r;
}

int64_t ergo_sys_write(int32_t fd, const void *p, size_t n) {
    return neg_errno((int64_t)write(fd, p, n));
}

int64_t ergo_sys_read(int32_t fd, void *p, size_t n) {
    return neg_errno((int64_t)read(fd, p, n));
}

static int darwin_flags(int32_t flags) {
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

int64_t ergo_sys_open(const char *path, int32_t flags, uint32_t mode) {
    return neg_errno((int64_t)open(path, darwin_flags(flags), (mode_t)mode));
}

int64_t ergo_sys_close(int32_t fd) {
    return neg_errno((int64_t)close(fd));
}

/* Go's File.Sync and SyncData on darwin: F_FULLFSYNC flushes the drive's
   cache as fsync(2) does not; fsync where the file system has no full
   sync (ENOTSUP, an SMB mount). */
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

void *ergo_sys_mmap(size_t len) {
    void *m = mmap(NULL, len, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    return m == MAP_FAILED ? NULL : m;
}

void *ergo_sys_mmap_reserve(size_t len) {
    /* Darwin has no MAP_NORESERVE and no commit charge to waive: its
       anonymous mappings already commit on touch. */
    return ergo_sys_mmap(len);
}

int64_t ergo_sys_munmap(void *p, size_t len) {
    return neg_errno((int64_t)munmap(p, len));
}

int64_t ergo_sys_give_pages(void *p, size_t len) {
    /* MADV_FREE: the kernel takes the pages back under memory pressure,
       and a touch before that keeps them with no fault. */
    return neg_errno((int64_t)madvise(p, len, MADV_FREE));
}

uint64_t ergo_sys_rlimit(int32_t resource) {
    struct rlimit rl;
    int res = resource == L_RLIMIT_AS ? RLIMIT_AS : resource;
    if (getrlimit(res, &rl) != 0) {
        return ~(uint64_t)0;
    }
    return rl.rlim_cur == RLIM_INFINITY ? ~(uint64_t)0 : (uint64_t)rl.rlim_cur;
}

bool ergo_sys_is_terminal(int32_t fd) {
    return isatty(fd) != 0;
}

_Noreturn void ergo_sys_exit(int32_t code) {
    _exit(code);
    for (;;) {
    }
}

/* ---- The futex pair, over wait-on-address ----
   The kernel compares and sleeps atomically, so there is no table, no
   eviction and no capacity: a wake cannot be lost between the check
   and the sleep, and a wake that leaves the word unchanged still
   returns (Linux FUTEX_WAKE semantics; the round-1 table re-slept).
   Error mapping follows the Linux arm (ergo_sys.c): a word differing
   from expected at entry is -ERGO_SYS_EAGAIN; EINTR is
   -ERGO_SYS_EINTR; a wake finding no sleeper (ENOENT) is 0. Callers:
   ergo_thread.c's ergo_lock_slow/ergo_unlock_slow and alloc_bench.c's
   wait_turn/give_turn ignore both returns and loop on the word (a
   stray -ENOMEM there would spin, never sleep - the round-1 table's
   full-table answer); ergo_rt_test.c's test_sys is the one caller
   that reads the wake count, and it reads exactly the 0 above. Sleep
   success (rc >= 0) returns 0 even if the word changed while asleep:
   Linux does the same for a woken waiter, and every caller rechecks
   the word. wake_any's success means one sleeper woke, returned as 1;
   wake_all reports no count, so the requested count is returned for
   count over 1 (no caller in the tree passes over 1). */

/* Immediate EFAULT early returns the wait has met, exposed so a test
   can read the bound below (ergo_sys_darwin_test.c's test C reads its
   delta across one wait). */
_Atomic uint64_t ergo_sys_futex_efaults;

#if defined(ERGO_FUTEX_TEST_HOOK)
/* Test-only fault seam (ergo_sys_darwin_test.c's test C): when a test
   sets this, it replaces the kernel wait entirely - it returns as
   the kernel would (rc >= 0, or -1 with errno set) without sleeping.
   The Makefile defines ERGO_FUTEX_TEST_HOOK only for the futex
   test's own compile line, so product and hosted objects carry
   neither this symbol nor the branch (nm shows both). */
int (*ergo_sys_futex_test_wait_hook)(_Atomic uint32_t *addr, uint32_t expected);
#endif

enum {
    /* EFAULT retries per wait before it returns as a spurious wake
       (0). The header names EFAULT a transient copyin failure (its
       case 2: valid address, low memory), and one probe once saw it
       twice in a second with the word unchanged - but a retry with no
       bound spins inside the wait for as long as the transient lasts.
       The kernel checks the copyin of the value at the address and
       the consistency of its existing state (size/flags) for it;
       nothing makes an EFAULT sticky once the transient lifts (later
       probes: matched waits succeed at once after an EFAULT). The
       bound is a count, never time: after this many immediate
       EFAULTs the wait returns 0 and its caller rechecks and loops
       (ergo_lock_slow, wait_turn), exactly as for a spurious wake. */
    FUTEX_EFAULT_RETRIES = 3
};

int64_t ergo_sys_futex_wait(_Atomic uint32_t *addr, uint32_t expected) {
    if (atomic_load_explicit(addr, memory_order_seq_cst) != expected) {
        return -(int64_t)ERGO_SYS_EAGAIN;
    }
    uint32_t efaults = 0;
    for (;;) {
        errno = 0;
        int rc;
#if defined(ERGO_FUTEX_TEST_HOOK)
        if (ergo_sys_futex_test_wait_hook != NULL) {
            rc = ergo_sys_futex_test_wait_hook(addr, expected);
        } else {
            rc = os_sync_wait_on_address((void *)addr, expected, sizeof(uint32_t), OS_SYNC_WAIT_ON_ADDRESS_NONE);
        }
#else
        rc = os_sync_wait_on_address((void *)addr, expected, sizeof(uint32_t), OS_SYNC_WAIT_ON_ADDRESS_NONE);
#endif
        if (rc >= 0) {
            return 0;
        }
        int e = errno;
        if (e == EINTR) {
            return -(int64_t)ERGO_SYS_EINTR;
        }
        if (atomic_load_explicit(addr, memory_order_seq_cst) != expected) {
            return -(int64_t)ERGO_SYS_EAGAIN;
        }
        if (e != EFAULT) {
            return -(int64_t)e;
        }
        (void)atomic_fetch_add_explicit(&ergo_sys_futex_efaults, 1, memory_order_relaxed);
        if (++efaults > FUTEX_EFAULT_RETRIES) {
            return 0;
        }
    }
}

int64_t ergo_sys_futex_wake(_Atomic uint32_t *addr, uint32_t count) {
    if (count == 0u) {
        return 0;
    }
    errno = 0;
    int rc = count == 1u ? os_sync_wake_by_address_any((void *)addr, sizeof(uint32_t), OS_SYNC_WAKE_BY_ADDRESS_NONE)
                         : os_sync_wake_by_address_all((void *)addr, sizeof(uint32_t), OS_SYNC_WAKE_BY_ADDRESS_NONE);
    if (rc == 0) {
        return (int64_t)count;
    }
    if (errno == ENOENT) {
        return 0;
    }
    return -(int64_t)errno;
}

#endif /* __APPLE__ */
