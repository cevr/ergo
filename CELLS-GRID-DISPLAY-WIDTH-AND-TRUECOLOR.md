Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CELLS-GRID-DISPLAY-WIDTH-AND-TRUECOLOR (branch ember/cells-grid-display-width-and-truecolor, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
`modules/cells/grid/{grid.ergo,frame.ergo}` currently assumes every cell's `Text` is 1 column wide and emits unquantized `term.SGR(p.Style)`. After this unit: `grid.Put` and `grid.PutString` measure clusters with `std/text.Cells` (`0, 1, 2`), mark `col + 1` of a width-2 cluster as a continuation cell, blank the orphaned mate whenever either half of a width-2 cell is overwritten (`law WideClusterClearsOrphanedHalf`), skip continuation cells in `Frame` cursor advancement (`at = c + width`), and quantize `Pen` foreground/background colours through `term.Depth` (`FrameForDepth`, with `Frame` defaulting to `term.TrueColor`, `law QuantizedFrameReplaysCleanly`), killing mutants `cells-grid-wide-overwrite-leaves-tail` and `cells-grid-wide-cursor-off-by-one`.

Class: Class 4 (terminal host cell buffer): std/text.Cells display-width continuation cells and std/term.Depth color quantization in modules/cells/grid

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) WideClusterClearsOrphanedHalf([^A-Za-z0-9_]|$)" -- modules/cells/grid || { echo 'missing WideClusterClearsOrphanedHalf in modules/cells/grid'; exit 1; }; } && d=$(mktemp -d /tmp/nh-grid.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/cells && ../../bin/ergo test --fresh -k "(^|[.])(WideClusterClearsOrphanedHalf|DiffReplaysToGrid)$" ./grid' > "$d/log" 2>&1; rc=0; for law in WideClusterClearsOrphanedHalf DiffReplaysToGrid; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$law([[:space:]]|$)" "$d/log" || { echo "not ok in modules/cells/grid: $law"; rc=1; }; done; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at the trial tip f524574166 (main 545 plus the heads accepted since; the files the Done wants are missing there and at your base alike) up to its first build step: exit 1, last line `missing WideClusterClearsOrphanedHalf in modules/cells/grid`. The planner read: NOT RUN (planner ran nothing). READ at bb867132f1: `git grep 'WideClusterClearsOrphanedHalf' -- modules/cells/grid` finds no line, and `modules/cells/grid/frame.ergo:56` advances `at = c + 1` unconditionally. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Import `text` (`std/text`) and `color` (`std/color`) in `modules/cells/grid`. Represent a width-2 continuation cell cleanly (e.g., `Cell.Text == ""` with lead cell holding the 2-column grapheme, while normal blank cells hold `" "`). 2. In `grid.Put`, if target `(c, r)` is a continuation cell (`Text == ""` and `c > 0`), reset `(c-1, r)` to space; if target `(c, r)` holds a width-2 cluster (`text.Cells(old.Text) == 2` and `c+1 < Cols`), reset `(c+1, r)` to space; if the new cluster has width 2 and `c+1 == Cols` (right edge), write a space instead of overflowing the line; if width 2 and `c+1 < Cols`, clear any wide glyph starting at `c+1` (blanking `c+2` if needed) and mark `c+1` as continuation `""`. 3. Update `Frame`, `FrameInto` (reusable `mut strings.Builder` for zero-alloc reuse), `FrameForDepth(old, next, depth)`, and `Replay` in `frame.ergo` so continuation cells emit nothing and wide lead cells advance `col` by 2. 4. Add `law WideClusterClearsOrphanedHalf` and the 2 mutants in `modules/cells/testdata/mutants.json`, keeping existing `modules/cells/host` exports compatible.

## Read first
modules/cells/grid/grid.ergo:1-150; modules/cells/grid/frame.ergo:1-160; docs/spec/stdlib.md:2477-2510 (std/text.Cells); std/term/depth.ergo:1-90.

## Ask
Decide alone: helper names in grid.ergo and frame.ergo. Keep existing exported signatures `New`, `At`, `Put`, `Frame`, `Replay`, `Text` working for `modules/cells/host`.

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). A FOURTH red line of table 544 is in your neighbourhood: `cd modules/cells && ergo test -j 4 ./...` exits non-zero at your base with five `error S108` lines for modules/cells/session/contracts.ergo and modules/cells/faketerm/contracts.ergo (contract-only packages of the spec unit, no provider yet). It is not yours: a unit on the Linux host removes those two files until their provider lands (ruling 41). Do not touch them; if one of your lines runs `./...` in modules/cells and is red ONLY by those S108 lines, say "same at the base" with the lines. "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: modules/cells/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by NATIVE-HOSTS (Carbon) at bb867132f1, before its spec unit SPEC-NATIVE-TERMINAL-HOST (40bd7642d1, on main since 544) existed, and screened at f524574166; the spec text is law where the brief and it differ (docs/stdlib.md "UI cell host", docs/decisions.md 2026-12-14): if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
modules/cells/grid/grid.ergo, modules/cells/grid/frame.ergo, modules/cells/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/cells && ../../bin/ergo lint ./grid && ../../bin/ergo fmt --check ./grid'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/cells && ../../bin/ergo test --fresh -j 2 ./grid'`
3. `go run ./scripts/mutants -check-apply modules/cells`
4. `m=$(mktemp /tmp/nh-mut-grid.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cells-grid-wide-' modules/cells > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^cells-grid-wide- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Pure Ergo (zero `import go`); uses existing `std/text.Cells` and `std/term.Depth` (`NEAREST EXISTING`); EMBER single-package budget.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
