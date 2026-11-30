# WASM route speed receipt: wasmlower's module against Go's wasip1 module

NB-6B-WASM-LOWER round 3 (round 5 at the end), measured on 2026-11-29 on the exe workbox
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
- In round 3, shapes on Node was 1.2% above Go (7.574G against 7.481G;
  both wall medians 0.87 s). That made it the one cell slower than Go, a
  defect. Its cause: `nativelower` moves a record or union into a named
  slot through the slot's address (an AddrOf, then a Store), so Main's
  `p` and `s` sat in a shadow-stack frame, and every iteration stored and
  reloaded them. Go keeps them in registers. Round 5 closes the defect
  (next section).

## Round 5: slots in locals (closes the shapes-on-Node defect)

Measured on 2026-11-29, same host, same method, load higher than in
round 3. wasmlower now keeps a slot in WASM locals unless
compiler/nativeplan's FrameSlots names it, that is, unless its address
goes further than the loads and stores through it. The loads and stores
through such an address become the slot's own local reads and writes.
The round-3 module (s4) and the round-5 module (s5) are both built from
the same shapes source by `wasmbuild`; `bench5.sh` sits beside
`bench.sh`.

| engine | workload | structured, round 4 (frame) | structured, round 5 (locals) | Go wasip1 |
|---|---|---|---|---|
| Node | shapes | 7.574G | 5.457G (1.12 0.83 0.68 1.56 1.51 s) | 7.481G (1.66 0.99 1.02 1.37 0.88 s) |
| Bun | shapes | 2.657G | 1.438G (0.36 0.44 0.26 0.35 0.24 s) | 3.704G (0.73 0.57 0.45 0.51 0.51 s) |

- Shapes on Node is now 27% under Go (5.457G against 7.481G), and on Bun
  61% under (1.438G against 3.704G). The module shrinks from 1299 to
  1049 bytes.
- Every cell of this receipt is now at or under Go.
- Oracle corpus (the 123 structured modules of
  SeededProgramsAgreeOnBunAndNode, counted by a decoder of the code
  section, before the frame seeds were added): 158703 bytes to 143719
  (-9.4%), 58648 instructions to 51707 (-11.8%), 5154 memory loads and
  stores to 2922 (-43%).
