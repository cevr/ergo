/* ergo_mapped.c: std/fs's Mapped (runtime/v1/mapped.go) on the native
   backend. A Mapped is a handle (mir KHandle, the t row kind mapped): the
   address of a counted shared cell whose payload starts with its drop
   routine (ergo_handle_drop), then its text, a counted block the cell
   owns. MapText and MapFile make one (MapFile through fs's mapFileHost,
   which reads the file at the call: the text is a copy, never a mapping;
   docs/specs/native-backend/direct-backend.md, Differs from Go on
   purpose), and so does MapBounded (fs's mapBoundedHost, through
   ergo_mapped_of): its Mapped keeps the file's device, inode and physical
   path, which SameAs and PhysicalPath read. A Mapped of MapText or MapFile
   keeps none: its PhysicalPath is "", as Go's is. Close of a Mapped of
   MapBounded drops the text, once, for every copy of the handle
   (runtime/v1's Mapped.Close unmaps): Text is "" and Size 0 after it,
   while the identity and path stay. A Mapped of MapText keeps its text,
   as Go's does. */

#include "ergo_rt.h"
#include "ergo_sysno.h"

ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

typedef struct ErgoMapped {
    ErgoDropFn drop;
    const uint8_t *text;
    int64_t len;
    /* MapBounded's alone: the physical path (a block the cell owns, or
       NULL), and the file's identity when known is 1. */
    const uint8_t *phys;
    int64_t phys_len;
    int64_t known;
    int64_t dev;
    int64_t ino;
} ErgoMapped;

/* FSHostMappedID's results: whether m keeps an identity, its device and
   inode. */
typedef struct ErgoMappedID {
    int64_t known;
    int64_t dev;
    int64_t ino;
} ErgoMappedID;

/* Dropping a Mapped's cell drops the text and path blocks it owns. */
void ergo_mapped_drop_payload(void *h) {
    ErgoMapped *m = (ErgoMapped *)h;
    ergo_rc_drop((void *)m->text, NULL);
    if (m->phys != NULL) {
        ergo_rc_drop((void *)m->phys, NULL);
    }
}

/* MapText(text): a Mapped holding a copy of text. */
void *ergo_mapped_new(const uint8_t *p, int64_t n) {
    ErgoMapped *m = (ErgoMapped *)ergo_rc_alloc((uint64_t)sizeof(ErgoMapped), 0u, ERGO_RC_FLAG_SHARED);
    ErgoStr s = ergo_host_text(p, n);
    m->drop = ergo_mapped_drop_payload;
    m->text = s.ptr;
    m->len = s.len;
    m->phys = NULL;
    m->phys_len = 0;
    m->known = 0;
    m->dev = 0;
    m->ino = 0;
    return m;
}

/* FSHostMappedOf(text, dev, ino, phys): a Mapped holding a copy of text
   that keeps the identity and physical path of the file it was read from
   (fs's mapBoundedHost). */
void *ergo_mapped_of(const uint8_t *p, int64_t n, int64_t dev, int64_t ino, const uint8_t *pp, int64_t pn) {
    ErgoMapped *m = (ErgoMapped *)ergo_mapped_new(p, n);
    ErgoStr ph = ergo_host_text(pp, pn);
    m->phys = ph.ptr;
    m->phys_len = ph.len;
    m->known = 1;
    m->dev = dev;
    m->ino = ino;
    return m;
}

/* FSHostMappedID(m): the identity m keeps. */
ErgoMappedID ergo_mapped_id(void *h) {
    ErgoMapped *m = (ErgoMapped *)h;
    ErgoMappedID r;
    r.known = m->known;
    r.dev = m->dev;
    r.ino = m->ino;
    return r;
}

/* Text(): the text, as a string of its own. */
ErgoStr ergo_mapped_text(void *h) {
    ErgoMapped *m = (ErgoMapped *)h;
    return ergo_host_text(m->text, m->len);
}

/* Size(): the text's length in bytes. */
int64_t ergo_mapped_size(void *h) { return ((ErgoMapped *)h)->len; }

/* PhysicalPath(): the path MapBounded kept, "" for a Mapped of MapText or
   MapFile, which names no file. */
ErgoStr ergo_mapped_physical_path(void *h) {
    ErgoMapped *m = (ErgoMapped *)h;
    return ergo_host_text(m->phys, m->phys_len);
}

/* Close(): a Mapped of a file (MapBounded's, known 1) drops its text
   now, as Go's unmap does; a second Close finds none. A Mapped of
   MapText keeps its text, as Go's (no mapping to release). */
void ergo_mapped_close(void *h) {
    ErgoMapped *m = (ErgoMapped *)h;
    if (!m->known) {
        return;
    }
    const uint8_t *t = m->text;
    m->text = NULL;
    m->len = 0;
    ergo_rc_drop((void *)t, NULL);
}

/* Clone(t): a copy of t as a string. */
ErgoStr ergo_mapped_clone(const uint8_t *p, int64_t n) { return ergo_host_text(p, n); }

#if defined(__linux__) && (defined(__x86_64__) || defined(__aarch64__))

/* Anonymous shared memory (fs.Shm on the native route): a memfd_create
   descriptor and its MAP_SHARED read-write mapping, sized by ftruncate.
   The handle is a counted shared cell whose first word drops it. */
typedef struct ErgoShm {
    ErgoDropFn drop;
    int64_t fd;
    uint8_t *map;
    int64_t size;
    int64_t closed;
} ErgoShm;

enum {
    SHM_EBADF = 9,
    SHM_EINVAL = 22,
    SHM_PROT_RW = 3,
    SHM_MAP_SHARED = 1,
    SHM_F_DUPFD_CLOEXEC = 1030,
    SHM_MFD_CLOEXEC = 1
};

static uint8_t *shm_map(int64_t fd, int64_t size, int64_t *err) {
    int64_t r = ergo_sys_call6(ERGO_NR_MMAP, 0, size, SHM_PROT_RW, SHM_MAP_SHARED, fd, 0);
    if (r < 0 && r > -4096) {
        *err = -r;
        return NULL;
    }
    if (r == 0) {
        *err = SHM_EINVAL;
        return NULL;
    }
    *err = 0;
    return (uint8_t *)(uintptr_t)r;
}

static void shm_release(ErgoShm *s) {
    if (s->closed) {
        return;
    }
    if (s->map != NULL && s->size > 0) {
        (void)ergo_sys_munmap(s->map, (size_t)s->size);
    }
    if (s->fd >= 0) {
        (void)ergo_sys_close((int32_t)s->fd);
    }
    s->map = NULL;
    s->size = 0;
    s->fd = -1;
    s->closed = 1;
}

static void shm_drop_payload(void *h) {
    shm_release((ErgoShm *)h);
}

/* Create(size): a fresh memfd of size bytes mapped shared read-write, or
   NULL when any step fails. */
void *ergo_shm_create(int64_t size) {
    if (size <= 0) {
        return NULL;
    }
    static const char name[] = "ergo-shm";
    int64_t fd = ergo_sys_call6(ERGO_NR_MEMFD_CREATE, (int64_t)(uintptr_t)name, SHM_MFD_CLOEXEC, 0, 0, 0, 0);
    if (fd < 0) {
        return NULL;
    }
    int64_t tr = ergo_sys_call6(ERGO_NR_FTRUNCATE, fd, size, 0, 0, 0, 0);
    if (tr != 0) {
        (void)ergo_sys_close((int32_t)fd);
        return NULL;
    }
    int64_t me = 0;
    uint8_t *map = shm_map(fd, size, &me);
    if (map == NULL) {
        (void)ergo_sys_close((int32_t)fd);
        return NULL;
    }
    ErgoShm *s = (ErgoShm *)ergo_rc_alloc((uint64_t)sizeof(ErgoShm), 0u, ERGO_RC_FLAG_SHARED);
    if (s == NULL) {
        (void)ergo_sys_munmap(map, (size_t)size);
        (void)ergo_sys_close((int32_t)fd);
        return NULL;
    }
    s->drop = shm_drop_payload;
    s->fd = fd;
    s->map = map;
    s->size = size;
    s->closed = 0;
    return s;
}

/* Resize(size): unmap the old view, ftruncate the descriptor to size, and
   map the new size shared read-write; 0 or a negated errno. */
int64_t ergo_shm_resize(void *h, int64_t size) {
    ErgoShm *s = (ErgoShm *)h;
    if (s == NULL || s->closed) {
        return -SHM_EBADF;
    }
    if (size <= 0) {
        return -SHM_EINVAL;
    }
    if (s->map != NULL && s->size > 0) {
        (void)ergo_sys_munmap(s->map, (size_t)s->size);
    }
    s->map = NULL;
    s->size = 0;
    int64_t tr = ergo_sys_call6(ERGO_NR_FTRUNCATE, s->fd, size, 0, 0, 0, 0);
    if (tr != 0) {
        return tr < 0 ? tr : -SHM_EINVAL;
    }
    int64_t me = 0;
    uint8_t *map = shm_map(s->fd, size, &me);
    if (map == NULL) {
        return -me;
    }
    s->map = map;
    s->size = size;
    return 0;
}

/* DupFD(): a close-on-exec duplicate of the mapping's descriptor, or a
   negated errno. */
int64_t ergo_shm_fd(void *h) {
    ErgoShm *s = (ErgoShm *)h;
    if (s == NULL || s->closed) {
        return -SHM_EBADF;
    }
    return ergo_sys_call6(ERGO_NR_FCNTL, s->fd, SHM_F_DUPFD_CLOEXEC, 0, 0, 0, 0);
}

/* Write(off, p): copies n bytes of p into the mapping at off; 0 or a
   negated errno. */
int64_t ergo_shm_write(void *h, int64_t off, const uint8_t *p, int64_t n) {
    ErgoShm *s = (ErgoShm *)h;
    if (s == NULL || s->closed) {
        return -SHM_EBADF;
    }
    if (off < 0 || n < 0 || off > s->size || n > s->size - off) {
        return -SHM_EINVAL;
    }
    if (n > 0 && p == NULL) {
        return -SHM_EINVAL;
    }
    if (n > 0) {
        __builtin_memcpy(s->map + off, p, (size_t)n);
    }
    return 0;
}

/* WriteBGRA(x, y, cols, rows, src, src_stride, dst_stride): copies a
   cols x rows RGBA rectangle from src into the mapping at pixel (x, y),
   rows src_stride bytes apart in src and dst_stride bytes apart in the
   mapping, writing each pixel as [B,G,R,A]; 0 or a negated errno. */
int64_t ergo_shm_write_bgra(void *h, int64_t x, int64_t y, int64_t cols, int64_t rows, const uint8_t *src, int64_t src_stride, int64_t dst_stride) {
    ErgoShm *s = (ErgoShm *)h;
    if (s == NULL || s->closed) {
        return -SHM_EBADF;
    }
    if (x < 0 || y < 0 || cols < 0 || rows < 0 || src_stride < 0 || dst_stride <= 0) {
        return -SHM_EINVAL;
    }
    if (cols == 0 || rows == 0) {
        return 0;
    }
    if (src == NULL) {
        return -SHM_EINVAL;
    }
    if (cols > src_stride / 4 || cols > dst_stride / 4 || x > dst_stride / 4 - cols) {
        return -SHM_EINVAL;
    }
    int64_t max_rows = s->size / dst_stride;
    if (y > max_rows || rows > max_rows - y) {
        return -SHM_EINVAL;
    }
    for (int64_t r = 0; r < rows; r++) {
        const uint8_t *sp = src + r * src_stride;
        uint8_t *dp = s->map + (y + r) * dst_stride + x * 4;
        for (int64_t c = 0; c < cols; c++) {
            dp[0] = sp[2];
            dp[1] = sp[1];
            dp[2] = sp[0];
            dp[3] = sp[3];
            sp += 4;
            dp += 4;
        }
    }
    return 0;
}

/* Read(off, p): copies n bytes of the mapping at off into p; 0 or a
   negated errno. */
int64_t ergo_shm_read(void *h, int64_t off, uint8_t *p, int64_t n) {
    ErgoShm *s = (ErgoShm *)h;
    if (s == NULL || s->closed) {
        return -SHM_EBADF;
    }
    if (off < 0 || n < 0 || off > s->size || n > s->size - off) {
        return -SHM_EINVAL;
    }
    if (n > 0 && p == NULL) {
        return -SHM_EINVAL;
    }
    if (n > 0) {
        __builtin_memcpy(p, s->map + off, (size_t)n);
    }
    return 0;
}

/* Close(): unmaps and closes the descriptor once; a second Close does
   nothing, and the cell's drop closes one Close did not. */
void ergo_shm_close(void *h) {
    if (h != NULL) {
        shm_release((ErgoShm *)h);
    }
}

#endif /* __linux__ x86_64/aarch64 */
