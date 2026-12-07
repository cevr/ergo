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
   keeps none: its PhysicalPath is "", as Go's is. Close releases nothing:
   the text goes with the cell's last copy. */

#include "ergo_rt.h"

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

/* Close(): nothing to release before the cell's last copy goes. */
void ergo_mapped_close(void *h) { (void)h; }

/* Clone(t): a copy of t as a string. */
ErgoStr ergo_mapped_clone(const uint8_t *p, int64_t n) { return ergo_host_text(p, n); }
