Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2CLOSURE-MUTANT-LEDGER (branch ember/nb2closure-mutant-ledger, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
`scripts/nb2closure` has a `scripts/nb2closure/testdata/mutants.json` ledger (matching its `scripts/*` neighbours `agreejudge`, `buildcost`, `corpuscells`, `examples`, `land`, `mutants`, `registercheck`, `unitcheck`) and a seeded declaration-reach property `TestClosureReachMatchesGraphOracle` in `scripts/nb2closure/main_test.go`, with every row in `scripts/nb2closure/testdata/mutants.json` applying cleanly and killed fresh.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
m=$(mktemp /tmp/eb-nb2cl.XXXXXX) && { { test -f scripts/nb2closure/testdata/mutants.json && grep -F 'TestClosureReachMatchesGraphOracle' scripts/nb2closure/main_test.go >/dev/null || { echo 'missing scripts/nb2closure/testdata/mutants.json or TestClosureReachMatchesGraphOracle'; exit 1; }; } && go run ./scripts/mutants -fresh -workers 2 -run '^nb2closure-' scripts/nb2closure 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN `test -f scripts/nb2closure/testdata/mutants.json` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`scripts/nb2closure` has `main.go` and `main_test.go` but no `testdata/mutants.json`, unlike all 8 sibling Go tool packages under `scripts/`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/nb2closure/main.go` (and any sibling `.go` files in `scripts/nb2closure/`), `scripts/nb2closure/main_test.go`, and `scripts/registercheck/testdata/mutants.json` as the exact JSON ledger schema model. 2. Add a seeded property `TestClosureReachMatchesGraphOracle` in `scripts/nb2closure/main_test.go` that generates seeded multi-package synthetic Ergo trees (with exported functions, unexported helpers, methods on unexported types, `test`/`law` declarations, test-only imports, and `import go` edges), computes `Of(dir, root)` and compares reachable packages, functions, and `GoImports` against a plain BFS reference over the generated call graph (printing seed and sources on failure). 3. Create `scripts/nb2closure/testdata/mutants.json` with `nb2closure-*` mutant rows covering test/law exclusion, test-only import exclusion, unexported-type method reach, and `lean.allow` stale-entry detection (`TestLeanClosureIsAllowed`). 4. Run gofmt, done_cmd, and accept_cmds.

## Read first
scripts/nb2closure/main.go:1-94; scripts/nb2closure/main_test.go:1-111; scripts/registercheck/testdata/mutants.json:1-40.

## Writable
scripts/nb2closure/main_test.go, scripts/nb2closure/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./scripts/nb2closure/...`
2. `t=$(mktemp /tmp/eb-nb2clt.XXXXXX) && go test -count=1 -v -timeout 30m ./scripts/nb2closure 2>&1 | tee "$t" && grep -E '^--- PASS: TestClosureReachMatchesGraphOracle ' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply scripts/nb2closure`
4. `m=$(mktemp /tmp/eb-nb2clm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 scripts/nb2closure 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md lines 22-24 (seeded property against a reference model, paired with a package mutant ledger).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
