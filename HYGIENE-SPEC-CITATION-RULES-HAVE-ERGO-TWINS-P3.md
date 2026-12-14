Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-SPEC-CITATION-RULES-HAVE-ERGO-TWINS-P3 (branch ember/hygiene-spec-citation-rules-have-ergo-twins-p3, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/hygiene gets SpecItemsCitedFindings and SpecItemsCitedLaw reusing spec_citations.ergo helpers. internal/residue/spec_cited.go:21-256 implements `SpecItemsCited`, checking that every numbered rule item in `docs/spec/*.md` (excluding `README` and `support`, `:149`) is cited from source or listed in `spec-uncited.txt`, and reporting stale `spec-uncited.txt` entries (`specCitedProblems` at `:161-194`). `compiler/hygiene/spec_citations.ergo` (`-P1`, accepted) already parses spec sections/items (`specSections` at `:290`) and source citations (`ExtractSpecCitations` at `:48`). After the unit: `compiler/hygiene/spec_items_cited.ergo` (new) exports `SpecItemsCitedFindings(sourcePaths []string, sourceTexts []string, specs Map[string, string], uncitedAllowText string) []string` and proves `law SpecItemsCitedLaw`, killing mutant `hygiene-spec-items-cited-uncited-item-dropped`. `internal/residue/spec_cited.go` stays until `hygiene_cmd.ergo` (locked) calls `SpecItemsCitedFindings`.

Class: R4 Go-out, compiler/hygiene: Ergo twin of SpecItemsCited (internal/residue/spec_cited.go:21-196)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E "^[[:space:]]*(law|test) SpecItemsCitedLaw[ ([{]" -- compiler/hygiene/spec_items_cited.ergo || { echo "missing law or test SpecItemsCitedLaw in compiler/hygiene/spec_items_cited.ergo"; exit 1; }; } && { git grep -q -E "^func SpecItemsCitedFindings\(" -- compiler/hygiene/spec_items_cited.ergo || { echo "missing func SpecItemsCitedFindings in compiler/hygiene/spec_items_cited.ergo"; exit 1; }; } && d=$(mktemp -d /tmp/w1214e-hyg.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(SpecItemsCitedLaw)$" ./hygiene' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*SpecItemsCitedLaw([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/hygiene: SpecItemsCitedLaw"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing law or test SpecItemsCitedLaw in compiler/hygiene/spec_items_cited.ergo". The planner read: NOT RUN (planner E ran nothing). READ at 2838bfa264: `git ls-tree compiler/hygiene/` has `spec_citations.ergo` and no `spec_items_cited.ergo`; `internal/residue/spec_cited.go:161-256` holds the Go rule. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `internal/residue/spec_cited.go:21-256` and `compiler/hygiene/spec_citations.ergo:27-115,280-425`. 2. Implement `SpecItemsCitedFindings` in `compiler/hygiene/spec_items_cited.ergo` reusing `ExtractSpecCitations` and `specSections`: collect every numbered item `SPEC\tHEADING\tNUMBER` (skipping `README` and `support`), match citations from `*.ergo` (and any non-testdata source passed in `sourcePaths`), report uncited items not in `uncitedAllowText`, and report `uncitedAllowText` rows that are now cited or nonexistent. 3. Add `law SpecItemsCitedLaw(seed uint64)` drawing specs with cited items, uncited unallowed items, uncited allowlisted items, and stale allowlisted items. 4. Add mutant `hygiene-spec-items-cited-uncited-item-dropped` in `compiler/hygiene/testdata/mutants.json` killed by `compiler/hygiene:law:SpecItemsCitedLaw`. 5. Run `ergo fmt` and every accept line.

## Read first
internal/residue/spec_cited.go:1-256; compiler/hygiene/spec_citations.ergo:27-115,280-435.; AGENTS.md "Tests".

## Ask
Decide alone. Do not edit compiler/cmd/ergo/hygiene_cmd.ergo, compiler/hygiene/go_left.ergo, or compiler/hygiene/testdata/go-left.txt here.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/hygiene/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/hygiene/spec_items_cited.ergo, compiler/hygiene/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/w1214e-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-spec-items-cited-' compiler/hygiene > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^hygiene-spec-items-cited- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
