Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# AGREE-GENERATED-PROGRAMS-ARE-JUDGED-ACROSS-NATIVE-TIERS-P1 (branch ember/agree-generated-programs-are-judged-across-native-tiers-p1, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/nb2/judge compares non-refused interp, native, and rcnative observations pairwise when no oracle row exists. In `compiler/nb2/judge/{judge,outcomes}.ergo`, every program today expects a `go oracle` (or `record`) observation and compares each tier against that oracle only. Extend `ParseOutcomes` and `Judge` so a program with no `go` line and no `record` line records each non-refused tier's raw observation (`obs` or `agree <obs>`) and compares non-refused `interp`, `native`, and `rcnative` observations pairwise (first non-refused tier as the baseline, reporting `disagree` on any later non-refused tier whose observation differs, naming both observations in the detail, while a single non-refused tier passes and `refused` tiers are counted as refused rather than compared as observations; when an oracle row exists, keep the existing oracle comparison without double-counting). Proved by `law TiersWithNoOracleMustAgreeWithEachOther` and 3 mutant rows (`judge-no-oracle-single-tier-fails`, `judge-no-oracle-double-counts-with-oracle`, `judge-no-oracle-compares-refused`).

Class: R4 Go-free agreement judge, part 1 of 2: pairwise cross-tier comparison in compiler/nb2/judge when a program has no go or record oracle line

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) TiersWithNoOracleMustAgreeWithEachOther([^A-Za-z0-9_]|\$)" -- compiler/nb2/judge || { echo "missing law or test TiersWithNoOracleMustAgreeWithEachOther in compiler/nb2/judge"; exit 1; }; } && d=$(mktemp -d /tmp/w1214g-done.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(TiersWithNoOracleMustAgreeWithEachOther)\$" ./nb2/judge' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*TiersWithNoOracleMustAgreeWithEachOther([[:space:]]|\$)" "$d/log" || { echo "not ok in compiler/nb2/judge: TiersWithNoOracleMustAgreeWithEachOther"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing law or test TiersWithNoOracleMustAgreeWithEachOther in compiler/nb2/judge". The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: git grep TiersWithNoOracleMustAgreeWithEachOther compiler/nb2/judge finds no law; compiler/nb2/judge/judge.ergo compares program tiers only against the go oracle. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/judge/judge.ergo (whole), compiler/nb2/judge/outcomes.ergo (whole), and compiler/nb2/judge/testdata/mutants.json.
2. In `outcomes.ergo` and `judge.ergo`: accept tier observation rows (`obs <detail>` or raw observations when no `go`/`record` oracle row exists for `name`); in `Judge`, when `!judgeRanAt(v, name, "go") && !judgeRanAt(v, name, "record")`, find the first non-refused non-crashing/leaking observation among `interp`, `native`, `rcnative` and compare subsequent non-refused observations against it, emitting a `disagree` failure naming both tiers' observations when they differ (preserving `leak` / `crash` handling on `rcnative` and `knownRows` excuse matching).
3. Add drawn-input `law TiersWithNoOracleMustAgreeWithEachOther(seed uint64)` in `compiler/nb2/judge/judge.ergo` drawing outcome sets both with and without an oracle line across `interp`, `native`, and `rcnative` and asserting exact agreement with the reference model. Add mutants `judge-no-oracle-single-tier-fails`, `judge-no-oracle-double-counts-with-oracle`, and `judge-no-oracle-compares-refused` in `compiler/nb2/judge/testdata/mutants.json`. Run `ergo fmt`.

## Read first
compiler/nb2/judge/judge.ergo; compiler/nb2/judge/outcomes.ergo; compiler/nb2/judge/rows.ergo; compiler/nb2/judge/testdata/mutants.json.; AGENTS.md "Tests".

## Ask
Decide alone.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/judge/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/judge/judge.ergo, compiler/nb2/judge/outcomes.ergo, compiler/nb2/judge/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/judge && ../bin/ergo fmt --check ./nb2/judge'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/judge'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/judge`
4. `m=$(mktemp /tmp/w1214g-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^judge-no-oracle-(single-tier-fails|double-counts-with-oracle|compares-refused)$' compiler/nb2/judge > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^judge-no-oracle-(single-tier-fails|double-counts-with-oracle|compares-refused)$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214G brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it); AGENTS.md Tests (name the mutant each new law or test catches that nothing kills today; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
