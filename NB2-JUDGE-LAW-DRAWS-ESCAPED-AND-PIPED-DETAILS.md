Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-JUDGE-LAW-DRAWS-ESCAPED-AND-PIPED-DETAILS (branch ember/nb2-judge-law-draws-escaped-and-piped-details, base 999d3b861aecedafbb99f0a28abc3da947cce9cd = origin wf10/ember-nb2-judge-run, accepted)

## Why
In compiler/nb2/judge/judge.ergo, law JudgeExcusesOnlyWhatARowNames draws `"value b\\nexit 2 x|y"` in its details slice (matching scripts/agreejudge/main_test.go:184 `"value b\\nexit 2 x|y"` rather than plain `"value b exit 2"`), and kills a new ledger row judge-verdict-detail-fields-only proving judgeExcuses matches substrings inside details holding escaped newlines and pipes rather than whole whitespace-delimited words.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'judge-verdict-detail-fields-only' -- compiler/nb2/judge/testdata/mutants.json >/dev/null || { echo 'missing judge-verdict-detail-fields-only in compiler/nb2/judge/testdata/mutants.json'; exit 1; }; } && { git grep -F 'x|y' -- compiler/nb2/judge/judge.ergo >/dev/null || { echo 'missing escaped/piped detail in compiler/nb2/judge/judge.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-jesc.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])JudgeExcusesOnlyWhatARowNames\$" ./nb2/judge' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?JudgeExcusesOnlyWhatARowNames([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at base 999d3b861a: `git grep -n 'details = ' -- compiler/nb2/judge/judge.ergo` -> `judge.ergo:412: let details = []string{"exit 139", "value a", "value b exit 2"}` (no `\\n` and no `x|y`; under those three plain details every drawn row text in `["139", "a", "b", "value"]` is a whole whitespace field, whereas in Go's `"value b\\nexit 2 x|y"` `"b"` is glued to `"\\nexit"`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/judge/judge.ergo:45-65 (judgeExcuses) and :405-430 (law JudgeExcusesOnlyWhatARowNames), and scripts/agreejudge/main_test.go:180-205 (`details := []string{"exit 139", "value a", "value b\\nexit 2 x|y"}`). 2. In compiler/nb2/judge/judge.ergo:412 replace `"value b exit 2"` with `"value b\\nexit 2 x|y"` (two characters backslash + n in the outcome line's detail, plus `x|y`, matching Go's literal). Also check JudgeLawsScopesStaleToTheRun at judge.ergo:573-585: if its details slice also copied the plain `"value b exit 2"` placeholder rather than Go's laws details (`scripts/agreejudge/main_test.go:261`), either port Go's three laws details + texts there too or replace `"value b exit 2"` with `"value b\\nexit 2 x|y"` if its texts are `139`/`a`/`b`/`value` (read lines 573-600 before touching it). 3. Append ledger row `judge-verdict-detail-fields-only` to compiler/nb2/judge/testdata/mutants.json on decl `judgeExcuses` (`from`: `\thasStr(r.Tiers, tier) && r.Kind == o.Kind && strings.Contains(o.Detail, r.Text)\n`, `to`: `\thasStr(r.Tiers, tier) && r.Kind == o.Kind && hasStr(strings.Fields(o.Detail), r.Text)\n`, `origin`: `"wf10 NB2-JUDGE-LAW-DRAWS-ESCAPED-AND-PIPED-DETAILS"`, `killers`: `["compiler/nb2/judge:law:JudgeExcusesOnlyWhatARowNames"]`): with `"value b\\nexit 2 x|y"`, `"b"` is inside `"b\\nexit"` and no longer a standalone whitespace field, so the law kills this mutant. 4. Format with `bin/ergo fmt`, run the Done line and every accept line.

## Read first
compiler/nb2/judge/judge.ergo:45-65, 405-440, 570-600; compiler/nb2/judge/testdata/mutants.json; scripts/agreejudge/main_test.go:175-205, 252-270.

## From the root
Your base is the accepted judge head: fetch origin wf10/ember-nb2-judge-run (999d3b861aecedafbb99f0a28abc3da947cce9cd). It is not on main yet; it lands with Landing 503. Another lane writes the new package compiler/nb2/judgecmd beside you: it imports this package and you do not touch it.

## Writable
compiler/nb2/judge/judge.ergo, compiler/nb2/judge/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/judge && ../bin/ergo fmt --check ./nb2/judge'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/judge'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/judge`
4. `m=$(mktemp /tmp/gf-jesc-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^judge-verdict-detail-fields-only$' compiler/nb2/judge 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go tools) and LANG-COMPLETE-1209/planner.md section 6.3 (M2: replace scripts/agreejudge in Ergo with full test parity).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
