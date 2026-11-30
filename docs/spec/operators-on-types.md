# Operators on user types

Status: **DRAFT, prototype only** (OPS-ON-TYPES-PROTO, wf10, 2026-11-30). The prototype is on branch `ops-on-types-proto`, in the Go route only (`internal/sketch/check/opsontypes.go`, five lowering hooks). It does not land until the owner decides. This page is design A of the OPERATORS-BY-CONTEXT research report.

## The rule

`a + b`, `a - b`, `a * b` and `-a` on a type whose built-in operators do not apply are allowed only when the type takes part in arithmetic of its own accord. Its own declaration names, in its `implements` clause, an operation type that has the operation the operator maps to, with the right shape. The operator is then a direct call of the function that provides that operation. The call is pure, cannot fail and is resolved statically from the operands' types.

The language fixes the table of operators and operations: `+` Add, binary `-` Sub, `*` with two operands of one type Mul, unary `-` Neg, and `*` with a scalar on the right Scale. These are names of the **language**, as Kotlin fixes `plus`, `minus` and `times`. The checker reads them by name and shape in any operation type the type declares, never by a std package. NORTH_STAR Owner rules: "No checker rule, lowering, optimizer, cache or tool decides by a std name or by std membership". Std `ops` (`ops.Add`, `ops.Sub`, `ops.Mul`, `ops.Neg`, `ops.Scale[S]`) is an ordinary library. It exists so that generic code has something to name (`[T ops.Add]`), and a module may declare its own `type Plus { Add(b Self) Self }` and get `+` from it (prototype: `pos/`, `Cents implements Plus`).

```
type Vec { X float64, Y float64, Z float64 } implements ops.Add, ops.Sub, ops.Mul, ops.Neg, ops.Scale[float64]
func Add(a Vec, b Vec) Vec { Vec{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }   // unchanged
let corner = from - horiz*0.5 - vert*0.5 - w
```

## Checker rules

1. **Admission by declaration.** Let `T` be a named type that is not defined over a basic type, or a type parameter whose constraint is a method set. `a ⊕ b` on `T` resolves only through an operation type in `declaredOps(T)`: `T`'s own `implements` clause, closed over includes, or a type parameter's constraint. A function that merely happens to be named `Add` does not give `T` a `+` (negative n1). A function claim written in another package does not either (negative n3; such a claim is already S108 "a function claim is written in the contract's package"). So `T` has one meaning of `+` everywhere, and only `T`'s package can give it one: this is an orphan rule.
2. **Shape.** The operation with the table's name must have this shape. Add, Sub and Mul are `(b Self) Self`, Neg is `() Self`, and Scale is `(s S) Self` with `S` identical to the right operand's type. A literal on the right takes `S`, as a literal takes the other operand's type (Operators 2). Only `*` takes a right operand of another type, and only on the right. Nothing converts implicitly.
3. **Pure and total.** The operation has no `needs` and no `fails`, so its provider has neither (Methods 4: a provider may require less, never more). An operator never charges a row, never fails and never hides a capability.
4. **Never mapped.** `== != < <= > >= && || ! / % & | ^ &^ << >>`, unary `+` and `^`. Equality stays generated (196d) and order stays a `cmp.Order[T]` value. A value of an operation type has no static type to resolve by, so it has no operators. Basic types and types defined over them keep their built-in operators. `duration` keeps types.md Operators 4.
5. **Lowering and records.** The checker makes the call `a.Op(b)` (Methods 1) and records it as `Info.Operators[x]`. `x op= y` is recorded as `Info.OperatorAssigns[s]`, the assignment `x = x.Op(y)`. Every reader lowers the call: Go text, Go IR, monomorphised copies (`CopyInfo`), the evaluator and the native IR. The operands are evaluated once, left then right, as the call's would be.

## Diagnostics (prototype texts, `neg/` in the unit directory)

| Case | Code | Text |
|---|---|---|
| no operation type (n1) | S108 | `operator + is not defined on P: P declares no operation type with Add(b Self) Self; write implements ops.Add on P, or call a function` |
| impure or failing operation (n2) | S106 | `operator + on Money is pure and cannot fail: Checked.Add has a fails or needs clause; call it by name` |
| declared outside the package (n3) | S108 | `operator + is not defined on geo.V: geo.V declares no operation type with Add(b Self) Self; write implements ops.Add on geo.V in package geo, where V is declared, or call a function` |
| `duration * duration` (n4) | S108 | `operator * is not defined on duration` (unchanged) |
| mixed types (n5) | S108 | `operator * is not defined on Vec and int: Vec declares no operation type with Scale(s int) Self; write implements ops.Scale[int] on Vec (ops.Scale[float64]'s Scale takes float64), or call a function`; `operator * takes the scalar on the right: write v * 2.0 (the operation Scale of Vec)`; `mismatched types Vec and float64: only * takes an operand of another type (the operation Scale)` |
| operation-type value (n6) | S108 | `operator + is not defined on Area, an operation type: an operator resolves by its operand's static type, and a value of Area has none; call the operation` |
| clause with a failing provider | S106 | `Decimal does not implement ops.Add: Decimal.Add can fail with {Overflow}, wider than {}` (existing Interface assignability 1) |

## Refused for good

Operators chosen through `with` or a context. New operator symbols. Implicit conversions, including a left scalar (`2.0 * v`). Operators on a type from outside its package. User `==` and `<`. Fallible or capability-using operators. Several meanings of `+` for one type: a second meaning is its own type, as `counter.Digit` already is.

## Open questions, answered

- **Mixed operands.** Only `T * S` is allowed, through `Scale[S]` on the right. `S * T` is refused, and the refusal names the swap. A scalar division `v / s` is not mapped; write `v * (1.0 / s)`. A type may claim several `Scale[S]` instances; a literal takes the one it fits, and two that fit are ambiguous (the real unit makes that S108).
- **Compound assignment.** `x op= y` is `x = x op y` with the same resolution (prototype: `sum += Trace(…)`, `*through *= d.Albedo`). The prototype reads the target twice, so it allows only a variable, a field path or `*p` and refuses any other target. The real unit evaluates the place once, as the built-in `op=` does.
- **Allocation.** An operator call may allocate exactly as its function does. Ergo has no allocation effect (Owner rules: no `needs mem.Alloc`), and an operator is no different from a call. Inspection (`ergo inspect copies`) reports it at the operator's site.
- **Generic code.** `func Sum[T ops.Add](xs []T, zero T) T { … s += x … }` works today (prototype `pos/`). `ops.Add` names `Self`, so it is only a constraint (Interface assignability 8 and 9), and the body is monomorphised to direct calls.
- **Laws.** A law is written with the operator, beside the type: `law CentsAddCommutes(a int64, b int64) { Cents{n: a} + Cents{n: b} == Cents{n: b} + Cents{n: a} }`. It runs today (`pos/`). `ops.Add` itself claims no algebra, since float addition is not associative. A claim that holds becomes its own operation type with its laws (`ops.Monoid { ..Add, Zero() Self, law Associative … }`). A rewrite law over `+` applies only with a ledger entry (Laws 14).
- **ergo fmt, lints, evaluator.**
  - `ergo fmt` needs nothing: the syntax is unchanged.
  - Lint `operator-call` (precise, `ergo fix --lint`): rewrite `Add(a, b)` into `a + b` when `T` declares the operation, so a claimed type has one spelling.
  - The evaluator (`compiler/eval`) must read `Operators` and `OperatorAssigns` and evaluate the call. This is untested in the prototype: the laws in `pos/` and in the ray tracer passed under `ergo test`, but this unit did not check which engine ran them.
- **Refinement and money.** `Duration * Duration` stays S108: `duration` is basic, and no package can declare an operation on it. A type defined over a number keeps its built-in operators and cannot claim them (rule 1 excludes basic-based types). A refined record gets its `where` from its own constructor, so an operator adds no hole. Money (`std/decimal`) cannot have `+`, `-` or `*`, because each can overflow (rule 3); only `-d` (Neg) ports. Whether `try a + b` should one day cover a fallible operator is left to the owner; this draft says no.

## The other two spellings of the table (for the owner)

- **An exception on the written list.** Keep std `ops` and add "the operator table names std `ops`" to the owner rule's list of exceptions. Cost: the first std name with language meaning, which reverses the 2026-11-12 rule. Diagnostic: `operator + is not defined on P: P does not implement ops.Add`.
- **A prelude.** Put `Add`, `Sub`, `Mul`, `Neg` and `Scale[S]` in the prelude, like `Closer`. Cost: five more predeclared names, and it reverses NO-PRELUDE in the plan. Diagnostic: `operator + is not defined on P: P does not implement Add`.
- **Shape, not name (chosen).** The table is language; any operation type with the right operation qualifies. Cost: a reader looks for "which declared operation type has `Add`" rather than one name. Diagnostic: the n1 row above.

## The real unit (what the prototype stands in for)

- `compiler/check/expr/assign.ergo` (binary and unary rules near the two `operator … is not defined on` sites): the five rules above, `declaredOps` by shape, and the S106 and S108 texts. `typer.ergo` and `call.ergo` make and check the call once. Records go into the Ergo checker's facts (`check/lowerfacts`) as `Operators` and `OperatorAssigns`.
- `compiler/lower` (IR): lower a recorded operator as the call, and `op=` with a place evaluated once. `compiler/nativelower` then needs nothing: it sees a call, which inlines like any other.
- WASM: nothing beyond the IR.
- `compiler/eval/compile_expr.ergo` and `ops.ergo`: evaluate the recorded call.
- `compiler/lint`: the `operator-call` rule and its fix. `compiler/format`: nothing.
- Docs: types.md Operators (a rule 6 pointing here), Methods 4, the stdlib.md `ops` entry, GLOSSARY "operator operation", and a decisions.md entry.
- Tests: law-style properties (an operator and its written call agree on generated operands for every row of the table, under both lowerings), fixtures for each diagnostic, and the mutants: shape check off, purity check off, orphan check off, left scalar admitted, `op=` evaluating the place twice.
