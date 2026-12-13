/* The Darwin futex pair's laws (round 2): ergo_sys_futex_wait/wake over
   more distinct addresses than any small fixed table holds, and wakes
   racing first sleeps. A deadline only names a hang: on expiry the
   process prints the incomplete counts and exits 1, so a lost wake
   reads as this test's failure, not as a stuck make.

   Test A: 300 distinct addresses, one sleeper on each, all woken (the
   word is changed before each wake, the usual futex order, and wakes
   repeat until every sleeper reports done, so a wake that merely
   races a sleeper's entry is retried and only a truly lost wake -
   one no later wake for that address delivers - hangs).

   Test B: 8 threads over 600 addresses in turn, 200 seeds. Each
   sleeper publishes itself, then sleeps; the waker spins on that
   publication, changes the word and wakes, so every wake races the
   sleeper's first entry into its wait. A sleeper that loses the race
   sees the changed word and must report -ERGO_SYS_EAGAIN; a sleeper
   already asleep must be woken and report 0. Nothing else is lawful.

   Test C (probe 1's sequence): a wake with no sleeper, then a
   mismatched-value wait, then a matched wait through
   ergo_sys_futex_wait on the same _Atomic word, word unchanged
   throughout. Boundedness is by count, never time: the sleeper
   thread's completion is polled for at most TEST_C_POLLS yields
   (waking periodically), and the EFAULT counter exposed by
   ergo_sys_darwin.c is read before/after. With the test hook
   (ERGO_FUTEX_TEST_HOOK, set only on this test's compile line)
   returning EFAULT without end, the wait must stop after exactly
   4 calls - 3 retries, the 4th EFAULT returns as a spurious wake -
   read back from the hook's count and the counter's delta. The
   raw priming calls are printed,
   not asserted: whether the kernel's compare path answers EFAULT
   that day is the transient the header documents, not ours. */
#define _GNU_SOURCE
#include <errno.h>
#include <os/os_sync_wait_on_address.h>
#include <pthread.h>
#include <sched.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

#include "ergo_rt.h"

enum {
    TEST_A_ADDRS = 300,
    TEST_B_THREADS = 8,
    TEST_B_ADDRS = 600,
    TEST_B_SEEDS = 200,
    DEADLINE_SEC = 10,
    TEST_C_POLLS = 2000000,
    /* 3 EFAULT retries in ergo_sys_darwin.c, plus the EFAULT that
       returns: the most one wait may count. */
    TEST_C_EFAULT_MAX = 4
};

static int failures;

static void nap_ms(long ms) {
    struct timespec ts = {ms / 1000, (ms % 1000) * 1000000L};
    (void)nanosleep(&ts, NULL);
}

/* Polls *counter to target for DEADLINE_SEC; 1 when reached. */
static int await_count(_Atomic int *counter, int target) {
    struct timespec start;
    (void)clock_gettime(CLOCK_MONOTONIC, &start);
    for (;;) {
        if (atomic_load_explicit(counter, memory_order_acquire) >= target) {
            return 1;
        }
        struct timespec now;
        (void)clock_gettime(CLOCK_MONOTONIC, &now);
        long elapsed = (long)(now.tv_sec - start.tv_sec);
        if (elapsed >= DEADLINE_SEC) {
            return 0;
        }
        nap_ms(1);
    }
}

static int rc_lawful(int64_t rc) {
    return rc == 0 || rc == -(int64_t)ERGO_SYS_EAGAIN;
}

/* ---- Test A: 300 addresses at once ---- */

static _Atomic uint32_t a_words[TEST_A_ADDRS];
static _Atomic int a_done;
static int64_t a_rc[TEST_A_ADDRS];

static void *a_sleeper(void *p) {
    int i = (int)(intptr_t)p;
    a_rc[i] = ergo_sys_futex_wait(&a_words[i], 42u);
    (void)atomic_fetch_add_explicit(&a_done, 1, memory_order_release);
    return NULL;
}

static void test_a(void) {
    pthread_t th[TEST_A_ADDRS];
    atomic_store_explicit(&a_done, 0, memory_order_relaxed);
    for (int i = 0; i < TEST_A_ADDRS; i++) {
        atomic_store_explicit(&a_words[i], 42u, memory_order_relaxed);
        a_rc[i] = -1;
        if (pthread_create(&th[i], NULL, a_sleeper, (void *)(intptr_t)i) != 0) {
            fprintf(stderr, "futex_test A: pthread_create %d failed\n", i);
            failures++;
            return;
        }
    }
    /* Change each word, then wake; repeat the wakes (never the store)
       until all sleepers report, or the deadline names the hang. */
    struct timespec start;
    (void)clock_gettime(CLOCK_MONOTONIC, &start);
    for (;;) {
        int done = atomic_load_explicit(&a_done, memory_order_acquire);
        if (done >= TEST_A_ADDRS) {
            break;
        }
        struct timespec now;
        (void)clock_gettime(CLOCK_MONOTONIC, &now);
        if ((long)(now.tv_sec - start.tv_sec) >= DEADLINE_SEC) {
            fprintf(stderr, "futex_test A: HANG: %d of %d sleepers done after %ds (lost wake)\n", done, TEST_A_ADDRS, DEADLINE_SEC);
            failures++;
            _exit(1);
        }
        for (int i = 0; i < TEST_A_ADDRS; i++) {
            atomic_store_explicit(&a_words[i], 43u, memory_order_release);
            (void)ergo_sys_futex_wake(&a_words[i], 1u);
        }
        nap_ms(1);
    }
    for (int i = 0; i < TEST_A_ADDRS; i++) {
        (void)pthread_join(th[i], NULL);
        if (!rc_lawful(a_rc[i])) {
            fprintf(stderr, "futex_test A: sleeper %d rc=%lld, want 0 or %d\n", i, (long long)a_rc[i], -ERGO_SYS_EAGAIN);
            failures++;
        }
    }
    if (failures == 0) {
        printf("futex_test A: %d addresses slept and woke\n", TEST_A_ADDRS);
    }
}

/* ---- Test B: 8 threads, 600 addresses in turn, 200 seeds ---- */

static _Atomic uint32_t b_words[TEST_B_ADDRS];
static _Atomic uint32_t b_started[TEST_B_ADDRS];
static _Atomic int b_next;
static _Atomic int b_done;
static int64_t b_rc[TEST_B_ADDRS];

static void *b_worker(void *p) {
    (void)p;
    for (;;) {
        int i = atomic_fetch_add_explicit(&b_next, 1, memory_order_relaxed);
        if (i >= TEST_B_ADDRS) {
            return NULL;
        }
        atomic_store_explicit(&b_started[i], 1u, memory_order_release);
        b_rc[i] = ergo_sys_futex_wait(&b_words[i], 0u);
        (void)atomic_fetch_add_explicit(&b_done, 1, memory_order_release);
    }
}

static void test_b(void) {
    for (int seed = 0; seed < TEST_B_SEEDS; seed++) {
        atomic_store_explicit(&b_next, 0, memory_order_relaxed);
        atomic_store_explicit(&b_done, 0, memory_order_relaxed);
        for (int i = 0; i < TEST_B_ADDRS; i++) {
            atomic_store_explicit(&b_words[i], 0u, memory_order_relaxed);
            atomic_store_explicit(&b_started[i], 0u, memory_order_relaxed);
            b_rc[i] = -1;
        }
        pthread_t th[TEST_B_THREADS];
        for (int t = 0; t < TEST_B_THREADS; t++) {
            if (pthread_create(&th[t], NULL, b_worker, NULL) != 0) {
                fprintf(stderr, "futex_test B: pthread_create seed %d failed\n", seed);
                failures++;
                return;
            }
        }
        for (int i = 0; i < TEST_B_ADDRS; i++) {
            while (atomic_load_explicit(&b_started[i], memory_order_acquire) == 0u) {
                /* spin: the sleeper publishes just before its wait */
            }
            atomic_store_explicit(&b_words[i], 1u, memory_order_release);
            (void)ergo_sys_futex_wake(&b_words[i], 1u);
        }
        if (!await_count(&b_done, TEST_B_ADDRS)) {
            int done = atomic_load_explicit(&b_done, memory_order_acquire);
            fprintf(stderr, "futex_test B: HANG at seed %d: %d of %d done after %ds (lost wake)\n", seed, done, TEST_B_ADDRS, DEADLINE_SEC);
            failures++;
            _exit(1);
        }
        for (int t = 0; t < TEST_B_THREADS; t++) {
            (void)pthread_join(th[t], NULL);
        }
        for (int i = 0; i < TEST_B_ADDRS; i++) {
            if (!rc_lawful(b_rc[i])) {
                fprintf(stderr, "futex_test B: seed %d addr %d rc=%lld, want 0 or %d\n", seed, i, (long long)b_rc[i], -ERGO_SYS_EAGAIN);
                failures++;
            }
        }
        if (failures != 0) {
            return;
        }
    }
    printf("futex_test B: %d seeds over %d addresses on %d threads\n", TEST_B_SEEDS, TEST_B_ADDRS, TEST_B_THREADS);
}

/* ---- Test C: probe 1's sequence, bounded by count ---- */

/* The EFAULT count ergo_sys_darwin.c exposes: one per immediate
   EFAULT early return its wait retries or returns on. */
extern _Atomic uint64_t ergo_sys_futex_efaults;

/* The test-only fault seam (defined in ergo_sys_darwin.c only under
   ERGO_FUTEX_TEST_HOOK, which the Makefile sets on this test's own
   compile line): c_efault_always makes the wait's kernel call fail
   EFAULT without end, so the wait's own bound must stop it - after
   exactly 4 calls (3 retries + the returning EFAULT), read back
   below from this counter and from ergo_sys_futex_efaults. No time. */
#if defined(ERGO_FUTEX_TEST_HOOK)
extern int (*ergo_sys_futex_test_wait_hook)(_Atomic uint32_t *addr, uint32_t expected);
#endif
static uint64_t c_hook_calls;

static int c_efault_always(_Atomic uint32_t *addr, uint32_t expected) {
    (void)addr;
    (void)expected;
    c_hook_calls++;
    errno = EFAULT;
    return -1;
}

static _Atomic uint32_t c_word = 7u;
static _Atomic int c_done;
static int64_t c_rc;

static void *c_sleeper(void *p) {
    (void)p;
    c_rc = ergo_sys_futex_wait(&c_word, 7u);
    atomic_store_explicit(&c_done, 1, memory_order_release);
    return NULL;
}

static void test_c(void) {
    /* Probe 1's priming, raw: wake with no sleeper, then a wait whose
       expected value differs from the word. On probe 1's day both
       calls answered -1/EFAULT at once, word unchanged, nothing
       blocked; the header names that a transient copyin failure.
       Printed here, asserted only for the word staying 7. */
    errno = 0;
    int rw = os_sync_wake_by_address_any((void *)&c_word, sizeof(uint32_t), OS_SYNC_WAKE_BY_ADDRESS_NONE);
    int ew = errno;
    errno = 0;
    int rm = os_sync_wait_on_address((void *)&c_word, 8u, sizeof(uint32_t), OS_SYNC_WAIT_ON_ADDRESS_NONE);
    int em = errno;
    uint32_t w = atomic_load_explicit(&c_word, memory_order_seq_cst);
    printf("futex_test C prime: wake rc=%d errno=%d mismatch rc=%d errno=%d word=%u\n", rw, ew, rm, em, (unsigned)w);
    if (w != 7u) {
        fprintf(stderr, "futex_test C: word changed to %u under priming\n", (unsigned)w);
        failures++;
        return;
    }
    uint64_t before = atomic_load_explicit(&ergo_sys_futex_efaults, memory_order_seq_cst);
    c_hook_calls = 0;
#if defined(ERGO_FUTEX_TEST_HOOK)
    ergo_sys_futex_test_wait_hook = c_efault_always;
#endif
    atomic_store_explicit(&c_done, 0, memory_order_relaxed);
    c_rc = -1;
    pthread_t th;
    if (pthread_create(&th, NULL, c_sleeper, NULL) != 0) {
        fprintf(stderr, "futex_test C: pthread_create failed\n");
        failures++;
        return;
    }
    int done = 0;
    for (uint64_t i = 0; i < (uint64_t)TEST_C_POLLS; i++) {
        if (atomic_load_explicit(&c_done, memory_order_acquire) != 0) {
            done = 1;
            break;
        }
        if ((i % 10000u) == 0u) {
            (void)os_sync_wake_by_address_any((void *)&c_word, sizeof(uint32_t), OS_SYNC_WAKE_BY_ADDRESS_NONE);
        }
        (void)sched_yield();
    }
    if (!done) {
        fprintf(stderr, "futex_test C: SPIN: wait did not return within %d polls (hook calls so far %llu; unbounded EFAULT retry?)\n", TEST_C_POLLS, (unsigned long long)c_hook_calls);
        failures++;
        _exit(1);
    }
    (void)pthread_join(th, NULL);
#if defined(ERGO_FUTEX_TEST_HOOK)
    ergo_sys_futex_test_wait_hook = NULL;
#endif
    uint64_t delta = atomic_load_explicit(&ergo_sys_futex_efaults, memory_order_seq_cst) - before;
    if (c_rc != 0) {
        fprintf(stderr, "futex_test C: rc=%lld, want 0 (spurious wake at the EFAULT bound)\n", (long long)c_rc);
        failures++;
    }
#if defined(ERGO_FUTEX_TEST_HOOK)
    /* Endless EFAULT through the hook: the wait must stop after
       exactly TEST_C_EFAULT_MAX calls (3 retries + the return). */
    if (c_hook_calls != (uint64_t)TEST_C_EFAULT_MAX) {
        fprintf(stderr, "futex_test C: hook calls=%llu, want exactly %d\n", (unsigned long long)c_hook_calls, TEST_C_EFAULT_MAX);
        failures++;
    }
    if (delta != (uint64_t)TEST_C_EFAULT_MAX) {
        fprintf(stderr, "futex_test C: EFAULT counter delta=%llu, want exactly %d\n", (unsigned long long)delta, TEST_C_EFAULT_MAX);
        failures++;
    }
#else
    if (delta > (uint64_t)TEST_C_EFAULT_MAX) {
        fprintf(stderr, "futex_test C: EFAULT counter delta=%llu past bound %d\n", (unsigned long long)delta, TEST_C_EFAULT_MAX);
        failures++;
    }
#endif
    if (failures == 0) {
        printf("futex_test C: endless EFAULT stopped at the bound: hook calls=%llu counter delta=%llu (bound %d)\n", (unsigned long long)c_hook_calls, (unsigned long long)delta, TEST_C_EFAULT_MAX);
    }
}

int main(void) {
    test_a();
    test_b();
    test_c();
    if (failures != 0) {
        fprintf(stderr, "futex_test: %d failures\n", failures);
        return 1;
    }
    printf("futex_test: all checks passed\n");
    return 0;
}
