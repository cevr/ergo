# Native capability call: the cost of `Counter.Next` against the Go route (NB-4 r5)

Owner q311: on the native route, slower is a bug. This receipt is the
before and after of one capability call in a loop, the method that found
where the instructions went, and the guard that holds the result.

## The benchmark

`spin` calls the capability `Counter.Next` once per iteration under one
provider, `Adder`, given by `with context` in `run`. b1 runs a million
iterations and b2 two million (the programs differ only in the count):

```
func spin(n int) int needs Counter {
	let mut acc = 0
	for i in 0..n {
		acc = Counter.Next(acc) + i % 2
	}
	acc
}
```

Both routes build from the same `ergoir.json` (route B). The native binary
comes from `nativeagree ir` plus `link`. The Go binary is `ergo build`'s.
The count is `perf stat -r 5 -e instructions:u` on the workbox (user mode,
5 runs, the mean). It counts instructions and never times them.

| Binary | Before (r4) | After (r5) | Go route | Per iteration before / after / Go |
| --- | ---: | ---: | ---: | ---: |
| b1 | 99,000,855 | 41,000,895 | 47,853,051 | 99 / 41 / 47.9 |
| b2 | 198,000,862 | 82,000,899 | 94,844,481 | 99 / 41 / 47.4 |

The fixed cost is about 900 instructions for start, exit and the
allocator. The rest scales with the iterations.

## Where the 52 went

`perf record -e instructions:u` put 87.5% of b1 in `main.spin`, and 6.25%
each in `ergo_rc_drop` and `main`. `objdump` of the loop showed three calls
per iteration:

1. `rt.Task.Check`, the task's poll, called twice. The Go route's IR calls
   `env.task.Check()` twice too, but Go inlines it: one task runs and the
   poll does nothing. On the native route its body is a lone `Return`, and
   each call still paid a call, a frame and a return.
2. `ergo__opsAdderAsCounter.Next`, the provider's adapter (the known
   provider, found by `Dispatched`). It forwards to `Adder.Next`, which is
   a field load and an add.
3. A slot-to-slot `Convert` after nearly every op, and the `i % 2` divide
   with its zero-divisor and -1 checks, though the divisor is the constant 2.

## The method: what the IR already says

- **Inline** (`compiler/nativelower/inline.ergo`, `Inlined`). A call of a
  package function of at most 16 ops, with no branch, no stored address
  and no written parameter, is replaced by its ops. Calls inside the
  callee inline first. An empty callee that returns nothing, the poll,
  leaves nothing. This is the Go route's own rule: gc inlines the same
  leaves. The known-provider fact makes the adapter's `Call` direct, so it
  inlines.
- **A known divisor** (`emitDivRem`). A divisor slot that one `Const`
  defines and nothing else writes (`constSlots`), and that is neither 0
  nor -1, needs neither the defect call nor the overflow branch.
- **Coalesce** (`compiler/nativelower/coalesce.ergo`, `Coalesced`). A
  copy of a temporary that one op of the same straight run defines and
  only the copy reads becomes that op writing the copy's destination.

After these, the loop holds no call (`objdump`: the three calls left in
`main.spin` lie outside the loop: the entry's drop and dup and the divide
defect's cold call). The agreement oracle (`TestNativeAgreesWithGoRoute`,
178 subtests) still agrees with the Go route.

## The guard

`capability-call-cost`, a subtest of `TestNativeAgreesWithGoRoute`
(`internal/selfhostcheck/native_agree_test.go`), builds the benchmark
small and reads `nativeagree ops`: the ops `LowerProgram` emits code for,
after dispatch, inlining and coalescing. It fails if `spin` holds any
`Call`, `CallIface` or `CallClosure`. It counts ops and never times. Its
mutants, `nativelower-inline-none` and `nativelower-poll-kept`, are in
`compiler/nativelower/testdata/mutants.json` and are not yet judged.

## Rerun

Write the program above to a directory, run `bin/ergo build -work -o
DIR/b1.go.bin DIR`, and keep the `ergoir.json` from the `WORK=` directory.
Then run `nativeagree ir -o DIR b1=ergoir.json` and `nativeagree link`
(`compiler/cmd/nativeagree`). Count both binaries with
`perf stat -r 5 -e instructions:u`.
