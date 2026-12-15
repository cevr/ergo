Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-FROMCHECK-LOWERS-A-LISTENERS-ACCEPT-TO-ITS-CONN-BODY (branch ember/nb2-fromcheck-lowers-a-listeners-accept-to-its-conn-body, base 9b8f5d90849807c0edafc86a91139855f37efb62 = origin wf10-keep/trial at 9b8f5d9084 (20:55Z 12-15))

## Why
OPUS because the cause is not read yet: a diagnosis in fromcheck's mapping of extern go types to their native.externs bodies. Gap 556 (main 3a25a69a10, /tmp/opencode/gap556/gap.log) refuses 8 functions with "coerce: net.UnixListener to net.UnixConn" (compiler/cmd/ergo.devAcceptLoop, net.servesPath, net.WriteThenReadUnixRoundTrips[net.Host], net.UnixAcceptsInDialOrder[net.Host], ...) and 6 with "coerce: net.Listener to net.Conn" (net.TCPBodiesCarryBytesAsGo, net.WriteThenReadRoundTrips[net.Host], net.CloseEndsReads[net.Host], net.AcceptsInDialOrder[net.Host], ...); the refusal is compiler/nb2/fromcheck/expr.ergo:81-84 (coerce falls through every admitted case). std/native.externs:472-473 and :487-488 bind net.Listener, net.Conn, net.UnixListener, net.UnixConn to listenerBody, connBody, unixListenerBody, unixConnBody (std/net/native.ergo:129-131, :385-387): four record types of the same shape, so a call that returns the conn of a listener reaches coerce with the listener's type as have. After this unit the smallest program (listen on a unix path, accept, write, read back) lowers, and law AListenersAcceptLowersToItsConnBody holds it on interp, native and rc; the two reasons leave the gap table.

Class: 3

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) AListenersAcceptLowersToItsConnBody([^A-Za-z0-9_]|$)" -- compiler/nb2/fromcheck || { echo "missing law or test AListenersAcceptLowersToItsConnBody in compiler/nb2/fromcheck"; exit 1; }; } && d=$(mktemp -d /tmp/w1215s.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(AListenersAcceptLowersToItsConnBody)$" ./nb2/fromcheck' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*AListenersAcceptLowersToItsConnBody([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/nb2/fromcheck: AListenersAcceptLowersToItsConnBody"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner W1215S ran nothing). READ /tmp/opencode/gap556/gap.log (main 3a25a69a10): 8 + 6 functions refused with the two coerce reasons; READ at acbd03ccce67e069ebd9318b3a1d85e031322050: compiler/nb2/fromcheck/expr.ergo:81-84 refuse("coerce: ..."). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Reproduce by reading: lower std/net's servesPath (std/net/native.ergo:1064) through fromcheck in a test of compiler/nb2/fromcheck and find which expression reaches coerce (expr.ergo:40-86) with have = the listener body and want = the conn body. 2. Fix the mapping at its source (the extern type to body substitution; the file that holds it is yours to find: if it is not expr.ergo or externs.ergo, hand back its path before editing). Never widen coerce to admit two different records. 3. Add law AListenersAcceptLowersToItsConnBody beside the fixed function: the smallest program lowers and its three tiers agree. 4. Ledger row fromcheck-extern-body-accept-keeps-the-listeners-type at the END of compiler/nb2/fromcheck/testdata/mutants.json (the fix reverted), killed by the law. 5. Grep the tree for tests that pin the old refusal (git grep -n "coerce: net" -- compiler std) and put them in the hand-back.

## Read first
compiler/nb2/fromcheck/expr.ergo:1-90; std/net/native.ergo:120-135,380-390,1060-1090; std/native.externs:465-490; /tmp/opencode/gap556/gap.log

## Ask
Hand back before editing if the cause is in a file outside Writable.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/fromcheck/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. A ROADMAP ROW (batch 60), cut by the root on 12-15 from the planner's row with every parent accepted. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/fromcheck/expr.ergo, compiler/nb2/fromcheck/externs.ergo, compiler/nb2/fromcheck/expr_test.ergo, compiler/nb2/fromcheck/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/fromcheck'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/fromcheck`
4. `m=$(mktemp /tmp/w1215s-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fromcheck-extern-body-accept-keeps-the-listeners-type$' compiler/nb2/fromcheck > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'the mutant fromcheck-extern-body-accept-keeps-the-listeners-type survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1215S brief (owner, 2026-12-15: "i want to be swarm, and i want at least 20 to 30 sub-agents happening at once."); AGENTS.md Tests (name the mutant each new law catches; a law lives beside its declaration; no fixed waits, no wall-clock bounds, no pinned counts); rules.md 2026-12-15T12:02Z (a unit that writes examples/<e>/ runs that example's tests) and 17:12Z (method form)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
