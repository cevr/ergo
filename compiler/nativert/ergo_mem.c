/* The four memory routines a C compiler may call in freestanding code
   (memcpy, memmove, memset, memcmp), for a runtime linked without libc.
   A hosted build takes libc's and does not compile this file. */

#include <stddef.h>
#include <stdint.h>

#if defined(__aarch64__)
/* arm64 (NB-5A r7): eight bytes a step while both ends allow, then bytes.
   The loops must not become calls to themselves: GCC's loop-pattern pass
   is off for these functions, and clang, which has no optimize attribute,
   takes no_builtin for the same. */
#if defined(__clang__)
#define ERGO_MEM_FN __attribute__((no_builtin))
#else
#define ERGO_MEM_FN __attribute__((optimize("no-tree-loop-distribute-patterns")))
#endif

ERGO_MEM_FN void *memcpy(void *restrict dst, const void *restrict src, size_t n) {
    uint8_t *d = (uint8_t *)dst;
    const uint8_t *s = (const uint8_t *)src;
    if ((((uintptr_t)d | (uintptr_t)s) & 7u) == 0u) {
        for (; n >= 8u; n -= 8u, d += 8, s += 8) {
            *(uint64_t *)(void *)d = *(const uint64_t *)(const void *)s;
        }
    }
    for (; n > 0u; n--) {
        *d++ = *s++;
    }
    return dst;
}

ERGO_MEM_FN void *memmove(void *dst, const void *src, size_t n) {
    if ((uintptr_t)dst - (uintptr_t)src >= (uintptr_t)n) {
        return memcpy(dst, src, n);
    }
    uint8_t *d = (uint8_t *)dst + n;
    const uint8_t *s = (const uint8_t *)src + n;
    while (n-- > 0u) {
        *--d = *--s;
    }
    return dst;
}

ERGO_MEM_FN void *memset(void *dst, int c, size_t n) {
    uint8_t *d = (uint8_t *)dst;
    if (((uintptr_t)d & 7u) == 0u) {
        uint64_t w = 0x0101010101010101ull * (uint8_t)c;
        for (; n >= 8u; n -= 8u, d += 8) {
            *(uint64_t *)(void *)d = w;
        }
    }
    for (; n > 0u; n--) {
        *d++ = (uint8_t)c;
    }
    return dst;
}
#elif defined(__x86_64__)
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
#else
#error "ergo_mem: the freestanding memory routines are x86-64 and arm64"
#endif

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
