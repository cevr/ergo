Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-NPATH-NESTING-AND-TRAVERSAL-DEPTH (branch ember/lint-npath-nesting-and-traversal-depth, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`compiler/lint/metrics.ergo` computes `BodyMetrics { Cognitive int, Cyclomatic int, NPath int64, MaxNesting int, MaxMemberChain int, Exits int, Lines int }` in one fused `AnalyzeBodyWith` walk, `compiler/lint/registry.ergo` registers `npath-complexity` (`L185`, default max `256`), `nesting-depth` (`L186`, default max `4`), and `member-traversal-depth` (`L187`, default max `3`), and `compiler/lint/run.ergo` dispatches all enabled metric rules from one `AnalyzeBodyWith` call per function. Held by `law NPathMultipliesSequenceAndAddsMatch`, `law EarlyReturnLowersNestingDepth`, and mutant rows `lint-metrics-npath-adds-sequence` and `lint-metrics-nesting-counts-elseif`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'npath-complexity' -- compiler/lint/registry.ergo >/dev/null || { echo 'missing npath-complexity in compiler/lint/registry.ergo'; exit 1; }; } && { git grep -F 'lint-metrics-npath-adds-sequence' -- compiler/lint/testdata/mutants.json >/dev/null || { echo 'missing lint-metrics-npath-adds-sequence in compiler/lint/testdata/mutants.json'; exit 1; }; } && sh -c 'cd compiler && ../bin/ergo test --fresh --filter "^(NPathMultipliesSequenceAndAddsMatch|EarlyReturnLowersNestingDepth|RegistryBuiltinsAndPresetsAreConsistent)$" ./lint'
```
Red at the base: RAN & READ at base a7d3a2b95b: `compiler/lint/registry.ergo` ends at `L184` (`orphan-package`) with no `npath-complexity`, `nesting-depth`, or `member-traversal-depth` rules, and `compiler/lint/metrics.ergo` evaluates cognitive and cyclomatic complexity separately without `BodyMetrics`, `NPath`, `MaxNesting`, or `MaxMemberChain`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/lint/metrics.ergo:1-669`, `compiler/lint/registry.ergo:1-275` (note `L183` and `L184` are already taken, so use **`L185`**, **`L186`**, **`L187`**!), and `compiler/lint/run.ergo:30-186` (where `cognitive-complexity` and `cyclomatic-complexity` currently run). 2. In `compiler/lint/metrics.ergo`, define `type BodyMetrics { Cognitive int, Cyclomatic int, NPath int64, MaxNesting int, MaxMemberChain int, Exits int, Lines int }` and `AnalyzeBodyWith(p syntax.Parsed, fi FileInfo, b Bindings, body syntax.Node, sc mut MetricsScratch) BodyMetrics` (keep existing `CognitiveComplexityWith` / `CyclomaticComplexityWith` wrappers delegating or intact so existing callers and mutant rows in `compiler/lint/testdata/mutants.json` still apply cleanly!): sequential statements multiply `NPath` via saturating `int64` (`MaxInt64`), `if` without `else` multiplies by `1 + npath(cond) + npath(then) - 1` (at least `2` for a plain `if`), `if/else` and `match`/`catch` arms add arm NPaths, `else if` keeps the outer `if`'s nesting depth (matching `cogIfChain`), `KSelectorExpr` chains count field/method hops past non-package-import roots (`MaxMemberChain`: `a.b.c.d` where `a` is a value has chain depth `3`; `pkg.Val.b` has chain depth `1` when `b.Typed` identifies `pkg` as a package name, or syntax fallback skipping leading lowercase package identifier only when typed bindings mark it as `PkgName`), and `KReturnStmt` counts explicit exits. 3. Register `npath-complexity` (`L185`, default max `256`, `Strict`, `Instead: "extract independent sequential branches into focused helper functions or early returns"`), `nesting-depth` (`L186`, default max `4`, `Strict`, `Instead: "invert guard conditions into early returns or continue statements to flatten control-flow nesting"`), and `member-traversal-depth` (`L187`, default max `3`, `Strict`, `Instead: "delegate the operation to the owning record or pass only the needed sub-value instead of chaining field traversals"`) in `compiler/lint/registry.ergo`, add them in alphabetical order to `ruleHasRunner` (`compiler/lint/run.ergo:142-185`), and emit findings from one `AnalyzeBodyWith` call per declaration when any of the 5 body-metric rules is active. 4. Prove `law NPathMultipliesSequenceAndAddsMatch` (`k` in `1..5` sequential `if`s yield `1 << k`, while a `k`-arm `match` yields `k`) and `law EarlyReturnLowersNestingDepth` (`if !c { return d }; body` has strictly smaller `MaxNesting` than `if c { body } else { d }` whenever `body` branches) beside `AnalyzeBodyWith` in `compiler/lint/metrics.ergo`. 5. Append mutant rows `lint-metrics-npath-adds-sequence` (replacing saturating multiply with add) and `lint-metrics-nesting-counts-elseif` (incrementing nesting depth on `else if`) to `compiler/lint/testdata/mutants.json`.

## Read first
compiler/lint/metrics.ergo:1-669; compiler/lint/registry.ergo:1-275; compiler/lint/run.ergo:30-186; /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/research/LINT-QUALITY-1209/notes.md.

## From the root
Shares files with: LINT-LEDGER-ROWS-REANCHOR-OFF-GO-KILLERS (Ember Batch 21: compiler/lint/testdata/mutants.json via merge=ergo-mutants); LINT-PREFER-OPTION-COMBINATOR (L188), LINT-POLLING-SLEEP-IN-LOOP (L189), LINT-STRINGLY-ERROR-BRANCH (L190) (compiler/lint/registry.ergo:175-240, compiler/lint/run.ergo:30-186, compiler/lint/testdata/mutants.json); LINT-L164-WIDE-INTERFACE-SIDES-AGREE (compiler/lint/testdata/mutants.json via merge=ergo-mutants). Keep to your ranges; move and reformat nothing.

## Writable
compiler/lint/metrics.ergo, compiler/lint/registry.ergo, compiler/lint/run.ergo, compiler/lint/testdata/mutants.json, compiler/lint/config.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./lint && ../bin/ergo fmt --check ./lint'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./lint'`
3. `go run ./scripts/mutants -check-apply compiler/lint`
4. `m=$(mktemp /tmp/lint-npath-acc.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^lint-metrics-(npath-adds-sequence|nesting-counts-elseif)$' compiler/lint 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:93 and LINT-QUALITY-1209/owner.md ('complexity metrics like cyclomatic complexity or cognitive complexity ... we can do it better because the language is better').

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
