Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP-P1 (branch ember/nb2-interp-models-host-fs-writes-stat-clone-and-bounded-map-p1, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/nb2/interp/mapped.ergo models ergo_mapped_of and ergo_mapped_id and preserves physical paths in plain and RC interp. `compiler/nb2/interp/mapped.ergo` models `ergo_mapped_new`, `ergo_mapped_text`, `ergo_mapped_size`, `ergo_mapped_close`, `ergo_mapped_clone`, and always returns `""` for `ergo_mapped_physical_path` (`:28-30,:62-64`), lacking `ergo_mapped_of(text, dev, ino, physicalPath) handle` and `ergo_mapped_id(h) (bool, int, int)` (`std/native.externs:371-372`, `compiler/nativert/ergo_mapped.c`). Because `interp.ergo:913` and `seq.ergo:1227` already route `strings.HasPrefix(name, "ergo_mapped_")` to `mappedExtern` and `mappedExternRC`, implement `ergo_mapped_of`, `ergo_mapped_id`, and `ergo_mapped_physical_path` inside `mapped.ergo` so `ergo_mapped_new` (`MapText`) answers `(false, 0, 0)` and `""` while `ergo_mapped_of` (`MapBounded`) answers `(true, dev, ino)` and `physicalPath` in both plain and RC modes with 0 RC leaks. Proved by `law MappedOfPreservesIdAndPhysicalPathInRC` and mutants `interp-host-fswrites-mapped-id` and `interp-host-fswrites-mapped-physpath`.

Class: R1 agreement refusal cause 29 (mapbounded), part 1 of 3: ergo_mapped_of, ergo_mapped_id, and physical path preservation in compiler/nb2/interp/mapped.ergo

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) MappedOfPreservesIdAndPhysicalPathInRC([^A-Za-z0-9_]|\$)" -- compiler/nb2/interp || { echo "missing law or test MappedOfPreservesIdAndPhysicalPathInRC in compiler/nb2/interp"; exit 1; }; } && d=$(mktemp -d /tmp/w1214g-done.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(MappedOfPreservesIdAndPhysicalPathInRC)\$" ./nb2/interp' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*MappedOfPreservesIdAndPhysicalPathInRC([[:space:]]|\$)" "$d/log" || { echo "not ok in compiler/nb2/interp: MappedOfPreservesIdAndPhysicalPathInRC"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing law or test MappedOfPreservesIdAndPhysicalPathInRC in compiler/nb2/interp". The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: compiler/nb2/interp/mapped.ergo:11-69 has no ergo_mapped_of or ergo_mapped_id and hardcodes "" for ergo_mapped_physical_path. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/interp/mapped.ergo:1-74, compiler/nativert/ergo_mapped.c, and std/native.externs:364-372.
2. In `mappedExtern` (`mapped.ergo:11`): for `ergo_mapped_new`, store `V{..unit(), N: 0, S: args[0].S, Xs: []V{IntV(0), IntV(0), V{..unit(), S: ""}}}`; for `ergo_mapped_of`, store `V{..unit(), N: 1, S: args[0].S, Xs: []V{IntV(args[1].N), IntV(args[2].N), V{..unit(), S: args[3].S}}}` (check `ergo_mapped.c` for exact `hasID` rule when `physicalPath == ""` or `dev/ino`); answer `ergo_mapped_physical_path` with `xsOf(m.cells[c])[2].S` (or `""` when `Xs` is empty) and `ergo_mapped_id` with the 3-tuple `(boolV(m.cells[c].N != 0), IntV(xsOf(m.cells[c])[0].N), IntV(xsOf(m.cells[c])[1].N))`.
3. In `mappedExternRC` (`mapped.ergo:44`): store `[hasID, dev, ino, physLen]` in `capTys` and `text + physicalPath` in `str` (or split by `textLen` in `capTys`: `capTys: []int{hasID, dev, ino, text.Len()}`, `str: text + phys`, which requires NO child string cell allocation and therefore leaks nothing when `dropCell` frees `rcKindMapped`!), returning `allocStr(h, c.str[:c.capTys[3]])` for `ergo_mapped_text`, `c.capTys[3]` for `ergo_mapped_size`, `allocStr(h, c.str[c.capTys[3]:])` for `ergo_mapped_physical_path`, and `rv{..rvZero(), xs: []rv{rvInt(c.capTys[0]), rvInt(c.capTys[1]), rvInt(c.capTys[2])}}` for `ergo_mapped_id`.
4. Add drawn-input `law MappedOfPreservesIdAndPhysicalPathInRC(text string, dev int, ino int, phys string)` in `mapped.ergo` running a MIR program calling `ergo_mapped_new`, `ergo_mapped_of`, `ergo_mapped_text`, `ergo_mapped_size`, `ergo_mapped_id`, and `ergo_mapped_physical_path` through `CheckRC` with 0 leaks. Add mutants `interp-host-fswrites-mapped-id` and `interp-host-fswrites-mapped-physpath` in `compiler/nb2/interp/testdata/mutants.json`. Run `ergo fmt`.

## Read first
compiler/nb2/interp/mapped.ergo:1-74; compiler/nativert/ergo_mapped.c; std/native.externs:364-372.; AGENTS.md "Tests".

## Ask
Decide alone.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/interp/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/interp/mapped.ergo, compiler/nb2/interp/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/interp && ../bin/ergo fmt --check ./nb2/interp'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/interp'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/interp`
4. `m=$(mktemp /tmp/w1214g-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^interp-host-fswrites-mapped-(id|physpath)$' compiler/nb2/interp > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^interp-host-fswrites-mapped-(id|physpath)$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
