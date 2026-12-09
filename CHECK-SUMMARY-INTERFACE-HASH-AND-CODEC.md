Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-SUMMARY-INTERFACE-HASH-AND-CODEC (branch ember/check-summary-interface-hash-and-codec, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Rewrite or replace compiler/check/summary so a checked package's exported summary encodes the complete importer contract (types, generic bodies, borrows, refinement predicates, mapped content) with an interface digest invariant under body-only edits of non-generic functions.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
d=$(mktemp -d /tmp/x-sum1.XXXXXX) && { { git grep -n 'BodyEditPreservesInterfaceDigest' compiler/check/summary/ || { echo 'missing BodyEditPreservesInterfaceDigest in compiler/check/summary/summary.ergo'; exit 1; }; } && sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])BodyEditPreservesInterfaceDigest\$" ./check/summary' 2>&1 | tee "$d"/log && awk '/^ok law ([A-Za-z0-9_]+[.])?BodyEditPreservesInterfaceDigest([[:space:]]|$)/{ok=1} {print} END{exit !ok}' "$d"/log; }
```
Red at the base: Part D.1 & 57189e4a8:docs/receipts/check-summary-cost.md [READ]: compiler/check/summary (5,492 lines) has no decoder to what check/load hands an importer and drops generic bodies, borrows, refinement predicates, and mapped content, causing a body-only edit of compiler/syntax to recheck 65 packages (94% wasted instructions).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read check/task and check/load to list every field an importing package actually reads from a checked dependency (exported symbols, type pool slice, borrows, refinement predicates, generic AST/template bodies, mapped asset declarations). 2. Delete obsolete unused encoding code in compiler/check/summary (cutting its 5,492 lines wherever unused) and implement a round-trip encoder + decoder to task.Package/imported-package view plus an InterfaceDigest that hashes ONLY exported signatures/types/generic bodies/refinements (excluding private and non-generic function bodies). 3. Prove round-trip fidelity (DecodedSummaryChecksImportersIdentically) and body invariance (BodyEditPreservesInterfaceDigest, while signature/generic-body edits DO change InterfaceDigest), with fresh-judged mutant rows summary-interface-*.

## Read first
git show 57189e4a8f6cc13638bba1f3cec75306434956f1:docs/receipts/check-summary-cost.md; compiler/check/summary/*.ergo; compiler/check/load/*.ergo; compiler/check/task/*.ergo (exact fields an importer reads from a checked dependency).

## Writable
compiler/check/summary, compiler/check/task, duplicate-func.ratchet. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo test --fresh ./check/summary && ../bin/ergo lint ./check/summary && ../bin/ergo fmt --check ./check/summary'`
2. `m=$(mktemp /tmp/x-mut.XXXXXX); go run ./scripts/mutants -fresh -workers 2 -run '^summary-interface-' compiler/check/summary 2>&1 | tee "$m"; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"`
3. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves owner's speed and size rules and docs/receipts/check-summary-cost.md (0.94 share). DELETES dead uncalled code from the 5,492-line check/summary package.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
