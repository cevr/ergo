Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# OFF-GO-COMPILER-CHECK-EXPR-CALL-AGREEMENT-ROWS-P3 (branch ember/off-go-compiler-check-expr-call-agreement-rows-p3, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/check/expr kills r7-import-record-literal, r7-hidden-record, and r7-unknown-field-alone in Ergo. compiler/check/expr/testdata/mutants.json holds `r7-import-record-literal` (`compiler/check/expr/call.ergo:3275`), `r7-hidden-record` (`call.ergo:3275`), and `r7-unknown-field-alone` (`call.ergo:3489`), each killed only by Go's `internal/selfhostcheck:TestCompilerCheckAgrees`. After the unit: `compiler/check/expr/call_record_visibility_test.ergo` (new) holds `ImportedAndHiddenRecordLiteralsEnforceVisibility` checking imported exported-record literals, imported hidden/unexported-field record literals (`hiddenRec`), and unknown-field-only literals (`!known` suppressing spurious missing-field noise), and all three rows in `compiler/check/expr/testdata/mutants.json` name only the Ergo killer.

Class: R4 Go-out, compiler/check/expr: 3 call.ergo rows (r7-import-record-literal, r7-hidden-record, r7-unknown-field-alone) off Go

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ jq -e --arg n 'r7-import-record-literal' '(if type=="array" then . else (.mutants // []) end) | any(.[]; .name == $n and ((.killers // []) | length > 0) and all(.killers[]; (test("^(internal|cmd|scripts|runtime|hosts)/") | not)))' compiler/check/expr/testdata/mutants.json >/dev/null || { echo "row r7-import-record-literal in compiler/check/expr/testdata/mutants.json is missing or still killed by Go"; exit 1; }; } && { jq -e --arg n 'r7-hidden-record' '(if type=="array" then . else (.mutants // []) end) | any(.[]; .name == $n and ((.killers // []) | length > 0) and all(.killers[]; (test("^(internal|cmd|scripts|runtime|hosts)/") | not)))' compiler/check/expr/testdata/mutants.json >/dev/null || { echo "row r7-hidden-record in compiler/check/expr/testdata/mutants.json is missing or still killed by Go"; exit 1; }; } && { jq -e --arg n 'r7-unknown-field-alone' '(if type=="array" then . else (.mutants // []) end) | any(.[]; .name == $n and ((.killers // []) | length > 0) and all(.killers[]; (test("^(internal|cmd|scripts|runtime|hosts)/") | not)))' compiler/check/expr/testdata/mutants.json >/dev/null || { echo "row r7-unknown-field-alone in compiler/check/expr/testdata/mutants.json is missing or still killed by Go"; exit 1; }; } && d=$(mktemp -d /tmp/w1214e-offgo.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(ImportedAndHiddenRecordLiteralsEnforceVisibility)$" ./check/expr' > "$d/log" 2>&1; awk '/^ok /{ok=1} /^(FAIL|panic)/{f=1} END{exit !(ok && !f)}' "$d/log"; rc=$?; [ $rc -eq 0 ] || { grep -a -v '^ok ' "$d/log" | cut -c1-200 | sed -n '1,20p'; echo "compiler/check/expr test filter (^|[.])(ImportedAndHiddenRecordLiteralsEnforceVisibility)$ did not pass"; }; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "row r7-import-record-literal in compiler/check/expr/testdata/mutants.json is missing or still killed by Go". The planner read: NOT RUN (planner E ran nothing). READ at 2838bfa264: `compiler/check/expr/testdata/mutants.json` lists `["internal/selfhostcheck:TestCompilerCheckAgrees"]` as the sole killer of `r7-import-record-literal`, `r7-hidden-record`, and `r7-unknown-field-alone`; `call_record_visibility_test.ergo` does not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/check/expr/call.ergo:3270-3340,3475-3520` and the three rows in `compiler/check/expr/testdata/mutants.json`, plus `compiler/check/expr/call_test.ergo` for how multi-package / imported-type tests bind an imported package's `types.Iface`. 2. Write `ImportedAndHiddenRecordLiteralsEnforceVisibility` in `compiler/check/expr/call_record_visibility_test.ergo` covering an imported public record literal, an imported record with hidden fields (`hiddenRec`), and a record literal whose sole field is unknown (`!known`). 3. Update the three rows in `compiler/check/expr/testdata/mutants.json` to name only the new Ergo killer. 4. Run `ergo fmt` and every accept line.

## Read first
compiler/check/expr/call.ergo:3270-3340,3475-3520; compiler/check/expr/call_test.ergo; compiler/check/expr/testdata/mutants.json.; AGENTS.md "Tests".

## Ask
Decide alone. Ask the root before writing outside writable_paths.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/check/expr/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/check/expr/call_record_visibility_test.ergo, compiler/check/expr/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo fmt --check ./check/expr && ../bin/ergo lint ./check/expr'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./check/expr'`
3. `go run ./scripts/mutants -check-apply compiler/check/expr`
4. `m=$(mktemp /tmp/w1214e-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^(r7-import-record-literal|r7-hidden-record|r7-unknown-field-alone)$' compiler/check/expr > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^(r7-import-record-literal|r7-hidden-record|r7-unknown-field-alone)$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
