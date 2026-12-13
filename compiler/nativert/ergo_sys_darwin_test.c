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
   already asleep must be woken and report 0. Nothing else is lawful. */
#define _GNU_SOURCE
#include <pthread.h>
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
    DEADLINE_SEC = 10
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

int main(void) {
    test_a();
    test_b();
    if (failures != 0) {
        fprintf(stderr, "futex_test: %d failures\n", failures);
        return 1;
    }
    printf("futex_test: all checks passed\n");
    return 0;
}
