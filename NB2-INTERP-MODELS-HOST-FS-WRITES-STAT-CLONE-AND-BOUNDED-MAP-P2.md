Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP-P2 (branch ember/nb2-interp-models-host-fs-writes-stat-clone-and-bounded-map-p2, base 6f464778cdaefbb405fe3eb067b8f09500b2509b = origin wf10-keep/trial at 16:55Z 12-15 (an ancestor of the branch tip; git fetch origin wf10-keep/trial))

## Why
Model the 13 host-tape filesystem symbols (`ergo_fs_stat`, `ergo_fs_lstat`, `ergo_fs_confine`, `ergo_fs_confine_last`, `ergo_fs_write_file`, `ergo_fs_mkdir`, `ergo_fs_chmod`, `ergo_fs_rename`, `ergo_fs_link`, `ergo_fs_exchange`, `ergo_fs_clone`, `ergo_fs_remove`, `ergo_fs_open_bounded`) in `compiler/nb2/interp/host.ergo`: register them in `isHostOp` (`:39`), unpack their plain `V` tuples in `hostValue` (`:89`) and their RC `rv` tuples in `hostExtraValueRC(h mut rcHeap, op HostOp) rv` (for `seq.ergo:3131`), perform them once on the host in `performHostFsOp` / `RunHostFull` (`needs fs.Files | fs.Writes | fs.Scans | fs.Entries | ...`, keeping `RunHost`'s existing signature intact until `-P3` updates `compiler/nb2/cmd/nb2/main.ergo:239`), and add `law HostFsWritesStatAndOpenBoundedRecordOnce` plus mutant `interp-host-fswrites-stat-unpack`.

Class: R1 agreement refusal cause 29 (fswrites, fsedges, fsclone, mapbounded), part 2 of 3: host-tape FS stat, confine, mutations, and open_bounded in compiler/nb2/interp/host.ergo

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) HostFsWritesStatAndOpenBoundedRecordOnce([^A-Za-z0-9_]|\$)" -- compiler/nb2/interp || { echo "missing law or test HostFsWritesStatAndOpenBoundedRecordOnce in compiler/nb2/interp"; exit 1; }; } && d=$(mktemp -d /tmp/w1214g-done.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(HostFsWritesStatAndOpenBoundedRecordOnce)\$" ./nb2/interp' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*HostFsWritesStatAndOpenBoundedRecordOnce([[:space:]]|\$)" "$d/log" || { echo "not ok in compiler/nb2/interp: HostFsWritesStatAndOpenBoundedRecordOnce"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: compiler/nb2/interp/host.ergo:39-145,249-323 models only ergo_fs_read_file and ergo_fs_read_dir among ergo_fs_* symbols. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/interp/host.ergo:38-150,211-340, std/native.externs:212-217,235-242,370, std/fs/host.ergo, std/fs/mapped.ergo, and compiler/nativert/ergo_fs.c to confirm the exact parameter types and return-tuple layouts (`Ints`, `Str`, `Strs` in `HostOp`) of all 13 `ergo_fs_*` operations.
2. Extend `isHostOp`, `hostArgsText`, and `hostValue` in `host.ergo`, and define `func hostExtraValueRC(h mut rcHeap, op HostOp) rv` in `host.ergo` unpacking all 13 operations into `rv` tuples (using `rvInt`, `allocStr`) so `NB2-INTERP-MODELS-QUEUE-ENDED-DEADLINE-AND-VIRTUAL-TIMELINE-P2` wires `case _: hostExtraValueRC(h, op)` in `seq.ergo:3131`.
3. Add `RunHostFull(p mir.Program, args []V, steps int, cores int) (Machine, Result) needs fs.Files | fs.Writes | fs.Scans | fs.Entries | io.Stderr | os.Process | os.Self | time.Clock | rand.Random | rand.Secure | exec.Runner` (keeping `RunHost` at its current `needs` signature so `compiler/nb2/cmd/nb2/main.ergo:239` continues compiling until `-P3` switches it) performing each of the 13 `ergo_fs_*` ops once through `std/fs`'s capabilities and inverting `fs.NotFound`/`fs.Denied`/`fs.Exists`/`fs.TooLarge`/`fs.Unsupported`/`fs.Failed` back into the exact errno/kind codes `std/fs` expects.
4. Add drawn-input `law HostFsWritesStatAndOpenBoundedRecordOnce(nameIdx uint8, body string)` in `host.ergo` running a MIR program over `fstest.NewMemory` (or `RunHostFull` + `Run` replay on `m.Tape`) verifying `write_file`, `stat`, `open_bounded`, `rename`, and `remove` execute once on the host and replay identically from `Machine.Tape`. Add mutant `interp-host-fswrites-stat-unpack` in `compiler/nb2/interp/testdata/mutants.json`. Run `ergo fmt`.

## Read first
compiler/nb2/interp/host.ergo:38-150,211-340; std/native.externs:212-217,235-242,370; std/fs/host.ergo; std/fs/mapped.ergo; compiler/nativert/ergo_fs.c.

## Ask
Decide alone.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/interp/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (a rule of today: two files of std/exec each declared Read and 64 bare calls became S108). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/interp/host.ergo, compiler/nb2/interp/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/interp && ../bin/ergo fmt --check ./nb2/interp'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/interp'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/interp`
4. `m=$(mktemp /tmp/w1214g-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^interp-host-fswrites-stat-unpack$' compiler/nb2/interp > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^interp-host-fswrites-stat-unpack$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214G brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it); AGENTS.md Tests (name the mutant each new law or test catches that nothing kills today; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
