# Native Bodies of Go-Bound Externs

Status: **round 1 implemented** for the pure memory and strings group (STD-EXTERNS-NATIVE, 2026-11-29). The rows are in the shape `compiler/nativert.ParseRows` reads (native-lower, 1055150142); the native route refuses an Ergo row by name until it links Ergo functions for externs.

std declares 4,995 `extern go` functions, 4,659 of them in `std/gostd`. The 162 surveyed mains reach 578 of them: 363 through examples and 215 through the compiler's commands. The native route links only what its runtime table holds, which was one function (`IOPrint`), and 1,519 example functions failed first on a missing extern (native-lower survey, ledger P, b4a1ccf4c). This page sets the rule that gives each Go-bound extern a native body, and records how round 1 applied it.

## The rule

For each extern, the first form that fits is used:

- **(a) Ergo over existing std.** The body is ordinary Ergo. It uses std and the prelude's operations, and it has no extern of its own. Both routes can compile it. When the Go route runs it at no more instructions than the Go binding ([Cost](#cost)), the binding is removed and the function is plain Ergo on both routes, with no row. While the Go route would be slower (Go's assembly kernels, CLMUL CRC, intrinsics), the Go binding stays for the Go route only. A row then sends the native route to the Ergo body. Stage 0 deletes the binding (`NB-7`).
- **(b) Ergo over a runtime primitive.** Some operations can only be the machine's own work: memory, a bit cast, one instruction. For these, the native runtime provides a primitive, and the body above it is Ergo. The set stays small and every primitive has a law (below).
- **(c) C in `compiler/nativert`.** C is used only where the kernel or the hardware forces it: system calls, the allocator, signals. No function in round 1's group needed it.

**Why not port Go line by line.** A transcription carries Go's representation into Ergo: `unsafe` string headers, `internal/bytealg` assembly, `sync.Pool`, `*NumError` boxing, and the Go runtime's own panics. None of these exists on the native route, and copying them would bring back the Go dependency this backend removes. Go's behaviour is still the contract. Agreement is proved by a law against the binding on seeded inputs, not by copying the code. So each body is written from the documented behaviour, using the algorithm a native lowering compiles well (byte loops over `Slice`, table lookups, a stable merge). When the law needs exact agreement, the body follows Go's observable choices: which invalid byte becomes U+FFFD, where `SplitN` stops, the order of `DecodeLastRune`'s backtrack. It does not follow Go's code shape.

**The primitive set.** Every native body is written over these. Each has its law in std:

| primitive | operations | law |
|---|---|---|
| slice memory | `Append`, `MakeSlice`, `Slice` window, `Clone`, `Concat`, `Repeat`, `TakeAt` | `slices.AppendAddsOne`, `slices.MakeSliceIsEmpty`, `slices.SliceIsAWindow`, `slices.CopiesAgree` |
| text memory | string `Slice`, `Bytes`, `Text`, `AppendString`, `AppendBytes`, `AppendFrom`, `Grow`, `RuneText` | `slices.TextPrimitivesAgree` |
| map copy | `Map.Clone` | `slices.MapCloneIsACopy` |
| writer buffer pool | `strings.Hint`, `Borrow`, `Give` (the allocator's free list) | `strings.BorrowLendsAnEmptyBuffer` |
| arena slot take | `arena.takeValue` | `arena.ModelAgrees` |
| defect raise | `rpc.Die`, `rpc.Refuse` (and the prelude's `Unreachable`) | `rpc.WireAgreesWithGo` |
| bit casts | `math.Float64bits`, `Float64frombits`, `Float32bits`, `Float32frombits` | `math.BitCastsRoundTrip` |
| one-instruction arithmetic | `bits.OnesCount64`, `LeadingZeros64`, `TrailingZeros64`, `Mul64`, `Div64`, `math.Sqrt`, `math.FMA`, `cmp.Max`, `cmp.Min` | `bits.CountsAgreeWithGo`, `bits.WideAgreesWithGo`, `bits.DivAgreesWithGo` (each against an Ergo reference body), `math.SqrtIsCorrectlyRounded`, `cmp.MaxMinAreGoBuiltins` |

## Rows: `native.externs`

The two routes must sometimes differ, and no build flag chooses between them. The route itself chooses. The Go route links the `extern go` declaration. The native route links the row's target and never reads the Go binding. The rows are data in a file named `native.externs` at a module's root. Any module that declares Go-bound externs can ship this file at its own root, for example a board or atlas module that binds Go, and give native bodies the same way. std's file is `internal/sketch/std/native.externs`; it grants std nothing another module cannot have. `native.externs` is in the shape `compiler/nativert.ParseRows` reads. An Ergo row has three tab-separated fields: the extern (the IR `pcall`'s Go package path, `.`, the name), the package, and the function that has the extern's parameters and results. A C row, `PATH.NAME`, `c`, an `ergo_` symbol, the parameters and the results, is the form a primitive takes once `compiler/nativert` implements it. The laws are a second data file, `native.laws`, beside it. Each row gives the extern and the `PACKAGE.Law` that holds its implementation equal to the binding. A third field names the runtime primitive when no Ergo function implements the extern; round 1 has 39 such rows, and they get C rows when the runtime defines their symbols. A body that serves both routes has no row. `TestNativeExternRowsResolve` (`internal/sketch/std`) checks both files: every row names a declared extern, every Ergo row names an existing function and has exactly one law row, and every law exists.

The bodies sit beside the functions they replace, in `native.ergo` in that package (strconv, utf8, strings, bits, math, crc32, slices, json, rpc, config, build). The primitives' laws are in `slices/primitives.ergo`. Unicode classes, case mapping, folding and `strconv.IsPrint` read tables generated from this Go toolchain's `unicode` (`utf8/tables.ergo`, `strings/tables.ergo`, `strconv/tables.ergo`). `TestUnicodeTablesAreCurrent` writes them (`-update-unicode-tables`) and checks that they are current.

## Laws

Each body has an agreement law in its package: `law XAgreesWithGo(…) { assert body(…) == binding(…); true }`. The law runs on the Go route (`ergo test --native`). There the Ergo body is compiled by the Go backend and set against the Go binding, so agreement does not wait for the native lowering. Each law draws seeded inputs and joins them with fixed boundary pieces: the empty text, invalid UTF-8, truncated and overlong sequences, surrogates, U+FFFD, four-byte runes, MinInt64, MaxUint64, both zeros, infinities, NaN, every base and bit size, and negative rotations. A refuted case prints its input and both sides' outputs as Ergo literals. The bodies cover several behaviours where Go has one: an unstable sort is held exact on its stable keys only, and a float sort's ±0 order is left open, as `SortFunc` leaves it open.

## Round 1: the pure memory and strings group

The survey's regular expression put 176 reached externs in this group. Of these, 127 have rows, and they account for 4,271 of the 4,500 first failures in the group:

- **(a), 88 externs:** strconv (FormatInt, FormatUint, Itoa, FormatBool, AppendInt, AppendUint, Atoi, ParseInt, Quote, QuoteRune, Unquote), utf8 and unicode (decode, count, validity, rune length, append, the six class tests), 25 strings functions (search, split, trim, replace, repeat, compare, case, fold, ToValidUTF8), bits counts and rotations, Add64 and Sub64, math's exact functions (Abs, IsNaN, IsInf, Inf, NaN, Trunc, Floor, Ceil, Round), crc32, sort.SearchInts, the slices sorts, Delete, Clip and Grow, the json appenders and number test, rpc's Tagged and Exact, config's flag key, and build's InFold, Known and Hole.
- **(b), 39 externs:** the primitive set above.
- **(c), 0.**
- **Not this group, 20.** The survey's name regex put these here, but each needs another group's runtime. They move to that group's unit. Runtime: HookPoint, UITraced, UITraceStep, queue New, NewHost, NewInt64, NewBool, Go, After, HostAlarms. Process and files: the six Term calls, OSGetenv. Crypto: RandSecureBytes. Network: RPCCall, LoopbackAddress.
- **Pure, owed to their own units, 29.** Float text: ParseFloat, FormatFloat, AppendFloat, JSONAppendFloat. Math's transcendentals: Exp, Log, Log2, Log10, Pow, Mod, Sin, Cos, Tan, Asin, Acos, Atan, Atan2, Cbrt, Hypot (15). The text parsers: RPCTagOf, JSONSettle, RPCParse, TOMLParse, CSVScan. Three values of Go-declared types: rand NewStream, NewRedacted, maphash.Comparable. Two Stage-0-only externs whose types are Go's (`go.Error`): strconv.ParseUint, errors.Join. The native route refuses these two with a typed refusal.

## Cost

The rule's cost law: on the same inputs, a body may take no more instructions than the Go binding. Where it takes more, it is a defect, to be fixed or named with its cause. Round 1 measured the ten most-called functions with `perf stat -e instructions:u`. Each program makes 200,000 calls on the same four texts (two number texts for Atoi), and the loop is the same on both sides. The body side is the std body copied into the program and compiled by the Go backend. The Go side is std's Go-bound function.

| function | body | Go binding | body / Go |
|---|---:|---:|---:|
| strings.HasPrefix | 6,327,219 | 6,904,113 | 0.92 |
| strings.ToLower | 121,490,616 | 136,665,493 | 0.89 |
| strconv.Quote | 287,094,363 | 468,722,057 | 0.61 |
| strings.TrimSpace | 22,054,130 | 16,008,324 | 1.38 |
| strconv.FormatInt | 90,455,169 | 69,246,818 | 1.31 |
| strconv.Itoa | 72,918,954 | 56,024,427 | 1.30 |
| strconv.Atoi | 63,925,777 | 43,912,899 | 1.46 |
| strings.ReplaceAll | 221,448,004 | 151,142,419 | 1.47 |
| strings.Split | 197,882,980 | 120,015,434 | 1.65 |
| strings.Index | 46,389,452 | 24,283,813 | 1.91 |

Three bodies are cheaper than Go: HasPrefix, ToLower (an ASCII pass that returns its argument when there is nothing to map) and Quote (an ASCII path that skips the decoder). By the rule they could replace the Go binding on both routes; that change of the Go route is owed to the unit that removes the bindings. The seven slower bodies keep their rows, and the Go route keeps its binding. Each is a named defect:

- **One copy too many (FormatInt, Itoa, TrimSpace, Atoi).** `Text()` copies the byte buffer into a new string. Go writes the digits into a stack array and makes one string from it, and returns a substring for TrimSpace with no bounds check per byte. Atoi also returns through the typed-failure result shape, where Go returns `(int, error)` with a nil error. Fix: a primitive that moves a buffer into a string without copying (the text-memory row, `Text` of an owned buffer), owed to `NB-4`'s Perceus lowering. When the buffer's count is one, the native route reuses it in place. (inferred from the lowered shape, not profiled)
- **No vector search (Index, Split, ReplaceAll).** Go's `strings.Index`, `IndexByte` and `Count` are `internal/bytealg` assembly (SSE/AVX2 on amd64). The bodies are byte loops. Fix: a `bytealg`-class primitive in the one-instruction row (index of a byte, index of a short text), or the vectorizer of `NB-6C`. (inferred)

These counts are for the Go backend. The native lowering's own count is owed to `NB-4`/`NB-6C` once these bodies lower.
