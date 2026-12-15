implementor ui-group-args-spec r1: ready /Users/cvr/.local/state/opencode-ember/scratch-ui-group-args-spec/REPORT.md
Digest: The UI-GROUP-ARGS spec text is committed verbatim (stdlib.md UI 13 slot table, std-externs.md per-call desc paragraph plus the slot table and ui step trace rows, the GLOSSARY "Slot table" entry, and the decisions.md 2026-12-14 entry). std/ui/group.ergo's law-exempt GroupArgs now has two laws: GroupArgsAgreeWithGo holds it to a 0-based slot model with a LIFO free list, and GroupArgsNaNAndCrossTypeHold covers NaN, -0 and cross-type Set. Two ledger rows go with them, and both are killed. The native component-skipping fixture compiler/nb2/fromcheck/testdata/uigroup_skip.ergo is committed and green on the Go route.
Head: 5961f75700a080568e5e5d98ce89fd99eb008476
Checks: done line (exit 0), also-green 1..5 (exit 0 each)
Left: none

## Not as the brief says (first)
- The brief's fixture shape cannot work. Brief step 4 asks for a self-contained fixture that declares its own Frame[E] with writeGroup and groupBy. But compiler/check/groupplan/groupplan.ergo:303 refuses every call whose callee is in the frame's own package (Reason "callee-in-frame-package"; the rule is stated at groupplan.ergo:25). A one-package file could therefore never plan a UseGroup or UseGroupBy site. The orchestrator ruled (q2) to go with option (a): the fixture is one file, `// package prog`, that imports std `ui` and uses ui.Frame (its lawed writeGroup and groupBy over GroupArgs, the real slots handle), with the components in prog. To move the frame into a second file later, swap the import and the `ui.` qualifiers.
- Line numbers moved: adding `import math` shifted them. The fresh-impure argsFree the brief puts at group.ergo:236 is now at line 238, and GroupsKept at :298 is now at line 301. I went by the file.
- design.md lives only on the root's host. The orchestrator copied it into scratch (q1); I read it there and did not commit it.

## Done line
- At the base 9b8f5d9084: exit 1. Last line: `missing Slot table entry in GLOSSARY.md`.
- At the head 5961f75700a080568e5e5d98ce89fd99eb008476: exit 0. The test step's last line was `PASS (2 tests)`, after `ok law GroupArgsAgreeWithGo (100 cases)` and `ok law GroupArgsNaNAndCrossTypeHold (100 cases)`. The Done line itself prints nothing when green.
- One red, unexplained: the first head run, inside a chain of checks right after scripts/linked, exited 1 ("GroupArgsAgreeWithGo did not pass", "GroupArgsNaNAndCrossTypeHold did not pass"). The script deleted its capture, so the cause is unknown. I reran it twice, once with the same test command and once with the whole Done line keeping its capture, and both runs were green with both laws ok. The same two laws also passed in also-green 2's full run.

## Also green (at head)
1. `go build && ergo lint ./ui && ergo fmt --check ./ui`: exit 0
2. `ergo test --fresh -j 2 ./ui`: exit 0, PASS (125 tests)
3. `go run ./scripts/mutants -check-apply std/ui`: exit 0, "check-apply: 0 rows do not apply"
4. `go run ./scripts/mutants -fresh -workers 2 -run '^ui-group-args-' std/ui`: exit 0, "mutants: 2 judged: 2 killed"
5. `go run ./scripts/residue`: exit 0, no output
- `go run ./scripts/linked` after the last source commit: exit 0, rewrote nothing, so there is no linked commit.

## Ledger rows (std/ui/testdata/mutants.json, appended at the end)
- ui-group-args-kept-returns-zero. File std/ui/group.ergo. From `func GroupsKept[E](f mut Frame[E]) int { argsHeld(f.args) }\n`, to `func GroupsKept[E](f mut Frame[E]) int { 0 }\n`. Killer: std/ui:law:GroupArgsAgreeWithGo. Fresh run: killed (fail), 1 run, 555 s. Then 2 of 2 killed in also-green 4.
- ui-group-args-free-leaks-fresh-impure-slot. File std/ui/group.ergo, decl keepGroups. From `\t\t} else if g.fresh {\n\t\t\targsFree(f.args, g.slot)\n\t\t}\n`, to `\t\t} else if g.fresh {\n\t\t}\n`. Killer: std/ui:law:GroupArgsAgreeWithGo. Fresh run: killed (fail), 1 run, 648 s.

## Commits
- docs(ui): specify the UI-GROUP-ARGS slot table
- test(ui): hold GroupArgs to a slot model with GroupArgs laws (fb2c045712)
- test(nb2): add the native component-skipping fixture uigroup_skip (5961f75700)

## Assumed
- I checked the fixture's expected skips on the Go route with a scratch module (three tests over scalar(), unread() and by(), all ok). It prints "scalar 1 0 1 0", "unread 1 0 0 1" and "by 1 0 1 1 1 0", and its header comment records these lines. It is not yet listed in agree-programs.txt, because that file is not in my writable paths. The implementing units list it.
- GroupArgsNaNAndCrossTypeHold builds -0.0 as math.Float64frombits(1<<63), because a constant -0.0 may fold to +0. The cross-type part uses its own GroupArgs so that argsHeld == 1, as the design asks.
- framesHoldKeptGroups covers the GroupsKept part of GroupArgsAgreeWithGo. It renders 1 to 3 pure groups and checks one slot is held for each. It then renders a pass that writes no groups and checks every slot is freed (swept). Finally it renders a fresh group whose body calls NewFlag and checks its slot is freed.

## Follow-ups
- `ergo test --mutants` misjudges a one-line declaration row. With `"decl": "GroupsKept"`, the kept-returns-zero row was judged invalid twice with "not written as the formatter prints it (FK7a)", although the mutated file is formatter-clean (`ergo fmt --check --fresh` and `--stdin` both leave it unchanged). Without decl, the same row is killed. I dropped decl from that row. The bug in decl anchoring or validation (cmd/ergo/mutants.go validateMutant, anchor.Apply) is the base's, not this unit's.

## Prior art
- Gleam: on the BEAM, a lazy view (Lustre's `element.lazy`-style memo) compares the arguments it keeps with structural equality and stores any term untyped in the process heap. Typing is erased at runtime, so nothing like a per-type slot column exists.
- ReScript: React.memo / useMemo deps compare with JS `Object.is` over a boxed array of deps (NaN equals itself, and -0 differs from +0, unlike IEEE ==). Values are boxed JS values; the compiler adds no per-type storage.
- Elixir (LiveView): change tracking compares assigns per key on the process heap, and `__changed__` skips untouched template parts. Terms are untyped and compared with ===/==, with no unboxed slot table.
