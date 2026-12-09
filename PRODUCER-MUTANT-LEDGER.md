Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# PRODUCER-MUTANT-LEDGER (branch ember/producer-mutant-ledger, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
`internal/producer` has an `internal/producer/testdata/mutants.json` ledger (matching its self-hosted twin `compiler/producer/testdata/mutants.json` and `internal/*` neighbours) and a seeded Mach-O code-signature verification property `TestVerifyCodeSignatureRejectsTamperedPagesAndSlots` in `internal/producer/codesign_test.go`, with every row in `internal/producer/testdata/mutants.json` applying cleanly and killed fresh.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f internal/producer/testdata/mutants.json && grep -F 'TestVerifyCodeSignatureRejectsTamperedPagesAndSlots' internal/producer/codesign_test.go >/dev/null || { echo 'missing internal/producer/testdata/mutants.json or TestVerifyCodeSignatureRejectsTamperedPagesAndSlots'; exit 1; }; } && m=$(mktemp /tmp/eb-prod.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^producer-' internal/producer 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; rm -f "$m"; exit $rc; }
```
Red at the base: RAN `test -f internal/producer/testdata/mutants.json` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`internal/producer` has `codesign.go`, `identity.go`, `memo.go` and 5 test files, with 0 mutant rows in any ledger across the repository, while `compiler/producer/testdata/mutants.json` has 13 rows).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `internal/producer/codesign.go`, `internal/producer/identity.go`, `internal/producer/memo.go`, `internal/producer/codesign_test.go`, and `compiler/producer/testdata/mutants.json` (its twin ledger!). 2. Add a seeded property `TestVerifyCodeSignatureRejectsTamperedPagesAndSlots` in `internal/producer/codesign_test.go` over seeded multi-page Mach-O signed images (`signedImage`) flipping seeded code bytes (including the partial tail page), cdhash bytes, `codeLimit` bounds, and hash-type tags, asserting `verifyCodeSignature` accepts intact images and rejects every tampered image while `darwinIdentity` falls back to process-scoped reuse on tamper. 3. Create `internal/producer/testdata/mutants.json` with `producer-*` rows covering `codesign.go`, `identity.go`, and `memo.go` (mirroring the invariants of `compiler/producer/testdata/mutants.json`). 4. Run gofmt, done_cmd, and accept_cmds.

## Read first
internal/producer/codesign.go:1-220; internal/producer/identity.go:1-140; internal/producer/memo.go:1-120; internal/producer/codesign_test.go:1-180; compiler/producer/testdata/mutants.json:1-90.

## From the root
Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Production files of internal/producer stay unchanged; a real bug the property finds is a line in the hand-back with the failing seed, not a fix.

## Writable
internal/producer/codesign_test.go, internal/producer/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/producer/...`
2. `t=$(mktemp /tmp/eb-prodt.XXXXXX) && go test -count=1 -v -timeout 30m ./internal/producer 2>&1 | tee "$t" && grep -E '^--- PASS: TestVerifyCodeSignatureRejectsTamperedPagesAndSlots ' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply internal/producer`
4. `m=$(mktemp /tmp/eb-prodm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 internal/producer 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md lines 22-24 (seeded property + mutant ledger for compiler identity authentication) and NORTH_STAR.md line 79 (Guarantees: authenticated producer artifact identity).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
