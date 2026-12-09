Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# DOCS-TOOLING-AND-DESIGN-LINKS-RESOLVE (branch ember/docs-tooling-and-design-links-resolve, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
All non-fenced relative Markdown links `[text](target)` in `docs/tooling.md`, `docs/design.md`, `docs/specs/custom-lint.md`, and `docs/specs/formatting.md` resolve to existing tracked files in the repository (or historical commit URLs where `docs/design.md` cites `.ef`-era removed files), enforced by `TopLevelDocLinksResolve` in `internal/residue`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ grep -F 'TopLevelDocLinksResolve' internal/residue/docs.go >/dev/null || { echo 'missing TopLevelDocLinksResolve in internal/residue/docs.go'; exit 1; }; } && t=$(mktemp /tmp/eb-doclnk.XXXXXX) && { go test -count=1 -v -timeout 30m -run '^(TestTopLevelDocLinksResolve|TestResidue)$' ./internal/residue 2>&1 | tee "$t" && grep -E '^--- PASS: TestTopLevelDocLinksResolve ' "$t" && grep -E '^--- PASS: TestResidue ' "$t"; rc=$?; rm -f "$t"; exit $rc; }
```
Red at the base: RAN relative-link check at 838e044cd658a111277519302921092f33144d8d: `docs/tooling.md:29` links to `lsp.md` and `mcp.md` (which live at `spec/lsp.md` and `spec/mcp.md`), `docs/specs/custom-lint.md:18` and `docs/specs/formatting.md:39` link to deleted `semantic-tooling.md`, and `docs/design.md` has 11 broken relative links (`prototype.md`, `showcases.md`, `runtime.md`, `specs/language-abstractions.md`, `specs/standard-library-capabilities.md`, `specs/layers.md`, `specs/machine-provider-contract.md`, `specs/state-machines.md`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `docs/tooling.md:25-33`, `docs/specs/custom-lint.md:15-21`, `docs/specs/formatting.md:36-42`, `docs/design.md:1-60,105-115,235-255,380-390`, and `internal/residue/docs.go` + `rules.go`. 2. Fix `docs/tooling.md:29` (`lsp.md` -> `spec/lsp.md`, `mcp.md` -> `spec/mcp.md`), `docs/specs/custom-lint.md:18` (`semantic-tooling.md` -> `../spec/lsp.md`), `docs/specs/formatting.md:39` (`semantic-tooling.md` -> `../spec/lsp.md`), and in `docs/design.md` point `runtime.md` (`:245,251`) to `spec/runtime.md` and point the retired `.ef`-era links (`prototype.md`, `showcases.md`, `specs/language-abstractions.md`, `specs/standard-library-capabilities.md`, `specs/layers.md`, `specs/machine-provider-contract.md`, `specs/state-machines.md`) either to their pinned `dbf135bff09901e85385945593113f35b300199c` archive URL (matching `docs/design.md:5,251`) or plain inline code spans `` `prototype.md` `` so no broken relative Markdown link remains. 3. Add `TopLevelDocLinksResolve` to `internal/residue/docs.go` and register it in `internal/residue/rules.go`: scan `docs/*.md` and `docs/specs/*.md` outside fenced code blocks and inline backticks for Markdown links `[label](target)` (ignoring `http://`, `https://`, `mailto:`, `#anchor`), checking the resolved target exists on disk (note: ignore array/slice notation like `[n](x)` where `[label]` sits immediately after an identifier/closing bracket or outside real Markdown links). 4. Add `TestTopLevelDocLinksResolve` in `internal/residue/docs_test.go` and `residue-doclinks-*` mutant rows in `internal/residue/testdata/mutants.json`. 5. Run gofmt, done_cmd, and accept_cmds.

## Read first
docs/tooling.md:25-35; docs/design.md:1-60,235-255,380-390; docs/specs/custom-lint.md:15-21; docs/specs/formatting.md:36-42; internal/residue/docs.go:185-235; internal/residue/rules.go:1-90.

## From the root
FOR THE EXE BOX (bite-cristian, Linux), one unattended turn. Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command (the box is shared). The new residue rule gets no skip list and no allow list: a link in the four documents that does not resolve is fixed in the document (your method's two ways), and one you cannot fix that way is named in Left with file and line. Line numbers in the method are from an older base: find each link by its text.

## Writable
docs/tooling.md, docs/design.md, docs/specs/custom-lint.md, docs/specs/formatting.md, internal/residue/docs.go, internal/residue/docs_test.go, internal/residue/rules.go, internal/residue/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/residue/...`
2. `t=$(mktemp /tmp/eb-doclnka.XXXXXX) && go test -count=1 -v -timeout 30m ./internal/residue 2>&1 | tee "$t" && grep -E '^--- PASS: TestTopLevelDocLinksResolve ' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply internal/residue`
4. `m=$(mktemp /tmp/eb-doclnkm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^residue-doclinks-' internal/residue 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md line 7 (`Read README.md and docs/design.md before changing the language`) and AGENTS.md line 33 (`internal/residue` holds source and documentation invariants).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
