Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MUTANTS-ERGO-RUNS-A-KILLER-IN-THE-KILLERS-PACKAGE-P2 (branch ember/mutants-ergo-runs-a-killer-in-the-killers-package-p2, base 416ffa4366d168dac207fd133be1f5508c2f1fb3 = origin wf10-keep/trial at 20:00Z 12-15 (git fetch origin wf10-keep/trial; an ancestor of the branch tip))

## Why
`stageMutantScratch` (`compiler/cmd/ergo/mutants_cmd.ergo:1059-1072`) copies only the mutated package's flat `.ergo` files with no `ergo.mod` or sibling packages, and `MutantExecCommand` (`:110-114`) always ends argv with `"."` inside that flat folder. Replace the flat copy by a scratch module copy under `.ergo-mutant-run`: copy the module directory once per run, overwrite and restore the one mutated file on every exit path per row, reject outside-module killers via `mutants.ResolveKillerInModule`, and run `test --fresh -k ^NAME$ ./PKGREL` with `Dir` at the scratch module root. Proved in memory (`fstest.NewMemory` + `exec.Script`) by `law MutantKillerRunsInTheKillersPackage` and mutants `cmd-ergo-mutants-pkgrel-dot` and `cmd-ergo-mutants-skip-restore`.

Class: R4 tool twin (mutants), part 2 of 2: compiler/cmd/ergo/mutants_cmd.ergo stages a scratch module root, runs killers in ./PKGREL, and restores mutated files

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) MutantKillerRunsInTheKillersPackage([^A-Za-z0-9_]|\$)" -- compiler/cmd/ergo || { echo "missing law or test MutantKillerRunsInTheKillersPackage in compiler/cmd/ergo"; exit 1; }; } && d=$(mktemp -d /tmp/w1214g-done.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(MutantKillerRunsInTheKillersPackage)\$" ./cmd/ergo' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*MutantKillerRunsInTheKillersPackage([[:space:]]|\$)" "$d/log" || { echo "not ok in compiler/cmd/ergo: MutantKillerRunsInTheKillersPackage"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: compiler/cmd/ergo/mutants_cmd.ergo:113 hardcodes "." in MutantExecCommand and :1059-1072 writes only flat basename files into scratchDir; no MutantKillerRunsInTheKillersPackage. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/cmd/ergo/mutants_cmd.ergo:103-135,700-1085,1230-1370 and compiler/mutants/plan.ergo (`ResolveKillerInModule`).
2. Stage a scratch module tree once per run (walking the enclosing module root's `ergo.mod`, `ergo.laws`, and package `.ergo` files into `.ergo-mutant-run/mod`); for each mutant row, write `mutatedSrc` at its module-relative path before running its killers and restore the original `FileSrcs[fileIdx]` on every return path (normal, runner error, refusal), removing the scratch module root at the end of the run.
3. Update `MutantExecCommand` (or add `MutantModuleExecCommand` and update callers/existing unit tests in `mutants_cmd.ergo:1247,1355`) using `mutants.ResolveKillerInModule`: run `exec.New(program, []string{"test", "--fresh", "-k", filterPat, pkgArg}).WithDir(scratchModuleDir)`, and mark an outside-module killer as unjudged/refused rather than running it in the wrong package.
4. Add drawn-input `law MutantKillerRunsInTheKillersPackage` in `mutants_cmd.ergo` using `fstest.NewMemory` and a recording/scripted `exec.Runner` over drawn same-package, sibling-package (`b:law:L` killing a row of `a/x.ergo`), and outside-module killers, verifying argv's package argument, mutated source visibility during the run, exact source restoration after the row, and failure on outside-module killers. Update any existing row on `MutantExecCommand` (`mutants.json:1084`) if its anchor lines shifted, and add `cmd-ergo-mutants-pkgrel-dot` and `cmd-ergo-mutants-skip-restore` in `compiler/cmd/ergo/testdata/mutants.json`. Run `ergo fmt`.

## Read first
compiler/cmd/ergo/mutants_cmd.ergo:103-135,700-1085,1230-1370; compiler/mutants/plan.ergo; scripts/mutants/main.go:60-210.

## Ask
Decide alone: copy once per run into scratch module root and restore per row (never run two mutated files concurrently in one scratch).

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/cmd/ergo/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (the owner ruled it today, q70). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/cmd/ergo/mutants_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./cmd/ergo'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./cmd/ergo'`
3. `go run ./scripts/mutants -check-apply compiler/cmd/ergo`
4. `m=$(mktemp /tmp/w1214g-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cmd-ergo-mutants-(pkgrel-dot|skip-restore)$' compiler/cmd/ergo > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^cmd-ergo-mutants-(pkgrel-dot|skip-restore)$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
