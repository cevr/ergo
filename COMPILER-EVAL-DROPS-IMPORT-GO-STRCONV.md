Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# COMPILER-EVAL-DROPS-IMPORT-GO-STRCONV (branch ember/compiler-eval-drops-import-go-strconv, base 9d8d28ae033f6e1b41dbbcab01d3b465eb63c284 = origin ember/compiler-eval-drops-import-go-math (accepted): main 501 + the accepted std head (std strconv exports FormatUint and QuoteRune) + both accepted eval heads + the math unit)

## Why
No file of compiler/eval has the line `import go strconv`: the calls of FormatInt, FormatUint, Itoa, Quote, QuoteRune and FormatFloat in the four files are std strconv's, with the same text printed for every value.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'EvalFloatTextKeepsItsWidth' -- compiler/eval/ >/dev/null || { echo 'missing EvalFloatTextKeepsItsWidth in compiler/eval/'; exit 1; }; } && { ! git grep -nE '^import go strconv$' -- compiler/eval/verdict.ergo compiler/eval/value.ergo compiler/eval/law_runner.ergo compiler/eval/natives_pure.ergo; } && d=$(mktemp -d /tmp/gf-evstr.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])EvalFloatTextKeepsItsWidth\$" ./eval' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?EvalFloatTextKeepsItsWidth([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (d20d55b61): `git grep -n '^import go strconv' -- compiler/eval` -> cases.ergo:3 (another unit's), law_runner.ergo:8, natives_pure.ergo:5, value.ergo:5, verdict.ergo:2. Uses: verdict.ergo FormatUint ×15, FormatInt ×3, Itoa ×2, Quote, FormatFloat (line 154: `strconv.FormatFloat(f, 'g', -1, bits)`, Go's four-argument form with bits 32 or 64); value.ergo FormatInt ×2, FormatUint ×2, Quote ×2, FormatFloat; law_runner.ergo FormatUint, Itoa ×2; natives_pure.ergo FormatUint ×15, Itoa ×7, QuoteRune ×2, FormatInt. std strconv has no public FormatUint or QuoteRune yet: the parent adds them. std's FormatFloat is `FormatFloat(f float64, fmt byte, prec int) string` (std/strconv/ftoa.ergo:19): three arguments, 64 bits.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In each of the four files replace `import go strconv` by `import strconv`. 2. FormatInt(x, 10), FormatUint(x, 10), Itoa, Quote, QuoteRune keep their text (a literal base converts to strconv.Base; a base held in an int variable becomes strconv.Base(b) where the value is always 2..36: read each such site). 3. FormatFloat: Go's `strconv.FormatFloat(f, 'g', -1, bits)` has a bit size; std's has three arguments and formats a float64. For bits == 64 drop the argument. For bits == 32 the shortest text of a float32 is NOT the shortest text of the same number as a float64 (0.1 as a float32 prints 0.1; widened it prints 0.10000000149011612): use std's 32-bit form (grep -n 'func.*[Ff]loat32' std/strconv/ftoa.ergo: the law FormatFloat32AgreesWithGo at ftoa.ergo:88 names it). If std has no PUBLIC 32-bit form, ask the root (a Mac lane has the question channel) whether to export one in this unit: the assumption to work on meanwhile is yes, as `func FormatFloat32(f float32, fmt byte, prec int) string` beside FormatFloat with a line in docs/spec/stdlib.md, and std/strconv/ftoa.ergo plus docs/spec/stdlib.md join your writable paths. 4. Law in verdict.ergo beside the function that holds line 154: `law EvalFloatTextKeepsItsWidth(b uint32, c uint64)`: for the float32 of bits b (skip NaN) the text the function gives with bits 32 parses back (strconv.ParseFloat) to a float64 whose float32 conversion has bits b, and is no longer than the text given with bits 64 for the widened value; anchor: the float32 nearest 0.1 prints "0.1"; for a float64 of bits c the 64-bit text parses back to bits c. 5. Mutant rows eval-std-strconv-...: (a) the 32-bit branch formats the widened float64 (the anchor kills it); (b) one FormatUint site in verdict.ergo calls FormatInt on a converted int64 (a killer among the existing laws: find it by running; else extend your law with a value above the int64 range). Ledger rows go in compiler/eval/testdata/mutants.json (57 rows today: copy the shape of one; killers name a law or test of compiler/eval that exists and fails under the mutant: run it to see; if no existing law kills the mutant, write the law beside the function and name it). 6. Run the Done line and the accept lines.

## Read first
compiler/eval/verdict.ergo:1-5, 125-175, 230-250; grep -n 'strconv\.' in value.ergo, law_runner.ergo, natives_pure.ergo; std/strconv/strconv.ergo:20-30, 58-66, 96-116; std/strconv/ftoa.ergo:14-22, 85-100.

## From the root
At this base the lines to remove are exactly the four `import go strconv` lines (compiler/eval/law_runner.ergo, natives_pure.ergo, value.ergo, verdict.ergo). ONE MORE THING, from the root's read of the base: it holds a concrete test FormatArgumentFloat32FromBits (verdict.ergo, beside FormatArgumentMatchesReplayLiterals) that is the only killer of ledger row eval-std-math-float32-frombits. It is one case of YOUR law: write EvalFloatTextKeepsItsWidth so that it draws float32 and float64 values and so kills that row too (run the row fresh under your law with the test removed); then DELETE the test and set the row's killer to your law. If your law cannot kill it, leave the test and say why in the report. A call you change keeps Go's text: std strconv's FormatFloat, FormatInt, FormatUint, Quote and QuoteRune are Go's on the Go route. Run ergo fmt on every .ergo file you touch; a ledger row's from and to are as ergo fmt prints them; run residue AFTER the commit.

## Writable
compiler/eval/verdict.ergo, compiler/eval/value.ergo, compiler/eval/law_runner.ergo, compiler/eval/natives_pure.ergo, compiler/eval/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./eval'`
3. `go run ./scripts/mutants -check-apply compiler/eval`
4. `m=$(mktemp /tmp/gf-evstr-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^eval-std-strconv-' compiler/eval 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
