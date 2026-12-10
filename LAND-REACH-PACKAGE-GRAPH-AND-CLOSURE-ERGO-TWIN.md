Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LAND-REACH-PACKAGE-GRAPH-AND-CLOSURE-ERGO-TWIN (branch ember/land-reach-package-graph-and-closure-ergo-twin, base b83b93461836b60aabbd78fcb3d4d38c86115c7d = origin wf10/ember-land-reach-guards, accepted)

## Why
New pure-Ergo package compiler/landreach ports the graph half of scripts/land/reach/main.go:208-385 and 427-516 (`BuildGraph` from `(path, text)` entries of `ergo.mod` and `.ergo` files under `compiler`, `std`, `modules`, `examples`, resolving local and module-qualified imports and upward `ergo.mod` roots; `ImporterClosure`; `PackageChecks` batching `env CI=1 <ergo> check <pkgs...>` per module root in 8G scope; and `RecheckDirs` intersecting a head's importer closure with a landed diff's touched packages), proved by `law ImporterClosureAndRecheckMatchReach(seed uint64)`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'ImporterClosureAndRecheckMatchReach' -- compiler/landreach/ >/dev/null || { echo 'missing ImporterClosureAndRecheckMatchReach in compiler/landreach/'; exit 1; }; } && { git grep -n 'func BuildGraph(' -- compiler/landreach/ >/dev/null || { echo 'missing BuildGraph in compiler/landreach/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-lgraph.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])ImporterClosureAndRecheckMatchReach\$" ./landreach' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?ImporterClosureAndRecheckMatchReach([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (5136212c1f): `ls compiler/landreach` -> `No such file or directory`; `git grep -n 'ImporterClosureAndRecheckMatchReach' -- compiler` -> nothing (scripts/land/reach/main.go's package graph and recheck intersection exist only in Go).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/land/reach/main.go:208-395 (`graph`, `scanGraph`, `moduleOf`, `parseImports`, `touchedDirs`, `touchedPkgs`, `closure`) and :427-527 (`packageChecks`, `recheckChecks`, `shellQuote`), plus scripts/land/reach/main_test.go:80-290. 2. Create compiler/landreach/graph.ergo as a pure text/graph package (no `fs` or `exec` needed): `type SourceFile { Path string, Text string }`; `BuildGraph(mods []SourceFile, files []SourceFile) Graph` ignores paths outside `compiler/`, `std/`, `modules/`, `examples/` or with `.` / `_` segments (as `scanGraph` skips dot/underscore files and folders), maps each package folder to its nearest enclosing `ergo.mod` (`module <name>`), registers import path `<modName>/<rel>` (and for `std` its short package path `<rel>`, read `main.go:255-330` carefully so `import strings` and `import compiler/syntax` both resolve as Go's `scanGraph` resolves them!), parses `import [ALIAS] PATH` and `import ( ... )` blocks (skipping `import go ...`), and builds reverse `importers` edges. 3. Implement `TouchedDirs(paths []string) []string`, `TouchedPkgs(g Graph, paths []string) []string` (mirror `main.go:340-385` line for line), `ImporterClosure(g Graph, seeds []string) []string` (sorted transitive BFS over `importers`), `RecheckDirs(g Graph, headPaths []string, landedPaths []string) []string` (sorted `d` in `ImporterClosure(g, TouchedDirs(headPaths))` that are in `TouchedPkgs(g, landedPaths)`), and `PackageChecks(g Graph, dirs []string, ergoBin string) []string` (sorted by module root key, sorted packages per module, `systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 env CI=1 <quotedBin> check <pkgs...>`). 4. Write `law ImporterClosureAndRecheckMatchReach(seed uint64)`: generate seeded multi-module DAGs (`std/...`, `compiler/...`, `modules/m1/...`, `examples/e1/...`), verify transitive 2-hop and 3-hop importer reach, disjoint `RecheckDirs == []` (CLEAN), intersecting `RecheckDirs`, `import go` ignored, and single batched check line per module root. 5. Create compiler/landreach/testdata/mutants.json with rows `landgraph-transitive-hop-stopped` (1-hop only instead of BFS fixpoint), `landgraph-module-batch-split` (keyed by dir instead of `modRoot`), `landgraph-recheck-uses-direct-not-closure`, and `landgraph-std-import-unresolved`, all killed by the law. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
scripts/land/reach/main.go:208-395, 427-527; scripts/land/reach/main_test.go:80-290.

## From the root
CHANGED BY THE ROOT from the plan, and this paragraph wins over any line below that disagrees: the plan made a new package compiler/landgraph. The graph half joins the guard half in the package that already exists on your base, compiler/landreach (one package, one future caller: the reach command's entry). Your file is compiler/landreach/graph.ergo; your ledger rows are APPENDED to compiler/landreach/testdata/mutants.json with names starting "landgraph-"; change nothing in guards.ergo. Your base is the accepted guards head: fetch origin wf10/ember-land-reach-guards (b83b93461836b60aabbd78fcb3d4d38c86115c7d).

## Writable
compiler/landreach/graph.ergo, compiler/landreach/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./landreach && ../bin/ergo fmt --check ./landreach'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./landreach'`
3. `go run ./scripts/mutants -check-apply compiler/landreach`
4. `m=$(mktemp /tmp/gf-lgraph-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^landgraph-' compiler/landreach 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go tools) and LANG-COMPLETE-1209/planner.md section 6.3 (M2: port scripts/land to pure Ergo).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
