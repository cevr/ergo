# benchmarks/stores

Hand Go controls of the stores examples, and the receipts that compare them (wf10 STORES, EX5). Each folder is a Go main package with only the standard library. It has the same command line and prints the same output as its Ergo program:

| folder | program | workload (`examples/<program>/workload`) | one unit |
| --- | --- | --- | --- |
| `coord/` | `examples/coord` | `coord bench N` | a turn: acquire the lease, credit 1 under its fence, release |
| `credits/` | `examples/credits` | `credits bench N` | an apply under a new key: a grant, a spend or a transfer |
| `outbox/` | `examples/outbox` | `outbox bench N` | a change: a new outbox and sink, one commit with three entries, one delivery pass |

A control is written as a Go programmer writes the contract by hand: a `sync.Mutex` over maps and slices that it writes in place. It keeps the program's rules and its output, and its own data shapes. `scripts/opcount -control` builds it from the folder's non-test files as a module of its own, and refuses the comparison unless both sides print the same thing.

**Drift test.** `TestControlAgrees` in each folder runs the control in process on every case of its program (`examples/<program>/cases`, the `bench` case included) and compares it with the goldens. The examples runner holds the Ergo program to the same goldens, so neither side can change its output without the other. `testdata/mutants.json` holds one mutant per control.

## Receipts

Method (plan §8, LAWFFI §4): `scripts/opcount -control -rounds 3`. It counts user instructions per unit as the slope between the workload's two sizes (`perf` `instructions:u`), with `GOMAXPROCS=1`, alternating the sides. Allocations come from the runtime's counters. These runs used `scripts/opcount` built from wf10 OPCOUNT-IR 155b65338. The opcount on this branch builds the `-work` module, which no longer builds once the program has IR bodies (`missing function body`). The programs were built by this branch's `bin/ergo` at 33087cbd1, with load 15 to 18. The receipts are bench.v1 files in the run directory (`stores/EX/receipts/{coord,credits,outbox}.json`).

| program, unit | instructions, Ergo / control | the same, `GOGC=off` | allocations | bytes |
| --- | --- | --- | --- | --- |
| coord, turn | 4,908 / 1,513 = **3.24** | 4,661 / 1,513 = 3.08 | 6 / 0 | 440 / 0 |
| credits, apply | 2,881 / 3,926 = **0.82** | 2,646 / 2,248 = 1.18 | 2.01 / 2.01 | 304 / 398 |
| outbox, change | 22,361 / 21,172 = **1.05** | 19,978 / 13,869 = 1.44 | 34 / 28 | 3,966 / 3,438 |

What the numbers say:

- **coord misses its target** ("no more instructions, no more allocations"). The control allocates nothing per turn. The Ergo turn makes 6 allocations, and its instructions are 3.1 times the control's with the collector off, so most of the gap is not the collector. All 6 allocations are union boxes, two per lease operation, measured with an allocation profile at `MemProfileRate=1`:
  - the prelude's `Decision` (`Emit`), which is generic;
  - the `Lease` machine's state (`Taken` on acquire, `Free` on release), since a machine's state is never flat;
  - the provider's `stepped` result, a union carried through `sync.Modify`'s function literal that is over the 32-byte register bound (types.md, Types 6).

  Of the instructions, 60% are the lowered code (matches over these interface unions and 64-byte `Grant` copies) and 13% are allocation. 9% is `RefModifyOwned`'s frame, three per turn, and 7% is a context clock read per operation, where the control passes one `now`.
- **credits** allocates as much as the control, and fewer bytes. With the collector on, Ergo runs fewer instructions than the control, because its runtime collects less often (1 cycle to the control's 9 over the run). With the collector off, it runs 18% more instructions.
- **outbox** makes 6 more allocations per change (34 to 28) and 528 more bytes. With the collector off, it runs 44% more instructions. Five of the six extra allocations are whole-state copies. `Due` reads the book with `Ref.Get`, and that leaves the cell shared, so the next `Settle`'s `sync.Modify` clones the book: its `Docs` map on each of the three settles and its `Entries` once. The sink's plan map is cloned the same way. The sixth comes from the per-change `with context`: it boxes two operation adapters, and the sink keeps a third `Ref` that the control does not. The extra instructions are the lowered code and seven `Modify` frames per change. The backoff (`schedule.Decide`, `math.Pow`) never runs here, because no send fails.
- **Peak memory.** The Ergo side's peak resident set is about 68 MB higher on every workload, also on coord, which keeps almost nothing. It runs fewer GC cycles. That is the Ergo runtime's collector setting, not the program's data [inferred from the cycle counts].

## Found while building the workloads

- **A provider that reads its state after taking a field copies the whole state.** credits' memory `apply` bound `let mut accounts = l.Accounts`, then read `l.Applied` and `l.Seq`, and returned `l` on a refusal. The lowering cloned both maps on every `Apply` (`maps.Clone` in the lowered Go). The cost per apply then grew with the ledger: 40,000 applies took 33 s, and 1.6 s for 10,000. Taking every field over once at the top (`let mut accounts = l.Accounts`, `let mut keys = l.Applied`, `let seq = l.Seq`) and never reading `l` again makes the parameter owned (types.md, Values 2). The same run then takes 0.04 s. The examples' providers (`coord`, `credits`, `outbox`) now use this form. The first form is the natural one to write, so this gap goes to IR2.
- **`time.Manual.Advance` allocates about 1.5 KB per call and keeps about 450 B.** `coord bench 40000` with a 1 ms `Advance` per turn allocated 61 MB and kept 18 MB live after a collection. Without `Advance` it never collected [measured, GODEBUG=gctrace=1]. The bench therefore runs at one instant, since a released lease is free at once. The gap goes to the time module's owner.
