Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-NARROW-REMAINDER-BOUND-IS-TIGHT (branch ember/check-narrow-remainder-bound-is-tight, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
`compiler/check/expr/narrow.ergo` proves `law NonnegHiRemainderBoundIsReached` (for drawn positive divisor literals `n`, `nonnegHi` of `x % n` on non-negative `x` equals `n - 1` — tightly achieved at `x = n - 1` — and never a looser upper bound like `n` or `maxInt`), and `compiler/check/expr/testdata/mutants.json` carries a tightness row killed by `NonnegHiRemainderBoundIsReached` plus a soundness-widening row on `nonnegHi` killed specifically by `ExpressionProofNeverLies`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q 'law NonnegHiRemainderBoundIsReached(' -- compiler/check/expr/narrow.ergo || { echo 'missing law NonnegHiRemainderBoundIsReached'; exit 1; }; } && d=$(mktemp -d /tmp/lynx-rem.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])(NonnegHiRemainderBoundIsReached|ExpressionProofNeverLies)\$" ./check/expr' 2>&1 | tee "$d/log"; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*NonnegHiRemainderBoundIsReached([[:space:]]|$)/{a=1} /^ok (law |test )?([A-Za-z0-9_]+[.])*ExpressionProofNeverLies([[:space:]]|$)/{b=1} /^FAIL/{f=1} END{exit !(a && b && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: READ in /workspaces/.work/ergo/plan-h (bd51a4b560) and `research/PRIOR-ART-LYNX/2026-12-10-lynx.md` / `2026-12-10-round-2-root.md`: `nonnegHi` (`compiler/check/expr/narrow.ergo:180-195`) computes `n - 1` for `x % n`, and `ExpressionProofNeverLies` (`narrow.ergo:239`) checks soundness (that no runtime value exceeds the proved bound), so loosening `n - 1` to `n` or dropping the `%` arm is invisible to a soundness-only check unless an exact-target narrowing conversion (`uint8` for `% 256`) hits the boundary, and `git grep -n 'NonnegHiRemainderBoundIsReached' -- compiler/check/expr` exits 1.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
HOOK: `nonnegHi` (`%` arm) and `ExpressionProofNeverLies` in `compiler/check/expr/narrow.ergo:155-285`. 1. Read `compiler/check/expr/narrow.ergo:140-310` and `research/PRIOR-ART-LYNX/2026-12-10-lynx.md` (remainder bound tightness section). 2. Add `law NonnegHiRemainderBoundIsReached(raw int)` in `compiler/check/expr/narrow.ergo`: draw positive divisor `n >= 1` (including boundary powers of two `256`, `65536`, `1`, and arbitrary `n`), verify that `nonnegHi` on `x % n` (for non-negative `x`) yields `option.Some{Value: n - 1}` AND that at the concrete witness `x = n - 1`, `(n - 1) % n == n - 1` (proving `n - 1` is the supremum / tightest sound upper bound, and checking `uint8(x % 256)` is admitted with `ProofExpression` while `uint8(x % 257)` is NOT marked `ProofExpression`). 3. Add ledger rows `expr-narrow-rem-bound-loose` (e.g. `n - 1` -> `n`, killed by `compiler/check/expr:law:NonnegHiRemainderBoundIsReached`) and `expr-narrow-rem-unsound-low` (e.g. `n - 1` -> `0` or `n / 2` where an unsoundly small upper bound falsely admits `uint8(x % 300)`, killed by `compiler/check/expr:law:ExpressionProofNeverLies`!) in `compiler/check/expr/testdata/mutants.json`, run `ergo fmt`, and judge fresh.

## Read first
compiler/check/expr/narrow.ergo:140-310, compiler/check/expr/testdata/mutants.json

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so.

## Writable
compiler/check/expr/narrow.ergo, compiler/check/expr/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/expr && ../bin/ergo fmt --check ./check/expr'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/expr'`
3. `go run ./scripts/mutants -check-apply compiler/check/expr`
4. `m=$(mktemp /tmp/lynx-rem-mut.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^expr-narrow-rem-' compiler/check/expr 2>&1 | tee "$m"; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Tightness law draws `raw`, proves supremum `n - 1` is reached at `x = n - 1` and checks `ProofExpression` boundary (`256` vs `257`); both `expr-narrow-rem-*` rows killed fresh.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
