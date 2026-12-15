Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# UI-GROUP-ARGS-SPEC (branch ember/ui-group-args-spec, base 9b8f5d90849807c0edafc86a91139855f37efb62 = origin wf10-keep/trial at 9b8f5d9084 (20:55Z 12-15))

## Why
Commit the UI-GROUP-ARGS specification verbatim across `docs/spec/stdlib.md:2632` (UI 13 slot-table semantics), `docs/specs/native-backend/std-externs.md:24,34-45` (per-call `desc` on non-generic runtime handles, `slot table` and `ui step trace` rows), `GLOSSARY.md:345` (`**Slot table**`), and `docs/decisions.md` (2026-12-14 UI-GROUP-ARGS entry); replace the `law-exempt` comment in `std/ui/group.ergo:19-21` with `law GroupArgsAgreeWithGo(ops []uint8, vals []int)` and `law GroupArgsNaNAndCrossTypeHold(n int, s string)` (plus mutants `ui-group-args-kept-returns-zero` and `ui-group-args-free-leaks-fresh-impure-slot` in `std/ui/testdata/mutants.json`), and commit the untouched native component-skipping fixture `compiler/nb2/fromcheck/testdata/uigroup_skip.ergo` for the implementing units.

Class: W1214D design UI-GROUP-ARGS, spec unit (1 of 9): spec text, glossary, decision log, GroupArgs laws in std/ui/group.ergo, and red native component-call skipping fixture

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -F '**Slot table**:' -- GLOSSARY.md || { echo 'missing Slot table entry in GLOSSARY.md'; exit 1; }; } && { git grep -q -F 'UI-GROUP-ARGS' -- docs/decisions.md || { echo 'missing UI-GROUP-ARGS entry in docs/decisions.md'; exit 1; }; } && { git grep -q -F 'ergo_slots_new' -- docs/specs/native-backend/std-externs.md || { echo 'missing ergo_slots_new row in docs/specs/native-backend/std-externs.md'; exit 1; }; } && { ! git grep -q -F 'Ergo has no type for a value of any comparable type' -- docs/spec/stdlib.md std/ui/group.ergo || { echo 'stale comparable-only sentence remains in docs/spec/stdlib.md or std/ui/group.ergo'; exit 1; }; } && { test -f compiler/nb2/fromcheck/testdata/uigroup_skip.ergo || { echo 'missing compiler/nb2/fromcheck/testdata/uigroup_skip.ergo'; exit 1; }; } && t=$(mktemp /tmp/w1214d-uispec.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -k "(^|[.])(GroupArgsAgreeWithGo|GroupArgsNaNAndCrossTypeHold)\$" ./ui' > "$t" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*GroupArgsAgreeWithGo([[:space:]]|$)' "$t" || { echo 'GroupArgsAgreeWithGo did not pass in std/ui'; rc=1; }; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*GroupArgsNaNAndCrossTypeHold([[:space:]]|$)' "$t" || { echo 'GroupArgsNaNAndCrossTypeHold did not pass in std/ui'; rc=1; }; grep -a -E '^(FAIL|panic)' "$t" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$t" && rc=1; rm -f "$t"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (design planner ran no build/test command). READ at bb867132f1: `docs/spec/stdlib.md:2632` still says `since Ergo has no type for a value of any comparable type`; `GLOSSARY.md` has no `**Slot table**:` entry; `std/ui/group.ergo:21` is marked `law-exempt` with zero laws (`GroupArgsAgreeWithGo` and `GroupArgsNaNAndCrossTypeHold` absent); `compiler/nb2/fromcheck/testdata/uigroup_skip.ergo` does not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `tmp/orchestrate/wf10/roadmap/W1214D/UI-GROUP-ARGS/design.md` §4 verbatim, `docs/spec/stdlib.md:2632`, `docs/specs/native-backend/std-externs.md:18-46`, `GLOSSARY.md:340-350`, `docs/decisions.md:1-15`, and `std/ui/group.ergo:1-46,230-298`.
2. Apply §4.1–§4.4 verbatim to `docs/spec/stdlib.md`, `docs/specs/native-backend/std-externs.md`, `GLOSSARY.md` (no status tag in the glossary entry per `GlossaryCarriesNoStatus`), and `docs/decisions.md` (no retired full paths outside `docs/decisions.md` per `TestNoRetiredPathIsNamed`).
3. In `std/ui/group.ergo` (`import math`), replace the `law-exempt` comment at lines 19-21 with `law GroupArgsAgreeWithGo(ops []uint8, vals []int)` (driving drawn sequences of `argsPut`, `argsSet`, `argsSame`, `argsPutBy`, `argsSetBy`, `argsHas`, `argsAt`, `argsFree`, and `argsHeld` across `int`, `string`, and slice-bearing `heldArgs` records against an explicit Ergo reference model of 0-based slots + LIFO free list, plus checking `GroupsKept(&f)` after fresh-impure and swept passes) and `law GroupArgsNaNAndCrossTypeHold(n int, s string)` (`math.NaN()` has `argsHas == true` and `argsSame == false`, `-0.0` has `argsSame == true` against `0.0`, and `argsSet[string]` on an `int` slot switches `argsHas[int]` to `false`, `argsHas[string]` to `true`, `argsAt[int]` to `0`, and `argsAt[string]` to `s`). Add mutants `ui-group-args-kept-returns-zero` (`argsHeld(f.args)` -> `0` at `std/ui/group.ergo:298`) and `ui-group-args-free-leaks-fresh-impure-slot` (deleting `argsFree(f.args, g.slot)` at `std/ui/group.ergo:236`) in `std/ui/testdata/mutants.json`. Run `ergo fmt` on `std/ui`.
4. Write `compiler/nb2/fromcheck/testdata/uigroup_skip.ergo`: a self-contained SP9 frame fixture (a generic `Frame[E]` with lawed `writeGroup` and `groupBy` over a `t\tslots` handle) whose `Main` tests scalar component skipping (`UseGroup`), unread-field mutation skipping on a slice-bearing record (`NS2b` read-footprint projection), and `groupBy` shallow-on-cheap-change / deep-skip-on-settle (`NS2c`). Every implementing unit leaves these committed files untouched.

## Read first
tmp/orchestrate/wf10/roadmap/W1214D/UI-GROUP-ARGS/design.md; docs/spec/stdlib.md:2632; docs/specs/native-backend/std-externs.md:18-46; GLOSSARY.md:340-350; docs/decisions.md:1-15; std/ui/group.ergo:1-46,230-298; runtime/v1/ui_args.go:1-109.

## Ask
Decide alone.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: std/ui/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. A ROADMAP ROW (batch 61), cut by the root on 12-15 from the planner's row with every parent accepted or judged. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
docs/spec/stdlib.md, docs/specs/native-backend/std-externs.md, GLOSSARY.md, docs/decisions.md, std/ui/group.ergo, std/ui/testdata/mutants.json, compiler/nb2/fromcheck/testdata/uigroup_skip.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo lint ./ui && ../bin/ergo fmt --check ./ui'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -j 2 ./ui'`
3. `go run ./scripts/mutants -check-apply std/ui`
4. `m=$(mktemp /tmp/w1214d-uispec-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^ui-group-args-' std/ui > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^ui-group-args- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): W1214D/UI-GROUP-ARGS design brief (2026-12-14: std/ui keeps a group's arguments of any type without Go); owner goal (Go is the compliance oracle and performance floor, then lower the floor); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt); AGENTS.md Tests (S115 laws live with their declaration; every added law names its mutant).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
