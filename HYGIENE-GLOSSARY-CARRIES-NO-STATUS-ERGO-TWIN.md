Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-GLOSSARY-CARRIES-NO-STATUS-ERGO-TWIN (branch ember/hygiene-glossary-carries-no-status-ergo-twin, base 1e2f56851754564a8ec1ef7f87fa2350e99f5702 = origin ember/hygiene-spec-prose-has-an-ergo-twin: main 501 + the spec-prose head, whose normative-lines function your rule reads)

## Why
compiler/hygiene/glossary_status.ergo has `func GlossaryStatusLabels(text string) []string` answering, over SpecProse(text), one finding per match of `(?i)\((?:checked|designed|implemented|planned|proposed|prototyped?)\b[^)]*\)|\bstatus in parentheses\b`: `GLOSSARY.md:<line>: a status label "<match>"; the status goes in docs/spec/status.json`, with the law GlossaryStatusLabelsFound.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'GlossaryStatusLabelsFound' -- compiler/hygiene/ >/dev/null || { echo 'missing GlossaryStatusLabelsFound in compiler/hygiene/'; exit 1; }; } && { git grep -n 'func GlossaryStatusLabels(' -- compiler/hygiene/glossary_status.ergo >/dev/null || { echo 'no GlossaryStatusLabels in compiler/hygiene/glossary_status.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-hgstat.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])GlossaryStatusLabelsFound\$" ./hygiene' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?GlossaryStatusLabelsFound([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (d20d55b61): `ls compiler/hygiene` -> `No such file or directory` (no Ergo twin of any residue rule exists); `git grep -n 'GlossaryStatusLabels' -- 'compiler/*.ergo'` -> nothing. The Go: internal/residue/spec_text.go:225-246 (glossaryStatus, GlossaryCarriesNoStatus).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
The Ergo home of the repository rules is the package compiler/hygiene (new with the first of these units; the plan of LANG-COMPLETE-1209 names it: the rules that survive Go's removal are ported one by one, then `ergo verify hygiene` runs them: that wiring is a later unit, not this one). One file per rule; a rule is a pure function from text to findings ([]string, each finding the exact text the Go rule prints), so the units share no type. The Go rule stays and keeps judging the tree until NB-7b; this unit adds its Ergo twin, proved by a law over planted texts (port the cases of the Go rule's own test). 1. Port it. 2. Law GlossaryStatusLabelsFound(seed uint64): seeded prose lines holding labels ((designed), (Implemented for structural JSON), (prototype), (prototyped in stage0), the words status in parentheses) and near misses ((design notes), (a planned change): the status word is not first; (checkedness)); the findings are exactly the labels with their line. 3. Mutant rows hygiene-glossary-status-...: (a) the status word may be anywhere in the parentheses; (b) the word boundary after the status word dropped ((checkedness) reported); (c) the raw text read instead of SpecProse (a label in a fence reported). Ledger: compiler/hygiene/testdata/mutants.json; if it does not exist yet create it in the shape of std/http/testdata/mutants.json ({"about": "...", "mutants": [ ... ]}; a row has name, origin "wf10 <this unit's id>", file, decl, from, to, rule, killers ["compiler/hygiene:law:<Law>"]); another unit may create it at the same time: the landing merges the two by rows. `go run ./scripts/mutants -check-apply compiler/hygiene` tells you when a row's from text does not apply. Run the Done line and the accept lines (std's regex package is std/regex: read its exported functions with grep -n '^func [A-Z]' std/regex/*.ergo; where a Go pattern uses a feature std/regex lacks, write the match by hand over the string and say so in the function's comment: do not change std/regex in this unit).

## Read first
internal/residue/spec_text.go:225-246; compiler/hygiene/prose.ergo (the parent's); GLOSSARY.md:1-30.

## From the root
Your base is the spec-prose head (origin ember/hygiene-spec-prose-has-an-ergo-twin; in the root's own run, not accepted yet: if it goes to a second round you rebase, nothing else changes). It created compiler/hygiene/testdata/mutants.json: APPEND your rows to it, change no other row. Two sibling units write the same ledger on their own branches at the same time: add rows only at the end. std/regex exports no matcher: scan by hand over bytes as the five hygiene heads before you did, with Go's ASCII meaning of \b, \d and \s. A ledger row's from and to are written as ergo fmt prints them. The law is seeded against a model; fixed cases belong in a test only for a diagnostic's exact text. Run ergo fmt on every .ergo file you touch; run residue AFTER the commit.

## Writable
compiler/hygiene/glossary_status.ergo, compiler/hygiene/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/gf-hgstat-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-glossary-status-' compiler/hygiene 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
