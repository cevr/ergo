Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# BOARD-UI-CELLS-PEN-STYLE-AND-DEPTH (branch ember/board-ui-cells-pen-style-and-depth, base b721a12666335a0c307135a5bc3fe42b8f9fadeb = the accepted head of BOARD-UI-CELLS-MODULE-MOVE)

## Why
HALF ONE of the planner's BOARD-UI-CELLS-STYLE-AND-TABLE (split by its laws; the other half, BOARD-UI-CELLS-TABLE-AND-CONTAINERS, runs beside you on the same base). On the moved module (modules/cells, head b721a12666): (1) modules/cells/grid/{grid,frame}.ergo: `type Pen { Style term.Style }` keeping the exported `let Normal`, `let Faint`, `let Strong`, `let Inverse` values so examples/cells and monochrome callers stay byte-for-byte unchanged; Frame emits `term.Reset` + `term.SGR(p.Style)`, and Replay parses the CSI SGR attributes and colours (0,1,2,3,4,7,9, 30..37, 38;5;n, 38;2;r;g;b, 39, 40..47, 48;5;n, 48;2;r;g;b, 49, 90..97, 100..107) so the existing laws DiffReplaysToGrid, FrameWritesTheChanges and FrameIsOneUpdate hold over coloured and styled cells (their generator draws coloured pens). (2) modules/cells/host: `NewAtDepth[E comparable, S, D, F, R](a, cols, rows, room, depth, view)`, called in this unit by `New(..., term.Uncolored, ...)` and by `law LooksQuantizeAtDepth`; it reads `ui.MirrorLooks(&h.mirror)` and `ui.LookStateIn` and quantizes a non-transparent `Look.Fill` (Bg) and `Look.Ink` (Fg, Bold, Italic, Underline) through `depth.Quantize`. Ledger rows: `cells-style-ignores-depth-quantize` (the host writes the Look's colour without Quantize) killed by law LooksQuantizeAtDepth over TrueColor, Palette256, Palette16 and Uncolored; `cells-style-frame-drops-colour` (Frame emits the attributes without the colour, or Replay drops it) killed by law DiffReplaysToGrid.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
rc=0; { grep -q 'term\.Style' modules/cells/grid/grid.ergo || { echo 'RED clause 1: modules/cells/grid/grid.ergo lacks a term.Style Pen'; rc=1; }; }; { grep -q 'func NewAtDepth\[' modules/cells/host/host.ergo || { echo 'RED clause 2: modules/cells/host/host.ergo lacks func NewAtDepth'; rc=1; }; }; for r in cells-style-ignores-depth-quantize cells-style-frame-drops-colour; do grep -q "\"$r\"" modules/cells/testdata/mutants.json || { echo "RED clause rows: no row $r in modules/cells/testdata/mutants.json"; rc=1; }; done; d=$(mktemp -d /tmp/board-ui-u4a.XXXXXX); (cd modules/cells && ../../bin/ergo test --fresh -k '(^|[.])(DiffReplaysToGrid|LooksQuantizeAtDepth)$' ./grid ./host) >"$d/log" 2>&1 || rc=1; grep -E '^(ok|FAIL|PASS|no |ergo:)' "$d/log" | cut -c1-160; for l in DiffReplaysToGrid LooksQuantizeAtDepth; do grep -qE "^ok law ([A-Za-z0-9_]+[.])*$l([[:space:]]|\$)" "$d/log" || { echo "RED clause laws: no ok law $l"; rc=1; }; done; if grep -q '^FAIL' "$d/log"; then echo 'RED clause laws: a FAIL line'; rc=1; fi; rm -rf "$d"; [ "$rc" -eq 0 ]
```
Red at the base: Clauses 1, 2 and the two rows are red at b721a12666 by the root's probe on that tree's files (see done_at_base); law LooksQuantizeAtDepth does not exist there (git grep: 0). The planner ran the whole unit's Done red at main 503.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/cells/grid/{grid,frame}.ergo, modules/cells/host/{host,look}.ergo, std/term/{style,depth}.ergo and std/ui/{look,mirror}.ergo. 2. grid.ergo: `type Pen { Style term.Style }` with `let Normal = Pen{Style: term.Plain}`, Faint (Dim), Strong (Bold), Inverse (Reverse); frame.ergo: sgr(p) = reset + term.SGR(p.Style) (reset alone for Normal); Replay parses the standard, 256 and truecolor SGR codes into a Pen; the laws' generator draws coloured pens. 3. host.ergo: `depth term.Depth` on Host; NewAtDepth; New delegates with term.Uncolored; drawNode merges the quantized Fill and Ink into the node's Pen (Inverse stays on the focused spot, Dim when disabled); law LooksQuantizeAtDepth beside it, its drawn inputs (the colours, the depth) reaching the host. 4. The two ledger rows, each row's killers naming its LAW (modules/cells/host:law:LooksQuantizeAtDepth, modules/cells/grid:law:DiffReplaysToGrid), not an example. 5. examples/cells cases pass unchanged; ergo fmt; the Done; every accept line.

## Read first
std/term/style.ergo:1-135; std/term/depth.ergo:175-272; std/ui/look.ergo:30-160; std/ui/mirror.ergo:1-90; modules/cells/grid/{grid,frame}.ergo; modules/cells/host/{host,look,input}.ergo.

## From the root
- Your base is b721a12666 = the ACCEPTED head of BOARD-UI-CELLS-MODULE-MOVE (wf10/board-ui-cells-module-move on origin).
- BOARD-UI-CELLS-TABLE-AND-CONTAINERS runs beside you on the same base and also edits modules/cells/host/host.ergo (build, layout, input handling), look.ergo and the ledger: keep your host.ergo diff to New, NewAtDepth, the Host record and the pen in drawNode.
- A new row's killers name its LAW (modules/cells/<pkg>:law:<Name>), not examples:modules/cells. My fresh run of the moved rows found ns4-semantic-press-lost killed by modules/cells/host:law:HitMatchesDraw while its ledger row names only example killers: do not copy that form.
- A property over drawn inputs is a law and its parameters must reach the host it drives; "let _ = n" is a test in a law's clothing.
- Run ergo fmt on every .ergo file you touch; a ledger row's from AND to are written as ergo fmt prints them; run residue AFTER the commit.
- Verification here goes by batch: a head that conflicts with its sibling comes back as a merge round.

## Writable
modules/cells/grid/grid.ergo, modules/cells/grid/frame.ergo, modules/cells/host/host.ergo, modules/cells/host/look.ergo, modules/cells/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/cells && ../../bin/ergo lint ./grid && ../../bin/ergo lint ./host && ../../bin/ergo fmt --check ./grid ./host'`
2. `sh -c 'cd modules/cells && ../../bin/ergo test --fresh -j 2 ./grid ./host'`
3. `go run ./scripts/mutants -check-apply modules/cells`
4. `m=$(mktemp /tmp/board-ui-u4a-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^(cells-style-ignores-depth-quantize|cells-style-frame-drops-colour)$' modules/cells 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules cells`
6. `go run ./scripts/examples cells`
7. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): root-corrections-r3.md §§1-2 (the moved cell host gains colour-depth pens and table column alignment in its library home) and AGENTS.md "Tests" (each new law kills a named mutant).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
