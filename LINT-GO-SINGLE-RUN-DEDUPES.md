Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-GO-SINGLE-RUN-DEDUPES (branch ember/lint-go-single-run-dedupes, base 0d9c46b1583b2d0b515fa59212dc34a23dac0b79 = the accepted head of LINT-PRINTS-A-FINDING-ONCE (origin branch wf10/lint-prints-a-finding-once = main 499 plus that unit))

## Why
LINT-PRINTS-A-FINDING-ONCE (your base) made the Ergo lint run drop repeated findings (compiler/lint/run.ergo: dedupeFindings at three returns, law RunEmitsEachFindingOnce) and made the recursive command walk in cmd/ergo/lint.go print a finding once. Its worker reported one thing left: the Go side of a single, non-recursive run (internal/stage0/lint/run.go) does not dedupe, so the two implementations of one contract can differ: the Ergo run returns a finding once where the Go run returns it twice. The identity of a finding is module (origin on the Go side), file, line, column, code and message: two findings that differ in any of the six are two findings.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
t=$(mktemp /tmp/lint-once.XXXXXX); go test -count=1 -v -timeout 20m -run '^TestRunEmitsEachFindingOnce$' ./internal/stage0/lint > "$t" 2>&1; r=$?; grep -a -E '^(--- |ok|FAIL)' "$t" | cut -c1-200; [ $r = 0 ] && grep -a -q -E '^--- PASS: TestRunEmitsEachFindingOnce ' "$t"
```
Red at the base: the test TestRunEmitsEachFindingOnce does not exist in ./internal/stage0/lint (exit 1: no PASS line). FIRST write the test alone and run it against the unchanged run.go: it must FAIL there with a repeated finding. If it passes on the unchanged run.go, the Go side already emits each finding once: stop, change nothing, and hand back that result with the test's input and output. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/lint/run.ergo: dedupeFindings and the law RunEmitsEachFindingOnce (what input the law builds so that one finding is produced more than once, and at which three returns the dedupe sits). 2. Read internal/stage0/lint/run.go: find the returns of the Go run that correspond. 3. Write TestRunEmitsEachFindingOnce in internal/stage0/lint (a new file run_once_test.go): the same input shape as the Ergo law's (a seeded property if the law is one: generated units, a failing seed prints its input), asserting that no two returned findings share origin, file, line, column, code and message, AND that two findings differing only in message both stay. Run it red. 4. Dedupe in run.go at the corresponding returns, keeping the first occurrence and the order. 5. One mutant row in internal/stage0/lint/testdata/mutants.json: the dedupe removed at one return, killed only by the new test; run it fresh once.

## Read first
compiler/lint/run.ergo (dedupeFindings, RunEmitsEachFindingOnce); internal/stage0/lint/run.go; cmd/ergo/lint.go (lintDiagKey, the walk's key); AGENTS.md "Tests"

## From the root
FOR THE EXE BOX (bite-cristian), one unattended turn: there is NO question channel here, whatever a line below says about asking: where the brief and the files do not settle something, state your assumption in the hand-back and go on. Accept line 2 prints the package's failing test names and their count: run it at the base first and keep its output; a name that fails at the base too is the base's own: list it, do not fix it. Keep to GOMAXPROCS 4 for every go command (the box is shared).

## Writable
internal/stage0/lint/run.go, internal/stage0/lint/run_once_test.go, internal/stage0/lint/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/stage0/lint/...`
2. `t=$(mktemp /tmp/lint-short.XXXXXX); go test -count=1 -short -timeout 30m ./internal/stage0/lint > "$t" 2>&1; grep -a -E '^(--- FAIL|ok|FAIL)' "$t" | cut -c1-200; grep -a -c -E '^--- FAIL' "$t"`
3. `go run ./scripts/mutants -check-apply internal/stage0/lint`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
