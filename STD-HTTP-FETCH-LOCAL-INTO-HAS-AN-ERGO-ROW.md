Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-HTTP-FETCH-LOCAL-INTO-HAS-AN-ERGO-ROW (branch ember/std-http-fetch-local-into-has-an-ergo-row, base 47f19a6ecba7dcfbff2eaa818f5191103ff6dc3d = origin main 544, landed 2026-12-15T01:05Z)

## Why
`std/http/network.ergo:567` declares `extern go github.com/cevr/ergo/runtime/v1/http.HTTPFetchLocalInto func fetchLocalInto[R](...) Response fails SendFailed | OriginRefused | RedirectLimit | StatusRefused | SinkFailed needs R` (`runtime/v1/http/http_network.go:250-385` and `http_local.go`). After this unit: `std/http/fetchlocalintonative.ergo` (new) defines `fetchLocalIntoBody[R]` in pure Ergo: enforces `anyOrigin`/`origins` (`OriginRefused`) and per-hop owner-scoped `credentials`, follows up to `hops` `301`/`302`/`303`/`307`/`308` redirects WITHOUT delivering any redirect hop's body to `put`, checks `accepts(final.Status)` (failing `StatusRefused{Status, Prefix}` up to 512 bytes without calling `put` when false), enforces `limits.MaxBodyBytes` (`SendFailed` `TooLarge`), delivers the accepted non-empty body (excluding `HEAD`/`204`/`304`) to `put`, and returns `Response{Status, Header, Body: ""}`, held equal to Go's `NewInMemoryNetwork` (`FetchInto`) by `law FetchLocalIntoStreamsFinalAcceptedBodyAsGo(statusPick uint8, body string, redirect bool)` and killing mutant `http-fetch-local-into-calls-put-on-redirect-body`.

Class: R3 std rows, http: runtime/v1/http.HTTPFetchLocalInto (std/http/network.ergo:567) has no native Ergo body

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) FetchLocalIntoStreamsFinalAcceptedBodyAsGo([^A-Za-z0-9_]|$)" -- std/http || { echo "missing law or test FetchLocalIntoStreamsFinalAcceptedBodyAsGo in std/http"; exit 1; }; } && d=$(mktemp -d /tmp/swarm-stdx.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -k "(^|[.])(FetchLocalIntoStreamsFinalAcceptedBodyAsGo)$" ./http' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*FetchLocalIntoStreamsFinalAcceptedBodyAsGo([[:space:]]|$)" "$d/log" || { echo "not ok in std/http: FetchLocalIntoStreamsFinalAcceptedBodyAsGo"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at the trial tip 84c07273c1 (what main 544 landed, before its regenerate commit) up to its first build step: exit 1, last line "missing law or test FetchLocalIntoStreamsFinalAcceptedBodyAsGo in std/http". The planner read: NOT RUN (planner SWARM-STDX ran nothing). READ at 3d0647f4ae023e75f7361076d3bae7dca8dbd910: std/http has no fetchlocalintonative.ergo; std/http/network.ergo:567 declares HTTPFetchLocalInto with no row in std/native.externs. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `std/http/network.ergo:490-570`, `std/http/origin.ergo`, `std/http/decodepath.ergo`, `std/http/query.ergo`, `runtime/v1/http/http_network.go:240-390`, and `runtime/v1/http/http_local.go:1-150`. 2. Create `std/http/fetchlocalintonative.ergo` with self-contained URL normalization, relative `Location` resolution, origin policy check, owner-scoped credential filtering, and redirect loop (do NOT call `fetchLocalBody` from `fetchlocalnative.ergo`, which lands in parallel), followed by final-hop `accepts(resp.Status)` check (`StatusRefused`), `limits.MaxBodyBytes` check, `put(resp.Body)` when non-empty and not `HEAD`/`204`/`304`, and returning `Response{Status: resp.Status, Header: resp.Header, Body: ""}`. 3. Add pure law `law FetchLocalIntoStreamsFinalAcceptedBodyAsGo(statusPick uint8, body string, redirect bool)` comparing `fetchLocalIntoBody` and accumulated `put` chunks against Go's `NewInMemoryNetwork` + `FetchInto` across redirect-with-body-to-200, refused 404, oversized body, and `SinkFailed`; add mutant `http-fetch-local-into-calls-put-on-redirect-body` in `std/http/testdata/mutants.json`. Run `ergo fmt`.

## Read first
std/http/network.ergo:490-570; std/http/origin.ergo; std/http/decodepath.ergo; std/http/query.ergo; runtime/v1/http/http_network.go:240-390; runtime/v1/http/http_local.go:1-150.

## Ask
Decide alone: internal URL helper names in fetchlocalintonative.ergo (keep independent of fetchlocalnative.ergo). Do not edit std/http/network.ergo or std/native.externs.

## From the root
Known reds at this base (main 544), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three red lines of the table of main 543, read 01:19Z 12-15; the table of 544 is running). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: std/http/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-STDX at 3d0647f4ae and screened at 84c07273c1: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
std/http/fetchlocalintonative.ergo, std/http/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo lint ./http && ../bin/ergo fmt --check ./http'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -j 2 ./http'`
3. `go test -count=1 -short -run '^(TestStdExternCallersHoldAuthority|TestStdHostProvidersHaveAuthority)$' ./internal/stage0/stdlib`
4. `go run ./scripts/mutants -check-apply std/http`
5. `m=$(mktemp /tmp/swarm-stdx-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^http-fetch-local-into-' std/http > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^http-fetch-local-into- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
6. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D/SWARM-STDX brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
