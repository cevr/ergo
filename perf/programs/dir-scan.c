/* dir-scan: what one directory scan costs on darwin. dir-scan stat|bulk ROOT walks ROOT: "stat" is readdir plus one fstatat for
   each entry (what nativert's ergo_fs_dir_page does), "bulk" is getattrlistbulk. Both sum allocated bytes and count entries. */
#include <sys/attr.h>
#include <sys/stat.h>
#include <sys/vnode.h>
#include <dirent.h>
#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>
static long n, bytes, calls;
static void st(int d) {
  DIR *D = fdopendir(d); struct dirent *e; struct stat s;
  while ((e = readdir(D))) {
    if (!strcmp(e->d_name, ".") || !strcmp(e->d_name, "..")) continue;
    calls++; if (fstatat(d, e->d_name, &s, AT_SYMLINK_NOFOLLOW)) continue;
    n++; bytes += s.st_blocks * 512;
    if (S_ISDIR(s.st_mode)) { calls++; int c = openat(d, e->d_name, O_RDONLY | O_DIRECTORY | O_NOFOLLOW); if (c >= 0) st(c); }
  }
  closedir(D);
}
static void bulk(int d) {
  struct attrlist a = {ATTR_BIT_MAP_COUNT, 0, ATTR_CMN_RETURNED_ATTRS | ATTR_CMN_NAME | ATTR_CMN_DEVID | ATTR_CMN_OBJTYPE | ATTR_CMN_MODTIME | ATTR_CMN_FILEID, 0, 0, ATTR_FILE_LINKCOUNT | ATTR_FILE_ALLOCSIZE, 0};
  char buf[65536]; int k;
  while (calls++, (k = getattrlistbulk(d, &a, buf, sizeof buf, 0)) > 0) {
    char *p = buf;
    for (int i = 0; i < k; i++) {
      char *q = p; unsigned len; memcpy(&len, q, 4); q += 4;
      attribute_set_t r; memcpy(&r, q, sizeof r); q += sizeof r;
      attrreference_t nm; memcpy(&nm, q, sizeof nm); char *name = q + nm.attr_dataoffset; q += sizeof nm;
      q += sizeof(dev_t); fsobj_type_t t; memcpy(&t, q, sizeof t); q += sizeof t; q += sizeof(struct timespec) + 8;
      n++;
      if (r.fileattr & ATTR_FILE_LINKCOUNT) q += 4;
      if (r.fileattr & ATTR_FILE_ALLOCSIZE) { off_t b; memcpy(&b, q, 8); bytes += b; }
      if (t == VDIR) { calls++; int c = openat(d, name, O_RDONLY | O_DIRECTORY | O_NOFOLLOW); if (c >= 0) { bulk(c); close(c); } }
      p += len;
    }
  }
}
int main(int c, char **v) {
  if (c < 3) return 2;
  int d = open(v[2], O_RDONLY | O_DIRECTORY); if (d < 0) return 1;
  if (v[1][0] == 's') st(d); else bulk(d);
  printf("%ld entries %ld bytes %ld calls\n", n, bytes, calls);
}
