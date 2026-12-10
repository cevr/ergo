Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-MIR-INSTRUCTION-CARRIES-ITS-POSITION (branch ember/nb2-mir-instruction-carries-its-position, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`compiler/nb2/mir.Func` carries per-instruction source positions `CodePos []Pos` parallel to `Code` (preserved across `ToSSA`), `compiler/nb2/fromcheck` stamps each lowered statement/expression's `.ergo` file and line onto emitted instructions, and `compiler/nb2/emit` emits a DWARF `.debug_line` row whenever an instruction's `Pos` changes within a function, held by `EmittedNativeImageMapsTextPcsToErgoLines` verifying distinct statement lines inside `m.Spin` and `m.Main`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'CodePos' -- compiler/nb2/mir/ >/dev/null || { echo 'missing CodePos in compiler/nb2/mir/'; exit 1; }; } && { ! git grep -F 'there being no finer position on a MIR instruction yet' -- compiler/nb2/emit/dwarf_test.ergo >/dev/null || { echo 'dwarf_test.ergo still checks only coarse Func.Pos'; exit 1; }; } && d=$(mktemp -d /tmp/gf-nb2-pos.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])EmittedNativeImageMapsTextPcsToErgoLines\$" ./nb2/emit' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?EmittedNativeImageMapsTextPcsToErgoLines([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'CodePos' -- compiler/nb2/mir/` -> nothing (`compiler/nb2/emit/dwarf_test.ergo:67-68` documents `'its Func.Pos, there being no finer position on a MIR instruction yet'`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read commit 7737ef983f (`git show 7737ef983f`), compiler/nb2/mir/{mir,ssa}.ergo (`type Func`, `Pos`, `ToSSA`), compiler/nb2/fromcheck/{func,stmt,expr,control}.ergo (where `emit` appends to `Code` and how `Func.Pos` was resolved from `source`/`syntax` line table in `7737ef983f` or `obs`), and compiler/nb2/emit/{func,obs,dwarf_test}.ergo:1-138. 2. Add `CodePos []Pos` to `mir.Func` (defaulting empty or parallel to `Code`, falling back to `Func.Pos` when `at >= CodePos.Len()` or `CodePos[at].Line == 0` so hand-built MIR in existing tests needs zero boilerplate edits!) and propagate `CodePos` parallel to `Code` inside `mir.ToSSA` (`ssa.ergo`). 3. In `compiler/nb2/fromcheck`, hold a `curPos mir.Pos` on the function builder (initialized to `Func.Pos`, updated at each statement in `stmt.ergo`/`control.ergo` and call/expr in `expr.ergo` from the node's span when valid) and append `curPos` to `CodePos` inside the central `emit` helper so every instruction carries its source line with a 3-line edit to `emit`. 4. In `compiler/nb2/emit/func.ergo`, emit a DWARF line row at function prologue (`Func.Pos`) and before each MIR instruction whose non-empty `Pos` differs from the last emitted `(File, Line)`. 5. Tighten `EmittedNativeImageMapsTextPcsToErgoLines` in `compiler/nb2/emit/dwarf_test.ergo` to assert that `m.Spin` and `m.Main` emit multiple distinct statement lines matching `obsSource`'s body lines (not just declaration header lines 7 and 13) while `sameBytes(image, image2)` reproducibility across `/m` and `/n2` still holds. 6. Add mutant row `nb2-dwarf-ignores-inst-codepos` in `compiler/nb2/emit/testdata/mutants.json` (and keep existing `nb2-dwarf-*` rows killed). 7. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
compiler/nb2/mir/mir.ergo:310-355; compiler/nb2/mir/ssa.ergo:1-160; compiler/nb2/emit/dwarf_test.ergo:1-138; compiler/nb2/emit/func.ergo:1-120; compiler/nb2/emit/obs.ergo:1-90.

## From the root
Shares files with: NB2-* units of GOFREE-SWARM-1210B touching compiler/nb2/fromcheck/{expr,control,func}.ergo (CodePos appends in central emit helper); MODFETCH-NATIVE-GET (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); WS8-STORE-LIVE-HEADS-AND-BUDGETS (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); NB12-NATIVE-STORE-AND-CLONE-OUT (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); CACHE-EXPLAIN-COST (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); V-RIFF-EVAL-REPLAYS-STORED-CASES (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); . Keep to your ranges; move and reformat nothing.

## Writable
compiler/nb2/mir/mir.ergo, compiler/nb2/mir/ssa.ergo, compiler/nb2/fromcheck/func.ergo, compiler/nb2/fromcheck/stmt.ergo, compiler/nb2/fromcheck/expr.ergo, compiler/nb2/fromcheck/control.ergo, compiler/nb2/emit/func.ergo, compiler/nb2/emit/obs.ergo, compiler/nb2/emit/dwarf_test.ergo, compiler/nb2/emit/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/mir && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo lint ./nb2/emit && ../bin/ergo fmt --check ./nb2/mir ./nb2/fromcheck ./nb2/emit'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/mir ./nb2/emit'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/mir compiler/nb2/fromcheck compiler/nb2/emit`
4. `m=$(mktemp /tmp/gf-nb2pos-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^nb2-dwarf-' compiler/nb2/emit 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:58 (Native binary observability and source-line profiling/debugging parity) and state.md:4285 (NB2-MIR-INSTRUCTION-CARRIES-ITS-POSITION).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
