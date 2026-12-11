Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HOIST-505-UI-AND-TEXT-DUPLICATE-FUNCS (branch ember/hoist-505-ui-and-text-duplicate-funcs, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
All 6 UI/text duplicate-function groups added in group 505 (`boxOf`, `boxStyle`, `items`, `justify`, `length` between `hosts/mygo/desktop/{desktop.ergo,paint.ergo}` and `modules/cells/host/{host.ergo,look.ergo}`, plus `runesOf`/`Runes`/`runes` across `hosts/mygo/desktop/text.ergo`, `hosts/opentui/tui/scene.ergo`, `modules/cells/grid/grid.ergo`, and `hosts/opentui/cmd/hostagree/agree.ergo`) are gone.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -q '^func boxStyle(' -- hosts/mygo/desktop/paint.ergo modules/cells/host/look.ergo || { echo 'duplicate boxStyle still present'; exit 1; }; } && { ! git grep -q '^func runesOf(' -- hosts/mygo/desktop/text.ergo hosts/opentui/tui/scene.ergo || { echo 'duplicate runesOf still present'; exit 1; }; } && d=$(mktemp -d /tmp/hoist-ui.XXXXXX) && { sh -c 'cd std && ../bin/ergo test --fresh -k "(^|[.])RuneStrings" ./utf8' 2>&1 | tee "$d/log"; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*RuneStrings[A-Za-z0-9_]*([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: MEASURED in /workspaces/.work/ergo/plan-h (bd51a4b560) with `"${TMPDIR:-/tmp}"/plan-h-self lint` (`exact 140, similar 115`; `"${TMPDIR:-/tmp}"/dup505-new.txt`): 5 exact groups (`boxOf`, `boxStyle`, `items`, `justify`, `length`) duplicate helpers ALREADY hoisted into `std/ui/boxstyle.ergo` (`ui.BoxStyle` at `:8`, `ui.BoxOf` at `:59`) that `hosts/mygo/desktop/{desktop.ergo:1056, paint.ergo:43-102}` and `modules/cells/host/{host.ergo:612, look.ergo:378-438}` never switched to; 1 exact group (`hosts/mygo/desktop/text.ergo:11 runesOf`, `hosts/opentui/tui/scene.ergo:331 runesOf`, `modules/cells/grid/grid.ergo:69 Runes`, `hosts/opentui/cmd/hostagree/agree.ergo:209 runes`) slices a UTF-8 string into `[]string` per decoded rune.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
NEAREST EXISTING: (1) `ui.BoxStyle` (`std/ui/boxstyle.ergo:8`) and `ui.BoxOf` (`std/ui/boxstyle.ergo:59`) ALREADY EXIST in `std/ui` — add ZERO new `std/ui` exports; delete the local `boxOf`, `boxStyle`, `length`, `items`, `justify` (and `edges`/`dips` if unused after switching) in `hosts/mygo/desktop/{desktop.ergo:1056, paint.ergo:43-102}` and `modules/cells/host/{host.ergo:612, look.ergo:378-438}` and call `ui.BoxOf` and `ui.BoxStyle`! (2) For `runesOf(s string) []string`: `NEAREST EXISTING: ui.Runes(text string) []rune at std/ui/boxstyle.ergo:63 and utf8.RuneCount / utf8.DecodeRuneInString at std/utf8/utf8.ergo:13 ; why not there: ui.Runes returns []rune and lives in std/ui, whereas modules/cells/grid and text/scene callers slice each UTF-8 rune as a []string without importing std/ui`. Export `func RuneStrings(s string) []string` in `std/utf8/utf8.ergo` (slicing `s` by `DecodeRuneInString` steps, with law `RuneStringsConcatenatesAndCounts` proving `strings.Join(RuneStrings(s), "") == s && RuneStrings(s).Len() == RuneCount(s)` and a ledger row in `std/utf8/testdata/mutants.json` / `internal/stage0/stdlib/testdata/mutants.json` + `std/ergo.laws`), and replace `hosts/mygo/desktop/text.ergo:11 runesOf`, `hosts/opentui/tui/scene.ergo:331 runesOf`, `hosts/opentui/cmd/hostagree/agree.ergo:209 runes`, and `modules/cells/grid/grid.ergo:69 Runes` (checking any external caller of `grid.Runes` via `git grep -n 'grid\.Runes'`) with `utf8.RuneStrings`. Re-anchor any touched ledger rows and run `ergo fmt` on all touched `.ergo` files.

## Read first
std/ui/boxstyle.ergo:1-75, std/utf8/utf8.ergo:1-75, hosts/mygo/desktop/desktop.ergo:1050-1065, hosts/mygo/desktop/paint.ergo:40-110, hosts/mygo/desktop/text.ergo:1-25, hosts/opentui/tui/scene.ergo:325-345, hosts/opentui/cmd/hostagree/agree.ergo:205-225, modules/cells/host/host.ergo:605-620, modules/cells/host/look.ergo:375-445, modules/cells/grid/grid.ergo:65-85

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so. The planner wrote its commands for the Linux box: where a line named a memory scope or a scratch folder of that box, use this host's own.

## Writable
std/utf8/utf8.ergo, std/utf8/testdata/mutants.json, std/ergo.laws, internal/stage0/stdlib/testdata/mutants.json, hosts/mygo/desktop/desktop.ergo, hosts/mygo/desktop/paint.ergo, hosts/mygo/desktop/text.ergo, hosts/mygo/testdata/mutants.json, hosts/opentui/tui/scene.ergo, hosts/opentui/cmd/hostagree/agree.ergo, hosts/opentui/testdata/mutants.json, modules/cells/host/host.ergo, modules/cells/host/look.ergo, modules/cells/grid/grid.ergo, modules/cells/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./utf8 && ../bin/ergo fmt --check ./utf8 && ../bin/ergo test --fresh ./utf8 ./ui'`
2. `sh -c 'cd modules/cells && ../../bin/ergo lint ./host && ../../bin/ergo lint ./grid && ../../bin/ergo fmt --check ./host ./grid && ../../bin/ergo test --fresh ./host ./grid'`
3. `sh -c 'cd hosts/mygo && ../../bin/ergo lint ./desktop && ../../bin/ergo fmt --check ./desktop && ../../bin/ergo test --fresh ./desktop'`
4. `sh -c 'cd hosts/opentui && ../../bin/ergo lint ./tui && ../../bin/ergo lint ./cmd/hostagree && ../../bin/ergo fmt --check ./tui ./cmd/hostagree && ../../bin/ergo test --fresh ./tui'`
5. `sh -c 'cd std && ../bin/ergo verify laws'`
6. `go run ./scripts/mutants -check-apply std/utf8 internal/stage0/stdlib modules/cells hosts/mygo hosts/opentui`
7. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): All 6 UI/rune duplicate-func groups of 505 eliminated; `std/ui` gains zero duplicate helpers because `ui.BoxStyle`/`ui.BoxOf` are reused; `std/ergo.laws` and all touched ledgers pass.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
