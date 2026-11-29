# wasmhello

Tag: `default`. The first program of the WASM backend (native backend unit NB-6, round 1 of `compiler/wasmlower`): a greeting and four integer functions, each a `count` or `while` loop, the subset its first round took from `compiler/ir` to a WASM32 module.

- `numbers/numbers.ergo`: `Fib` (a count loop), `Gcd` (a while loop over `int32` remainders), `Collatz` (a while loop over `uint64` with an if/else), `Sum35` (a count loop with `break`, `continue` and `||`), with their laws.
- `cmd/wasmhello` prints the greeting and one result of each.

Since round 2 `compiler/wasmlower` lowers what `compiler/nativelower` lowers, its checked packages, and its engine law (`WasmRun.SeededProgramsAgreeOnBunAndNode`, in `exec_test.ergo`) runs `compiler/nativelower/agree`'s seeded programs on Bun and Node against `compiler/eval`, under a step limit that ends a run past it with `OverSteps`. Since round 3 a function's jumps lower to WebAssembly's structured `block`, `loop` and `br`; `wasmbuild -dispatch` keeps round 2's dispatch loop, the reference. `compiler/cmd/wasmbuild -o OUT.wasm FILE.ergo` builds a file with a `func Main(argc int) int` or `string` entry, such as `examples/native-hello/hello/hello.ergo`, to a module any WASI preview 1 host runs.
