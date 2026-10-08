# Managed Go runtime

The native prototype uses `runtime/effra`, a Go-standard-library runtime with typed lazy closures and managed goroutines. The JS target emits pinned Effect with a small ownership policy over Effect fibers, scopes and causes. Shared conformance tests establish child-before-parent cleanup, unobserved failure propagation, and timeout cleanup-defect preservation. Go imports, Files, Runtime and Http remain Go-only (EF110). This is a tested common lifecycle subset, not complete provider parity.

## Lifecycle contract

`scope { ... }` executes a block inside a new owning scope and preserves its result after cleanup. A scope goes Open → Closing → Closed: stop admissions, request child cancellation, complete adapter abort hooks and admitted acquisitions, wait for owned child cleanup, then release resources in reverse acquisition order. A successful acquisition that finishes during closure is released once before closure completes.

`scope { body }` executes its body under a fresh owning scope. Its non-recipe result becomes visible to the caller only after owned child shutdown and resource cleanup complete. Failures, defects, interruption and accompanying cleanup causes retain the ordinary scope contract.

A final expression whose value is a recipe is not implicitly executed and is not admitted as a top-level scope result. It reports EF105 with a scope-specific explanation and a suggested `run` edit. Binding an unused recipe does not execute it.

`run expression` executes exactly one recipe layer under the current scope, contributes that execution’s failure and service rows, and yields its success value. If that success value is another recipe, it remains a recipe; executing it requires another explicit `run`. The scope-tail rule still applies.

No returned value or transitive capture may retain a managed resource owned by the closing scope. Proven outer-owner borrows remain valid; unresolved managed ownership is handled conservatively. Safe inert recipes carried in checked data are not implicitly executed or blanket-rejected. Recipe-result function slots and branch value selection retain their existing rules.

`fork recipe()` admits a child before starting its goroutine. Its service context is inherited lexically. `run child.join()` awaits its result, `run child.cancel()` requests cancellation, and `run child.interrupt()` requests cancellation and awaits completed cleanup. Normal interruption is acknowledged by interrupt; real child failures/cleanup defects are preserved. Unobserved child failures propagate at owner closure. The checker does not charge a child's failure row at the `fork`: the failure is pending from the fork until a completed `join` or `interrupt` of that child observes it, on every path to an exit, and `recover` and `catch` do not observe it. A pending failure is raised as an ordinary failure at the owner edge that closes over the child (a `scope`, a fork child, a `timeout`, a provision or the root), so the function containing that edge must declare it (EF107 otherwise); returning, branching on or running a fiber keeps its evidence, while carrying it through a parameter, payload, joined result or callable contract is refused. The runtime raises an ordinary failure only when exactly one failure reaches the edge. On a close that is not cancellation-aborted, the body's failure together with an unobserved child's and the failures of two children reach the edge as one composite cause, which no handler matches and no row can declare; the checker refuses the function whose owner would raise it (EF107, `composite cause`). Join or interrupt the child first. The root is the exception: it permits a composite whose typed components `main` declares, and the process exits 1 like any declared failure.

At the transition from Open to Closing, an owner is cancellation-aborted if its body exit contains interruption or cancellation has already been requested on its executing fiber. This classification is fixed before close requests child cancellation; later requests do not change it. A cancellation-aborted owner waits for all owned shutdown and cleanup, but discards the ordinary typed failures of children it has not observed. Defects and cleanup failures are preserved. The owner's own body exit is preserved. This rule applies at every nested owner. On a non-aborted close, unobserved child failures continue to propagate. Abandoned typed failures are not delivered to a handler, caller or diagnostic channel, so the interruption of a running fiber, a scope closed over a cancelled fiber and a timeout which fires over unobserved children are the cancellation alone, never a composite with a child failure. Effect 4.0.1 drops unobserved child failures on every exit; Effra drops them only here and keeps them on a normal close. Eio preserves a real failure even while its switch is cancelling and drops only `Cancelled`; Effra's fork is latent, so a child which has not been observed has no observer to report to once its owner is abandoned.

`.timeout(ms)` is lazy, adds `Timeout` and `Scheduler`, and runs inside an owned deadline scope. It waits for the operation's shutdown and cleanup, so elapsed time can exceed the deadline. When the deadline wins, the timed computation is abandoned: its ordinary typed failures are discarded, while defects and cleanup failures are preserved. A successful deadline produces `Timeout`; a failed deadline preserves its selected cause. Both outcomes await the timed computation's shutdown and cleanup. Interruption of an already-completed child still re-raises that child's retained non-interruption failure. A child which fails at the instant of the deadline is a race between two single declared causes (the failure if the work wins, `Timeout` if the deadline does); the outcome is bounded by the declared row and is not a composite. The targets may pick different winners of that race (Go takes either branch when both are ready; the JS deadline has been observed to win every time), and a program must not depend on which. In live Go execution it uses the process timer driver; in tests, the explicit scheduler driver controls both `Clock.sleep` and timeout deadlines. A provider that implements only `Clock.sleep` cannot control a timeout. Durations must be 0–2,147,483,647 milliseconds; invalid runtime durations are defects.

`Sync.latch()` creates an opaque, one-shot `Latch`. `Sync.signal(latch)` is idempotent, and `Sync.await(latch)` scopes cancellation to the waiting fiber. A nil handle is an invalid-latch defect. The Go `TestScheduler` exposes `AwaitRegistration` and strong `Adjust` operations: each deadline selection and target commit observes activity, wake reservations and runnable cleanup/publication continuations atomically. A runnable managed continuation blocks advancement; a continuation parked on a registered virtual timer or managed signal may remain pending, so a partial adjustment can return at its target before cleanup completes. A later adjustment or signal resumes that cleanup, while one adjustment drains every reachable intermediate deadline. Only managed waits participate in this observation; unmanaged goroutines and foreign blocking calls remain outside the virtual scheduler and can delay completion. `Advance` remains a compatibility alias for `Adjust`.

Cancellation is cooperative. Managed waits and generated effect boundaries observe Go context. Pure CPU work and blocking foreign APIs may delay shutdown. Go acquisition/registration and both targets’ scope finalizers mask logical cancellation; foreign acquisition must eventually return. An adapter can register an idempotent `Scope.OnCancel` hook before blocking work to unblock an API that needs an explicit close/abort. Hooks must return and must not close or wait on their own owning scope.

Exits preserve named failures, defects and interruption separately, including additional cleanup/child causes. `.catch<Tag>(value)` handles a lone matching failure; it does not erase accompanying cleanup defects. Managed panics become defects while cleanup runs. Fatal runtime/process termination and unmanaged goroutine panics are outside this protocol.

## Small standard library

| Service / provider | Operations | Contract |
| --- | --- | --- |
| Console / Stdout | `log(string) -> void` | Explicit console capability |
| Clock / LiveClock | `sleep(i64) -> void` | Cancellation-aware millisecond wait; JS uses bigint input |
| Scheduler / LiveScheduler | `sleep(i64) -> void`, `advance(i64) -> void`, `awaitRegistration() -> void` | Explicit deadline authority; `TestScheduler` controls virtual sleeps/adjustment and `LiveScheduler` is only valid for live execution |
| Sync / TestSync | `latch() -> Latch`, `await(Latch) -> void`, `signal(Latch) -> void` | Shared one-shot synchronization; waiter interruption does not consume the handle |
| Env / LiveEnv | `get(string) -> string` | Empty string for absent values; this is not a presence test |
| Files / LiveFiles | `openRead(string) -> File`, `readText(File) -> string`, `readFile(string) -> string` | IoError; openRead attaches release to the current scope; readFile opens a narrower scope |
| Http / GoHttp | `serve(string, handler) -> void` | IoError; owns listener and waits for request cleanup on shutdown |
| Runtime / RuntimeLive | `inspect() -> string` | JSON metadata for the current owning scope |

Files use synchronized managed handles; using a handle after its owner closes produces IoError. This is a runtime guard, not region typing or proof against every mutable alias. Native reads are ordinary blocking Go file reads and may delay cancellation. File reading currently buffers the entire content; streaming/bounded I/O remains future work.

Runtime snapshots report scope ID/state, acquisition count, cancellation request, resource count/labels, and child states Running/Cancelling/Done. Child completion means its cleanup completed. Lists are limited to 100 entries, labels to 256 bytes, and truncation is reported. Closed scopes clear owned references. Snapshots are observational, not an atomic freeze of all tasks; labels may identify application resources. No payload dump, process-wide task traversal, wait-reason tracing, or MCP runtime control is exposed.

Try `./bin/ef run examples/lifecycle.ef`. Each provider remains explicit and replaceable through the same nominal service interface used by user implementations.

## Go interop seam

At the Go runtime interface, `FromGo(func(context.Context) (A,error))` constructs a deferred call. It passes the managed context and preserves both returned values in `GoResult[A]`; a returned error is initially native data. The adapter must honestly state whether its API observes context. No goroutine is spawned just to hide a blocking call, and no signature is treated as proof of cancellation or purity.

`OrFail(recipe)` explicitly adapts the returned error to GoError. Its payload contains both the native error and partial value. A panic remains a defect; observed context cancellation remains interruption. Resource-owning APIs use `AcquireRelease`, whose acquisition error is currently classified as IoError in this prototype; more general domain acquisition policies remain future work. APIs needing an abort hook register `OnCancel` before admission to blocking work.

The runnable [Go example](../examples/go-interop/main.go) calls real `io.ReadFull`, retaining its partial count and `unexpected EOF`, then demonstrates explicit error adaptation and a context-aware cancellation boundary:

```sh
go run ./examples/go-interop
# raw: count=3 data="abc" error=unexpected EOF
# adapted: GoError partial=3 error=unexpected EOF
# cancelled SDK: Timeout
```

Automatic source imports now consume Go export data for primitive package functions. Foreign/Host is the explicit capability for these deferred calls. See [interop](interop.md) and [imports example](../examples/imports.ef). Imported fields/methods and persistent signature caches remain unsupported.

## HTTP server

Run `./bin/ef run examples/http.ef` from the repository. It prints `listening http://127.0.0.1:PORT`; port zero lets the OS select an available port. Use that URL with `/health`, `/users/42`, `/users/slow`, `/users/missing`, or `/file`.

`Http.serve` accepts a reference to an effect function taking one string path and returning a string. Its declared service requirements flow into the server recipe. Request failures, defects and interruption become a generic HTTP 500 response; the recipe itself admits listener/startup IoError. The restricted handler reference is not a general higher-order type system.

Each request executes inside a fresh managed scope, with cancellation linked to its connection and server lifetime. SIGTERM stops admission, cancels requests, and waits for handlers and their cleanup before returning. A foreign call ignoring cancellation can delay shutdown; there is no detached timeout escape. The Go entry currently reports interruption with exit status 1. Header reading has a five-second timeout; routing, request bodies, streaming and configurable server policies remain future work.
