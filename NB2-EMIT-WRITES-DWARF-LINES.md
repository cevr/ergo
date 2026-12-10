Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-EMIT-WRITES-DWARF-LINES (branch ember/nb2-emit-writes-dwarf-lines, base f46dafddb1f023211526aa74ee37d821a5070f2b = origin branch ember/lc-nb2-emit-entry-host-console (main 501 plus the entry-console unit, which edits compiler/nb2/emit/entry.ergo; its Done and rows are green in the root's run on Linux))

## Why
`compiler/nb2/emit` populates DWARF 5 `.debug_line` (and `.debug_info`/`.debug_abbrev` via `compiler/objfmt/debug`) alongside the already-landed `.ergo_obs` table (`obs.ergo`), mapping emitted `.text` PCs back to their `.ergo` file and line, proved by law `EmittedNativeImageMapsTextPcsToErgoLines`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'EmittedNativeImageMapsTextPcsToErgoLines' -- compiler/nb2/emit/ >/dev/null || { echo 'missing EmittedNativeImageMapsTextPcsToErgoLines in compiler/nb2/emit/'; exit 1; }; } && d=$(mktemp -d /tmp/eb-dwarf.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])EmittedNativeImageMapsTextPcsToErgoLines\$" ./nb2/emit' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?EmittedNativeImageMapsTextPcsToErgoLines([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: READ compiler/nb2/emit/obs.ergo and ran `git grep -n 'debug_line\|DecodeLines' -- compiler/nb2/emit/` at 838e044cd658a111277519302921092f33144d8d: 0 matches (commit `f7c43ae835` wired `.ergo_obs` in `obs.ergo` over `mir.Func.Pos`, leaving `.debug_line` unpopulated in `compiler/nb2/emit`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/nb2/emit/obs.ergo` + `obs_test.ergo` (commit `f7c43ae835`), `compiler/objfmt/debug/line.ergo` (`lineTable`, `DecodeLines`), `compiler/objfmt/debug/image.ergo` (`WriteELF64`), and `compiler/nb2/emit/entry.ergo` + `func.ergo`. 2. Record instruction-level source line/col positions (or block/call/fault positions plus function prologue `mir.Func.Pos`) onto MIR instructions in `fromcheck`/`mir` where absent, keeping relative/base `.ergo` filenames so stage2 == stage3 build determinism holds across directories. 3. In `compiler/nb2/emit`, feed each emitted function's PC offsets and source positions into `compiler/objfmt/debug`'s DWARF 5 `.debug_line` builder alongside `ObsTable` when constructing the object in `objectWith`, without copying `emit.Ctx` (`TestNb2EmitCopiesNoContext` must stay 0 copies!). 4. Add law `EmittedNativeImageMapsTextPcsToErgoLines` in `compiler/nb2/emit/dwarf_test.ergo` (following `obs_test.ergo`) decoding `.debug_line` with `debug.DecodeLines` on seeded multi-function linked ELF64 images and verifying every emitted Ergo function's PCs resolve to its declaration's `.ergo` file and line range. 5. Format with `bin/ergo fmt`, add `nb2-emit-dwarf-*` rows to `compiler/nb2/emit/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
compiler/nb2/emit/obs.ergo:1-45; compiler/nb2/emit/obs_test.ergo:1-99; compiler/objfmt/debug/line.ergo:180-460; compiler/objfmt/debug/image.ergo:250-310; compiler/nb2/emit/entry.ergo:1-140.

## From the root
FOR THE EXE BOX (Linux x86-64: the native ELF your law links DOES execute here), one unattended turn. NATIVE MAIN LINE, on the road off Go. Your base is newer than the plan this unit was written against: trust the tree you are in; find each place by its text, not by line number. Run the Done at the base FIRST and quote its exit code and last line; if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command. compiler/nb2 is in the linked closure: after your last source commit run `go run ./scripts/linked` and commit what it rewrites as its own commit. The emit copy guards stay at zero: `go test -count=1 -run 'TestNb2EmitCopiesNoContext' ./internal/...` (find the package with git grep) before you hand back, with its output quoted. Paths in the line table are RELATIVE to the module root, never absolute: two builds of the same source in two different directories give byte-identical images (assert that in the law: build the same seeded program under two different root names and compare the bytes). Do not edit compiler/nb2/emit/entry.ergo beyond what the line table needs, and name each function you touched in compiler/nb2/fromcheck (other accepted heads edit that folder).

## Writable
compiler/nb2/emit, compiler/nb2/mir, compiler/nb2/fromcheck, compiler/objfmt/debug, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/emit && ../bin/ergo lint ./objfmt/debug && ../bin/ergo fmt --check ./nb2/emit ./objfmt/debug'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/emit ./objfmt/debug'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/emit`
4. `m=$(mktemp /tmp/eb-dwarfm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^nb2-emit-dwarf-' compiler/nb2/emit 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves docs/decisions.md lines 49-55 (NB-7a deterministic native self-build with DWARF debug info over `compiler/objfmt`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
