# Portable i64 arithmetic

Status: adopted implementation direction, 2026-10-08. This is a source-backed design record and implementation prerequisite. It does not claim that arithmetic is implemented, that the Foldkit corpus runs, or that any benchmark result exists.

## Question and current boundary

Effra already admits `i64` data and emits JavaScript `bigint` declarations, but the checker currently accepts `+` only for strings. Its binary-expression guard admits matching primitive `bool`, `string` and `i64` values for equality, while `+` remains string-only; see [`internal/compiler/semantic.go` around binary expression admission](../../internal/compiler/semantic.go). [`internal/compiler/syntax.go`](../../internal/compiler/syntax.go) already checks positive integer tokens with `strconv.ParseInt` and reports `EF001` when a token exceeds the accepted range; general arithmetic, unary-minus/minimum-value handling and cross-target normalization remain unsupported. Representation is therefore not arithmetic support. A counter-specific enum, a TypeScript reducer, or an unchecked host helper would bypass the language boundary.

The first finite unit covers signed `i64` addition, subtraction, unary minus, comparisons, equality and literal-range checks. Multiplication, division, remainder, unsigned widths, floating point and general numeric conversions remain separate questions.

## Primary source comparison

| Pinned source and inspected path | Mechanism observed | Effra decision and limitation |
| --- | --- | --- |
| [Go specification: Integer overflow](https://go.dev/ref/spec#Integer_overflow), [Constants](https://go.dev/ref/spec#Constants) | A value of a signed integer type has fixed width; run-time signed arithmetic is deterministic two's-complement overflow. Constants are checked for representability before assignment or compilation. | Use Go `int64` as the native profile and signed 64-bit wrapping for admitted operations. Check literals before emission and ensure constant-only expressions cannot leave Go with a compile-time overflow that JavaScript accepts. The source rules do not choose Effra's cross-target policy by themselves; the wrapping choice is an explicit Effra decision. |
| [ECMAScript `BigInt.asIntN`](https://tc39.es/ecma262/multipage/numbers-and-dates.html#sec-bigint.asintn), especially the `asIntN` abstract operation | JavaScript `bigint` has arbitrary precision; `BigInt.asIntN(64, value)` maps a bigint to a signed 64-bit residue. JavaScript does not silently coerce bigint and number arithmetic. | Emit bigint at the public JS boundary and normalize every admitted arithmetic result with `BigInt.asIntN(64, ...)`. Reject number/bigint mixing. This keeps the JS representation honest while explicitly imposing Effra's fixed-width profile. |
| Pinned [Effect 4.0.1 `Schema.BigInt`](https://github.com/Effect-TS/effect/blob/460272d30457f4697d8b8c52cad41caccbcace08/packages/effect/src/Schema.ts#L3101-L3120) and [`BigInt.sum`](https://github.com/Effect-TS/effect/blob/460272d30457f4697d8b8c52cad41caccbcace08/packages/effect/src/BigInt.ts#L80-L150) | Effect validates an existing bigint and exposes ordinary dual arithmetic functions. Its schema is a data boundary; its math functions do not establish a fixed-width Effra policy. | Keep arithmetic as an ordinary checked Effra operator with no service or hidden failure row. A TypeScript/Effect consumer sees `bigint`; it must not be mistaken for an Effra `i64` unless the adapter states the width and normalization policy. Effect's safe bigint division returning `Option` is useful follow-on prior art, not part of the first unit. |

The inspected Effra paths are the checker and emitter seams (`internal/compiler/semantic.go`, `internal/compiler/emit_go.go`, `internal/compiler/emit.go`) plus the existing Go/JS conformance tests (`internal/compiler/go_backend_test.go`, `internal/compiler/compiler_test.go`). No arithmetic implementation is present in the current tree.

## Ordinary target idioms and choice

Ordinary Go writes an `int64` value, uses `+` or `-`, and returns an `error` only when the application chooses a checked domain rule. It does not need an arithmetic DSL. Ordinary TypeScript uses `bigint` operators or Effect's `BigInt.sum`/`BigInt.subtract`; it cannot mix `number` and `bigint`, and arbitrary precision means a width contract must be visible at the boundary. Effra adopts the readable Go expression shape while making the cross-target width rule explicit in checking and JS lowering.

The chosen profile is signed 64-bit wrap on each admitted addition, subtraction and unary operation, with `BigInt.asIntN(64, ...)` in JS and typed `int64` operations in Go. Comparisons and equality operate on the normalized profile. Literals, including the minimum negative value, are range checked before either backend runs. Pure operators add no services, failures or ownership behavior. Divide-by-zero and checked arithmetic errors belong to later explicit operations rather than an implicit operator failure row.

This fits **Go-like simplicity through regular abstractions** because callers use ordinary expressions and one target-neutral primitive rule. It fits **explicit contracts and clear guardrails** because width, literal bounds and mixed-type rejection are visible. It preserves **native Go server programs** and **honest target capabilities** while keeping the JS declaration as `bigint`. The tradeoff is that silent wrapping can surprise domain authors; a checked domain operation must be an explicit library function and cannot be inferred from a plain operator. It also spends a small compiler/lowering cost on per-operation JS normalization to protect cross-target behavior.

## Rejected alternatives and counterevidence

- JavaScript `number` is rejected for `i64`: its precision boundary cannot represent the full signed range and would make the existing bigint declaration dishonest.
- Unchecked arbitrary-precision bigint is rejected as the Effra `i64` operator policy: it would diverge from Go `int64` and make the same source produce different values.
- An implicit overflow failure is deferred: it changes the pure operator's failure row and would hide domain policy in a primitive. A later checked arithmetic operation can add a named failure explicitly.
- Moving the counter update into TypeScript or encoding it as an enum is rejected: it would test a host workaround rather than Effra arithmetic and would not prove the ordinary language boundary.
- The policy remains revisable if a required Go protocol, a pinned JS consumer or a measured application shows that wrapping cannot be made explicit enough, or if a future unsigned/checked numeric profile needs a distinct contract. Go's constant rules and JavaScript's arbitrary precision are counterevidence against treating a single host's default behavior as universal.

## Finite execution required

The prerequisite closes only after two unrelated Effra callers run on both Go and JS: a counter/domain update and a server quantity or accounting function. The suite must include maximum-plus-one, minimum-minus-one, nested arithmetic, negative literals, constant-only expressions, mixed string/integer and bool operands, out-of-range literals, and a strict TypeScript consumer that sees `bigint`. A causal mutant that removes JS normalization and a control that leaves a Go constant expression to the compiler must fail. Each receipt records source, compiler, toolchain, target, generated declarations, raw failures and full-gate status. Until then this document is research and a queued implementation contract.
