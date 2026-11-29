# Native Bodies of Go-Bound Externs

Status: **round 2 implemented** (STD-EXTERNS-NATIVE, 2026-11-29). Round 1 covered the pure memory and strings group. Round 2 adds:

- the runtime's primitives in `compiler/nativert/ergo_std.c`, with their laws in `ergo_std_test.c`;
- math's elementary functions;
- rpc's `TagOf`;
- the copies and the writer pool as Ergo bodies.

The rows are in the shape `compiler/nativert.ParseRows` reads (native-lower, 1055150142). The native route refuses an Ergo row by name until it links Ergo functions for externs.

std declares 4,995 `extern go` functions, 4,659 of them in `std/gostd`. The 162 surveyed mains reach 578 of them: 363 through examples and 215 through the compiler's commands. The native route linked only what its runtime table held, which was one function (`IOPrint`). 1,519 example functions failed first on a missing extern (native-lower survey, ledger P, b4a1ccf4c). This page sets the rule that gives each Go-bound extern a native body, and records how the rounds applied it.

## The rule

For each extern, the first form that fits is used:

- **(a) Ergo over existing std.** The body is ordinary Ergo. It uses std and the prelude's operations, and it has no extern of its own. Both routes can compile it.
  - When the Go route runs it at no more instructions than the Go binding ([Cost](#cost)), the binding is removed. The function is then plain Ergo on both routes, with no row.
  - While the Go route would be slower (Go's assembly kernels, CLMUL CRC, intrinsics), the Go binding stays for the Go route only, and a row sends the native route to the Ergo body. Stage 0 deletes the binding (`NB-7`).
- **(b) Ergo over a runtime primitive.** Some operations can only be the machine's own work: memory, a bit cast, one instruction. For these, the native runtime provides a primitive, and the body above it is Ergo. The set stays small, and every primitive has a law (below).
- **(c) C in `compiler/nativert`.** C is used only where the kernel or the hardware forces it: system calls, the allocator, signals. No function in rounds 1 and 2 needed it beyond the primitives of (b).

**Why not port Go line by line.** A transcription carries Go's representation into Ergo: `unsafe` string headers, `internal/bytealg` assembly, `sync.Pool`, `*NumError` boxing, and the Go runtime's own panics. None of these exists on the native route, and copying them would bring back the Go dependency this backend removes.

Go's behaviour is still the contract. A law proves agreement against the binding on seeded inputs; copying the code proves nothing. So each body is written from the documented behaviour, using the algorithm a native lowering compiles well: byte loops over `Slice`, table lookups, a stable merge. Where the law needs exact agreement, the body follows Go's observable choices: which invalid byte becomes U+FFFD, where `SplitN` stops, the order of `DecodeLastRune`'s backtrack. It does not follow Go's code shape.

Numerical algorithms are the exception: there the operation order is the result. Math's elementary functions follow Go's portable source operation for operation ([Elementary functions](#elementary-functions)).

**The primitive set.** Every native body is written over these. Each primitive says why it cannot be Ergo:

| primitive | operations | `ergo_std.c` symbol | why not Ergo | law |
|---|---|---|---|---|
| text memory | string `Slice`, `Bytes`, `Text` (`StringsBuilderText`, `UTF8String`, `CivilText`), `AppendString`, `AppendBytes`, `AppendFrom`, `Grow`, `RuneText` | `ergo_std_str_slice`, `_str_bytes`, `_bytes_text`, `_append_str`, `_append_bytes`, `_append_from`, `_grow_bytes`, `_rune_text` | a string's bytes and a buffer's memory have no Ergo view | `slices.TextPrimitivesAgree` |
| find substring | `strings.Index` | `ergo_std_find_substring` | Go's is vector assembly; no word loop in Ergo matches it ([Cost](#cost)) | `strings.WordSearchAgreesWithGo` |
| bit casts | `math.Float64bits`, `Float64frombits`, `Float32bits`, `Float32frombits` | `ergo_std_float64_bits`, … | Ergo has no bit cast | `math.BitCastsRoundTrip` |
| one instruction | `bits.OnesCount64`, `LeadingZeros64`, `TrailingZeros64`, `Mul64`, `Div64`, `math.Sqrt`, `math.FMA` | `ergo_std_ones_count64`, `_leading_zeros64`, `_trailing_zeros64`, `_mul64`, `_div64`, `_sqrt`, `_fma` | one instruction (POPCNT, LZCNT, TZCNT, MUL, DIV, SQRTSD) that Ergo has no operator for; FMA is Go's integer algorithm, so that no libm is needed | `bits.CountsAgreeWithGo`, `bits.WideAgreesWithGo`, `bits.DivAgreesWithGo`, `math.SqrtIsCorrectlyRounded` |
| slice memory | `Append`, `MakeSlice`, `Slice` window | (the lowering's own operations) | generic over the element; the native lowering has them as IR operations (`nativeobj.Append`, `SliceLit`), so they are not extern calls | `slices.AppendAddsOne`, `slices.MakeSliceIsEmpty`, `slices.SliceIsAWindow` |
| arena slot take | `arena.takeValue` | (waits) | reads an `ArenaValue`, a Go pointer type | `arena.ModelAgrees` |
| defect raise | `rpc.Die`, `rpc.Refuse` | (waits) | the rpc server recovers the panic's payload; the native route has no recover across a handler yet | `rpc.WireAgreesWithGo` |
| Max and Min | `cmp.Max`, `cmp.Min` | (waits) | generic over `Ordered`. A c row is one symbol per extern, not one per instance, and no generic Ergo body can tell -0 from +0 | `cmp.MaxMinAreGoBuiltins` |

Round 1 counted the copies (`Clone`, `Concat`, `Repeat`, `TakeAt`, `Map.Clone`) and the writer pool (`strings.Hint`, `Borrow`, `Give`) as primitives. Round 2 made them Ergo bodies (`slices.cloneBody`, `concatBody`, `repeatBody`, `takeAtBody`, `mapCloneBody`; `strings.hintBody`, `borrowBody`, `giveBody`), held by `slices.CopyBodiesAgree` and `strings.PoolBodiesAgree`.

- **The copies** are loops over `MakeSlice` and `Append`.
- **The pool needs no pool of its own.** The native allocator's free list already keeps freed buffers by size class, which is what Go's `sync.Pool` gives runtime/v1.

## The runtime's primitives: `compiler/nativert/ergo_std.c`

The C file holds the 22 externs' symbols (19 symbols: `Text`'s three externs share one). It is linked into both runtimes: `nativert.Freestanding()` and the Makefile's `STD_SRCS`. It uses the native route's ABI:

- A string is two words. A `[]byte` is three. A result over two words is returned through memory (System V sret).
- A new buffer is a reference-counted block (`ergo_rc_alloc`, type tag `ERGO_STD_BYTES`), so the caller's Perceus drops it like any other.
- An append writes in place while the capacity holds, as Go's `append` does. It grows by Go's `growslice` rule for one-byte elements.
- Defects write Go's report to stderr and exit 2: slice bounds, divide by zero, `Div64`'s overflow, a negative `Grow`, out of memory.
- `ergo_std_bytes_text` copies, as Go's `string(b)` does. The Go route's builder `Text` makes no copy (`unsafe.String` of a buffer nothing writes after). The native route can move the buffer instead once `NB-4`'s Perceus passes the primitive an owned, unique buffer: then it returns the same block as the string.

The file is freestanding: no libc, no libgcc. A 128-bit quotient would call `__udivti3` and `__builtin_popcountll` would call `__popcountdi2`, so `Div64` is Go's 64-bit-word algorithm and `OnesCount64` is SWAR. `Sqrt` is the instruction: `sqrtsd` on x86-64, `fsqrt` on arm64. It compiles under Apple clang with `-Werror`.

`ergo_std_test.c` runs each primitive's law over 2,000 to 8,000 seeded inputs against a reference written the slow, obvious way:

- partial products for `Mul64`, and the dividend rebuilt for `Div64`;
- bit loops for the counts;
- Dekker's exact product error for `FMA`, and the neighbours' exact residuals for `Sqrt`;
- a byte-by-byte search at every alignment for find substring;
- the concatenation and the back reference for the text primitives;
- the rune edges for `RuneText`.

It also checks that every block it allocates is freed. Three targets run it:

- `make test-std-asan`: hosted, under ASan and UBSan.
- `make test-std-freestanding`: freestanding, x86-64 Linux.
- `make test-std-compile`: on macOS, it compiles the two files alone, because the base's `ergo_sys.c` does not build there yet.

Sixteen mutants of `ergo_std.c` are all killed. Among them:

- the search's stride, tail and compare;
- `Div64`'s correction and shift, `Mul64`'s high word;
- the popcount fold, the zero count;
- `RuneText`'s two-byte bound and its surrogate range;
- `AppendFrom`'s back reference, `Grow`'s capacity, the in-place bound, the slice window;
- FMA's halfway rounding and its normalizing shift.

## Rows: `native.externs`

The two routes must sometimes differ, and no build flag chooses between them: the route itself chooses. The Go route links the `extern go` declaration. The native route links the row's target and never reads the Go binding.

The rows are data in a file named `native.externs` at a module's root. Any module that declares Go-bound externs can ship this file at its own root and give native bodies the same way; a board or atlas module that binds Go is an example. std's file is `internal/sketch/std/native.externs`, and it grants std nothing another module cannot have. The file is in the shape `compiler/nativert.ParseRows` reads, tab-separated:

- **An Ergo row** has three fields: the extern (the IR `pcall`'s Go package path, `.`, the name), the package, and the function that has the extern's parameters and results.
- **A C row** has five: `PATH.NAME`, `c`, an `ergo_` symbol that `ergo_std.c` defines, and the parameters and the results. The types are comma-separated in the IR's spelling (`string`, `int`, `uint64`, `float64`, `int32`, `[]uint8`).

The laws are a second data file, `native.laws`, beside it. Each row gives the extern and the `PACKAGE.Law` that holds its implementation equal to the binding. A third field names the runtime primitive when no Ergo function implements the extern. A body that serves both routes has no row.

`TestNativeExternRowsResolve` (`internal/sketch/std`) checks both files:

- every row names a declared extern;
- every Ergo row names an existing function;
- every C row names a symbol `ergo_std.c` defines;
- every row has exactly one law row;
- every law exists.

Round 2's file has 114 Ergo rows and 22 C rows; 8 primitives wait (the table above).

The bodies sit beside the functions they replace, in `native.ergo` in that package (strconv, utf8, strings, bits, math, crc32, slices, json, rpc, config, build). The primitives' Ergo-side laws are in `slices/primitives.ergo`. Unicode classes, case mapping, folding and `strconv.IsPrint` read tables generated from this Go toolchain's `unicode` (`utf8/tables.ergo`, `strings/tables.ergo`, `strconv/tables.ergo`). `TestUnicodeTablesAreCurrent` writes them (`-update-unicode-tables`) and checks that they are current.

## Laws

Each body has an agreement law in its package: `law XAgreesWithGo(…) { assert body(…) == binding(…); true }`. The law runs on the Go route (`ergo test --native`). There the Go backend compiles the Ergo body and sets it against the Go binding, so agreement does not wait for the native lowering.

Each law draws seeded inputs and joins them with fixed boundary pieces: the empty text, invalid UTF-8, truncated and overlong sequences, surrogates, U+FFFD, four-byte runes, MinInt64, MaxUint64, both zeros, infinities, NaN, every base and bit size, and negative rotations. A refuted case prints its input and both sides' outputs as Ergo literals.

Some bodies allow several behaviours where Go has one. An unstable sort is held exact on its stable keys only. A float sort's ±0 order is left open, as `SortFunc` leaves it open.

## Elementary functions

The math bodies follow Go's portable source operation for operation, with no fused multiply-add: `sin.go`, `tan.go`, `trig_reduce.go`, `atan.go`, `asin.go`, `atan2.go`, `cbrt.go`, `mod.go`, `log.go`, `log10.go`, `exp.go`, `pow.go` and `hypot.go`. Go's constant expressions (`4/Pi`, `3*Pi/4`, `1/Ln10`) are exact before rounding, so their float64 values are written out.

- **Sin, Cos, Tan, Atan, Asin, Acos, Atan2, Cbrt, Mod.** Go runs portable Go for these on every target. `math.PureElementaryAgreesWithGo` holds them bit for bit, at both zeros, the subnormals' ends, 2^29 (where the Payne-Hanek reduction starts), the octant edges, the infinities, NaN and drawn values.
- **Exp, Log, Log2, Log10, Pow, Hypot.** Go's amd64 route runs assembly for Exp, Log and Hypot, and so for Pow, Log2 and Log10, which call them. amd64's Exp switches algorithm on `cpu.X86.HasFMA` at run time, so the Go route's bits depend on the CPU.
  - **The ruling (orchestrator, 2026-11-29):** these six are Go's portable algorithm, bit for bit, on every target, because the fleet replays a cell on any node.
  - **The routes may differ.** The amd64 Go route differs in the last bits on some inputs, by design, until the Go route is retired. The six rows carry that reason in `native.externs`.
  - **The law.** `math.PortableElementaryIsWithinAnUlpOfGo` holds Exp, Log, Log2, Log10 and Hypot within one ulp of the Go route and Pow within eight. All six are exact at the infinities, NaN, both zeros and 1. Two inputs are exceptions, where Go's amd64 assembly is wrong:
    - Log of a subnormal skips Frexp's normalization: amd64's `Log(5e-324)` is -709.09, not -744.44.
    - Exp of an x in (709, 709.78] gives +Inf for a finite result: amd64's `Exp(709.5)` is +Inf, not 1.35e308.

    The law holds the body to the true value there.

Measured over 200,000 seeded inputs per function (`/tmp/opencode/sen/pmath`: Go's math copied without its assembly):

- **The six Ergo bodies agree with Go's portable source**, compiled for amd64, on all 1,200,000 values. Built for linux/arm64 and run under qemu, the bodies give the same 1,200,000 values.
- **Go's own portable source differs between targets.** Built for arm64, it differs from its amd64 build on 2 values (one Exp, one Log2), because Go's arm64 compiler fuses multiply-adds.
- **Against Go's amd64 math:**
  - Exp differs on 30,294 inputs: 84 of them by more than one ulp, all near overflow, where amd64 gives +Inf.
  - Log and Log10 differ on 91 inputs each, all subnormal.
  - Pow differs on 24,883 inputs, at most 5 ulps.
  - Log2 and Hypot differ on none.
- **Against Go's arm64 math:** Exp differs on 37 inputs, all one ulp on subnormal results (its assembly). The other five agree on every input.

The native route's own amd64-equals-arm64 law waits until the native route links Ergo rows (the extern seam, `nativeagree -rows`). Until then, the qemu run above is the evidence on the Go route.

## Round 1: the pure memory and strings group

The survey's regular expression put 176 reached externs in this group. After round 2, 143 of them have rows or law rows (113 Ergo, 22 C, 8 primitives waiting). They account for 4,335 of the group's 4,500 first failures; the 8 waiting primitives account for 285 of those.

Round 1 put 88 externs in (a):

- strconv: FormatInt, FormatUint, Itoa, FormatBool, AppendInt, AppendUint, Atoi, ParseInt, Quote, QuoteRune, Unquote;
- utf8 and unicode: decode, count, validity, rune length, append, the six class tests;
- 25 strings functions: search, split, trim, replace, repeat, compare, case, fold, ToValidUTF8;
- bits: counts and rotations, Add64 and Sub64;
- math's exact functions: Abs, IsNaN, IsInf, Inf, NaN, Trunc, Floor, Ceil, Round;
- crc32, sort.SearchInts, the slices sorts, Delete, Clip and Grow;
- json: the appenders and the number test;
- rpc's Tagged and Exact, config's flag key, and build's InFold, Known and Hole.

Round 2 added 26:

- the copies and the pool (10);
- math's 15 elementary functions;
- `rpc.TagOf`. This is a JSON scanner with Go `Unmarshal`'s answer: a syntax check first, then a key matched exactly or folded, null leaves the tag, any other non-string value is a type error, and the last match wins. `rpc.TagOfAgreesWithGo` holds it.

The 33 still uncovered wait on these, ordered by the first failures each group removes:

| waits on | externs | first failures |
|---|---|---:|
| native host externs (`NB-5A` and the host-extern unit) | HookPoint, UITraced, UITraceStep, NewHost, the six Term calls, OSGetenv, After, Go, HostAlarms, RandSecureBytes, RPCCall, LoopbackAddress (17) | 81 |
| `STD-FLOAT-TEXT` (its own unit: a port of Go's `ftoa.go`, `ftoaryu.go`, `decimal.go`, `atof.go`, `eisel_lemire.go`, about 3,000 lines and a 696-entry 128-bit power table) | StrconvParseFloat, strconv.FormatFloat, StrconvAppendFloat, JSONAppendFloat (4) | 54 |
| the scheduler's atomics and queue (`NB-5A`) | queue New, NewInt64, NewBool (3) | 21 |
| a native layout for Go values: `go.Error`, `go.Foreign` and Go-declared pointer types | NewRedacted, rand NewStream, maphash.Comparable, TOMLParse, strconv.ParseUint, errors.Join, JSONSettle, RPCParse (8) | 8 |
| a port of Go's `encoding/csv` reader | CSVScan (1) | 1 |

## Cost

The rule's cost law: on the same inputs, a body may take no more instructions than the Go binding. A body that takes more is a defect, to be fixed or named with its cause.

Each function is measured with `perf stat -e instructions:u` on the same inputs, with the same loop on both sides. The body side is the std body copied into the program and compiled by the Go backend. The Go side is std's Go-bound function.

**Strings and numbers.** 200,000 calls on the same four texts (two number texts for Atoi), after round 2's fixes:

| function | body | Go binding | body / Go |
|---|---:|---:|---:|
| strconv.Atoi | 31,290,776 | 43,964,727 | 0.71 |
| strconv.Quote | 287,230,909 | 468,795,946 | 0.61 |
| strings.HasPrefix | 6,478,995 | 7,020,050 | 0.92 |
| strings.ToLower | 121,516,055 | 136,625,704 | 0.89 |
| strings.ReplaceAll | 144,783,502 | 151,121,554 | 0.96 |
| strings.TrimSpace | 15,750,090 | 16,015,054 | 0.98 |
| strings.Index | 24,540,052 | 24,350,469 | 1.01 |
| strconv.Itoa | 58,744,145 | 55,984,574 | 1.05 |
| strings.Split | 128,906,065 | 119,990,128 | 1.07 |
| strconv.FormatInt | 78,982,885 | 69,287,233 | 1.14 |

Round 1's causes were measured with `perf record` in round 2 and removed at the root:

- **TrimSpace** cost an environment and a function-value call per byte (`trimLeftWith` with `utf8.IsSpace`). That made its caller's loop poll every iteration (`internal/sketch/lower/ir_poll.go`, quiet loops). It now calls the class test directly, with an ASCII bitmask. `Text()` already made no copy (it is `unsafe.String`).
- **Atoi** has a fast path below 19 digits.
- **FormatInt and Itoa** write the exact decimal length (`bits.LeadingZeros64` and a power table), two digits per division, and a constant text below 100.
- **The searches** are word-at-a-time (SWAR):
  - eight bytes per compare, with an overlapping last word;
  - a count by `zeroBytes` and `OnesCount64`;
  - a one-byte `Split` path with no reslice.
  - `strings.Index` is the one search primitive, find substring (Go's assembly on the Go route, `ergo_find_substring` on the native route). Its Ergo reference `wordIndex` is held to it by `strings.WordSearchAgreesWithGo`. A two-byte filter (Muła) was slower and was dropped.

Three remain above Go, each with a cause:

- **FormatInt (1.14) and Itoa (1.05): zeroing.** `MakeSlice[byte](n)` lowers to Go's `makeslice`, which zeroes the buffer. Go's `FormatInt` builds its string with `rawstring`, which does not zero, and returns a constant text for 0 to 99.
  - **The fix:** a byte buffer that is written in full before it is read allocates without zeroing. This is a lowering change (`MakeSlice` of a buffer whose every byte the builder writes), owed to the Go lowering's allocation unit and to `NB-4`'s Perceus lowering on the native route.
- **Split (1.07): count by vector.** `perf` puts 16% in `countByte` and `count`, where Go's `Count` is `internal/bytealg` assembly (POPCNT over AVX2 compares). The rest is the same two allocations Go makes.
  - **The fix:** the vectorizer of `NB-6C`, or a count primitive beside find substring. The orchestrator asked for one search primitive, so this round does not add a second.

**Elementary functions.** 2,000,000 calls, on drawn inputs in each function's range:

| function | body | Go binding | body / Go |
|---|---:|---:|---:|
| math.Atan | 164,759,576 | 172,711,400 | 0.95 |
| math.Mod | 852,583,560 | 867,446,181 | 0.98 |
| math.Cbrt | 174,994,990 | 172,936,281 | 1.01 |
| math.Sin | 243,148,246 | 221,249,077 | 1.10 |
| math.Log10 | 226,651,691 | 202,998,838 | 1.12 |
| math.Log2 | 334,806,469 | 300,895,456 | 1.11 |
| math.Hypot | 127,831,302 | 104,884,687 | 1.22 |
| math.Log | 230,751,208 | 192,950,206 | 1.20 |
| math.Pow | 985,696,941 | 793,986,739 | 1.24 |
| math.Exp | 291,015,169 | 154,955,709 | 1.88 |

- **Exp, Log, Hypot, and through them Pow, Log2 and Log10: the cost of determinism.** Go's amd64 binding is assembly. Its Exp uses fused multiply-adds when the CPU has them, which halves its count. The portable algorithm is the ruling's spec, and a fused multiply-add would change its bits on some targets, so the body uses none. The ratios above are that cost, for the owner to weigh (orchestrator, 2026-11-29).
- **Sin (1.10).** Same algorithm, same operations. The remaining instructions are measured and their cause is not yet found. The candidate is the octant reduction's tuple return, which Go inlines into `sin`. It is owed to the Go lowering's inlining of small tuple-returning functions.

These counts are for the Go backend. The native lowering's own count is owed to `NB-4`/`NB-6C` once these bodies lower.
