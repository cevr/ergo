# Optimizer floor: register allocation on the native route (NB-6C r1)

Owner goal (2026-11-29): match Go as the floor, then go under it. This receipt is the first pass of `compiler/ssaopt`: slots live in registers. It records what that pass alone does to instruction counts, and why. The counts use `perf stat -e instructions:u` (user mode) on the workbox, amd64. They count instructions and never time them.

## The pass

`compiler/ssaopt.Allocate` is a linear scan over a function's slots (Poletto and Sarkar 1999):

- **Liveness:** a slot's interval is the hull of the ops it is live into, out of or written at, by backward dataflow over the jumps. Bitset rows, one word per 64 slots.
- **Spill choice:** the cheapest slot to spill goes to memory, whole: reads and writes weighted 8^loop depth, then the latest end. An op on a path out of a loop (a return in its body) is not counted in the loop.
- **Pool:** amd64 r10, r11, r8, r9, rsi, rdi. These are the caller-saved registers that no op form uses as scratch. rax, rcx and rdx stay the forms' scratch.
- **What stays in memory:**
  - a slot live into, out of or written at an op that calls. This round keeps no callee-saved registers, as in Go's ABIInternal, so the frame rules (`.eh_frame`) are unchanged;
  - a slot whose address is taken;
  - a slot that a reference-count op names;
  - a slot wider than three words (a slice is three: pointer, length, capacity).
- **Parameters:** a parameter takes its arrival register when the pool holds it. The entry's moves go through `ssaopt.Sequence`, a parallel move with cycles broken through rax.

Laws: `AllocationRespectsInterference` checks against `nativeobj.LiveAfter`, the independent dataflow. The others are `LoopValuesKeepRegisters`, `SpillsWhatThePoolCannotHold` and `SequenceIsParallel`. In compiler/nativelower: `AllocatorKeepsEveryOutput` (the seeded corpus behaves the same with the allocator on and off, and its code differs), `SpilledSlotsAgreeWithEval` (8 to 14 live values in a loop, six registers), and the whole oracle corpus `TestNativeAgreesWithGoRoute`, 250 programs including generic, green with the allocator on.

## Numbers (nb-6c-regalloc 67de13b52, which carries main ecc829733 with the lowering's borrowed parameters; allocator off = an empty pool, the test-only build mode)

| Program | Native, off | Native, on | Go route | on / Go |
| --- | ---: | ---: | ---: | ---: |
| genb (generic Pair, Option; 10^6 rounds) | 307,890,177 | 303,889,837 | 59,041,394 | 5.15 |
| genm (its monomorphised twin) | 307,889,856 | 303,889,831 | 59,093,382 | 5.14 |
| capability call (`Counter.Next`, 10^6 iterations) | 41,000,904 | 41,000,938 | 47,708,411 | 0.86 |
| the five sample functions, 1,000 rounds | 619,383 | 614,382 | 862,785 | 0.71 |

The native counts repeat to within a few instructions. The Go route's move by a few percent from run to run (its runtime's threads): the five functions measured 862,785 to 947,537 over the runs of this receipt. Before main's borrowed parameters (0862a51b2) genb was 377,889,899 off and 374,890,029 on.

Static instructions of the five sample functions, as Ergo source, amd64, the frame included (off / on / Go): add 18 / 14 / 2, sumTo 37 / 36 / 9, max2 23 / 20 / 5, mix 38 / 33 / 5, divmod 43 / 38 / 17.

**Why the allocator alone moves the counts by under 1%.** Every op form still copies its operands into rax and rcx and its result out of rax. A slot in a register turns a frame load into a register move, which is one instruction either way. Most loads are gone: pick's loop reads `i`, `x`, the counter's bound and the slice's pointer and length from registers. Of the loop's values only `k` is spilled, because six registers are fewer than the values live in the loop. The instructions stay until the forms read registers in place. That work is the op lowering's (NB-4); the forms, with what each saves on these programs, are listed in the unit's for-nb4.md: rows 1 to 5 save ~14 of pick's 23 instructions per iteration, ~61 M on genb. Profile of genb with the allocator on: main.pick 76.1%, main.main_1 23.5% (the RC calls are gone with borrowed parameters). Further named passes:

- strength reduction of constant divisors (`x % 2`, still `cqto; idiv`);
- Option returned in registers rather than by sret;
- NB-6C r2: interval splitting around calls (main_1 calls twice a round, so every value it keeps lives in memory), callee-saved registers with their frame rules, and a larger pool once the forms stop using rax, rcx and rdx as scratch;
- bounds-check elimination of range loops.

arm64: the allocator is target-neutral (it takes the pool as register numbers), but no arm64 lowering calls it yet, so the arm64 sample functions are not measured here. Their amd64 twins are above.

## Compile cost

Measured at d56680c32, before the three-word change, which adds no pass. `nativeagree corpus` (the native oracle corpus, lowered and written): 2,419,038,301 instructions with the allocator and 2,397,330,869 without (+0.9%). `nativeagree ir` of genb (five functions): 30,805,116 against 29,879,536 (+0.93 M, about 0.19 M a function). Both fit the budget: cold build at most 3,000 M, one-function edit at most 3 M.

## Round 2 (NB-6C r2)

Measured at fd309cec5, merged with main 0a43b7f2f. Counts are `perf stat -e instructions:u` on the workbox (amd64).

| Program | r1 | r2 | Go |
| --- | ---: | ---: | ---: |
| genb | 303,889,837 | 105,112,088 | 59,159,501 |
| genm | 303,889,831 | 105,112,093 | 59,053,870 |
| Capability call | 41,000,938 | 18,000,959 | 47,734,021 |
| Five sample functions, 1,000 rounds | 614,382 | 202,160 | 887,209 |

Static instruction counts of the five sample functions, counted within each symbol's size:

| Function | r2 | Go |
| --- | ---: | ---: |
| add | 4 | 2 |
| sumTo | 14 | 9 |
| max2 | 6 | 5 |
| mix | 14 | 5 |
| divmod | 32 | 17 |

What changed in round 2:

- Op forms read and write registers in place. Constants are immediates, and an address that one AddrOf defines is rematerialized as a lea.
- Branches are inverted to fall through.
- Values stay in registers across calls:
  - callee-saved registers, with their frame rules;
  - interval splitting: a value split around a call is stored to a frame home at every write and reloaded after each call it lives across.
- Results come back in up to 5 registers (RAX, RDX, RCX, RSI, RDI), and arguments of any kind go in registers. The internal convention is in compiler/nativeabi/internal.ergo; the C ABI stays for extern calls.
- Promotion turns non-counted memory slots into registers.
- Word copies are one parallel move.
- A leaf function has no frame.
- Division and remainder by a power of two use shifts, and `x % 2^k == 0` is a bit test.
- A length read is an alias of the slice's word 1.
- Bounds-check elimination: the bounds check is dropped for a counter that starts at 0 or more, counts up by one, and is guarded by the indexed slice's own length (bce.ergo).

genb's remaining 105.1 M, from the executed paths of the r2 code: the loop's own work (index, `%9`, compare, adds) takes 48.8 M. Go's whole loop takes 59.0 M. The rest is overhead:

| Cause | Instructions | Owner |
| --- | ---: | --- |
| Arguments and parameter copies | 13.0 M | inlining |
| Call frames of pick and lookupFlat | 9.0 M | inlining |
| Register moves and dead zero stores around pick's Option return | 18.0 M | the allocator's move coalescing; the dead stores go with inlining |
| lookupFlat's failure through an out-parameter | 11.3 M | the lowering's out-parameter form |
| Loop rotation | 3.7 M | |
| The bounds check lookup keeps for a parameter index | 1.3 M | Go keeps it too |

Compile cost:

| Build | Instructions | Budget |
| --- | ---: | --- |
| `nativeagree corpus` | 2,674 M | 3,000 M cold |
| `nativeagree ir` of genb | 1.05 M | 3 M per one-function edit |
