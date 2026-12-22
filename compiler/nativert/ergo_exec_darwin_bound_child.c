/* ergo_exec_darwin_bound_child.c: the program ergo_exec_darwin_test.c's
   memory-bound laws run (make test-darwin-exec builds it beside the test).
   It allocates 256 MiB and touches every page: exit 7 when the allocation
   fails, 0 when all of it is there. The laws start it by its path, so they
   need no interpreter: /usr/bin's on macOS may be a stub that opens the
   developer tools' install dialog. */
#include <stddef.h>
#include <stdlib.h>

int main(void) {
    const size_t n = (size_t)256 * 1024 * 1024;
    volatile unsigned char *p = malloc(n);
    if (p == NULL) {
        return 7;
    }
    for (size_t i = 0; i < n; i += 4096) {
        p[i] = 1;
    }
    free((void *)p);
    return 0;
}
