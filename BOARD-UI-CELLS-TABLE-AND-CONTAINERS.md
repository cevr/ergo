Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# BOARD-UI-CELLS-TABLE-AND-CONTAINERS (branch ember/board-ui-cells-table-and-containers, base b721a12666335a0c307135a5bc3fe42b8f9fadeb = the accepted head of BOARD-UI-CELLS-MODULE-MOVE)

## Why
HALF TWO of the planner's BOARD-UI-CELLS-STYLE-AND-TABLE (split by its laws; the other half, BOARD-UI-CELLS-PEN-STYLE-AND-DEPTH, runs beside you on the same base). On the moved module (modules/cells/host, head b721a12666): (1) flow-container SemanticNode roles (Table, Grid, List, Menu, Region, Group, Dialog, TabPanel in layout.Column; TableRow, Navigation, TabList, RadioGroup in layout.Row) are laid out as layout.Boxes whenever `kidsOf(h, id).Len() > 0`, also when the children are InputNodes: `law ContainersDrawTheirFields` kills row `cells-style-drops-field-in-region`. (2) an InputNode with `Lines > 1` has height `Lines * CellH` and Return inserts "\n" there (a one-line input keeps today's Return): `law MultilineReturnInsertsALine` kills row `cells-style-multiline-return-submits`. (3) every ui.TableRow's column j inside a ui.Table or ui.Grid is aligned to column j's widest cell across the rows: `law TableColumnsAlign` kills row `cells-style-table-ragged-columns`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
rc=0; for r in cells-style-table-ragged-columns cells-style-drops-field-in-region cells-style-multiline-return-submits; do grep -q "\"$r\"" modules/cells/testdata/mutants.json || { echo "RED clause rows: no row $r in modules/cells/testdata/mutants.json"; rc=1; }; done; d=$(mktemp -d /tmp/board-ui-u4b.XXXXXX); (cd modules/cells && ../../bin/ergo test --fresh -k '(^|[.])(TableColumnsAlign|ContainersDrawTheirFields|MultilineReturnInsertsALine)$' ./grid ./host) >"$d/log" 2>&1 || rc=1; grep -E '^(ok|FAIL|PASS|no |ergo:)' "$d/log" | cut -c1-160; for l in TableColumnsAlign ContainersDrawTheirFields MultilineReturnInsertsALine; do grep -qE "^ok law ([A-Za-z0-9_]+[.])*$l([[:space:]]|\$)" "$d/log" || { echo "RED clause laws: no ok law $l"; rc=1; }; done; if grep -q '^FAIL' "$d/log"; then echo 'RED clause laws: a FAIL line'; rc=1; fi; rm -rf "$d"; [ "$rc" -eq 0 ]
```
Red at the base: The three rows are absent at b721a12666 by the root's probe on that tree's files (see done_at_base); none of the three laws exists there (git grep: 0).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/cells/host/{host,look,input}.ergo and std/ui/{node,layout}.ergo. 2. look.ergo / host.ergo: container SemanticNodes with children get layout.Boxes (Column or Row by role, as in the goal). 3. input.ergo: Lines > 1: height float32(x.Lines) * CellH; term.Return inserts "\n" when x.Lines > 1. 4. build: align every ui.TableRow child j under a ui.Table or ui.Grid to the widest intrinsic cell of column j. 5. The three laws beside their declarations, each over drawn inputs that reach the host (the rows and cell texts of the table; the roles and how many fields; the lines and the keys typed); the three ledger rows, each row's killers naming its LAW (modules/cells/host:law:<Name>), not an example. 6. examples/cells cases pass unchanged; ergo fmt; the Done; every accept line.

## Read first
std/ui/node.ergo; std/ui/layout; modules/cells/host/{host,look,input}.ergo.

## From the root
- Your base is b721a12666 = the ACCEPTED head of BOARD-UI-CELLS-MODULE-MOVE (wf10/board-ui-cells-module-move on origin).
- BOARD-UI-CELLS-PEN-STYLE-AND-DEPTH runs beside you on the same base and also edits modules/cells/host/host.ergo (New, NewAtDepth, the Host record, drawNode's pen), look.ergo and the ledger: keep your host.ergo diff to build, layout and input handling.
- A new row's killers name its LAW (modules/cells/<pkg>:law:<Name>), not examples:modules/cells. My fresh run of the moved rows found ns4-semantic-press-lost killed by modules/cells/host:law:HitMatchesDraw while its ledger row names only example killers: do not copy that form.
- A property over drawn inputs is a law and its parameters must reach the host it drives; "let _ = n" is a test in a law's clothing.
- Run ergo fmt on every .ergo file you touch; a ledger row's from AND to are written as ergo fmt prints them; run residue AFTER the commit.
- Verification here goes by batch: a head that conflicts with its sibling comes back as a merge round.

## Writable
modules/cells/host/host.ergo, modules/cells/host/look.ergo, modules/cells/host/input.ergo, modules/cells/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/cells && ../../bin/ergo lint ./grid && ../../bin/ergo lint ./host && ../../bin/ergo fmt --check ./grid ./host'`
2. `sh -c 'cd modules/cells && ../../bin/ergo test --fresh -j 2 ./grid ./host'`
3. `go run ./scripts/mutants -check-apply modules/cells`
4. `m=$(mktemp /tmp/board-ui-u4b-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^(cells-style-table-ragged-columns|cells-style-drops-field-in-region|cells-style-multiline-return-submits)$' modules/cells 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
