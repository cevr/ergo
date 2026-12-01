# The hierarchy of checks

Owner, 2026-11-30: "we need to get rid of tests that are tautological, that prove, you know, that just prove whether one equals one kind of thing in our code base, right? Like prove constants or something, because they mean nothing … we always test the minimum required to test and that we have rock-solid semantic linking to know what has changed … we just test things that need not be tested, you know, that are either checked by our type checker, are checked by our laws, or are checked in some other ways, right? Like we should have a hierarchy of checks so that verification is as fast as possible."

A fact is decided once, by the strongest and cheapest check that can decide it. The levels, strongest and cheapest first:

1. **The type checker**, with its totality, row and ownership rules ([types](types.md), [rows](rows.md)). A program that checks has every fact these rules state: an exhaustive `match` covers its union, a literal holds the fields its type names, a row names every failure and capability.
2. **Laws** on operation types, machines and functions ([types](types.md#laws)): a law proved over every value of its parameters, or validated by a named run, decides its statement for each of those values; a law tested on generated cases decides nothing a concrete row could add only where its domain is listed.
3. **Lint rules** ([tooling](../tooling.md#lint)): a fact of the source that no run is needed for.
4. **Properties against a model**: a seeded run that compares the code with a reference over generated inputs.
5. **Example programs** under `examples/`.
6. **A concrete test row**: one input, one expected output.

A check at level N that only restates what a level below N already decides is deleted. A test whose verdict no change to the code it claims to test can change is deleted too: it decides nothing at any level.

## What the lint decides

`worthless-test` (`L182`; [tooling](../tooling.md#lint)) reports, from the package's source alone and with precision 1.00 by construction, a test or a top-level law of these classes, and an assert inside a test that folds to true. It is in the recommended preset as an error: a plain `ergo lint` fails on one, and `ergo fix` (never `ergo check`) deletes it:

- **constant**: every statement is a `let` or an `assert` of an expression that folds from literals and the test's own lets, and every assert folds to true (`assert 1 + 1 == 2`).
- **restates-type** (level 1): the same, and an assert reads a field or the length of a literal the test builds, or compares two literals; the literal's type already says it.
- **restates-declaration**: the same, and an assert reads a package `let` whose value folds to what it is compared with: a golden of a constant or a table.
- **covered-by-law** (level 2): each assert is the one expression of a law of the package with each parameter replaced by a value of its domain, and every parameter's type can be listed (`bool`, or a union of the package whose variants have no fields), so the law's run is proved over every value and the row is one of them.
- **no-observation**: the body has no assert and nothing in it can fail.

A body that calls a function, indexes, divides, converts, loops, branches or skips is none of them, so a reported test reaches no declaration of the package except a constant `let`; deleting it loses no mutant a ledger can name except a change of such a let's value, which nothing else observes.

The typed part of restates-type (a value of a closed union "is one of" its variants, a field read through a function the checker sees is the identity) needs the checked program and is not in the source-only rule. The residual that only a model could judge, and that no deterministic rule decides, is a test whose fact a stronger check holds elsewhere by a different text: a row whose inputs a law of another operation covers through a call chain, a test an example program already exercises, or a test that restates its package's intent in different words. Those are left to review by a run (a mutant kill set, `duplicate-kill-set`), not to this rule.

## What it found (2026-11-30)

Over the repository's 4,545 Ergo tests and laws, the rule found six: two constant laws (`examples/model-paths/probe`) and four tests that repeated a zero-parameter law's one expression (`modules/atlas/direct`, `modules/atlas/tools`), all deleted; none in `compiler/` or `internal/sketch/std`, and no assert that folds to true inside a test. A wider, sampled search for goldens of a declaration found one pinned count (`compiler/lint/registry.ergo`, deleted). Tautologies are not where this repository's test time goes; what a test proves beyond the others is decided by runs: the per-test kill sets of a mutant ledger (`scripts/mutants -killsets`, `-alpha`), which no package has recorded yet.

The frozen Go tests (Stage-0) are not linted: they are deleted at NB-7. One analysis over them (go/ast) found no test in the constant or no-observation classes among 4,411 `Test` functions.
