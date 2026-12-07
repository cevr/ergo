# wasmhello

Tag: `default`. An ordinary Ergo program: a greeting and four integer functions, each a `count` or `while` loop, with their laws.

- `numbers/numbers.ergo`: `Fib` (a count loop), `Gcd` (a while loop over `int32` remainders), `Collatz` (a while loop over `uint64` with an if/else), `Sum35` (a count loop with `break`, `continue` and `||`), with their laws.
- `cmd/wasmhello` prints the greeting and one result of each.

wasm has no build until the direct backend's emitter lands (W-NB2-EMIT-WASM-FIRST-STEP)
