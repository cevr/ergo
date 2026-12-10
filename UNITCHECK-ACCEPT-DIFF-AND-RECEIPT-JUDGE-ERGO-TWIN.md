Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# UNITCHECK-ACCEPT-DIFF-AND-RECEIPT-JUDGE-ERGO-TWIN (branch ember/unitcheck-accept-diff-and-receipt-judge-ergo-twin, base 5136212c1ffc02430608de21895dc5db8acfb367 = main, Landing 502)

## Why
New pure-Ergo package compiler/unitjudge ports the pure validation functions of scripts/unitcheck/accept.go:100-295 and plan.go:400-430, 850-950 (`MatchWritableGlob`, `LinkedLags`, `JudgeDiff` checking changed paths against writable globs, `bump` against `LinkedLags`, and added `+ case _:` lines in unified diffs unless excused; `SplitTopShell` splitting outside quotes/braces/parens/comments while preserving `2>&1`; and `JudgeAcceptOutput` checking exit code, `noTestsRan`, and `mutants: K judged: K killed` with `K >= 1`), proved by `law UnitAcceptJudgesDiffAndReceiptsAsGo(seed uint64)`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'UnitAcceptJudgesDiffAndReceiptsAsGo' -- compiler/unitjudge/ >/dev/null || { echo 'missing UnitAcceptJudgesDiffAndReceiptsAsGo in compiler/unitjudge/'; exit 1; }; } && { git grep -n 'func JudgeDiff(' -- compiler/unitjudge/ >/dev/null || { echo 'missing JudgeDiff in compiler/unitjudge/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-ujudge.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])UnitAcceptJudgesDiffAndReceiptsAsGo\$" ./unitjudge' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?UnitAcceptJudgesDiffAndReceiptsAsGo([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (5136212c1f): `ls compiler/unitjudge` -> `No such file or directory`; `git grep -n 'UnitAcceptJudgesDiffAndReceiptsAsGo' -- compiler` -> nothing (scripts/unitcheck is 2,592 lines of Go with no Ergo twin).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/unitcheck/accept.go:15-25, 100-295, scripts/unitcheck/plan.go:400-430, 850-980 (`matchGlob`, `splitTop`, `hashStartsWord`, `noTestsRan`), internal/linked/stamp.go:130-143 (`Lags`), and scripts/unitcheck/unitcheck_test.go:1-160. 2. Create compiler/unitjudge/accept.ergo implementing: (a) `MatchWritableGlob(pattern string, p string) bool` (`**` across 0+ segments, `*` and `?` within a segment); (b) `LinkedLags(rel string) bool` matching `internal/linked/stamp.go:130-143` (`internal/stage0front/stdsnap/std.snap`, `internal/stage0front/stdsnap_gen.go`, `compiler/**`, and `std/**` other than `.go` and `.s`); (c) `JudgeDiff(writable []string, bump bool, briefExcusesWildcard bool, changed []string, unifiedDiff string) []string` returning failure reasons (empty when clean) for empty `changed`, paths outside `writable`, `bump != any(LinkedLags)`, and added `+\s*case\s+_(?::|\s*->|\s*=>|\s*\{|$)` lines (ignoring `+++` headers and lines containing `excused:`) when `!briefExcusesWildcard`; (d) `SplitTopShell(cmd string, sep string) []string` matching `splitTop` (quotes `'`, `"`, `` ` ``, backslash escapes, `()` / `{}` depth, word-initial `#` comments, `2>&1` not split on `&&`); and (e) `JudgeAcceptOutput(seg string, code int, output string) []string` checking `scripts/mutants` receipt (`mutants: K judged: K killed` with `K >= 1`; read `accept.go:252-278` exact rule!), `code == 0`, and `!NoTestsRan(output)`. 3. Write `law UnitAcceptJudgesDiffAndReceiptsAsGo(seed uint64)` covering seeded writable globs, lagging vs non-lagging diffs (`std/a.ergo` vs `std/a.go` vs `modules/m/x.ergo`), excused vs unexcused `+ case _:`, `SplitTopShell` with quoted `;`/`&&`, `{ a; b; }`, `2>&1`, `# comment && trap`, and `JudgeAcceptOutput` on `mutants: 0 judged: 0 killed`, `mutants: 2 judged: 1 killed`, `mutants: 3 judged: 3 killed`, and `[no tests to run]`. 4. Add mutant rows `unitjudge-std-go-lags`, `unitjudge-case-wildcard-plus-header`, `unitjudge-mutants-zero-judged-admitted`, and `unitjudge-splittop-quote-ignored` in compiler/unitjudge/testdata/mutants.json, all killed by the law. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
scripts/unitcheck/accept.go:15-25, 100-295; scripts/unitcheck/plan.go:400-430, 850-990; internal/linked/stamp.go:130-143; scripts/unitcheck/unitcheck_test.go:1-160.

## From the root
This package gets its caller in a later unit (the unit check command's entry in Ergo): export exactly what the brief names. Until then the package is a known site of the orphan-package lint rule; add nothing to any ratchet file.

## Writable
compiler/unitjudge/accept.ergo, compiler/unitjudge/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./unitjudge && ../bin/ergo fmt --check ./unitjudge'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./unitjudge'`
3. `go run ./scripts/mutants -check-apply compiler/unitjudge`
4. `m=$(mktemp /tmp/gf-ujudge-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^unitjudge-' compiler/unitjudge 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go tools) and LANG-COMPLETE-1209/planner.md section 6.3 (M2: repository verification tools run without Go).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
