Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-STATION-STATS-DROPS-IMPORT-GO-RUNTIME (branch ember/examples-station-stats-drops-import-go-runtime, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
examples/station-stats/cmd/station-stats/main.ergo has no `import go` line and no `go.Foreign` in `main`'s `needs` row: `main` passes `os.NumCPU()` to `Parse`, law `ParseDefaultsToCores` beside `Parse` proves 1-arg `Parse` preserves any positive core count and 2-arg `Parse` overrides it, ledger row `station-stats-parse-ignores-cores` dies fresh, and `go run ./scripts/examples station-stats` passes.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'station-stats-parse-ignores-cores' -- examples/station-stats/testdata/mutants.json >/dev/null || { echo 'missing station-stats-parse-ignores-cores in examples/station-stats/testdata/mutants.json'; exit 1; }; } && { ! git grep -nE '^import go ' -- examples/station-stats/ || { echo 'import go remains in examples/station-stats/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-ststats.XXXXXX) && { sh -c 'cd examples/station-stats && ../../bin/ergo test --fresh -k "(^|[.])ParseDefaultsToCores\$" ./cmd/station-stats' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?ParseDefaultsToCores([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (a7d3a2b95b): `git grep -n '^import go ' -- examples/station-stats/` -> `examples/station-stats/cmd/station-stats/main.ergo:12:import go runtime`; line 60 `func main() fails os.Exit needs io.Console | os.Ambient | go.Foreign`, line 62 `let c = try Parse(host.Args(), runtime.NumCPU())`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read examples/station-stats/cmd/station-stats/main.ergo:1-66 (`import os` is already at line 16; `os.NumCPU() int needs os.Ambient` is in std/os on this base). 2. Delete `import go runtime` (line 12), drop `| go.Foreign` from `func main()` at line 60 (`func main() fails os.Exit needs io.Console | os.Ambient`), and replace `runtime.NumCPU()` at line 62 with `os.NumCPU()`. 3. Add law `ParseDefaultsToCores(raw int)` beside `Parse` (around line 43): map `raw` into `cores = 1 + ((raw % 64 + 64) % 64)` and verify `Parse([]string{"in.txt"}, cores)` returns `Command{Path: "in.txt", Workers: cores}` while `Parse([]string{"in.txt", "3"}, cores)` returns `Command{Path: "in.txt", Workers: 3}` (handling `os.Exit` as `false`). 4. Append ledger row `station-stats-parse-ignores-cores` to `examples/station-stats/testdata/mutants.json` (`origin`: `"wf10 EXAMPLES-STATION-STATS-DROPS-IMPORT-GO-RUNTIME"`, `file`: `"examples/station-stats/cmd/station-stats/main.ergo"`, `decl`: `"Parse"`, `from`: `"\t\tCommand{Path: args[0], Workers: cores}\n"`, `to`: `"\t\tCommand{Path: args[0], Workers: 1}\n"`, `rule`: `"Parse uses the caller's default core count when WORKERS is omitted."`, `killers`: `["examples/station-stats/cmd/station-stats:law:ParseDefaultsToCores"]`). 5. Format with `bin/ergo fmt`, run the Done line and every accept line.

## Read first
examples/station-stats/cmd/station-stats/main.ergo:1-66; examples/station-stats/testdata/mutants.json; std/os/os.ergo:1-45.

## Writable
examples/station-stats/cmd/station-stats/main.ergo, examples/station-stats/testdata/mutants.json, examples/station-stats/ergo.laws, examples/station-stats/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd examples/station-stats && ../../bin/ergo lint ./cmd/station-stats && ../../bin/ergo fmt --check ./cmd/station-stats'`
2. `sh -c 'cd examples/station-stats && ../../bin/ergo test --fresh -j 2 ./...'`
3. `go run ./scripts/examples station-stats`
4. `go run ./scripts/mutants -check-apply examples/station-stats`
5. `m=$(mktemp /tmp/gf-ststats-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^station-stats-parse-ignores-cores$' examples/station-stats 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go and Go interop) and NORTH_STAR.md (Go-free native execution across examples).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
