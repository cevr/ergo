/* sched_driver.c's scope: two tasks, one sleeping on the worker's timer
   heap, ended by ergo_scope_end; the sum of their values, or 0. */
#include "scope.h"

uint64_t driver_scope(void);

static uint32_t task(void *env, uint64_t *value, uint64_t *failure) {
    (void)failure;
    ErgoIoResult r = ergo_sleep(1000u * (uint64_t)(uintptr_t)env);
    *value = (uint64_t)(uintptr_t)env;
    return r.status == ERGO_IO_OK ? ERGO_OK : ergo_check();
}

uint64_t driver_scope(void) {
    ErgoScope s;
    ergo_scope_open(&s, false);
    ErgoTask *a = ergo_sched_go(&s, "a", task, (void *)(uintptr_t)3u);
    ErgoTask *b = ergo_sched_go(&s, "b", task, (void *)(uintptr_t)4u);
    uint64_t va = 0, vb = 0, f = 0;
    uint32_t sa = ergo_task_wait(a, &va, &f);
    uint32_t sb = ergo_task_wait(b, &vb, &f);
    uint32_t st = ergo_scope_end(&s, ERGO_OK, &f);
    return sa == ERGO_OK && sb == ERGO_OK && st == ERGO_OK ? va + vb : 0u;
}
