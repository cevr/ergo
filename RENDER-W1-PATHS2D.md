Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RENDER-W1-PATHS2D (branch ember/render-w1-paths2d, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
Create `modules/render/path2d`: `MoveTo`/`LineTo`/`QuadTo`/`CubicTo`/`Close` verbs in Q16.16 fixed-point coordinates, deterministic Bezier flattening, stroke cap/join outline expansion, rounded-rect/circle builders, Vello-style Sparse Strips exact signed-area scanline/4x4-strip coverage rasterizer (`NonZero` and `EvenOdd` fill rules) compositing premultiplied `src-over` into `ui/raster.Frame`, and exact ray-crossing `Contains`, with laws `AxisAlignedRectPathMatchesFillExact`, `TilesEqualWhole`, and `PathHitAgreesWithSolidFill`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -d modules/render/path2d || { echo 'missing modules/render/path2d'; exit 1; }; } && d=$(mktemp -d /tmp/eb-p2d.XXXXXX) && { sh -c 'cd modules/render && ../../bin/ergo test --fresh -k "(^|[.])(AxisAlignedRectPathMatchesFillExact|TilesEqualWhole|PathHitAgreesWithSolidFill)\$" ./path2d' 2>&1 | tee "$d/log" && awk '/^ok law ([A-Za-z0-9_]+[.])?AxisAlignedRectPathMatchesFillExact([[:space:]]|$)/{a=1} /^ok law ([A-Za-z0-9_]+[.])?TilesEqualWhole([[:space:]]|$)/{b=1} /^ok law ([A-Za-z0-9_]+[.])?PathHitAgreesWithSolidFill([[:space:]]|$)/{c=1} {print} END{exit !(a && b && c)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: RAN `test -d modules/render/path2d` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`modules/render/path2d` does not exist).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `modules/render/raster/raster.ergo`, `modules/render/scene/scene.ergo`, and `std/ui/raster` (`Frame`, premultiplied RGBA). 2. Implement `Path2D` verbs (`MoveTo`, `LineTo`, `QuadTo`, `CubicTo`, `Close` in Q16.16 fixed-point), deterministic recursive midpoint Bezier flattening (0.25 px flatness bound in integer Q16.16, max depth 12), stroke outline expander (`Butt`/`Square`/`Round` caps, `Bevel`/`Miter`/`Round` joins), and rounded-rect/circle builders in `modules/render/path2d/path.ergo`. 3. Implement Vello-style Sparse Strips scanline/strip signed trapezoidal coverage accumulator (`NonZero` and `EvenOdd` rules) behind a `PathRasterizer` operation type (`CpuSparseStrips` provider) compositing integer premultiplied `src-over` into `ui/raster.Frame` clipped to `scene.Rect`, plus exact ray-crossing `Contains(path, fillRule, x, y)` in `modules/render/path2d/strips.ergo`. 4. Co-locate laws `AxisAlignedRectPathMatchesFillExact`, `TilesEqualWhole` (arbitrary tile sizes produce byte-identical `Frame` pixels to whole-frame render), and `PathHitAgreesWithSolidFill` (S115: co-located with their types/functions), add `render-paths2d-*` rows to `modules/render/testdata/mutants.json`, format with `bin/ergo fmt`, and run done_cmd and accept_cmds.

## Read first
modules/render/raster/raster.ergo:1-140; modules/render/scene/scene.ergo:1-140; modules/render/testdata/mutants.json:1-60.

## From the root
FOR THE EXE BOX (bite-cristian, Linux), one unattended turn. Your base is main 501 (f7062fcc8423), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command. A new package in pure Ergo: integers and fixed point only, no float, no go.Foreign, written from the specifications the brief names, no file translated from another project. A law lives beside the declaration it is about (the checker's S115). modules/render/testdata/mutants.json and modules/render/ergo.cases are shared with other units: add your rows and lines, change no other.

## Writable
modules/render/path2d, modules/render/testdata/mutants.json, modules/render/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/render && ../../bin/ergo check --strict --fresh ./path2d && ../../bin/ergo lint ./path2d && ../../bin/ergo fmt --check ./path2d'`
2. `sh -c 'cd modules/render && ../../bin/ergo test --fresh -j 2 ./path2d'`
3. `go run ./scripts/mutants -check-apply modules/render`
4. `m=$(mktemp /tmp/eb-p2dm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^render-paths2d-' modules/render 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules render`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md line 5 (operation types with co-located laws) and NORTH_STAR.md line 79 (Guarantees: tile-size invariance and exact integer coverage).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
