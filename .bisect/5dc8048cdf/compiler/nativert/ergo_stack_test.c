#define _DEFAULT_SOURCE
#include "ergo_rt.h"
#include "ergo_os.h"

#include <inttypes.h>
#include <stdio.h>
#include <sys/resource.h>

/* Main's stack (NB2-MAIN-STACK, ergo_stack.c), hosted: run as the
   Makefile's test-stack does, under no address-space limit and under
   prlimit --as=64 MiB. The region is 1 GiB, or a quarter of RLIMIT_AS
   when that is smaller, and is one mapping; the limit leaves below it,
   inside the region, twice the deepest runtime C path a call from Ergo
   code takes (20,288 bytes, measured by gcc -fcallgraph-info=su: the
   margin's rule), so the overflow report and the runtime's C run on
   mapped stack that no other mapping shares. */

#define DEEPEST_C_PATH 20288u

int main(void) {
    struct rlimit as;
    if (getrlimit(RLIMIT_AS, &as) != 0) {
        fprintf(stderr, "FAIL getrlimit\n");
        return 1;
    }
    uint64_t reserve = (uint64_t)1 << 30;
    if (as.rlim_cur != RLIM_INFINITY && (uint64_t)as.rlim_cur / 4u < reserve) {
        reserve = ((uint64_t)as.rlim_cur / 4u) & ~(uint64_t)0xfff;
    }
    uint8_t *top = (uint8_t *)ergo_stack_start();
    if (top == NULL) {
        fprintf(stderr, "FAIL no region mapped for a reserve of %" PRIu64 " bytes\n", reserve);
        return 1;
    }
    uint64_t hi = (uint64_t)(uintptr_t)top;
    uint64_t low = hi - reserve;
    int failures = 0;
    uint64_t limit = (uint64_t)ERGO_TB_FIELD(sched).stack_limit;
    if (limit < low + 2u * DEEPEST_C_PATH || limit >= hi) {
        fprintf(stderr, "FAIL limit %" PRIu64 " bytes above the region's low end, want at least %u\n", limit - low, 2u * DEEPEST_C_PATH);
        failures++;
    }
    FILE *maps = fopen("/proc/self/maps", "r");
    uint64_t start = 0, end = 0;
    int found = 0;
    if (maps != NULL) {
        while (fscanf(maps, "%" SCNx64 "-%" SCNx64 "%*[^\n]", &start, &end) == 2) {
            if (start <= hi - 1u && hi - 1u < end) {
                found = 1;
                break;
            }
        }
        fclose(maps);
    }
    if (!found || start > low || end < hi) {
        fprintf(stderr, "FAIL the region [%" PRIx64 ", %" PRIx64 ") is not one mapping\n", low, hi);
        failures++;
    }
    if (failures == 0) {
        printf("stack: reserve %" PRIu64 " bytes, limit %" PRIu64 " above its low end\n", reserve, limit - low);
    }
    return failures == 0 ? 0 : 1;
}
