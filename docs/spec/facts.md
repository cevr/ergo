# Value-tied facts

Status: **partly implemented**: the clauses `given`, `gives` and `keeps`, and a `where` after a record type, parse and format cleanly (`internal/stage0/syntax/facts_syntax_test.go`), and the checker refuses each with S109 (`internal/stage0/check/facts_syntax_test.go`).

A [fact](../../GLOSSARY.md#constructs-contracts-and-laws) ties a checked condition to named places so later calls rely on it without re-checking. Signatures ask for a fact with `given`, establish one on success with `gives`, and preserve one across writes with `keeps`; record types attach invariants with `where` ([record invariants](#record-invariants)). Facts not proved in the body become laws run by `ergo test`; the test build checks facts at uses, and the run build emits no code for facts. Only `checked` or `proved` facts alter run-build code; `tested` facts are reported and never acted on ([Evidence](#evidence)). Examples use `ergo` fences until the parser accepts these clauses.

```ergo
// slices
func InRange[T](xs []T, i int) bool { 0 <= i && i < len(xs) }
func At[T](xs []T, i int) T given InRange(xs, i) { xs[i] }
func BinarySearch[T ordered](a Ascending[T], x T) Option[int] gives InRange(a.xs, it)

// maps
func Has[K comparable, V](m Map[K, V], k K) bool { … }
func At[K comparable, V](m Map[K, V], k K) V given Has(m, k)

// arena
func Live[T](a Of[T], r Ref[T]) bool { live(a.slots, r) }
func At[T](a mut Of[T], r Ref[T]) T given Live(*a, r)
func Update[T](a mut Of[T], r Ref[T], f func(v mut T)) fails Stale keeps Live(*a, _)
func Free[T](a mut Of[T], r Ref[T]) T fails Stale keeps Live(*a, x) when x != r

// cursor
func more(c mut cursor) bool { c.pos < len(c.text) }
func peek(c *cursor) byte given more(c) { c.text[c.pos] }
for more(&c) && peek(&c) == ' ' { c.pos += 1 }   // write kills more(c) at loop head
```

## Facts

1. **What a fact is.** A fact is a call of a fact function (`bool` result, no `fails` or `needs` row, total and pure) whose arguments are places (`let`, parameter, or field path per [Borrows](types.md#borrows) 2). A fact is not a value: it has no type and cannot be stored, returned, sent, or captured by an escaping frame ([Borrows](types.md#borrows) 1); values carry authority through unexported fields instead ([types](types.md#structs)). `given`, `gives`, `keeps`, and `when` are signature clauses.
2. **Introduction.** A fact holds where its call is true: an `if` body, the RHS of `&&`, a `for` body, the code after `if !F(…) { return }` (`break`/`continue`), and the `else` of `if !F(…)`. A call whose signature says `gives F(…, it)` introduces `F` for its success binding `it` in the matching `match` or `catch` arm (`Some` payload for `Option`).
3. **Kill.** A fact stops at the first write overlapping any subject place ([Borrows](types.md#borrows) 2 prefix rule): an assignment, `&x` passed without `keeps`, or a loop-body write (kills at the loop head). Writing `c` kills `c.pos`; writing `c.other` keeps it. A `let mut` captured and written by a function literal is killed at each call to that literal. Facts whose subjects are all `let` or value-parameter bindings hold to scope end ([Bindings](types.md#bindings) 1).
4. **Use.** Calling `given F(…)` requires `F` over substituted caller places by syntactic match or rule 6; otherwise it is an error: "slices.At needs InRange(xs, i); check it first: if slices.InRange(xs, i) { … }". Facts pass to callees only via explicit `given` (never inferred).
5. **Conditional keeps.** `keeps F(…, x) when C` preserves each `F` whose free argument `x` satisfies `C` (a fact or comparison over the call's arguments and `x`). `keeps F(…, _)` preserves all `F` over the written value. Calls without `keeps` kill all facts on written places.
6. **The decidable part.** When a fact function's body stays inside [Refinements](types.md#refinements) 2 widened to two subjects (comparisons, `len`, `&&`, `||`, `!`, integer literals over parameters), the checker unfolds it and decides implications (`0 <= i && i < len(t)-2` implies `InRange(t, i+1)`, where `InRange` is `0 <= i && i < len(xs)`). The premise needs no guard against wrapping: `len(t)-2` is at least -2, and `i < len(t)-2` keeps `i+1` in range. `i+2 < len(t)` alone does not imply it: it is false at `i = -5` with an empty `t`. While signed arithmetic still wraps ([types.md, Integer overflow](types.md#integer-overflow), designed), it is false too at `i` one less than the greatest int, where `i+2` wraps. Bodies outside this fragment (`Has`, `Live`) are atoms matched only by name and places.
7. **Axioms are laws.** Each `gives` and `keeps` (with `when`) derives a law run by `ergo test` ([laws](types.md#laws)): `gives` checks the fact on success values; `keeps` checks pre-implies-post over generated states, quantifying over `x` for `when`. Exhaustive laws are `proved`; all others are `tested` (no codegen effect per [Evidence](#evidence) 2). A refuted law refuses the build ([Admission](../../GLOSSARY.md#constructs-contracts-and-laws)).
8. **Erasure and test-build checks.** The run build emits no Go for facts, `given`, `gives`, `keeps`, or `where` (byte-identical to fact-free source except at fact-consuming sites). The test build checks each `given` at callee entry and raises a defect naming the fact, callee, and call when false.

## Record invariants

1. **Syntax.** `type T { … } where P(it)` attaches fact function `P` ([Facts](#facts) 1) of `T`'s package to every value of `T` (`it` names the value), extending [Refinements](types.md#refinements) `where` to records.
2. **Authority.** Only a type with construction authority, an unexported field ([types](types.md#structs)), may have `where`; otherwise it is an error: "type T has no unexported field, so code outside its package can build a T that breaks P; add an unexported field or drop the where".
3. **Boundaries.** Exported functions of `T`'s package taking (`T` or `*T`) or returning `T`; when `T` is unexported, every function of `T`'s package taking or returning `T`.
4. **Where it holds.** `P(x)` holds at boundary entry for each `T` parameter `x` and outside the package for every `T`. Non-boundary package helpers do not get `P` implicitly and must declare `given P(…)` (else [Facts](#facts) 4 error).
5. **Who keeps it.** Every boundary writing `T` (returning `T` or via `*T`) must leave `P` true at every normal or failure exit (not defect exits). The test build checks `P` on each written `T` at boundary exits and raises a defect naming `P`, function, and exit; the run build erases these checks.
6. **Derived facts.** Facts implied by `P` use `gives` on helpers with `given P(c)`; their laws run over values built by package constructors and boundary sequences ([Laws](types.md#laws) 10) without a custom `T` generator.
7. **Evidence of an invariant.** Exit checks and derived laws give `tested` evidence unless bounded-state enumeration proves them (`proved`). Records holding slices or maps cannot be exhaustively listed, so dependent uses keep Go checks ("check kept") until proved ([Evidence](#evidence) 2).

## Evidence

1. **Labels.** Each fact at a use has one label shown by `ergo inspect`:
   - **checked**: dominating compare in this body, or unfolded in the decidable fragment ([Facts](#facts) 6);
   - **proved**: exhaustive law or proof tier with a current law-ledger entry (rule 3);
   - **validated**: vouched Go fact with a current passing guard entry, or rewrite law with a current passing licence run (`by native` or `by eval`) and no refutation;
   - **assumed**: vouched by a reviewed table without a current guard entry;
   - **tested**: `gives`/`keeps` laws or invariant exit checks and derived laws passing non-exhaustive cases;
   - **none**: ledger entry missing, stale, or skipped.
2. **The admission rule.** Only `checked` or `proved` alters memory-class run-build code ([Lowering](#lowering) 1, 3). `tested` and `none` keep checked forms. `validated` licenses value-class changes (law rewrites) only, never memory-class except `host-view` rows (`lower/shortcuts.go`), and must name the run. Refuted entries refuse the build at every level.

   | Level | Value-class change | Memory-class change |
   | --- | --- | --- |
   | checked, proved | yes | yes |
   | validated | yes, with its run named | only `host-view` rows |
   | assumed | only what today's reviewed tables license | no |
   | tested, none | no | no |

   `ergo inspect` reports `tested` facts and `ergo check` names unacted uses; one admission function gates every codegen change and law rewrite.
3. **The law ledger.** `ergo.laws` (beside `ergo.mod`; `std/ergo.laws` embedded) is written only by `ergo test`. An entry is current when at the revision of the law-stating package, proving every underlying law, exit check, and derived law with none skipped, and covering any constant arguments. Stale or missing entries keep the [reference lowering](#lowering) (Lowering 5) and warn `ergo.laws: <entry> is stale; run ergo test` (or `is missing`); `ergo build --locked` refuses instead. Entries reaching `extern go` hold a **foreign key**: Go stdlib by pinned toolchain (`go1.27.4`), `go.mod` modules by `go.sum` line (folder replacements by Go/assembly file hash), and `runtime/v1` or module Go by **closure key** (hash of all transitively reachable declarations, including all methods of dynamically called names, type methods, and `init`, widened to package Go/assembly files on bodyless functions, `linkname`, dot imports, or `embed`; tests excluded). Other `go.sum`/`go.mod` lines, test files, and platforms are unkeyed. On the native route (no `extern go` is linked; [decisions](../decisions.md), 2026-12-19) the digest follows each reached extern by its row of `std/native.externs` instead: an **Ergo row**'s function is walked as a declaration, so its tokens are in the line's declarations and carry no key; a **c or t row** adds `<target> native <N>`, N being the hash over every `compiler/nativert` source the runtime archive is built from (`.c` and `.h`, not `*_test.c`), and the line shows one `with nativert@<12 hex>`; an **intrinsic** (an extern function with no row, written inline by the lowering, such as `append`) adds nothing, and a change of its meaning bumps the law-run version, which stales every line. A line that reaches no c or t row has no `with`. Stale lines report the changed key. Current refuted entries stop every build with S108 naming the entry and site.

## Lowering

1. **Direct forms.** Consumers under `given` lower directly only on `checked` or `proved` facts ([Evidence](#evidence) 2): `maps.At` becomes `m[k]`, and arena `At` drops generation and failure checks. `tested` or `none` keeps checked forms; false facts raise [Facts](#facts) 8 defects in test builds.
2. **Reload elimination.** After inlining, each subject place in a fact's live range is read once into a Go local (no intervening write per [Facts](#facts) 3) so Go's prove pass eliminates bounds checks without `unsafe`.
3. **Unchecked loads.** Where Go's prove pass keeps a bounds check, run builds lower `InRange` uses to reviewed `runtime/v1` helpers (`v1.LoadAt`, `v1.AddrAt`, `v1.ByteAt`, `v1.StringAt`, `v1.StringN`) only on `checked` or `proved` facts ([Evidence](#evidence) 2); test builds keep Go checks. Unproved uses keep Go checks and `ergo check` reports "unchecked load at x.ergo:12 not used: Live rests on arena.FreeKeeps, which is tested, not proved".
   From non-wrapping dominating `if`/`for` comparisons (`v+k <= R`, `<`, `>=`, `>`, `uint(v+k) < uint(R)` with `R` constant or `len(S)-k`) over non-addressed `let`, parameter, or `let mut` (plus sum and `x & K` bindings), the lowering proves `checked` bounds facts (`internal/stage0/lower/bounds.go`), ending per [Facts](#facts) 3 and not crossing closures or callees; proved string indexes/cuts lower to `v1.ByteAt`, `v1.StringAt`, or `v1.StringN`, and slice reads to `*v1.AddrAt`. On a route that stops on signed overflow ([types.md, Integer overflow](types.md#integer-overflow) 1), a range fact may take a signed `v+k`, `v-k` or `v*k` that gave a value as its mathematical result, with no proof that it did not wrap; unsigned arithmetic and the `bits.Wrapping…` operations still need that proof.
4. **A false axiom.** Passing-but-false axioms stay `tested` and drive neither direct forms nor unchecked loads; only exhaustive `proved` laws drive loads, bounded by ledger currency (Evidence 3), test-build checks, and reviewed `unsafe` bodies (rule 6).
5. **The reference lowering.** `-X lower.factLowering=checked` keeps all Go checks and emits no unchecked loads; every example's `ergo test` passes under both lowerings.
6. **The unsafe inventory.** Every `unsafe` body is listed in `internal/residue/unsafe.txt` with function, invariant, and review line; unlisted `unsafe` uses or missing reviews fail repository tests.
7. **The fact export.** Run builds export admitted (`checked` or `proved` via `admitFact`, never `tested`) facts (`fact-range`, `fact-index`, `fact-cut`, `fact-disjoint`, `fact-pure`, each registered in the shortcut registry) with kind, function, `.ergo` position, subjects, condition, evidence, and reason, without changing emitted Go. `-X lower.factExport=off` disables export; `ergo inspect facts FILE|DIR [--json]` prints it. Test builds export nothing and check `where` ranges at entry and same-type borrow disjointness by address, raising a named defect on violation.

## Prior art

- GDP ("Ghosts of Departed Proofs"): phantom proofs and library axioms; Ergo axioms are runnable laws.
- Rust `indexing` / GhostCell: branded lifetimes tie facts to containers; Ergo gets "the fact dies with its subject" from borrows without lifetime parameters.
- Liquid Haskell: SMT refinements; Ergo restricts to a decidable fragment.
- Dafny `requires`/`ensures`, F*, Idris: erased specs; `given`/`gives` restrict to named `bool` functions discharged by flow, laws, and proof tier.
- Ada SPARK: runtime-checked contracts when enabled, erased when proved (`Assertion_Policy`).
- TypeScript type predicates / Kotlin contracts: flow facts that stay unsound across writes; Ergo kills facts on writes.
- Go prove pass: eliminates bounds checks from dominating branches; Ergo feeds it via inlining and reload elimination.
- Gleam / Elixir / ReScript: runtime-checked lookups or `unsafe` indexing without value-tied facts.
