# Direct native execution and build cost

Status: authorized performance follow-up, not an implemented optimization. The [retained backend diagnostic](../research/generated-go-build-cost.md) separates a 47.754-second Go build from a 3.894-millisecond executable run for 1024 sequential managed operations. A separate compiler profile attributes 77.61% cumulative sampled CPU to `ir.Reassigned`. These shared-host observations identify a lowering experiment; they do not establish a comparative speedup or a cold-build baseline.

The canonical function model must distinguish constructing a deferred recipe, forwarding that value, and executing it. Use that distinction to avoid repeated recipe-factory creation followed by immediate invocation in native code when the compiler knows the callee and the executed contract. One candidate is a direct execution entry shared with a thin lazy recipe constructor. Unknown function values, stored recipes and combinators retain their required dynamic execution path. A general helper boundary is also a valid measured alternative; no operation-specific benchmark shortcut is authorized.

Preserve argument evaluation count and order, lazy recipe construction, repeated execution of reusable recipes, lexical provider capture, invocation ownership, declared failures, defects and composite causes. Immediate execution must retain the same cancellation checkpoints, scheduler admission, child/finalizer ownership and interruption behavior. A pure function value is not an executed effect. Do not erase a scope, provider, handler or check solely because one performance fixture does not observe it. Fluent APIs must lower through the same checked contracts, without a dynamic registry that retains otherwise unused library facilities.

Every lowering candidate uses a semantic equivalence baseline: the same
validation, failure/service rows, ownership, cancellation and completed cleanup
must be observable in the Effra program, an explicit Go program and an explicit
TypeScript/Effect program. Record whether the candidate erases the abstraction,
directly lowers it or retains a runtime representation, then measure emitted
source, retained dependencies, executable bytes, allocation, dispatch and
residual checks. A candidate that wins by omitting a guardrail or by changing
the work is rejected; no current implementation or universal zero-overhead
claim follows from this contract.

Deliver after the [ordinary function/interface seam](language-abstractions.md), in compiling and gated units:

1. Retain an exact current baseline: source, compiler artifact, emitted files, executable, toolchain, commands, cache policy, host observations and separate frontend/emission/backend/execution timings. Use the existing long-body fixture, a small equivalent case, many short functions, stored and forwarded recipes, provider/catch/timeout/fork cases, and an ordinary managed server. Preserve historical receipts rather than replacing their source spelling or timings.
2. Implement the general lowering selected by source and profile evidence. Add focused semantic regressions that distinguish construction from execution and cover the obligations above on Go and JavaScript. JavaScript need not adopt the optimization, but its conformance behavior remains the comparator. Check emitted dependencies and executable size alongside build cost; a faster compiler is not permission to retain unused standard-library modules.
3. Measure old/new on matched source and toolchain with explicitly controlled cold, warm and edit scenarios. Distinguish frontend-only work, backend compilation, linking and execution. Compare a handwritten Go control with the same runtime operations and dependencies where that isolates lowering cost. Retain emitted source and raw repeated samples, including regressions. Profile again to show whether the identified hotspot changed. Admit no performance result while competing builds contaminate the comparison.

Acceptance requires identical observable conformance, full gates, race checks for changed ownership/runtime paths, independently reviewed emitted-code behavior, and a repeatable matched improvement for the problematic general code shape without unexplained regressions in the controls. If a candidate does not improve matched cost, retain its measurement and reject that candidate; continue investigating rather than claiming success from a smaller fixture, disabled optimizer, removed checks or a longer watchdog. Public performance statements name the measured stage and workload. General incremental package checking and host-import session caching remain separate work. Benchmark execution remains last under the measurement ledger after functional and lifecycle gates.
