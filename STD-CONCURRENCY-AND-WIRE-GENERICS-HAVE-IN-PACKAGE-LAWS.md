Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-CONCURRENCY-AND-WIRE-GENERICS-HAVE-IN-PACKAGE-LAWS (branch ember/std-concurrency-and-wire-generics-have-in-package-laws, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
Instantiate and verify 9 of the 91 Wide uninstantiated generics (`task.OutcomeOf`, `trace.WithIncomingSpan`, `testing.AgreesConcurrentModel`, `testing.FormatHistory`, `testing.Differential`, `testing.RunShadow`, `rpc.Lost`, `rpc.Decode`, `http.ObserveRequest`) by adding drawn-input in-package `law` declarations in `std/{task,trace,testing,rpc,http}` that call only pure-Ergo paths (zero new extern calls).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E '^(law|test) OutcomeOfCapturesValueAndFailure[ ([{]' -- std/task || { echo 'missing OutcomeOfCapturesValueAndFailure in std/task'; exit 1; }; } && d=$(mktemp -d /tmp/r1-u26.XXXXXX) && t="$d/test.log" && if command -v sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./task ./trace ./testing ./rpc ./http'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./task ./trace ./testing ./rpc ./http'; fi > "$t" 2>&1 && grep -E '^ok (law |test )?([A-Za-z0-9_]+[.])*OutcomeOfCapturesValueAndFailure([[:space:]]|$)' "$t" && grep -E '^ok (law |test )?([A-Za-z0-9_]+[.])*RpcDecodeAndLostRoundTrip([[:space:]]|$)' "$t" && if command -v sh -c 'cd compiler && ../bin/ergo build -o "$1/nb2" ./nb2/cmd/nb2' sh "$d"; else GOMAXPROCS=6 nice -n 19 sh -c 'cd compiler && ../bin/ergo build -o "$1/nb2" ./nb2/cmd/nb2' sh "$d"; fi && mkdir -p "$d/m/p" && ln -s "$PWD/std" "$d/m/std" && printf 'module m\n' > "$d/m/ergo.mod" && printf 'import http\nimport rpc\nimport task\nimport testing\nimport trace\nfunc Use() int { 0 }\n' > "$d/m/p/p.ergo" && if command -v "$d/nb2" gap -v -std "$PWD/std" "$d/m" ./p; else GOMAXPROCS=6 nice -n 19 "$d/nb2" gap -v -std "$PWD/std" "$d/m" ./p; fi > "$d/gap.log" 2>&1 && ! grep -E 'uninstantiated.*(task[.]OutcomeOf|trace[.]WithIncomingSpan|testing[.](AgreesConcurrentModel|FormatHistory|Differential|RunShadow)|rpc[.](Lost|Decode)|http[.]ObserveRequest)' "$d/gap.log" && rm -rf "$d"
```
Red at the base: On bd51a4b560, `"${TMPDIR:-/tmp}"/gap506/self.log` lines 605-617 list `http.ObserveRequest`, `rpc.Decode`, `rpc.Lost`, `task.OutcomeOf`, `testing.AgreesConcurrentModel`, `testing.Differential`, `testing.FormatHistory`, `testing.RunShadow`, and `trace.WithIncomingSpan` under `Wide uninstantiated generics`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Adds no new exported function, type, package, or script — only drawn-input `law` declarations in existing `std/{task,trace,testing,rpc,http}` files using pure-Ergo in-memory providers so zero unlowered externs are pulled in.
2. Read each of the 9 generic declarations before writing its law to confirm its exact signature, capability row, and pure-Ergo test provider:
   - `std/task`: `law OutcomeOfCapturesValueAndFailure(x int, fail bool)` calling `task.OutcomeOf` on a closure returning `x` or failing with a local record type.
   - `std/trace`: `law WithIncomingSpanPropagatesContext(name string, v int)` calling `trace.WithIncomingSpan` under `trace`'s in-memory collector/recorder.
   - `std/testing`: drawn-input laws exercising `testing.FormatHistory`, `testing.AgreesConcurrentModel`, `testing.Differential`, and `testing.RunShadow` over deterministic in-memory state/operations (note: `AgreesConcurrentModel`, `Differential`, `FormatHistory`, and `RunShadow` are pure-Ergo generics in `std/testing` that do NOT depend on `testing.Script` or `exec.Running`; verify with `nb2 gap -v` that all 4 lower cleanly with zero refusals!).
   - `std/rpc`: `law RpcDecodeAndLostRoundTrip(id int, msg string)` exercising `rpc.Decode` on a wire record and `rpc.Lost`.
   - `std/http`: `law ObserveRequestRecordsSpanAndStatus(path string, code int)` exercising `http.ObserveRequest` over an in-memory handler closure (without calling `http.Serve`'s unlowered Go net listener).
3. Verify via `nb2 gap -v` that none of the 9 functions remains uninstantiated AND none of the 5 new laws introduces a lowering refusal! Run `ergo fmt` on all touched `.ergo` files and `go run ./scripts/residue` after commit.

## Read first
std/task; std/trace; std/testing; std/rpc; std/http

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so. The planner wrote its commands for the Linux box: where a line named a memory scope or a scratch folder of that box, use this host's own.

## Writable
std/task, std/trace, std/testing, std/rpc, std/http. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `if command -v sh -c 'cd std && ../bin/ergo lint ./task ./trace ./testing ./rpc ./http && ../bin/ergo fmt --check ./task ./trace ./testing ./rpc ./http'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd std && ../bin/ergo lint ./task ./trace ./testing ./rpc ./http && ../bin/ergo fmt --check ./task ./trace ./testing ./rpc ./http'; fi`
2. `if command -v sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./task ./trace ./testing ./rpc ./http'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./task ./trace ./testing ./rpc ./http'; fi`
3. `if command -v sh -c 'go run ./scripts/mutants -check-apply std/task && go run ./scripts/mutants -check-apply std/rpc'; else GOMAXPROCS=6 nice -n 19 sh -c 'go run ./scripts/mutants -check-apply std/task && go run ./scripts/mutants -check-apply std/rpc'; fi`
4. `if command -v go run ./scripts/residue; else GOMAXPROCS=6 nice -n 19 go run ./scripts/residue; fi`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Verify `nb2 gap -v` lowers every new law and all 9 instantiated generic bodies with 0 new refusals in `task`, `trace`, `testing`, `rpc`, and `http`.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
