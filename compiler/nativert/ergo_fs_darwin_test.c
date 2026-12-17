/* ergo_fs.c over ergo_sys_fs_darwin.c on macOS: each fs host primitive
   std fs's native bodies call, run in a fresh folder of the temp
   directory, answers what Go's runtime/v1 twin answers on darwin (the
   errno is Darwin's: ENAMETOOLONG 63, ENOTEMPTY 66). Folder reads cross
   several getdents64 buffers and pages, so a cursor that skips or
   repeats an entry fails; stat fields are checked against stat(2). */
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/file.h>
#include <sys/param.h>
#include <sys/stat.h>
#include <unistd.h>

#include "ergo_rt.h"

typedef struct ErgoHostText {
    ErgoStr v;
    int64_t err;
} ErgoHostText;
typedef struct ErgoHostNames {
    ErgoSlice v;
    int64_t err;
} ErgoHostNames;
typedef struct ErgoHostStat {
    int64_t size;
    int64_t mode;
    int64_t dev;
    int64_t ino;
    int64_t err;
} ErgoHostStat;
typedef struct ErgoHostConfined {
    ErgoStr v;
    int64_t ok;
} ErgoHostConfined;
typedef struct ErgoHostBounded {
    ErgoStr text;
    int64_t size;
    int64_t mode;
    int64_t dev;
    int64_t ino;
    ErgoStr phys;
    int64_t err;
} ErgoHostBounded;
typedef struct ErgoHostClone {
    int64_t err;
    int64_t stage;
} ErgoHostClone;
typedef struct ErgoHostEntry {
    ErgoSlice f;
    int64_t err;
    ErgoStr reason;
} ErgoHostEntry;
typedef struct ErgoHostPage {
    ErgoSlice names;
    ErgoSlice f;
    int64_t next;
    int64_t more;
    int64_t err;
    ErgoStr ename;
    ErgoStr reason;
} ErgoHostPage;
typedef struct ErgoHostResolved {
    ErgoStr v;
    int64_t err;
    ErgoStr reason;
} ErgoHostResolved;
typedef struct ErgoHostDone {
    int64_t err;
    ErgoStr reason;
} ErgoHostDone;
typedef struct ErgoHostLock {
    int64_t n;
    int64_t err;
    bool gate;
    ErgoStr reason;
} ErgoHostLock;
typedef struct ErgoRootOpen {
    void *h;
    int64_t err;
    ErgoStr reason;
} ErgoRootOpen;
typedef struct ErgoRootText {
    ErgoStr v;
    int64_t err;
    ErgoStr reason;
} ErgoRootText;
typedef struct ErgoRootNames {
    ErgoSlice v;
    int64_t err;
    ErgoStr reason;
} ErgoRootNames;
typedef struct ErgoRootStat {
    int64_t size;
    int64_t mode;
    int64_t err;
    ErgoStr reason;
} ErgoRootStat;

ErgoHostText ergo_fs_read_file(const uint8_t *p, int64_t n);
ErgoHostBounded ergo_fs_open_bounded(const uint8_t *p, int64_t n, int64_t limit);
ErgoHostStat ergo_fs_stat(const uint8_t *p, int64_t n);
ErgoHostStat ergo_fs_lstat(const uint8_t *p, int64_t n);
ErgoHostNames ergo_fs_read_dir(const uint8_t *p, int64_t n);
ErgoHostConfined ergo_fs_confine(const uint8_t *root, int64_t rn, const uint8_t *p, int64_t n);
int64_t ergo_fs_mkdir(const uint8_t *p, int64_t n, int64_t perm);
int64_t ergo_fs_remove(const uint8_t *p, int64_t n);
int64_t ergo_fs_rename(const uint8_t *p, int64_t n, const uint8_t *q, int64_t m);
int64_t ergo_fs_exchange(const uint8_t *p, int64_t n, const uint8_t *q, int64_t m);
ErgoHostClone ergo_fs_clone(const uint8_t *p, int64_t n, const uint8_t *q, int64_t m);
int64_t ergo_fs_write_file(const uint8_t *p, int64_t n, const uint8_t *t, int64_t tn, int64_t perm, int64_t how);
ErgoHostEntry ergo_fs_lstat_entry(const uint8_t *p, int64_t n);
ErgoHostPage ergo_fs_dir_page(const uint8_t *p, int64_t n, int64_t from, int64_t limit);
ErgoHostResolved ergo_fs_resolve(const uint8_t *p, int64_t n);
ErgoHostResolved ergo_fs_readlink(const uint8_t *p, int64_t n);
ErgoHostDone ergo_fs_symlink(const uint8_t *tp, int64_t tn, const uint8_t *p, int64_t n);
ErgoHostLock ergo_fs_lock(const uint8_t *p, int64_t n, int64_t wait);
void ergo_fs_unlock(int64_t n);
ErgoRootOpen ergo_root_open(const uint8_t *p, int64_t n);
void ergo_root_close(void *h);
ErgoRootText ergo_root_read_file(void *h, const uint8_t *p, int64_t n);
ErgoRootNames ergo_root_read_dir(void *h, const uint8_t *p, int64_t n);
ErgoHostDone ergo_root_remove_all(void *h, const uint8_t *p, int64_t n);
ErgoRootStat ergo_root_stat(void *h, const uint8_t *p, int64_t n, bool follow);

enum {
    /* Entries enough, with names long enough, that one folder spans
       several 8192-byte getdents64 reads. */
    MANY = 300,
    PAGE = 7
};

static int failures;
static char base[MAXPATHLEN];

#define CHECK(cond, ...)                                                                   \
    do {                                                                                   \
        if (!(cond)) {                                                                     \
            failures++;                                                                    \
            fprintf(stderr, "FAIL %s:%d: %s: ", __FILE__, __LINE__, #cond);                \
            fprintf(stderr, __VA_ARGS__);                                                  \
            fprintf(stderr, "\n");                                                         \
        }                                                                                  \
    } while (0)

/* base/rel, in a static ring so a check may hold a few at once. */
static const char *at(const char *rel) {
    static char ring[8][MAXPATHLEN];
    static int k;
    char *o = ring[k++ % 8];
    snprintf(o, MAXPATHLEN, "%s/%s", base, rel);
    return o;
}

#define S(s) (const uint8_t *)(s), (int64_t)strlen(s)

static bool str_is(ErgoStr s, const char *want) {
    return s.len == (int64_t)strlen(want) && memcmp(s.ptr, want, (size_t)s.len) == 0;
}

static bool text_is(const char *path, const char *want) {
    ErgoHostText t = ergo_fs_read_file(S(path));
    return t.err == 0 && str_is(t.v, want);
}

static void many_name(char *out, size_t n, int i) {
    snprintf(out, n, "entry-with-a-rather-long-name-to-fill-buffers-%04d", i);
}

static void test_files(void) {
    const char *a = at("a.txt");
    CHECK(ergo_fs_write_file(S(a), S("hello"), 0644, 0) == 0, "write");
    CHECK(text_is(a, "hello"), "read back");
    CHECK(ergo_fs_write_file(S(a), S(" world"), 0, 2) == 0, "append");
    CHECK(text_is(a, "hello world"), "appended");
    CHECK(ergo_fs_write_file(S(a), S("hello world"), 0600, 1) == 0, "write mode");
    struct stat s;
    CHECK(stat(a, &s) == 0 && (s.st_mode & 0777) == 0600, "mode %o", s.st_mode & 0777);

    ErgoHostStat hs = ergo_fs_stat(S(a));
    CHECK(hs.err == 0 && hs.size == 11 && (hs.mode & S_IFMT) == S_IFREG, "stat %lld %llo", (long long)hs.size, (long long)hs.mode);
    CHECK(hs.ino == (int64_t)s.st_ino && hs.dev == (int64_t)s.st_dev, "stat ids");
    CHECK(ergo_fs_stat(S(at("absent"))).err == ENOENT, "absent stat");
    CHECK(ergo_fs_read_file(S(at("absent"))).err == ENOENT, "absent read");

    /* A path past MAXPATHLEN is Darwin's ENAMETOOLONG (63, Linux's 36),
       whether the kernel or ergo_fs.c's own check refuses it. */
    static char longp[5000];
    memset(longp, 'x', sizeof longp - 1);
    longp[0] = '/';
    CHECK(ergo_fs_read_file(S(longp)).err == ENAMETOOLONG, "long path %lld", (long long)ergo_fs_read_file(S(longp)).err);

    ErgoHostEntry e = ergo_fs_lstat_entry(S(a));
    int64_t *f = (int64_t *)e.f.ptr;
    CHECK(e.err == 0, "entry %lld", (long long)e.err);
    CHECK(f[0] == 0 && f[1] == 11, "entry kind/size");
    CHECK(f[2] == (int64_t)s.st_blocks * 512, "entry blocks");
    CHECK(f[3] == s.st_mtimespec.tv_sec && f[4] == s.st_mtimespec.tv_nsec, "entry mtime");
    CHECK(f[5] == s.st_atimespec.tv_sec && f[6] == s.st_atimespec.tv_nsec, "entry atime");
    CHECK(f[7] == s.st_nlink && f[8] == (int64_t)s.st_dev && f[9] == (int64_t)s.st_ino, "entry ids");

    /* The physical path of the open file (Go's physicalPath on darwin:
       F_GETPATH), not the name as given. */
    ErgoHostBounded b = ergo_fs_open_bounded(S(a), 100);
    CHECK(b.err == 0 && str_is(b.text, "hello world") && str_is(b.phys, a), "bounded phys %.*s", (int)b.phys.len, (const char *)b.phys.ptr);
}

static void test_dirs(void) {
    const char *d = at("d");
    CHECK(ergo_fs_mkdir(S(d), 0755) == 0, "mkdir");
    CHECK(ergo_fs_mkdir(S(d), 0755) == EEXIST, "mkdir again");
    char name[128];
    for (int i = MANY - 1; i >= 0; i--) {
        many_name(name, sizeof name, i);
        char p[MAXPATHLEN];
        snprintf(p, sizeof p, "%s/%s", d, name);
        CHECK(ergo_fs_write_file(S(p), S("x"), 0644, 0) == 0, "fill %d", i);
    }
    ErgoHostNames ns = ergo_fs_read_dir(S(d));
    CHECK(ns.err == 0 && ns.v.len == MANY, "read_dir %lld %lld", (long long)ns.err, (long long)ns.v.len);
    ErgoStr *v = (ErgoStr *)ns.v.ptr;
    for (int i = 0; i < MANY && i < ns.v.len; i++) {
        many_name(name, sizeof name, i);
        CHECK(str_is(v[i], name), "sorted %d", i);
    }

    /* Pages: every child once, in pages of PAGE, each a fresh open
       sought to the last page's next. */
    static bool seen[MANY];
    int64_t from = 0, total = 0;
    for (int pages = 0; pages <= MANY; pages++) {
        ErgoHostPage pg = ergo_fs_dir_page(S(d), from, PAGE);
        CHECK(pg.err == 0, "page err %lld", (long long)pg.err);
        ErgoStr *pn = (ErgoStr *)pg.names.ptr;
        for (int64_t i = 0; i < pg.names.len; i++) {
            int k = -1;
            if (pn[i].len > 4) {
                k = atoi((const char *)pn[i].ptr + pn[i].len - 4);
            }
            CHECK(k >= 0 && k < MANY && !seen[k], "page entry %.*s", (int)pn[i].len, (const char *)pn[i].ptr);
            if (k >= 0 && k < MANY) {
                seen[k] = true;
            }
            int64_t *pf = (int64_t *)pg.f.ptr + i * 10;
            CHECK(pf[0] == 0 && pf[1] == 1, "page fields");
        }
        total += pg.names.len;
        if (!pg.more) {
            break;
        }
        CHECK(pg.names.len == PAGE, "short page with more");
        from = pg.next;
    }
    CHECK(total == MANY, "pages gave %lld", (long long)total);

    CHECK(ergo_fs_remove(S(d)) == ENOTEMPTY, "remove non-empty %lld", (long long)ergo_fs_remove(S(d)));
    const char *e = at("empty");
    CHECK(ergo_fs_mkdir(S(e), 0700) == 0 && ergo_fs_remove(S(e)) == 0, "remove empty");
    CHECK(ergo_fs_stat(S(e)).err == ENOENT, "removed");
}

static void test_names(void) {
    char a[MAXPATHLEN], b[MAXPATHLEN], c[MAXPATHLEN];
    snprintf(a, sizeof a, "%s", at("a.txt"));
    snprintf(b, sizeof b, "%s", at("b.txt"));
    snprintf(c, sizeof c, "%s", at("c.txt"));
    CHECK(ergo_fs_rename(S(a), S(b)) == 0, "rename");
    CHECK(ergo_fs_stat(S(a)).err == ENOENT && text_is(b, "hello world"), "renamed");
    CHECK(ergo_fs_write_file(S(c), S("other"), 0644, 0) == 0, "write c");
    CHECK(ergo_fs_exchange(S(b), S(c)) == 0, "exchange");
    CHECK(text_is(b, "other") && text_is(c, "hello world"), "exchanged");
    CHECK(ergo_fs_exchange(S(b), S(at("absent"))) == ENOENT, "exchange absent");

    const char *l = at("l");
    CHECK(ergo_fs_symlink(S("c.txt"), S(l)).err == 0, "symlink");
    CHECK(ergo_fs_symlink(S("c.txt"), S(l)).err == EEXIST, "symlink again");
    CHECK((ergo_fs_lstat(S(l)).mode & S_IFMT) == S_IFLNK, "lstat link");
    CHECK((ergo_fs_stat(S(l)).mode & S_IFMT) == S_IFREG, "stat follows");
    ErgoHostResolved rl = ergo_fs_readlink(S(l));
    CHECK(rl.err == 0 && str_is(rl.v, "c.txt"), "readlink");
    ErgoHostResolved rs = ergo_fs_resolve(S(l));
    CHECK(rs.err == 0 && str_is(rs.v, c), "resolve %.*s", (int)rs.v.len, (const char *)rs.v.ptr);

    /* A link loop: Darwin's ELOOP (62, Linux's 40). */
    CHECK(ergo_fs_symlink(S("loop2"), S(at("loop1"))).err == 0 && ergo_fs_symlink(S("loop1"), S(at("loop2"))).err == 0, "loop");
    CHECK(ergo_fs_stat(S(at("loop1"))).err == ELOOP, "loop stat %lld", (long long)ergo_fs_stat(S(at("loop1"))).err);

    ErgoHostConfined in = ergo_fs_confine(S(base), S("d/../c.txt"));
    CHECK(in.ok != 0 && str_is(in.v, c), "confine in %.*s", (int)in.v.len, (const char *)in.v.ptr);
    CHECK(ergo_fs_confine(S(base), S("../x")).ok == 0, "confine dotdot");
    CHECK(ergo_fs_symlink(S("/"), S(at("esc"))).err == 0, "escape link");
    CHECK(ergo_fs_confine(S(base), S("esc/etc")).ok == 0, "confine link escape");
}

static void test_lock(void) {
    const char *p = at("lk");
    ErgoHostLock k = ergo_fs_lock(S(p), 0);
    CHECK(k.n >= 1 && k.err == 0, "lock %lld %lld", (long long)k.n, (long long)k.err);
    ergo_fs_unlock(k.n);
    /* Another description holds the lock: a no-wait lock is none (no
       failure), as EWOULDBLOCK (Darwin's 35) means. */
    int fd = open(p, O_RDWR);
    CHECK(fd >= 0 && flock(fd, LOCK_EX | LOCK_NB) == 0, "hold");
    ErgoHostLock busy = ergo_fs_lock(S(p), 0);
    CHECK(busy.n == -1 && busy.err == 0, "busy %lld %lld", (long long)busy.n, (long long)busy.err);
    (void)close(fd);
    ErgoHostLock again = ergo_fs_lock(S(p), 0);
    CHECK(again.n >= 1 && again.err == 0, "lock again");
    ergo_fs_unlock(again.n);
}

static void test_clone(void) {
    const char *c = at("c.txt"), *cl = at("cl.txt");
    ErgoHostClone r = ergo_fs_clone(S(c), S(cl));
    if (r.err == 0) {
        CHECK(text_is(cl, "hello world"), "clone text");
        ErgoHostClone ex = ergo_fs_clone(S(c), S(cl));
        CHECK(ex.err == EEXIST && ex.stage == 1, "clone exists %lld %lld", (long long)ex.err, (long long)ex.stage);
    } else {
        /* A file system with no clones (not APFS) makes nothing. */
        CHECK(r.stage == 4 && ergo_fs_stat(S(cl)).err == ENOENT, "clone %lld %lld", (long long)r.err, (long long)r.stage);
    }
    ErgoHostClone miss = ergo_fs_clone(S(at("absent")), S(at("cl2")));
    CHECK(miss.err == ENOENT && miss.stage == 0, "clone missing");
}

static void test_root(void) {
    ErgoRootOpen o = ergo_root_open(S(base));
    CHECK(o.err == 0, "root open %lld", (long long)o.err);
    ErgoRootText t = ergo_root_read_file(o.h, S("c.txt"));
    CHECK(t.err == 0 && str_is(t.v, "hello world"), "root read");
    ErgoRootNames ns = ergo_root_read_dir(o.h, S("d"));
    CHECK(ns.err == 0 && ns.v.len == MANY, "root read_dir %lld", (long long)ns.v.len);
    ErgoRootStat st = ergo_root_stat(o.h, S("l"), true);
    CHECK(st.err == 0 && st.size == 11 && (st.mode & S_IFMT) == S_IFREG, "root stat");
    st = ergo_root_stat(o.h, S("l"), false);
    CHECK(st.err == 0 && (st.mode & S_IFMT) == S_IFLNK, "root lstat");
    ErgoRootText esc = ergo_root_read_file(o.h, S("esc/etc/hosts"));
    CHECK(esc.err == -1 && str_is(esc.reason, "path escapes from parent"), "root link escape %lld %.*s", (long long)esc.err, (int)esc.reason.len, (const char *)esc.reason.ptr);
    ErgoRootText up = ergo_root_read_file(o.h, S("../x"));
    CHECK(up.err == -1 && str_is(up.reason, "path escapes from parent"), "root dotdot escape");
    CHECK(ergo_root_read_file(o.h, S("loop1")).err != 0, "root loop");
    CHECK(ergo_root_remove_all(o.h, S("d")).err == 0, "root remove_all");
    CHECK(ergo_fs_stat(S(at("d"))).err == ENOENT, "removed all");
    /* Everything else, then the folder itself. */
    ErgoHostNames left = ergo_fs_read_dir(S(base));
    ErgoStr *v = (ErgoStr *)left.v.ptr;
    for (int64_t i = 0; i < left.v.len; i++) {
        char nm[256];
        snprintf(nm, sizeof nm, "%.*s", (int)v[i].len, (const char *)v[i].ptr);
        CHECK(ergo_root_remove_all(o.h, S(nm)).err == 0, "remove_all %s", nm);
    }
    CHECK(ergo_fs_read_dir(S(base)).v.len == 0, "emptied");
    ergo_root_close(o.h);
    CHECK(ergo_fs_remove(S(base)) == 0, "remove base");
}

int main(void) {
    const char *tmp = getenv("TMPDIR");
    char tpl[MAXPATHLEN];
    snprintf(tpl, sizeof tpl, "%s/ergo-fs-darwin-XXXXXX", tmp != NULL && tmp[0] != 0 ? tmp : "/tmp");
    if (mkdtemp(tpl) == NULL || realpath(tpl, base) == NULL) {
        perror("mkdtemp");
        return 1;
    }
    test_files();
    test_dirs();
    test_names();
    test_lock();
    test_clone();
    test_root();
    if (failures != 0) {
        fprintf(stderr, "ergo_fs_darwin_test: %d failures (folder %s)\n", failures, base);
        return 1;
    }
    printf("ergo_fs_darwin_test: ok\n");
    return 0;
}
