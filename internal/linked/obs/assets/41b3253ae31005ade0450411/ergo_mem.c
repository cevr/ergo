/* The four memory routines a C compiler may call in freestanding code
   (memcpy, memmove, memset, memcmp), for a runtime linked without libc.
   A hosted build takes libc's and does not compile this file. */

#include <stddef.h>
#include <stdint.h>

#if !defined(__x86_64__)
#error "ergo_mem: the freestanding memory routines are x86-64 (rep movsb/stosb); this target is not supported yet"
#endif

void *memcpy(void *restrict dst, const void *restrict src, size_t n) {
    void *d = dst;
    __asm__ volatile("rep movsb" : "+D"(d), "+S"(src), "+c"(n) : : "memory");
    return dst;
}

void *memmove(void *dst, const void *src, size_t n) {
    if ((uintptr_t)dst - (uintptr_t)src >= (uintptr_t)n) {
        void *d = dst;
        __asm__ volatile("rep movsb" : "+D"(d), "+S"(src), "+c"(n) : : "memory");
        return dst;
    }
    uint8_t *d = (uint8_t *)dst + n - 1u;
    const uint8_t *s = (const uint8_t *)src + n - 1u;
    __asm__ volatile("std\n\trep movsb\n\tcld" : "+D"(d), "+S"(s), "+c"(n) : : "memory");
    return dst;
}

void *memset(void *dst, int c, size_t n) {
    void *d = dst;
    __asm__ volatile("rep stosb" : "+D"(d), "+c"(n) : "a"(c) : "memory");
    return dst;
}

int memcmp(const void *a, const void *b, size_t n) {
    const uint8_t *x = (const uint8_t *)a;
    const uint8_t *y = (const uint8_t *)b;
    for (size_t i = 0; i < n; i++) {
        if (x[i] != y[i]) {
            return (int)x[i] - (int)y[i];
        }
    }
    return 0;
}
