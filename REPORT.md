# STD-OS-HOST-GETFSSTAT-HAS-A-DARWIN-C-ROW hand-back

## Digest
std/os/host native getfsstatBody no longer answers ENOSYS on Darwin. A new raw extern rawGetfsstat binds runtime/v1.OSHostGetfsstat (new Go twin in runtime/v1/host.go, which calls the existing hostfs.Getfsstat and packs its list) with a c row ergo_os_getfsstat: the real body over libSystem getfsstat(MNT_NOWAIT) lives in compiler/nativert/ergo_os_darwin.c (granted, own commit), off Darwin ergo_os.c carries the stub returning the named ENOSYS constant. Packed form, flat per entry: five strings (mount point, source device, fs type, device id, comma-joined options) and three byte counts (total, free, available). mountStatsOf unpacks it (needs-free, mirroring statfsOf); law mountCheck.DarwinMountsAgreeWithGo(pick uint8) holds mount points+types equal to the Go binding packed list with root among them on Darwin, and asserts the typed ENOSYS failure text off Darwin. The darwin/arm64 prebuilt table is regenerated. Proved in a real Darwin native link: a scratch program built with bin/ergo build (Mach-O arm64) prints the host mount list through the C body.

## Head
Round 1 head was 3e2121dd97 (superseded; its linked commit dropped in round 2). Current head: a73ae7fc4625c69ba15692ac10bb2fd34a8ee362 — see Round 2 section.

## Done line (exit codes, last lines)
- At base 8f98ffff61d30738dcb9831c9f7f81d0c6f377f3: exit 1, last line: missing DarwinMountsAgreeWithGo in std/os/host.
- At head (std content identical in commits C1-C5; run before C6 linked regen): exit 0, last lines: ok law mountCheck.DarwinMountsAgreeWithGo under onDarwinMounts (100 cases) / PASS (1 tests).

## Also green (each line exit code)
1. ergo lint ./os/host exit 0 (no diagnostics); ergo fmt --check ./os/host exit 0.
2. ergo test --fresh -j 2 ./os/host exit 1: PASS (18 tests, 4 skipped) then FAIL 4 unexpected skips (HOST-ROW skips for Host provider obligations). Same at the base: std/expected-skips does not exist at 8f98ff and the skipped laws/files are untouched by this unit.
3. go run ./scripts/mutants -check-apply std/os/host exit 0 (0 rows do not apply).
4. Fresh mutant run exit 0: mutants: 1 judged: 1 killed (ledger row below).
5. go test -run TestNativeExternRowsResolve ./std exit 0.
6. go run ./scripts/nativert-prebuilt -check exit 1 (prebuilt_linux_amd64.ergo stale). Regen on this Mac fails for linux/amd64: nativert-prebuilt: ergo_sys.c: output is not an ELF object. -target darwin/arm64 regen exit 0; -check -target darwin/arm64 exit 1 solely on prebuilt_darwin_arm64_live.ergo digest, by ruling never committed from the Mac.
7. make -C compiler/nativert test-host exit 2 on this Mac: Linux syscall identifiers undeclared in untouched ergo_net.c (N_OPENAT, N_FSTAT etc., 19 errors). Same at the base on a Mac; root runs it on Linux. No diagnostic names this unit lines.
8. go run ./scripts/residue after commits exit 0, no output.
Extra proof: scratch main.ergo calling host Mounts built native (bin/ergo build exit 0, Mach-O 64-bit arm64), run exit 0, first line: / apfs 16777235:26 — C ergo_os_getfsstat in the genuine darwin prebuilt link.

## Ledger row and fresh run
Appended at end of std/os/host/testdata/mutants.json: name os-host-host-getfsstat-mount-point-and-device-swapped, decl mountStatsOf, from MountPoint: texts[j] to MountPoint: texts[j+3] (three-tab indented lines as fmt prints them), killer std/os/host:law:mountCheck.DarwinMountsAgreeWithGo. Rule states killer runs on the Mac only (off Darwin ENOSYS precedes any packing). Fresh: killed by that law, mutants: 1 judged: 1 killed, killed only by that law.

## Go body read, case by case (hostfs.Getfsstat darwin)
Count query syscall.Getfsstat(nil, 2) fails -> nil, err. n<=0 -> empty list nil error. Buffer n+4; copy fails -> nil, err. Retried whole up to 3 attempts while copy fills buffer; count clamped to buffer length. Per entry: names are C strings to first NUL (mntonname, mntfromname, fstypename); counts blocks*bsize saturating at MaxInt64, 0 when either factor 0, free/avail clamped to total; options ro-or-rw, sync, noexec, nosuid, nodev, local, rootfs, dontbrowse, automounted by flags; device id decimal uint32(Fsid.Val[0]):uint32(Fsid.Val[1]). Non-Darwin: syscall.ENOSYS. C darwin body mirrors this; Go twin calls hostfs.Getfsstat so no second Go copy exists.

## Header lines relied on (MacOSX.sdk sys/mount.h, read on this host)
getfsstat(struct statfs *, int, int) mount.h:447; struct statfs fields f_bsize f_blocks f_bfree f_bavail f_fsid f_flags f_fstypename[MFSNAMELEN] f_mntonname[MNAMELEN] f_mntfromname[MNAMELEN]; MNAMELEN = MAXPATHLEN under __DARWIN_64_BIT_INO_T (mount.h:97); fsid_t is struct { int32_t val[2] } (sys/_types/_fsid_t.h); MNT_NOWAIT 2 (mount.h:294), MNT_RDONLY 0x1, MNT_SYNCHRONOUS 0x2, MNT_NOEXEC 0x4, MNT_NOSUID 0x8, MNT_NODEV 0x10, MNT_LOCAL 0x1000, MNT_ROOTFS 0x4000, MNT_DONTBROWSE 0x100000, MNT_AUTOMOUNTED 0x400000. C uses sizeof(field) bounds. Linux stub errno is named ENOSYS from linux/errno.h via ergo_os.h, not a literal.

## Harmony clause and Linux before/after
rawStatfs twin returns raw kernel words, Ergo statfsBytes scales (measured in OSHostStatfs). Here ruling (a) binds the Go twin to hostfs.Getfsstat whose MountStat is already shaped (scaled/clamped counts, options list not flags, formatted device id; raw blocks/bsize unrecoverable), so counts are hostfs-scaled on Go route and C-scaled/clamped on native route; Ergo body only unpacks and comma-splits options. Followed-and-said-so per ruling (b) conditional. Linux before: Mounts from /proc/self/mountinfo, getfsstatBody always Unavailable ENOSYS text. Linux after: identical (live.ergo untouched; stub ENOSYS flows to same Unavailable target and function-not-implemented text; Go twin Linux hostErrno ENOSYS 38).

## Assumed
- Outside-Writable own last commits pending/root-ruled: runtime/v1/host.go + files_gen.go (b6757783c1), compiler/nativert/ergo_os_darwin.c (567bb85773); darwin table own commit 3361d76ba4 per ruling; prebuilt_darwin_arm64_live.ergo checked out before every commit, never committed.
- Brief misfits at base, file wins: no runtime/v1.OSHostGetfsstat existed; darwinArms replaces ergo_os.c with ergo_os_darwin.c in darwin table. Hence stub in ergo_os.c (row scan) plus real body in darwin file (link, proved by native build).
- Law helper reads rawGetfsstat + mountStatsOf: checker S102 refuses needs-Ambient calls under TestAmbient (test never holds Ambient); statfsText precedent in same file. Mutant sits in mountStatsOf, unpacking shared by both routes.

## Left
- prebuilt_linux_amd64.ergo regeneration needs Linux cc (exact error in Also-green 6); root regenerates on Linux. Until then plain -check stays red on that table alone. prebuilt_linux_arm64.ergo untouched (not in Writable).
- TestNativeExternRowsResolve text scan passes a symbol absent from the real darwin link (scan matched ergo_os.c stub; darwin link takes ergo_os_darwin.c). Named per ruling; mitigated by native-build proof, scan alone proves no link.
- Also-green 2 skips and 7 Mac failure: same-at-base evidence above; root runs on Linux.

## Prior art
- Gleam: no mount-list API in gleam_stdlib or Erlang; reached only via hand-written external FFI to OS facilities per target, hand-maintained like our twins.
- ReScript: JS/Node FFI for fs but no typed mount table in stdlib; mount info by spawning mount/df via child_process and parsing text in userland.
- Elixir: BEAM hosted so no C twin; System.cmd(mount) / :os.cmd string parsing (or /proc/self/mounts) in userland, no stdlib mount enumeration.

## Round 2

Head: a73ae7fc4625c69ba15692ac10bb2fd34a8ee362 (force-pushed; round-1 linked commit 3e2121dd97 dropped by reset to 3361d76ba4). linked is stale: internal/linked is exactly as at base 8f98ff at this head (git diff base HEAD -- internal/linked is empty, measured); never committed from a Mac per ruling. prebuilt_linux_amd64.ergo and prebuilt_linux_arm64.ergo untouched (root regenerates); prebuilt_darwin_arm64_live.ergo never committed (checked out before every commit).

Shape as ruled: both hosts return raw kernel words only, flat per mount: three strings (f_mntonname, f_mntfromname, f_fstypename) and seven int64 (f_flags, f_bsize, f_blocks, f_bfree, f_bavail, f_fsid val[0], f_fsid val[1]); int errno. C darwin: getfsstat(MNT_NOWAIT) retry loop and copy only (scaling/clamping/options/device helpers deleted). C linux stub unchanged ENOSYS. Go: hostfs.GetfsstatRaw is the ONE syscall site in getfsstat_darwin.go (stub ENOSYS in getfsstat_other.go); hostfs.Getfsstat rewritten over it (scaleBlocks closure, clamp, options, FormatUint device id — outputs unchanged, probe: shaped[0] Total 494384795648 Options [ro local rootfs]); RawMount type added in hostfs.go beside MountStat. runtime/v1 OSHostGetfsstat packs GetfsstatRaw words (signature unchanged, TestBodyTableIsCurrent exit 0, no facts regen).

Ergo body shapes once for both routes: names from strings; Total/Free/Available via statfsBytes (the statfs body shared helper: scaled saturation lives once in scaled) with Free/Available then clamped to Total; Options from flags by mountFlagBits/mountFlagWords data table in native.ergo (MNT_SYNCHRONOUS 2, MNT_NOEXEC 4, MNT_NOSUID 8, MNT_NODEV 16, MNT_LOCAL 4096, MNT_ROOTFS 16384, MNT_DONTBROWSE 1048576, MNT_AUTOMOUNTED 4194304, bit 0 MNT_RDONLY decides ro/rw — values read from this Mac MacOSX.sdk sys/mount.h lines 194-230 as quoted in round 1); DeviceID by manual uintText decimal of the two fsid words (zero-extended both twins: Go uint32, C (uint32_t) cast).

Law oracle, measured: calling shaped hostfs.Getfsstat or the needs-Ambient body from a TestAmbient helper fails S102 (round 1), and context needs Ambient | TestAmbient makes the obligation skipped: check output obligation reason 'context onDarwinMounts needs {Ambient} from the with site that builds it, which a law case does not provide' (status skipped). So the law shapes ONE raw snapshot (single rawGetfsstat call in checkDarwinMounts) two independent ways: mountStatsOf (body) and referenceMounts (oracle: refScaled via bits.Mul64, inline flag-bit ifs, strconv.FormatUint device id — shares no helper with the body). One snapshot because two calls raced: measured failure showed Data free 59637510144 (body call) vs 59637452800 (oracle call). Law text now compares full shaped entries (mountpoint|type|deviceid|options|total|free|available); Linux asserts typed ENOSYS text as ruled.

Ledger: swap row re-pointed (to: MountPoint: deviceID) and killed fresh by DarwinMountsAgreeWithGo. Dropped-clamp row was added tentatively and FRESH SURVIVED on the Mac (mutants: 2 judged: 1 killed, 1 survived; NEW SURVIVORS named os-host-host-getfsstat-dropped-clamp) because no mount here reports free above total — row REMOVED. Shared-helper coverage shown by fresh run: os-host-host-pagesize-statfs-wraps-past-maxint64 killed by StatfsBytesMatchReference (scaled saturation, the clamp statfsBytes shares with getfsstatBody). Final fresh run: mutants: 2 judged: 2 killed, exit 0; check-apply exit 0 (0 rows do not apply).

Done round 2: base exit 1 (missing DarwinMountsAgreeWithGo in std/os/host); head exit 0, ok law mountCheck.DarwinMountsAgreeWithGo under onDarwinMounts (100 cases) / PASS (1 tests). Also-green round 2: 1 lint 0, fmt --check 0; 2 ergo test exit 1 same-at-base (PASS 18 tests, 4 HOST-ROW unexpected skips, no std/expected-skips at base); 3 check-apply 0; 4 fresh 0 (above); 5 TestNativeExternRowsResolve 0; 6 plain -check 1 (linux table stale, root regenerates, untouched here), darwin regen 0 + darwin -check 1 only _live digest by ruling; 7 make test-host 2 same-at-base on Mac (untouched ergo_net.c Linux identifiers); 8 residue 0 no output after commits.

Native proof round 2: scratch program (Mounts, printing mountpoint type deviceid shaped total) built exit 0 Mach-O 64-bit arm64, run prints / apfs 16777235:26 494384795648 first line — Ergo shaping over C raw words in the genuine darwin link. Linux before/after unchanged: Mounts still /proc/self/mountinfo off Darwin (live.ergo untouched), getfsstatBody ENOSYS Unavailable same target/text via stub errno and via Go twin hostErrno(ENOSYS).

Left round 2: prebuilt_linux_amd64.ergo regeneration (root, Linux); TestNativeExternRowsResolve text scan vs real darwin link note from round 1 stands (proof mitigates); dropped free-clamp mutant survived on this host and its row was removed — a pure-law follow-up over mountStatsOf with synthetic words would kill it deterministically if the root wants that gap closed in-ledger; linked stale by ruling above.

## Follow-ups
- The 4 HOST-ROW unexpected skips of the std/os/host package test at the base (System.StatusInvariants, System.ProcessesValid, Volumes.MountsValid, Volumes.MountForPathMatchesPrefix for Host; no std/expected-skips file at base): exit 1 with PASS (19 tests, 4 skipped) at round-3 head, same lines as base. Not this unit.
- make -C compiler/nativert test-host exit 2 at the base on a Mac (Linux syscall identifiers undeclared in untouched ergo_net.c and other Linux HOST_SRCS files): root runs it on Linux. Not this unit.

## Round 3

Head: 43b62a432da3436a8da0317d2690a61a214ed75f (three small commits on round-2 head a73ae7fc46, normal pushes, no force): 435368e6cf rename, c1ccfc8a4b pure law, 43b62a432d clamp row + cases line. linked is stale (unchanged from round 2: internal/linked exactly as at base, never committed from this Mac); prebuilt_linux_*.ergo untouched; prebuilt_darwin_arm64_live.ergo never committed.

Rename: DarwinMountsAgreeWithGo -> DarwinMountsAgreeWithReference in the law, its comments, both std/native.laws rows and the swap mutant killer. The snapshot law stays as the Mac live evidence (mountpoints/types/device/options/counts of the shaped lists). Done line run with the new name (old name in the brief line, judged by hand per ruling): exit 0, ok law mountCheck.DarwinMountsAgreeWithReference under onDarwinMounts (100 cases) / PASS (1 tests). TestNativeExternRowsResolve exit 0 after rename.

Pure law MountStatsOfShapes(blocks, free, avail, unit, flags, fsid0, fsid1, pick) over mountStatsOf with synthetic packed words, beside mountStatsOf in native.ergo: entry /clamp has free 9 and available 7 blocks of 4096 over a 2-block total (both clamp to 8192), flags 542134303 (every table bit plus unknown bit 29; verified bit set 0,1,2,3,4,12,14,20,22,29) giving options exactly ro,sync,noexec,nosuid,nodev,local,rootfs,dontbrowse,automounted, fsid words 0 and 4294967295 giving device id 0:4294967295; entry /big has 2^62 blocks of 4 (total saturates at MaxInt64 9223372036854775807, free 4, available 0, options [rw], device 16777235:26); drawn entry scales by refScaled (bits.Mul64 reference) with the same clamp, zeroes for block size <= 0, device id by strconv.FormatUint, options by inline flag-bit reference. My first literal for the all-bits flags was 542135303 (off by 1000, missing bits 3 and 4): the law refuted it at the options-length assert and the corrected literal 542134303 passes. Pure law green: ok law MountStatsOfShapes (100 cases), exit 0; also ok in the full package run.

Clamp killer restored: os-host-host-getfsstat-dropped-clamp is back in std/os/host/testdata/mutants.json (appended at end) with killer std/os/host:law:MountStatsOfShapes and rule stating it is not Mac-only (pure law, synthetic words, any host). Fresh run exit 0: swap killed by DarwinMountsAgreeWithReference, dropped-clamp killed by MountStatsOfShapes, mutants: 2 judged: 2 killed, each killed only by its named killer. check-apply exit 0 (0 rows do not apply).

Round-3 checks: renamed law exit 0 (above); pure law exit 0 (100 cases; full package PASS (19 tests, 4 skipped), exit 1 only on the same-at-base 4 HOST-ROW skips in Follow-ups); lint exit 0 (no diagnostics); fmt --check exit 0; residue after commits exit 0 no output. std/ergo.cases: green runs wrote the MountStatsOfShapes line (committed); the two pre-rename DarwinMountsAgreeWithGo lines remain (tape hash unchanged by the rename; no run rewrote them) — noted here for the root.

## Round 4
One commit (9356234d9d) touching only std/ergo.cases: removed the two tape lines under the old name mountCheck.DarwinMountsAgreeWithGo, then refreshed the pure law tape with the tool own mechanism (ergo test --prune-cases on ./os/host: pruned 1 passing case, the stale-digest MountStatsOfShapes line recorded at its refuted first run; normal runs keep passing stale cases forever, prune is the refresh). Linked remains stale, no _live, no prebuilt_linux touched.
Proof on clean tree at 9356234d9d via slot: cd std && ../bin/ergo test --fresh -k "DarwinMountsAgreeWithReference|MountStatsOfShapes" ./os/host exit 0 (ok law MountStatsOfShapes (100 cases); ok law mountCheck.DarwinMountsAgreeWithReference under onDarwinMounts (100 cases); PASS (2 tests)), zero digest-changed occurrences in output, git status clean after the run, and git grep AgreeWithGo on std/ergo.cases shows no mount line. The Mac-only snapshot law tape does not churn: with no stored case recorded it records nothing on a pass, so the tree settles.
