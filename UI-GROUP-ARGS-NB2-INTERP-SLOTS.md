Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# UI-GROUP-ARGS-NB2-INTERP-SLOTS (branch ember/ui-group-args-nb2-interp-slots, base 8f98ffff61d30738dcb9831c9f7f81d0c6f377f3 = the trial tip (origin wf10-keep/trial): main 562 and the heads accepted since)

## Why
Add `compiler/nb2/interp/slots.ergo` and wire `ergo_slots_*`, `ergo_ui_traced`, and `ergo_ui_trace_step` into `compiler/nb2/interp/interp.ergo` and `compiler/nb2/interp/seq.ergo` (including `dropCell` and `shareCell` for `rcKindSlots`), verified by `law SlotsInterpBalancesRCAndReusesLIFO` and mutant `interp-slots-set-leaks-old-rc`.

Class: W1214D design UI-GROUP-ARGS, unit 4 of 9: plain and Perceus-RC MIR interpreter models for slots and ui trace externs

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f compiler/nb2/interp/slots.ergo || { echo 'missing compiler/nb2/interp/slots.ergo'; exit 1; }; } && { git grep -q -E '^[[:space:]]*law SlotsInterpBalancesRCAndReusesLIFO' -- compiler/nb2/interp/slots.ergo || { echo 'missing law SlotsInterpBalancesRCAndReusesLIFO in compiler/nb2/interp/slots.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214d-interp.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(SlotsInterpBalancesRCAndReusesLIFO)\$" ./nb2/interp' > "$d/log" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*SlotsInterpBalancesRCAndReusesLIFO([[:space:]]|$)' "$d/log" || { echo 'not ok in compiler/nb2/interp: SlotsInterpBalancesRCAndReusesLIFO'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (design planner ran no build/test command). READ at bb867132f1: `compiler/nb2/interp` has no `slots.ergo` and neither `interp.ergo:885-944` nor `seq.ergo:1204-1350` handles `ergo_slots_*` or `ergo_ui_*` (raising `nb2 interp: no extern ergo_slots_new`). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `tmp/orchestrate/wf10/roadmap/W1214D/UI-GROUP-ARGS/design.md` §2.1, `compiler/nb2/interp/mapped.ergo:1-75`, `compiler/nb2/interp/handle.ergo:17-90`, `compiler/nb2/interp/interp.ergo:885-945`, and `compiler/nb2/interp/seq.ergo:562-665,1204-1240`.
2. Create `compiler/nb2/interp/slots.ergo` defining `let rcKindSlots = uint8(16)` (unique above `seq.ergo`'s `0..11`, `rcKindTimeline = 12`, `rcKindMapped = 13`, `rcKindAlarms = 14`, `rcKindTestDir = 15`), `slotsExtern(m mut Machine, name string, args []V) V fails Defect`, and `slotsExternRC(h mut rcHeap, name string, args []rv) rv fails Defect`.
3. Model every operation identically to `runtime/v1/ui_args.go` and `ergo_slots.c`: `ergo_slots_new()` allocates a handle cell (`elems` holds per-slot values, `capTys` holds per-slot MIR type indices or `-1` when free, `entries` holds the LIFO free-slot stack as `rcMapEntry{k: rvInt(slot), v: rvZero(), live: false}`); `ergo_slots_put(h, desc, v)` pops a free slot or appends one, `dupVal`s `v` in `slotsExternRC`, and returns `slot`; `ergo_slots_same(h, desc, slot, v)` checks bounds, live slot, `capTys[slot] == desc`, and structural IEEE value equality (`NaN != NaN`, `-0.0 == +0.0`); `ergo_slots_set(h, desc, slot, v)` validates `0 <= slot < len` (defect `panic: ui: GroupArgs slot out of range`), `dupVal`s new `v`, `dropVal`s old `elems[slot]` when `capTys[slot] >= 0`, and stores `(desc, v)` (if `slot` was in the free stack, remove it from the free stack so `Held` stays exact, matching `runtime/v1/ui_args.go:40-43`); `ergo_slots_has(h, desc, slot)` checks bounds and `capTys[slot] == desc`; `ergo_slots_at(h, desc, slot)` returns `dupVal` of `elems[slot]` when `0 <= slot < elems.Len()` and `capTys[slot] == desc`, else `zeroV(m.P.Types, desc)` / `zeroRV(h.p.Types, desc)` (matching `runtime/v1/ui_args.go:88-95`); `ergo_slots_free(h, slot)` is a no-op out of bounds or already free, otherwise `dropVal`s `elems[slot]`, sets `capTys[slot] = -1`, and pushes `slot` onto the LIFO free stack; `ergo_slots_held(h)` returns `elems.Len() - free.Len()`. Also handle `ergo_ui_traced` (`false` / `rvInt(0)`) and `ergo_ui_trace_step` (`unit()` / `rvZero()`, borrowing its string operand).
4. In `compiler/nb2/interp/seq.ergo:594` (`dropCell`) and `:660` (`shareCell`), include `|| c.kind == rcKindSlots` in the `for i, e in c.elems { dropVal/shareVal(h, c.capTys[i], e, ctx) }` branch (`dropVal`/`shareVal` already ignore `ty < 0`); dispatch `ergo_slots_*` and `ergo_ui_*` in `interp.ergo` (`external`) and `seq.ergo` (`externalRC`).
5. Write `law SlotsInterpBalancesRCAndReusesLIFO(a int, b int)` in `compiler/nb2/interp/slots.ergo` testing both plain `Call` and `CheckRC` across `int`, `string`, `float64` (`NaN`, `-0.0`), LIFO `Free`+`Put`, cross-type `Set`, and handle drop with 0 leaked cells; add mutant `interp-slots-set-leaks-old-rc` in `compiler/nb2/interp/testdata/mutants.json`.

## Read first
tmp/orchestrate/wf10/roadmap/W1214D/UI-GROUP-ARGS/design.md (§2.1, §4); compiler/nb2/interp/mapped.ergo:1-75; compiler/nb2/interp/handle.ergo:17-90; compiler/nb2/interp/interp.ergo:885-945; compiler/nb2/interp/seq.ergo:562-665,1204-1240; runtime/v1/ui_args.go:23-109.

## Ask
Decide alone.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/interp/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. Its spec unit UI-GROUP-ARGS-SPEC is in your base (the root's merge 361adc8507): docs/spec, GLOSSARY.md and docs/decisions.md record the slots handle and the groupplan lowering, and std/ui/group.ergo holds the two laws your change must keep green. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/interp/slots.ergo, compiler/nb2/interp/interp.ergo, compiler/nb2/interp/seq.ergo, compiler/nb2/interp/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/interp && ../bin/ergo fmt --check ./nb2/interp'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/interp'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/interp`
4. `m=$(mktemp /tmp/w1214d-mut-interp.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^interp-slots-' compiler/nb2/interp > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^interp-slots- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): W1214D/UI-GROUP-ARGS design (§2.1); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; no import go under compiler/).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
