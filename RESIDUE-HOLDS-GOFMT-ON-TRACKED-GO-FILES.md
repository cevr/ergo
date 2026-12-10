Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RESIDUE-HOLDS-GOFMT-ON-TRACKED-GO-FILES (branch ember/residue-holds-gofmt-on-tracked-go-files, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
All tracked non-generated, non-testdata `.go` files pass `gofmt` (`internal/rpcgen/schema_test.go`, `internal/selfhostcheck/host_primitives_test.go`, and `internal/selfhostcheck/native_corpus_test.go` are formatted), and `internal/residue` registers rule `GoFilesAreFormatted` using in-process `go/format.Source` (memoized via `memoFile`) over tracked `.go` files outside `internal/linked/` and `/testdata/` so `go run ./scripts/residue` catches unformatted Go files before landing. Held by `TestGoFilesAreFormatted` and mutant row `residue-gofmt-skips-test-files`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'residue-gofmt-skips-test-files' -- internal/residue/testdata/mutants.json >/dev/null || { echo 'missing residue-gofmt-skips-test-files in internal/residue/testdata/mutants.json'; exit 1; }; } && test -z "$(git ls-files '*.go' | grep -v '^internal/linked/' | grep -v '/testdata/' | xargs gofmt -l)" && go test -count=1 -run '^TestGoFilesAreFormatted$' ./internal/residue
```
Red at the base: RAN at base a7d3a2b95b: `git ls-files '*.go' | grep -v '^internal/linked/' | grep -v '/testdata/' | xargs gofmt -l` prints `internal/rpcgen/schema_test.go`, `internal/selfhostcheck/host_primitives_test.go`, `internal/selfhostcheck/native_corpus_test.go` (matching ~/.cache/ergo-verify/out/5136212c1ffc02430608de21895dc5db8acfb367/logs/105-gate-full.log `== gofmt: FAILED`), while `go run ./scripts/residue` currently checks no Go formatting.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/residue/ratchet_rules.go:45-80, internal/residue/ratchet_rules_test.go:1-60, internal/residue/rules.go:1-60, and internal/residue/memo_test.go (so Rule.Inputs matches what the rule reads!). 2. Run `gofmt -w internal/rpcgen/schema_test.go internal/selfhostcheck/host_primitives_test.go internal/selfhostcheck/native_corpus_test.go`. 3. Create `internal/residue/gofmt_rules.go` defining `GoFilesAreFormatted(t TB)` and helper `goFileFormatProblems(rel string, src []byte) []string`: iterate `for _, rel := range inputsOf([]string{"*.go", "!internal/linked/"})` (skipping `missing(...)` and `strings.Contains("/"+filepath.ToSlash(rel), "/testdata/")` BEFORE calling `readFile`, exactly as `ratchet_rules.go:63` does so `TestMemoKeepsWhatARuleReads` stays green!), call `memoFile("gofmt-rule", rel, ...)` reading `src` via `readFile` and comparing `bytes.Equal(src, formatted)` from `go/format.Source(src)`, reporting `fmt.Sprintf("%s: not gofmt-formatted (run gofmt -w %s)", rel, rel)`. 4. Register `{Name: "GoFilesAreFormatted", Check: GoFilesAreFormatted, Inputs: []string{"*.go", "!internal/linked/"}}` in alphabetical order in `internal/residue/rules.go`. 5. Add `internal/residue/gofmt_rules_test.go` with `TestGoFilesAreFormatted` verifying formatted `.go` and `*_test.go` sources pass and unformatted `.go` and `*_test.go` sources fail, and append mutant row `residue-gofmt-skips-test-files` (mutating `gofmt_rules.go` so `*_test.go` files are skipped, killed by `internal/residue:TestGoFilesAreFormatted`). 6. Run Done and every accept line (confirm `TestMemoKeepsWhatARuleReads` passes inside `go test -count=1 -short ./internal/residue`!).

## Read first
internal/residue/ratchet_rules.go:45-85; internal/residue/ratchet_rules_test.go:1-60; internal/residue/rules.go:1-65; internal/residue/memo_test.go:1-60.

## Writable
internal/rpcgen/schema_test.go, internal/selfhostcheck/host_primitives_test.go, internal/selfhostcheck/native_corpus_test.go, internal/residue/gofmt_rules.go, internal/residue/gofmt_rules_test.go, internal/residue/rules.go, internal/residue/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/residue ./internal/rpcgen`
2. `go test -count=1 -short ./internal/residue`
3. `go run ./scripts/mutants -check-apply internal/residue`
4. `m=$(mktemp /tmp/res-gofmt-acc.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 4GiB -run '^residue-gofmt-' internal/residue 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): AGENTS.md:17 (fast/full gate hygiene) and DAILY-RIFF/2026-12-10-verdict.md (Change 4: fold verify-runner checks into fast/landing checks).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
