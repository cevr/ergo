# WASM route speed receipt: wasmlower's module against Go's wasip1 module

NB-6B-WASM-LOWER round 3, measured once on 2026-11-29 on the exe workbox
(16 cores, load average about 20 from other lanes; Node v24.11.1, Bun
1.4.4, go1.27.4). Each cell is the mean of five runs of user-mode
instructions of the engine process (`perf stat -e instructions:u`, every
thread of it, the engine's JIT compiling included), with the five wall
times beside it as the spread. Wall time is shown, never compared alone:
the host was loaded.

## Workloads

Each is one Ergo file built with `wasmbuild` (compiler/cmd/wasmbuild)
twice: `-dispatch`, round 2's single loop with a `br_table` dispatch
(kept as the stackifier's reference lowering, Options.Dispatch), and the
default, round 3's structured control (block/loop/br). The Go program is
the same algorithm, built with `GOOS=wasip1 GOARCH=wasm go build`, with
no inlining pragma. Every run of the three exits with the same status
(loops 64, shapes 81).

- loops: agree's `control` kind's loop, `n = argc * 100000000`: a
  while loop with an if/else and a shift, then a range loop with a
  `continue`.
- shapes: records and unions, `argc * 40000000` iterations of
  `mk` (a record), `pick` (a three-variant union) and `area` (an
  exhaustive match).

Rerun: the sources and `bench.sh` were in /tmp/opencode/wasm-lower/measure;
`wasi.cjs` runs a module under `node:wasi` (Bun's WASI on Bun).

## Cells

| engine | workload | dispatch (round 2) | structured (round 3) | Go wasip1 |
|---|---|---|---|---|
| Node | loops | 16.805G (2.40 2.17 2.87 2.43 2.27 s) | 8.489G (0.80 0.76 0.92 0.88 0.81 s) | 10.153G (1.25 1.22 1.04 1.23 1.34 s) |
| Node | shapes | 10.524G (1.08 1.04 1.20 1.12 1.01 s) | 7.574G (0.87 0.86 0.85 1.06 0.95 s) | 7.481G (0.74 0.92 0.87 0.91 0.87 s) |
| Bun | loops | 5.869G (0.72 0.89 0.85 0.87 0.93 s) | 1.880G (0.29 0.30 0.32 0.29 0.25 s) | 4.569G (0.74 0.53 0.64 0.78 0.71 s) |
| Bun | shapes | 5.094G (0.64 0.46 0.53 0.59 0.75 s) | 2.628G (0.26 0.28 0.31 0.30 0.32 s) | 3.683G (0.43 0.34 0.42 0.45 0.38 s) |

## Reading

- The stackifier halves the instructions of loops on Node (16.8G to 8.5G)
  and takes them to a third on Bun; shapes fall by 28% on Node and 48% on
  Bun.
- Structured beats Go in three cells: loops on Node by 16%, on Bun by
  59%; shapes on Bun by 29%.
- Shapes on Node is 1.2% above Go (7.574G against 7.481G; the wall
  medians are equal, 0.87 s). That is the one cell slower than Go, and it
  is a defect. Its cause, inferred and not measured: `nativelower` moves
  a record or union into a named slot through the slot's address (an
  AddrOf, then a Store), so Main's `p` and `s` sit in a shadow-stack frame
  and every iteration stores and reloads them, where Go keeps them in
  registers. The module does set the stack pointer (`global.set` of `sp`)
  in its framed functions. The unit that removes it: NB-6B-WASM-LOWER,
  keeping in locals every slot whose address goes no further than the
  loads and stores through it. That rule gets one home in
  compiler/nativeplan for every slot type (the native-lower lane's
  export, asked for on 2026-11-29), and both targets read it. The cell
  stays an open defect until it is measured again on that export.
