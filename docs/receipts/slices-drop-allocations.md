# slices.Drop: one allocation a call in a native image

`slices.Drop(xs, n)` is `xs.Slice(n, xs.Len()).Clone()`. A native image made
two blocks for it, the Go route one. The clone now keeps the sub-slice's
block when nothing else holds it. `std/slices/slices.ergo` is not changed.

allocations a call at the base, native: 2
allocations a call, Go route: 1
the two sites: `ergo_slice_sub` (`compiler/nativert/ergo_desc.c:472`, for `xs.Slice`) and `emitCloneSlice` (`compiler/nb2/emit/seq.ergo`, for `.Clone()`), 1,000 blocks of 112 bytes each in 1,000 calls
allocations a call at the head, native: 1

The count is `AllocsPerRun` over 1,000 calls of `slices.Drop(xs, 4)` with 16
ints, minus the same loop with no call (0). A `[]string` gives the same
numbers. The sites are from a ptrace profile of the base image, which
accounts for all 2,000 blocks. The base is 98c58ea3de.

## The change

`rc.Insert` marks a slice clone `K = 1` and leaves out the drop after it when
the operand is an owned local that is dead after the clone. An operand that
is lent, borrowed, a mut parameter, pinned or live on any later path keeps
`K = 0`. For `K = 1` the emitted code tests at run time that the slice is not
empty, that its block is unique and that the block holds exactly the kept
bytes. If all three hold it keeps the block. If not, it copies and drops the
source, as before.

## The other sites

Five sites write `Clone(Slice(…))`: `slices.Chunks`, `slices.Windows`, two in
`jobs.compact` and one in the metrics example's `series` window. They did not
fall. They call the functions `slices.Slice` and `slices.Clone`, not the
methods, and the image holds both as functions of their own. The clone is
then in `slices.Clone`, whose parameter is lent by the caller, so it must stay
`K = 0`. They would need those one-line functions inlined before `rc.Insert`.

| Program | Allocations, base | Allocations, head |
| --- | ---: | ---: |
| `slices.Drop`, 1,000 calls | 2,000 | 1,000 |
| `slices.Chunks(xs, 4)`, 1,000 calls | 10,000 | 10,000 |
| `slices.Windows(xs, 4)`, 1,000 calls | 30,000 | 30,000 |
| jobs, 100 rounds | 9,400 | 9,400 |
| metrics window, 100 rounds | 1,600 | 1,600 |

Instructions are `perf stat -e instructions:u` with `GOMAXPROCS=1`, the middle
of 3 runs of the whole program:

| Program | Base | Head |
| --- | ---: | ---: |
| `slices.Drop`, 100,000 calls | 64,605,479 | 39,705,471 |
| `slices.Chunks`, 20,000 calls | 80,465,328 | 80,465,331 |
| `slices.Windows`, 10,000 calls | 122,085,659 | 122,085,655 |
| jobs, 500 rounds | 211,493,329 | 211,493,331 |
| metrics window, 2,000 rounds | 200,624,979 | 200,624,976 |

## Prior art

Koka's Perceus proves where a cell is owned and dead, and tests at run time that it is unique before it reuses it.
Roc updates a list in place when a run-time test finds its count is one. Ergo proves ownership and tests uniqueness and size.

## The guards

The law `InsertMarksOwnedDeadSliceCloneOnly` (`compiler/nb2/rc`) holds the
marking, and the test `EmitSliceCloneOwnedReuseAndGuards`
(`compiler/nb2/emit`) the emitted code.
