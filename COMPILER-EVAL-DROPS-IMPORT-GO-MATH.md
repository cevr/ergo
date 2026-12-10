Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# COMPILER-EVAL-DROPS-IMPORT-GO-MATH (branch ember/compiler-eval-drops-import-go-math, base 949a8c0052598b28adf61a67ac5647005f327feb = origin wf10/gofree-base-2: main 501 + the accepted std head (std math has Float64bits, Float64frombits, Float32bits, Float32frombits; std strconv has FormatUint and QuoteRune) + the two accepted eval heads (natives_data.ergo, licence.ergo and cases.ergo already import std math; natives_pure.ergo already uses std utf8, sha256 and crc32))

## Why
No file of compiler/eval has the line `import go math`: ops.ergo (Float64frombits ×3), value.ergo (Float64bits, Float64frombits ×9, IsNaN ×7), verdict.ergo (Float32frombits) and natives_pure.ergo (Float32bits ×2, Float32frombits ×2, Float64bits, Float64frombits, IsNaN, Trunc) call std math, whose bit casts the parent unit adds.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'eval-std-math-' -- compiler/eval/testdata/mutants.json >/dev/null || { echo 'missing the ledger row eval-std-math- in compiler/eval/testdata/mutants.json'; exit 1; }; } && { ! git grep -nE '^import go math$' -- compiler/eval/ops.ergo compiler/eval/value.ergo compiler/eval/verdict.ergo compiler/eval/natives_pure.ergo; } && sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./eval'
```
Red at the base: RAN in the lane (d20d55b61): `git grep -n '^import go math' -- compiler/eval` -> licence.ergo:2, natives_data.ergo:2 (another unit's), natives_pure.ergo:3, ops.ergo:2, value.ergo:2, verdict.ergo:1. std math has no Float64bits yet (`grep -n '^func Float64bits' std/math/*.ergo` -> nothing): the parent STD-MATH-EXPORTS-THE-FLOAT-BIT-CASTS adds the four casts.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In each of the four files replace `import go math` by `import math` (run ../bin/ergo fmt on the file for the import order). The calls keep their text (the parent gave std math Go's four names; IsNaN and Trunc are std/math/math.ergo:151 and :26). The strings "math.ToInt8" ... in natives_pure.ergo's name table (1351-1370) are the names of natives and stay. 2. `cd compiler && ../bin/ergo test --fresh -j 2 ./eval`. 3. No new law: the proof is compiler/eval's laws staying green and two ledger rows named eval-std-math-...: (a) eval-std-math-float32-frombits: in verdict.ergo the Float32frombits call replaced by float32(Float64frombits(uint64(x))); (b) eval-std-math-isnan: in value.ergo one IsNaN test replaced by false. Each row's killer is an existing law or test of compiler/eval that fails under it (apply by hand, run the tests); if none fails, write the law beside the function and name it. Ledger rows go in compiler/eval/testdata/mutants.json (57 rows today: copy the shape of one; killers name a law or test of compiler/eval that exists and fails under the mutant: run it to see; if no existing law kills the mutant, write the law beside the function and name it). 4. Run the Done line and the accept lines.

## Read first
compiler/eval/ops.ergo:1-3 and grep -n 'math\.'; the same for value.ergo, verdict.ergo, natives_pure.ergo:1-10, 1480-1530; std/math/math.ergo (the parent's four functions).

## From the root
At this base the lines to remove are exactly: compiler/eval/natives_pure.ergo:3, ops.ergo:2, value.ergo:2, verdict.ergo:1 (`import go math`). The `import go strconv` lines in the same files are the NEXT unit's (it stacks on your head): leave them. The precedent of this batch (the amd64model head): if an existing law already kills your row's mutant, add the row with that law as its killer and write no new law; show it by the fresh row run. If no law kills it, add the smallest law beside the function it is about. std math's NaN, Trunc and the bit casts must give Go's bits: a call you change keeps its argument and result types as they were.

## Writable
compiler/eval/ops.ergo, compiler/eval/value.ergo, compiler/eval/verdict.ergo, compiler/eval/natives_pure.ergo, compiler/eval/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval'`
2. `go run ./scripts/mutants -check-apply compiler/eval`
3. `m=$(mktemp /tmp/gf-evmath-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^eval-std-math-' compiler/eval 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes the Go route) and LANG-COMPLETE-1209/planner.md section 6.2/6.3 (milestone M2, Go-free repository: what replaces each Go tool before the deletion).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
