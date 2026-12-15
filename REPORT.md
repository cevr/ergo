implementor cells-quadrant-canvas-rasterizer r1: ready /Users/cvr/.local/state/opencode-ember/scratch-cells-quadrant-canvas-rasterizer/REPORT.md
Digest: new pure-Ergo modules/cells/canvas/canvas.ergo (no go.Foreign): Raster (the OpenTUI host's 2x2-subpixel rasterizer, ported: fill, stroke, transform, clip, pop) and Blit (16-glyph Unicode quadrant packer; two RGB centroids per cell quantized by term.Depth into Fg/Bg; a cell nothing paints is left as it was). Two laws, two new ledger rows, both killed.
Head: 67c3b0aa85211e707fdb22619e3a54c1fc7f862e
Checks: Done line at base (exit 1, last line "missing modules/cells/canvas/canvas.ergo"); Done line at head (exit 0, prints nothing; log ends "ok law EmptyCanvasLeavesGridUnchanged (100 cases)" / "PASS (2 tests)"); also-green 1 lint+fmt --check (exit 0); 2 ergo test --fresh -j 2 ./canvas (exit 0, PASS (2 tests)); 3 mutants -check-apply (exit 0, "check-apply: 0 rows do not apply"); 4 mutants -fresh -run '^cells-canvas-' (exit 0, "mutants: 2 judged: 2 killed"); go run ./scripts/residue (exit 0, no output)
Left: none

## Ledger rows (modules/cells/testdata/mutants.json, appended at the end)
- cells-canvas-quadrant-ur-ll-swapped: canvas.ergo:43, the Quadrants table with "▝" and "▖" swapped. Killer: modules/cells/canvas:law:QuadrantBlocksMatch2x2Subpixels (fresh run: killed, fail, 4 s, killed only by it).
- cells-canvas-pop-loses-clip: canvas.ergo:82, line "\t\t\t\tclip = top.clip\n" deleted (to ""). Killer: the same law (fresh run: killed, fail, 1 s, killed only by it).

## Laws
- QuadrantBlocksMatch2x2Subpixels(seed): random grids with coloured pens, a canvas placed at a random spot, a random program of fills/clips/translations/pops on whole pixels (cell = 2x2 DIPs), at one of TrueColor/Palette256/Xterm16/Uncolored; checked against an independent per-pixel model (its own clip stack) and an independent glyph-to-quarters table: each quarter the glyph inks shows Fg, the others Bg, each = depth.Quantize(model colour); an unpainted quarter of a painted cell keeps the old Bg; unpainted cells are unchanged. At most two colours a cell (an all-over base in colour a then a/b fills, or b alone), so the partition is exact.
- EmptyCanvasLeavesGridUnchanged(seed): programs that paint nothing (clear fills, a fill under a zero-width clip, a fill translated off the canvas) leave the grid equal.

## Assumed (decided alone)
- Raster returns []byte RGBA of 2*cols by 2*rows pixels; a DIP is 2/cellW pixels across, 2/cellH down.
- Partition: a cell partly painted puts the painted subpixels in the foreground (their mean colour) over the cell's old Bg. A cell painted whole: seeds are the farthest pair by squared RGB distance (the first pair in UL,UR,LL,LR order on a tie); each other subpixel joins the nearer seed (the first seed on a tie); the larger group is the background, and on 2 against 2 the group holding UL; a one-colour cell is " " with Fg=Bg=that colour. Means are rounded integer averages. Alpha is not shown (any alpha > 0 counts as painted), as the cells table's "opacity left out" rule.
- The written pen is term.Plain plus Fg/Bg (old attributes such as Bold are dropped in a drawn cell).
- Method-form rule: applied where the first parameter is a record of this file (pic.fill, pic.blend, c[i-1].quad, s[i].dist); slices of a file type ([]sub, []crossing, [][]pt) have no methods in Ergo (S104), so mask/mean/split/insert/bounds stay bare.
- The host (modules/cells/host) does not call Blit yet; spec docs/spec/stdlib.md:2715 still says a Canvas shows its label (not in my writable paths).

## Follow-ups
- Wire canvas.Blit into modules/cells/host's ui.CanvasNode drawing and drop "a canvas's paint list beyond its label" from the left-out table (host.ergo, look.ergo, docs/spec/stdlib.md).
- ImageOp paints nothing (as in the OpenTUI host).

## Prior art
- Gleam: no terminal canvas in its tooling; libraries (e.g. glitch/etch-style TUI packages) draw cells as text; quadrant/braille rasterizing lives in user code.
- ReScript: none in the toolchain; JS-side libraries (blessed-contrib, drawille) do braille/half-block canvases outside the compiler.
- Elixir: Ratatouille/Owl render charts with text glyphs; no 2x2 quadrant packer in the standard tooling (Rust's ratatui Canvas with Marker::Quadrant / HalfBlock is the closest model).
