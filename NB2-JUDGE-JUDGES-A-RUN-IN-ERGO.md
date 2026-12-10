Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-JUDGE-JUDGES-A-RUN-IN-ERGO (branch ember/nb2-judge-judges-a-run-in-ergo, base 893e7ba8ab9868cf73548066d1c07b3fe927ef1f = origin wf10/gofree-base-judge: main 501 + both accepted judge parsers (compiler/nb2/judge/outcomes.ergo with ParseOutcomes, rows.ergo with ParseRows and ParseBound; one ledger of 7 rows))

## Why
compiler/nb2/judge/judge.ergo has `func Judge(v Outcomes, rows []Row, bound []string, oracle string) (string, bool)` (the text Go's judge writes and whether the run passes) porting scripts/agreejudge/main.go:309-519 (excuses, excusedWrong, failLine, judge), with the law JudgeExcusesOnlyWhatARowNames and the eleven cases of scripts/agreejudge/main_test.go ported as one table test JudgeMatchesTheGoCases (each case's input files and the exact output text the Go test expects).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'JudgeExcusesOnlyWhatARowNames' -- compiler/nb2/judge/ >/dev/null || { echo 'missing JudgeExcusesOnlyWhatARowNames in compiler/nb2/judge/'; exit 1; }; } && { git grep -n 'func Judge(' -- compiler/nb2/judge/judge.ergo >/dev/null || { echo 'no Judge in compiler/nb2/judge/judge.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-jjud.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])JudgeExcusesOnlyWhatARowNames\$" ./nb2/judge' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?JudgeExcusesOnlyWhatARowNames([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (d20d55b61): `grep -n 'go build' compiler/nb2/nb2agree.sh compiler/nb2/nb2laws.sh` -> `compiler/nb2/nb2agree.sh:70:go build -o "$out/agreejudge" ./scripts/agreejudge >&2`, `compiler/nb2/nb2laws.sh:66:go build -o "$out/agreejudge" ./scripts/agreejudge`; `ls compiler/nb2/judge` -> `No such file or directory`. The Go: scripts/agreejudge/main.go:309-519; its tests main_test.go:112-430 (TestTaskheapCrashIsNotHiddenByAnInterpRow … TestInterpBoundNativeExcusedByOracleWrong).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
The Ergo home is the new package compiler/nb2/judge (a pure package: text in, text and an exit code out; it imports std only). The Go program scripts/agreejudge/main.go (586 lines, its header comment lines 1-56 is the specification) stays and keeps judging until the last JUDGE unit switches the two scripts. Port the Go function for function, with the same error texts (they are printed to the person who runs the oracle). 1. Port the four functions; build the output in a strings builder in Go's order (Go iterates v.names in first-seen order and the tiers in the order interp, native, rcnative: no map order reaches the output; where Go does range over a map, sort as Go's code sorts or, if it does not sort, report the place and sort by name). 2. Test JudgeMatchesTheGoCases: for each Go test, the same outcomes text, rows text, bound text and oracle text, parsed with ParseOutcomes, ParseRows and ParseBound, and the same expected substrings and pass/fail the Go test asserts. 3. Law JudgeExcusesOnlyWhatARowNames(seed uint64): a seeded run of up to three programs with one failing tier each and a seeded row list; the run passes exactly when every failing (name, tier) has a row naming that tier and that kind whose text the detail contains, and no row names a tier of an in-scope program that does not fail. 4. Mutant rows judge-verdict-...: (a) a row excuses every tier of its program; (b) a stale row does not fail the run; (c) the text test is equality instead of containment; (d) an interp row hides an rcnative crash (the bug TestTaskheapCrashIsNotHiddenByAnInterpRow names). Ledger: compiler/nb2/judge/testdata/mutants.json; if absent create it in the shape of compiler/objfmt/testdata/mutants.json; a sibling JUDGE unit may create it at the same time: the landing merges by rows. Run the Done line and the accept lines.

## Read first
scripts/agreejudge/main.go:1-56, 309-519; scripts/agreejudge/main_test.go (whole); compiler/nb2/judge/outcomes.ergo and rows.ergo (the parents').

## From the root
Both parsers are accepted heads; read them before you write: your Judge takes their values, it parses nothing itself. APPEND your rows to compiler/nb2/judge/testdata/mutants.json (rows at the end only). The Go judge is scripts/agreejudge/main.go: your text must be its text, line for line (the count lines, the rc cost line, the stale-row lines, the order failures are printed in: where Go ranges over a map, read whether it sorts first and say what you did). The law is seeded: it draws outcomes and rows from a model and compares your verdict text and exit decision with the model's; the differential against the Go judge over stored files of past landings belongs to the next unit (the one that wires the command), not to you. Run ergo fmt on every .ergo file you touch; a ledger row's from and to are as ergo fmt prints them; run residue AFTER the commit.

## Writable
compiler/nb2/judge/judge.ergo, compiler/nb2/judge/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/judge && ../bin/ergo fmt --check ./nb2/judge'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/judge'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/judge`
4. `m=$(mktemp /tmp/gf-jjud-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^judge-verdict-' compiler/nb2/judge 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
