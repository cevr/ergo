Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-TEXT-SCAN-RULES-HAVE-ERGO-TWINS-P3 (branch ember/hygiene-text-scan-rules-have-ergo-twins-p3, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/hygiene gets RatchetAndCountTestFindings and RatchetAndCountNamedTestLaw for *.ratchet and *.ergo test names. internal/residue/ratchet_rules.go:18-245 checks `*.ratchet` files (forbidding unlisted bare-number ceremony ratchets, enforcing `go-share.ratchet` format, and rejecting trailing `:LINE` keys in structural ratchets at `:82-188`) and checks test/law names against pinned-count patterns (`isCountNamedTest`, `countNamedTestProblems` at `:190-245`). Per `K/units.json` (`HYGIENE-TEXT-SCAN-RULES-HAVE-ERGO-TWINS`), the Ergo twin reads `*.ratchet` and `*.ergo` (`test NAME` and `law NAME` declarations). After the unit: `compiler/hygiene/ratchet_rules.ergo` (new) exports `RatchetAndCountTestFindings(files [](string, string)) []string` and proves `law RatchetAndCountNamedTestLaw`, killing mutant `hygiene-ratchet-rules-bare-number-accepted`. `internal/residue/ratchet_rules.go` stays until `hygiene_cmd.ergo` (locked) calls `RatchetAndCountTestFindings`.

Class: R4 Go-out, compiler/hygiene: Ergo twin of NoNewBareNumberRatchetOrCountNamedTest (internal/residue/ratchet_rules.go:18-245)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E "^[[:space:]]*(law|test) RatchetAndCountNamedTestLaw[ ([{]" -- compiler/hygiene/ratchet_rules.ergo || { echo "missing law or test RatchetAndCountNamedTestLaw in compiler/hygiene/ratchet_rules.ergo"; exit 1; }; } && { git grep -q -E "^func RatchetAndCountTestFindings\(" -- compiler/hygiene/ratchet_rules.ergo || { echo "missing func RatchetAndCountTestFindings in compiler/hygiene/ratchet_rules.ergo"; exit 1; }; } && d=$(mktemp -d /tmp/w1214e-hyg.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(RatchetAndCountNamedTestLaw)$" ./hygiene' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*RatchetAndCountNamedTestLaw([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/hygiene: RatchetAndCountNamedTestLaw"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing law or test RatchetAndCountNamedTestLaw in compiler/hygiene/ratchet_rules.ergo". The planner read: NOT RUN (planner E ran nothing). READ at 2838bfa264: `git ls-tree compiler/hygiene/` has no `ratchet_rules.ergo`; `internal/residue/ratchet_rules.go:18-245` holds the Go rule. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `internal/residue/ratchet_rules.go:18-245`. 2. Implement `RatchetAndCountTestFindings(files [](string, string)) []string` in `compiler/hygiene/ratchet_rules.ergo`: port `legacyCeremonyRatchets`, `structuralRatchetFiles`, `ratchetFileProblems`, `goShareRatchetProblems`, `hasTrailingLineNumber`, and `isCountNamedTest` over `*.ratchet` and `*.ergo` `test`/`law` declarations. 3. Add `law RatchetAndCountNamedTestLaw(seed uint64)` drawing valid structural ratchets, unlisted bare-number ratchets, trailing `:123` ratchet keys, valid descriptive Ergo law/test names, and count-pinned test names (e.g. `Has12Cases` / `Exactly5Items`). 4. Add mutant `hygiene-ratchet-rules-bare-number-accepted` in `compiler/hygiene/testdata/mutants.json` killed by `compiler/hygiene:law:RatchetAndCountNamedTestLaw`. 5. Run `ergo fmt` and every accept line.

## Read first
internal/residue/ratchet_rules.go:1-245; compiler/hygiene/retired.ergo:1-50.; AGENTS.md "Tests".

## Ask
Decide alone. Do not edit compiler/cmd/ergo/hygiene_cmd.ergo, compiler/hygiene/go_left.ergo, or compiler/hygiene/testdata/go-left.txt here.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/hygiene/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/hygiene/ratchet_rules.ergo, compiler/hygiene/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/w1214e-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-ratchet-rules-' compiler/hygiene > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^hygiene-ratchet-rules- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
