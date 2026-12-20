/* ergo_host_clock_test.c: time.Host's monotonic clock (ergo_os.c,
   ergo_time_host_mono) read first by many workers at once, run by make
   test-host-clock-tsan, hosted (TASK_SRCS), once under ThreadSanitizer and
   once without it. HOST_CLOCK_WORKERS threads wait on one release word and
   then make the run's first reads together, so the origin's setting is
   raced as two workers' first std/time reads race it; TSan reports a plain
   word two of them touch with no order between them. Without the sanitizer
   each worker's readings are checked: none below zero, none below the one
   it read before it (a second origin shows as a reading that falls).
   Exit status 0 when every law holds; a broken law writes its name to
   standard error. */
#include "ergo_rt.h"

#include <pthread.h>
#include <stdatomic.h>

int64_t ergo_time_host_mono(void);

#define HOST_CLOCK_WORKERS 8
#define HOST_CLOCK_READS 2000

static int failures;

static void say(const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)s, n);
}

#define LAW(name, cond)                                 \
    do {                                                \
        if (!(cond)) {                                  \
            say("ergo_host_clock_test: " name "\n");   \
            failures++;                                 \
        }                                               \
    } while (0)

static atomic_int host_clock_ready;
static atomic_int host_clock_go;
static atomic_int host_clock_below_zero;
static atomic_int host_clock_fell;

static void *host_clock_worker(void *arg) {
    (void)arg;
    atomic_fetch_add(&host_clock_ready, 1);
    while (atomic_load_explicit(&host_clock_go, memory_order_acquire) == 0) {
    }
    int64_t last = ergo_time_host_mono();
    if (last < 0) {
        atomic_fetch_add(&host_clock_below_zero, 1);
    }
    for (int i = 1; i < HOST_CLOCK_READS; i++) {
        int64_t r = ergo_time_host_mono();
        if (r < 0) {
            atomic_fetch_add(&host_clock_below_zero, 1);
        }
        if (r < last) {
            atomic_fetch_add(&host_clock_fell, 1);
        }
        last = r;
    }
    return NULL;
}

int main(int argc, char **argv, char **envp) {
    ergo_rt_init(argc, argv, envp);
    pthread_t t[HOST_CLOCK_WORKERS];
    int made = 0;
    for (int i = 0; i < HOST_CLOCK_WORKERS; i++) {
        if (pthread_create(&t[i], NULL, host_clock_worker, NULL) == 0) {
            made++;
        }
    }
    LAW("EveryWorkerStarts", made == HOST_CLOCK_WORKERS);
    while (atomic_load(&host_clock_ready) < made) {
    }
    atomic_store_explicit(&host_clock_go, 1, memory_order_release);
    for (int i = 0; i < made; i++) {
        (void)pthread_join(t[i], NULL);
    }
    LAW("NoReadingBelowZero", atomic_load(&host_clock_below_zero) == 0);
    LAW("ReadingsInOrderNeverFall", atomic_load(&host_clock_fell) == 0);
    return failures != 0;
}
