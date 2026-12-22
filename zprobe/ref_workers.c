#include "ergo_rt.h"
#include "sched.h"
#include <stdio.h>
#include <stdlib.h>
typedef int64_t (*BoxedFn)(void *clo, const void *arg, void *out);
typedef struct Clo { void *thunk; BoxedFn boxed; void *desc; } Clo;
static int64_t slow(void *clo, const void *arg, void *out) {
    (void)clo;
    int64_t v = *(const int64_t *)arg;
    for (int i = 0; i < 3000; i++) ergo_step();
    *(int64_t *)out = v + 1;
    return 0;
}
static void *ref;
static void one(void *a) { (void)a; Clo c = {0, slow, 0}; ergo_ref_update(ref, &c); }
static void root(void *a) {
    (void)a;
    ErgoFiber *f[16];
    for (int i = 0; i < 16; i++) f[i] = ergo_spawn(one, NULL);
    for (int i = 0; i < 16; i++) (void)ergo_join(f[i]);
    int64_t got = 0;
    ergo_ref_get(&got, ref);
    printf("sum %lld\n", (long long)got);
}
int main(int argc, char **argv) {
    (void)argc;
    int64_t z = 0;
    ref = ergo_ref_new(&ergo_desc_int64, &z);
    ErgoSchedConfig c = {0};
    c.workers = (uint32_t)atoi(argv[1]);
    return ergo_sched_run(&c, root, NULL, NULL);
}
