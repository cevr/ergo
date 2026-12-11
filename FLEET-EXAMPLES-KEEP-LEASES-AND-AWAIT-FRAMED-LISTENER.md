Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# FLEET-EXAMPLES-KEEP-LEASES-AND-AWAIT-FRAMED-LISTENER (branch ember/fleet-examples-keep-leases-and-await-framed-listener, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
`examples/fleet` cases `route` and `remote-call-framed` (and all sibling cases of `examples/fleet`) pass reliably under host I/O load without self-fencing (`exit 3` / `transport: EOF`) and without publishing or printing `ready` before `callNode`'s HTTP or framed TCP server is actively accepting requests.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -q 'TTL: 1500ms' -- examples/fleet/cmd/fleet/main.ergo || { echo 'fleetConfig still uses 1500ms TTL'; exit 1; }; } && { ! git grep -q 'IdleTimeout: *5s' -- examples/fleet/cmd/fleet/route.ergo modules/fleet/route/forward.ergo || { echo '5s IdleTimeout still present'; exit 1; }; } && t=$(mktemp /tmp/fleet-ex-done.XXXXXX) && { sh -c 'cd examples/fleet && ../../bin/ergo verify cases' > "$t" 2>&1; cat "$t" | cut -c1-200; ! grep -q -E '(FAIL|failed)' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; }
```
Red at the base: READ & MEASURED in /workspaces/.work/ergo/plan-h (bd51a4b560) and `known-reds.md` (`examples-fleet` 2026-12-10T23:39Z): (1) `examples/fleet/cmd/fleet/main.ergo:76-78` sets `fleetConfig = owner.Config{TTL: 1500ms, Skew: 300ms}` (`renewEvery = 500ms`), whereas `poolNodeConfig` right below it (`main.ergo:83-91`) documents that three nodes contending on the file store's kernel lock (two `fsync`s per write) exceed a 1500ms TTL under load and uses `{TTL: 6s, Skew: 1s}`; under load 35-52, a `route` or `remote-call-framed` node misses renewal and self-fences with `os.Exit{Code: 3}`, dropping in-flight `c3-a` (`transport: EOF`) or exiting right after `b2: ready`; (2) `examples/fleet/cmd/fleet/route.ergo:34` and `modules/fleet/route/forward.ergo:262` set `IdleTimeout: 5s` while `std/http` clients pool keep-alive sockets for 90s, racing idle close on reused `POST`s under slow scheduling; (3) `examples/fleet/cmd/fleet/call.ergo:84-99` runs `route.Publish` and `io.Stdout.Write("ready ...")` BEFORE `task.Go() { ... tcp.Serve / http.Serve }` has entered its accept loop.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `examples/fleet/cmd/fleet/main.ergo:70-95`, `examples/fleet/cmd/fleet/route.ergo:20-65`, `examples/fleet/cmd/fleet/call.ergo:65-145`, and `modules/fleet/route/forward.ergo:250-285`. 2. In `examples/fleet/cmd/fleet/main.ergo:76-78`, raise `fleetConfig` to `{TTL: 6s, Skew: 1s}` (matching `poolNodeConfig` at `:91` for multi-node file-store contention; double-check `examples/fleet/testdata/cases/*/case.txt` so any case testing lease expiry after a node stop either passes its own short flag or waits past TTL+Skew — check every case in `examples/fleet/testdata/cases/`! If an expiry case expects < 6s wall wait, check its timeout in `testdata/cases/*/case.txt` before picking 4s vs 6s, and verify `ergo verify cases` runs every case green!). 3. In `examples/fleet/cmd/fleet/route.ergo:34` and `modules/fleet/route/forward.ergo:262`, raise `IdleTimeout` from `5s` to `60s` so server keep-alive closure never races client reuse across loaded rounds (re-anchor any touched row in `modules/fleet/testdata/mutants.json`). 4. In `examples/fleet/cmd/fleet/call.ergo:80-115` (and `route.ergo:30-50` if `routeNode` publishes before `http.Serve`), start the `server = task.Go() { ... }` task FIRST, verify the local listener accepts a self-probe (`http.Get` on `/ready` for HTTP; a local `net.Network.Dial(addr)` or probe frame for `--framed`), and ONLY THEN call `route.Publish` and write `ready <addr>\n` to `io.Stdout`. Run `ergo fmt` on every touched `.ergo` file.

## Read first
examples/fleet/cmd/fleet/main.ergo:70-100, examples/fleet/cmd/fleet/route.ergo:1-85, examples/fleet/cmd/fleet/call.ergo:55-150, modules/fleet/route/forward.ergo:245-290, examples/fleet/testdata/cases/route/case.txt, examples/fleet/testdata/cases/remote-call-framed/case.txt

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so.

## Writable
examples/fleet/cmd/fleet/main.ergo, examples/fleet/cmd/fleet/route.ergo, examples/fleet/cmd/fleet/call.ergo, modules/fleet/route/forward.ergo, modules/fleet/testdata/mutants.json, examples/fleet/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/fleet && ../../bin/ergo lint ./route && ../../bin/ergo fmt --check ./route'`
2. `sh -c 'cd examples/fleet && ../../bin/ergo lint ./cmd/fleet && ../../bin/ergo fmt --check ./cmd/fleet'`
3. `sh -c 'cd modules/fleet && ../../bin/ergo test --fresh -j 2 ./route'`
4. `sh -c 'cd examples/fleet && ../../bin/ergo verify cases'`
5. `go run ./scripts/mutants -check-apply modules/fleet`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Every case in `examples/fleet` (`ergo verify cases`, including any failover/adoption case that waits out `TTL + Skew`) passes cleanly; `callNode` starts `server` and probes listener readiness before `route.Publish` and `ready`; `ergo fmt --check` and `mutants -check-apply modules/fleet` exit 0.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
