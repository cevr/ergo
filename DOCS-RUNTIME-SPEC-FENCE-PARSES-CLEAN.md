Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# DOCS-RUNTIME-SPEC-FENCE-PARSES-CLEAN (branch ember/docs-runtime-spec-fence-parses-clean, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`docs/spec/runtime.md:111-114` keeps the executable call `let payment = try timeout.After(500ms) { Gateway.Authorize(order) }` in its ````go` fence while placing the bodiless signature `func After[T, E, R](...)` in a ````text` signature block (matching decided grammar D-S5-3, which forbids bodiless non-extern `func` declarations), so `TestDecidedOnly`, `TestPositiveInputsParse`, and `TestNodeSpans` in `./internal/stage0/syntax` pass.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
go test -count=1 -run '^(TestDecidedOnly|TestPositiveInputsParse|TestNodeSpans)$' ./internal/stage0/syntax
```
Red at the base: RAN & READ at base a7d3a2b95b (and verify-runner 501 step 124 / 502 step 111): `go test -count=1 -run '^TestDecidedOnly$' ./internal/stage0/syntax` exits 1 with `decided_test.go:144: docs/spec/runtime.md#fence1.1: 2:107: S001 expected the function body "{", found newline`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `docs/spec/runtime.md:107-126`, `internal/stage0/fixtures/inputs.go:78-165`, and `internal/stage0/syntax/decided_test.go:134-165`. 2. `fixtures.SpecFences` parses every ````go` fence in `docs/spec/*.md`; under D-S5-3 (`decided_test.go:138-139`), a bodiless `func` declaration with no `extern` is rejected by `syntax.Parse` (`S001 expected the function body "{"`). Split `docs/spec/runtime.md:111-114` into the ````go` fence holding `let payment = try timeout.After(500ms) { Gateway.Authorize(order) }` followed by a ````text` fence (or inline code signature line, matching other std signature blocks in `docs/spec/runtime.md`) holding `func After[T, E, R](d duration, body own func() T fails E needs R) T fails E | Expired needs Scheduler | R`. 3. Run `go test -count=1 -short ./internal/stage0/syntax` and `go run ./scripts/residue`.

## Read first
docs/spec/runtime.md:107-130; internal/stage0/fixtures/inputs.go:78-165; internal/stage0/syntax/decided_test.go:134-165.

## Writable
docs/spec/runtime.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go test -count=1 -short ./internal/stage0/syntax`
2. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md (D-S5-3 decided grammar: bodiless non-extern func declarations retired) and verify-runner 501/502 red audit.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
