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
  - a slot wider than two words.
- **Parameters:** a parameter takes its arrival register when the pool holds it. The entry's moves go through `ssaopt.Sequence`, a parallel move with cycles broken through rax.

Laws: `AllocationRespectsInterference` checks against `nativeobj.LiveAfter`, the independent dataflow. The others are `LoopValuesKeepRegisters`, `SpillsWhatThePoolCannotHold` and `SequenceIsParallel`. In compiler/nativelower: `AllocatorKeepsEveryOutput` (the seeded corpus behaves the same with the allocator on and off, and its code differs), `SpilledSlotsAgreeWithEval` (8 to 14 live values in a loop, six registers), and the whole oracle corpus `TestNativeAgreesWithGoRoute`, 250 programs including generic, green with the allocator on.

## Numbers (nb-6c-regalloc 0862a51b2; allocator off = an empty pool, the test-only build mode)

| Program | Native, off | Native, on | Go route | on / Go |
| --- | ---: | ---: | ---: | ---: |
| genb (generic Pair, Option; 10^6 rounds) | 377,889,899 | 374,890,029 | 59,154,321 | 6.34 |
| genm (its monomorphised twin) | 377,889,923 | 374,889,876 | 59,131,359 | 6.34 |
| capability call (`Counter.Next`, 10^6 iterations) | 41,000,981 | 41,000,905 | 47,860,723 | 0.86 |
| the five sample functions, 1,000 rounds | 619,377 | 614,367 | 992,308 | 0.62 |

Static instructions of the five sample functions, as Ergo source, amd64, the frame included (off / on / Go): add 18 / 14 / 2, sumTo 37 / 36 / 9, max2 23 / 20 / 5, mix 38 / 33 / 5, divmod 43 / 38 / 17.

**Why the allocator alone moves the counts by under 1%.** Every op form still copies its operands into rax and rcx and its result out of rax. A slot in a register turns a frame load into a register move, which is one instruction either way. The loads are gone: pick's loop reads `i`, `k`, `len` and `x` from registers. The instructions stay until the forms read registers in place. That work is the op lowering's (NB-4); the forms, with what each saves on these programs, are listed in the unit's for-nb4.md: rows 1 to 5 save ~14 of pick's 23 instructions per iteration, ~61 M on genb. Further named passes, with their profile shares:

- borrowed parameters (ergo_rc_drop is 18.6% of genb);
- strength reduction of constant divisors (`x % 2`);
- Option returned in registers rather than by sret;
- NB-6C r2: interval splitting around calls and callee-saved registers (main_1, 25.8%, calls twice a round, so every value it keeps lives in memory);
- bounds-check elimination of range loops.

arm64: the allocator is target-neutral (it takes the pool as register numbers), but no arm64 lowering calls it yet, so the arm64 sample functions are not measured here. Their amd64 twins are above.

## Compile cost

`nativeagree corpus` (the native oracle corpus, lowered and written): 2,387,667,197 instructions with the allocator and 2,357,701,814 without (+1.3%). `nativeagree ir` of genb (five functions): 32,514,276 against 31,597,095 (+0.92 M, about 0.18 M a function). Both fit the budget: cold build at most 3,000 M, one-function edit at most 3 M.
