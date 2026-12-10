Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-POLLING-SLEEP-IN-LOOP (branch ember/lint-polling-sleep-in-loop, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`compiler/lint/polling_sleep.ergo` implements `polling-sleep-in-loop` (`L189`, `Strict`), flagging calls resolving to `time.Sleep` or `time.Scheduler.Sleep` (or `Scheduler.Sleep`) inside `for`/`range` loops in non-test `func` declarations (resetting loop depth across `func` literal boundaries unless the closure itself contains an enclosing loop, and honoring standard `// ergo-lint-disable-next-line polling-sleep-in-loop -- <reason>` suppressions). Held by `test PollingSleepInLoopFlagsProdForLoopAndAllowsSingleSleep` and mutant row `lint-polling-sleep-ignores-closure-boundary`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f compiler/lint/polling_sleep.ergo || { echo 'missing compiler/lint/polling_sleep.ergo'; exit 1; }; } && { git grep -F 'lint-polling-sleep-ignores-closure-boundary' -- compiler/lint/testdata/mutants.json >/dev/null || { echo 'missing lint-polling-sleep-ignores-closure-boundary in compiler/lint/testdata/mutants.json'; exit 1; }; } && sh -c 'cd compiler && ../bin/ergo test --fresh --filter "^(PollingSleepInLoopFlagsProdForLoopAndAllowsSingleSleep|RegistryBuiltinsAndPresetsAreConsistent)$" ./lint'
```
Red at the base: RAN & READ at base a7d3a2b95b: `compiler/lint/polling_sleep.ergo` does not exist and `polling-sleep-in-loop` (`L189`) is absent from `compiler/lint/registry.ergo`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/lint/rules_semantic.ergo` around `test-waits-on-time` (`L125`) to see how `time.Sleep` and `time.Scheduler.Sleep` / `Scheduler.Sleep` calls are identified in `compiler/lint`, plus `compiler/lint/registry.ergo:140-275` and `compiler/lint/run.ergo:30-186`. 2. Create a dedicated file `compiler/lint/polling_sleep.ergo` (keeping `rules_semantic.ergo` untouched!) implementing `CheckPollingSleepInLoop`: skip `_test.ergo` files and `KTestDecl`/`KLawDecl` declarations; inside each production `KFuncDecl` body, track `loopDepth` across `KForStmt` and `KRangeStmt`, resetting `loopDepth = 0` when descending into a `KFuncLit` body (so a spawned child task doing a single non-loop `Sleep` inside a loop that spawns tasks is NOT falsely flagged, whereas a loop inside that closure IS flagged!), and emit `polling-sleep-in-loop` (`L189`) when `loopDepth >= 1` on a `time.Sleep` / `Scheduler.Sleep` call. 3. Register `polling-sleep-in-loop` (`Code: "L189"`, `Strict`, `Instead: "wait on a channel, event, or timeout.After deadline instead of polling with Sleep inside a loop"`) in `compiler/lint/registry.ergo` and wire it in `compiler/lint/run.ergo` (`ruleHasRunner` + file/unit rule runner). 4. Add `test PollingSleepInLoopFlagsProdForLoopAndAllowsSingleSleep` in `compiler/lint/polling_sleep.ergo` covering: (a) `for` loop calling `time.Sleep(10ms)` -> flagged `L189`; (b) single `time.Sleep(10ms)` outside loop -> clean; (c) `for` loop passing `func() { time.Sleep(10ms) }` closure with no inner loop -> clean; (d) `_test.ergo` / `test` block -> skipped by `L189` (`L125` owns test sleeps); (e) `// ergo-lint-disable-next-line polling-sleep-in-loop -- periodic heartbeat` -> suppressed cleanly. 5. Add mutant row `lint-polling-sleep-ignores-closure-boundary` to `compiler/lint/testdata/mutants.json`.

## Read first
compiler/lint/rules_semantic.ergo:1-160; compiler/lint/registry.ergo:140-275; compiler/lint/run.ergo:30-186.

## From the root
Shares files with: LINT-LEDGER-ROWS-REANCHOR-OFF-GO-KILLERS (Ember Batch 21: compiler/lint/testdata/mutants.json via merge=ergo-mutants); LINT-NPATH-NESTING-AND-TRAVERSAL-DEPTH (L185..L187), LINT-PREFER-OPTION-COMBINATOR (L188), LINT-STRINGLY-ERROR-BRANCH (L190) (compiler/lint/registry.ergo:175-240, compiler/lint/run.ergo:30-186, compiler/lint/testdata/mutants.json). Keep to your ranges; move and reformat nothing.

## Writable
compiler/lint/polling_sleep.ergo, compiler/lint/registry.ergo, compiler/lint/run.ergo, compiler/lint/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./lint && ../bin/ergo fmt --check ./lint'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./lint'`
3. `go run ./scripts/mutants -check-apply compiler/lint`
4. `m=$(mktemp /tmp/lint-pollsleep-acc.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^lint-polling-sleep-' compiler/lint 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:72 (Fearless structured concurrency: event/deadline coordination over busy sleep loops) and LINT-QUALITY-1209/notes.md ('LINT-POLLING-SLEEP-IN-LOOP').

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
