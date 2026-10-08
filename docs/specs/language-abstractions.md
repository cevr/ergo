# Regular language abstractions for the bundled library

Status: authorized extension of the Wayfinder implementation goal, 2026-10-06. The owner asks for Go-like simplicity, Effect-style guarantees and Borgo-like ADTs/abstractions. Upstream source review and independent counsel identify concrete missing mechanisms; exact new syntax remains subject to executable examples and review.

## Design decisions

Keep `run` as the visible execution of a lazy effect recipe. A fiber is already running; a recipe is reusable program data. Preserve ordinary control flow and explicit public function success/failure/service contracts. Local function inference may remove redundant spelling, but it cannot silently widen a public row. Owner-directed [layer inference](layers.md) is a separate explicit rule: optional annotations bound inferred construction contracts.

Use one canonical type representation for nominal identity, applications, function parameters/results and effect rows. String display forms are derived output, not a second semantic authority. Share repeated type structure and keep provenance/evaluation analyses bounded independently; interning types alone does not bound an analysis that enumerates paths through them.

Separate the value produced by an expression from the failures/services incurred while evaluating it. A named effect-function value, a constructed recipe and an executed result are different contracts. Compute evaluation contributions once per checked node rather than repeatedly walking nested subtrees.

Carried callable, recipe and fiber rows belong to their canonical type identities; expression evaluation rows are separate facts. A branch join or record projection cannot replace a carried contract with its own evaluation row. Final checked facts must not accidentally retain an incomplete summary prepass. Named function values also contribute resolved declaration dependencies, including when passed as arguments; respect lexical shadowing when ordering summaries and selecting emission roots.

Canonical type positions serialize as bounded references to shared definitions, including nested callable parameters/results and application slots. Keeping a recursive legacy tree beside interned IDs defeats that boundary. Explicitly version the changed inspection schema and retain readable type displays as derived output. Qualify nominal declarations independently from their display names; interface content/version and compiler producer identity remain separate snapshot inputs.

Add ordinary typed function values and explicit finite row parameters together. A reusable helper must preserve its argument's failure/service requirements without a checker branch named after that helper. Instantiate row parameters from argument contracts, support finite union and concrete-label elimination, and reject unsupported ambiguous inference. General conditional type computation and whole-program inference are outside this design.

## Immediate soundness regression

The existing opaque `Handler` accepts a function requiring a service and loses that requirement when passed through a helper parameter. A public program with `route uses {Users}`, `serveIt(h: Handler) uses {Http}` and `main = run serveIt(route).provide<Http>(GoHttp)` currently checks despite missing Users. Independent counsel executed the resulting server and observed a missing-service defect; root independently verified the unchecked requirement in CLI inspection.

Further independent source probes at `4f6aed8` admit the same missing requirement through `if` selection of a handler and through a record's Handler field, while a direct local alias preserves the requirement. These are distinct acceptance cases for the common representation; a special repair to Http.serve's helper parameter alone is insufficient.

Replace that erasure with the common function contract. Re-express the current HTTP handler through it and diagnose missing services through the value-flow chain. Preserve existing correctly provisioned HTTP examples. A legacy Handler spelling may remain only as a sound explicit contract; it cannot erase arbitrary rows.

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

The owner prohibits nil/null language values. Required fields and callable results contain initialized admitted values; absence uses a closed alternative, including bundled `Option<T>`. Do not add nullable unions, implicit zero-value construction or unchecked `Some` contents when introducing generics or host types. [Absence and host boundaries](absence-and-host-boundaries.md) defines native nil/error adaptation and its separate wire-protocol meaning. Current nongeneric domain enums remain usable for explicit absence; generic Option and richer host adaptation remain pending implementation.

Multi-subject matching and named variant or-patterns provide reusable state/event decision functions. Diagnose missing pairs, unreachable arms and inconsistent alternative bindings through the ordinary matcher. Keep coverage and type instantiation bounded; exhausting a budget is a diagnostic, never an empty requirement row or a false exhaustiveness proof. Generic data and payload-aware recovery now have explicit Wayfinder tasks because the declaration-only [machine contract](state-machines.md) needs these ordinary mechanisms.

Payload-aware effectful recovery binds declared error fields, eliminates exactly the handled labels and adds the selected handler's rows. Preserve current behavior that a composite cause containing cleanup defects cannot be flattened into a recoverable expected failure. Reifying an outcome requires `Exit` success or failure with its full `Cause`; a four-way success/failure/defect/interruption enum alone loses composite causes and is insufficient.

Scoped acquisition must make acquisition plus finalizer registration cancellation-safe. Its surface should use the common typed-function/library interface where that is sufficient; a new keyword needs evidence that the ordinary interface cannot express the invariant. Provider sharing should remain explicit through recipes and materialized values; fallible acquisition needs rollback and completed release, and its failure-retention policy cannot be inferred from a generic memoization name.

These are finite next implementation contracts, not claims that collections, effectful recovery, public acquisition or fallible shared providers already exist. Each needs its own source cases, negative tests, both-target matrix and upstream behavior mapping before closure.

## Performance and restraint

### Zero-cost abstraction obligation

Strong abstractions are a destination obligation alongside fast compilation and
small executables. An admitted construct must make the illegal states and
invalid operations covered by its checked contract unrepresentable in checked
Effra source, while foreign and trusted behavior remains explicitly qualified,
without weakening its checked failures, service rows, ownership, cancellation
or completed cleanup. Its cost unit is a semantic
equivalence baseline: the Effra caller, an explicit Go caller and an explicit
TypeScript/Effect caller perform the same validation and observable work under
the same ownership/lifetime policy.

The implementation records whether the abstraction is erased, directly lowered
or retained behind a runtime representation. Matched receipts expose emitted
source, retained modules, executable bytes, allocations, dispatch and residual
checks. A candidate with unexplained abstraction-only cost remains unresolved;
neither an unequal fixture nor a weakened guardrail is a zero-cost result. The
Rust iterator, C++ Per.7/Per.11/P.9/Per.6 and Go compiler/escape-analysis comparisons in
[`PRIOR_ARTS.md`](../../PRIOR_ARTS.md#zero-cost-abstraction-comparison-2026-10-08)
are primary constraints and counterevidence, not a universal Effra claim.

The native Go acceptance control is optimized idiomatic Go performing the same
validation, failure/service rows, ownership, cancellation and completed cleanup.
The native target must match or beat that control on a matched workload; a
slower or inconclusive result remains unresolved. The JS target must pursue
every material measurable lowering or specialization opportunity, including
static `match` dispatch to `if`/`switch`, direct calls, join-point sharing and
generated effect-runtime paths where the emitted code benefits. Such generated
code may be machine-written rather than human-style source, but it preserves
the pinned default Effect-compatible ABI and userland runtime contract. A
many-times speedup is an ambition to test, not a current result or promise.

Measure canonical checking, import reuse, emission and generated runtime separately. Compare enum representations on matched codec/server workloads before changing them; an interface representation is not automatically slower and a flattened variant struct can waste space. Keep raw losing results. Avoid renaming established syntax merely to anticipate an unused feature; introduce data-method syntax only with real callers.

The [native server specification](native-server-contracts.md) consumes these mechanisms. Routing, retry, caching, queues and RPC framing remain library policies behind ordinary checked interfaces. No route-specific syntax, implicit dependency search or unchecked host conversions are introduced by this spec.
