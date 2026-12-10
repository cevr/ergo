Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# COMPILER-AMD64MODEL-AND-EMIT-FLOAT-TEST-DROP-IMPORT-GO-MATH (branch ember/compiler-amd64model-and-emit-float-test-drop-import-go-math, base d2c75dae8cc892d7caf49d1267b1ca639d57897b = origin wf10/std-rows-math: main 501 + the accepted std rows and the math bit casts it needs)

## Why
compiler/objfmt/amd64model/decode_amd64.ergo and model.ergo and compiler/nb2/emit/float_test.ergo have no `import go math` line: their Float64bits, Float64frombits, Float32bits, Float32frombits, Sqrt and FMA calls are std math's (the casts from the parent unit; Sqrt and FMA are std/math/math.ergo:32 and :42).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'amd64model-std-math-' -- compiler/objfmt/amd64model/testdata/mutants.json >/dev/null || { echo 'missing the ledger row amd64model-std-math- in compiler/objfmt/amd64model/testdata/mutants.json'; exit 1; }; } && { ! git grep -nE '^import go( |$)' -- compiler/objfmt compiler/nb2/emit; } && sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./objfmt/amd64model'
```
Red at the base: RAN in the lane (d20d55b61): `git grep -n '^import go' -- compiler/objfmt compiler/nb2/emit` -> compiler/nb2/emit/float_test.ergo:1, compiler/objfmt/amd64model/decode_amd64.ergo:3, compiler/objfmt/amd64model/model.ergo:3, each `import go math`. Sites: decode_amd64.ergo:314 `func lowSingle(v uint64) float32 { math.Float32frombits(uint32(v & uint64(0xffffffff))) }`, :319, :496-526 (the SSE operations of the instruction model).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In the three files replace `import go math` by `import math` (../bin/ergo fmt for the order); the calls keep their text. 2. `cd compiler && ../bin/ergo test --fresh -j 2 ./objfmt/amd64model` and `../bin/ergo check ./nb2/emit` (the emit package's tests run native binaries and are the root's to run on Linux; on the Mac check and fmt are your proof for float_test.ergo, and say so in the report). 3. No new law: one ledger row amd64model-std-math-low-single in compiler/objfmt/amd64model/testdata/mutants.json (if the package has no ledger, create it in the shape of compiler/objfmt/testdata/mutants.json): lowSingle answers float32(Float64frombits(v)) (the double's value narrowed, not the low 32 bits cast). Its killer is an existing law or test of the package that fails under it (apply by hand and run); if none fails, write `law LowSingleReadsTheLowHalf(b uint32, hi uint32)` beside lowSingle (Float32bits(lowSingle(uint64(hi) << 32 | uint64(b))) == b for every non-NaN pattern, and for NaN patterns too if the cast keeps payloads: it does) and name it. 4. Run the Done line and the accept lines.

## Read first
compiler/objfmt/amd64model/decode_amd64.ergo:1-5, 310-320, 490-530; compiler/objfmt/amd64model/model.ergo:1-5 and grep -n 'math\.'; compiler/nb2/emit/float_test.ergo:1-20.

## From the root
FOR THE MAC or the exe box (nothing here needs a native Linux run); one unattended turn. CLASS 1: this unit is on the road OFF GO (the owner, 2026-12-09: "so that we get off of Go completely. I want this ASAP"): 1: off Go: M2, compiler packages import no Go package (compiler/objfmt/amd64model and compiler/nb2/emit). Run the Done at the base FIRST and quote its exit code and last line (the planner's run at the base: exit 1 at main 501 f7062fcc8; last line: missing the ledger row amd64model-std-math- in compiler/objfmt/amd64model/testdata/mutants.json); if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command on the exe box. A package's testdata/mutants.json and compiler/ergo.cases are shared with other units running now: add your rows and lines, change no other line. Yours to decide (the planner's note): Decide alone.

## Writable
compiler/objfmt/amd64model/decode_amd64.ergo, compiler/objfmt/amd64model/model.ergo, compiler/objfmt/amd64model/testdata/mutants.json, compiler/nb2/emit/float_test.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./objfmt/amd64model && ../bin/ergo fmt --check ./objfmt/amd64model'`
2. `sh -c 'cd compiler && ../bin/ergo check ./nb2/emit && ../bin/ergo fmt --check ./nb2/emit'`
3. `go run ./scripts/mutants -check-apply compiler/objfmt/amd64model`
4. `m=$(mktemp /tmp/gf-a64m-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^amd64model-std-math-' compiler/objfmt/amd64model 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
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
