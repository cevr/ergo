Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# UI-GROUP-ARGS-NB2-EMIT-SLOTS (branch ember/ui-group-args-nb2-emit-slots, base 8f98ffff61d30738dcb9831c9f7f81d0c6f377f3 = the trial tip (origin wf10-keep/trial): main 562 and the heads accepted since)

## Why
Extend `compiler/nb2/emit/extern.ergo` (`byAddress`, `handleCall`, `slotsCall`) to emit System V / AAPCS64 C calls for `ergo_slots_new`, `ergo_slots_put`, `ergo_slots_same`, `ergo_slots_set`, `ergo_slots_has`, `ergo_slots_at`, `ergo_slots_free`, and `ergo_slots_held` (passing `v` and `out` by local address `ArgAddr`), map `mir.KFloat` (`Size == 4`) to `ergo_desc_float32` (`id = uint64(6)`) in `compiler/nb2/emit/typedesc.ergo`, and prove emission with `law EmitSlotsAndFloat32DescEncodeCleanly` in `compiler/nb2/emit/typedesc_test.ergo` and mutant `emit-slots-at-omits-out-addr`.

Class: W1214D design UI-GROUP-ARGS, unit 5 of 9: native machine-code emission for ergo_slots_* calls and bare float32 runtime type descriptors

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -F 'ergo_slots_' -- compiler/nb2/emit/extern.ergo || { echo 'missing ergo_slots_ in compiler/nb2/emit/extern.ergo'; exit 1; }; } && { git grep -q -F 'ergo_desc_float32' -- compiler/nb2/emit/typedesc.ergo || { echo 'missing ergo_desc_float32 in compiler/nb2/emit/typedesc.ergo'; exit 1; }; } && { git grep -q -E '^[[:space:]]*law EmitSlotsAndFloat32DescEncodeCleanly' -- compiler/nb2/emit/typedesc_test.ergo || { echo 'missing law EmitSlotsAndFloat32DescEncodeCleanly in compiler/nb2/emit/typedesc_test.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214d-emit.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(EmitSlotsAndFloat32DescEncodeCleanly)\$" ./nb2/emit' > "$d/log" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*EmitSlotsAndFloat32DescEncodeCleanly([[:space:]]|$)' "$d/log" || { echo 'not ok in compiler/nb2/emit: EmitSlotsAndFloat32DescEncodeCleanly'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (design planner ran no build/test command). READ at bb867132f1: `compiler/nb2/emit/extern.ergo:591` (`byAddress`) omits `ergo_slots_`, so `ergo_slots_put`/`same`/`set`/`at` pass values by value instead of `const void *` / `void *out`; `compiler/nb2/emit/typedesc.ergo:250-286` has no `ergo_desc_float32` case for 4-byte `mir.KFloat`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/nb2/emit/extern.ergo:556-615`, `compiler/nb2/emit/typedesc.ergo:248-287`, and `compiler/nb2/emit/typedesc_test.ergo`.
2. In `compiler/nb2/emit/extern.ergo`: add `|| strings.HasPrefix(s, "ergo_slots_")` to `byAddress(s)` (`:591`), dispatch `strings.HasPrefix(s, "ergo_slots_")` in `handleCall` (`:595-610`) to `slotsCall[E objfmt.Emitter](c, e, ins)`, and implement `slotsCall` matching `ergo_slots.c`'s C ABI:
   - `ergo_slots_new` (`x.Len() == 0`, `ins.D >= 0`): `callC(c, e, sym, []CArg{}, InRegs{D: ins.D})`
   - `ergo_slots_put` (`x.Len() == 3`, `ins.D >= 0`): `callC(c, e, sym, []CArg{w(x[0]), w(x[1]), ArgAddr{V: x[2]}}, InRegs{D: ins.D})`
   - `ergo_slots_same` (`x.Len() == 4`, `ins.D >= 0`): `callC(c, e, sym, []CArg{w(x[0]), w(x[1]), iw(x[2]), ArgAddr{V: x[3]}}, InRegs{D: ins.D})`
   - `ergo_slots_set` (`x.Len() == 4`): `callC(c, e, sym, []CArg{w(x[0]), w(x[1]), iw(x[2]), ArgAddr{V: x[3]}}, NoResult)`
   - `ergo_slots_has` (`x.Len() == 3`, `ins.D >= 0`): `callC(c, e, sym, []CArg{w(x[0]), w(x[1]), iw(x[2])}, InRegs{D: ins.D})`
   - `ergo_slots_at` (`x.Len() == 3`, `ins.D >= 0`): `callC(c, e, sym, []CArg{ArgAddr{V: ins.D}, w(x[0]), w(x[1]), iw(x[2])}, NoResult)`
   - `ergo_slots_free` (`x.Len() == 2`): `callC(c, e, sym, []CArg{w(x[0]), iw(x[1])}, NoResult)`
   - `ergo_slots_held` (`x.Len() == 1`, `ins.D >= 0`): `callC(c, e, sym, []CArg{w(x[0])}, InRegs{D: ins.D})`
   (`ergo_ui_traced` and `ergo_ui_trace_step` already lower through general `extCall` without `byAddress`).
3. In `compiler/nb2/emit/typedesc.ergo`: add `if lt.Kind == mir.KFloat && lt.Size == 4 { return "ergo_desc_float32" }` to `tdRuntimeSym` (`:260`) and `if lt.Kind == mir.KFloat && lt.Size == 4 { return uint64(6) }` to `tdIdOf` (`:279`).
4. In `compiler/nb2/emit/typedesc_test.ergo`: add `law EmitSlotsAndFloat32DescEncodeCleanly()` verifying that `TypeDescSym` for 4-byte `mir.KFloat` references undefined runtime symbol `ergo_desc_float32`, that emitting a MIR function exercising all 8 `ergo_slots_*` ops on both amd64 and arm64 emitters succeeds with the expected relocations and stack/register encoding, and that invalid argument counts refuse cleanly. Add mutant `emit-slots-at-omits-out-addr` in `compiler/nb2/emit/testdata/mutants.json`.

## Read first
tmp/orchestrate/wf10/roadmap/W1214D/UI-GROUP-ARGS/design.md (§2.1); compiler/nb2/emit/extern.ergo:556-615; compiler/nb2/emit/typedesc.ergo:248-287; compiler/nb2/emit/typedesc_test.ergo.

## Ask
Decide alone.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/emit/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. Its spec unit UI-GROUP-ARGS-SPEC is in your base (the root's merge 361adc8507): docs/spec, GLOSSARY.md and docs/decisions.md record the slots handle and the groupplan lowering, and std/ui/group.ergo holds the two laws your change must keep green. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/emit/extern.ergo, compiler/nb2/emit/typedesc.ergo, compiler/nb2/emit/typedesc_test.ergo, compiler/nb2/emit/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/emit && ../bin/ergo fmt --check ./nb2/emit'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/emit'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/emit`
4. `m=$(mktemp /tmp/w1214d-mut-emit.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^emit-slots-' compiler/nb2/emit > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^emit-slots- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
