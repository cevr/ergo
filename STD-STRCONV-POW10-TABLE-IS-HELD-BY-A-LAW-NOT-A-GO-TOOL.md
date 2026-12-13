Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-STRCONV-POW10-TABLE-IS-HELD-BY-A-LAW-NOT-A-GO-TOOL (branch ember/std-strconv-pow10-table-is-held-by-a-law-not-a-go-tool, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
scripts/floattables/main.go:1-12: 'writes std/strconv/pow10.ergo, the table of 128-bit mantissas of 10^-348 to 10^347 that std strconv's float text scales by (uscale.ergo). It is Go's internal/strconv/pow10gen.go computed the same way, with math/big'. The table is a closed mathematical fact: entry e is the top 128 bits of 10^e, rounded as the file's header says (hi is the high word plus one when the low word is not zero, lo that low word negated). A law in std/strconv draws e in the table's range and recomputes the entry with exact integer arithmetic (std has big integers if std/math/big or the strconv bodies' own multiword helpers exist: read uscale.ergo; else a schoolbook multiply over []uint64 written beside the law, unexported) and holds it equal to the table's row. The generator then has no job: the file's 'Code generated' header becomes a comment that names the law. The mutant the law catches: one wrong table word (no existing law reads a single row exactly: FormatScaledReadsBack, strconv.ergo:47, reads back values and may pass with a last-bit error in a row nobody draws: confirm by applying the mutant).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ n=$(git ls-files -- 'scripts/floattables/*.go' | wc -l | tr -d ' '); [ "$n" -eq 0 ] || { echo "the Go generator of std/strconv's power-of-ten table: $n tracked files"; exit 1; }; } && { for n in Pow10RowsAreTheExactPowersRounded; do git grep -q -E -e "^(law|test) $n([^A-Za-z0-9_]|\$)" -- std/strconv || { echo "missing law or test $n in std/strconv"; exit 1; }; done; } && { d=$(mktemp -d /tmp/k-done.XXXXXX) && { sh -c 'cd std && ../bin/ergo test --fresh ./strconv' > "$d/log" 2>&1; rc=0; for n in Pow10RowsAreTheExactPowersRounded; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$n([[:space:]]|\$)" "$d/log" || { echo "not ok in ./strconv: $n"; rc=1; }; done; grep -E '^(FAIL|panic)' "$d/log" | cut -c1-200; rm -rf "$d"; [ $rc -eq 0 ]; }; }
```
Red at the base: RAN at bd51a4b560: `git ls-files 'scripts/floattables/*.go' | wc -l` -> 3; std/strconv/pow10.ergo 42,761 bytes; `git grep -n '^law' -- 'std/strconv/*.ergo' | grep -i pow10` -> no line.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the Go generator's rounding rule and write the recomputation. 2. The law; apply the one-word mutant: the law fails with the index and both values; put it in std/strconv's ledger. 3. git rm the generator and its tests (TESTS DELETED: each fact and the law that holds it now). std is in the linked closure's inputs: regenerate what the lander's bump regenerates (the std snapshot) and say so.

## Read first
scripts/floattables/main.go (whole); std/strconv/pow10.ergo (header and five rows), uscale.ergo.

## From the root
- Base: main 518 (e6fb8f4c3f12098db327a494c20f2d3bb821e0e5), not the planner's base: read the files as they are now; a line number here is the planner's and may have moved. If the Done is already green at this base, stop and say so: that is a result.
- Owner, 2026-12-13 (verbatim): "let's keep swarming. as many hydrogen, as many deep seek, as many ember agents as we can put so that we can move as fast as possible".
- An equivalent mutant is no row (ruling 34): delete it with the equivalence argument in the commit message. A row whose killer needs more than a few seconds is a flaky table line. A port never deletes the only measure of a bound (ruling 35): say so and keep it.

## Writable
std/strconv/, scripts/floattables/, compiler/hygiene/testdata/go-left.txt, internal/stage0front/. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo fmt --check ./strconv'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./strconv'`
3. `go run ./scripts/mutants -check-apply std/strconv`
4. `go run ./scripts/mutants -check-touched bd51a4b56048e4c6c5e384191411713e5f3e8f47 std/strconv`
5. `go test -count=1 -short -timeout 30m -run 'TestStdSnapshotIsCurrent' ./internal/stage0front`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Owner, 2026-12-11 (roadmap/ROADMAP.md, verbatim): "for now, our goal is get off to native backend, and we can fix the fallout after we're done"; "we should have kind of a roadmap, detailed enough so that we don't need to be blocked in the future". ROADMAP.md milestones R4 ("The repository runs without Go (M2): its tests, mutant ledgers, gate and lander run on the native route") and R5 ("git ls-files '*.go' is empty, or each file left is named with its reason"). Rules of 2026-12-11 (the riff): no new .go file under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a new residue rule is written in compiler/hygiene; a Go-free twin deletes its Go counterpart or names the caller that blocks it; a wrapper nothing calls is not a caller. AGENTS.md: "Go is the only target (owner, 2026-10-26)" is superseded for the backend by the native pivot (docs/decisions.md, NB-7; LANG-COMPLETE-1209 planner.md section 6.3 orders the migration).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
