# Portable i64 arithmetic

Status: adopted implementation direction, 2026-10-08. This is a source-backed design record for the finite portable profile. It does not claim that the Foldkit corpus runs or that any benchmark result exists.

## Question and current boundary

At the research baseline, Effra already admitted `i64` data and emitted JavaScript `bigint` declarations, but the checker accepted `+` only for strings. Its binary-expression guard admitted matching primitive `bool`, `string` and `i64` values for equality, while `+` remained string-only; see [`internal/compiler/semantic.go` around binary expression admission](../../internal/compiler/semantic.go). [`internal/compiler/syntax.go`](../../internal/compiler/syntax.go) checked positive integer tokens and reported `EF001` when a token exceeded the accepted range; general arithmetic, unary-minus/minimum-value handling and cross-target normalization were unsupported. Representation is therefore not arithmetic support. A counter-specific enum, a TypeScript reducer, or an unchecked host helper would bypass the language boundary.

The first finite unit covers signed `i64` addition, subtraction, unary minus, comparisons, equality and literal-range checks. The second unit (2026-10-09, below) adds multiplication, division, remainder and decimal text conversion. Unsigned widths, floating point and checked-overflow operations remain separate questions.

## Primary source comparison

| Pinned source and inspected path | Mechanism observed | Effra decision and limitation |
| --- | --- | --- |
| [Go specification: Integer overflow](https://go.dev/ref/spec#Integer_overflow), [Constants](https://go.dev/ref/spec#Constants) | A value of a signed integer type has fixed width; run-time signed arithmetic is deterministic two's-complement overflow. Constants are checked for representability before assignment or compilation. | Use Go `int64` as the native profile and signed 64-bit wrapping for admitted operations. Check literals before emission and ensure constant-only expressions cannot leave Go with a compile-time overflow that JavaScript accepts. The source rules do not choose Effra's cross-target policy by themselves; the wrapping choice is an explicit Effra decision. |
| [ECMAScript `BigInt.asIntN`](https://tc39.es/ecma262/multipage/numbers-and-dates.html#sec-bigint.asintn), especially the `asIntN` abstract operation | JavaScript `bigint` has arbitrary precision; `BigInt.asIntN(64, value)` maps a bigint to a signed 64-bit residue. JavaScript does not silently coerce bigint and number arithmetic. | Emit bigint at the public JS boundary and normalize every admitted arithmetic result with `BigInt.asIntN(64, ...)`. Reject number/bigint mixing. This keeps the JS representation honest while explicitly imposing Effra's fixed-width profile. |
| Pinned [Effect 4.0.1 `Schema.BigInt`](https://github.com/Effect-TS/effect/blob/460272d30457f4697d8b8c52cad41caccbcace08/packages/effect/src/Schema.ts#L3101-L3120) and [`BigInt.sum`](https://github.com/Effect-TS/effect/blob/460272d30457f4697d8b8c52cad41caccbcace08/packages/effect/src/BigInt.ts#L80-L150) | Effect validates an existing bigint and exposes ordinary dual arithmetic functions. Its schema is a data boundary; its math functions do not establish a fixed-width Effra policy. | Keep arithmetic as an ordinary checked Effra operator with no service or hidden failure row. A TypeScript/Effect consumer sees `bigint`; it must not be mistaken for an Effra `i64` unless the adapter states the width and normalization policy. Effect's safe bigint division returning `Option` is weighed and rejected for the operator in the second unit below. |

The inspected Effra paths are the checker and emitter seams (`internal/compiler/semantic.go`, `internal/compiler/emit_go.go`, `internal/compiler/emit.go`) plus the existing Go/JS conformance tests (`internal/compiler/go_backend_test.go`, `internal/compiler/compiler_test.go`). The finite implementation stays within those compiler seams and their target-paired conformance tests.

## Ordinary target idioms and choice

Ordinary Go writes an `int64` value, uses `+` or `-`, and returns an `error` only when the application chooses a checked domain rule. It does not need an arithmetic DSL. Ordinary TypeScript uses `bigint` operators or Effect's `BigInt.sum`/`BigInt.subtract`; it cannot mix `number` and `bigint`, and arbitrary precision means a width contract must be visible at the boundary. Effra adopts the readable Go expression shape while making the cross-target width rule explicit in checking and JS lowering.

The chosen profile is signed 64-bit wrap on each admitted addition and subtraction; direct unary minus is the only admitted unary operator. JavaScript uses `BigInt.asIntN(64, ...)`, and Go uses typed `int64` operations. Comparisons and equality operate on Effra values produced by the checked profile. Literals, including the minimum negative value, are range checked before either backend runs. Generated JS declarations expose `bigint`; under the existing trusted host adaptation boundary, a foreign caller must provide a representable signed64 `bigint`. The current ABI does not validate or normalize arbitrary incoming host values and never coerces them through `number`, so a foreign adapter that accepts wider values must enforce the range before calling an exported i64 function. Pure operators add no services, failures or ownership behavior. Divide-by-zero is settled by the divisor proof in the second unit; checked overflow errors still belong to later explicit operations rather than an implicit operator failure row.

This fits **Go-like simplicity through regular abstractions** because callers use ordinary expressions and one target-neutral primitive rule. It fits **explicit contracts and clear guardrails** because width, literal bounds and mixed-type rejection are visible. It preserves **native Go server programs** and **honest target capabilities** while keeping the JS declaration as `bigint`. The tradeoff is that silent wrapping can surprise domain authors; a checked domain operation must be an explicit library function and cannot be inferred from a plain operator. It also spends a small compiler/lowering cost on per-operation JS normalization to protect cross-target behavior, while leaving range validation at the existing foreign boundary.

## Rejected alternatives and counterevidence

- JavaScript `number` is rejected for `i64`: its precision boundary cannot represent the full signed range and would make the existing bigint declaration dishonest. Incoming foreign arguments therefore stay a trusted `bigint` contract until a separate checked adapter is designed.
- Unchecked arbitrary-precision bigint is rejected as the Effra `i64` operator policy: it would diverge from Go `int64` and make the same source produce different values.
- An implicit overflow failure is deferred: it changes the pure operator's failure row and would hide domain policy in a primitive. A later checked arithmetic operation can add a named failure explicitly.
- Moving the counter update into TypeScript or encoding it as an enum is rejected: it would test a host workaround rather than Effra arithmetic and would not prove the ordinary language boundary.
- The policy remains revisable if a required Go protocol, a pinned JS consumer or a measured application shows that wrapping cannot be made explicit enough, or if a future unsigned/checked numeric profile needs a distinct contract. Go's constant rules and JavaScript's arbitrary precision are counterevidence against treating a single host's default behavior as universal.

## Finite execution required

The prerequisite closes only after two unrelated Effra callers run on both Go and JS: a counter/domain update and a server quantity or accounting function. The suite must include maximum-plus-one, minimum-minus-one, nested arithmetic, negative literals, constant-only expressions, mixed string/integer and bool operands, out-of-range literals, and a strict TypeScript consumer that sees `bigint`. A causal mutant that removes JS normalization and a control that leaves a Go constant expression to the compiler must fail. Each receipt records source, compiler, toolchain, target, generated declarations, raw failures and full-gate status. The implementation and focused tests provide this finite unit; the full corpus, benchmark and remaining numeric profiles require separate receipts.

## Multiplication, division, remainder and conversions (2026-10-09)

Status: adopted and implemented for issue #77. The operator matrix extends the signed-64 wrap profile; the divide-by-zero policy is a checked divisor proof; decimal text conversion is a bundled module with a named failure.

### Evidence

| Source (pinned where a checkout exists) | Mechanism observed | Bearing on Effra |
| --- | --- | --- |
| [Go specification, Integer operators](https://go.dev/ref/spec#Integer_operators) (local copy `/usr/local/go/doc/go_spec.html` lines 4940-4977, go1.26.5; generated code builds with go1.27.0) | `x / y` truncates toward zero and `x % y` takes the dividend's sign (`-5 / 3 == -1`, `-5 % 3 == -2`). For the most negative value, `x / -1 == x` and `x % -1 == 0` by two's-complement overflow. A constant divisor must not be zero; a zero divisor at run time is a run-time panic. | Native `int64` already has the wrap profile for `*`, `/`, `%`, including `MIN / -1`. Its zero-divisor behavior is an untyped panic, which Effra must not admit as an ordinary operator outcome. |
| [ECMAScript `BigInt::divide` and `BigInt::remainder`](https://tc39.es/ecma262/multipage/ecmascript-data-types-and-values.html#sec-numeric-types-bigint-divide) | A zero divisor throws `RangeError`; the quotient rounds toward zero; the remainder takes the dividend's sign. Values are arbitrary precision, so `-(2n**63n) / -1n` is `2n**63n`. | Truncation agrees with Go. `/` needs `BigInt.asIntN(64, ...)` for the one overflowing quotient; `%` cannot leave the range (its magnitude is below the divisor's) and is emitted without normalization. A zero divisor would be a thrown host exception, i.e. a defect. |
| Effect 4.0.1 [`BigInt.ts`](https://github.com/Effect-TS/effect/blob/460272d30457f4697d8b8c52cad41caccbcace08/packages/effect/src/BigInt.ts) at `460272d` (checkout `~/.cache/repo/effect-ts/effect`) | `divide` (L178-L183) returns `Option.none()` for `0n`; `divideUnsafe` (L217-L220) and `remainder` (L927-L930, documented "Throws a `RangeError`") are the raw operators. `fromString` (L850-L858) trims and delegates to `BigInt(s)`, so `" 42 "` and `"0x2a"` parse and the failure is an uninformative `None`. | Option is Effect's answer where TypeScript cannot narrow a `bigint` to nonzero. It allocates and forces a match even for `n / 2`, and Effect's own `remainder` still throws. Its parser accepts host grammar that Go's `strconv` refuses, so cross-target agreement needs an explicit grammar. |
| Go 1.27 [`strconv.ParseInt`](https://pkg.go.dev/strconv#ParseInt) (`$GOROOT/src/strconv/number.go` L111-L137, `src/internal/strconv/atoi.go` L172-L210) | Base 10 accepts an optional `+`/`-` and ASCII digits; failures are `ErrSyntax` or `ErrRange`. The digit loop returns `ErrRange` as soon as the magnitude overflows, before later invalid characters are seen. | Adopt the base-10 grammar `[+-]?[0-9]+`. Classify syntax before range on both targets so `"99999999999999999999x"` is a syntax failure everywhere rather than following Go's scan order. |
| MoonBit core `e96ede8`: `builtin/int64.mbt` L200-L220 (`+` wraps), L254-L269 (`*` "truncated according to two's complement"), L274-L296 (`/` truncates toward zero, "Throws a panic if `other` is zero"), L302-L321 (`%` keeps the dividend's sign, same panic); `builtin/panic_test.mbt` L91-L101; moonbit-docs `8d9f3ba` `next/tutorial/for-go-programmers/index.md` L582-L615 | `Int64` arithmetic wraps like Go and truncates like Go, but a zero divisor aborts. The Go-programmer tutorial presents the safe form as a guard: Go's `if b == 0 { return 0, errors.New("division by zero") }; return a / b`, and MoonBit's `if b == 0 { raise ValueError(...) }; a / b`. | Agrees with Effra's wrap and truncation profile. The guard is the idiom both languages expect the programmer to write and neither checks; Effra's checker requires it instead of trusting it, and the zero case never reaches an abort. |
| Elixir `91ee75b`: `lib/elixir/lib/kernel.ex` L484-L518 (`div/2`), L1131-L1153 (`rem/2`), L1600-L1630 (`/` operator); Erlang/OTP `516126e`: `system/doc/design_principles/secure_coding.md` L131-L134 (BEAM integer arithmetic) | Integers are arbitrary precision: overflow occurs only at several megabits and raises instead of wrapping, so there is no `MIN / -1` case. `div/2` and `rem/2` truncate toward zero (`div(-99, 2) == -49`, `rem` takes the dividend's sign) and raise `ArithmeticError` when the divisor is `0`; `/` always returns a float and raises on `0`. The typespecs are `div(integer, neg_integer \| pos_integer)` and `rem(integer, neg_integer \| pos_integer)` (L514, L1149): the contract already excludes a zero divisor, but only Dialyzer reads it, and the call still compiles. | Truncation agrees with Go, BigInt and Effra. The zero-excluding typespec is the same contract as Effra's divisor proof; Elixir leaves it advisory and turns a violation into a raised exception, while Effra makes it a compile-time requirement. Arbitrary precision is rejected for `i64` for the reason given in the first unit. |
| Decimal parsing: MoonBit core `e96ede8` `internal/strconv/strconv_int.mbt` L94-L136 (`parse_int64`, re-exported by `string/strconv.mbt` L16-L17); Elixir `91ee75b` `lib/elixir/lib/integer.ex` L308-L361 (`Integer.parse/2`) and `lib/elixir/lib/string.ex` L3140-L3159 (`String.to_integer/1`) | MoonBit's `parse_int64` is a `raise` function with distinct syntax and range errors; its default base 0 admits prefixes and `_` separators, and like Go it reports a range error mid-scan. Elixir's `Integer.parse` returns `{integer, rest} \| :error` and accepts trailing text (`"34.5"` gives `{34, ".5"}`); `String.to_integer` raises `ArgumentError`. | A typed raised failure with a syntax/range distinction (MoonBit) is the shape Effra adopts, as an effect row rather than an untracked `raise`. Effra fixes base 10 with no separators so both targets share one grammar, refuses trailing text instead of returning a remainder, and classifies syntax before range. |
| Rust std docs: [`i64::checked_div`](https://doc.rust-lang.org/std/primitive.i64.html#method.checked_div), [`wrapping_div`](https://doc.rust-lang.org/std/primitive.i64.html#method.wrapping_div), [`impl Div<NonZero<u64>> for u64`](https://doc.rust-lang.org/std/num/struct.NonZero.html) (documentation, no pinned checkout) | `/` panics on zero and on `MIN / -1`; `checked_div` returns `Option`; `wrapping_div` wraps `MIN / -1` but still panics on zero; unsigned division by a `NonZero` divisor is total and never panics. | A type-level nonzero proof is accepted prior art for total division. Effra reaches the same totality with a flow proof over immutable bindings and no wrapper type. |
| Gleam [language tour, Ints](https://tour.gleam.run/basics/ints/) and `gleam/int.divide` (documentation) | `x / 0` evaluates to `0`; `int.divide` returns `Result(Int, Nil)`. | Silently returning a value is rejected (below); Result-returning division is the Option alternative again. |
| Zig [`@divTrunc`](https://ziglang.org/documentation/master/#divTrunc) (documentation) | The caller guarantees the denominator is nonzero and that `minInt / -1` does not occur; violations are safety-checked illegal behavior (a panic in safe builds, undefined in unsafe builds). | Shows the two hazards a total operator must close; Effra closes zero with a proof and `MIN / -1` with the wrap profile. |

The Effra paths are the parser (`internal/compiler/syntax.go`, multiplicative precedence 3 and prefix operands at 4), the checker (`semantic.go` binary and `if` cases, `divisor.go`), the JS emitter (`emit.go`, per-operation `BigInt.asIntN`), the formatter (`format.go`, multiplication-star parser fact) and the bundled module loader (`bundled.go`, `i64_text.go`).

### Decision

- `*` is admitted for matching `i64` operands with signed-64 wrap: Go `int64` wraps natively and JS emits `BigInt.asIntN(64, (a * b))`.
- `/` and `%` are admitted for matching `i64` operands only with a **divisor proof**: a nonzero integer literal (optionally negated), or a local binding inside an `if` branch whose comparison of that binding with an integer literal excludes zero. The rule is uniform: evaluate the comparison with the binding at zero; if it is false, zero cannot reach the then branch, and if it is true, zero cannot reach the else branch. `if d == 0 { ... } else { n / d }`, `if d > 0 { n / d }` and `if d < 0 { n % d }` are proofs; `if d < 1 { n / d }` is not. Bindings are immutable, so the fact holds for every use in the branch, and shadowing introduces a new binding without the proof. Every other divisor, including a literal zero, is `EF150`.
- `MIN / -1` is `MIN` and `MIN % -1` is `0` on both targets: the wrap profile already chosen for `+`, `-` and unary minus, and Go's specified behavior. JS normalizes `/` with `BigInt.asIntN`; `%` needs none.
- Both targets truncate toward zero; the conformance matrix proves it with negative dividends and divisors, independently of Go (`-7 / 2 == -3`, `-7 % 2 == -1`, `7 % -2 == 1`).
- `*`, `/`, `%` bind tighter than `+` and `-`, and prefix operands (unary `-`, `run`, `fork`) bind tighter than every binary operator, so `-a / b` is `(-a) / b` as in Go and JavaScript. Truncation makes this observable at the minimum: `(-MIN) / 2` is `MIN / 2`, while `-(MIN / 2)` is its negation.
- Explicit decimal conversion lives in the bundled module `effra/i64`: `I64.format(value: i64) -> string` is pure and total (Go `strconv.FormatInt(v, 10)`, JS `String(v)`), and `I64.parse(text: string) -> i64 raises { I64ParseFailure }` is an effect operation whose failure enters the caller's row. The grammar is Go's base-10 `[+-]?[0-9]+` (leading zeros admitted), syntax is classified before range, and both targets carry the same bounded message (`invalid i64 syntax` or `i64 out of range`) without echoing the input. Range is decided on the decimal text after stripping the sign and leading zeros (digit count, then a lexical compare with `9223372036854775807` or `9223372036854775808`), so neither target calls `BigInt` or keeps an input-sized `NumError` copy for unbounded input; JS `BigInt` over long text is super-linear and engine-limited, and its throw would surface as a defect. There are no implicit conversions: an `i64` where a `string` is expected, `string + i64`, and mixed `i64`/`bool` operators remain `EF106`. The existing native host conversions `i64(n)` and `int(x)` are unchanged.

This keeps **explicit contracts**: no pure operator gains a hidden failure row and no host panic or `RangeError` can escape as an untyped defect. It makes the invalid operation **unrepresentable** rather than reported, as the 2026-10-08 abstraction direction asks. It is **zero-cost**: an admitted division lowers to the bare host operator after the guard the programmer already writes in Go, with no `Option` allocation or residual check. It reads as **Go-like** source, because the proof is the idiomatic guard. Parsing is a boundary decode with a named failure, matching the derived JSON codec's `JsonDecodeFailure` and Effect's typed decode errors.

### Rejected alternatives

- **Go's run-time panic / JS `RangeError` / MoonBit abort / Elixir `ArithmeticError`** (raw operators): a zero divisor becomes an untyped defect or a raised exception outside the effect contract, and the two Effra targets would report it differently. Elixir's zero-excluding typespec shows the right contract but leaves it advisory.
- **`/` returning `Option<i64>`** (Effect `BigInt.divide`, Rust `checked_div`, Gleam `int.divide`): sound, but every division pays a match and an allocation, including `n / 2`; the operator would need the bundled `Option` without an import; and it encodes the proof the guard already gives. A user who wants it writes `if d == 0 { None } else { Some { value: n / d } }`.
- **A typed failure in the row** (`raises { DivideByZero }` on `/`): changes the pure operator's contract, forces pure arithmetic into effect functions, and is rejected for the same reason as an implicit overflow failure in the first unit.
- **Total division with a default result** (Gleam `x / 0 == 0`): silently produces a wrong value with no contract trace.
- **Safety-checked illegal behavior** (Zig `@divTrunc`): a panic in safe builds and undefined behavior otherwise; neither is an Effra outcome.
- **Literal-only divisors**: correct but impractical; averages, page counts and rates all divide by run-time values.
- **A `NonZero` brand or refinement type** (Rust `NonZero`, GDP-style proofs): heavier than needed for this operator. A flow proof over immutable locals gives the same totality without new declarations; a brand remains an option if proofs must cross function boundaries.
- **Checking `MIN / -1` as an overflow failure** (Rust `/` panic): inconsistent with the adopted wrap for `+`, `-` and unary minus; a checked overflow profile remains a separate explicit operation.
- **`string(n)` / `i64(text)` conversion spellings**: Go's `string(int)` is a rune conversion that `go vet` flags, and `i64(...)` already names the total native-int widening; a failing parse should not share a spelling with a total conversion. **`Option`-returning parse** (Effect `BigInt.fromString`) drops the syntax/range reason a server reports.

### Execution receipts

`internal/compiler/numeric_multiplicative_test.go` runs 364 boundary cases (all pairs over `MIN`, `MIN+1`, `-7`, `-2`, `-1`, `0`, `1`, `2`, `7`, `MAX-1`, `MAX`, plus hand-written truncation, precedence and literal-only rows) through the same Effra callers on Go and JS, checks strict TypeScript declarations (`bigint` only), and shows that removing the JS normalization of `*` or `/` changes behavior. `numeric_test.go` holds the negative controls (`EF150` for zero, unproven, computed, shadowed and wrong-branch divisors; `EF106` for mixed or non-`i64` operands) while `cmd/ef/i64_text_process_test.go` runs 23 parse vectors and 5 format vectors through `ef test` on both targets with identical outcomes and messages, and `i64_text_test.go` holds the implicit-conversion refusals, per-operation retention, strict declarations and a JS grammar mutant (without the explicit grammar, `BigInt` parses `" 1"`).

## Elixir and MoonBit comparison

MoonBit fixes widths and wraps. `Int` (32-bit) and `Int64` addition, subtraction and multiplication follow two's complement, so `2147483647 + 1` is `-2147483648` (core `builtin/intrinsics.mbt:L227-L287`, `builtin/int64.mbt:L199-L269` at `e96ede8b`). Division by zero panics for `Int` and `Int64`, while `Int` `%` by zero is documented as undefined (`intrinsics.mbt:L290-L337`, `int64.mbt:L282-L310`). This corroborates Effra's explicit wrapping profile; the panic and the undefined remainder are the implicit division policies that the divisor proof above rejects. Elixir's `div/2` and `/` raise `ArithmeticError` on zero, and `/` always returns a float (`lib/elixir/lib/kernel.ex:L483-L511`, `L1600-L1625` at `91ee75bb`). Elixir integers are BEAM integers, whose arithmetic is arbitrary precision and raises rather than wraps when it finally overflows at several megabits (`system/doc/design_principles/secure_coding.md:L131-L134` at OTP `516126e9`); OTP's memory guide distinguishes small from large integers (`system/doc/efficiency_guide/memory.md:L40-L51` at OTP `516126e9`). Arbitrary precision stays rejected for `i64` because it would diverge from Go `int64`. Pins are in [PRIOR_ART](../../PRIOR_ART.md#standing-comparison-languages-elixir-with-erlangotp-and-moonbit-2026-10-09).

## Checked-overflow cost (2026-10-11, #108)

Status: a measurement spike, with no compiler or runtime change. It is decision evidence for #81 and the "Reconsidering a prior" tiebreak, not a performance claim; the benchmark-last rule (#48, #62) applies. Tov checks signed overflow in release builds and calls the check affordable. The question here is what an overflow-checked `i64` `+`, `-` and `*` costs against today's wrap in emitted Go and emitted JS, and whether checking should be the default or stay an explicit operation.

**Hypothesis (#108).** On Go, a compare-based or `math/bits` check costs at most 10% on a tight arithmetic kernel. On JS, emitted code already pays `BigInt.asIntN(64, r)` per operation, so `r === BigInt.asIntN(64, r) ? r : fail()` should cost about the same as normalization.

### Method

The code is in [`benchmarks/ovf/`](../../benchmarks/ovf/). It is a nested Go module, so the root gate never builds or times it. The kernels are hand-written. Compiling a probe program confirmed that the arithmetic, the `Option` dispatch and the defect follow the current emitter:

- JS normalizes each `i64` `+`, `-`, `*` as `BigInt.asIntN(64, (a op b))` ([`internal/compiler/emit.go` L722](../../internal/compiler/emit.go)).
- Go uses plain `int64` operators ([`emit_go.go`, the `binary` case](../../internal/compiler/emit_go.go)).
- `effra/data` `Option` becomes a generic interface with one struct per variant, matched by a type switch to an integer tag and a payload assertion (Go), or a `{ _tag, value }` object matched by `switch (o._tag)` (JS).
- A pure defect is `panic("...")` on Go and `throw new Error(...)` on JS.

Two things are stand-ins rather than emitter output:

- **Iteration and records.** The kernels `range` over a Go slice of structs and index a JS array of objects. The Go emitter has no list lowering today; self tail recursion is emitted as a `for {}` or `while (true)` loop over parameters.
- **Wrappers and temporaries.** The emitter wraps `if` and `match` in immediately invoked closures and copies operands into `efTemp` locals. The hand kernels leave both out.

The ratios below are therefore the cost of the checks on these hand kernels, not on emitted Effra programs.

| Variant | Go | JS | Status |
| --- | --- | --- | --- |
| `wrap` | `acc + (qty*price - discount)` | `asIntN` around each operation | today's emission |
| `defect` | compare-based `+`/`-` check (`b > 0 && a > MaxInt64-b`, …); signed high word of `bits.Mul64` for `*`; `panic` | the #108 form `r === BigInt.asIntN(64, r) ? r : throw` | check then defect |
| `option` | the same checks, returning the emitted `Option` interface enum, matched per operation | the same check, returning the emitted tagged object, matched per operation | check then explicit absence |
| `commaok` | the same checks, returning `(int64, bool)` | — | candidate lowering, not emitted today |
| `defect-xor` | sign-xor check `(s^a)&(s^b) < 0` for `+`/`-`, `bits.Mul64` for `*` | — | candidate check |
| `defect-div` | compare-based `+`/`-`, divide-back check for `*` | — | losing candidate, kept |
| `defect-range` | — | `r > MAX \|\| r < MIN ? throw : r` | candidate check |

There are two kernels, each over 1,024 elements from one LCG shared by both targets.

- **Accounting sum (the cost measurement):** `acc + (qty * price - discount)`. Its inputs cannot overflow. Before any timing is recorded, every variant must return the same total on both targets (`240337387745002`). A benchmark that finds disagreement fails before `ResetTimer`. A cold JS process whose result differs exits before printing its sample, which aborts the whole run without recording it.
- **Hash mix that relies on wrap (the policy comparison):** `h = h * 1099511628211 + x` from the FNV basis, using only the operators Effra admits. It is excluded from the agreement check, and only its behaviour is recorded.

The overflow controls check each variant at boundary pairs: `MAX + 1`, `MIN - 1`, `MAX * 2`, `MIN * -1`, `2^32 * 2^31`, `-2^32 * 2^31` (exactly `MIN`), `3037000500²`, and the non-overflowing neighbours. On Go, 200,000 random pairs biased toward the boundary are also checked against `math/big`; on JS, 50,000 pairs are checked against exact bigint arithmetic. Three mutants are caught: a weakened signed-high-word check, a missing negative-side `+` compare, and a JS check that returns `r` unchecked. They replay with `node benchmarks/ovf/mutants.mjs`, which the runner calls before timing and records in `mutants.txt`.

- **Go method.** `testing.B` with `b.Loop`, a package-level sink, and `-benchmem`. The primary run is `-count=10`; a second run takes one process per sample with the variant order rotated, as a noise control. The runner builds the test binary with `-gcflags=-m` and fails unless the following hold:
  - the checked helpers inline into the kernels;
  - the `Option` boxes inside the loop do not escape;
  - the disassembly still contains each check: `MULQ` for the `bits.Mul64` high word, compares, `runtime.gopanic` in the defect kernels, `IDIVQ` in `defect-div`, and `XORQ` in `defect-xor`. The wrap loop has a bare `IMULQ`/`SUBQ`/`ADDQ` and no panic path.
- **JS method.** Node and Bun. A cold sample is the first call in a fresh process, with 10 processes per variant per engine, interleaved. A warm sample comes after about 500 ms of interleaved warm-up per variant: 10 samples per variant, the order rotated per sample, and the repetition count calibrated so that one wrap sample takes about 200 ms.
- **Host.** The load rule is enforced across each whole phase:
  - A timed phase starts only when the one-minute load average is at or below 4.
  - While it runs, a sampler reads `/proc/loadavg` every second.
  - An attempt whose start, end or any reading exceeds 4 is rejected and retaken. Its samples are kept in `rejected.jsonl`, not dropped.
  - Phases are short: one interleaved Go round, one JS cold round, one warm engine run, or the single Go `-count=10` run.
  - Waiting and rejected attempts share a two-hour budget. If it runs out, the runner records every attempt, writes `ABANDONED` and exits 3, and no summary is produced.
- **Paired ratios.** Besides the ratio of medians, each sample is divided by the wrap sample taken in the same round: the same `-count` iteration, interleaved round, warm sample or cold round. This cancels slow host drift, and the paired ranges are the noise-robust statement.

Reproduce the whole run, including checks, mutants, inspection, timing and summary, with one command from the repository root: `node benchmarks/ovf/run.mjs`. It writes `benchmarks/ovf/results/<UTC stamp>/`. `OVF_MAX_LOAD`, `OVF_SAMPLES` and `OVF_LOAD_WAIT_MINUTES` override the load limit, the sample count and the load budget.

### Results

Run `20261011T174128Z` at head `29a472bb`. The host was an AMD EPYC 9554P (16 logical CPUs, Linux 6.12.93) running go1.27.0 linux/amd64 (GOAMD64 v1), Node v24.11.1 (V8 13.6.233.10) and Bun 1.4.3 (WebKit `0c06faad`). The raw samples, the checks, the `-gcflags=-m` output, the disassembly, the inspection verdicts and every load reading are in [`benchmarks/ovf/results/20261011T174128Z/`](../../benchmarks/ovf/results/20261011T174128Z/), with `summary.md` beside them.

**These numbers are provisional.** The run predates the enforced load rule described under Method. Every timed phase started at a one-minute load of 4 or below (median 3.47, maximum 3.92, after 735 s of waiting for admission), but four phases ended above 4: the Go `-count=10` run (4.09), interleaved round 8 (4.26), Node warm (5.45) and Bun warm (4.22). The widest ranges below coincide with those phases, for example Node warm `defect` at 18.93 µs maximum. A rerun under the enforced rule, attempt `20261011T184507Z` at head `8f833ab3`, found no quiet window. The one-minute load stayed between 9.16 and 91.86 for its whole two-hour budget, so it timed nothing and was abandoned ([`admission-waits.txt`](../../benchmarks/ovf/results/20261011T184507Z/admission-waits.txt)). An accepted rerun is to replace these tables.

The coarse ordering agrees between the Go `-count=10` run and the interleaved run: wrap, then `defect-xor`, `defect` and `commaok` together, then `defect-div`, then `option`. The paired ranges of `defect`, `commaok` and `defect-xor` overlap, so the data does not order those three.

Paired per-sample ratios, each sample divided by the wrap sample of the same round, median (min–max), 10 pairs each:

| Variant | Go `-count=10` | Go interleaved | Node warm | Bun warm | Node cold | Bun cold |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| defect | 2.79 (2.02–3.07) | 3.08 (1.97–3.70) | 1.48 (1.38–1.78) | 1.03 (0.88–1.22) | 1.40 (0.93–1.58) | 1.69 (0.80–2.51) |
| option | 6.69 (5.59–8.41) | 6.53 (4.10–7.54) | 1.49 (1.15–1.63) | 0.97 (0.84–1.18) | 6.18 (3.38–17.62) | 2.52 (1.22–3.33) |
| commaok | 2.74 (2.05–3.40) | 2.95 (2.02–3.41) | — | — | — | — |
| defect-xor | 2.57 (1.81–3.07) | 2.77 (1.83–3.41) | — | — | — | — |
| defect-div | 3.75 (3.00–4.58) | 4.56 (3.33–5.85) | — | — | — | — |
| defect-range | — | — | 2.98 (2.39–4.32) | 0.70 (0.58–0.97) | 1.10 (0.68–1.73) | 1.74 (1.19–2.74) |

Even the worst pairing on Go, the fastest `defect-xor` sample over the slowest wrap sample, is 1.78×.

Go accounting sum, 1,024 lines per call (10 samples each):

| Variant | `-count=10` median ns/op (min–max) | vs wrap | Interleaved median ns/op (min–max) | vs wrap | B/op, allocs/op |
| --- | ---: | ---: | ---: | ---: | --- |
| wrap (today) | 766.6 (645.3–1,045) | 1.00× | 711.8 (616.3–1,058) | 1.00× | 0, 0 |
| defect (compare + `bits.Mul64`) | 2,096 (1,981–2,188) | 2.73× | 2,196.5 (1,983–2,480) | 3.09× | 0, 0 |
| option (emitted `Option` enum) | 5,107 (4,387–6,268) | 6.66× | 4,567.5 (4,339–5,616) | 6.42× | 8, 1 |
| commaok (candidate) | 2,134.5 (1,881–2,236) | 2.78× | 2,083.5 (1,961–2,375) | 2.93× | 0, 0 |
| defect-xor (candidate) | 1,943 (1,864–1,980) | 2.53× | 1,937.5 (1,753–2,392) | 2.72× | 0, 0 |
| defect-div (losing) | 2,870 (2,558–3,131) | 3.74× | 3,129 (2,749–4,104) | 4.40× | 0, 0 |

The wrap loop is five instructions per line: two loads, `IMULQ`, `SUBQ` and `ADDQ`. Each checked line adds roughly 1.2–1.5 ns, or about 0.4–0.5 ns per checked operation. The `option` variant's single allocation per call is the final `Some` box (`convT64`). The boxes inside the loop do not escape, but the type switch and assertion on each operation still cost more than doubling the check.

JS accounting sum (10 samples each; a cold sample is one fresh process):

| Engine, regime | wrap (today) | defect (#108 form) | option (emitted `Option`) | defect-range (candidate) |
| --- | ---: | ---: | ---: | ---: |
| Node warm, µs/call median (min–max) | 7.65 (7.17–12.12) | 11.23 (9.99–18.93), **1.47×** | 11.55 (10.11–13.95), **1.51×** | 24.16 (19.56–32.93), 3.16× |
| Node cold, µs first call | 366.6 (309.5–520.0) | 499.7, 1.36× | 2,034.4 (1,617.5–5,945.7), 5.55× | 426.4, 1.16× |
| Bun warm, µs/call | 85.18 (75.58–113.57) | 92.15 (78.18–101.15), **1.08×** | 84.56 (78.45–95.71), **0.99×** | 63.25 (55.12–78.99), 0.74× |
| Bun cold, µs first call | 466.0 (348.6–684.9) | 725.8, 1.56× | 1,093.1, 2.35× | 812.3, 1.74× |

**Hypothesis verdict (provisional, from the run above).**

- **Go: refuted for the tight kernel.** The cheapest check measured costs 2.5–2.7× wrap by ratio of medians (paired 1.81–3.41×): sign-xor for `+` and `-`, and the `bits.Mul64` high word for `*`. The compare-based form costs 2.7–3.1×, and the current `Option` lowering 6.4–6.7×, against the ≤10% hypothesis. The verdict holds even at the worst pairing (1.78×), so the load excursions do not change it. The "nothing elsewhere" half was not measured; this spike has no kernel whose arithmetic is a small share of the work.
- **JS: refuted on V8; on JavaScriptCore, indistinguishable from normalization.** Warm Node pays about 47–51% over today's normalization (paired 1.38–1.78×). On Bun the #108 check is indistinguishable from today's normalization at this noise level: paired 0.88–1.22×, median 1.03×. Bun's range-compare check is faster than today's `asIntN` normalization (paired 0.58–0.97×). Bun's wrap is about 11× slower than Node's in absolute terms, which is consistent with V8 lowering `asIntN(64, a op b)` to machine arithmetic, a lowering that the check defeats (see the V8 row below).
- **Cold:** a check adds 1.36–1.56× to the first call, and the `Option` object variant 2.35–5.55×.

### What code that relies on wrap would have to change

On both targets, the hash kernel overflows at its first step (step 0: the basis times the prime). Wrap returns `1591002965706730851` on Go, Node and Bun alike. `defect` panics or throws `i64 overflow`, and `option`/`commaok` return the absent value. The overflow controls show the intended behaviour of each variant at every boundary row (`go-tests.txt` and `js-checks-*.json` in the results directory). Under a checked-by-default policy, every hash, PRNG, checksum or fixed-point mixing function written on `i64` would need an explicit wrapping operator or an unsigned type. This is Goose's answer: "modular arithmetic is what hashing, PRNGs, and bit manipulation mean by unsigned math" (`docs/goose_spec.md` L1700-L1702 at `de24a156`). It is also Zig's `+%`, Swift's `&+` and Rust's `wrapping_*`.

### Prior art

| Language (source) | Default signed overflow | Explicit forms | Lowering path |
| --- | --- | --- | --- |
| Tov `ae0f67f5` (README L185; `docs/spec.md` L23, L140; `crates/tov/src/codegen/mod.rs` L1874-L1881; `crates/tov/src/build.rs` L50-L51, L318-L319) | Traps in every build ("Tov checks for integer overflow by default; Rust's release builds don't"); traps are uncatchable bugs, not errors | `--unchecked` defines `TOV_UNCHECKED`, which wraps | C `__builtin_{add,sub,mul}_overflow` under `__builtin_expect`: an `add` plus a branch on the hardware overflow flag. A checked accumulator recursion is rewritten to a loop with 128-bit partial sums (`mod.rs` L1440-L1448), because "C compilers do this for wrapping `+` but not for a checked one" |
| Goose `de24a156` (`docs/goose_spec.md` L1693-L1706) | Debug aborts, release wraps; unsigned always wraps | — | C. The debug check is "per operation as it executes", so the optimizer may drop or regroup checked operations |
| Rust ([reference, overflow](https://doc.rust-lang.org/reference/expressions/operator-expr.html#overflow); [`i64`](https://doc.rust-lang.org/std/primitive.i64.html); documentation, not pinned) | Panics with `overflow-checks` (on by default in debug), wraps in release | `checked_*` → `Option`, `wrapping_*`, `saturating_*`, `overflowing_*` → `(value, bool)`, `strict_*` | LLVM `*.with.overflow` intrinsics, which lower to a flag branch |
| Zig ([language reference](https://ziglang.org/documentation/master/#Integer-Overflow); documentation) | Safety-checked illegal behaviour: panics in Debug and ReleaseSafe, undefined in ReleaseFast | `+%` wraps, `+\|` saturates, `@addWithOverflow` → tuple | LLVM overflow intrinsics |
| Swift ([The Swift Programming Language, Overflow Operators](https://docs.swift.org/swift-book/documentation/the-swift-programming-language/advancedoperators/#Overflow-Operators); documentation) | Traps (`-Ounchecked` removes the check) | `&+`, `&-`, `&*` wrap; `addingReportingOverflow` → `(partialValue, overflow)` | LLVM overflow intrinsics |
| Go 1.27.0 (`$GOROOT/doc/go_spec.html` L5016-L5030; `src/math/bits/bits.go` L382-L386, L470) | Wraps silently and deterministically | None. `math/bits` exposes only unsigned carry and borrow (`Add64`, `Sub64`) and the full product (`Mul64`) | Go source cannot reach the overflow flag. A signed check must be compares or sign-xor, and the `*` check must use the `Mul64` high word or divide back. This is the root cause of the Go numbers above |
| Elixir / Erlang (OTP `516126e9`: `erts/emulator/beam/jit/x86/instr_arith.cpp` L236-L242; `secure_coding.md` L131-L134) | No fixed-width overflow: promotes to a bignum | — | The BEAM JIT emits `add` then `jno` to the small-integer path on every `+`, and promotes to a bignum on overflow. It skips the test when type analysis proves the result small (L236). Every operation is checked, but the fallback is promotion, not failure |
| MoonBit core `e96ede8b` (`builtin/int64.mbt` L200-L220, L247-L269; `internal/strconv/strconv_number.mbt` L188-L192) | `Int64` wraps (verified at the pin) | No public checked API at the pin; an internal `checked_mul -> UInt64?` returns `Option`, the absence shape | The JS lowering of `Int64` was not verified |
| Gleam `52e735c8` (`changelog/v1.6.md` L232-L247; `compiler-core/src/warning.rs` L1335-L1343) | On Erlang, bignums; on JS, `Int` is a JS number, so precision is lost silently above 2^53 | A compile-time warning for literals outside the safe range only | No run-time check on JS |
| ReScript `5d47cb3a` (`compiler/core/js_exp_make.ml` L1473-L1474, L1598-L1601, L1648-L1662) | 32-bit `int` wraps | — | Each operation is normalized with `\| 0`, the same per-operation shape as Effra's `asIntN`. `*` goes through a double product before `\| 0`, so its low bits are exact only while the product stays below 2^53 |
| TypeScript / Effect 4.0.1 (`BigInt.ts` at `460272d`) | `number` loses precision silently; `bigint` never overflows | Effect's `BigInt.sum` and the other arithmetic functions are unchecked | — |
| V8 13.6 (`src/compiler/js-call-reducer.cc` L8834-L8866 at tag `13.6.233.10`) | — | — | TurboFan reduces `BigInt.asIntN(64, x)` with a constant width to `SpeculativeBigIntAsIntN`, which lets the inner `+`/`-`/`*` lower to machine `int64` arithmetic. The #108 check uses the untruncated `r` as well, so the full bigint must exist. This mechanism is inferred from the source and is consistent with the Node numbers; it was not traced |

The languages with an affordable default check (Tov, Rust debug, Zig safe, Swift) all reach a hardware overflow flag through C or LLVM. Effra's two targets cannot: Go has no signed-overflow intrinsic, and JS checks through bigint comparisons. No compile-to-host language in this set (Gleam, ReScript, Elixir, MoonBit) checks fixed-width overflow by default on its host. Elixir checks on every operation only to promote to a bignum.

The absence representation decides what a checked operation that returns an absent value costs:

| Language (source) | Absent value | Present value | Bearing |
| --- | --- | --- | --- |
| Go (idiom) | `false` in a `(T, bool)` result | `(v, true)`: two registers, no allocation | The `commaok` variant |
| Effra today (`emit_go.go` Option lowering; `emit.go`) | Go: an empty struct in an interface. JS: `{ _tag: "...None" }` | Go: an interface holding a struct (boxed once it escapes). JS: a fresh `{ _tag, value }` object | The `option` variant |
| ReScript `5d47cb3a` (`compiler/core/js_of_lam_option.ml` L35, L67-L80, L100) | `undefined` | An `Optional_block` that compiles to `v` itself where nesting allows, with run-time `valFromOption` otherwise | Unboxed: the nearest analogue to comma-ok on JS |
| Gleam `52e735c8` (`compiler-core/src/erlang.rs` L388-L392; JS snapshot `class Some extends $CustomType`) | Erlang: an atom. JS: a `None` instance | Erlang: an atom-tagged tuple. JS: a `Some` instance, one allocation each | Boxed, like Effra's JS today |
| Effect 4.0.1 (`packages/effect/src/internal/option.ts` L91-L102 at `460272d`) | A shared `none` singleton | `new SomeImpl(value)`, one allocation each | Boxed, like Effra's JS today |
| Elixir / Erlang | `:error` (an immediate atom) | `{:ok, v}` (a heap tuple) | Boxed on success |
| Rust ([`Option`](https://doc.rust-lang.org/std/option/index.html); documentation) | `None` | `Option<i64>` has no niche, so it is a tag plus a payload, scalarized by LLVM when it does not escape | Unboxed when local |
| MoonBit core `e96ede8b` (`internal/strconv/strconv_number.mbt` L188-L192) | `None` in `T?` | `Some(v)` | Representation not examined |

### Decision input for #81

- **Keep signed-64 wrap as the operator default.** Checking is not nearly free on the default native target. The check is 2.5–3× on a tight Go kernel even in the cheapest check measured, and Go offers no overflow-flag intrinsic that would change this. On Node it is about 1.5×. The "Reconsidering a prior" tiebreak therefore does not reopen the wrap profile on cost grounds. #81's explicit checked form proceeds beside `+ - *` as planned. Checked-by-default would also break every wrapping hash, PRNG and checksum written on `i64`, at their first step; that is a second reason, independent of cost.
- **Lower the explicit absent-value form directly, not through the `Option` enum.** If #81's checked operation returns `Option<i64>`, an immediately matched result should lower to `(int64, bool)` on Go. The comma-ok lowering runs at defect cost (2.8–2.9×), while the interface-enum `Option` costs 6.4–6.7× and allocates. On JS the tagged object costs about the same as the throwing check when warm, and more cold (2.4–5.6×). Escape analysis or allocation sinking would explain the warm result, but that was not verified. A raised typed-failure form was not measured; it would go through the effect lowering and is unlikely to be cheaper than comma-ok.
- **Check spellings, per target.** On Go, use sign-xor for `+` and `-` and the signed high word of `bits.Mul64` for `*`. Do not divide back: `defect-div` is slower and pays an `IDIVQ`. On JS, use the #108 form `r === BigInt.asIntN(64, r)`. The range compare is 3.2× on V8 even though it wins on JSC, and the V8 cost dominates.
- **A JS lowering opportunity independent of #81:** on Bun, a range compare is cheaper than today's per-operation `asIntN`. The semantics-preserving candidate to measure is `r > MAX || r < MIN ? BigInt.asIntN(64, r) : r`, which still wraps; `defect-range` throws and is not that candidate. Under the zero-cost-abstraction obligation this deserves its own measured candidate on both engines. It is not adopted here.

Losing variants are kept in the code and the tables: `defect-div` on Go, `defect-range` on V8, and the `Option`-enum lowering on Go.

**Gaps.**

- No run has yet passed the enforced load rule; the numbers come from the provisional run. Rerun `node benchmarks/ovf/run.mjs` when the host is idle.
- There is one host, amd64 only; arm64 Go was not measured.
- There is no kernel where the arithmetic is a minor share of the work, so the "nothing elsewhere" half of the hypothesis is open.
- No typed-failure (`raises`) variant was measured.
- The V8 mechanism is inferred from the source, not traced.
- MoonBit's JS lowering of `Int64` was not verified.
