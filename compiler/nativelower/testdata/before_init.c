/* A program linked with the dev start, which never calls ergo_rt_init:
   its first allocation reads the thread block through a thread pointer of
   0, inside page zero, and traps (compiler/nativeabi/thread.ergo). */
#include "ergo_rt.h"

int main(void) {
    (void)ergo_sys_write(1, "before\n", 7u);
    void *p = ergo_alloc(16u);
    (void)ergo_sys_write(1, "after\n", 6u);
    return p == 0;
}
