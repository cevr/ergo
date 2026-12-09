Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# TASK-VERDICT-TWO-ROWS-HAVE-KILLERS (branch ember/task-verdict-two-rows-have-killers, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Both surviving rows in internal/task/testdata/mutants.json (`verdict-step-twice` at internal/task/verdict.go:222 and `verdict-settle-dropped` at internal/task/verdict.go:244) are killed on a fresh mutant run of `internal/task` by in-package tests in `internal/task/verdict_test.go`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
m=$(mktemp /tmp/eb-taskmut.XXXXXX) && { { grep -F 'TestVerdictsSettleRunWritesReplaysAfterWrite' internal/task/verdict_test.go >/dev/null || { echo 'missing TestVerdictsSettleRunWritesReplaysAfterWrite in internal/task/verdict_test.go'; exit 1; }; } && go run ./scripts/mutants -fresh -workers 2 -run '^verdict-(step-twice|settle-dropped)$' internal/task 2>&1 | tee "$m" && grep -E '^mutants: 2 judged: 2 killed$' "$m" && rm -f "$m"; }
```
Red at the base: READ internal/task/verdict.go:222-255 and internal/task/verdict_test.go:179-192 at 838e044cd658a111277519302921092f33144d8d (confirming known-reds.md:336): `TestVerdictsRunAStepOnce` runs `r.Verdicts(..., VerdictMode{})` with `Fresh: false`, so when `done[s.ID()]` is bypassed (`ok && false`), the duplicate step hits `r.Store` instead of running twice (`m.runs[0]` stays 1 and `verdict-step-twice` survives); `verdict-settle-dropped` names only `cmd/ergo:TestTaskGateReplaysWhatHolds` and has no in-package test exercising `r.RunWrites` in `internal/task/verdict_test.go`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/task/verdict.go:206-265 and internal/task/verdict_test.go:1-195 (`verdictModel`). 2. Strengthen `TestVerdictsRunAStepOnce` in `internal/task/verdict_test.go:179-192` so it exercises intra-run deduplication directly: assert `!rep.Steps[1].Stored` on the `VerdictMode{}` run AND run a `VerdictMode{Fresh: true}` case on two tasks sharing one step asserting `m.runs[0] == 1` (killing `verdict-step-twice` when `done[s.ID()]` is skipped). 3. Add `TestVerdictsSettleRunWritesReplaysAfterWrite` in `internal/task/verdict_test.go` over `verdictModel` with two steps where step 0 reads `["src", "ergo.laws"]`, step 1 mutates `m.files["ergo.laws"]` during its run, and `r.RunWrites` classifies `"ergo.laws"` as a run-write: verify a second `r.Verdicts` call on the resulting `m.files` replays step 0 (`Stored: true`, `m.runs[0] == 1`), whereas mutating ``src`` forces a re-run (killing `verdict-settle-dropped`). 4. Add `"internal/task:TestVerdictsSettleRunWritesReplaysAfterWrite"` to `verdict-settle-dropped`'s `killers` (and `anchor.tests` if used) in `internal/task/testdata/mutants.json:184-193`. 5. Run gofmt, done_cmd, and accept_cmds.

## Read first
internal/task/verdict.go:205-275; internal/task/verdict_test.go:1-195; internal/task/testdata/mutants.json:135-196.

## Writable
internal/task/verdict_test.go, internal/task/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/task/...`
2. `t=$(mktemp /tmp/eb-taskt.XXXXXX) && go test -count=1 -v -timeout 30m ./internal/task 2>&1 | tee "$t" && grep -E '^--- PASS: TestVerdictsSettleRunWritesReplaysAfterWrite ' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply internal/task`
4. `m=$(mktemp /tmp/eb-taskall.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^verdict-' internal/task 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md lines 22-25 (every mutant row in a package's ledger is killed by a fast in-process check) and docs/decisions.md line 101 (AFFECTED-BY-DEFAULT verdict store correctness).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
