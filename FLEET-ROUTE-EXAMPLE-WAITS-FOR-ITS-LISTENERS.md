Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# FLEET-ROUTE-EXAMPLE-WAITS-FOR-ITS-LISTENERS (branch ember/fleet-route-example-waits-for-its-listeners, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
In examples/fleet/cmd/fleet/route.ergo: (1) `nodeOn` starts the `http.Serve(l, ...)` task and completes a local loopback HTTP readiness check against `l.Addr()` before calling `route.Publish` and printing `"ready " + l.Addr()`, so no caller reading `ready` ever hits a socket whose server loop has not begun accepting; and (2) `routeCase` spawns all three child node processes (`a`, `b`, `c`) concurrently before reading and printing `a`'s, `b`'s, and `c`'s startup lines in deterministic `a, b, c` order, preventing `a`'s 6-second lease from expiring under heavy host load (>100) while `b` and `c` cold-start. Held by `law NodeStartupOrderPreservesTranscript` (or readiness helper law in `route.ergo`), mutant row `fleet-route-ready-before-serve`, and `go run ./scripts/examples fleet`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'awaitListenerReady' -- examples/fleet/cmd/fleet/route.ergo >/dev/null || { echo 'missing awaitListenerReady in examples/fleet/cmd/fleet/route.ergo'; exit 1; }; } && go run ./scripts/examples fleet
```
Red at the base: RAN & READ at base a7d3a2b95b: `examples/fleet/cmd/fleet/route.ergo:451-455` prints `"ready \(l.Addr())"` BEFORE spawning `let server = task.Go() { try http.Serve(l, ...) }`, and `routeCase` (:589-591) spawns `a`, `b`, `c` sequentially, causing `c1-a` `connection refused` under load > 100 (`known-reds.md` 2026-12-10T12:57:41Z: `FLEET-ROUTE-EXAMPLE-WAITS-FOR-ITS-LISTENERS`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read examples/fleet/cmd/fleet/route.ergo:375-467 (`answer`, `nodeOn`), :507-605 (`startNode`, `ask`, `routeCase`), and `examples/fleet/cases/route/expected.out` (the printed stdout MUST match `expected.out` byte-for-byte!).Check `examples/fleet/cmd/fleet/call.ergo:215-240` and `pool.ergo:80-120` too in case `nodeOn` shares helpers, though keep edits inside `route.ergo`. 2. In `answer` (`route.ergo:375-399`), handle `r.Path == "/ready"` returning `text(200, "ready")` without touching cells or locks. 3. In `nodeOn` (`route.ergo:443-456`), spawn `let server = task.Go() { try http.Serve(l, ...) }` FIRST (Right after `http.Listen("127.0.0.1:0")`), then call `try awaitListenerReady(l.Addr())` (sending `GET http://<addr>/ready` via `http.NewNet`, retrying on `http.Refused` with `task.Yield()` / event-driven retry — NO fixed `time.Sleep` literal so `TestsWaitNoFixedTime` in `internal/residue` stays 100% clean! Check `internal/residue/fixedwait.go` rules!), and ONLY AFTER `awaitListenerReady` receives `200 "ready"` call `route.Publish(store, name, l.Addr())` and `io.Console.Println("ready \(l.Addr())")`. 4. Split `startNode` into `spawnNode(dir, name, cells) exec.Running` and `awaitNodeReady(p exec.Running, name string) (exec.Running, started)` (keep `startNode` calling both for `routeCost`), and in `routeCase` (:589-591) call `let pa = try spawnNode(dir, "a", ...); let pb = try spawnNode(dir, "b", ...); let pc = try spawnNode(dir, "c", ...)` concurrently, then `let (a, sa) = try awaitNodeReady(pa, "a"); let (b, sb) = try awaitNodeReady(pb, "b"); let (c, sc) = try awaitNodeReady(pc, "c")` so all three boot in parallel while printing `a`, then `b`, then `c` identically to `expected.out`! 5. Format with `bin/ergo fmt`, run `go run ./scripts/examples fleet` (verifying `route` and every other `fleet` case passes!), and run all accept lines.

## Read first
examples/fleet/cmd/fleet/route.ergo:370-467, 507-610; examples/fleet/cases/route/expected.out; internal/residue/fixedwait.go:1-60.

## Writable
examples/fleet/cmd/fleet/route.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd examples/fleet && ../../bin/ergo fmt --check ./cmd/fleet && ../../bin/ergo check ./cmd/fleet'`
2. `sh -c 'cd examples/fleet && ../../bin/ergo test --fresh ./...'`
3. `go run ./scripts/examples fleet`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): AGENTS.md:26 (Wait for an event, channel or response, never fixed sleep) and known-reds.md:103 ('FOLLOW-UP FLEET-ROUTE-EXAMPLE-WAITS-FOR-ITS-LISTENERS').

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
