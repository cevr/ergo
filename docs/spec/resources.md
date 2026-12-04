# Resources and automatic release

Status: **partly implemented**: every rule below is checked, and the build releases what the rules release: resource types, the ownership flow of locals, parameters and temporaries, aggregates, containers and unions, tasks, structured lends and the providers a `with` builds. The [Visibility](#visibility) of releases in tools is designed.

Terms: [GLOSSARY.md](../../GLOSSARY.md). Every acquisition releases once on every exit without `defer`.

## What is a resource

1. **R1.** A type is a resource if it implements `Closer` (`type Closer { own Close() }`), includes `Closer`, is an operation type whose operation takes (`takes`, [grammar](grammar.md) Declarations 13) a resource argument at that instance (`queue.Queue[File]`), or is a record, union, tuple, slice, `Map`, or `Option` holding one (R34). `Close(x T)` with no other param, result, or failure row meets `Closer` ([types](types.md#interface-assignability) 1; S106 else); plain `Close` is an ordinary function. Other types **cross** and copy freely; generic decls carry no mark (`Stack[int]` crosses; `Stack[File]` does not). Recursive types hold resources only if a cycle member holds one directly. Function values, `*T` borrows, and operation types without `Close` or taking ops (`queue.Queue[int]`, `actor.Actor`) cross (shared handles). `Task` and `tasks.Set` include `Closer` and are resources ([runtime](runtime.md#tasks) 3); actor handles are shared handles. Resources have no zero value (`let f File` is S108). Go bindings with `implements Closer` (`Close()`, `Close() error`, or `..io.Closer` in a Go interface) and `go.Ref[T]` of one are resources; automatic-release `Close` errors are defects, and Go package variables are borrowed ([interop](interop.md#resources)).
2. **R2.** Releases declare no error row: `implements Closer` over fallible `Close` is S106; an operation type including `Closer` with fallible `Close` is a type error. Go's `Close() error` meets `Closer` ([interop](interop.md#resources) 1–3). Defects join the exit cause ([runtime](runtime.md#exit-causes)); fallible cleanup handles errors inside `Close`.
3. **R3. Generated `Close`.** Records with resource fields get a generated `Close` closing fields in reverse declaration order (tuples last first, active union variant, `Option` value). Hand-written `Close` runs first, then generated field releases, for automatic release, `x.Close()`, and operation `Close` (R23). Parts release past earlier defects, keeping all defects (R9); providers release likewise at `with`. Dropping `own T` in generic bodies is S108; unmarked `T` binds no resource.

## Owner scope

Functions owning only values with own `Close`—no drop flags, field masks, reassignment, taking std calls, `with`, or moving captures—may use up to 64 stack slots and a bit set instead of an owner list; literals and other frames use the owner list. Blocks, temporaries, and loop iterations release at checked ends; one Go defer handles exits (including panic), keeps defects, and releases returned values on cleanup failure.

1. **R4.** Every resource has one owner scope: its acquiring block or move target. Blocks and literals cannot hand off values owned by an enclosing function.
2. **R5. Release at scope end.** Owner scopes close owned resources in reverse acquisition order on every exit (normal, `return`, failure, defect, interruption), keeping all defects. Aggregates, unions, and containers use generated releases (R3). Returned values stay registered until frame exit succeeds and release if it fails (R10).

   **Release needs.** Releases run each part's `Close` (R3) in the owning frame, charging capabilities once at acquisition: name (local/taken param), expression (temporary), call (std dropped result), or base (uncopied update/spread field, R43). Enclosing `with`s provide them; missing written rows are S102 (`ergo fix`): "Res.Close, run by the release of Res here, requires Console, which is not in the capability row of function Drop and no with provides it; write: func Drop(x Res) needs Console takes x". Unannotated literals infer it. Owned values charge even if handed off on all paths; `return`/tail values belong to the caller and charge nothing. `with` providers charge at `with` ([Context ownership](#context-ownership-as-built) 6). Operation-type conversion drops outer environments, so needing a capability absent from its `Close` is S108: "the release of Res runs Inner.Close, which requires Log, which the interface's Close does not".
3. **R6. Loop iterations.** Loop bodies are own scopes: resources acquired inside close at iteration end (`break` and `continue` included), not function exit.
4. **R7. Failure during acquisition.** Later acquisition failures close earlier resources before escaping. In `with` (named or inline like `try openB()`), failure, defect, or stop in a later constructor registers nothing for it and closes earlier providers, last built first, before leaving `with`. Locals before a failing `try` release when failure leaves.
5. **R8. Atomic registration.** Acquisition and release registration are one masked step ([runtime](runtime.md#i2-automatic-masks)): `with` providers with checked `Close` build and register masked (observing stops at the next interruption point), and owned locals register on receipt with no interruption point between.
6. **R9. Release runs masked.** Releases run uninterruptibly to completion even on interruption; later releases run past earlier defects, and all defects join the exit cause ([runtime](runtime.md#release-masks-as-built)).

## Moves

Moves transfer ownership; using a moved binding is an error.

1. **R10. Return.** `return r` moves `r` to the caller. New returned values (call, literal, `try`, arms of returned `if`/`match`/`catch`, body tail) and owned locals yielded by returned `if`/`match` stay frame-held while the frame owns values or return temporaries until exit is known, closing on later release defects.
2. **R11. Provider field.** Resources in provider fields move into the provider, becoming resources (R1) closed by `with`. Provider expressions are args (R16, R43): places (local, param, package `let`, field path) are **lent** to `with` (kept by owner, usable during/after, released by own scope); calls, literals, and `try` values are owned and released by `with`. Inside the block, lent owners cannot be handed off, closed, or replaced (R28): S108 "m is lent to the with at 11:3 until its block ends, so it cannot be handed off, closed or replaced inside the block". Multiple `with`s of one local are legal; package-`let` elements (`shared[0]`) are S108 "names the package let shared, which has no owner". Lending `with`s open a scope ([Context ownership](#context-ownership-as-built) 3), draining tasks and rejecting escaping held contexts.
3. **R12. `go`.** `task.Go`/`tasks.Go` captures lend if R27 holds and move the whole local else, registering before the first interruption point and closing before `Wait` returns. `tasks.Set` rejecting with `Closed` releases moved captures immediately. Restarting Set members own moved captures once outside runs and lend them to each run (R30), forbidding hand-off; borrowed captures keep their owner.
4. **R13. Channel send.** Channels with resource elements are errors in v0 ([Channels](#channels)); queues move via `Push`/`Pop` and release remaining elements on close ([runtime](runtime.md), Queues 7). Types keeping taken values declare `..Keeping[T]` (`drain() []T takes`, unexported, only `queue.Queue[T]` and `Task[T, E]`); declaring `drain` without it keeps nothing and refuses conversion (R22). Releasing `Keeping[T]` calls `drain` after `Close` and closes drained values last first; zero-arg `Seq` ops (`Values()`) yield owned elements (R35).
5. **R14. Aggregate construction.** Building a record, tuple, slice, array, or map with resources moves them into the aggregate, becoming a resource in the receiving scope (or temporary scope if a composite literal is lent, R43).
6. **R15. Assignment.** `let q = r` and `x = r` move `r`; resources never copy.

## Structured lend

Tasks may borrow resources if guaranteed to stop and drain before the borrow ends. Borrowed captures keep identity without cloning, omit the child's owning list, and ignore failed Set admission; runtime facts (`CallbackKeeper`, `DrainsLends`) are never inferred from spelling. An aggregate's task field borrowing earlier fields preserves this across boundaries (taking earlier fields fails until drained; whole moves keep release order).

1. **R27. Borrow lifetime.** `task.Go` blocks capturing `x` **lend** `x` instead of moving if the `Task` stops and drains before the borrow ends on every exit:
   - **Root owner.** Borrowed values have a root owner (itself, or aggregate/container root for field/index/loop/match bindings); borrows end at that root's release (R5/R3 edges included).
   - **Incoming borrows.** Lent params (R16) and values from them have an external root outliving the call, ending at return.
   - **Release before the end.** `Task` belongs to a scope/aggregate releasing before the root owner (`with` included, R5, R3): bound later in the same scope, nested scope, later-declared field, or container/aggregate meeting one of these (for incoming borrows, any local scope qualifies).
   - Violating this on move or return is an error.

   Else capture moves owned `x` (R12), and fails if `x` is lent (R17) or index/field-borrowed (R35, R36).
2. **R28.** While a task holds a structured lend of `x`, `x` and its root owner cannot be consumed, moved alone, replaced, or converted. Draining first (`t.Stop()`, `t.Wait()`) ends the lend (`Stop` lends its receiver); single-path drains do not end it on others. Moving `x` and the task together into one aggregate preserves the lend if ordered (R27).
3. **Lossless wrapping.** Helpers receive `x` as an incoming borrow outliving the call, so tasks drained before return satisfy R27; factoring start-and-drain into a helper never breaks valid code.
4. **R29.** Within one composite literal, a `task.Go` field may lend a resource given to an earlier field; fields evaluate in order and the literal satisfies R27 on completion.

## Lending

1. **R16.** Passing a resource as an argument lends it; the caller keeps ownership and may use it afterward.
2. **R17.** Lent resources cannot be stored, returned, sent, placed in a handed-off aggregate/container or lent literal, or captured by an escaping closure or `go` inside the callee, except via a structured lend (R27, R31) released before return; lending and consuming `r` in one call is an error. Unexported functions without `own` infer `own` across the call graph; exported functions, methods, ops, externs, `main`, and function types write `own`, and taking more than declared is S108.

   **A declared root owns its handles.** A *handle* is a non-resource operation-type value (`sync.Ref`, `actor.Actor`) or aggregate holding one; a *declared root* implements `Closer` or is a `*T` borrow of one. Handles read from a root are lent (R17, R39): usable/lendable, but returning, putting in a literal, binding/handing off `let`, passing to a taking call, or assigning elsewhere is S108 "b.h cannot be handed off (…): it holds a handle that b owns, and b implements Closer" (`for`/`match`/`let` bindings too). Writing back to the handle's place (`b.hs = b.hs.Append(x)` on `*Board`) is admitted; `Board{..b}` moves `b` whole; plain fields are plain data. Owned locals written in place (`&r`, `*T` call, field write) read at release and use owner-list lowering. Known gaps: non-taking storing calls, closure captures, `*Root` borrows returning handle slices, and std in-place writes are unchecked.
3. **R18.** Lending needs no lifetime annotations, because lent values never escape the call.
4. A lend of a `Task` lets the callee read it but not `Wait` or `Stop` it.
5. `testing.Script[S]` retains call arguments past the call, so capabilities with ops taking a resource (lent or taken) cannot form a `Script`: S108 at the type arg ([stdlib](stdlib.md#testing) 7).

## Closures

1. **R30.** Non-escaping closures (including trailing blocks) lend every captured resource for the call's duration.
2. **R31.** Escaping closures may capture resources only under R27: the owner keeping the closure must release before every captured resource's borrow ends (root release, or return for incoming borrows), on every exit (e.g. `set.Go(func() { actor.Pump(b, signals) })` requires `set` bound after `b` in the same scope).
3. **R32.** While such a closure may still run, consuming the captured resource is an error (`b.Stop()` before `set` is consumed).
4. **R33.** Every other escaping capture of a resource is an error.

## Containers

1. **R34.** A slice, array, or map whose element type is a resource is itself a resource (R1).
2. **R35.** Copying such a container moves it (R15). Indexing (`xs[i]`) lends the element, keeping `xs`'s root owner (R27); consuming through an index (`xs[i].Close()`, `running[j].Wait()`, `ts[k].Stop()`) is an error. `for x in xs` lends each element (hand-off is S108); `for v in q.Values()` over a queue owns each `v`, requiring hand-off or release on every exit (`continue`, `break`, `return`, failure) per [Pattern owners](#pattern-owners-r39). Since `Seq[T]` has no owner, `q.Values()` on a resource queue is admitted only as a `for-in` range (or parenthesized/in a function literal); else S108 "q.Values() yields the queue's values of Res, each owned by the code that iterates it, and only a for-in over the call releases them; a Seq has no owner, so it cannot be kept or passed on (resources R35, Q7); write for v in q.Values() { … } here", and `q.Values` is S108 "q.Values is a method value of Values on q, a resource; …" (R19). Resource queues cannot instantiate operation-constrained type params lacking `Close` or convert to them (R22); in `[T own]` bodies (R44, [types](types.md#generics) 9), `q.Values()` outside `for-in` or method values on `T`-dependent resources are S108 (unmarked `T` refuses resource args at call). Plain-data queues keep every form.
3. **R36.** `let value, rest = slices.Take(xs, i)` and `let found, rest = m.Take(k)` move the element (or `Option[V]`) out and consume the source, giving separate owners to result and remainder (missing map key gives `None` and full remainder; invalid slice index defects leaving original container owned and released). Plain-data containers cross and stay usable.
4. **R37.** Releasing a container releases remaining elements in reverse index order for slices/arrays and unspecified order for maps, past defects (R9).
5. **R40. Resource map keys.** Maps with resource key types (directly or at instantiation) are S112; only values may be resources.

## Channels

1. **R38.** In v0, a channel whose element type is a resource is an error.

## Partial moves

1. **R39.** Moving one field out of a record (`let p = pg.pool`) is an error in v0; move the whole record or lend the field (`ping(pg.pool)`). On owned records without written `Close`, fields may be taken in place via consuming receivers (`m.r.Close()`), forbidding later field/whole use and skipping taken fields on release (per-field drop flags on partial paths); passing a field to a taking param is S108. On records with written `Close`, in-place field take (R3; E0509 in Rust) and update/spread (`W{..w, R: r}`, `V{..w}`) are S108 at the base. A `match` arm binding a resource moves an owned subject (leaving it owned if unbound) and lends a lent subject.

### Pattern owners (R39)

1. `let` patterns (and `for` over owned elements, R35) consume their value; resource bindings own disjoint parts in written order and release last bound first (recursively for tuples/records). Omitting a resource part (`_` or bare type test) or overlapping `as` with an inner resource binding is S108; plain-data fields may be omitted.
2. Records with own `Close` bind whole when consumed; splitting resource fields is S108. Whole-value binding keeps `Close` and generated field releases.
3. `match` arms binding resources consume a whole owned local or produced temporary subject only after selection; test-only arms leave the owner intact (per subject in multi-subject matches and per alternative in or-patterns).
4. Lent subjects lend bindings; projections stay rooted in the enclosing/temporary owner and cannot move, return, or outlive it. Splitting preserves internal task/closure lends (bound lender precedes bound keeper).
5. Temporary subjects live through the selected arm; failed production creates no pattern owner. Value-position arms transfer their result before releasing local bindings and subject temporaries, using ordinary failure edges and release selectors.

## Early release

1. **R19. Consume.** Calling `r.Close()` on a `Closer` consumes `r` (R1); `Close` without `Closer` is an ordinary function. Calls/ops with `own` params (`func Push(v own E)`, `own Wait() T fails E`, [grammar](grammar.md) Declarations 13; `takes` is S108) consume the arg; `Stop()` lends, and actors are shared handles. Nothing runs at scope end after consume. `Close` takes its target in both forms (`let f = Close; f(c)` and op `Close()`) and via borrows (`(&h).Close()`, `let p = &h; p.Close()`). Method values of `Close` (`let f = r.Close`) and resource ops (`t.Wait`, `q.Values`) are S108, including on `T`-dependent resources in generic bodies (R44). `own` is part of function types (plain-data `own` crosses as untaken): unannotated literals take expected clauses, implementations match operation types, function-value calls hand off what their type takes, and functions with inferred `own` write it when used as values (S108).

   **R44: a type parameter's ownership is written.** Type params bind plain data unless marked `[T own]` ([types](types.md#generics) 9). Binding a resource (or enclosing `own` `T`) to an unmarked param in a call, function value, or generic type is S108: "dup cannot take Res as its T: T is not marked own, so it binds plain data only; write [T own] where dup declares it, …". In `[T own]` bodies, `T` obeys resource rules (reuse, double hand-off, handing off lent `T`, multi-run hand-off, dropping `T`, unmarked callee binding are S108; `own T` map key is S112, R40). Dropping a value holding `T` as a part (field, variant, `Option[T]`) is refused unless `match` narrows it to a variant with no `T` (releasing only concrete resources). Std extern generics (`queue.New`, `Append`, `WithCapacity`, `MakeSlice`, `Take`, `TakeAt`, `task.Go`, `tasks.Race`, `tasks.Transform`, `timeout.After`) carry reviewed `own` marks.

   **v1 machine actor limit.** Resource-bearing state, signal, and decision type args are refused by R44 because the actor retains decisions in `Latest` and `Final` while returning replies, which would alias; the actor handle remains a shared handle.
2. **R20.** Using a consumed resource is an error. Consuming it twice is an error.
3. **R21. Paths.** At scope end, per-path state is tracked (owned, moved, consumed); resources consumed/moved on some paths close only on still-owned paths (drop flag), and post-join use is an error. Loops run to fixpoint; `&&`/`||` right operands and single-branch `if`s are separate paths (drop flags for hand-offs and temporaries). Block-valued expressions (`if`, `match`, `catch`, `with`) yield before local owners end: moving on move, discarding new results on drop (R42), keeping enclosing names or transferring block-local/new results to a statement temporary on lend (R43, flagged if partial); unhandled block expressions are internal compiler errors. Projecting from a block-local/temporary root as a lent yield is S108 (R43; yield whole owner); enclosing-root projections stay lent, and yielded lenders count for R17 on the same path (opposite-arm loans do not conflict).
4. **R41. Assignment releases the old value.** `r = open(2)` registers the new value first and releases any value `r` still owned, making it last acquired in reverse release order (R5).
5. **R42. A discarded resource.** Unowned resource results as statements (`open()`) or `let _ = open()` are errors. A `let` held solely for release is no unused local (S110).
6. **R43. Temporaries.** Resources lent where created (`lend(open())`) are statement-owned and released at statement end (and failure edges), starting on production; failed `try` produces nothing and releases only earlier acquisitions and operand temporaries. Evaluated parts of literals (`..base` included) or call receiver/taken args are statement-owned until completion (`let t = (open(), try f())` releases `open()` if `f()` fails); parts followed only by non-calling/non-trying/non-panicking parts need no tracking. Locals taken by bodiless std calls keep held entries until return. Lent `if`/`match`/`catch`/`with` becomes a temporary only on paths whose arm made it (enclosing names stay lent; tuples of new values move parts into temporaries, tuples of enclosing names stay views). Value-position arms keep yielded new values until the form ends when later arm releases exist, releasing on defects before handing to consumer; returns and body tails match (R10). Failure destinations follow [rows](rows.md#catch) Catch 5: `catch` handles result failures, not tried operands, and explicit `try` in a caught block escapes.

## Conversions

1. **R22.** Converting a resource to an operation type without `Closer` (R1) is S108: "Res is a resource and Named does not include Closer, so the value would never be released (resources R22); add ..Closer to Named (named.ergo:3:6)" (naming the declaration in the same package, else its package). Providers implementing capabilities are not this conversion (`with` owns and releases them, R24, R25).

   **The same rule at an instantiation.** Operation-constrained type params act as that conversion for the generic body: resource args are admitted only if the constraint has `Close()` (R1, R13; taking ops do not count), else S108 (calls, generic types, generic function values `let f = h[Res]`, generic-type methods). Resource args via an enclosing `own` param, or body conversions of a type param to an operation type without `Close`, fail when marked `own` (R44) and defer to instantiation when unmarked; generic function values check mark sites at instantiation (R44).

   **A sealed std protocol converts as any value does.** Sealed std protocols (`queue.Queue[T]`, `Task`, `json.Text`) convert to any operation type whose members match ([types](types.md#interface-assignability) 6; `json.Text` converts to `Writer` only as `encode`'s operand) via adapters, while R22 restricts resources (`Task` requires `Close()`).
2. **R23.** Converting a resource to an operation type with `Close` moves it into an operation-type value with the same owner scope (arg, explicit conversion, `let`, `return`), released by the implementation's `Close`. Behind that value, functions run owed releases (taken values, fields after written `Close`, R3) in the converting frame's environment on the calling task. For lending params, the value is a statement-owned temporary (R43) for implicit and explicit conversions alike; conversions lacking an ownership rule are internal compiler errors.

## Context

1. **R24.** Constructors returning resources transfer release to `with`, closing providers in reverse dependency order at block end. Calling a capability's `Close` (`Store.Close()`) is S108; capability method values are refused ([types](types.md), Capabilities 2).
2. **R25.** Provider release runs to completion under interruption (R9), joining release defects to the exit cause beside the body's outcome.
3. **R26.** A `Task` in a provider field is a provider resource; the provider's generated `Close` stops and drains it (`Wait` gives its result).

### Context ownership as built

1. **What a `with` acquires.** Acquired providers are recorded in build order: entries binding capabilities discharged by `with`, closed over transitive uses in its context, ordered after providers they use (ties keep context order: named contexts by name, then source order). Multi-capability entries count once; overridden (`replace`) or unreachable entries are not acquired.
2. **Which acquisition is a resource.** Acquired providers resolving a checked `Close` ([runtime](runtime.md#release-masks-as-built) 1) are resources and record that `Close`. Resource providers naming a place are lent (R11) and `with` releases nothing for them.
3. **One owner.** `with` owns built providers. Resource-acquiring `with`s (built or lent) open a scope on the enclosing scope (frame or outer `with`), registering built releases in the masked step (item 8) and binding lent providers without registration. The scope ends on every exit (normal, `return` per [grammar](grammar.md#statements) 5, failure, defect, stop); on abnormal exits the frame closes open `with` scopes innermost first before frame entries, so `return` releases providers after computing its value and before exiting.
4. **Order.** Releases run in reverse acquisition order (R5), dependents first. Tasks started or received by the block belong to `with`'s scope and stop and drain before borrowed providers close.
5. **Masks and causes.** Each release calls the provider's checked `Close`, which masks itself (R9) with no second mask from `with`. Releases keep any raised exit, run remaining releases, and join every cause beside the block's outcome (R25); normal exit observes pending stops at the next interruption point.
6. **Where a release runs.** Releases run at block end in the outer environment, charging every part's `Close` (R3) at `with` against that outer environment ([Owner scope](#owner-scope), R5). Outer `with`s or earlier operands in the same `with` ([rows](rows.md#with) 7) may provide it; the provider's own context does not. Missing capabilities on a written row are S102 at `with`: "PcA.Close, run by the release of PcA when this with ends, requires A, which is not in the capability row of function g and no with provides it; write: func g() needs A" (`ergo fix`); unannotated function literals infer it. Nested `with`s restore outer environments and close own providers at block end.
7. **Refusals.** Each is located:
   - unproved provider freshness: S109. Composite literals and unit type-name values are fresh; `T{..base, F: v}` iff `base` is fresh; conversions iff operand is fresh; calls iff every value-return path of the declared function yields a fresh expression (greatest fixpoint for recursion; return check decides failure paths; trailing-block calls check callee/arg returns; literals/callbacks are separate frames while `with` shares its frame). Externs, params, locals, package values, fields, elements, function-value calls, and op calls prove no freshness;
   - imported context entries use their defining package's facts (including embeddings): package-`let` providers are lent, elements are S108 at importing `with` (R11), missing facts are S109, and calls need no freshness proof;
   - capability `Close` (R24): S108;
   - block exit action needing a built/lent resource capability of this `with` (or transitive user): S108, running at return after `with` ends ([runtime](runtime.md#exit-actions) 2);
   - held context made inside a resource-acquiring `with` (`InForce`, local, literal, or aggregate/call/branch holding one) leaving the block (block value, `return`, outer assignment, taken arg): S108 "h holds a context made inside the with at 9:2, which owns or lends a resource provider and ends with its block, so it cannot leave the block (it is returned)" (opaque-return `InForce` callees fail at runtime, [rows](rows.md#context));
   - `with` value holding a `Task`: S108 (drains before closing providers);
   - `with` owning a resource outside a function body (e.g. package `let` outside trailing block/literal): S108 at `with` ([types](types.md#task-ownership) 2);
   - provider with operation-constrained generic `Close`: S109 at provider/importing `with`. Operation, unconstrained generic, and pointer `Close` (taking `with` copy's address) release normally; extern `Close` cannot occur (S109 on record externs).
8. **Acquisition as one step.** Resource-acquiring `with`s (named or inline) build acquired providers via one runtime step:
   - begins at an interruption point to observe earlier stops before the next constructor;
   - runs constructor and `Close` registration masked as one region (preserving caller masks);
   - registers release only if constructor returns a value (even if stopped; failures/defects register nothing);
   - registers on `with`'s single release list.

   `with` without resources builds unmasked as before.

## `scope.OnExit`

`scope.OnExit() { … }` runs non-release cleanup (`scope.OnExit() { done.Push(i) }`). `scope.OnExit() { r.Close() }` on owned resources is an error; use `r.Close()` instead. Ergo has no `defer` statement; `defer` is a reserved word naming `scope.OnExit` ([grammar](grammar.md#reserved-words)).

## Visibility

1. The language server shows an inlay hint `closes: out, in` at each block end that releases resources.
2. `ergo inspect` lists every inserted release with its source position, and every move and consume.

## Lowering

Emitted Go uses `defer` with an exit accumulator to preserve release defects; loop bodies become separate functions or close explicitly on exit edges.

## Prior art

- **Rust `Drop` / moves.** Moves kept; lifetimes dropped (lent values never escape).
- **Swift `~Copyable`.** `consume`, `deinit`, non-escaping borrowed params.
- **C# `using var` / Python `with`.** Scoped release inferred from type.
- **Gleam `use`.** Explicit callback-scoped cleanup per resource.
- **Elixir/OTP.** Process-owned ports close at exit, matching per-task scopes.
- **Effect.** `acquireRelease`, `Scope`, `addFinalizer`, `ensuring`, `forkScoped`, unified.
