/* The Darwin system layer: ergo_sys.c's interface (ergo_rt.h) over
   libSystem. macOS has no stable system-call numbers a program may make,
   so every operation is the C library call of the same name. The futex
   pair has no libSystem counterpart: it is a pthread mutex and condition
   per waited address, in a small fixed table, with a waiter's check and
   its sleep under the slot's mutex so a wake cannot be lost between
   them. On any other target this file is empty, so a build may list it
   beside ergo_sys.c (the Makefile's SRCS and FREE_SRCS do). */
#if defined(__APPLE__)
#include "ergo_rt.h"

#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <sys/mman.h>
#include <sys/resource.h>
#include <unistd.h>

enum {
    FUTEX_SLOTS = 256,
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

/* ---- The futex pair, over a mutex and condition per address ---- */

typedef struct FutexSlot {
    _Atomic uint32_t *addr;
    pthread_mutex_t mu;
    pthread_cond_t cv;
    uint32_t waiters;
    bool ready;
} FutexSlot;

static pthread_mutex_t g_futex_mu = PTHREAD_MUTEX_INITIALIZER;
static FutexSlot g_futex[FUTEX_SLOTS];

static FutexSlot *futex_slot(_Atomic uint32_t *addr, bool create) {
    FutexSlot *empty = NULL;
    FutexSlot *evict = NULL;
    pthread_mutex_lock(&g_futex_mu);
    for (int i = 0; i < FUTEX_SLOTS; i++) {
        FutexSlot *s = &g_futex[i];
        if (s->addr == addr) {
            pthread_mutex_unlock(&g_futex_mu);
            return s;
        }
        if (s->addr == NULL && empty == NULL) {
            empty = s;
        } else if (s->addr != NULL && s->waiters == 0u && evict == NULL) {
            evict = s;
        }
    }
    FutexSlot *s = create ? (empty != NULL ? empty : evict) : NULL;
    if (s == NULL) {
        pthread_mutex_unlock(&g_futex_mu);
        return NULL;
    }
    if (!s->ready) {
        (void)pthread_mutex_init(&s->mu, NULL);
        (void)pthread_cond_init(&s->cv, NULL);
        s->ready = true;
    }
    s->addr = addr;
    s->waiters = 0u;
    pthread_mutex_unlock(&g_futex_mu);
    return s;
}

int64_t ergo_sys_futex_wait(_Atomic uint32_t *addr, uint32_t expected) {
    if (atomic_load_explicit(addr, memory_order_seq_cst) != expected) {
        return -(int64_t)ERGO_SYS_EAGAIN;
    }
    FutexSlot *s = futex_slot(addr, true);
    if (s == NULL) {
        return -(int64_t)ENOMEM;
    }
    pthread_mutex_lock(&s->mu);
    while (atomic_load_explicit(addr, memory_order_seq_cst) == expected) {
        s->waiters++;
        (void)pthread_cond_wait(&s->cv, &s->mu);
        s->waiters--;
    }
    pthread_mutex_unlock(&s->mu);
    return 0;
}

int64_t ergo_sys_futex_wake(_Atomic uint32_t *addr, uint32_t count) {
    FutexSlot *s = futex_slot(addr, false);
    if (s == NULL) {
        return 0;
    }
    pthread_mutex_lock(&s->mu);
    /* The slot may have been claimed for another address since the
       lookup; signalling it then is a harmless spurious wake, which
       every waiter rechecks against its own address. */
    uint32_t n = count < s->waiters ? count : s->waiters;
    for (uint32_t i = 0; i < n; i++) {
        (void)pthread_cond_signal(&s->cv);
    }
    pthread_mutex_unlock(&s->mu);
    return (int64_t)n;
}

#endif /* __APPLE__ */
