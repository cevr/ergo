Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-NARROW-INTERVAL-HOLDS-EVERY-VALUE (branch ember/check-narrow-interval-holds-every-value, base 6dc396da3d9fc93b5a3dbcc0b4c4e25bae40a345 = main 503)

## Why
The checker's interval arithmetic, `nonnegHi` (compiler/check/expr/narrow.ergo:142-211, with `spread` :215-221), decides the proof `ProofExpression` (:85-88). On that proof the native route emits a PLAIN conversion with no range check (compiler/nb2/fromcheck/calls.ergo:800-801: checked only when the proof is `ProofNone`) and the evaluator reads the same list (compiler/eval/compile.ergo:335-338), so no law that compares native code with the interpreter can see an error here: both sides trust it. No law, test or ledger row names `nonnegHi` on main 503 (git grep finds it in narrow.ergo and the Go lowering only; the ledger holds 0 rows on narrow.ergo; the file's one law is `HoldsAllLaw`). NORTH_STAR.md: "A lever never changes a result". State the law beside the function: (1) `law NonnegHiHoldsEveryValue(shape []uint8, leaves []uint64, ord uint8)`: draw an integer expression over the operators nonnegHi reads (& >> % / | ^ + *, a conversion, a constant, a variable of the type) with its leaves' values, evaluate it by a small reference evaluator with the wrapping arithmetic of the type, and hold: when nonnegHi gives Some{h}, the value is not negative and is at most h. (2) `law ExpressionProofNeverLies(shape []uint8, leaves []uint64, from uint8, to uint8)`: a conversion the checker marks ProofExpression has a value that fits the target. The laws go through SOURCE TEXT that is parsed and typed (the way the neighbouring laws of compiler/check/expr build a package in memory), not through hand-built trees: the claim is about what the checker does to a program. (3) Ledger rows `narrow-interval-*` in compiler/check/expr/testdata/mutants.json, each a one-edit mutant of a wrap guard, each killed by one of the two laws: drop the second conjunct of the `+` guard (:200); `spread(...)` replaced by its argument for | and ^ (:198; 5 | 2 is 7); `n.Value - uint64(1)` replaced by `n.Value` for % (:184); and one for the `*` guard (:203) or the `>>` guard (:169).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
rc=0; for l in NonnegHiHoldsEveryValue ExpressionProofNeverLies; do grep -qE "^law $l\(" compiler/check/expr/narrow.ergo || { echo "RED clause 1: missing law $l in compiler/check/expr/narrow.ergo"; rc=1; }; done; { grep -q '"narrow-interval-' compiler/check/expr/testdata/mutants.json || { echo 'RED clause 2: no narrow-interval- row in compiler/check/expr/testdata/mutants.json'; rc=1; }; }; d=$(mktemp -d /tmp/narrow-iv.XXXXXX); (cd compiler && ../bin/ergo test --fresh -k '(^|[.])(NonnegHiHoldsEveryValue|ExpressionProofNeverLies)$' ./check/expr) >"$d/log" 2>&1 || rc=1; grep -E '^(ok|FAIL|PASS|no |ergo:)' "$d/log" | cut -c1-160 | tail -n 8; for l in NonnegHiHoldsEveryValue ExpressionProofNeverLies; do grep -qE "^ok law ([A-Za-z0-9_]+[.])*$l \(" "$d/log" || { echo "RED clause 3: no ok law $l"; rc=1; }; done; grep -q '^PASS' "$d/log" || { echo 'RED clause 3: missing PASS'; rc=1; }; if grep -q '^FAIL' "$d/log"; then echo 'RED clause 3: a FAIL line'; rc=1; fi; rm -rf "$d"; [ "$rc" -eq 0 ]
```
Red at the base: RAN by the root at main 503 (6dc396da3d) in a clean lane: exit 1; "RED clause 1: missing law NonnegHiHoldsEveryValue in compiler/check/expr/narrow.ergo", "RED clause 1: missing law ExpressionProofNeverLies ...", "RED clause 2: no narrow-interval- row ...", "RED clause 3: no ok law ...", "RED clause 3: missing PASS". The law-line patterns were probed on scratch lines of the form the tool prints ("ok law NonnegHiHoldsEveryValue (100 cases)").. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read narrow.ergo whole, then how a neighbouring law types a small program from text (compiler/check/expr/assign.ergo: ConversionsAreTyped :2319 and its helpers). 2. Write the reference evaluator FIRST and on its own terms (the language's integer semantics for the type: wrap for + and *, the shift and remainder rules of docs/spec/types.md), never by calling nonnegHi's helpers. 3. Write the two laws and run them. 4. IF A LAW FINDS A COUNTEREXAMPLE: that is the result this unit exists for. Do not weaken the law or narrow the generator to hide it. Hand back the seed, the expression text, the bound nonnegHi gave and the value; fix it here ONLY if the fix is one missing or wrong guard condition in nonnegHi (then say so first in your hand-back: the root runs the compiler's full checks for a code change); anything larger is a hand-back with the finding. 5. Add the ledger rows, each with the law that kills it, and run each fresh.

## Read first
compiler/check/expr/narrow.ergo; compiler/nb2/fromcheck/calls.ergo:793-802; compiler/eval/compile.ergo:333-339; docs/spec/types.md (Conversions); AGENTS.md (Tests). The two law headers in Why are a sketch from a reader's comparison with Lynx (github.com/josevalim/lynx): the helper names are yours to choose; the property is the contract.

## From the root
From the owner's prior-art pointer of 2026-12-10 (Lynx: Elixir's type operations verified against 150 laws; the law shape "the result of an abstract operation holds every value the run-time operation can give" found a bug in the Erlang compiler). The root checked the reader's claim on main 503 by its own greps: nonnegHi is named by no law, test or ledger row, and the native route drops the range check on its word. This unit adds laws only, unless a law finds a defect (Method 4). Any free lane; it shares only the ledger file with the check-expr re-anchor units.

## Writable
compiler/check/expr/narrow.ergo, compiler/check/expr/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/expr && ../bin/ergo fmt --check ./check/expr'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/expr'`
3. `go run ./scripts/mutants -check-apply compiler/check/expr`
4. `m=$(mktemp /tmp/narrow-iv-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^narrow-interval-' compiler/check/expr 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md pillar 4 (laws and proofs) and pillar 7 ("A lever never changes a result"); q115 (only proved evidence changes emitted code: this proof changes emitted code today with no law at all). Not superseded by the native backend: nb2 reads this proof.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
