# Types

Definitions of every term used here are in the [glossary](../../GLOSSARY.md). Each section carries its status.

Types are nominal. Two named types are identical only when they are the same declaration. Which value goes where is one relation, [Assignability](#assignability).

## Assignability

Status: **checked** by `internal/stage0/check` and **lowered**.

1. **The clauses, in Go's order.** A value of type `V` is assignable to type `T` by the first clause that holds, which records the implicit conversion:
   1. `V` and `T` are identical. No conversion.
   2. `V` and `T` have identical underlying types, at least one has no name, and neither is a type parameter (declared types, basic types, and type parameters have names; inline slice, `Map`, function, and tuple types do not). No conversion.
   3. `T` is an operation type and `V` implements it ([Interface assignability](#interface-assignability)), whatever `V`'s name (`ConvOperations`, or none if `V` is an operation type). Check implementation before checking whether `V` holds a resource crossing into `T` ([resources.md](resources.md) R22; `Task` is one, [Task ownership](#task-ownership)).
   4. `V` is a variant of union `T` (`ConvVariant`, [Unions](#unions) 2), a row value whose error types are all variants of `T` (`ConvRow`), or a declared union whose variants are all variants of `T` (`ConvWiden`).
   5. `V` and `T` are function types with identical parameters and results, `V`'s `fails` and `needs` rows are subsets of `T`'s, and at least one has no name ([Function values](#function-values) 1). No conversion; a slot row keeps its Go type.
   6. `V` is a machine `type X machine[S, E]` and `T` is `Machine[S, E, O, F, R, W]` with `O`, `F`, `R` from `step` and `W` from `work` and `exit` (`ConvMachine`, [Prelude types](#prelude-types)). A machine whose `initial` takes an input `I` converts to `InputMachine[I, S, E, O, F, R, W]` and never to `Machine`. Any other `Machine` instance is S108 naming the step's output and rows. Check this clause after clauses 1–5.

   Nothing else is assignable (S108). Distinct named types not related by clause 3, 4, or 6 require an explicit conversion ([Conversions](#conversions)); the diagnostic names one only when it exists.
2. **Every site.** One relation governs every assignment site: `let` (single and per-element multi-name `let`), arguments, results, pattern types, composite literal fields and elements, `==`/`!=` operands (one into the other's type), and `context` values.
3. **Comparison through operations.** A value implementing an operation type is not that type until assigned, so `s == Count(1)` with `s Store` is S108; assign it first.
4. *Prior art:* Go's `assignableTo` clauses 1–3; Rust newtypes convert explicitly.

## Bindings

Status: **implemented** for slices and Maps.

1. **Every value is a value.** A slice and a `Map` are values, like `int` and records: a binding, field, element, argument, capture, and value sent to a task each hold their own. A write through a `let mut` root or borrow (`m[k] = v`, `xs[i] = v`, `p.f[k] = v`, `Append`, `Delete`, `Put`) affects that root alone, never another binding, package `let`, field, element, argument, closure capture, or task ("Maps and slices are values: copy where two bindings would share, elided when the source is new or dead"). `Append` and `Delete` leave their argument unchanged ([stdlib.md](stdlib.md#v1-packages-task-scope-queue-and-slice)). **Slice bounds.** `s[lo:hi]` requires `0 <= lo <= hi <= len(s)`; `hi > len(s)` is a defect even within Go capacity, because spare capacity is not part of a value.
2. **Lowering.** Slices and `Map`s lower to Go slices and maps, copying deeply where a write could be observed through another binding (stopping at unions, `Option`, and function values). Copies are elided when the source is fresh: literals, fresh call results, dead unshared locals (move on last use, including loop-carried `buf = b` rebindings), in-place `p = p.Append(x)`/`Delete(k)`/`Put(k, v)`, read-only uses (`len`, `==`, interpolation, `Get`, returns, immediate non-mutating reads), `//ergo:owned` consumed arguments, `slices.Slice` views (copying only the window), and pure non-failing rebinding hand-over `p = f(…, p, …)` (including `own-catch`, `own-parts`, `own-update-self`, `own-read`, and `own-reslice`). An owned parameter is copied by its caller when not fresh/dead, and indirect calls go through a copying wrapper.
3. **Unchanged.** `for` over a slice or `Map` keeps Go's rules ([Loops and len](#loops-and-len) 1). Captured scalar `let mut` bindings follow [Function values](#function-values) 3.
4. *Prior art:* Swift CoW; Hylo mutable value semantics; Gleam/Elixir/ReScript immutable collections; Rust borrow checker.

## Task ownership

Status: **implemented**. `Task[T, E]` and `tasks.Set[E]` declare `Close()` and follow resource rules ([resources.md](resources.md) R1, [runtime.md](runtime.md#tasks) 3): a returned `Task` is owned, and a slice or `Map` of tasks is a resource (R10, R34).

1. **Running code.** An owning `with` value holds no `Task` or `tasks.Set` (S108).
2. **Frame scope.** Calls needing a frame scope (`task.Go`, `scope.OnExit`, owning `with`, context `with`) outside a function body in a package `let` are S108, except inside a package `let`'s trailing block or function literal. A named `context` entry may take a running result directly from its provider call without running temporaries in its operands.
3. *Prior art:* Rust `JoinHandle` and `JoinSet`; Swift `~Copyable`; Elixir runtime `Task` ownership.

## Basic types

Status: **implemented** (`bool`, `string`, `int`..`int64`, `uint`..`uint64`, `float32`, `float64`, `complex64`, `complex128`, `duration`, `byte`, `rune`).

1. `string` holds bytes decoded from its literal ([grammar.md](grammar.md#literals)).
2. Integer types have Go's sizes. Unsigned arithmetic wraps, and signed arithmetic past its type is a defect ([Integer overflow](#integer-overflow), whose Status says what is built); constant overflow is S108 (rule 7).
3. `bool` is the type of comparisons and `if` conditions.
4. `duration` is a predeclared basic type usable in all type positions.
5. Composite types: slices `[]T`, fixed arrays `[N]T` ([Arrays](#arrays)), maps `Map[K, V]`, `queue.Queue[T]` ([runtime](runtime.md#channels)), function types, tuples ([Tuples](#tuples)), and `Option[T]`. Ordered types belong to `ordered` ([Generics](#generics) 2); explicit orders pass `cmp.Order[T]` ([stdlib](stdlib.md#slices-maps-and-cmp) 11).
6. **Literals are typed where they appear** (196u). A literal takes its expected type from: a written `let` type, a parameter (after typed arguments fix type parameters), a return/tail, a record field, a slice element, a `Map` key/value, the other operand of a binary operator or `..` (including untyped generic composite literals such as `f() == Some{Value: A}`), an assignment target, an index/slice bound (`int`), and a constant `case` (subject's type). Integer literals fit integer or float types; float literals fit float types only; rune literals fit integer types; string literals fit string types; an integer literal is never a `duration` (S108 "an integer literal is not a duration: write a duration literal such as 5s"). Without an expected type, literals default to `int`, `float64`, `rune`, `string`, `duration`, and `bool`. Incompatible literals are S108 naming the form to write ("a float literal takes only a float type, not int; write 2").
7. **A name has one type.** A package-level `let` has one type and never converts implicitly (S108 "Limit is int; write int8(Limit) or declare Limit int8"). Constant expressions evaluate step by step, and each typed step must fit its type (S108 "the constant 200 overflows int8"). A literal fits its type after its sign, parenthesized or not (`-128`, `-(128)`). Ergo has no untyped constants (196u).
8. **The closed world** (196d). `any` is not a type: using it as a type or constraint is S104 "Ergo has no any; use a type parameter or a union", except ending an unconstrained parameter group before a constrained one: `[E any, K comparable]` ([grammar.md](grammar.md#declarations) 3). `error` is not a constraint (S104). There is no `reflect`; equality is generated from declared types ([Operators](#operators) 1).
9. **Text form.** Every basic type interpolates via `"\(x)"` as Go's `%v` prints it, including `complex` and `duration` ([grammar.md](grammar.md#literals), Strings 5).

## Zero values and definite initialisation

Status: **implemented** for rules 1–3, 5, and 6 (196b).

1. A type is *defaultable* if it has a valid zero value: basic types (and types defined over them), slices, `Map`s, `[N]T` over defaultable `T`, fieldless records, and tuples of defaultable types. Records with fields, unions, capabilities, function types, `Task`, resources, borrows, and arrays/tuples holding any of them are not defaultable.
2. **No implicit zero.** A record value is built only by a literal naming every field (keyed or positional) or a record update ([Structs](#structs) 3). A keyed literal omitting any field is S108 listing all missing fields and fixes: "Walk{…} does not set Retries: a record literal names every field; write Retries: …, or copy it from a value with Walk{..v, …} (types.md, Zero values 2)". `go.Error{}` is the nil Go error ([interop](interop.md#go-errors) 1, 3). *Prior art:* Rust E0063.
3. A variable of a non-defaultable type must be initialised before use (`let p Payment` is S108 "let p of type Payment needs a value: Payment has no zero value (types.md, Zero values 3)"). Basic types, slices, and `Map`s keep their zero values (`0`, empty slice/Map). Outside its declaring package, a record with unexported fields triggers S114 first (rule 6).
4. Designed: operations that invent zero values require a defaultable element type; libraries return `Option`.
5. There is no `nil` anywhere in the language.
6. **Construction authority.** Outside its declaring package, a record with an unexported field ([grammar.md](grammar.md#visibility)), a defined type over it (`type M lib.Q`), or a composite holding it by value is neither defaultable nor literal-constructible. Composite literals (keyed, positional, empty), record updates (`lib.Q{..q, N: 2}`), and implicit zero values (`let q lib.Q`, `(lib.Q, int)`, `Box[lib.Q]`) are S114 outside the package: "a literal of lib.Q builds a new value: lib.Q has an unexported field, so only package lib builds it; use lib.ParseQ" (naming up to three exported constructors returning that type). Keyed enclosing literals omitting such a field are S108 (rule 2). Allowed outside: exported constructors, conversions between a defined type and its base, exported field reads, patterns, copies, and enclosing literals/updates that set the field. A property parameter of such a type is S108 outside the package unless a `New<T>` constructor exists ([runtime.md, Tests](runtime.md#tests) 6). `check.Constructible(t, from)` and `check.Buildable(t, from)` expose constructibility and unprivileged buildability (e.g. `[]lib.Q{}` is Buildable but not Constructible). Inside the declaring package, rules 1–4 still forbid implicit zero values of records with fields.

## Structs

Status: **implemented** (rules 1–4, 7–8); rule 5 is resource ownership's; rule 6 is **designed**.

1. Field names in one struct are distinct (S108). A field and a function on the type ([Methods](#methods)) may share a name: `x.f` reads the field first (196m).
2. Composite literals are all keyed or all positional (S001). **A literal mirrors its pattern:** only a one-field record may omit the key (`Id{"42"}`, [rows.md](rows.md#totality), Totality 1); a positional literal of 2+ fields is S108 "a record literal names its fields, Order{F: v}; only a record of one field may omit the key", and `ergo fix` inserts keys. A positional literal of a one-field record lists 1 field (S108 "a positional literal of T lists all 1 fields, not N"). Go structs and defined types over records keep positional syntax. Keying a one-field record (`Some{Value: v}`) triggers lint `one-field-key` (L178); redundant type arguments on generic literals (`Some[int]{4}`) trigger `redundant-type-args` (L179). Keyed literals set each field once (S108) and name only declared fields (S104). **Fieldless records are bare:** `Pending` is its value, `Pending{}` is S108 "a record with no fields is written bare: Pending", and a bare name of a record with fields is S108 "Paid has fields; write Paid{…}". **Machines are bare:** `Counter` is its value, and `Counter{}` is S108 "a machine is written bare: Counter" ([runtime.md](runtime.md#machines-and-actors) 8).
3. Field values must be assignable to field types (S108), with failures handled (S105). Nested composite literals must write their type ("missing type in composite literal; write S{h: 1}") except as elements of array/slice/map literals or map keys (Go spec, "Composite literals"; round 17 C1). *Prior art:* go/types reports "missing type in composite literal".

   **Record update** ([grammar.md](grammar.md#expressions) 11): `T{..base, F: v}` copies `base` with named fields replaced, obeying `T`'s literal visibility, authority, and field rules. `T` must be a record (inferring type arguments from expected type then base); `base` must be a record (not a union, S108). Same-type updates must name >= 1 field (S108 "a record update names at least one field; the copy is w itself"). **Spread:** when `base` has another record type `S`, every unmentioned field `G` of `T` is copied from `S.G` only if both share the same origin declaration (same generic record or same `..R` include) and type; otherwise S108 at the base per field ("AtLimit{..c}: Counting has no Reached; name it: Reached: …", "), has it from another declaration (", or type mismatch). Extra fields of `S` are dropped, so projection needs no named fields (`Visit{..p}`). Base evaluates once first, then fields left-to-right. Laws: `T{..b, F: x}.F == x`; unmentioned fields equal `b`'s; sequential updates commute on distinct fields and overwrite on the same field.
4. A struct cannot contain itself by value, directly or via structs/tuples (S108 "A contains itself by value with B"); recursion behind a union is allowed. Generic types are rejected only if every instantiation or an explicit cycle (`P[int]`) closes a loop.
5. A struct with a resource field is itself a resource ([resources.md](resources.md#what-is-a-resource)).
6. Designed: struct embedding is allowed only in `context` and interfaces; value semantics apply to copies ([Bindings](#bindings)).
7. **Included record** ([grammar.md](grammar.md#declarations) 4). `..R` in a record or inline variant includes `R`'s fields in order at that position. `R` must be a record with fields in this package (possibly instantiated, `..Page[T]`); other types or empty records are S108 ("drop the member"). Field names must be unique after inclusion (no duplicate/diamond names, S108), with no inclusion cycles (S108, rule 4). Included fields keep their origin (`check.Field.Origin`) for spreads and act as ordinary fields everywhere (`..` in patterns stays S001); lowers flat. *Prior art:* ReScript record spread; Elm extensible records ("any record with these fields").
8. **Layout.** Field layout is unspecified; the run build orders pointer-bearing/unknown-layout fields first and pointer-free fields by alignment to minimize collector scanning.

## Unions

Status: **implemented** (196b).

1. **Types by member shape.** Fields make a record, operations/laws an operation type, `=` a union, and `type N T` a defined type. A union lists >= 1 variants (records or unions of this package, flattened as a set). Union cycles are S108 ("Loop2 lists Loop1, which lists Loop2 again: a union that lists itself has no variants"). Non-record variants in the package are S108 ("a union variant is a record declared in this package; Store is an operation type"), and foreign records/unions are S108 ("a union's variants are records of its package; wrap timeout.Expired: type E = … | Expired{ Cause timeout.Expired }", 196b; [diagnostics.md](diagnostics.md#s108-type-or-declaration-misuse)). Inline variants (`Declined{ Reason string }`, `Name{}`) declare package-scope records; generic inline variants take the union's type parameters mentioned in their fields in declaration order. Duplicate variants are S108. Single-existing-type unions are aliases (rule 7).
2. A variant is assignable to every union listing it, and a union `U` is assignable to `V` if all of `U`'s variants are in `V` (clause 4; else S108 "cannot use AB as C …: AB may hold A2, which C does not list").
3. A union has no zero value.
4. `match` narrows a union to its variants ([rows.md](rows.md#totality)). `case A as a` where `A` is a union of the subject's variants covers all of `A`'s variants; duplicate arms are "unreachable" S108. Such a test is a case of its own: nested in a record or tuple pattern, or in a match on several subjects, it is S108 "a test of A, a union of the subject's variants, is a case of its own: case A as x:".
5. Variants receive an unexported per-union marker method in Go; since Ergo has no receivers (196m), no source name collides.
6. **Lowering.** Non-generic unions with non-generic record variants (not all error types, not recursive by value, not in Go externs) lower to flat value structs (tag + shared typed slots or per-variant slots) when <= 32 B and <= 4 Go fields at every level, or <= 128 B if no call/value carries them; generic unions of two variants where one is empty and one holds a single `go.Ref` lower as a nilable pointer; all others lower as sealed Go interfaces.
7. **Aliases.** A union of one existing type (`type EditActor = actor.Actor[…]`) is an alias for that type with no conversion. Self-cycles are S108 ("the alias A names itself"), and alias type parameters are S108.
8. **Algebraic data** (**designed**). Every user union shares the same shape-based representation, inlined combinator definitions, and law-verified fusion as `Option`, and Go boundary adaptation (e.g. `(T, bool)`, nilable pointers, `errors.As`) applies to "Any union of the shape" (two variants: one empty, one single non-nilable `go.Ref` field).

## Defined types

Status: **checked** and **lowered**.

1. `type N T` defines a nominal type over `T` (a basic, slice, `Map`, function, tuple, or record type, including instantiated/variant records). `N` is distinct from `T`, crossing via explicit conversion or clause 2 assignment when `T` is unnamed. Defining over a type parameter, itself, an operation type, a union, or a `Task`-holding type is S108 ("a defined type is over a basic, slice, Map, function, tuple or record type, and Store is an operation type; use Store directly").
2. Defined types over tuples destructure like tuples; defined types over records keep braces.
3. Operations (arithmetic, comparison) inherit from `T`.
4. A defined type over a record named in an error row is a distinct error type; constants of a defined type keep that type.
5. Values defined over basic types interpolate as their base; others have no text form.

## Tuples

Status: **checked** (196t).

1. `(A, B, …)` has >= 2 elements and is structural.
2. Tuples are read only via patterns (`let (a, b) = t`, `for (k, v) in …`, `case (A, _):`); there is no `.0`.
3. A function has one result (which may be a tuple); `let q, r = e` destructures a tuple (including defined-over-tuple). Tuple elements never implicitly convert on assignment; single-line returns suggest destructuring and reconstructing.
4. Comparable and defaultable iff all elements are; has no operations.
5. *Prior art:* Gleam/ReScript/MoonBit tuples; Go multi-returns replaced by `fails`.

## Arrays

Status: **implemented** (196y). Go `[N]T` maps to Ergo `[N]T` when elements hold no slice or `Map`.

1. **Type.** `[N]T` is a fixed array of `N` (`0 <= N <= 2147483647`) elements of `T`; non-literal/negative lengths are S001 ("expected \"]\" or an integer length"), larger lengths S108, `[...]T` S001. Identical iff `N` and `T` match. Defined types may wrap arrays.
2. **Literal.** `[N]T{a, b, …}` lists all `N` elements (S108 "a literal of [3]int lists all 3 elements, found 2"); index keys are S108. `[N]T{}` and uninitialised `let` require defaultable `T` (S108 otherwise), giving each element its own empty `Map` if applicable.
3. **Index.** `a[i]` takes `int`. Out-of-bounds constants are S108 ("index 3 is out of bounds of [3]int, whose length is 3"); runtime out-of-bounds is a defect. `a[i] = v` requires a `let mut` or borrow root.
4. **Slice.** `a[lo:hi]` and `a[lo:hi:max]` return a value slice `[]T` (constant out-of-bounds is S108).
5. **Value.** Arrays have value semantics ([Bindings](#bindings) 1), `len(a) == N`, `for i, x in a`, and `==` iff `T` is equatable.
6. **Lowering.** Lowers to Go `[N]T`, generating deep-copy, equality, and default loops when elements hold slices or `Map`s.
7. **Not yet.** No text interpolation, no property generator, no error-field text.

## Capabilities

Status: **implemented**.

1. An interface with operation signatures declares a capability; operation names must be distinct (S108).
2. **A capability is not a first-class value.** `Orders.Find(id)` calls the provider bound by the nearest `with` and charges `Orders` ([rows.md](rows.md#capability-rows)). Uncalled `Orders.Find` (S108) and using `Orders` as an expression (S104) are errors.
3. **Capability name against interface type.** Position distinguishes the two roles: in `needs`, `context`, or `Orders.m(…)`, the name is a **capability**; in a type position (parameter, result, field, type argument), it is an **interface/operation type** whose method calls (`o.Find(id)`) charge no capability.
4. Operation signatures carry error rows, never `needs` rows (S108). Providers needing `go.Foreign` or `Ambient` capture them at conversion/build sites, charging S102 there if missing ("building Real as Pid, whose operations call Go, requires go.Foreign, which is not in the capability row of function main and no with provides it"; "building Real as Env, whose operations read the host, requires Ambient, …"). A constraint `[P Pid]` is not a build. Law cases hold `go.Foreign` ([Laws](#laws) 10) but not `Ambient`.
5. Prelude capabilities (`Console`, `Scheduler`, `Random`) and `time.Clock` are ordinary interfaces bound by `context`.
6. Interfaces serve as generic constraints with Go method-set rules.
7. **Generic capabilities.** Parameterized operation types are capabilities once all type arguments are written and concrete (`needs Store[Job]`, `with context { Store[Job]: jobs }`, `Store[Job].Put(j)`). Each instance is a distinct capability. Bare `Store` is S108 ("generic capability Store needs type arguments: write Store[…]"); `Store[T]` with a type parameter is S108 ("a capability's type arguments are concrete types, and Store[T] names a type parameter"). Elsewhere `Store[Job]` is an operation type.

## Methods

Status: **implemented** (196m). There are no receivers: package functions whose first parameter is a package-declared named type act as functions on that type, called as `x.f(y)` (196m).

1. `x.f(a)` resolves to a field `f` of `x` or an operation `f` first, then to the package function `f` in `x`'s declaring package whose first parameter is `T`, `*T`, or generic `T[A, B]` with distinct type parameters of `f`. When record `x` has a field `f` that holds a function, `x.f(a)` calls the field's function, even if `x`'s type also has a function `f` (law `ACallOfAFieldRunsTheFieldsFunction`, `compiler/eval/compile_expr.ergo`). Dot calls on operation types (`e.Filter(lines)`) lower as plain calls and grant no operations.
2. `x.f` without a call (and no field `f`) is a *method value*, binding `x`'s value at evaluation (unlike `func(k) { x.f(k) }`, which reads `x` when run; lint `eta-method-value` when `x` cannot change). S108 ("a method value of f …; write the closure func(…) { x.f(…) }") if `f`'s first parameter is `mut T` or `own`, `x` holds a resource, or `f` has unbound type parameters. Externs on types are call-only (S104). `x.f[int](a)` supplies `f`'s extra type arguments; `x.f[int]` alone is S104.
3. Multiple package functions may share a name if their first parameters are distinct package-declared named types, plus at most one plain function whose first parameter is not a package type (calling without dot when ambiguous is S108 "several functions are named f; call it as x.f(…)"). A bare call of a function on a type is reported by lint `bare-call-on-type` (L192) with an `ergo fix` rewrite to `x.f(…)`, and becomes S108 everywhere once the tree is swept (owner, q70, 2026-12-15); until then the "when ambiguous" clause holds. One function on a type may share a package type's name if called only as `x.f(…)` (else S108 "f is already declared as a type in this package").
4. A type's `implements` clause ([Interface assignability](#interface-assignability) 1) is satisfied when each operation has a matching function on the type (not hidden by same-named fields) with matching extra type parameters (S106).
5. A `*T` first parameter requires an addressable `x` (S108, [Borrows](#borrows)).
6. An error type may not declare a function named `Error` on itself (S108; test-only error rows report once at the row).
7. Prelude slice/`Map` operations (`Append`, `Get`, `Delete`, `Put`) resolve via rule 1 on unnamed `[]E` and `Map[K, V]`; bare calls are S104.
8. `x.f(…)` participates in initialization order only via `x`'s resolved function.

## Interface assignability

Status: **implemented** (rules 1–3, 5–10).

1. **One relation, and it is written.** `T` implements operation type `I` ([Assignability](#assignability) clause 3) iff `T`'s declaration names `I` (or an operation type including `I`) in its `implements` clause ([grammar.md](grammar.md#declarations) 15). Undeclared uses are S108 (S106 at context entries): "Mem does not declare that it implements Store: write implements Store after Mem's body". Sealed std protocols are S109. Checked once at `T`: each operation has a function on `T` (or `*T`) where:
   - the parameter types and the result type are identical to `I`'s;
   - the method is fallible exactly when `I`'s method is, after substituting the claim's type and row arguments; a substituted empty failure row is infallible;
   - its error row is a subset of `I`'s method's error row;
   - its `needs` row is a subset of `I`'s method's `needs` row.

   Existing values may widen empty failure rows within the same operation type. Missing/incompatible implementations are S106 at the clause. `Closer` requires `Close(x T)` with no result and empty failure row. Values holding `Task` cannot convert to operation types without one (S108).
2. Unions are not interfaces in this sense; they assign by variant widening (clause 4).
3. Resources follow R22 and R23 ([resources.md](resources.md#conversions)).
4. *Prior art:* Java/C#/Rust explicit conformance; Effect service error/requirement subtyping.
5. **Lowering.** Operation types lower to Go interfaces with generated adapters; `*T` implementations do not satisfy generic method-set constraints ([Generics](#generics) 2).
6. **Provider cells.** A value provider `P` ([Laws](#laws) 10) with `*P` operations converts to a sealed, non-Go-interface operation type `T` inside `T`'s package (outside `with`) by moving into a heap-allocated *cell* (else S108):
   - **Move.** Copies `P` deeply unless fresh or dead; resources keep R22/R23 moves and release once on the cell.
   - **Task confinement.** Types holding a cell (recursively) cannot be captured by escaping frames, passed as type arguments, stored in package `let`s, or widened to non-cell operation types (S108), except lent as `encode`/`decode` writers/readers.
   - **Rewrites.** Operation windows on a local cell (and `encode` cell writers) apply `P`'s proved laws and unfold by definition ([Laws](#laws) 14).
7. **Known providers.** Calls converting a concrete non-generic adapter to an operation-type parameter may specialize to static receiver calls as a lowering choice.
8. **Generic operations.** Operations may declare type parameters (`Fold[A](…) A`, [Generics](#generics) 1–2). Implementing functions must match extra type parameters in order, kind, and constraint (S106 "Maybe.Fold has 2 type parameters beyond its first parameter's, and Foldable.Fold has 1"; "Box.Fold's type parameter A is comparable, and Foldable.Fold's A is unconstrained"). Operation types with generic operations (directly or via include) are **constraints only** and have no values (S108 "Foldable has a generic operation, so it is a constraint and has no values; write [M Foldable[int]]"). Lowered via plain copies ([Generics](#generics) 5).
9. **Self.** In operation signatures and member laws, `Self` (and `Self[A1, …]`) names the claiming type with the claim's arguments substituted in order. Operation types using `Self` are constraints only (rule 8); member laws use dot calls (`x.Map(…)`). Re-applying `Self` requires distinct type parameters of the claimant meeting its bounds (S106 "Mappable re-applies Self, and byte is not a type parameter of Bytes"; "Map's U is unconstrained, and Set's T is ordered"). Unbound `Self` outside operations/member laws is S104 (`unknown type Self; Self names the claiming type, inside an operation type`).
10. **Function claims.** A function declaration may write `implements Contract[Args]` after its signature (belonging to the contract's package) with its first parameter an unnamed shape or external package type, providing the operation of its name; incomplete or overlapping groups are S106. Included external contracts contribute only existing claims. A claim method is found only through the calling file's own imports (and the package's own claims); two of the same name reachable that way are refused as ambiguous (S108).

## Error types

Status: **checked**.

1. Any type named in an error row (including slot row arguments and `catch` arms of a body owner) is an error type: it must be a named struct or a row-naming union (rule 4; else S104). A struct is an error type in a package if an error row of that package or its declaring package names it; test-only error rows make it an error type only inside tests (196l; the Go shape implements `error` if any package row names it).
2. An error type is not an ordinary value: returning one is a failure (S101) unless the function returns that error type or a union holding it (without declaring that error type in its `fails` row).
3. Error rows are closed sets of nominal struct types.
4. **Named rows.** A union whose variants are error types names a row (`type Fail = Bad | Oops`, `fails Fail`), usable anywhere a row element may stand. Foreign unions qualify only if every variant is an error type there (S104 otherwise). **A named row is its row:** the union type and the row value type of its variants are identical (matching in signatures, row arguments, `match`, `catch`, and lowering to `error`).
## Operators

Status: **implemented** (196u).

1. Go's operators on Go's operand types with exact constant arithmetic (overflow is S108): arithmetic on numbers, `+` on `string`, ordering on numbers/`string`, `&&`/`||`/`!` on `bool`, shifts on integers, `==`/`!=` on equatable types (196d, "equality is generated"). *Comparable* follows Go comparability (excluding row values and operation types); *Equatable* extends it to slices, `Map`s, records, tuples, and unions whose elements/fields/variants are equatable (structural equality, excluding functions, row values, and operation types). Else S108; comparisons return `bool`.
2. **One type per operator** (196u). Binary operands share one type with no implicit conversion (S108 "mismatched types int32 and int64; write int64(a)"; "mismatched types int and float64; write 1.0 + 2.5"). Literals take the other operand's type or expected type/default.
3. **Shifts and conversions.** A shift's left literal takes an expected integer type, else `int` (other expected types are S108 "the left operand of a shift is an integer, and float64 is expected here; write int(1) << n, then convert the result"). The count is any integer type. `T(x)` gives `x` no expected type (except tuples and untyped composite literals): `x` is typed alone, then converted.
4. `duration` supports `+`, `-`, ordering, and `==` between durations; integer literals are not durations (S108).
5. **Float arithmetic rounds each operation.** Every `+`, `-`, `*`, `/` on `float32`/`float64` (and defined types over them) rounds per IEEE 754 operation with no FMA contraction across hosts (the lowering prevents contraction via explicit conversions). Explicit fused multiply-add uses `math.FMA(x, y, z)`.
3. `&&` and `||` short-circuit. `comparable` is a constraint; ordering uses `ordered`, and custom ordering passes `cmp.Order[T]` ([stdlib](stdlib.md#slices-maps-and-cmp) 11).

## Integer overflow

Status: **designed**. Rules 3, 5 and 6 are what every route measured does today (native code on arm64 was not run). Rule 4 holds in the Go checker; the Ergo checker still lets an untyped `int` constant past 64 bits through (`let n = 9223372036854775807 + 1`). Rules 1 and 2 are not built: a signed result past its type still wraps on each of them ([receipt](../receipts/integer-overflow-red-today.md)), and rule 7's operations are not in std yet.

1. **Signed stops.** `+`, `-` and `*`, and their assignment forms `+=`, `-=` and `*=`, on a signed integer of any width (`int`, `int8`, `int16`, `int32` with its alias `rune`, `int64`, and a type defined over one), are a defect when the mathematical result is outside the type: `panic: integer overflow at FILE:LINE:COL`, the position of the operator. Each operator is judged alone, so `a + b - b` stops at its `+` though the whole would fit, and no route may reorder, fold or drop an operator in a way that hides or adds a stop. `duration`'s `+` and `-` stop as `int64`'s do. An operation that states its own rule keeps it: `time.Times` and `time.Sub` saturate, and an atomic `Add` wraps ([stdlib](stdlib.md)).
2. **The least value.** Unary minus of a signed type's least value (and of the least `duration`), and signed `/` and `/=` of the least value by -1, are the same defect, at the operator. The remainder of the least value by -1 is 0, a value.
3. **Unsigned wraps.** `+`, `-`, `*` and unary minus on `uint`, `uint8` (`byte`), `uint16`, `uint32`, `uint64` and `uintptr` give the result modulo 2 to the type's width, and never stop.
4. **Constants are refused.** An expression of literals and operators past its type, signed or unsigned, is S108 at the operator ([Basic types](#basic-types) 7), never a defect left to run time. A name is not such an expression: over a package or local `let`, rules 1 to 3 hold at run time, whatever a route folds.
5. **Shifts are unchanged.** `<<` drops the bits past the type's width, signed or not, and is no overflow; a count at or past the width gives 0, or -1 for a negative value shifted right; a negative count is its own defect (`negative shift amount`).
6. **Conversions are unchanged.** An integer conversion keeps its value or is the conversion's own defect, and std `bits`' same-width sign changes keep the bits ([Conversions](#conversions) 5, 6): neither is integer overflow.
7. **A signed wrap has a name.** `bits.WrappingAdd`, `bits.WrappingSub` and `bits.WrappingMul` on `int`, and the same names ending in `8`, `16`, `32` and `64` on that width, give the two's complement result and never stop; `bits.WrappingSub(0, x)` is the wrapped negation. Every route lowers a call to the one plain instruction. There is no operator for it.
8. **Contained and reported as a bounds fault is.** No `catch` takes it, a task contains it, and `task.Defected`'s `Reason` is its text after `panic: `; uncontained, the program exits with status 2 ([runtime.md, Exit causes](runtime.md#exit-causes) 3, 6).
9. **One answer.** The Go route, the evaluator, the interpreter, and native and counted native code on amd64 and arm64 give the same value or the same defect text for the same program.
10. *Prior art:* Swift's trapping `+` and Rust's `wrapping_add` names ([PRIOR_ART.md](../../PRIOR_ART.md#integer-overflow-2026-12-28)). Unlike both, unsigned arithmetic wraps, as Go's does.

## Conversions

Status: **checked**; rules 4–6 **implemented**.

1. `T(x)` converts between numeric types (floats to integers by rule 4), between `duration` and `int64`, between a defined type and its base, and wherever [Assignability](#assignability) clauses 1, 2, or 5 hold without conversion.
2. Nothing else converts (S108): not across two defined types ("convert through the type it is defined over: int(float64(c))"; "go through the type it is defined over: let raw []int = x; then Other(raw)"), two records, integers to `string` ("an integer does not convert to string; write \"\\(n)\" for its decimal text"), variants to unions, or values to operation types.
3. *Principle:* nominal types, one visible hop. *Prior art:* Gleam/ReScript functions; Go underlying conversions.
4. **A float to an integer saturates.** Non-constant `T(x)` from `float32`/`float64` to any integer type truncates toward zero, clamping out-of-bounds values to `T`'s min/max and mapping NaN to `0`. Constants must fit `T` as integers (S108 otherwise). Checked conversions use `math.ToInt*`.
5. **An integer conversion keeps its value or faults.** Narrowing integer `T(x)` succeeds when `x` fits `T` and raises defect `panic: conversion at FILE:LINE:COL: VALUE does not fit T` otherwise (constants out of range remain S108). Proved-in-range conversions (widening, constants, masked/shifted/bounded intervals) emit no runtime check.
6. **A same-width sign change keeps the bits.** `// ergo:builtin intbits` on a single-argument, non-generic function between same-width signed/unsigned integers lowers to an unchecked bit-preserving reinterpretation (`std/bits` `Unsigned*`/`Signed*`); any other signature is S108.

## Function values

Status: rules 1–4 and 6–7 **implemented** (196e); rule 5 **designed**.

1. A function type carries its parameters, result, error row, and `needs` row, never purity ([rows.md](rows.md#footprints)).
2. Function-typed parameters are non-escaping by default; `own func(…)` permits escaping (`escaping func(…)` is S001, [grammar](grammar.md) Declarations 13). Non-escaping arguments run only on the calling task before return, one run at a time, and are never kept (exit actions run in the caller's frame before return). Non-escaping locals/literals/trailing blocks may only be called, passed to non-escaping parameters, bound to one-name `let`s, or assigned to nested non-escaping locals (S108 otherwise). `func(g func())` and `func(g own func())` are distinct types. A one-name `let` binding a function literal called only in non-escaping positions is a non-escaping *local frame*. Function types elsewhere (fields, results, elements, type args, locals) are escaping.
3. **Captures of a `let mut`.** ("escaping let mut capture allowed only when no write follows"). Escaping frames may capture an enclosing `let mut` only when no write to it occurs in the escaping frame or after the capture (including shared loops/frames; S108 at the write). Value capture is used only when the local's address is never taken; otherwise Go reference capture applies. Non-escaping frames/blocks may assign captures. Mutable state across escaping calls uses `sync.Ref` ([stdlib.md](stdlib.md#sync-and-stm)).
4. **Concurrent parameters.** Parameters run concurrently take `own` (rule 2); passed literals cannot assign captures (rule 3, S108).
5. **Pure transaction and replay bodies.** A parameter whose caller replays or isolates pure state transitions writes `pure` ([rows.md, Footprints](rows.md#footprints) 6 and 7); no separate replayable rule exists.
6. **An entry's send.** `entry func(e E)` marks a machine start's `send` parameter ([runtime.md](runtime.md#machines-and-actors) 12, 14). Distinct from plain `func(e E)`, assignable to plain `func(e E)`, and nothing else assigns to `entry` (S108 "only an entry's send is one"). Allowed only as a non-escaping parameter type (S108 elsewhere).
7. **Isolated parameters.** `isolated func(…)` on a parameter marks an escaping boundary (`own` lifetime, rule 2) sharing no mutable memory with its caller (`process.Run`, `process.ServeWith`). Arguments must be an enclosing `isolated` parameter, a declared function, a function literal, or a trailing block whose captured outer bindings are all `sendable` (S108 naming binding and field path) and whose transitive call graph reads no non-`sendable` package-level `let` (S108); undischarged capabilities must lie in its written `needs` row (S102). Passing an ordinary/`own` function value or writing `isolated func(…)` outside a parameter's type is S108. Inside its run, an `isolated` body may allocate local `sync.Ref`/`sync.TxRef`, spawn tasks, register `scope.OnExit`, bind local `with` contexts, and send over captured `sendable` handles.

## Call sites

Status: **implemented**.

1. `CallSite { File string, Line int, Column int, Pkg int, Id int }` is a prelude record giving a 1-based source position (byte `Column`), `Pkg`, and per-package `Id`.
2. **The hidden parameter.** Any call may omit a final parameter of declared type `CallSite`; the compiler supplies the call's start position across all callee forms.
3. **Forwarding.** An explicit `CallSite` argument passes through unchanged; omitting it passes the current call's site.
4. Only the final parameter is hidden, and only when its declared type is `CallSite` itself (not an instantiated type parameter; missing arguments otherwise are S108 "not enough arguments"). Trailing blocks fill the parameter before `CallSite`.
5. Passing a call site keeps the call pure and needs no stack walk.
6. **Site identity.** Packages are numbered from 1 by path order and call sites within each package from 1 in source order (shared when starting at the same position); explicit literals use `(0, 0)` for no compiler identity.

## Borrows

Status: **implemented**.

1. A borrow is `mut T` on a parameter or receiver (written only on parameters/receivers; elsewhere S108). A borrow is never nil, stored, returned, sent, or captured by escaping frames (S108 "p is a borrow (*T), and this function literal or block may outlive the call that lent it; …") or `go`. Arguments lend with `&x` or dot calls; `&x` of a `mut` parameter relends the borrow (type `mut T`), while `&x` of a read parameter is refused.
2. Two mutable borrows into one value must not overlap, and a call holding a mutable borrow keeps exclusive access while any borrowing callback runs. Places (root + field/index path) overlap if one is a prefix of the other; dynamic slice indexes require a dominating `i != j` guard, else S108 ("xs[0] and xs[0] are borrows of one place; …", "xs[i] and xs[j] may be borrows of one place, since i may equal j; guard the call with if i != j, …"). When a call borrows a place and passes a borrow or callee-provided capability to a callback, that callback (and its closures/local frames) cannot access an overlapping place or invoke a non-borrowing, non-escaping closure parameter that could capture the root, else S108 ("b is borrowed by this call, so the callback cannot also access b: …", "xs[i] is borrowed by this call and the callback may access the same place through xs[j], since i may equal j; …", "b is borrowed by this call, and side is a non-escaping closure that may also capture it; …").
3. There are no pointer or reference fields; recursive data uses unions, index arenas, or `sync.Ref`.
4. Resource lending via arguments ([resources.md](resources.md#lending)) obeys the same no-escape rule.
5. Operation types are already references: calling an operation through `*I` is S108 ("an operation type is already a reference; call it on the value").
6. A borrow `*T` converted to an operation type keeps the borrow's lifetime: allowed only as a one-name `let`'s value, an operation receiver, a `with` context provider, and in non-escaping frames; all other positions are S108 ("t is a borrow (*T), and as Counter it keeps the borrow's lifetime: …", "c holds a borrow (*T) as Counter, …"). At Go interop calls, only reviewed lent parameters accept borrows; unreviewed calls are S108 ("b is a borrow, and NewWriter may keep it; …").
7. A type parameter binds no borrow: binding a borrow to `T` is S108 ("hold cannot take a borrow as its T (mut Tally): a type parameter binds no borrow; to write through the argument, declare the parameter x mut T and pass &x"). `[T lent]` is S108 ("lent is gone: …").
8. A mapped text `fs.Text` is a borrow of its `fs.Mapped`:
   - **Placement.** Written only as a parameter type (else S108 "fs.Text is a borrow of its Mapped and stands only as a parameter's type, …").
   - **Positions.** Allowed only in immutable one-name `let`s, `fs.Text` arguments, indexing/slicing/`len`, comparisons, `for` ranges, and callbacks whose callees end runs before return (no escaping capture, conversion, interpolation, or `+`; else S108 "t is a mapped text (fs.Text), a borrow of its Mapped: it stands only as …"). `fs.Clone(t)` copies into a `string`.
   - **Lifetime.** Tracked as a lend of its `Mapped` owner; use after `Close` or hand-off is S108 ("t is a text of m, which was handed off at …", "may have been … on one path"), and `Mapped` must be in a `let` or parameter.

## Generics

Status: **implemented** (196g).

1. Type parameters are declared in brackets `[A, B, E, R]` (bare unknown uppercase names are S104). Kinds are implicit: `fails` positions make error-row parameters, `needs` positions capability-row parameters, and others type parameters. An error-row parameter may also stand in type positions as its row value type ([rows.md](rows.md#error-rows) 8); mixing a type/error kind with a capability row is S108 ("R is used as a capability row and as a type; a parameter has one kind"; note: before row value types, "F is used as an error row and as a type" was also refused). `[T any]` and `[E error]` are S104 ([Basic types](#basic-types) 8).
2. Constraints follow parameters inline (`[T ordered]`, applying to preceding unconstrained names in the group, terminated by `any` before a constrained group). Predeclared constraints: `comparable`, type sets `ordered` and `number` (S108 "string does not satisfy the constraint Count of Sum's T: string is not in Count's type set, ~int \| ~int64"), operation types (196m), and `sendable`. **Type sets:** an operation type's type set joins terms `T` or `~T` with `|`. `~T` needs `T` to be its own underlying type (S108 "~N needs N to be its own underlying type; write ~int"); `comparable` is a term of its own, so `~comparable` is refused (S108 "comparable is a term of its own; write comparable without ~"); and an operation type has one type set, so a written one beside an included type that has one is refused at its first term (S108 "an operation type has one type set, and an included type gives it one already"). `mut` operations on an operation type require a `mut T` function (S108/S106 "Tally.Bump writes its receiver (mut Tally), and the operation Bump does not: declare it mut Bump(…)"), are called only on `x mut T` parameters (S108 "Bump is a mut operation, which writes its receiver, and x is a read T; write x mut T where it is declared"), and require a place when building a value ("… has a mut T receiver"). **Self bounds:** operation parameters may be bounded by operation types including the declaring one (`type Ranked[T Ranked[T]]`, S106 "Tag implements Ranked[Other], and Ranked's T must satisfy Ranked[T]: Other does not declare that it implements Ranked[Other]: …"). Predeclared/unnamed types declare nothing and cannot meet operation constraints (S108 "int is a predeclared type and declares nothing; define a type over it that declares the constraint: type N int implements Ranked[N]").

   **`sendable` and `implements sendable`:** `sendable` is a predeclared universe constraint (not a value type: `func f(x sendable)` is S108 `sendable is a constraint and has no values; write a type parameter: [T sendable]`) admitting types sharing no unsynchronized or process-local mutable memory across an `isolated` boundary:
   - **Sendable with nothing written:** `bool`, integers/floats except `uintptr`, `string`, `duration`, `core.Never`, machines, defined/refined types over a `sendable` base, `[N]T`, `[]T`, `Map[K, V]` (with `K`, `V`, and any custom `Hashing` `sendable`), tuples and unions with `sendable` elements/variants, records implementing no value-carrying operation type whose fields are all `sendable`, error-row value types whose members are `sendable`, `isolated func(…)` values, and type parameters constrained by `sendable`, `ordered`, `number`, `cmp.Ordered`, or `cmp.Number`.
   - **Claiming `implements sendable` on a sealed handle type:** Records with >= 1 unexported field or `extern` operation types with `runtimeOnly()` may write `implements sendable` (no arguments, at most once). Instances `Box[A1, …]` are `sendable` iff every type/error-row argument `Ai` is `sendable`. Writing `implements sendable` on any other type is S108 (`implements sendable requires a sealed handle type (a record with an unexported field or an extern runtimeOnly type); Open's fields are all exported, so Open is sendable by its fields alone`).
   - **Not `sendable`:** unsealed shared handles (`sync.Ref`, `sync.TxRef`, `sync.Latch`, `sync.Semaphore`, `atomic.*`, `task.Task`, `actor.Agent`), borrows (`mut T`/`*T`), `uintptr`, non-`isolated` functions, `core.Seq`, `go.*` refs, `Context[R]`, existential operation-type values, and concrete capability providers without `implements sendable` (S108 naming offending part path: `Server does not satisfy sendable: its part Server.writer, of type sync.Ref[…], is a shared handle`, or `… is a capability provider; pass capabilities through the block's needs row rather than by capture`).
3. **No elision.** Row parameters in generic signatures must be written wherever propagated; omitted rows are empty.
4. Exported signatures spell their rows and type parameters.
5. **Lowering.** Generics lower as Go generics, with plain monomorphised copies for known-Go-type calls (and known-witness copies for concrete method-set providers), type-set constraints mapped to Go type-set interfaces, and method-set constraints passing operation witness structs. Instantiation cycles (`f[[]T]()`, including receiver parameters and signatures) are S108.
6. **Inference.** Type arguments unify over value arguments (not expected results, except unbound row parameters): typed arguments first in source order, then literal defaults (196u: literals bind only if no typed argument did, mixed defaults S108 "cannot infer T; write the type arguments"; 196u), then untyped function literal parameters (S108 "cannot infer the type of x; write func(x T)", once per literal, with no cascade. A trailing block writes no types and binds what is left after the literals. Outside the subset, the call is S108 "cannot infer T; write the type arguments, e.g. Fn[int](…)"). Variants widen to unions across arguments; invalid arguments fail the call with one diagnostic.
7. **Left-out rows.** Trailing row parameters may be omitted (defaulting to empty); a bare row-only generic type name in a type position means all rows empty. Bare names of types with type parameters are S108 ("… takes 3 type arguments, not 2", "generic type M needs type arguments: write M[A] (types.md, Generics 7)", "… write Mid[A, E, B] …"). Context inference in composite literals and `case` patterns fills parameters from expected types/subjects.
8. **Written rows.** Row arguments use `A | B` set syntax (S104 "A is not an error type", S001 "a row takes no parentheses"); instance equality compares row sets.
9. **A type parameter's ownership is written: `[T own]`.** Unmarked type parameters bind plain data only: passing a resource or `own T` is S108 ("dup cannot take Res as its T: T is not marked own, so it binds plain data only; write [T own] where dup declares it, which holds its body to a resource's rules (types.md, Generics 9)"). Inside `[T own]`, values obey single-owner resource flow (S108 "T is marked own, so its value has one owner as a resource's has", S112 map key), including partial fields/variants (narrowing to `T`-free variants may drop). Built-in `[]T`, `[N]T`, `Map[K, V]` admit resources without `own`; `Option[T own]`, `Some[T own]`, and `go.Ref[T]` mark `T`. Row parameters take no `own` (S108); `own` on extern type parameters requires review in `v1.MovesOnly`.
10. **Re-applied parameters.** If `M` is constrained by an operation type re-applying `Self`, `M[A]` re-applies `M`'s type and satisfies the same constraint at `A`. `M[A]` binds nothing in inference (S108 `cannot infer M`).

## Loops and len

Status: **checked** and **lowered**.

1. **Domains.** `for x in e` and `for i, x in e` iterate over five domains: `[]T`/`[N]T` (index `int`, element), `Map[K, V]` (value, or key + value in insertion order), `string`/defined-over-`string` (rune, or byte offset + rune via UTF-8 decoding), `Range[T]` (1 name only; 2 names is S108 "a for over Range[int] binds one name, the element: for x in …"), and `Seq[T]` (1 name only). Other domains are S108 ("count with for i in 0..n", "write for x in *p", "a for takes a slice, a Map, a string, a Range or a Seq").
2. **`a..b`** has type `Range[T]` for integer `T` (`End` excluded) and is usable as a value outside `for` (else S108).
3. **Bindings** are immutable; unread binders are S110 (`_` ignores). Binders follow the one-binder rule ([Scope](#scope) 1, [rows.md](rows.md#totality) 6). `for cond { }` requires `bool`.
4. **`Seq[T]`** is `type Seq[T] func(yield func(v T) bool)`; `break`/`return` makes `yield` return `false` (after which `yield` is never called again).
5. **Map entries.** `m[k] = v` writes `m` through a `let mut` or borrow root ([Bindings](#bindings) 1). Reading `m[k]` is S108 ("a Map read may miss; write m.Get(k), which returns an Option"). Defaulted `Map`s initialize to empty writable maps.
6. **`len`** is the one kept Go built-in (others are S104, [diagnostics.md](diagnostics.md#s104-unknown-name)); it takes a slice, array, `Map`, or `string` (S108 "len takes a slice, an array, a Map or a string" on pointers).
7. **Lowering.** Slices, `Map`s, and `string`s lower to Go `range`; `Range` to a counting loop; `Seq` to Go range-over-func.
8. **Reserved room.** `for` over a slice/`Map` (or memory-backed/literal <= 4096 `Range`) whose body's top statement appends to a local slice reserves capacity upfront.
9. **Loop idioms.** Single-statement `for i in lo..hi` fill, intra-slice move, and slice collect loops over scalar/record elements may lower to `copy`/`append` with pre-checked bounds.

## Scope

Status: **checked** and **lowered**. Scopes nest: universe and prelude, package scope, body blocks.

1. **A local may take a package type's name.** A local binder (`let`, `for`, parameter, pattern, `as`) may shadow a package or prelude type in value and pattern positions while the type name stays visible in type positions (`let point point = point{x: 1}`); `error` keeps its type test. Package-level `let`s share the package namespace with types (duplicate is S108).
2. **A package type may take a prelude type's name.** Package declarations may shadow prelude/universe names inside that package while external packages keep prelude types. If a shadowed prelude type cannot be named in a generated `needs` clause, S102 asks to rename it ("the clause cannot be written here, since this package's type Map hides the prelude's …").

## Prelude types

Status: **implemented** (declared in `std/prelude.ergo`).

- `Option[T]` (`Some`, `None`).
- `Range[T] { Start T, End T }` and `Seq[T]` ([Loops and len](#loops-and-len)).
- `Task[T, E]`, a resource ([runtime.md](runtime.md#tasks)).
- `Decision[S, O]` (`Enter`, `Stay`, `Emit`, `Ignore`, `Reject`, `Done`, `Tell`, [runtime.md](runtime.md#machines-and-actors) 2).
- `Never` and `Absurd` ([Never](#never)).
- `Timeout[E] { In duration, Signal E }` ([runtime.md](runtime.md#machines-and-actors) 9).
- `Machine[S, E, O, F, R, W]` (`Initial`, `Step`, `After`, `Work`, `Exit`) and `InputMachine[I, S, E, O, F, R, W]` (`Start`, `Step`, `After`, `Work`, `Exit`).
- `CallSite { File string, Line int, Column int, Pkg int, Id int }` ([Call sites](#call-sites)).
- `Context[R]` ([rows.md](rows.md#context) 10).
- Capabilities `Scheduler`, `Random`, `Console` (`Clock` is `time.Clock`).

## Defects

Status: **implemented**. A defect ends a task without `catch` handling (faulting operations or `die`).

1. **`die e`.** Terminating statement ending the frame and joining any type ([Totality](rows.md#totality) 3); evaluates `e` once as the defect payload.
2. **The payload.** Must outlive the task (scalars, `string`, or composites of them); capabilities, resources, host handles, `go.Any`, types with custom wire codecs, and type parameters are S108.
3. **`defects` in the signature.** Functions executing `die` or calling `defects` functions must declare `defects` after results/rows (S108 "die requires defects in child's signature"). Function types carry `defects` ([Assignability](#assignability)).
4. **Where it cannot run.** `main`, package `let`s, and `catch` arms cannot `die` or call `defects` functions (`main` cannot declare `defects`, [diagnostics.md](diagnostics.md)).
5. **A defect, never a failure.** Absent from error rows; passes through every `catch` (including `case _`); observed only via `task.ExitOf` ([runtime.md](runtime.md#tasks) 13).
6. **Lowering.** Raises `panic: die at file:line:col: <payload>` (exit 2) on Go, and the defect instruction on nb2.
7. **Which to use.** Use typed failures for reachable states, refinements/unions for preconditions, operation faults where defined, and `die` for broken internal invariants.

## Unreachable

Status: **withdrawn**. Former sites use typed failures, refinements/unions, faulting operations, or `die` (Defects); `Unreachable` remains in Stage-0 prelude only until Stage-0 removal, then becomes S104.

## Never

Status: **implemented**. `Never` is a closed union of zero variants.

1. **No value.** `Never{}` is S108 ("cannot write a composite literal of Never"); records/tuples holding `Never` (`Emit[S, Never]`, `Done[Never]`) have no values, while unions/slices/maps/`Option`/functions holding `Never` do.
2. **Matches leave it out.** Exhaustive `match` omits variants holding `Never` ([Totality](rows.md#totality) 2); naming one is S108 ("Emit[S, Never] has no value: it holds a Never, so this case never runs; leave it out (types.md, Never)"). Matching a `Never` value takes no arms (`match n {}`).
3. **No bottom type.** `Never` does not convert or assign to other types (S108); `n.Absurd[T]()` converts an unreachable branch.
4. **No failure row.** `fails Never` is S108.
5. **The name.** A package declaration of `Never` shadows the prelude's ([Scope](#scope) 2).
6. **Lowering.** Lowers to `struct{}`; zero-arm matches emit an unreachable defect trap without evaluating the subject.
## Laws

Status: **implemented** (checked and run by `ergo test` and check-time evaluation, 196l).

1. **Placement sets the quantifier.** A law `law X(params) { … }` stands in one of three places (196l):
   - at top level beside `test`: quantified over its parameters (type parameters on non-rewrite top-level laws are S001, [grammar](grammar.md#declarations) 11);
   - as a member of an operation type: quantified over its parameters and every provider of that type;
   - in a machine after its entries: quantified over its parameters or the machine's runs (rule 13).

   A type with laws and no operations is S108 once ("T has laws and no operations; write it as a top-level law: law X(…) { … }"); laws beside fields or in variants are S108.
2. **No value.** Laws are not values (`RoundTrip(1)` and `Codec.RoundTrip` are S104 "unknown name RoundTrip"). Member laws share a namespace per type (duplicates S108 "law X is declared twice", operation collision S108 "law X is named like an operation of T"). Top-level laws share the package's `test` namespace (duplicates S108, `test` collision S108 "law X is named like test X" / "test X is named like law X").
3. **Scope.** Top-level law bodies see parameters then package scope; member law bodies see parameters, operations of their type (winning over package functions), then package scope, plus the generic type's bracket parameters. Rules 5–6 apply to member laws only.
4. **Parameters** are typed like function parameters; lone names are types (S104 "unknown type v"), function-type parameters without `own` are non-escaping, duplicate names are S108 ("v is already a parameter of law L"). Law parameters need not be generatable at declaration time.
5. **Operation names are not rebound.** Member law binders cannot shadow the type's operations (S108), and operations shadow same-named package contexts (`with Encode { … }` is S108, [runtime](runtime.md#g1-context-through-with) G1 2).
6. **Operations are call-only.** Member law operation calls charge no capability and join the law's failure row; non-call uses are S108 ("an operation of T is called inside a law; it is not a value").
7. **Rows.** A law's failure row is unbounded (any escaping failure refutes the law). Top-level laws need no service; member laws of non-generic `T` have `T` in their service row (generic `G[T]` member laws have no service row); any other capability call must be discharged by `with` (else S102).
8. **The tail.** The body's tail and any `return` value must have underlying type `bool` (S108 "a law's body ends in a bool, not string"; missing value path S108 "a law's body ends in a bool, not nothing"). Returning a fallible/error value fails the law; fallible tails require `try` (S105).
9. **A frame of its own.** Law bodies run in their own frame (allowing `task.Go`, owning `with`, `Task`, `assert` except inside nested literals, and S110 unused locals).
   **`always` and `sometimes` in laws.** Contextual words:
   - **Statements in a law body:** `always e` and `sometimes e` stand only inside non-rewrite, non-reachability law bodies (and nested literals; S108 elsewhere) with underlying `bool` operand. `always e` refutes immediately if `false`; every `sometimes e` site is registered upfront and fails if hit 0 times across all cases.
   - **Existential and universal law headers:** `law Name always(…)` (default universal) or `law Name sometimes(…)` (existential: passes on first `true` witness without `always`/`assert`/escaped failure, else fails `no witness found across N cases`). Rewrite laws refuse both (S108).
10. **Run by `ergo test`.** After tests, the test build runs each law in source order:
    - Top-level laws once over parameters; member/parameter laws once per binding to declared providers (including `*P` borrow providers for non-generic operation types), in the least package seeing both law and providers. Unbound member laws in their own package print `law T.L runs where T has a provider: none is in this package or its imports`.
    - Generic `G[T]` member laws run at each concrete provider's declared instance (S108 on ungeneratable parameters at the instance: `law Box.Keeps, declared at box.ergo:3:6, cannot run at Fns: its parameter v has no generator at Box[func(int) int]: …`).
    - Private-field providers use their zero-row `New<P>` constructor or a module named context (never raw field synthesis). Native/Go providers run with `go.Foreign` in the test harness (skipped as `native` in check-time evaluation).
    - **Under a context:** Member laws also run under each named context binding `T` in the package under test (in name order: `ok law Photos.DeleteIdempotent under Live (100 cases)`, `ok law Repo.Fresh under Live (proved: 1 case)`), acquiring and releasing resources per case. Context releases needing capabilities or using package `let`s skip (`skip law T.L under Needy: …`, `skip law T.L under Live: …`); failing context builds fail (`"law context Live could not be built: Missing{…}"`).
    - **One rule decides each run:** When every value (provider first, then parameters) can be listed (finite types <= 256 values, product <= 4096 cases), every combination runs and passes as **proved** (`ok Name (proved: all N cases)`, `ok law Flags.Merge (proved: all 8 cases)`, `FAIL Name (case K of N, every value: …)`, `FAIL law Store.Clears for Toggle (case 3 of 8, every value: …)`); otherwise 100 generated cases run and report **tested** (`ok Name (100 cases)`, `ok law Store.PutCountsOne for Tally (100 cases)`). Refutations print exact literals and failing expression sites (`FAIL law Store.PutCountsOne for Stuck …`). Unfed laws or parameters are S108 at check time (`law L cannot run: its parameter f has no generator: …`, `law T.L cannot run: its parameter f has no generator: …`, or `law Store.Kept cannot run: no package of module M provides Store, so no case runs it; …` over a module). Pure laws also evaluate at check time ([testing](../tooling.md)).
11. **Lowering.** `ergo run` erases laws completely: law bodies and their imports, types, and facts produce zero bytes in run builds. Test builds lower laws to Go test functions.
12. Laws sit where their quantifier lives; no `LawX` naming convention exists.
13. **Machine laws.** Machine entries list reachability, invariant, and liveness laws after machine entries and `fair weak`/`fair strong` declarations (S108 on invalid/duplicate signal variants: `"V is not a variant of E, the signal of machine M"`, `"fair V is declared twice in machine M"`):
    - **Reachability:** `reaches V`, `never reaches V`, `path [V1, …, Vn]` (S108 `"V is not a variant of S, the state of machine M"`).
    - **Decided on the graph:** When starts and signals are listable and state has an exact X1 canonical key (structural values, `0` != `-0`, NaN bits), BFS up to `--states N` (default 1,000,000) proves or gives shortest counterexamples/witnesses with generated `test` and replay (`ok law Lights.Safe (proved: 3 states, 4 edges, longest shortest run 2)`, `ok law Lights.Cycles (proved by the run from Red with []Tick{Go, Stop})`, `FAIL law Lights.Safe (3 states, 1 signals): …`, `replay: ergo test main.ergo --law Lights.Safe --states 3`). At budget limit, runs 100 generated traces (`ok law Design.Safe (no counterexample in runs of at most 11 signals; 1000000 states; 100 runs; not proved)`; keyless/unlistable states run 100 generated traces, e.g. `FAIL law Meter.NeverHigh`).
    - **Invariant:** `always p` / `sometimes p` where `p` is a pure rowless `func(S) bool` (else S108 `"the predicate p of law L must have the type func(S) bool, with no error or capability row: the explorer calls it at every state"`, `"the predicate of law L must be pure, since the explorer calls it at every state: …"`). Exhaustive/witness outputs (`ok law Counter.Small (proved: …)`, `FAIL law Counter.Tiny (4 states, …)`, `ok law Counter.Full (proved by …)`, `FAIL law Counter.Over (5 states, …)`); `sometimes` fails when budget stops with no witness (`FAIL law Road.SomeGone`).
    - **Liveness:** `leadsto p q` and `never leadsto p q` over fair runs (weakly/strongly fair signals), decided on the whole state graph via Streett emptiness (`ok law Design.ServesB (proved: 12 states, 48 edges)`, lasso witness `the fair run from S with []E{…} …`, budget pass `not proved: explored 1000000 states`, unlistable refused S108 `law L of machine M is a liveness law, decided only on the machine's whole graph, and its signal E cannot be listed (types.md, Laws 13)`). Machine laws requiring step capabilities skip with reason.
    - **Constraint-only laws:** Nominal `implements` claims run inherited contract laws in the claimant's package with `Self` at concrete sample types.
14. **Rewrite laws.** A law `law L(params) [when R() == C] { lhs } == { rhs }` (two blocks joined by `==`) states an observational rewrite rule (single-block laws remain properties).
    - **Form & parameters:** Member rewrites take 1–3 bare operation calls on the left and <= 8 on the right (S108 `"a rewrite law's left side is calls of T's own operations, one per statement"`), optional `when R() == C` guard. Every left argument is a distinct bare parameter binding all parameters (S108 `"parameter p is not bound by the rewrite's left side"`, `"… is bound twice by the left side"`, `"a rewrite law's left side passes parameters only"`, `"parameter p passes through the right side twice"`). Both sides share the same failure row (S108 `"the sides of rewrite law L fail differently: {} on the left, {Missing} on the right; a rewrite keeps the failures"`). Unfold cycles are S108 (`"rewrite law L unfolds Op into itself: an unfold law's right side unfolds again (a cycle)"`).
    - **Verification:** Each case builds two fresh providers via `New<P>` (or fresh-constructing context; else skip `skip law T.L for P: a rewrite law runs each side on a fresh provider, and only a constructor func NewP(…) P builds one`, `skip law T.L under Live: …`). Runs 400 deep-prefix cases (`ok law Counter.Joins under Live (400 cases, prefixes up to 31 operations)`, `ok law Counter.AddJoins for Tally (400 cases, prefixes up to 31 operations)`, `"the provider is not deterministic"`, `FAIL law Counter.AddMul for Tally …`). When listable and construction is closed (all fields unexported, no external literals/updates/writes), exhaustive state-space search (`ok law Counter.AddJoins for Wheel (proved: all 1000 cases)`) or symbolic evaluation (`ok law T.L for P (proved: 4 cases, symbols out a b)`) **proves** the rewrite; open construction or budget/branch stops report `not proved: false at a state which may be unreachable`, `not proved: explored N states, depth D`, `not proved: sep branches …`, `not proved: f computes with …`, or `not proved: the sides end in different terms at state …`.
    - **Over functions:** Top-level `law L(params) { lhs } == { rhs }` is also a rewrite when: (1) left side is a call tree binding all parameters (`"law L is no rewrite: …; write { lhs == rhs } for a property"`, `"parameter b does not occur in its left side, which binds every parameter"`), (2) strictly fewer `(Ergo-body calls, total calls)` on the right, (3) no `where` guard, (4) pure functions only, (5) value-class result type, (6) no new failures on the right, (7) declared in root function's package. Generic function-parameter rewrites (`TransformFuses`, etc.) allow pure non-failing/non-needing function literals on the right (`"its left side is a call tree, and a function literal is not a call"`, `"parameter f is a function that fails or needs, and a rewrite's functions are pure: …"`) and run **licence runs** at `int` over fixed function families (`law TransformFuses runs as its licence run …`, skipped licence fails `FAIL licence law main.TwiceUnfolds: …`).
    - **Application, windows & evidence:** Run builds apply rewrites only when ledger entries in `ergo.laws` are current and proved (or licence-validated; tested runs report `law T.L for P is tested, not proved: only proved laws change code`). Reordering/duplication/fallible sites are skipped (`"not applied: the operand of n is a let mut, which may change between the let and the site"`, `"… is reached through a let, and the right side would evaluate it again"`, `not applied: AsWritten`, `not applied: the site's statements would run before code that may fail, or the site is evaluated more than once`). `// ergo:aswritten` prevents matching on pure identity wrappers. Test builds run shadows (`law main.UndoBad is false at main.ergo:15:27: Undo(Bad(s)) gave "abx", and the right side gives "ab"`, recording `ergo-shadow: law <law> refuted (<case>)` in `ergo.cases`), and `-rewrites=canary[=N]` traps mismatches (`law main.DecEnc is false at main.ergo:12:27: …`). Provider windows unfold pure straight-line definitions (bounded by 8), track proved post-law facts, and rewrite to fixpoint (budget 64). *Prior art:* GHC `RULES` ("GHC makes absolutely no attempt to verify that the LHS and RHS of a rule have the same meaning"); Lean `@[csimp]`.
15. **Placement in a file** (LAWLOC; owner: "laws being in their own file is kind of an anti-pattern. Because they're really tied to implementation"; "maybe we should make this rule about laws a sort of a language level construct"). Every top-level `law` or `test` must live in a file declaring one of its package subjects (helpers transitively trace to subjects), else S115 ("law Fresh is about Add (shelf.ergo) and Len (count.ergo); state it in one of those files", "test Fresh works is about Add (shelf.ergo) and Len (count.ergo); state it in one of those files", "law L names nothing in package P; state it in the package it is about", "test T names nothing in package P; state it in the package it is about"). `ergo fix` moves misplaced laws/tests and helpers to their subject files.
15. **A where over earlier parameters.** A law parameter's `where` may reference earlier parameters and type operations (an admission filter, not a refinement); identical-type dependent parameters search near variants and skip if no distinct value is admitted. Check-time evaluation skips these laws ("a where over earlier parameters: ergo test runs it").
16. **Pins** (TEST-KINDS, owner q84 and q85, 2026-12-18; LAW-PIN-CHECK-AND-RUN). A property law's pin clause, `law L(a A, b B) { … } pin { (a0, b0), (a1, b1), }` ([grammar](grammar.md#declarations) 11), lists fixed cases that run before the drawn ones ([runtime](runtime.md#tests) 2 and 5). Both checkers type a top-level law's pin clause, and both routes' evaluators run its pins (ROUTES-CARRY-PIN-AND-OVER); a member law's pin is still refused (S108 "a pin clause is not checked yet"). The Go route's test binary does not lower pins: a pinned law that reaches it is skipped by name, never run without them.
    - **Arity.** A case has one value per parameter, else S108 at the case: `pin 2 of law L has 2 values; L takes 3` (`1 value` for one).
    - **Types.** Each value is typed against its parameter as a call's argument is, with the call's own message for a value of another type (`a string literal takes only a string type, not int`).
    - **A value of the package.** A case stands outside the law's parameters: its names are the package's (a package `let`, a type, an imported function), so a case that names a parameter is S104 `unknown name a`.
    - **Pure and rowless.** Each case is an owner whose error and capability rows are empty ([rows](rows.md)): a failure it does not catch is S105 (`the failure {E} of this expression is not handled: use try, catch or return (rows.md, Error rows 3)`), a capability it charges S102 (`this call requires Clock, which is not in the capability row of pin 9 of law L and no with provides it`); `f(1) catch { case E: 0 }` is a value.
    - **No case twice.** A case whose text, its tokens one space apart and no comma before its closing parenthesis, repeats an earlier case's is S108 at the later case: `pin 5 of law L repeats pin 4` (`1` and `0x1` are two cases).
    - **Which laws.** A `sometimes` law takes no pin (S108 at `pin`: `a sometimes law takes no pin: law L holds when one case holds, and a pin is a case it must hold for`), nor a law with no parameter (`a law with no parameter takes no pin: law L has no case to fix`); a rewrite law's pin is the parser's S001. A member law's pin is checked the same way.
17. **Outside vectors** (TEST-KINDS, owner q84 and q85, 2026-12-18; LAW-OVER-CHECK-AND-RUN). A top-level law's over clause, `law L(v V) over table source "RFC 4231 §4.2-4.8" { … }` ([grammar](grammar.md#declarations) 11), decides its law on the rows of a table someone else wrote, every row in order ([runtime](runtime.md#tests) 2). Both checkers type a top-level law's over clause, and both routes' evaluators run its rows (ROUTES-CARRY-PIN-AND-OVER); a member law's over clause is still refused (S108 "an over clause is not checked yet"). The Go route's test binary does not lower the rows: an over law that reaches it is skipped by name.
    - **Which laws.** One parameter, the row (S108 at `over`: `an over law takes one parameter, the row: law L takes 2`); not a `sometimes` law (`a sometimes law takes no over clause: law L holds when one case holds, and an over law holds for every row of its table`), nor a rewrite law (`a rewrite law takes no over clause: law L holds for every value of its parameters, not for the rows of a table`); no pin (S108 at `pin`: `an over law takes no pin: law L runs every row of its table, so the case is a row`).
    - **The table.** A name outside the law's parameters (naming one is S104 `unknown name v`) of a let of this package (S108 at the name: `the table rows of law L is not a let of this package`) whose value is a slice literal (`… is not a slice literal: its rows are written in the let, []V{…}`) of one row or more (`… has no row: an over law runs every row, and an empty table decides nothing`), typed as `[]V` the way a let's value is (a table of another type is a let's S108 in the table's words: `cannot use []int as []Pt in the table of law L`). The table is a declaration the law reaches: a changed row changes the law's digest (runtime, Law ledger 10), and the let is used.
    - **The source.** A plain string that is not empty, saying where the rows come from (S108 at it: `the source of law L is empty: say where its rows come from`; an interpolated string there is the parser's S001).

## Maps

Status: **implemented** for rules 1–6; rule 7 lists what is not built yet.

1. **The type.** `Map[K, V, H]` binds `H` to `Hashing[K]` (`Hash`, `Equal`, `NormalForm`, `NormalKey`, and 6 equivalence/hash laws); `Map[K, V]` is `Map[K, V, Structural[K]]`. Non-implementing `H` is S108 ("Plain does not satisfy the constraint Hashing[string] of Map's H: …"). `K` must be `comparable`.
2. **One provider, one type.** Maps with different providers are distinct types (S108 "cannot use Map[string, int, FoldCase] as Map[string, int]: the two Maps find their keys through different providers, FoldCase and Structural[string]; build one from the other's entries (types.md, Maps)").
3. **The same forms.** `Get`, `Put`, `Delete`, `Take`, `Clone`, `len`, `m[k] = v`, `for`, literals (`Map[K, V, H]{}` requires defaultable `H`, else `maps.Using[K, V, H](by)`), and `==`/`!=` work uniformly under `H.Equal`.
4. **hash.** Predeclared `hash(k) uint64` obeys `a == b => hash(a) == hash(b)` with a per-process random seed.
5. **Lowering.** `Map[K, V]` is Go `map[K]V`; custom providers lower to prelude `hashTable[K, H, V]` (Go map via `NormalKey` when `NormalForm()`, else open-addressed linear-probing table).
6. **The normal form.** Providers may define `NormalForm() bool` and `NormalKey(k K) K`; otherwise derived automatically when `Equal(_, a, b)` is `n(a) == n(b)` and `Hash(_, k)` is `hash(n(k))` for a pure rowless expression `n`.
7. **Not yet.** Derived codecs (S108 "… is a Map with a provider, which has no wire form yet") and TS projections (S109) for custom-provider `Map`s.

## Refinements

Status: **implemented**.

1. **Syntax.** `type N T where P` refines defined type `N` using subject `it` (`where` is a contextual word; on `extern go` types or parameter groups it is S001, on non-law parameters S108).
2. **The decidable fragment.** `P` combines comparisons of `it` (integer) or `len(it)` (string/slice) against integer literals using `&&`, `||`, `!`, parentheses, `true`, and `false`, decided to disjoint closed spans (non-fragment is S108 "a where is decidable: comparisons of it with integer literals, joined by &&, || and !; this is outside it"; empty domain is S108 "no value of int satisfies this where").
3. **Bases.** Base underlying type must be an integer, `string`, or slice (float/`Map`/generic/already-refined bases are S108).
4. **The derived parse function.** Derives `func ParseN(it T) N fails Unsatisfied` (`parseN` if unexported); colliding declarations are S108 ("ParsePort is already declared in this package: the where of Port derives it").
5. **The derived law.** Derives `law NWhere(v N) { let it = T(v); (P) && try ParseN(it) == v }`.
6. **The ways in.** Values enter `N` only via checked constants ("70000 is not a Port: its where is 1 <= it && it <= 65535"), `ParseN`, or existing `N` values; runtime `N(x)` conversions ("a conversion into Port is checked only for a constant; write ParsePort(x), …"), unnamed base assignment, and composite literals are S108.
7. **No way out.** Arithmetic, bitwise, shift, unary `-`/`+`/`^`, compound assignment, and slicing on `N` are S108 ("operator + on Port could leave its where; convert first: int(…) + …"). Refinements satisfy `comparable` but not `~T` constraints (`ordered`, `number`).
8. **Zero value.** Defaultable iff the base's zero value satisfies `P`.
9. **Generators.** Property generators draw inside `P`'s spans; finite sets <= 256 values are listed and proved ("proved: all 10 cases").
10. **Law parameters.** `law L(b int where b != 0)` draws `b` inside `P` (rule 2 fragment); already-refined parameters take no further `where`.
11. **Patterns.** Status: **implemented**. `matches(it, lit)` as a top-level conjunct on a `string` base compiles at build time to a minimal DFA over RE2's regular subset (<= 100 repeat counts, <= 2000 states, no backreferences/lookaround/assertions; S108 otherwise; up to 24 states straight-line, > 24 states table-driven; generator walks DFA).

## Codecs

Status: **the core is implemented**.

1. **`wire`.** Predeclared shadowable constraint (196w) admitting scalars (not `complex*`/`uintptr`), `string`, `duration`, arrays/slices/maps/tuples/records/unions whose fields/elements are `wire`, refined types over `wire` bases, and types with a single-file by-name pair `ParseX(b B) X` (no type params; `B` is `string` or `[]byte`) and `Wire(x X) B` (or append `Wire(x X, into []byte) []byte`, no failures). Non-wire components are S108 naming the first offending path.
2. **`encode` and `decode`.** `encode(v, w)` writes events to `Writer` `w`; `decode[T](r)` reads `T` from `Reader` `r` (records as objects with camel-lowered keys via `check.WireFieldName`, unions tagged, slices/tuples as lists, maps as sorted-key objects, strings via `String` or `StringBytes`). Injectivity collisions are S108.
   **Explicit keys override the default in rule 2.** Field trailing string literals (`NodeID int "node_id"`) override the key across codecs, `ergo gen rpc`, and TS projections (empty/invalid UTF-8 is S108; quotes trigger lint `wire-key-quote`; variant `_tag` forbids wire union form; key collisions are S108).
3. **Rows.** `encode` is infallible; `decode[T]`'s error row is the union of `WireWrongKind`, `WireMissingField` (if records/unions), `WireUnknownTag` (if unions), `Unsatisfied` (if refinements), and reached `ParseX` failure rows.
4. **Two phases.** Formats validate full input before `decode` reads events, preventing partial reads on format errors.
5. **Lowering.** Generates direct per-type Go encoder/decoder functions with no reflection or `any`.
6. **Generic codecs.** `wired[X]` denotes `decode[X]`'s error row in `fails` rows and codec capability requirements in `needs` rows (S108 outside rows); generic codecs pass codec witness structs.
7. **Round-trip law of a pair.** Single-file `ParseX`/`Wire` pairs (where `ParseX` has no `needs`, 196m) derive `law XRoundTrips(x X) { try ParseX(x.Wire()) == x }` over `X`'s own generator (`NewX` or public fields; else skipped: "its pair draws X from X's own generator, and it has none: declare NewX, …"); `X` must be `comparable`.
8. **Declared wire forms.** A package may declare rowless `func WireForm(x X) <Marker>` (no independent Parse/Wire pair except `WireNumberText`; invalid shape is S108):
   - `WireOmittable`: 2-variant union (empty + 1-field payload); omits empty field key in records.
   - `WireNullable`: same shape; writes `null` for empty variant everywhere.
   - `WireBare`: union of variants with distinct static event kinds decoded via `Reader.Peek`.
   - `WireNumberText`: 1-string-field record with string Parse/Wire pair emitted as JSON/wire number via `Reader.Number`.
   - `WireMembers`: 1-slice-field record of `(string, wire)` pairs emitted as ordered object preserving duplicates.
9. **Needs.** `encode`/`decode` inherit the capabilities of reached `Wire`/`ParseX` functions (S102 "Wire, which this encode calls, requires Console, …"); generic wire parameters propagate `wired[T]` in `needs` rows.
10. **A format writes its own types.** `X`'s package may declare `func WireWrite(x X, w *P)` (no type params/results/rows) for a cell writer provider `P` of `Writer` (used on `P` cells and checked dynamically on `Writer`; else S108).
11. **A format reads its own types.** `X`'s package may declare `func WireRead(x mut X, r R) fails F` for a direct reader `R` of `Reader`, paired with a required `<X>ReadsOneValue(x X)` sentinel round-trip law mentioning `R` and `X` (else S108).
