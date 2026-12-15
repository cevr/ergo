implementor NATIVERT-FS-AND-SYS-FS-HAVE-DARWIN-ARMS r1: ready /Users/cvr/.local/state/opencode-ember/scratch-nativert-fs-and-sys-fs-have-darwin-arms/REPORT.md
Digest: compiler/nativert/ergo_sys_fs_darwin.c implements all 22 ergo_sys_* fs wrappers plus ergo_sys_clonefile over libSystem. It translates Linux AT_*/O_*/RENAME_* words, packs Darwin struct stat into the Linux arm64 layout, and emulates getdents64 records with ordinal offsets that lseek restores. ergo_fs.c now compiles under __APPLE__ with Darwin errno numbers and clones through fclonefileat (Go's darwin stages 0/1/4). ergo_fs_darwin_test.c passes on Apple Silicon. This unblocks the fs-importing examples on macOS.
Head: 157a94ef3ff9851fcbba688463a39111108f655d
Checks: Done line (exit 0); make -C compiler/nativert test-free-darwin (exit 0); go run ./scripts/residue (exit 0); go run ./scripts/linked (exit 0, committed)
Left: the mutants.json ledger rows (owed by NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS, per the root's ruling); PrebuiltSourcesSHA256 refresh (Linux intake)

**The ledger edit is owed by the later NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS row.** compiler/nativert/testdata/mutants.json was outside this unit's writable paths (root's ruling at q1). The rows below are written to paste, with a test-free-darwin command that row adds.

## Digest
- New `compiler/nativert/ergo_sys_fs_darwin.c` (`#if defined(__APPLE__)`, empty elsewhere) covers all 22 functions of ergo_sys_fs.c, plus `int64_t ergo_sys_clonefile(int32_t src_fd, const char *dst_path)` (fclonefileat). Each returns -errno on failure. Mappings:
  - AT_FDCWD -100 -> AT_FDCWD, and AT_SYMLINK_NOFOLLOW, AT_REMOVEDIR and AT_SYMLINK_FOLLOW map across.
  - The generic O_* flags translate as ergo_sys_darwin.c translates them.
  - fstat and fstatat are packed into the 128-byte Linux arm64 struct stat (dev and rdev sign-extended, as Go's darwin Stat_t widens them).
  - getdents64 keeps the count of entries read as the descriptor's own file offset (lseek on a directory stores it). Each record's d_off is that ordinal. A read uses a second descriptor (openat(fd, ".")) and skips that many entries; for a folder that can be read but not searched it falls back to an uncached dup. A stream is kept, at most 16 under a mutex, while fd, dev, ino, mtime, ctime and position all still match, and closed at EOF. So lseek(fd, 0) and dir_page's lseek(fd, next) both resume correctly.
  - renameat2: flags 0 -> renameat; 2 (EXCHANGE) -> renameatx_np RENAME_SWAP; 1 (NOREPLACE) -> RENAME_EXCL.
  - getrandom -> arc4random_buf; ioctl FS_IOC_FIEMAP -> -ENOTSUP, any other request passes to ioctl; map_anon and unmap -> mmap and munmap; clock_mono -> clock_gettime(CLOCK_MONOTONIC).
  - fsync is F_FULLFSYNC, falling back to fsync on ENOTSUP, as Go's darwin File.Sync does.
  - readlinkat of "/proc/self/fd/N" answers fcntl(F_GETPATH). That makes ergo_fs.c's bounded_phys give the physical path, as Go's darwin physicalPath does; no new symbol was needed.
- `compiler/nativert/ergo_fs.c`, under `#if defined(__APPLE__)` only:
  - Darwin errno numbers: H_ENOSYS 78, H_ENAMETOOLONG 63, ELOOP 62 (W_ and H_), ENOTSUP 45, EWOULDBLOCK 35, EOPNOTSUPP 102.
  - ergo_fs_clone uses ergo_sys_clonefile and answers fs_clone_darwin.go's stages: 0 from, 1 to, 4 no clone with nothing made.
  - ergo_fs_exchange also reads ENOTSUP as "no exchange" (exchange_darwin.go).
  - OWN_O_NOFOLLOW takes the generic value that the darwin translator reads.
  - The Linux values sit under `#else`, byte for byte as before. Measured: `cc -target {x86_64,aarch64}-unknown-linux-gnu -fsyntax-only -Wall -Wextra -Werror -ffreestanding` compiles ergo_fs.c, ergo_sys_fs.c and ergo_sys_fs_darwin.c cleanly, using a scratch setjmp.h stub because this host has no Linux headers.
  - The brief's H_ENOTEMPTY was not added: ergo_fs.c has no ENOTEMPTY constant at this base. The kernel's 66 passes through, and the test checks it.
- `compiler/nativert/ergo_fs_darwin_test.c` tests:
  - write_file (all three modes), read_file, stat, lstat, lstat_entry (fields checked against stat(2)), open_bounded's physical path, and ENAMETOOLONG.
  - read_dir and dir_page over 300 long names, so several 8192-byte reads and 43 pages run.
  - mkdir, remove (ENOTEMPTY), rename, exchange, symlink, readlink, resolve, ELOOP, and confine (dot-dot and link escapes).
  - lock and unlock, including a lock already held elsewhere (EWOULDBLOCK).
  - clone, including EEXIST at stage 1 and a missing source.
  - ergo_root_open, read_file, read_dir, stat and lstat, escape refusal by both a symlink to / and ../, and remove_all, which also cleans up the test folder.

## Head
157a94ef3ff9851fcbba688463a39111108f655d (branch ember/nativert-fs-and-sys-fs-have-darwin-arms, pushed). Commits: d795d17cf2 feat(nativert): give ergo_sys_fs and ergo_fs a darwin arm over libSystem; 157a94ef3f chore: regenerate linked closure.

## Done
- Base a4d1e0e25e: exit 1. Last line: `missing compiler/nativert/ergo_sys_fs_darwin.c: ergo_sys_fs and ergo_fs have no darwin arm over libSystem`
- Head: exit 0. Last line: `ergo_fs_darwin_test: ok`. The scratch path for mktemp was my scratch folder instead of /tmp.

## Also green
1. `make -C compiler/nativert test-free-darwin` (with -j 2): exit 0. Last line: `rm -f heap_test_darwin_bin`.
2. `go run ./scripts/residue`: exit 0, no output.
(`go run ./scripts/linked`: exit 0. It rewrote internal/linked (generated.sum, obs.go and the ergo_fs.c asset), committed as its own commit.)

## Ledger rows (to paste into compiler/nativert/testdata/mutants.json by the JOINS row, with a command "fs-darwin" running ergo_fs_darwin_test.c under test-free-darwin)
```
{"name":"nativert-fs-darwin-enametoolong-is-linuxs","origin":"W1215M NATIVERT-FS-AND-SYS-FS-HAVE-DARWIN-ARMS r1","file":"compiler/nativert/ergo_fs.c","from":"    H_ENAMETOOLONG = 63,","to":"    H_ENAMETOOLONG = 36,","rule":"On darwin a path past the limit is Darwin's ENAMETOOLONG (63), the errno std's darwinErrnoText reads (ergo_fs_darwin_test.c test_files).","killers":["command:fs-darwin"]},
{"name":"nativert-fs-darwin-dent-offset-repeats","origin":"W1215M NATIVERT-FS-AND-SYS-FS-HAVE-DARWIN-ARMS r1","file":"compiler/nativert/ergo_sys_fs_darwin.c","from":"dent_put((uint8_t *)buf, at, n, e, d->pos + 1)","to":"dent_put((uint8_t *)buf, at, n, e, d->pos)","rule":"A getdents64 record's offset is the position after it, so ReadDirPage's next resumes past the last child kept (ergo_fs_darwin_test.c test_dirs: every child once).","killers":["command:fs-darwin"]}
```
Fresh run (/Users/cvr/.local/state/opencode-ember/scratch-nativert-fs-and-sys-fs-have-darwin-arms/mut.ts: apply the mutant, run the Done line, restore; git status was clean afterwards):
- Mutant 1: Done exit 1, `FAIL ergo_fs_darwin_test.c:193: ergo_fs_read_file(S(longp)).err == ENAMETOOLONG: long path 36`. Restored: exit 0, `ergo_fs_darwin_test: ok`.
- Mutant 2: Done exit 1, `FAIL ...:242: k >= 0 && k < MANY && !seen[k]: page entry entry-with-a-rather-long-name-to-fill-buffers-0050` and `FAIL ...:256: total == MANY: pages gave 349`. Restored: exit 0.

## Assumed
- ergo_fs.c on darwin arm64 reads the aarch64 HostKStat; clang defines __aarch64__ there. The darwin wrapper writes exactly 128 bytes, the Linux arm64 struct stat.
- The getdents64 offsets are ordinals, not Darwin cookies. They match a fresh open of an unchanged folder, which is all dir_page and remove_all need. A folder changed between pages behaves like Go's own paging over a changed folder: order is not promised.
- RENAME_NOREPLACE -> RENAME_EXCL, and ioctl requests other than FIEMAP passing to ioctl(2): no caller uses either today.

## Left
- Ledger rows above: owed by NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS, as are the darwin unit list and the Makefile's test-free-darwin target (not edited here, per the brief).
- Linux intake refreshes `PrebuiltSourcesSHA256` in compiler/nativert/prebuilt_linux_{amd64,arm64}.ergo for the ergo_fs.c edit. The Linux bytes are unchanged in effect, but the file hash changed.
- Follow-ups (base, not this unit):
  - (1) std/fs/hostwrites.ergo exchangeVia tests `e == 38`, but Go's darwin FSHostExchange returns syscall.ENOSYS = 78, so "no atomic exchange" is missed on darwin on both routes.
  - (2) ergo_fs.c on linux/arm64 passes H_O_DIRECTORY 0200000 and root's H_O_NOFOLLOW 0400000. Those are the x86/generic values; arm64's are 040000 and 0100000 (0200000 there is O_DIRECT, 0400000 O_LARGEFILE). Only OWN_O_NOFOLLOW takes the arm64 value.
  - (3) W_LINKS_MAX 40 is Linux's MAXSYMLINKS; Darwin's is 32 (inferred, not exercised).

## Prior art
- Gleam: simplifile, its file library, uses Erlang's file module on the BEAM and Node's fs on JS, so the VM's own per-OS layer answers. errno-like reasons are normalised to one enum (Enoent, Enametoolong ...), so no host number leaks.
- ReScript: binds Node's fs directly; libuv maps each OS's errno to its own UV_E* codes and names. Programs see "ENOENT" strings, never Darwin or Linux numbers.
- Elixir: File goes through Erlang's efile driver (prim_file NIF), which calls POSIX per platform. It turns errno into atoms (:enoent, :eexist), and its directory listing reads the whole folder at once (no resumable cursor), as Go's ReadDir does.
