Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RESIDUE-SPEC-CITATION-READER-HOLES (branch ember/residue-spec-citation-reader-holes, base c5c24fa53bd0bd6744ebdb3c59a9fbcd4e756174 = the accepted head of DOCS-TOOLING-AND-DESIGN-LINKS-RESOLVE (origin branch wf10/docs-tooling-and-design-links-resolve = main 501 plus that unit, which edits the same internal/residue/docs.go and docs_test.go))

## Why
`internal/residue`'s spec citation reader (`docs.go:212`) parses hyphenated spec filenames (such as `content-mappers.md`, `check-hierarchy.md`) and multi-item lists and ranges (such as `1 and 5`, `1, 6 and 7`, `10-11`, `7 to 12`, `6, 7, 11 to 18`) into individual `(spec, heading, item)` citations for both `SpecCitationsResolve` and `SpecItemsAreCited`, shrinking the newly-cited items out of `internal/residue/testdata/spec-uncited.txt`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ grep -F 'TestSpecCitationExpandsHyphensListsAndRanges' internal/residue/docs_test.go >/dev/null || { echo 'missing TestSpecCitationExpandsHyphensListsAndRanges in internal/residue/docs_test.go'; exit 1; }; } && t=$(mktemp /tmp/eb-speccit.XXXXXX) && { go test -count=1 -v -timeout 30m -run '^(TestSpecCitationExpandsHyphensListsAndRanges|TestResidue)$' ./internal/residue 2>&1 | tee "$t" && grep -E '^--- PASS: TestSpecCitationExpandsHyphensListsAndRanges ' "$t" && grep -E '^--- PASS: TestResidue ' "$t"; rc=$?; rm -f "$t"; exit $rc; }
```
Red at the base: READ internal/residue/docs.go:212 (`var specCitation = regexp.MustCompile("\\b([a-z]+)\\.md, ([A-Z][A-Za-z' -]*?) (\\d+)\\b")`) at 838e044cd658a111277519302921092f33144d8d (confirming state.md:3283 and units/V-RESIDUE-SPEC-ITEMS-CITED/round-1-request.md): `[a-z]+` skips `content-mappers.md, Core contract 2` (`compiler/driver/discover.ergo:238`), and single `(\d+)` drops tail numbers in `Machines and actors 1 and 5`, `Timeouts 10-11`, `Testing 7 to 12`, and `Unions 1, 2 and 4`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `internal/residue/docs.go:210-385`, `internal/residue/spec_cited.go`, `internal/residue/docs_test.go`, and `internal/residue/spec_cited_test.go`. 2. Replace raw `specCitation.FindAllStringSubmatch` with one shared helper `extractSpecCitations(line string) [][]string` in `docs.go` that matches `([a-z][a-z0-9-]*)\.md, ([A-Z][A-Za-z' -]*?) (\d+(?:\s*(?:,|and|to|-)\s*\d+)*)\b` (ignoring Markdown link syntax `[...](file.md)`) and expands commas, `and`, `-`, and `to` ranges (bounded e.g. `a <= b && b-a <= 64`) into individual `[fullMatch, spec, heading, num]` tuples so both `SpecCitationsResolve` and `SpecItemsAreCited` use the exact same reader. 3. Run `go test ./internal/residue` (or `-fix` for `spec-uncited.txt`, shrinking the newly-cited rows out of `internal/residue/testdata/spec-uncited.txt`; do NOT add new allowlist entries to `spec-citations-allow.txt` unless an existing repo comment genuinely cites a non-existent item — if a comment has a typo, report it; remember rules.md Ruling 3: no new allowlist entries to hide defects). 4. Add `TestSpecCitationExpandsHyphensListsAndRanges` in `internal/residue/docs_test.go` and `residue-speccite-*` mutant rows in `internal/residue/testdata/mutants.json`. 5. Run gofmt, done_cmd, and accept_cmds.

## Read first
internal/residue/docs.go:210-385; internal/residue/spec_cited.go:1-140; internal/residue/docs_test.go:1-120; internal/residue/spec_cited_test.go:1-120.

## From the root
FOR THE EXE BOX (bite-cristian, Linux), one unattended turn. Your base is the accepted docs-links head c5c24fa53 (main 501 plus one commit), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command (the box is shared). A row leaves internal/residue/testdata/spec-uncited.txt ONLY when the widened reader now finds its citation in source (name each removed row and the file and line that cites it in the hand-back); no row is removed by hand for any other reason, and no allow-list line is added to make the rule pass: an item the reader still cannot see stays in the list and is named in Left.

## Writable
internal/residue/docs.go, internal/residue/docs_test.go, internal/residue/spec_cited.go, internal/residue/spec_cited_test.go, internal/residue/testdata/spec-uncited.txt, internal/residue/testdata/spec-citations-allow.txt, internal/residue/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/residue/...`
2. `t=$(mktemp /tmp/eb-resacc.XXXXXX) && go test -count=1 -v -timeout 30m ./internal/residue 2>&1 | tee "$t" && grep -E '^--- PASS: TestSpecCitationExpandsHyphensListsAndRanges ' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply internal/residue`
4. `m=$(mktemp /tmp/eb-resmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^residue-speccite-' internal/residue 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md line 33 (`internal/residue` holds repository invariants read from source) and NORTH_STAR.md line 73 (one shared citation reader, zero blind holes).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
