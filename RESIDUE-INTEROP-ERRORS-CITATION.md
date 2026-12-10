Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RESIDUE-INTEROP-ERRORS-CITATION (branch ember/residue-interop-errors-citation, base a09bd0921461a4e0a36887566ebccbf6c51e7356 = origin branch wf10/residue-spec-citation-reader-holes (main 501 plus the docs-links unit plus the citation-reader unit, both accepted))

## Why
A comment in internal/stage0/check/expr.go (near "go.Error{} is not such a zero") cites the specification as "(interop.md, Errors 1 and 3)". The document docs/spec/interop.md has no heading "Errors": the items live under another heading (the worker of the unit before this one read it as "Go errors"). The residue rule that every spec citation resolves therefore carries two allow-list rows for that one comment in internal/residue/testdata/spec-citations-allow.txt ("interop.md, Errors 1" and "interop.md, Errors 3", owner SPEC-INTEROP-SMALL). Fix the citation at its source so it resolves, and delete both rows: an allow row is a debt, and this one is a one-line fix.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! grep -q -E 'internal/stage0/check/expr\.go[[:space:]]+interop\.md, Errors' internal/residue/testdata/spec-citations-allow.txt || { echo 'the allow list still carries the expr.go interop.md Errors rows'; exit 1; }; } && go run ./scripts/residue && go test -count=1 ./internal/residue
```
Red at the base: exit 1, "the allow list still carries the expr.go interop.md Errors rows" (both rows are at lines 14 and 15 of the allow list at the base, read by the root). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
Read docs/spec/interop.md: find the heading that holds the two items the comment means (the nil Go error; Text read from Go and never stored) and their numbers under THAT heading (do not assume they are still 1 and 3); Rewrite only the citation inside the comment so the reader in internal/residue/docs.go resolves it (read how it matches a heading: specCitation / extractSpecCitations and the heading-prefix rule); change no code and no other comment; Delete the two rows from spec-citations-allow.txt; run the Done; If the items are NOT in interop.md at all (the comment cites a rule that does not exist), stop: change nothing and say so, with the headings you found: that is a spec gap for the root, not yours to write; If removing the rows makes internal/residue/testdata/spec-uncited.txt wrong (the rule that lists uncited items now finds these two items cited): remove exactly those rows there too and name them; that file then joins your writable paths for those rows only

## Read first
internal/stage0/check/expr.go around the comment; docs/spec/interop.md headings; internal/residue/docs.go: how a citation's heading is matched; internal/residue/testdata/spec-citations-allow.txt

## From the root
FOR THE EXE BOX, one unattended turn; a small unit (about ten minutes). Run the Done at the base FIRST and quote its exit code and last line. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command. A comment-only edit of internal/stage0/check/expr.go: `git diff` of that file shows comment lines only.

## Writable
internal/stage0/check/expr.go, internal/residue/testdata/spec-citations-allow.txt. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/stage0/check/... ./internal/residue/...`
2. `go build ./...`
3. `go run ./scripts/mutants -check-apply internal/stage0/check internal/residue`
4. `git diff --stat HEAD~1 -- . ':!internal/stage0/check/expr.go' ':!internal/residue/testdata/spec-citations-allow.txt' | wc -l | grep -x 0`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
