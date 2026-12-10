Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LAND-REACH-COMMAND-ENTRY-IN-ERGO (branch ember/land-reach-command-entry-in-ergo, base 38e02f9ab836f2bc451775c1ea5c65056f7c6fb9 = origin wf10/ember-land-reach-graph: the accepted head of LAND-REACH-PACKAGE-GRAPH-AND-CLOSURE-ERGO-TWIN (compiler/landreach: guards + graph))

## Why
`compiler/landreach/run.ergo` implements `TrialChecks`, `RecheckChecks`, and `Run(args []string, env Map[string, string]) int needs exec.Runner | fs.Files | io.Stdout | io.Stderr` matching `scripts/land/reach` (`-root`, `-tsv`, `-diff`, `-ergo`, `-recheck`, `-head-diff`, `-landed-diff` and `REACH_ROOT`/`REACH_TSV`/`REACH_DIFF`/`REACH_ERGO`, printing `CLEAN` when `-recheck` has no checks, exiting 0/1/2), proved by `law ReachRunTrialAndRecheckMatchGo`, 4 fresh-killed `^landreach-run-` mutant rows, and a building CLI entry `compiler/cmd/landreach/main.ergo` with zero `import go`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'ReachRunTrialAndRecheckMatchGo' -- compiler/landreach/ >/dev/null || { echo 'missing ReachRunTrialAndRecheckMatchGo in compiler/landreach/'; exit 1; }; } && { [ -f compiler/cmd/landreach/main.ergo ] && ! git grep -nE '^import go ' -- compiler/landreach/ compiler/cmd/landreach/; } && d=$(mktemp -d /tmp/gf-lrcmd.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])ReachRunTrialAndRecheckMatchGo\$" ./landreach && ../bin/ergo build -o '"$d"'/landreach ./cmd/landreach' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?ReachRunTrialAndRecheckMatchGo([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at accepted landreach head (38e02f9ab8): `git grep -n 'landreach' -- compiler/cmd/` -> nothing (`compiler/landreach` has `guards.ergo` and `graph.ergo` and zero callers anywhere in `compiler/`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/landreach/guards.ergo` (`ParseGuards`, `MatchGuard`, `GuardCommand`, `ScopeLine`), `compiler/landreach/graph.ergo` (`BuildGraph`, `TouchedDirs`, `TouchedPkgs`, `ImporterClosure`, `RecheckDirs`, `PackageChecks`), and `scripts/land/reach/main.go:25-95, 220-415` (`run`, `scanGraph`, `changed`, `trialChecks`, `recheckChecks`). 2. In `compiler/landreach/run.ergo`, implement: (a) `TrialChecks(g Graph, guards []Guard, paths []string, ergoBin string) []string` (deduplicating `ScopeLine(GuardCommand(gd, cap))` in guard-then-path order, followed by `PackageChecks(g, sortedClosureDirs, ergoBin)` when `ergoBin != ""`); (b) `RecheckChecks(g Graph, guards []Guard, headPaths []string, landedPaths []string, ergoBin string) []string` (emitting a guard's `ScopeLine` only when `headPaths` matches `gd` AND `landedPaths` matches `gd`, using the first `landedPaths` match's capture, followed by `PackageChecks(g, RecheckDirs(g, headPaths, landedPaths), ergoBin)` when `ergoBin != ""`); (c) directory scanner over `compiler`, `std`, `modules`, `examples` under `root` via `fs.Files` (skipping `.git`, `testdata`, `vendor`, `node_modules`, `_` or `.` directories as `scanGraph` in `scripts/land/reach/main.go` does) feeding `BuildGraph`; (d) `git --no-optional-locks -C <root> diff --name-only <range>` via `exec.Runner`; (e) `Run(args []string, env Map[string, string]) int needs exec.Runner | fs.Files | io.Stdout | io.Stderr` parsing `-root`/`--root` (`REACH_ROOT`, default `"."`), `-tsv` (`REACH_TSV`, default `<root>/scripts/land/reach.tsv`), `-diff` (`REACH_DIFF`), `-ergo` (`REACH_ERGO`, default `"bin/ergo"`), `-recheck`, `-head-diff`, `-landed-diff`, `-h`/`--help`. 3. Add `law ReachRunTrialAndRecheckMatchGo(seed uint64)` testing `Run` with `fstest.MapFS` + `exec.Script` across trial mode, `-recheck` emitting `CLEAN`, `-recheck` intersecting guards + packages, `REACH_*` env defaults, and usage error exit 2. 4. Create `compiler/cmd/landreach/main.ergo` (25 lines, modeled on `compiler/cmd/ergo/main.ergo`: bind `os.Process`, `exec.Runner`, `fs.Files`, `io.Stdout`, `io.Stderr`; convert non-zero `code` via `os.ParseCode(code)` into `os.Exit{Code: parsed, Message: ""}` — NO `import go`). 5. Append 4 rows `^landreach-run-` to `compiler/landreach/testdata/mutants.json` killed by `compiler/landreach:law:ReachRunTrialAndRecheckMatchGo`.

## Read first
compiler/landreach/guards.ergo:1-200; compiler/landreach/graph.ergo:1-80, 315-480; scripts/land/reach/main.go:1-100, 210-415; compiler/cmd/ergo/main.ergo:18-38.

## Writable
compiler/landreach/run.ergo, compiler/landreach/testdata/mutants.json, compiler/cmd/landreach/main.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./landreach && ../bin/ergo lint ./cmd/landreach && ../bin/ergo fmt --check ./landreach ./cmd/landreach'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./landreach'`
3. `go run ./scripts/mutants -check-apply compiler/landreach`
4. `m=$(mktemp /tmp/gf-lrcmd-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^landreach-run-' compiler/landreach 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go tools under scripts/) and wf10 state.md 2026-12-10T13:48:40Z (`LAND-REACH-COMMAND-ENTRY-IN-ERGO` owed caller of `compiler/landreach`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
