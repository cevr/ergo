#include "ergo_rt.h"

/* The most frames a defect report lists. */
#define ERGO_FRAMES_MAX 64

/*
 * Walks the frame-pointer chain from fp (a frame's saved-frame-pointer
 * slot: [fp] is the caller's fp, [fp+8] the return address, as every
 * native Ergo prologue lays it out) and writes each return address to fd 2
 * as one line "\tpc 0x<hex>\n", innermost first. The walk ends at a null
 * or misaligned fp, at a chain that does not move up the stack, at a zero
 * return address, or after ERGO_FRAMES_MAX frames. The report carries
 * addresses only: the tables of compiler/objfmt/debug name each one's
 * Ergo function and position afterwards (debug.DefectFrames), so the
 * program pays no table and no lookup.
 */
void ergo_frames_report(const void *fp) {
    const uintptr_t *f = (const uintptr_t *)fp;
    for (int i = 0; i < ERGO_FRAMES_MAX && f != NULL; i++) {
        if (((uintptr_t)f & (uintptr_t)7u) != 0u) {
            return;
        }
        uintptr_t ret = f[1];
        if (ret == 0u) {
            return;
        }
        uint8_t line[24];
        int n = 0;
        line[n++] = '\t';
        line[n++] = 'p';
        line[n++] = 'c';
        line[n++] = ' ';
        line[n++] = '0';
        line[n++] = 'x';
        int shift = 60;
        while (shift > 0 && ((ret >> shift) & 15u) == 0u) {
            shift -= 4;
        }
        for (; shift >= 0; shift -= 4) {
            line[n++] = (uint8_t)"0123456789abcdef"[(ret >> shift) & 15u];
        }
        line[n++] = '\n';
        (void)ergo_write(2, line, n);
        const uintptr_t *next = (const uintptr_t *)f[0];
        if (next <= f) {
            return;
        }
        f = next;
    }
}
