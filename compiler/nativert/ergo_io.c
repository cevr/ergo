#include "ergo_rt.h"

int64_t ergo_write(int32_t fd, const uint8_t *p, int64_t n) {
    int64_t done = 0;
    while (done < n) {
        int64_t w = ergo_sys_write(fd, p + done, (size_t)(n - done));
        if (w == -ERGO_SYS_EINTR) {
            continue;
        }
        if (w < 0) {
            return done > 0 ? done : -1;
        }
        if (w == 0) {
            break;
        }
        done += w;
    }
    return done;
}
