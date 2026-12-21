# cells

A provider cell stays on the task that made it (types.md, Interface
assignability 6; owner q121, 2026-11-11; internal/stage0/check/cells.go).
A cell type is a sealed operation type that a type of its package
provides through a mut receiver; a type holds a cell when it is one or
holds one in a field, element, variant, tuple or type argument, a
recursive record too. Both checkers refuse, with S108:

- a use of a local that holds a cell in an escaping frame: a literal
  passed to an own parameter, or a task's block;
- a type argument that holds one;
- a package let that holds one;
- a conversion of a value that holds one to an operation type that is no
  cell type.

A let, an argument, a result, a literal that runs in place, a local
function value, a provider value (no cell) in a task, a cell converted to
its own operation type, and a reader cell lent to decode are admitted.
The site in another package (a cell of lib.Bag made only in lib) needs
two packages, so it stays in internal/stage0/check/cells_test.go.

Mutants it kills: the rows of compiler/check/diag and compiler/check/expr
whose rule names the provider cell (the law CellsStayOnTheirTask kills
them in process).
