# MIR instructions are rows with a spill pool

A MIR function holds its instructions as columns: one entry per instruction in each column. What a row's columns cannot hold lies in one pool that the whole function shares. An instruction owns no memory block, so a copy of a function copies a fixed number of arrays, and an instruction count is one length read.

- Model: `models/mirrows/mirrows.ergo`.
- Declarations and laws: `compiler/nb2/mir/flat.ergo`. `Flat`, `Thick` and `FlatInsertBefore` are stubs, and both laws are red until the implementors below write them.

## What is wrong today

`mir.Ins` (`compiler/nb2/mir/mir.ergo:353`) is a record of nine fields: `Op`, `D`, `A`, `B`, `C`, `K`, `F`, `Xs []int` and `S string`. That is 96 bytes by the layout rules of the same file. Each call, each literal and each return of a mut parameter also owns a block for `Xs`. A position (`Pos`, 48 bytes) lies in a parallel list, and in SSA form `EdgeA`, `EdgeB` and `Outs` add three list headers per instruction (72 bytes). A walk that only wants the op reads past all of it, and a copy that must be its own walks every block.

## Invariants

1. **ReadsBack.** Reading the rows gives the plain list of instructions: every operand, constant, text, list and position.
2. **OneOwnerPerRange.** No two live rows whose lists may change name overlapping ranges of the pool.
3. **InBounds.** Every range lies inside the pool.
4. **NoHeapPerInstruction.** An instruction owns no block of its own.

The model proves the four for a function of at most three instructions and four edits. Each fault of the model breaks the invariant it is about.

## Decision 1: the columns

[ir-layout.md](../../receipts/ir-layout.md) decided `(op 1, pos 4, a 4, b 4)` with a pool for the Go lowerer's IR, a tree whose nodes have no destination. MIR is register code, so its width is counted again. The table counts, for each op that `mir.ergo:100-345` declares, the words it uses beside its destination `D`.

| Words beside D | Ops | Count |
| --- | --- | ---: |
| none | `OZero` | 1 |
| A | `OMove` `OConv` (unchecked) `OJump` `OLabel` `ODefect` `OGlobal` `OFuncRef` `OLocalRef` `ORefLoad` `OTag` `OPayload` `OIsFail` `OStr` `OLen` `OCap` `ODup` `ODrop` `OShare` `OIsUnique` `OIfaceData` `OIfaceRef` `OSliceMake` `OSliceClone` `OStringBytes` `OBytesText` | 25 |
| K or F | `OConst` `OTypeDesc` | 2 |
| A, K | `OIfaceIs` | 1 |
| A, and B or C | `OUn` `OField` `OVariant` `OSetGlobal` `OIndex` `OAppend` `ORefStore` `ORefField` `OMapHas` `OMapGet` `OMapDelete` `OMapNext` `OMapKeyAt` `OMapValAt` `OSliceRepeat` `OSliceTakeAt` `OBytesAppendStr` `OSliceGrow` | 18 |
| A, B, C | `OBin` `OBranch` `OSetField` `OSetIndex` `OSub` `OMapPut` `OBytesAppendFrom` | 7 |
| a list, and up to A, B, C, K, S | `ORec` `OSlice` `OMapLit` `OClosure` `OCallValue` `OIfaceMake` `ORet` `OFail` `OCall` `OCallClo` `OIfaceCall` `OExt` `OCCall` | 13 |
| all | | 67 |

Three ops carry a mark beside the words above: a checked `OConv` has B, K and S, `OSetIndex` may have K 1 (its receiver is unique), and `OSliceClone` may have K 1 (it consumes its source).

**The row is `Op` 1, `Form` 1, `D` 4, `A` 4, `B` 4, `C` 4, `Pos` 4: 22 bytes.**

- `A` and `B` alone hold 47 of the 67 ops. `C` holds seven more, and those seven are the arithmetic, the branch and the stores. A two-column row would send each of them to the pool, so a pass that renames operands would write the pool for them.
- The price of `C` is 4 bytes on every row. This decision counts ops, not the instructions of real programs. Reverse it by a count over the compiler's own MIR that shows fewer than one row in ten using `C`.
- `Form` makes the encoding total: it says which parts the row's record holds, so any `Ins` reads back, whatever its op. A reader does not need a table per op, and a new op needs no change here.
- A word is a `uint32`, as the repository's `dense-uint32-ids` rule asks of a compiler table. A field of `Ins` is written as the bits of its `int32`, so -1, "none", is 4294967295 and reads back as -1. A length, an offset and an index are below 2^31. A value outside `int32` is a defect of the checked conversion, never a cut value.

## Decision 2: constants, floats, texts, positions and the record

A row with `Form` 0 has no record. A row with a record has the record's first word in its `C` column. The record is one run of words in `Pool`, in this order, each part present when its bit of `Form` is set:

| Bit | Part | Words |
| ---: | --- | --- |
| none | `Ins.C`, always first | 1 |
| 1 | `K`, when it fits one word | 1 |
| 2 | `K`, when it does not (low word, high word) | 2 |
| 4 | `F`, its 64 bits (low word, high word) | 2 |
| 8 | `S`, an index into `Syms` | 1 |
| 16 | `Xs`: its length, then its locals | 1 + n |
| 32 | `EdgeA`, `EdgeB`, `Outs`: each its length, then its locals | 3 + n |

Bit 64 stands alone: the row has no record, `K` fits one word and lies in the `C` column, and `Ins.C` is -1. So a small integer constant, a type descriptor and an interface test spill nothing. A part that is zero or empty has no bit. `F` is absent when its bits are zero, so a negative zero and a NaN keep their bits.

- **S is an index into `FlatFunc.Syms`, a table of the function.** `Program.Strs` is refused for it: `Flat` takes a function and no program, functions are lowered and stored apart, and an index into a shared table would have to be rewritten when functions of two programs meet. `Syms` holds a text once per function.
- **`CodePos` becomes the column `Pos`,** an index plus one into `FlatFunc.Poses`; 0 is a row with no position of its own, which reads as the function's (`InsPos`). `Poses` holds a position once for a run of rows that share it. Line and column are not packed into the word: an inlined or generated row can name another file or declaration.
- **An inserted row takes the position of the row it is put ahead of**, and no edge arguments. At the end of the function it takes none.

### Edits

- *Append* writes the record at the pool's end.
- *Insert before a row* moves the later entries of each column by one. No record moves.
- *A shorter list* is written in place. *A longer list* gets a new record at the pool's end, and the old one is dead. A list never grows in place.
- *A copied row* gets its own record. Sharing a record that no pass would change is refused: nothing in the row would say so to the next pass.
- *Compact* writes the live records again in row order. A pass that writes a whole new function (`ToSSA`, `rc.Insert`) writes its records in row order anyway, so it compacts at no extra cost. A pass that edits in place compacts when the dead words outnumber the live ones.

One insertion costs the length of the function, so a pass with many insertions does not call `FlatInsertBefore` in a loop. It writes new columns in one sweep and keeps the pool, because a moved row's record stays valid. `rc.Insert` appends to a new list in one sweep today and keeps that shape.

## Decision 3: the lists beside the code

| List | Form | Why |
| --- | --- | --- |
| `LabelParams` | one pool, one offset table (`LabelPool`, `LabelAt`) | A list per label, written once by `ToSSA`. |
| `EdgeA`, `EdgeB` | one pool, one offset table: the row's record in `Pool`, found by `C` | Only a terminator has any. A second table would cost every row a word, and each insertion would have to move it. |
| `Outs` | the same record | Only a call with a mut argument has any. |
| `UnwindSites` | one pool, one offset table (`SitePool`, `SiteAt`), with `SiteBlock` and `SiteIns` | A list per call of a counted function, written once by `rc.Insert`. An insertion ahead of a site moves the site's index, as `compiler/nb2/sites/count.ergo` does. |

The signature, `Locals`, `MutArgs`, the borrow facts and `UnwindSlots` stay as they are: one list per function. They lie in `FlatFunc.Facts`, a `Func` whose lists of the table above, `Code` and `CodePos` are empty, so `LentParam` and `LentLocal` read them unchanged.

## Decision 4: one pass at a time

`Flat` makes rows from a `Func`, and `Thick` makes a `Func` from rows. A pass that is moved reads rows; the pass before or after it that is not moved yet sees a `Func` through one of the two. Each step is an ordinary landing: its output must equal the output before it. The two are a bridge and not an interface. The last implementor deletes `Thick`, `Flat`, `Ins` and `Func.Code`, and its two laws then compare the rows with a plain list the laws themselves keep.

| Order | Row | Makes true | Law |
| ---: | --- | --- | --- |
| 1 | NB2-MIR-FLAT-ROWS-READ-BACK-EVERY-OP | ReadsBack, InBounds; writes `Flat`, `Thick` and `FlatInsertBefore` | `AFunctionReadsBackFromItsRows` |
| 2 | NB2-EMIT-READS-ROWS | NoHeapPerInstruction in the emitter | `AFunctionReadsBackFromItsRows` stays green |
| 3 | NB2-RC-INSERTS-INTO-ROWS | OneOwnerPerRange, and positions under insertion | `AnInsertIntoRowsEqualsAnInsertIntoTheList` |
| 4 | NB2-INTERP-READS-ROWS | NoHeapPerInstruction in the interpreters | both stay green |
| 5 | NB2-FROMCHECK-WRITES-ROWS-AND-INS-IS-DELETED | NoHeapPerInstruction everywhere | both, against the laws' own list |

The first implementor may leave `FlatInsertBefore` to the third; the head lands with the one that turns the second law green. Each adds its mutants to `compiler/nb2/mir/testdata/mutants.json`. The oracle was tried with these, and each made a law false: the high word of a constant dropped; the code kept in `Facts`; `Outs` dropped; an inserted row without a position; an inserted row that names another row's record; an unwind site not moved. The mutants of rows 2 to 5 are theirs to name.

An implementor that claims speed gives the instruction count of the native compiler before and after.

## The language

This row needs none of the six language changes the owner asked for, and no new form: columns are slices of sized integers, which Ergo has. A limit on the work spent on one function would count its rows, and here that count is the length of `Op`, with no walk.

## Stored formats

No file holds MIR today. The function cache (`compiler/nb2/emit/funccache.ergo`) stores machine code, under a key hashed from the instruction's fields. The store of lowered functions will hold this form or `mir.Text`, and that spec's implementor decides which. If it holds this form, two properties matter: a function names no table outside itself for its texts and positions, and equal functions written in row order have equal words. Nothing else orders this row after that one.

## Prior art

- **Go** (1.27.4, `cmd/compile/internal/ssa/value.go:34-63`): the floor this must match. A `Value` keeps one 64-bit `AuxInt`, which also holds a float's bits, and room for three arguments inside the value (`argstorage [3]*Value`), so only a longer list takes a block. Decision 1 keeps the same three operands in the row. It differs in the long list, which goes to the function's pool, and in operands that are 4-byte indexes and not pointers.
- **Cranelift** (`cranelift/codegen/src/ir/instructions.rs`): `InstructionData` is held to 16 bytes by an assertion, and variable lists are `ValueList`s in one pool of the function (`dfg.value_lists`). Its lists carry a size class so that they can grow in place; here a list that grows moves, which costs dead words and needs no size class.
- **Zig** (0.14.0, `src/Air.zig`): a tag and 8 bytes of data per instruction, with everything longer in `extra: []const u32`, found by an index in the data. The record in `C` is this rule.
- **Carbon**'s 16-byte instruction is often quoted beside these. It was not read for this spec, and ir-layout.md does not decide it.
- **Ergo** (`compiler/perceus/cfg.ergo`): a graph in columns already, with `InstArgStart` and `InstArgLen` into `CallArgPool`. It spends 8 bytes per instruction on ranges that most instructions leave empty; one `Form` byte and a shared `C` replace them.
- **Gleam** (`ef7d751`, `compiler-core/src/ast/typed.rs`): lowers from a tree of boxed expressions, and a call owns a `Vec` of arguments. It has no instruction level.
- **ReScript** (`6877e4e`, `compiler/typing/lambda.ml`): its lambda IR is a tree with argument lists on the host's heap. Its optimizations rewrite the tree.
- **Elixir** (`ae54390`, `lib/elixir/src/elixir_erl_compiler.erl`): hands Erlang's abstract forms to `compile:noenv_forms`. The instruction level and its optimizations are Erlang's.

The last three rely on a host compiler for register code, so they give no layout to copy. Go, Cranelift and Zig do.
