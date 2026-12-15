Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-LAWS-PARAMWHERE-DURATION-AND-RUNE-BOUNDS-RUN (branch ember/nb2-laws-paramwhere-duration-and-rune-bounds-run, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
In `compiler/nb2/laws/paramwhere.ergo:200-231`, `pwBasicDomain` covers integer and string basic ordinals `2..13` and returns `option.None` for `ord == 18` (`duration`, 64-bit signed nanoseconds), and `pwIntLiteral` (`compiler/nb2/laws/paramwhere.ergo:43-65`) accepts only `syntax.TokKind(p, tok) == syntax.Int`, rejecting duration literals (`syntax.Duration`, e.g. `0s`, `10ms`, `2s`) and rune literals (`syntax.Rune`, e.g. `'a'`, `'z'`, `'0'`). As a result, `RunLoaded` refuses any top-level law with a `duration` `where` bound (`d duration where d >= 0s && d <= 50ms`) or a character-literal `where` bound (`r rune where r >= 'a' && r <= 'z'`, `b byte where b >= '0' && b <= '9'`) with `"law: parameter where clause"`, even though `compiler/nb2/laws/domain.ergo` already draws `duration` (`mir.KInt` width 8), `rune` (`mir.KInt` width 4), and `byte` (`mir.KUint` width 1) directly from `facts.Span` refinements. After this unit: `pwBasicDomain` includes `ord == 18` and `pwIntLiteral` parses `syntax.Duration` and `syntax.Rune`, `law DurationAndRuneParamWhereLawsHold` passes across interp and native tiers, and mutant `nb2-laws-paramwhere-duration-scale-off` is killed.

Class: nb2 laws refusal (compiler/nb2/laws/paramwhere.ergo:55,229): law: parameter where clause (on duration and rune/char bounds)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) DurationAndRuneParamWhereLawsHold([([:space:]\{]|\$)" -- compiler/nb2/laws || { echo "missing law or test DurationAndRuneParamWhereLawsHold in compiler/nb2/laws"; exit 1; }; } && d=$(mktemp -d /tmp/swarmgap-u16.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(DurationAndRuneParamWhereLawsHold)\$" ./nb2/laws' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*DurationAndRuneParamWhereLawsHold([[:space:]]|\$)" "$d/log" || { cat "$d/log" | cut -c1-220; echo "not ok in compiler/nb2/laws: DurationAndRuneParamWhereLawsHold"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root. The planner read: NOT RUN (planner ran nothing). READ at a9335ea3d1: `compiler/nb2/laws/paramwhere.ergo:55` checks `syntax.TokKind(p, tok) != syntax.Int`; `compiler/nb2/laws/paramwhere.ergo:200-231` has no branch for `ord == 18` (`duration`). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/nb2/laws/paramwhere.ergo:40-70,200-265,330-435` and `compiler/nb2/fromcheck/expr.ergo:250-275` (rune and duration literal lexemes). 2. In `pwBasicDomain` (`compiler/nb2/laws/paramwhere.ergo:201`), include `|| ord == 18` alongside `ord == 3 || ord == 7` (the signed 64-bit span `[-2^63, 2^63-1]`, `isLen: false`). 3. In `pwIntLiteral` (`compiler/nb2/laws/paramwhere.ergo:54`), handle `tk == syntax.Duration` (split numeric prefix with optional `_` from unit suffix `"ns"` -> `1`, `"us"` or `"µs"` -> `1000`, `"ms"` -> `1000000`, `"s"` -> `1000000000`, `"m"` -> `60000000000`, `"h"` -> `3600000000000`, parse magnitude via `facts.ParseInt`, check `mag <= maxU64Val / uint64(scale)`, multiply, and negate if `neg`) and `tk == syntax.Rune` (unquote rune literal as in `fromcheck/expr.ergo:251` + `utf8.DecodeRuneInString`, returning `facts.At{Neg: false, Mag: uint64(cp)}` negated if `neg`). 4. Add `law DurationAndRuneParamWhereLawsHold(seed int)` in `compiler/nb2/laws/paramwhere.ergo` running an in-memory package with a duration-bounded law `d duration where 5ms <= d && d <= 20ms`, a rune-bounded law `r rune where 'a' <= r && r <= 'f'`, and a falsified duration law that shrinks to the lower bound `5ms`, asserting `sum.Refused == 0`, exhaustive/seeded `VHolds`, and exact counterexample shrink. 5. Add mutant `nb2-laws-paramwhere-duration-scale-off` in `compiler/nb2/laws/testdata/mutants.json` (scaling `"ms"` by `1000` instead of `1000000`) killed by `compiler/nb2/laws:law:DurationAndRuneParamWhereLawsHold`. 6. Run `ergo fmt` and every accept line.

## Read first
compiler/nb2/laws/paramwhere.ergo:40-70,200-265,330-435; compiler/nb2/fromcheck/expr.ergo:250-275.

## Ask
Decide alone. Ask the root before writing outside writable_paths.

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/laws/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-GAP (Carbon, 2026-12-14) and was NOT screened by the root: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/laws/paramwhere.ergo, compiler/nb2/laws/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/laws && ../bin/ergo fmt --check ./nb2/laws'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/laws'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/laws`
4. `m=$(mktemp /tmp/swarmgap-mut-u16.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^nb2-laws-paramwhere-duration-' compiler/nb2/laws > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^nb2-laws-paramwhere-duration- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D SWARM-GAP brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
