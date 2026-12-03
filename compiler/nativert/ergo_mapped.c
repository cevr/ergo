/* ergo_mapped.c: std/fs's Mapped (runtime/v1/mapped.go) on the native
   backend. A Mapped is a handle (mir KHandle, the t row kind mapped): the
   address of a counted shared cell whose payload starts with its drop
   routine (ergo_handle_drop), then its text, a counted block the cell
   owns. MapText and MapFile make one (MapFile through fs's mapFileHost,
   which reads the file at the call: the text is a copy, never a mapping;
   docs/specs/native-backend/direct-backend.md, Differs from Go on
   purpose). Its PhysicalPath is "", as Go's is for a Mapped of MapFile or
   MapText; MapBounded has no row yet. Close releases nothing: the text
   goes with the cell's last copy. */

#include "ergo_rt.h"

ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

typedef struct ErgoMapped {
    ErgoDropFn drop;
    const uint8_t *text;
    int64_t len;
} ErgoMapped;

/* Dropping a Mapped's cell drops the text block it owns. */
void ergo_mapped_drop_payload(void *h) {
    ErgoMapped *m = (ErgoMapped *)h;
    ergo_rc_drop((void *)m->text, NULL);
}

/* MapText(text): a Mapped holding a copy of text. */
void *ergo_mapped_new(const uint8_t *p, int64_t n) {
    ErgoMapped *m = (ErgoMapped *)ergo_rc_alloc((uint64_t)sizeof(ErgoMapped), 0u, ERGO_RC_FLAG_SHARED);
    ErgoStr s = ergo_host_text(p, n);
    m->drop = ergo_mapped_drop_payload;
    m->text = s.ptr;
    m->len = s.len;
    return m;
}

/* Text(): the text, as a string of its own. */
ErgoStr ergo_mapped_text(void *h) {
    ErgoMapped *m = (ErgoMapped *)h;
    return ergo_host_text(m->text, m->len);
}

/* Size(): the text's length in bytes. */
int64_t ergo_mapped_size(void *h) { return ((ErgoMapped *)h)->len; }

/* PhysicalPath(): "", a Mapped of MapText or MapFile names no file. */
ErgoStr ergo_mapped_physical_path(void *h) {
    (void)h;
    return ergo_host_text((const uint8_t *)"", 0);
}

/* Close(): nothing to release before the cell's last copy goes. */
void ergo_mapped_close(void *h) { (void)h; }

/* Clone(t): a copy of t as a string. */
ErgoStr ergo_mapped_clone(const uint8_t *p, int64_t n) { return ergo_host_text(p, n); }
