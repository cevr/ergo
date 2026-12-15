# Ember batch 51 (for the Mac): 2 units, on main 546

Base for both: d79bf1a0595d6d3942b71346d5793eb66c25ab92 (origin main 546, landed 2026-12-15T03:26Z). Heads come back as origin ember/<id lowercased>, as batch 50's do.

Cut by planner NATIVE-HOSTS (Carbon; the native terminal host first, then the window host: owner q66). Both stand on the spec unit SPEC-NATIVE-TERMINAL-HOST (40bd7642d1, on main since 544): its text in docs/stdlib.md "UI cell host" and docs/decisions.md 2026-12-14 is law where a brief and it differ. Each Done screened by the hel root at f524574166: red for its named cause (missing files or a missing law). They share no file.

Known at this base and not yours: `cd modules/cells && ergo test -j 4 ./...` is red by five S108 lines (the spec's two contract-only packages, session and faketerm, have no provider); a unit on the Linux host removes the two contracts.ergo files until their provider's unit restores them (ruling 41). Do not touch them.

Small again: the rest of this planner's 23 units wait on these two and on units that need Linux (poll and shm primitives, the Wayland chain, the font unit). After them come CELLS-QUADRANT-CANVAS-RASTERIZER and EXAMPLES-TUI-PICKER-OWNED-LIVE-MODE (yours), freed by these two.

- STD-TERM-OWNED-GUARD-MOUSE-AND-KITTY: std/term gets owned term.Enter(Mode) Guard, full Kitty CSI u PUA 57348..57399 + :3 release filtering, and SGR ParseMouse/ParseFocus (60 min)
- CELLS-GRID-DISPLAY-WIDTH-AND-TRUECOLOR: modules/cells/grid tracks width-2 grapheme continuation cells via std/text.Cells and quantizes Pen colours via std/term.Depth (65 min)
