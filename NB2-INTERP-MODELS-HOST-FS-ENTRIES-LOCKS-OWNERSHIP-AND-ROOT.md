Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-INTERP-MODELS-HOST-FS-ENTRIES-LOCKS-OWNERSHIP-AND-ROOT (branch ember/nb2-interp-models-host-fs-entries-locks-ownership-and-root, base 0a9d815d5461417b214578d4f0a22546f21026c1 = origin ember/nb2-interp-models-queue-ended-deadline-and-virtual-timeline-p2 at 0a9d815d54 (its parent's head, judged on the Mac; STACKED: the parent is not in the trial yet))

## Why
Eliminate the final 4 of the 11 `nb2agree` refusals (`fsentries`, `fslocks`, `fsownership`, `fsroot` — bringing `nb2agree` to `refused 0`) by modelling `ergo_fs_lstat_entry`, `ergo_fs_dir_page`, `ergo_fs_resolve`, `ergo_fs_readlink`, `ergo_fs_symlink`, `ergo_fs_ownership`, `ergo_fs_lock`, `ergo_fs_unlock`, and `HostRoot` handle operations (`ergo_root_open`, `ergo_root_open_root`, `ergo_root_name`, `ergo_root_read_file`, `ergo_root_read_dir`, `ergo_root_stat`, `ergo_root_close`) in `compiler/nb2/interp`.

Class: R1 agreement refusal cause 30 (final 4 of 11 refused programs in nb2agree: `fsentries`, `fslocks`, `fsownership`, `fsroot`): host FS entries/dirpage/links/ownership/locks and `HostRoot` handle operations unmodelled in `compiler/nb2/interp`

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E '^(law|test) HostRootLifecycleAndTapeReplayMatchPlainAndRC[ ([{]' -- compiler/nb2/interp || { echo 'missing HostRootLifecycleAndTapeReplayMatchPlainAndRC in compiler/nb2/interp'; exit 1; }; } && d=$(mktemp -d /tmp/r1-u30.XXXXXX) && t="$d/test.log" && sh -c 'cd compiler && ../bin/ergo test --fresh -run "^HostRootLifecycleAndTapeReplayMatchPlainAndRC$" ./nb2/interp' > "$t" 2>&1 && grep -E '^ok (law |test )?([A-Za-z0-9_]+[.])*HostRootLifecycleAndTapeReplayMatchPlainAndRC([[:space:]]|$)' "$t" && sh -c 'cd compiler && ../bin/ergo build -o "$1/nb2" ./nb2/cmd/nb2' sh "$d" && printf 'fsentries=compiler/nb2/testdata/fsentries.ergo\nfslocks=compiler/nb2/testdata/fslocks.ergo\nfsownership=compiler/nb2/testdata/fsownership.ergo\nfsroot=compiler/nb2/testdata/fsroot.ergo\n' > "$d/list.txt" && NB2AGREE_LIST="$d/list.txt" NB2AGREE_ONLY_LIST=1 NB2AGREE_JOBS=2 NB2AGREE_NB2="$d/nb2" sh compiler/nb2/nb2agree.sh "$d/agree" > "$d/agree.log" 2>&1 && ! grep -E '^(REFUSED|DISAGREE|FOUND|STALE) ' "$d/agree.log" && grep -E '^agree [1-9][0-9]* refused 0 disagree 0 of ' "$d/agree.log" && rm -rf "$d"
```
Red at the base: NOT SCREENED by the root. The planner read: red after NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP (on bd51a4b560, `/tmp/nb2agree-g505/outcomes.txt` reports `REFUSED fsentries`, `REFUSED fslocks`, `REFUSED fsownership`, and `REFUSED fsroot` at their initial `ergo_fs_mkdir` / `ergo_fs_remove` setup calls; once Unit 29 lands those setup ops, they immediately hit `ergo_fs_lstat_entry`, `ergo_fs_lock`, `ergo_fs_ownership`, and `ergo_root_open`). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Adds no new exported package or script; widens `RunHost` (`compiler/nb2/interp/host.ergo:190`) and `observe`/`run`/`onNb2Test`/`main` (`compiler/nb2/cmd/nb2/main.ergo:148, 208, 227, 1172`) with `fs.Owns | fs.Pages` plus a host value/closure argument for `fs.LockFile`/`fs.UnlockFile` and `fs.OpenRoot`: specifically, just as `main.ergo:1172` (which holds `os.Ambient`) passes `os.NumCPU()` as `cores int` into `RunHost`, pass `fs.NewHost()` and `func(dir string) fs.HostRoot fails fs.NotFound | fs.Denied | fs.Failed { try fs.OpenRoot(dir) }` from `main.ergo` (and `fs.NewTestHost()` + `func(dir string) fs.HostRoot fails fs.NotFound | fs.Denied | fs.Failed { try fs.OpenTestRoot(os.TestFolderHandle(), dir) }` in `onNb2Test` at `main.ergo:208`, which holds `os.TestAmbient`!). That keeps `onNb2Test` 100% free of `os.Ambient`!
2. Read `std/native.externs` lines 345-363, `std/fs/{entries,locks,roots}.ergo`, and `compiler/nativert/ergo_fs.c`:
   - Host-tape FS entry/link/ownership/lock ops in `compiler/nb2/interp/host.ergo` + `seq.ergo`: `ergo_fs_lstat_entry`, `ergo_fs_dir_page`, `ergo_fs_resolve`, `ergo_fs_readlink`, `ergo_fs_symlink`, `ergo_fs_ownership`, `ergo_fs_lock`, and `ergo_fs_unlock`. Maintain a live lock table (`map[int]fs.FileLock`, next id starting at 1) on `hostState` during `RunHost` so `ergo_fs_lock` records the synthetic lock id `n` (or `-1` when contended/none) on `Machine.Tape` and `ergo_fs_unlock(n)` releases `locks[n]` during `RunHost` while replaying as unit from the tape during `CheckRCHost`!
   - `HostRoot` handle cells (`ergo_root_open`, `ergo_root_open_root`, `ergo_root_name`, `ergo_root_read_file`, `ergo_root_read_dir`, `ergo_root_stat`, `ergo_root_close`):
     * `ergo_root_name(h) string` and `ergo_root_close(h)` are pure handle cell operations on a `HostRoot` cell (`{name string, closed bool, hostIdx int}` in `m.cells` and `rcKindRoot` in `rcHeap`, where `ergo_root_close` marks the cell `closed = true` AND, during `RunHost`, closes the underlying live `fs.HostRoot` held in `hostState.roots[hostIdx]` via a host-tape notification or on `ergo_root_close`!).
     * `ergo_root_open(dir)`, `ergo_root_open_root(parent, dir)`, `ergo_root_read_file(r, path)`, `ergo_root_read_dir(r, path)`, and `ergo_root_stat(r, path)` are host-tape operations: when `r` is already marked `closed` in the interpreter cell, return `(-1, "file already closed")` (matching `ergo_fs.c` and Go's closed `os.Root`, which `fsroot.ergo` specifically tests after `opened()`'s `acquire ergo_root_close` runs on return!); otherwise perform via `hostState.roots[r.hostIdx]`, record on `Machine.Tape`, and allocate the `HostRoot` cell on `ergo_root_open` / `ergo_root_open_root` success (`e == 0`) in both plain and RC interp.
3. Add a drawn-input `law HostRootLifecycleAndTapeReplayMatchPlainAndRC(dir string, body string)` in `compiler/nb2/interp/host.ergo` testing `ergo_root_open`, `ergo_root_name`, `ergo_root_read_file`, `ergo_root_close`, and post-close `"file already closed"` across `Call` and `CheckRCHost` with 0 leaked root cells. Add mutant rows `interp-host-root-locks-closed-read` and `interp-host-root-locks-open-fail-no-cell` in `compiler/nb2/interp/testdata/mutants.json`. Run `ergo fmt` and `go run ./scripts/residue` after commit.

## Read first
compiler/nb2/interp/host.ergo,compiler/nb2/interp/handle.ergo,compiler/nb2/interp/seq.ergo,compiler/nb2/cmd/nb2/main.ergo,compiler/nb2/testdata/fsentries.ergo,compiler/nb2/testdata/fslocks.ergo,compiler/nb2/testdata/fsownership.ergo,compiler/nb2/testdata/fsroot.ergo,std/fs/roots.ergo,std/fs/locks.ergo,compiler/nativert/ergo_fs.c

## Ask


## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/interp/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. A ROADMAP ROW (batch 61), cut by the root on 12-15 from the planner's row with every parent accepted or judged. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/interp/host.ergo, compiler/nb2/interp/handle.ergo, compiler/nb2/interp/interp.ergo, compiler/nb2/interp/seq.ergo, compiler/nb2/interp/testdata/mutants.json, compiler/nb2/cmd/nb2/main.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/interp && ../bin/ergo lint ./nb2/cmd/nb2 && ../bin/ergo fmt --check ./nb2/interp ./nb2/cmd/nb2'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/interp ./nb2/cmd/nb2'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/interp`
4. `m=$(mktemp /tmp/r1-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^interp-host-root-locks-' compiler/nb2/interp 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Verify scoped `nb2agree.sh` on `fsentries`, `fslocks`, `fsownership`, and `fsroot` reports `agree 4 refused 0 disagree 0 of 4` and zero RC leaks, including `fsroot`'s closed-root-after-return check.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
