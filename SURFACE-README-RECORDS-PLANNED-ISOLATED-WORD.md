Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# SURFACE-README-RECORDS-PLANNED-ISOLATED-WORD (branch ember/surface-readme-records-planned-isolated-word, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
docs/spec/README.md's generated surface block matches the parser and specification as checked by `go test -count=1 ./scripts/surface` (`TestREADMESurfaceIsCurrent`), listing the four planned words `[given gives isolated keeps]` and the `| \`isolated\` | planned |` row introduced when STM and `process.Run` isolation (`isolated func(...)`) entered `docs/spec/{grammar,types,stdlib}.md` (`docs/decisions.md:24`).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -Fq '| `isolated` | planned |' -- docs/spec/README.md || { echo 'missing planned isolated row in docs/spec/README.md'; exit 1; }; } && go test -count=1 -run '^TestREADMESurfaceIsCurrent$' ./scripts/surface
```
Red at the base: RAN at base a7d3a2b95b: `go test -count=1 ./scripts/surface` -> exit 1 (`main_test.go:27: docs/spec/README.md does not match the surface; Planned words (specified, not built): the README has 3 [given gives keeps], the count is 4 [given gives isolated keeps]; no README row for the planned isolated`). Also red in ~/.cache/ergo-verify/out/5136212c1ffc02430608de21895dc5db8acfb367/fails.txt (`closure sweep ./scripts/surface`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/surface/main.go:1-95, scripts/surface/main_test.go:1-35, and docs/spec/README.md around `<!-- surface: go run ./scripts/surface -write docs/spec/README.md -->`. 2. From the repository root, run `go run ./scripts/surface -write docs/spec/README.md` to refresh the surface block in `docs/spec/README.md` (moving previous use counts to the Previous column and recording `isolated` under `Planned words (specified, not built)` because `docs/spec/grammar.md`, `types.md:215`, and `stdlib.md:2295` specify `isolated func(...)` per `docs/decisions.md:24`). 3. Inspect `git diff docs/spec/README.md` to confirm only the surface block changed and `| \`isolated\` | planned |` is present. 4. Run Done and every accept line (including `go run ./scripts/residue`) and state in your request why the surface changed (`isolated` was added to `docs/spec` in STM/process.Run isolation without refreshing `docs/spec/README.md`).

## Read first
scripts/surface/main.go:1-95; scripts/surface/main_test.go:1-35; docs/spec/README.md; docs/decisions.md:24.

## Writable
docs/spec/README.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./scripts/surface`
2. `go test -count=1 ./scripts/surface`
3. `go run ./scripts/mutants -check-apply scripts/surface`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:17 (Spec and language surface diet) and docs/decisions.md:24 (STM and process.Run isolation specification).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
