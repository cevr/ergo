# Regular language abstractions for the bundled library

Status: authorized extension of the Wayfinder implementation goal, 2026-10-06. The owner asks for Go-like simplicity, Effect-style guarantees and Borgo-like ADTs/abstractions. Upstream source review and independent counsel identify concrete missing mechanisms; exact new syntax remains subject to executable examples and review.

## Design decisions

Keep `run` as the visible execution of a lazy effect recipe. A fiber is already running; a recipe is reusable program data. Preserve ordinary control flow and explicit public function success/failure/service contracts. Local function inference may remove redundant spelling, but it cannot silently widen a public row. Owner-directed [layer inference](layers.md) is a separate explicit rule: optional annotations bound inferred construction contracts.

Use one canonical type representation for nominal identity, applications, function parameters/results and effect rows. String display forms are derived output, not a second semantic authority. Share repeated type structure and keep provenance/evaluation analyses bounded independently; interning types alone does not bound an analysis that enumerates paths through them.

Separate the value produced by an expression from the failures/services incurred while evaluating it. A named effect-function value, a constructed recipe and an executed result are different contracts. Compute evaluation contributions once per checked node rather than repeatedly walking nested subtrees.

Carried callable, recipe and fiber rows belong to their canonical type identities; expression evaluation rows are separate facts. A branch join or record projection cannot replace a carried contract with its own evaluation row. Final checked facts must not accidentally retain an incomplete summary prepass. Named function values also contribute resolved declaration dependencies, including when passed as arguments; respect lexical shadowing when ordering summaries and selecting emission roots.

Canonical type positions serialize as bounded references to shared definitions, including nested callable parameters/results and application slots. Keeping a recursive legacy tree beside interned IDs defeats that boundary. Explicitly version the changed inspection schema and retain readable type displays as derived output. Qualify nominal declarations independently from their display names; interface content/version and compiler producer identity remain separate snapshot inputs.

Add ordinary typed function values and explicit finite row parameters together. A reusable helper must preserve its argument's failure/service requirements without a checker branch named after that helper. Instantiate row parameters from argument contracts, support finite union and concrete-label elimination, and reject unsupported ambiguous inference. General conditional type computation and whole-program inference are outside this design.

## Construct status

This is the current application of the [construct admission rule](../design.md#language-design-principles), from the 2026-10-07 construct audit (rows 1-41, numbered below), its independent review, the machine admission probes and the owner decisions recorded after the audit. It lists every audit row with its current verdict; a construct not listed has no verdict yet and must pass the rule before it is admitted. A construct stays only where it makes bad code unrepresentable and a library cannot, and compiler-special behavior is always spelled as a construct, never hidden in a library API. A verdict changes only when the evidence named for it is shown. The SHRINK rows, and `.catch`, `.recover` and `.provide` until their replacement mechanisms exist, describe current compiler debt being deleted, not the target design.

Where a later decision overrides the audit, the later decision wins: `machine` (row 28, audit UNDECIDED leaning SHRINK) and codec `derive` (row 30, audit SHRINK to a generic call) are KEEP, per the visible-construct refinement and the machine admission decision. JSX notation is not an audit row and is not KEEP, which means admitted under the unrepresentability rule; it is the first member of the [notation exception](../design.md#language-design-principles). Pipe syntax is its second member; see the n/a row in this table for its conditional verdict and the [Pipe operator](#pipe-operator) section for its contract. Pipe notation alone deletes none of rows 12-14 or 16, which still need their checker prerequisites.

| Row | Construct | Verdict | Note |
| --- | --- | --- | --- |
| 1 | `effect fn` versus `fn`, purity (EF105, EF106) | KEEP | needs effect typing |
| 2 | `run` | KEEP | the single sequencing form; adds only row union and owner materialisation |
| 3 | `raises` and `uses` rows (EF107, EF108), exported upper bounds | KEEP | a library cannot police callers' declarations |
| 4 | type and row parameters, `callable` constraints, callable variance | KEEP | |
| 5 | `fail E` | KEEP | generalisation over nominal failure parameters is a prerequisite below |
| 6 | `error`, `record`, `enum`, generic data, `_tag` (EF120, EF114) | KEEP checks; SHRINK spellings | the `struct` synonym and parenthesised variant payloads go |
| 7 | `match` coverage (EF117), product and or-patterns (EF121, EF137) | KEEP | |
| 8 | catch-all arm refusal (EF118) | KEEP | closed interpretation, not a budget |
| 9 | total `if` | KEEP | |
| 10 | `scope { }` regions (EF123) | KEEP | |
| 11 | `fork`, `.join`, `.interrupt`, `.cancel` | UNDECIDED | a library must keep parent-handle versus child-result owners and child-failure charging |
| 12 | `.catch<E>`, planned `.recover<E>` | SHRINK | to library functions once finite row membership and difference, and nominal failure parameters, exist |
| 13 | `.provide<S>(impl)` | SHRINK | as row 12, keeping provider owner relations |
| 14 | `.provide(Layer)` | SHRINK | provision becomes a library operation once rows 12 and the build-owner contract land; the layer graph checker stays (row 19) |
| 15 | `.timeout(ms)` | UNDECIDED | a library wrapper must pass the paired borrowed and acquired timeout controls |
| 16 | `.orFail()` | LIBRARY | |
| 17 | `service` | KEEP | |
| 18 | `impl` | KEEP | revisit with checked closures |
| 19 | `layer` with `merge`, `replace`, `provides`, `raises`, `uses` (EF130-EF134) | KEEP | rows cannot tell a shared node from duplicate nodes and drop edges and replacement provenance |
| 19a | layer `start` | UNDECIDED | |
| 19b | parameterised layers, `layer T(settings)` | UNDECIDED | |
| 20 | name-specific checker branches (`Files.openRead`/`LiveFiles`, the `Http.serve` callback policy, reserved builtin names) | SHRINK | to ownership carried by operation results, general callback-row absorption and qualified declaration metadata; each branch is deleted once paired evidence passes |
| 21 | ownership checker (EF123) and ownership in operation results | KEEP | only the checker sees value flow |
| 22 | `acquire` | LIBRARY goal; admission UNDECIDED | until a release-authority protocol (adoption or consumption of the release obligation) exists |
| 23 | no nil or null, initialised fields, `void` versus `()`; `Option` | KEEP checks; `Option` LIBRARY | |
| 24 | bare-recipe refusal (EF105), unused `let` lint (EFL001) | KEEP | |
| 25 | `import`, `import go`, `Foreign` | KEEP | `Foreign` is an ordinary service |
| 26 | `test_` discovery | LIBRARY | tooling convention |
| 27 | suppression directive with `EFL004` | KEEP | suppression validation for the [justify-don't-ban](../design.md#language-design-principles) policy |
| 28 | `machine` declaration, `Step`, static `Stay` check | KEEP | decided 2026-10-07; narrow scope, see the [state machine admission gate](state-machines.md#construct-admission-gate); audit: UNDECIDED, leaning SHRINK; superseded 2026-10-07 by the visible-construct rule |
| 29 | `Actor<P>` client projection and operation references | UNDECIDED | a general operation-reference mechanism must reject a wrong-protocol operation |
| 30 | codec `derive` | KEEP | compiler-fulfilled structural derivation, `derive name = Json.codec<T>(maxBodyBytes: N, maxDepth: M)` with required bounds; audit: SHRINK; superseded 2026-10-07 by the visible-construct rule |
| 31 | `opaque` | KEEP | a modifier on record and enum declarations, not a separate form |
| 32 | budget values | LIBRARY | required explicit choice, legal `unbounded`, justifier lint |
| 33 | Result `?` | UNDECIDED, unadmitted | |
| 34 | module constants, type aliases | KEEP (finite constant slice); type aliases UNDECIDED | Typed `i64`, `string` and `bool` scalar literals or direct aliases only; imports resolve only compiler-distributed public constants. Calls/effects, computed expressions and nominal constructors remain outside the constant boundary (DEF1 decision4). |
| 35 | general transactions | UNDECIDED | |
| 36 | mutable-container and portable-message admission | KEEP | |
| 37 | service roles (`Database at Primary`) | UNDECIDED, unadmitted | |
| 38 | generative identities, single-use authority, `-> borrowed` | UNDECIDED | |
| 39 | local mutation and loops | UNDECIDED | |
| 40 | infrastructure `output {}` | LIBRARY goal; syntax unadmitted | |
| 41 | finite-profile limits (EF127, EF119, `==` and `+` restrictions) | not prohibitions | support limits, not invariants |
| n/a | JSX view notation | ADMITTED (notation exception: 1:1 sugar, no semantics) | planned; the view lane has not landed. One-to-one sugar over bundled library calls; first member of the class (decided 2026-10-07) |
| n/a | Pipe operator | ADMITTED (notation exception, conditional on the P2 desugared-call hover/view check) | second member of the notation exception; see [Pipe operator](#pipe-operator) |

## Handler soundness regression (historical)

This section records the regression that motivated the function contract; it is resolved. The opaque `Handler` accepted a function requiring a service and lost that requirement when passed through a helper parameter. A public program with `route uses {Users}`, `serveIt(h: Handler) uses {Http}` and `main = run serveIt(route).provide<Http>(LiveHttp)` checked despite missing Users. Independent counsel executed the resulting server and observed a missing-service defect; root independently verified the unchecked requirement in CLI inspection.

Further independent source probes at `4f6aed8` admitted the same missing requirement through `if` selection of a handler and through a record's Handler field, while a direct local alias preserved the requirement. These were distinct acceptance cases for the common representation; a special repair to Http.serve's helper parameter alone was insufficient.

The repair replaced that erasure with the common function contract and diagnoses missing services through the value-flow chain. HTTP handlers are now ordinary `HttpHandler` function values passed to `Http.listen`; `Handler` was removed with `Http.serve` on 2026-10-07. The acceptance list below remains the contract for function values.

Acceptance:

- The missing-Users program rejects before build, including aliases and helper forwarding.
- A function with narrower failures/services can satisfy a declared wider callback contract; the reverse rejects. Check parameters and success types soundly as well.
- Function contracts survive supported locals, parameters, provider configuration and record fields; any unsupported placement diagnoses.
- Forward calls and generic helper composition preserve row contributions. Concrete catch/provide operations remove only their named labels; abstract-label subtraction must be explicitly supported or diagnosed.
- Borrowed input provenance remains distinct from newly acquired invocation results through function calls. Named functions are the first supported values; closures require explicit capture checking before admission.
- Unresolved callback-result provenance remains a deferred callable relation or conservative potential ownership, never harmless unknown. Paired borrowed/acquired controls cross multiple forwarding levels and declaration-order permutations; supported conditional callees preserve every possible acquisition. A scope inside a generic helper may conservatively diagnose unresolved ownership until a checked obligation model is available.
- CLI/MCP expose the same canonical function/application/row contracts and useful missing-requirement paths.
- Existing source checks, Go/JS behavior and public diagnostics remain truthful. Adversarial nested types and helper fan-out have bounded checking receipts.

## Subsequent reusable data and recovery

First-order type parameters, ordinary generic closed enums and containers should support Option/Result and reusable collections without one compiler case per library type. Retain explicit boundary signatures and supported-layout diagnostics. Pure data outcomes and an effect's execution failure remain distinct; a future Result propagation operator must not silently execute effects.

The owner prohibits nil/null language values. Required fields and callable results contain initialized admitted values; absence uses a closed alternative, including bundled `Option<T>`. Do not add nullable unions, implicit zero-value construction or unchecked `Some` contents when introducing generics or host types. [Absence and host boundaries](absence-and-host-boundaries.md) defines native nil/error adaptation and its separate wire-protocol meaning. Ordinary generic records and closed enums use the common finite template owner, complete application arguments, constructor substitution and exhaustive single-subject match evidence. Bundled Option/Result are ordinary instances of that contract; richer host adaptation and typed recipe containers remain separate implementation obligations.

Multi-subject matching and named variant or-patterns provide reusable state/event decision functions. Diagnose missing pairs, unreachable arms and inconsistent alternative bindings through the ordinary matcher. Keep coverage and type instantiation bounded; exhausting a budget is a diagnostic, never an empty requirement row or a false exhaustiveness proof. Generic data and payload-aware recovery now have explicit Wayfinder tasks because the [machine contract](state-machines.md) needs these ordinary mechanisms.

### Implemented product matches and alternatives

`match a, b { … }` evaluates its subjects once, left to right. Each arm names one pattern cell per subject, separated by commas; a cell lists named-variant alternatives separated by `|`, which binds tighter than the comma: `State.Idle | State.Active { key }, Event.Close => …`. Two real callers chose this spelling: a session state × event step table, and `Data.Option` × `Data.Result` (or a generic `Reply<T>`) absence pairing. It reads like the arm list it replaces, needs no tuple value and keeps the existing variant-pattern syntax. Catch-all cells remain rejected under the closed-data policy.

Alternatives in one cell bind the same names with identical payload types, callable failure and service rows included: rows are never unioned or taken from one alternative, so `A { f } | B { f }` over `effect fn() -> string` and `effect fn() -> string raises {Bad}` payloads is `EF121`. The bound value joins every alternative's payload ownership, captures and callable evidence. Names stay distinct across cells. The checker computes usefulness over closed variant sets (Maranget-style specialization, with variants that select the same arms explored once): missing combinations report declaration-ordered witnesses such as `missing match arm for Session.Closed, Event.Close`, at most eight with an explicit omission notice; unreachable arms and unreachable or duplicate alternatives are `EF117`; binder errors are `EF121`. One work budget (`maxMatchCoverageWork`) covers every question for a match. Exhausting it is `EF137`, which refuses the match without any coverage claim or plan.

The checked first-match plan holds subjects, per-arm cells and binders. Go and JavaScript both lower that plan: subjects into temporaries in order, each tested subject's variant decoded once, then ordered arm tests sharing one emitted body per arm. Neither backend re-derives coverage.

Payload-aware effectful recovery binds declared error fields, eliminates exactly the handled labels and adds the selected handler's rows. Preserve current behavior that a composite cause containing cleanup defects cannot be flattened into a recoverable expected failure. Reifying an outcome requires `Exit` success or failure with its full `Cause`; a four-way success/failure/defect/interruption enum alone loses composite causes and is insufficient.

Scoped acquisition must make acquisition plus finalizer registration cancellation-safe. Its surface should use the common typed-function/library interface where that is sufficient; a new keyword needs evidence that the ordinary interface cannot express the invariant. Provider sharing should remain explicit through recipes and materialized values; fallible acquisition needs rollback and completed release, and its failure-retention policy cannot be inferred from a generic memoization name.

These are finite next implementation contracts, not claims that collections, effectful recovery, public acquisition or fallible shared providers already exist. Each needs its own source cases, negative tests, both-target matrix and upstream behavior mapping before closure.

## Pipe operator

Status: shipped notation (2026-10-08, lane P1). `x |> f(args)` is `f(x, args)`: the piped value is positional argument 1, so it always fills the first declared parameter. The rewrite happens in the parser, before binding or checking, so the checker and both emitters see an ordinary call. The compiled output equals the hand-nested program's, apart from the source-revision line and the source positions that follow an edited byte offset (see Construct status for what the equivalence gate compares). The [pipe example](../../examples/pipe.ef) shows each rule below.

```
Postfix  := Primary { "." Name | TypeArgs | "(" Args ")" | Fields | "|>" PipeCall }
PipeCall := Name { "." Name } [ TypeArgs ] "(" [ Args ] ")"
```

- **Form.** The right side is a static name path followed by exactly one argument list. A bare `x |> f`, a parenthesised callee, a keyword form such as `run g()` and a literal are EF002; the bare case is anchored at `f` and says `write f()`. There is no placeholder, last-argument or bare-function form, so there is one canonical spelling and the arity is always visible.
- **Associativity.** `x |> f() |> g(b)` is `g(f(x), b)`. After the call the chain continues on the result: `x |> f().len` is `f(x).len`. The `.` after `|>` starts a path, so `x |> M.timeout(ms: 5)` is an ordinary call to `M.timeout`, not the postfix `.timeout` intrinsic. This is a deliberate exception to "the ordinary call the author wrote": the nested spellings `S.timeout(x)`, `S.orFail()`, `S.provide(...)` and `S.catch<...>(...)` parse as the method intrinsics after any receiver, so a service operation with one of those names is unreachable by nested call but reachable by `x |> S.timeout()`. Tests pin both readings. The admitted dot-method lanes (DOT0-DOT6, decided 2026-10-08) make `.catch`, `.provide`, `.timeout` and `.orFail` ordinary `effra/effect` methods and remove the intrinsics, and this exception with them.
- **Precedence.** `|>` is in the postfix chain with `.`, call and type application. `run` and `fork` take the whole chain: `run x |> f()` is `run f(x)`, and `(run x) |> f()` pipes the result. This matches the existing `run r.timeout(5)` reading and makes the intrinsic-to-pipe rewrite a local token substitution.
- **Binary operators.** A pipe chain beside `+` or `==` without parentheses is an EF002 at the `|>`, so `a + b |> f()` is never silently read one way or the other. Effra's `+` is string concatenation, and the languages split on it. Gleam's string `<>` binds looser than its pipe, so `a <> b |> f` is `a <> f(b)`, while its numeric `+` binds tighter, giving `f(a + b)`. Elixir's `<>` binds tighter than `|>` (`f(a <> b)`), and ReScript's `++` is looser than `->` (`a ++ f(b)`). The `==` refusal is a conservative owner choice, not an ambiguity fix: Elixir, Gleam and ReScript all read `a |> f() == b` as `f(a) == b`, and Effra costs the parentheses in `if x |> f() == y` to keep one rule for every binary operator. Write `(a |> f()) + b` or `a + (b |> f())`. A test fails if a binary operator is added without a recorded decision about the pipe.
- **Named arguments.** Positional arguments precede labels, so prepending the piped value is always well formed: `x |> wrap(open: "<", close: ">")` is `wrap(x, open: "<", close: ">")`. Labelling the first parameter is EF106 "the piped value already binds parameter text; remove label text". A callee without parameters is EF106 at the `|>`. A recipe piped into an ordinary parameter, as in `run load() |> shout()`, adds the hint that `|>` binds inside `run`.
- **Evaluation.** The callee evaluates nothing and the piped value is written first, so source order is evaluation order and the pipe adds no temporary or closure. (A call that reorders labels already lowers through an argument adapter; piped or nested, the adapter is the same.)
- **Tooling.** `Expr.PipeSpan` records the `|>` token for diagnostics, which read it for wording and anchors only; acceptance, checking and emission never do, and a test pins that by erasing it. The formatter keeps the author's breaks, indents each line-leading `|>` one continuation level and spaces the operator.
- **Library convention: the subject comes first.** Bundled and user APIs that are meant to be piped put the value they transform in the first parameter, as Elixir, Gleam and Effect's data-first forms do. No language rule enforces it. Parameter names remain public API through labels. Receiver methods (lanes DOT0-DOT6) are the dot spelling of the same call: `u.m(x)` is `User.m(u, x)` is `u |> User.m(x)`, with the receiver as the subject.

Equivalence gate: the differential rewrites every static-callee call with a positional first argument in the `.ef` files and Go-test programs into pipe form, except calls that hold a comment, label the first argument, parenthesise the callee or are already piped. It compares each target's compiled artifacts and statuses: JS entry, library, `.d.mts` declarations and test emission, and Go build and test emission, with rejection codes. Two source-position patterns are masked (layer binding node IDs and Go NodeSpec positions); a control proves nothing else is. A control that appends the piped value last must fail it.

## Performance and restraint

Measure canonical checking, import reuse, emission and generated runtime separately. Compare enum representations on matched codec/server workloads before changing them; an interface representation is not automatically slower and a flattened variant struct can waste space. Keep raw losing results. Avoid renaming established syntax merely to anticipate an unused feature; introduce data-method syntax only with real callers.

The [native server specification](native-server-contracts.md) consumes these mechanisms. Routing, retry, caching, queues and RPC framing remain library policies behind ordinary checked interfaces. No route-specific syntax, implicit dependency search or unchecked host conversions are introduced by this spec.
