/* ergo_fs.c's open flags on the target it is built for: a root opens a
   folder (O_DIRECTORY) and refuses a symlink that leaves it instead of
   following it (O_NOFOLLOW), as Go's os.Root does. Linux/arm64's bits for
   both differ from x86-64's, so this runs natively (make test-fs-flags)
   and cross-compiled under qemu-user (make test-fs-flags-arm64). */
#define _DEFAULT_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

#include "ergo_rt.h"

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

void ergo_rt_init(int argc, char **argv, char **envp);
ErgoRootOpen ergo_root_open(const uint8_t *p, int64_t n);
ErgoRootText ergo_root_read_file(void *h, const uint8_t *p, int64_t n);
ErgoRootNames ergo_root_read_dir(void *h, const uint8_t *p, int64_t n);

static int fails;

static void check(int ok, const char *what) {
    if (!ok) {
        fprintf(stderr, "ergo_fs_flags_test: %s\n", what);
        fails++;
    }
}

static const uint8_t *u(const char *s) { return (const uint8_t *)s; }

static void put(const char *path, const char *text) {
    FILE *f = fopen(path, "w");
    if (f == NULL) {
        perror(path);
        exit(2);
    }
    fputs(text, f);
    fclose(f);
}

int main(int argc, char **argv, char **envp) {
    ergo_rt_init(argc, argv, envp);
    char top[] = "/tmp/ergo-fs-flags-XXXXXX";
    if (mkdtemp(top) == NULL) {
        perror("mkdtemp");
        return 2;
    }
    char root[64], d[128], in[192], f[128], out[64], outdir[64], secret[128], lo[128], ld[128];
    snprintf(root, sizeof root, "%s/root", top);
    snprintf(d, sizeof d, "%s/d", root);
    snprintf(in, sizeof in, "%s/in", d);
    snprintf(f, sizeof f, "%s/f", root);
    snprintf(out, sizeof out, "%s/outside", top);
    snprintf(outdir, sizeof outdir, "%s/outdir", top);
    snprintf(secret, sizeof secret, "%s/secret", outdir);
    snprintf(lo, sizeof lo, "%s/lo", root);
    snprintf(ld, sizeof ld, "%s/ld", root);
    if (mkdir(root, 0755) != 0 || mkdir(d, 0755) != 0 || mkdir(outdir, 0755) != 0) {
        perror("mkdir");
        return 2;
    }
    put(in, "in");
    put(f, "IN");
    put(out, "OUT");
    put(secret, "secret");
    if (symlink("../outside", lo) != 0 || symlink("../outdir", ld) != 0) {
        perror("symlink");
        return 2;
    }

    ErgoRootOpen ro = ergo_root_open(u(root), (int64_t)strlen(root));
    check(ro.err == 0, "the root folder does not open");
    if (ro.err == 0) {
        ErgoRootNames dn = ergo_root_read_dir(ro.h, u("d"), 1);
        check(dn.err == 0 && dn.v.len == 1, "a folder in the root does not read as one name");
        ErgoRootNames fn = ergo_root_read_dir(ro.h, u("f"), 1);
        check(fn.err == 20, "a file read as a folder is not ENOTDIR");
        ErgoRootText lt = ergo_root_read_file(ro.h, u("lo"), 2);
        check(lt.err != 0, "a symlink to a file outside the root was followed (O_NOFOLLOW)");
        ErgoRootNames lnames = ergo_root_read_dir(ro.h, u("ld"), 2);
        check(lnames.err != 0, "a symlink to a folder outside the root was followed (O_NOFOLLOW)");
    }

    unlink(lo);
    unlink(ld);
    unlink(secret);
    unlink(out);
    unlink(f);
    unlink(in);
    rmdir(d);
    rmdir(outdir);
    rmdir(root);
    rmdir(top);
    if (fails != 0) {
        return 1;
    }
    printf("ergo_fs_flags_test: ok\n");
    return 0;
}
