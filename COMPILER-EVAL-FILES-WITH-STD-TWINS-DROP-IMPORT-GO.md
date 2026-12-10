Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# COMPILER-EVAL-FILES-WITH-STD-TWINS-DROP-IMPORT-GO (branch ember/compiler-eval-files-with-std-twins-drop-import-go, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
compiler/eval/natives_data.ergo and licence.ergo use std math's Abs, Inf, IsInf, IsNaN and NaN (std/math/math.ergo:17, 145-155: the same signatures as Go's), and cases.ergo uses std strconv's FormatInt (std/strconv/strconv.ergo:64: the base is a strconv.Base, a refined int that a literal 10 converts to, as compiler/build/cache.ergo:325 writes it). None of the three files has an `import go` line.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'eval-std-twin-' -- compiler/eval/testdata/mutants.json >/dev/null || { echo 'missing the ledger row eval-std-twin- in compiler/eval/testdata/mutants.json'; exit 1; }; } && { ! git grep -nE '^import go( |$)' -- compiler/eval/natives_data.ergo compiler/eval/licence.ergo compiler/eval/cases.ergo; } && sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./eval'
```
Red at the base: RAN in the lane (d20d55b61): `git grep -n '^import go' -- compiler/eval/natives_data.ergo compiler/eval/licence.ergo compiler/eval/cases.ergo` -> `compiler/eval/cases.ergo:3:import go strconv`, `compiler/eval/licence.ergo:2:import go math`, `compiler/eval/natives_data.ergo:2:import go math`. The names used (grep -o): natives_data: math.Abs, Inf ×2, IsInf ×2, IsNaN, NaN (its strconv is already std's: line 5 `import strconv`); licence: math.Inf ×2, NaN (strconv already std's); cases: strconv.FormatInt ×1.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In natives_data.ergo and licence.ergo replace the line `import go math` by `import math` (keep the import block in the order `ergo fmt` wants: run ../bin/ergo fmt on the file). The calls keep their text: std math's five functions have Go's signatures. 2. In cases.ergo replace `import go strconv` by `import strconv`; the one call `strconv.FormatInt(x, b)`: if b is the literal 10 nothing changes; if b is an int variable write `strconv.Base(b)` only when the value is always 2..36 (read the call), else keep base 10 as the caller means. 3. Build and test: `cd compiler && ../bin/ergo test --fresh -j 2 ./eval` (several minutes). 4. This unit adds no law: its proof is that compiler/eval's own laws and tests stay green, and two ledger rows named eval-std-twin-... that pin the swapped calls: (a) eval-std-twin-isinf: in natives_data.ergo the call `math.IsInf(` 's result negated at one site (write the from/to on that line); (b) eval-std-twin-format-int: in cases.ergo the base 10 replaced by 16. Each row's killer is an existing law or test of compiler/eval that fails under it: find it by applying the mutant by hand and running the package's tests; if nothing fails for (a) or (b), write a law beside the function (natives_data.ergo or cases.ergo) that does and name it as the killer. Ledger rows go in compiler/eval/testdata/mutants.json (57 rows today: copy the shape of one; killers name a law or test of compiler/eval that exists and fails under the mutant: run it to see; if no existing law kills the mutant, write the law beside the function and name it). 5. Run the Done line and the accept lines.

## Read first
compiler/eval/natives_data.ergo:1-8 and its math. sites (grep -n 'math\.'); compiler/eval/licence.ergo:1-7 and its math. sites; compiler/eval/cases.ergo:1-8 and its strconv. site; std/math/math.ergo:14-18, 143-156; std/strconv/strconv.ergo:58-65.

## From the root
FOR THE MAC or the exe box (nothing here needs a native Linux run); one unattended turn. CLASS 1: this unit is on the road OFF GO (the owner, 2026-12-09: "so that we get off of Go completely. I want this ASAP"): 1: off Go: M2, compiler packages import no Go package (compiler/eval: 3 of its 8 files that import Go need nothing new from std). Run the Done at the base FIRST and quote its exit code and last line (the planner's run at the base: exit 1 at main 501 f7062fcc8; last line: missing the ledger row eval-std-twin- in compiler/eval/testdata/mutants.json); if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command on the exe box. A package's testdata/mutants.json and compiler/ergo.cases are shared with other units running now: add your rows and lines, change no other line. Yours to decide (the planner's note): Decide alone. If a call's meaning would change (a base outside 2..36 reaching FormatInt), stop and report the site.

## Writable
compiler/eval/natives_data.ergo, compiler/eval/licence.ergo, compiler/eval/cases.ergo, compiler/eval/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval'`
2. `go run ./scripts/mutants -check-apply compiler/eval`
3. `m=$(mktemp /tmp/gf-evtwin-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^eval-std-twin-' compiler/eval 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
