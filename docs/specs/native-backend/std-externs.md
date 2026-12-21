# Native Bodies of Go-Bound Externs

Status: **round 3 implemented** (STD-EXTERNS-NATIVE, 2026-11-30). Round 3 brings every measured body to Go's instruction count or under it, except Hypot on amd64's default target, whose compiler fix is named in [Cost](#cost). Exp, Log, Log2, Log10, Pow and Hypot are now better algorithms than Go's ([Elementary functions](#elementary-functions)). Round 1 covered the pure memory and strings group. Round 2 adds:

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

**Ergo-bodied extern types.** An `extern go PATH.NAME type T { ... }` whose state is plain data uses the three-field Ergo row `PATH.NAME<TAB>PACKAGE<TAB>TYPE`, where `PACKAGE` declares `type TYPE` (validated by `std/native_externs_test.go`: `TestNativeExternRowsResolve` requires `PATH.NAME` to be a declared `extern go ... type` and `PACKAGE` to declare `type TYPE`). On the native route, `compiler/nb2/fromcheck` lowers `T` as a counted handle (`mir.KHandle`) holding one heap cell of `TYPE` so identity and aliasing match Go's reference semantics, wraps a constructor row returning `TYPE` in a fresh cell, and resolves each method `M` of `T` to `PACKAGE`'s member function (`M` or lowercased `m`) on `TYPE` (or `mut TYPE`, storing the updated state back; a result of `TYPE` allocates a fresh handle).

**Opening another handle of the row type.** A method's row function may take, after the receiver, a parameter of the row's `TYPE` (or `[]TYPE`) where the extern declaration names the handle (or `[]handle`): in the declaring package only, the native route opens each handle to its body as it opens the receiver (a read of the cell, as Go's method reads another `*FD`'s private fields); a handle of another package's row type is refused by name. The opened body is a value, never `mut`: there is no store back for an argument, so a parameter `mut TYPE` (or `mut []TYPE`) is refused by name. The evaluator passes the body as it is (an extern value of an Ergo row is its body there); the Go route never runs the row function. `std/net`'s `sendFDs` and `sendMsg` take `[]fdBody` this way and refuse a memory FD by its arm (`nativeSentNum`), as Go's host does; the law is `compiler/nb2/fromcheck`'s `HandleOfItsOwnRowTypeOpensToItsBody`.

**Per-call descriptors on non-generic runtime handles.** A `t`-row runtime handle with zero type parameters (such as `slots`, an indexed **slot table** of values of per-call plain-data types `A`) may bind generic operation functions whose `c` rows name `desc` and `T`: `compiler/nb2/fromcheck` supplies the `OTypeDesc` of the call's concrete type argument `A` and passes `T` values and results by local address, using the same `native.externs` table available to any module.

**Why not port Go line by line.** A transcription carries Go's representation into Ergo: `unsafe` string headers, `internal/bytealg` assembly, `sync.Pool`, `*NumError` boxing, and the Go runtime's own panics. None of these exists on the native route, and copying them would bring back the Go dependency this backend removes.

Go's behaviour is still the contract. A law proves agreement against the binding on seeded inputs; copying the code proves nothing. So each body is written from the documented behaviour, using the algorithm a native lowering compiles well: byte loops over `Slice`, table lookups, a stable merge. Where the law needs exact agreement, the body follows Go's observable choices: which invalid byte becomes U+FFFD, where `SplitN` stops, the order of `DecodeLastRune`'s backtrack. It does not follow Go's code shape.

Numerical algorithms are the exception: there the operation order is the result. Math's trigonometric functions, Cbrt and Mod follow Go's portable source operation for operation. Exp, Log, Log2, Log10, Pow and Hypot differ from Go on purpose: they are table-driven algorithms that are more accurate than Go's and give the same bits on every target ([Elementary functions](#elementary-functions)).

**The primitive set.** Every native body is written over these. Each primitive says why it cannot be Ergo:

| primitive | operations | `ergo_std.c` symbol | why not Ergo | law |
|---|---|---|---|---|
| text memory | string `Slice`, `Bytes`, `Text` (`StringsBuilderText`, `UTF8String`, `CivilText`), `AppendString`, `AppendBytes`, `AppendFrom`, `Grow`, `RuneText` | `ergo_std_str_slice`, `_str_bytes`, `_bytes_text`, `_append_str`, `_append_bytes`, `_append_from`, `_grow_bytes`, `_rune_text` | a string's bytes and a buffer's memory have no Ergo view | `slices.TextPrimitivesAgree` |
| find substring | `strings.Index` | `ergo_std_find_substring` | Go's is vector assembly; no word loop in Ergo matches it ([Cost](#cost)) | `strings.WordSearchAgreesWithGo` |
| count substring | `strings.Count` | `ergo_std_count_substring` | Go's is vector assembly (`internal/bytealg`); Split counts before it cuts ([Cost](#cost)) | `strings.WordSearchAgreesWithGo` |
| bit casts | `math.Float64bits`, `Float64frombits`, `Float32bits`, `Float32frombits` | `ergo_std_float64_bits`, … | Ergo has no bit cast | `math.BitCastsRoundTrip` |
| one instruction | `bits.OnesCount64`, `LeadingZeros64`, `TrailingZeros64`, `Mul64`, `Div64`, `math.Sqrt`, `math.FMA` | `ergo_std_ones_count64`, `_leading_zeros64`, `_trailing_zeros64`, `_mul64`, `_div64`, `_sqrt`, `_fma` | one instruction (POPCNT, LZCNT, TZCNT, MUL, DIV, SQRTSD) that Ergo has no operator for; FMA is Go's integer algorithm, so that no libm is needed. std never relies on contraction; a fused operation is written as `math.FMA`, the IEEE operation on every target | `bits.CountsAgreeWithGo`, `bits.WideAgreesWithGo`, `bits.DivAgreesWithGo`, `math.SqrtIsCorrectlyRounded`, `math.FMAIsTheSameInSoftware` |
| slice memory | `Append`, `MakeSlice`, `Slice` window | (the lowering's own operations) | generic over the element; the native lowering has them as IR operations (`nativeobj.Append`, `SliceLit`), so they are not extern calls | `slices.AppendAddsOne`, `slices.MakeSliceIsEmpty`, `slices.SliceIsAWindow` |
| arena slot take | `arena.takeValue` | (waits) | reads an `ArenaValue`, a Go pointer type | `arena.ModelAgrees` |
| defect raise | `rpc.Die`, `rpc.Refuse` | (waits) | the rpc server recovers the panic's payload; the native route has no recover across a handler yet | `rpc.WireAgreesWithGo` |
| Max and Min | `cmp.Max`, `cmp.Min` | (waits) | generic over `Ordered`. A c row is one symbol per extern, not one per instance, and no generic Ergo body can tell -0 from +0 | `cmp.MaxMinAreGoBuiltins` |
| slot table | `ui.GroupArgs`, `newArgs`, `argsPut`, `argsSame`, `argsSet`, `argsPutBy`, `argsSetBy`, `argsHas`, `argsAt`, `argsFree`, `argsHeld` | `ergo_slots_new`, `_put`, `_same`, `_set`, `_has`, `_at`, `_free`, `_held` | stores values of distinct per-call plain-data type parameters `A` unboxed in per-`ErgoTypeDesc` contiguous byte columns inside one non-generic handle | `ui.GroupArgsAgreeWithGo`, `ui.GroupArgsNaNAndCrossTypeHold` |
| ui step trace | `ui.traced`, `ui.traceStep` | `ergo_ui_traced`, `ergo_ui_trace_step` | reads the cached `ERGO_TRACE` step flag and appends scene step lines without charging host `Ambient` (`stdlib.md`, Host packages 7) | `ui.CountsAreTheStep` |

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

The rows are data in a file named `native.externs` at a module's root. Any module that declares Go-bound externs can ship this file at its own root and give native bodies the same way; a board or atlas module that binds Go is an example. std's file is `std/native.externs`, and it grants std nothing another module cannot have. The file is in the shape `compiler/nativert.ParseRows` reads, tab-separated:

- **An Ergo row** has three fields: the extern (the IR `pcall`'s Go package path, `.`, the name), the package, and the function that has the extern's parameters and results.
- **A C row** has five: `PATH.NAME`, `c`, an `ergo_` symbol that `ergo_std.c` defines, and the parameters and the results. The types are comma-separated in the IR's spelling (`string`, `int`, `uint64`, `float64`, `int32`, `[]uint8`).

The laws are a second data file, `native.laws`, beside it. Each row gives the extern and the `PACKAGE.Law` that holds its implementation equal to the binding. A third field names the runtime primitive when no Ergo function implements the extern. A body that serves both routes has no row.

`TestNativeExternRowsResolve` (`std`) checks both files:

- every row names a declared extern;
- every Ergo row names an existing function;
- every C row names a symbol `ergo_std.c` defines;
- every row has exactly one law row;
- every law exists.

Round 3's file has 113 Ergo rows and 23 C rows; 8 primitives wait (the table above). `strings.Count` moved from an Ergo row to a C row.

The bodies sit beside the functions they replace, in `native.ergo` in that package (strconv, utf8, strings, bits, math, crc32, slices, json, rpc, config, build). The primitives' Ergo-side laws are in `slices/primitives.ergo`. Unicode classes, case mapping, folding and `strconv.IsPrint` read tables `std/utf8/cmd/unicodegen` writes from the Unicode 17.0.0 Character Database (`utf8/tables.ergo`, `strings/tables.ergo`, `strconv/tables.ergo`); the generator hashes each input file and refuses one whose hash differs.

## Laws

Each body has an agreement law in its package: `law XAgreesWithGo(…) { assert body(…) == binding(…); true }`. The law runs on the Go route (`ergo test --native`). There the Go backend compiles the Ergo body and sets it against the Go binding, so agreement does not wait for the native lowering.

Each law draws seeded inputs and joins them with fixed boundary pieces: the empty text, invalid UTF-8, truncated and overlong sequences, surrogates, U+FFFD, four-byte runes, MinInt64, MaxUint64, both zeros, infinities, NaN, every base and bit size, and negative rotations. A refuted case prints its input and both sides' outputs as Ergo literals.

Some bodies allow several behaviours where Go has one. An unstable sort is held exact on its stable keys only. A float sort's ±0 order is left open, as `SortFunc` leaves it open.

## Elementary functions

Go is the floor, not the ceiling (owner, 2026-11-29: "match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics"). Two groups follow from that.

- **Sin, Cos, Tan, Atan, Asin, Acos, Atan2, Cbrt, Mod: Go's portable algorithm.** Go runs portable Go for these on every target, so the bodies follow `sin.go`, `tan.go`, `trig_reduce.go`, `atan.go`, `asin.go`, `atan2.go`, `cbrt.go` and `mod.go` operation for operation. Go's constant expressions (`4/Pi`, `3*Pi/4`) are exact before rounding, so their float64 values are written out. `math.PureElementaryAgreesWithGo` holds them bit for bit, at both zeros, the subnormals' ends, 2^29 (where the Payne-Hanek reduction starts), the octant edges, the infinities, NaN and drawn values.
- **Exp, Log, Log2, Log10, Pow, Hypot: differ from Go on purpose.** Go's result here depends on the machine. Its amd64 route runs assembly for Exp, Log and Hypot, and so for Pow, Log2 and Log10, which call them. Its amd64 Exp switches algorithm on `cpu.X86.HasFMA` at run time. Its arm64 compiler fuses multiply-adds. Go's amd64 values are also more than an ulp wrong in places (measured below). So the bodies are better algorithms, the same bits on every target:
  - Exp, Log, Log2 and Pow are ARM's optimized-routines `exp.c`, `log.c`, `log2.c` and `pow.c` (musl's are the same code), written in Ergo. Log takes `pow.c`'s short table of 1/c, so that r = z·invc − 1 is exact from a split z. Log10 is Log2's form with k·log10(2) and 1/ln10. Pow keeps Go's special cases (the prologue of `pow.go`) in front of ARM's `log_inline` and `exp_inline`.
  - Hypot is Borges's algorithm with a fused sum of squares: sqrt(fma(2y, x, (x−y)²)) when 2y ≥ x, else sqrt(fma(x, x, y²)), on sides scaled by 2^∓600 outside [2^-480, 2^511] (glibc's `e_hypot.c`, its FMA kernel; Borges, "An Improved Algorithm for hypot(a,b)", arXiv:1904.09481, 2019).
  - **Generated, not typed.** The tables (2^(i/128) and its tail; 1/c, −log(c), −log2(c), −log10(c) with low parts), the split constants and the Chebyshev-fitted polynomials come from `std/elementary_tables_test.go`. It computes them with `math/big` at 256 bits and writes `math/elementary_tables.ergo`. `TestElementaryTablesAreCurrent` holds the file equal to its output; `-update-elementary-tables` rewrites it. The same tool writes the reference rows, `math/elementary_cases.ergo`.
  - **Same bits on every target.** Every operation is one IEEE double operation, rounded to nearest, with no extended precision. std never relies on contraction: the lowering rounds each product on every target. A fused operation is written as `math.FMA`, the IEEE operation on every target; only Hypot uses one. Built for linux/arm64 and run under qemu, the six bodies give the same bits as on amd64 on all 1,200,000 values of the 200,000-input run. Go's own route differs between the two on Exp 282, Log 115, Log2 811, Log10 116, Pow 131 and Hypot 25 of them. The native route's own amd64-equals-arm64 law waits until the native route links Ergo rows (the extern seam, `nativeagree -rows`).

**The laws.**

- `math.ElementaryIsWithinAnUlpOfTheReference`: on every reference row, each body is within 0.52 ulp of the exact result (Hypot 0.82). The rows cover:
  - the exact cases: Exp(0), Log(1), Log2 and Pow of powers of two, Pow(x, 0);
  - subnormals, signed zeros, infinities, NaN, and the overflow and underflow edges;
  - Exp results in [2^-1024, 2^-1022] where rounding to 53 bits and then to the subnormal would be wrong;
  - every log subinterval's ends;
  - Pow's negative bases and its results near overflow and in the subnormals;
  - Hypot's sides where an unfused sum of squares errs most;
  - for each function, the 64 of 4,000 seeded draws whose results lie nearest a midpoint between two floats.
- `math.ElementaryIsMonotonic`: each body is monotonic across each log subinterval's end, each Exp step and drawn inputs.
- `math.ElementaryIsNearGo`: on every reference row, each body is within an ulp of the Go route, or the Go route is itself more than an ulp from the exact result. The bodies equal Go's at every special.
- `math.FMAIsTheSameInSoftware`: `math.FMA` gives the same bits as `softFMA`, an integer form in Ergo (Go's `fma.go` step for step), over drawn x, y and z. The cases include:
  - z = −x·y and its neighbours (cancellation);
  - products in the subnormals;
  - an exact product plus half its ulp, and either side of it (the sticky bit decides);
  - zeros, infinities and NaN.

  It holds on the Go route with VFMADD (this host), with Go's software path (`GODEBUG=cpu.fma=off`), and on the native route (`ergo_std_fma`, the same algorithm in C). FMADD on arm64 is owed to the native route linking Ergo rows.

**Measured** over 200,000 seeded inputs per function against `math/big` (`/tmp/opencode/sen/emath2`):

| function | body worst | body not correctly rounded | Go's amd64 worst | Go > 1 ulp | differ from Go | by > 1 ulp |
|---|---:|---:|---:|---:|---:|---:|
| Exp | 0.5078 | 179 | +Inf (Exp(709.73) is +Inf) | 775 | 25,532 | 59 |
| Log | 0.5015 | 6 | 4.85e13 (a subnormal) | 115 | 1,193 | 115 |
| Log2 | 0.5074 | 10 | 58,511 (near 1) | 29,446 | 40,362 | 26,588 |
| Log10 | 0.5043 | 12 | 4.22e13 (a subnormal) | 5,082 | 57,551 | 205 |
| Pow | 0.5064 | 197 | 2,400,508 | 148,044 | 168,705 | 130,932 |
| Hypot | 0.8495 | 13,006 | 1.8435 | 5,267 | 37,855 | 395 |

On every input where a body and Go differ by more than an ulp, Go is itself more than an ulp from the exact result.

**Licences.**

- ARM optimized-routines: MIT OR Apache-2.0 WITH LLVM-exception. Its algorithms and the form of its tables are used; the tables themselves are regenerated.
- musl: MIT. Its routines are ARM's.
- glibc's `e_hypot.c`: LGPL-2.1. It was read only as prior art for Borges's published algorithm; no code is copied.
- Borges's paper (arXiv:1904.09481): the algorithm.
- Go's `fma.go` (BSD-3-Clause): `softFMA` follows it, as the C `ergo_std_fma` already did.

## Round 1: the pure memory and strings group

The survey's regular expression put 176 reached externs in this group. After round 3, 144 of them have rows or law rows (113 Ergo, 23 C, 8 primitives waiting). They account for 4,335 of the group's 4,500 first failures; the 8 waiting primitives account for 285 of those.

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

Each function is measured with `perf stat -e instructions:u` on the same inputs, with the same loop on both sides. The body side is the std body copied into the program and compiled by the Go backend. The Go side is std's Go-bound function. Counts vary by about 0.1% from run to run.

**Strings and numbers.** 10,000,000 calls on the same four texts (two number texts for Atoi), after round 3:

| function | body | Go binding | body / Go |
|---|---:|---:|---:|
| strconv.Atoi | 1,526,166,168 | 2,161,271,471 | 0.71 |
| strconv.Quote | 15,021,575,720 | 23,573,252,366 | 0.64 |
| strings.HasPrefix | 283,583,379 | 313,716,083 | 0.90 |
| strings.ToLower | 6,116,068,109 | 6,846,473,667 | 0.89 |
| strings.ReplaceAll | 6,585,772,535 | 7,564,699,686 | 0.87 |
| strings.TrimSpace | 751,250,323 | 766,115,947 | 0.98 |
| strings.Index | 1,191,111,256 | 1,181,183,838 | 1.01 |
| strconv.Itoa | 2,679,898,967 | 2,939,840,142 | 0.91 |
| strings.Split | 5,987,887,783 | 6,292,435,849 | 0.95 |
| strconv.FormatInt | 3,581,637,824 | 3,620,355,079 | 0.99 |

- **strings.Index is the find substring primitive itself.** On the Go route it is Go's `strings.Index`; the 1% is the measuring program's wrapper call.
- **FormatInt and Itoa** were 1.14 and 1.05 in round 2, from zeroing. `MakeSlice[byte](n)` lowers to Go's `makeslice`, which zeroes the buffer. Round 3 needs no non-zeroing primitive:
  - `formatDecimal` writes into a stack `[32]byte`, whose zeroing is two vector stores, and makes the text with `utf8.String(a[i&31:32])`, one copy, as Go's `string(a[i:])`.
  - It uses Go's `formatBits` steps: eight digits per 64-bit division, then four, then two.
  - Its indices are masked (`a[(i-k)&31]`), so the Go lowering proves them in bounds.
  - Below 100 the text is a constant.
- **Split** was 1.07, from counting. `strings.Count` is now a primitive, count substring (`ergo_std_count_substring`; Go's `strings.Count`, vector assembly, on the Go route):
  - an empty separator counts the runes, plus one;
  - a one-byte separator uses an exact zero-byte mask and `POPCNT`, eight bytes per word;
  - a longer one repeats find substring.

  Its C law (`law_count` in `ergo_std_test.c`) holds it to a byte-at-a-time count and rune length. `strings.WordSearchAgreesWithGo` holds `wordCount`, its Ergo reference, to it.

**Elementary functions.** 2,000,000 calls, on drawn inputs in each function's range:

| function | body | Go binding | body / Go |
|---|---:|---:|---:|
| math.Atan | 164,790,146 | 172,646,783 | 0.95 |
| math.Mod | 852,433,992 | 867,401,635 | 0.98 |
| math.Cbrt | 171,096,534 | 172,968,134 | 0.99 |
| math.Sin | 218,249,732 | 221,240,363 | 0.99 |
| math.Exp | 150,994,672 | 154,893,480 | 0.97 |
| math.Log | 184,860,193 | 192,888,830 | 0.96 |
| math.Log2 | 192,998,379 | 300,991,583 | 0.64 |
| math.Log10 | 202,873,753 | 202,961,253 | 1.00 |
| math.Pow | 496,932,232 | 793,980,971 | 0.63 |
| math.Hypot | 121,023,083 | 104,893,922 | 1.15 |
| math.Hypot, GOAMD64=v3 | 99,316,424 | 104,888,149 | 0.95 |

The changes that reached these counts:

- **Package constants.** A package `let` of a float is loaded inside the instruction that uses it (`addsd mem`). A literal costs its own `movsd`. So Sin's and Cos's coefficients, Cbrt's constants and the logs' `1` are package values.
- **Sin's octant** counts in `int`: Go's int-to-float conversions are one instruction, its uint64 ones a branch.
- **The log reductions are written out in each body.** A function returning the reduction as a tuple costs a stack round trip and a bounds check.
- **The log tables are interleaved** (1/c, the high part, the low part and padding at 4i), so one table and one masked index serve all three loads, with no bounds check.
- **Log2 and Log10** take r·(1/ln b)'s low part into the polynomial, r·(lo + r·P(r)).

**Hypot (1.15) on the default amd64 target: FMA dispatch.** Go's `math.FMA` on GOAMD64=v1 (Go's default) is a test of `runtime.x86HasFMA`, then VFMADD or a call to the software `math.FMA`. The call makes `hypotBody` a function with a frame and a stack check. Measured with the same body:

- the FMA dispatch costs 10.5 instructions per call (131.0M against 109.6M for the same body with unfused operations);
- with GOAMD64=v3, `math.FMA` is the bare VFMADD and Hypot is 0.95 of Go;
- an amd64 CPU without FMA takes Go's software path: the same bits, 598,105,976 instructions (5.7× Go's assembly). It is measured with `GODEBUG=cpu.fma=off`.

The compiler change that removes the gap is a unit for the lowering lanes. `math.FMA` should lower to the one instruction where the target has it:

- `VFMADD231SD` on amd64 at v3;
- `FMADD Dd, Dn, Dm, Da` on arm64, where it is baseline;
- on a v1 target, a function versioned once at start-up rather than a test and a call at every site.

The native route today calls `ergo_std_fma`, the C software form. The explicit FMA lowers no other body's count on v1, so the other five use none.

These counts are for the Go backend. The native lowering's own count is owed to `NB-4`/`NB-6C` once these bodies lower.
