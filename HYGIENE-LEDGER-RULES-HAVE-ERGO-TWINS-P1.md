Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-LEDGER-RULES-HAVE-ERGO-TWINS-P1 (branch ember/hygiene-ledger-rules-have-ergo-twins-p1, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/hygiene gets FastTierExampleFindings and FastTierExamplesAreLedgerKillersLaw for scripts/examples/fast-tier.txt. internal/residue/fast_examples.go:20-158 implements `FastTierExamplesAreLedgerKillers` (`fastTierListed` at `:87`, `fastTierProblems` at `:99`, `exampleKiller` at `:145`), checking that `scripts/examples/fast-tier.txt` has no duplicates or unknown programs and that every program listed in it is named as an `examples:<prog>` / `example:<prog>` killer in at least one `testdata/mutants.json` ledger. After the unit: `compiler/hygiene/fast_examples.ergo` (new) exports `FastTierExampleFindings(fastTierText string, ledgerTexts [](string, string), validExamples Map[string, bool]) []string` and proves `law FastTierExamplesAreLedgerKillersLaw`, killing mutant `hygiene-fast-examples-unkilled-program-ignored`. `internal/residue/fast_examples.go` stays until `hygiene_cmd.ergo` (locked) wires `FastTierExampleFindings`.

Class: R4 Go-out, compiler/hygiene: Ergo twin of FastTierExamplesAreLedgerKillers (internal/residue/fast_examples.go:20-158)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E "^[[:space:]]*(law|test) FastTierExamplesAreLedgerKillersLaw[ ([{]" -- compiler/hygiene/fast_examples.ergo || { echo "missing law or test FastTierExamplesAreLedgerKillersLaw in compiler/hygiene/fast_examples.ergo"; exit 1; }; } && { git grep -q -E "^func FastTierExampleFindings\(" -- compiler/hygiene/fast_examples.ergo || { echo "missing func FastTierExampleFindings in compiler/hygiene/fast_examples.ergo"; exit 1; }; } && d=$(mktemp -d /tmp/w1214e-hyg.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(FastTierExamplesAreLedgerKillersLaw)$" ./hygiene' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*FastTierExamplesAreLedgerKillersLaw([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/hygiene: FastTierExamplesAreLedgerKillersLaw"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing law or test FastTierExamplesAreLedgerKillersLaw in compiler/hygiene/fast_examples.ergo". The planner read: NOT RUN (planner E ran nothing). READ at 2838bfa264: `git ls-tree compiler/hygiene/` has no `fast_examples.ergo`; `internal/residue/fast_examples.go:20-158` holds the Go rule. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `internal/residue/fast_examples.go:20-158`. 2. Implement `FastTierExampleFindings` (and `ExampleKillerName`) in `compiler/hygiene/fast_examples.ergo` decoding each ledger's `killers` strings via `std/json`, matching `exampleKiller` (`:145-158`), and reporting duplicate entries, unknown example directories, and fast-tier programs that kill no mutant row. 3. Add `law FastTierExamplesAreLedgerKillersLaw(seed uint64)` drawing fast-tier lists and ledger JSONs with valid `examples:<prog>` killers, package-only `examples/<prog>/pkg:Test` killers (which do not count as program killers, `:145-158`), duplicates, and unknown names. 4. Add mutant `hygiene-fast-examples-unkilled-program-ignored` in `compiler/hygiene/testdata/mutants.json` killed by `compiler/hygiene:law:FastTierExamplesAreLedgerKillersLaw`. 5. Run `ergo fmt` and every accept line.

## Read first
internal/residue/fast_examples.go:1-158; compiler/hygiene/work_registry.ergo.; AGENTS.md "Tests".

## Ask
Decide alone. Do not edit compiler/cmd/ergo/hygiene_cmd.ergo, compiler/hygiene/go_left.ergo, or compiler/hygiene/testdata/go-left.txt here.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/hygiene/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/hygiene/fast_examples.ergo, compiler/hygiene/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/w1214e-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-fast-examples-' compiler/hygiene > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^hygiene-fast-examples- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214E brief (owner, 2026-12-14T16:55Z: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
