Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-SPEC-ASSUMPTIONS-ARE-DECIDED-ERGO-TWIN (branch ember/hygiene-spec-assumptions-are-decided-ergo-twin, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
compiler/hygiene/assumptions.ergo has `func UndecidedAssumptions(name string, text string, decisions string) []string` answering one finding per match of `\b(q\d+) assumption\b` in the spec text whose qN does not occur in decisions as a whole word: `docs/spec/<name>: "qN assumption" has no docs/decisions.md entry` (Go's %q), in the order of the matches, with the law AssumptionNeedsItsDecision.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'AssumptionNeedsItsDecision' -- compiler/hygiene/ >/dev/null || { echo 'missing AssumptionNeedsItsDecision in compiler/hygiene/'; exit 1; }; } && { git grep -n 'func UndecidedAssumptions(' -- compiler/hygiene/assumptions.ergo >/dev/null || { echo 'no UndecidedAssumptions in compiler/hygiene/assumptions.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-hassume.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])AssumptionNeedsItsDecision\$" ./hygiene' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?AssumptionNeedsItsDecision([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (d20d55b61): `ls compiler/hygiene` -> `No such file or directory` (no Ergo twin of any residue rule exists); `git grep -n 'UndecidedAssumptions' -- 'compiler/*.ergo'` -> nothing. The Go: internal/residue/spec_text.go:32-34 (specAssumption) and 208-223.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
The Ergo home of the repository rules is the package compiler/hygiene (new with the first of these units; the plan of LANG-COMPLETE-1209 names it: the rules that survive Go's removal are ported one by one, then `ergo verify hygiene` runs them: that wiring is a later unit, not this one). One file per rule; a rule is a pure function from text to findings ([]string, each finding the exact text the Go rule prints), so the units share no type. The Go rule stays and keeps judging the tree until NB-7b; this unit adds its Ergo twin, proved by a law over planted texts (port the cases of the Go rule's own test). 1. Port it (lower-case q only, as the Go pattern; the word boundary before q and after `assumption`; the decisions test is `\bqN\b`: q12 does not satisfy q1). 2. Law AssumptionNeedsItsDecision(seed uint64): generate a spec text with up to four assumptions q<number> at seeded places (some preceded by a letter, as in `seq3 assumption`, which is no match) and a decisions text holding a seeded subset of the numbers, some only as a prefix of a longer number (q1 present only as q12); the findings are exactly the matches whose number is not a whole word of decisions. 3. Mutant rows hygiene-spec-assumptions-...: (a) the decisions test is a substring test (q12 satisfies q1); (b) the left word boundary dropped (seq3 matches). Ledger: compiler/hygiene/testdata/mutants.json; if it does not exist yet create it in the shape of std/http/testdata/mutants.json ({"about": "...", "mutants": [ ... ]}; a row has name, origin "wf10 <this unit's id>", file, decl, from, to, rule, killers ["compiler/hygiene:law:<Law>"]); another unit may create it at the same time: the landing merges the two by rows. `go run ./scripts/mutants -check-apply compiler/hygiene` tells you when a row's from text does not apply. Run the Done line and the accept lines (std's regex package is std/regex: read its exported functions with grep -n '^func [A-Z]' std/regex/*.ergo; where a Go pattern uses a feature std/regex lacks, write the match by hand over the string and say so in the function's comment: do not change std/regex in this unit).

## Read first
internal/residue/spec_text.go:30-35, 205-225; internal/residue/spec_text_test.go.

## From the root
FOR THE MAC or the exe box (nothing here needs a native Linux run); one unattended turn. CLASS 1: this unit is on the road OFF GO (the owner, 2026-12-09: "so that we get off of Go completely. I want this ASAP"): 1: off Go: M2, the repository's own rules run without Go (go run ./scripts/residue is in every gate and every accept list; internal/residue is 13,431 lines of Go). Run the Done at the base FIRST and quote its exit code and last line (the planner's run at the base: exit 1 at main 501 f7062fcc8; last line: missing AssumptionNeedsItsDecision in compiler/hygiene/); if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command on the exe box. compiler/hygiene is NEW with these units and several of them run at once on other lanes: create the folder and its testdata/mutants.json if your base lacks them (copy the shape of a neighbouring compiler package's ledger), and write only your own .ergo file and your own rows; the root merges the ledgers row by row. Yours to decide (the planner's note): Decide alone. The Go function is the specification: where its behaviour is unclear, run the Go rule's test (go test -count=1 -run <its test> ./internal/residue) with your case added locally to see what it answers, then remove the case.

## Writable
compiler/hygiene/assumptions.ergo, compiler/hygiene/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/gf-hassume-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-spec-assumptions-' compiler/hygiene 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
