Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CELLS-QUADRANT-CANVAS-RASTERIZER (branch ember/cells-quadrant-canvas-rasterizer, base 416ffa4366d168dac207fd133be1f5508c2f1fb3 = origin wf10-keep/trial at 20:00Z 12-15 (git fetch origin wf10-keep/trial; an ancestor of the branch tip))

## Why
`modules/cells` currently renders a `ui.CanvasNode` only as its faint accessible label (`docs/spec/stdlib.md:2715`), whereas `examples/dash-gui` (`dash-tui`) draws 12 live charts, sparklines, gauges, and heat strips on `ui.CanvasNode` (which `hosts/opentui/tui/canvas.ergo` rendered at 2x2 pixels per cell into quadrant blocks). After this unit: `modules/cells/canvas/canvas.ergo` implements pure-Ergo `Raster(ops []ui.PaintOp, cols int, rows int, cellW float64, cellH float64)` and `Blit(g mut grid.Grid, col int, row int, cols int, rows int, ops []ui.PaintOp, cellW float64, cellH float64, depth term.Depth)` with laws `QuadrantBlocksMatch2x2Subpixels` and `EmptyCanvasLeavesGridUnchanged`, killing mutants `cells-canvas-quadrant-ur-ll-swapped` and `cells-canvas-pop-loses-clip`.

Class: Class 4 (terminal host canvas): pure-Ergo 2x2 sub-cell Unicode quadrant rasterizer for ui.CanvasNode in modules/cells/canvas

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f modules/cells/canvas/canvas.ergo || { echo 'missing modules/cells/canvas/canvas.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/nh-canvas.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/cells && ../../bin/ergo test --fresh -k "(^|[.])(QuadrantBlocksMatch2x2Subpixels|EmptyCanvasLeavesGridUnchanged)$" ./canvas' > "$d/log" 2>&1; rc=0; for law in QuadrantBlocksMatch2x2Subpixels EmptyCanvasLeavesGridUnchanged; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$law([[:space:]]|$)" "$d/log" || { echo "not ok in modules/cells/canvas: $law"; rc=1; }; done; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner ran nothing). READ at bb867132f1: `modules/cells/canvas/` does not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Port the pure-Ergo `FillOp`, `StrokeOp`, `PushTransform`, `PushClip`, and `PopPaint` 2x2 subpixel rasterizer from `hosts/opentui/tui/canvas.ergo:1-160` into `modules/cells/canvas/canvas.ergo` (zero `go.Foreign`), adding the 16-entry Unicode quadrant packer (`" "`, `"▘"`, `"▝"`, `"▀"`, `"▖"`, `"▌"`, `"▞"`, `"▛"`, `"▗"`, `"▚"`, `"▐"`, `"▜"`, `"▄"`, `"▙"`, `"▟"`, `"█"`) partitioning each 2x2 cell's opaque subpixels into two RGB centroids quantized by `term.Depth` into `Fg` and `Bg`. 2. Declare laws `QuadrantBlocksMatch2x2Subpixels` and `EmptyCanvasLeavesGridUnchanged` beside `Blit`, and add mutants `cells-canvas-quadrant-ur-ll-swapped` and `cells-canvas-pop-loses-clip`.

## Read first
hosts/opentui/tui/canvas.ergo:1-160; modules/cells/grid/grid.ergo:1-120; std/term/depth.ergo:1-90; std/ui/paint.ergo:1-90.

## Ask
Decide alone: 2-colour partition tie-breaking on 3-colour 2x2 cells.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: modules/cells/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (the owner ruled it today, q70). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
modules/cells/canvas/canvas.ergo, modules/cells/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/cells && ../../bin/ergo lint ./canvas && ../../bin/ergo fmt --check ./canvas'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/cells && ../../bin/ergo test --fresh -j 2 ./canvas'`
3. `go run ./scripts/mutants -check-apply modules/cells`
4. `m=$(mktemp /tmp/nh-mut-cv.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cells-canvas-' modules/cells > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^cells-canvas- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Pure Ergo, zero `import go`, lifts `hosts/opentui/tui/canvas.ergo` cleanly before `hosts/` leaves main; EMBER single-package budget.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
