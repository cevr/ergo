# Receipt: what stopping on integer overflow costs a native program

NB2-EMIT-THE-COST-OF-A-CHECKED-ADD-IS-A-RECEIPT, 2026-12-28. Ergo's `+`, `-` and `*` wrap ([types](../spec/types.md)). This receipt counts what the native route would pay if they stopped instead. It changes no default, and the tree holds no switch: the checked emitter was a scratch edit at e8bbe7119e. The 2026-10-27 measure (2.2 to 2.5 times on a tight `int64` sum, [numeric arithmetic](../research/numeric-arithmetic.md)) was time on the Go route; the ratios here are instructions on the native route, so the two do not compare directly.

accounting sum, instructions, wrapped and checked: 235357330 252149921
programs counted: 3
largest ratio of the three programs: 1.024

## The numbers

Each cell is the median of three runs of `instructions:u` (user mode, perf 7.0.14, GOMAXPROCS=1, Ryzen 9 7950X3D, kernel 7.0.0-48). Wrapped and checked printed the same output for every program.

| program | wrapped | checked | ratio |
| --- | ---: | ---: | ---: |
| accounting sum (the kernel, not one of the three) | 235,357,330 | 252,149,921 | 1.071 |
| `examples/stackvm`: `stackvm bench 3000000` | 7,755,256,929 | 7,944,258,262 | 1.024 |
| `examples/jsonparse`: `jsonparse check` of a 424,041-byte document (`jsonparse gen -seed 1 -n 2000`) | 178,342,033 | 179,002,183 | 1.004 |
| `checkdump -program std ./strings` | 8,890,354,956 | 8,920,000,675 | 1.003 |

The third program is `compiler/cmd/checkdump -program std ./strings`: the checker packages of ergo-self, without what ergo-self links and checkdump does not, such as the evaluator and the native backend (`nb2` and its packages, `objfmt`, `nativert`), `lint`, `format`, `fix`, `build`, `gen`, `hygiene` and `obs`.

The sum is 4,096 rounds over 1,024 items of `total = total + (qty*price - discount)`, on inputs that never overflow. Its extra 16,792,591 instructions are four per item: one jump each for the multiply, the subtract, the add and the loop's counter.

## What was checked

- Signed `+`, `-` and `*`: `jo` to one cold trap a function, which panics with "integer overflow". A probe adding 1 to the largest `int` stopped with exit 2.
- Unsigned `+`, `-` and `*`: a jump on carry to the next instruction, so the branch is counted but nothing stops. Hashes wrap unsigned words on purpose.

## What the numbers do not say

- **Time.** Only instructions were counted. A jump that is never taken still uses decode and branch resources.
- **A tighter loop.** The wrapped sum runs about 56 instructions an item, because today's emitter reloads operands from the frame. The four jumps would be a larger share of better code, so 1.071 can rise as the emitter improves.
- **Narrow integers.** The check reads the flags of the emitter's own add. No probe ran at `int8`, `int16` or `int32`, and a real check there may need more instructions.
- **arm64.** Not measured.

## Left

- ergo-self's own check of one package, wrapped and checked: not counted. The checked ergo-self's native build stopped at the 120-minute bound on the shared host with no binary, after about 40 hours queued. The wrapped one had taken 59 minutes on a host that is gone. The cause is not known.
