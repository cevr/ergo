implementor nb2-interp-models-host-fs-writes-stat-clone-and-bounded-map-p2 r1: ready /Users/cvr/.local/state/opencode-ember/scratch-nb2-interp-models-host-fs-writes-stat-clone-and-bounded-map-p2/REPORT.md
Digest: nb2's interpreter now models the 13 host-tape fs symbols (stat, lstat, confine, confine_last, write_file, mkdir, chmod, rename, link, exchange, clone, remove, open_bounded): isHostOp, hostArgsText, hostValue, a new hostExtraValueRC (for seq.ergo's hostValueRC to wire), RunHostFull (RunHost's signature unchanged) performing each once through std fs's capabilities, and law HostFsWritesStatAndOpenBoundedRecordOnce plus ledger row interp-host-fswrites-stat-unpack.
Head: c84409efd8875bd0e47cdeedbf4587cb730fda63
Checks: Done line (exit 0), also-green 1..5 (exit 0 each), go run ./scripts/linked (exit 0)
Left: none in scope (follow-ups below)

## Done
- Base 6f464778cd: exit 1, last line "missing law or test HostFsWritesStatAndOpenBoundedRecordOnce in compiler/nb2/interp".
- Head c84409efd8875bd0e47cdeedbf4587cb730fda63: exit 0, last line "ok law HostFsWritesStatAndOpenBoundedRecordOnce (100 cases)" / "PASS (1 tests)".
(Run with mktemp under the scratch folder instead of /tmp; through slot.sh with a pid watchdog.)

## Also green
1. build + ergo lint ./nb2/interp + ergo fmt --check ./nb2/interp: exit 0
2. ergo test --fresh -j 2 ./nb2/interp: exit 0 (no FAIL/panic)
3. go run ./scripts/mutants -check-apply compiler/nb2/interp: exit 0 ("check-apply: 0 rows do not apply")
4. mutant run ^interp-host-fswrites-stat-unpack$: exit 0 ("mutants: 1 judged: 1 killed")
5. go run ./scripts/residue: exit 0, no output

## Ledger row (appended at the END of compiler/nb2/interp/testdata/mutants.json)
interp-host-fswrites-stat-unpack: file compiler/nb2/interp/host.ergo, decl hostValue, from "IntV(op.Ints[3]), IntV(op.Ints[4])}}" to "IntV(op.Ints[3]), IntV(op.Ints[0])}}" (stat errno read as the size); killer compiler/nb2/interp:law:HostFsWritesStatAndOpenBoundedRecordOnce; fresh run: "mutants: 1 judged: 1 killed". No existing law ran any ergo_fs_stat through the tape before this unit, so nothing else kills it.

## Commits
- 141acec2d3 feat(nb2/interp): model host-tape fs stat, confine, writes, clone and open_bounded
- ca42142bd7 test(nb2/interp): ledger interp-host-fswrites-stat-unpack
- c84409efd8 chore(linked): regenerate for nb2 interp host fs ops (scripts/linked rewrote internal/linked/compiler/compiler.go, obs/obs.go, generated.sum; obs.go's large diff is what linked wrote at this base)

## Assumed (decided alone, principle-never-block-on-the-human; all reversible)
- Tape layouts: stat Ints [size, mode, dev, ino, errno]; confine Str path + Ints [ok]; writes Ints [errno]; clone Ints [errno, stage]; open_bounded Str text, Strs [phys], Ints [size, mode, dev, ino, errno].
- std fs's capabilities give no link, exchange, clone or readlink, so performHostFsOp answers as a host lacking them: link ENOSYS (Failed "function not implemented"), exchange ENOSYS (std's Failed "no atomic exchange on this host"), clone EOPNOTSUPP stage 3 (std's Unsupported; never copies). Confine is by the path's text and refuses (not ok -> Denied) a path passing a link below root rather than following it; stat through a link gives Info's kind and no dev/ino; open_bounded's phys is the cleaned absolute path (cwd read once by RunHostFull), links unresolved. A mode std fs's Mode cannot write (write without read, bits > 0o777) answers EINVAL, nothing done.
- RunHost (no fs.Writes/Entries) answers the 13 ops with fsUnheldHost (ENOSYS layouts, confine not ok) so main.ergo:239 keeps compiling and never crashes on an unpack.
- The law drives runHostFs (the file system part of RunHostFull) over fstest.NewMemory, because a function literal handed to runHostWith cannot carry fs capabilities (S102). Once-ness is read from Machine.Tape (one entry per performance, in order); replay by runHostWith with the tape asks 0 times and Run with the tape gives the same result and output.
- Brief names std/fs/host.ergo and std/fs/mapped.ergo: neither exists at this base (std/fs/hostwrites.ergo, std/fs/fs.ergo and std/fs/mapped/mapped.ergo hold the code); went by those files.

## Follow-ups (outside this unit's writable paths)
- seq.ergo: hostValueRC must add `case _: hostExtraValueRC(h, op)`, and hostArgsTextRC must encode the 13 ops' arguments as hostArgsText does (today it gives "" for them, so a counted replay of these ops would mismatch the tape) — the -P2 queue/timeline unit's / -P3 lines.
- compiler/nb2/cmd/nb2/main.ergo:239 switches RunHost -> RunHostFull in -P3.

## Prior art
- Gleam: simplifile wraps Erlang's file module and returns typed errors (Enoent, Eacces, Eexist…) one-to-one with errnos — the same errno<->failure inversion done here.
- ReScript: Node fs bindings are thin externals; no record/replay, effects are performed directly by the JS host.
- Elixir: File.* return {:error, posix_atom}; tests record/replay effects with Mox-style doubles or by swapping the file-server process, akin to the tape + fstest.Memory provider.
