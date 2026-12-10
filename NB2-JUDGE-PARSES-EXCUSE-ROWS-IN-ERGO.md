Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-JUDGE-PARSES-EXCUSE-ROWS-IN-ERGO (branch ember/nb2-judge-parses-excuse-rows-in-ergo, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
compiler/nb2/judge/rows.ergo declares Row { List string, Line string, Name string, Kind string, Text string, Reason string, Tiers []string, Wrong bool } and `func ParseRows(list string, data string, wrong bool, seen Map[string, bool]) ([]Row, Map[string, bool]) fails BadRow` (BadRow { Message string }; Go mutates `seen`, the Ergo returns the grown map) and `func ParseBound(list string, data string) []string fails BadRow`, accepting and refusing exactly what scripts/agreejudge/main.go:260-307 do (a row names tiers of interp, native, rcnative; kinds disagree, and leak or crash only on rcnative; an oracle-wrong row only disagree; a (NAME, tier) pair has at most one row across the lists; TEXT ends at the first ` -- `), with Go's error texts, with the law RowsParseAsTheGoJudge. This file declares its own types and shares none with outcomes.ergo, so it starts now.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'RowsParseAsTheGoJudge' -- compiler/nb2/judge/ >/dev/null || { echo 'missing RowsParseAsTheGoJudge in compiler/nb2/judge/'; exit 1; }; } && { git grep -n 'func ParseRows(' -- compiler/nb2/judge/rows.ergo >/dev/null || { echo 'no ParseRows in compiler/nb2/judge/rows.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-jrow.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])RowsParseAsTheGoJudge\$" ./nb2/judge' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?RowsParseAsTheGoJudge([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (d20d55b61): `grep -n 'go build' compiler/nb2/nb2agree.sh compiler/nb2/nb2laws.sh` -> `compiler/nb2/nb2agree.sh:70:go build -o "$out/agreejudge" ./scripts/agreejudge >&2`, `compiler/nb2/nb2laws.sh:66:go build -o "$out/agreejudge" ./scripts/agreejudge`; `ls compiler/nb2/judge` -> `No such file or directory`. The Go: scripts/agreejudge/main.go:99-104 (row), 260-307 (parseRows, parseBound).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
The Ergo home is the new package compiler/nb2/judge (a pure package: text in, text and an exit code out; it imports std only). The Go program scripts/agreejudge/main.go (586 lines, its header comment lines 1-56 is the specification) stays and keeps judging until the last JUDGE unit switches the two scripts. Port the Go function for function, with the same error texts (they are printed to the person who runs the oracle). 1. Port the two functions (comment lines start with #; empty lines are skipped; read the Go for each refusal and its text). 2. Law RowsParseAsTheGoJudge(seed uint64): generate a list from a seeded model of rows (names, a non-empty subset of the tiers, a kind allowed for every tier named, a text without ` -- `, a reason that may itself hold ` -- `) and check ParseRows returns the model, in order, with the reason kept whole; then break it one way by the seed (a kind leak on a row naming native; the same (name, tier) in two rows, in one list and across two calls through `seen`; no ` -- `; an unknown tier; an oracle-wrong row of kind crash) and check BadRow with Go's text. ParseBound: names one per line, comments and blanks skipped, a repeated name refused as Go does. 3. Mutant rows judge-rows-...: (a) TEXT ends at the LAST ` -- `; (b) `seen` not carried across lists; (c) leak allowed on any tier. Ledger: compiler/nb2/judge/testdata/mutants.json; if absent create it in the shape of compiler/objfmt/testdata/mutants.json; a sibling JUDGE unit may create it at the same time: the landing merges by rows. Run the Done line and the accept lines.

## Read first
scripts/agreejudge/main.go:1-56, 99-104, 260-307; scripts/agreejudge/main_test.go:160-250; compiler/nb2/testdata/known-found.txt:1-20 and oracle-wrong.txt:1-12 (real rows).

## From the root
FOR THE MAC or the exe box (nothing here needs a native Linux run); one unattended turn. CLASS 1: this unit is on the road OFF GO (the owner, 2026-12-09: "so that we get off of Go completely. I want this ASAP"): 1: off Go: M2, the native oracle scripts run without Go (compiler/nb2/nb2agree.sh:70 and nb2laws.sh:66 `go build ./scripts/agreejudge`). Run the Done at the base FIRST and quote its exit code and last line (the planner's run at the base: exit 1 at main 501 f7062fcc8; last line: missing RowsParseAsTheGoJudge in compiler/nb2/judge/); if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command on the exe box. compiler/nb2/judge is NEW with these units and two of them run at once: create the folder and its testdata/mutants.json if your base lacks them (copy the shape of a neighbouring compiler package's ledger), and write only your own .ergo file and your own rows; the root merges the ledgers row by row. Yours to decide (the planner's note): Decide alone. The Go function is the specification: where unclear, add a case to scripts/agreejudge/main_test.go locally, run `go test -count=1 ./scripts/agreejudge`, read what Go answers, and remove the case.

## Writable
compiler/nb2/judge/rows.ergo, compiler/nb2/judge/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/judge && ../bin/ergo fmt --check ./nb2/judge'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/judge'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/judge`
4. `m=$(mktemp /tmp/gf-jrow-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^judge-rows-' compiler/nb2/judge 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
