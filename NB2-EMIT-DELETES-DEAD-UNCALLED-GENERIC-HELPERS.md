Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-EMIT-DELETES-DEAD-UNCALLED-GENERIC-HELPERS (branch ember/nb2-emit-deletes-dead-uncalled-generic-helpers, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
Remove 3 of the 91 Wide uninstantiated generics (`compiler/nb2/emit.EmitGlobalAddr`, `compiler/nb2/emit.EmitRcOp`, `compiler/nb2/emit.callRt`) by deleting those three dead zero-caller generic helpers (and their sole-use dead types `RcOp` and `rtArg`) from `compiler/nb2/emit/{globals,rc,seq}.ergo`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
! git grep -nE 'func (EmitGlobalAddr|EmitRcOp|callRt)\[' compiler/nb2/emit && ! git grep -nE 'type (RcOp|rtArg)\b' compiler/nb2/emit && if command -v sh -c 'cd compiler && ../bin/ergo check ./nb2/... ./cmd/...'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd compiler && ../bin/ergo check ./nb2/... ./cmd/...'; fi && if command -v sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/emit'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/emit'; fi
```
Red at the base: On bd51a4b560, `git grep -nE 'func (EmitGlobalAddr|EmitRcOp|callRt)\[' compiler/nb2/emit` finds `globals.ergo:116`, `rc.ergo:772`, and `seq.ergo:12` with zero call sites anywhere in the repository, and `"${TMPDIR:-/tmp}"/gap506/self.log` lines 599-601 report all three under `Wide uninstantiated generics`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Adds no exported name, package, or script; pure dead-code deletion under the 2026-12-11 rule ('a wrapper nothing calls is not a caller').
2. Delete `EmitGlobalAddr[E objfmt.Emitter]` (`compiler/nb2/emit/globals.ergo:115-120`), `type RcOp` (`compiler/nb2/emit/rc.ergo:5-7`) and `EmitRcOp[E objfmt.Emitter]` (`compiler/nb2/emit/rc.ergo:771-783`, superseded by `emitRc` right below it at line 786; update comment at line 801 if it mentions `RcOp`), and `type rtArg` + `callRt[E objfmt.Emitter]` (`compiler/nb2/emit/seq.ergo:6-31`, superseded by `callC`).
3. Verify `go run ./scripts/mutants -check-apply compiler/nb2/emit` passes cleanly (none of the three dead functions has a mutant row), run `ergo fmt` on the three touched files, and run `go run ./scripts/residue` after commit.

## Read first
compiler/nb2/emit/globals.ergo; compiler/nb2/emit/rc.ergo; compiler/nb2/emit/seq.ergo

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so. The planner wrote its commands for the Linux box: where a line named a memory scope or a scratch folder of that box, use this host's own.

## Writable
compiler/nb2/emit/globals.ergo, compiler/nb2/emit/rc.ergo, compiler/nb2/emit/seq.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `if command -v sh -c 'cd compiler && ../bin/ergo lint ./nb2/emit && ../bin/ergo fmt --check ./nb2/emit'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd compiler && ../bin/ergo lint ./nb2/emit && ../bin/ergo fmt --check ./nb2/emit'; fi`
2. `if command -v sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/emit'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/emit'; fi`
3. `if command -v go run ./scripts/mutants -check-apply compiler/nb2/emit; else GOMAXPROCS=6 nice -n 19 go run ./scripts/mutants -check-apply compiler/nb2/emit; fi`
4. `if command -v go run ./scripts/residue; else GOMAXPROCS=6 nice -n 19 go run ./scripts/residue; fi`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Verify `ergo check ./nb2/... ./cmd/...`, `ergo lint ./nb2/emit`, `ergo test --fresh ./nb2/emit`, and `mutants -check-apply compiler/nb2/emit` all pass with zero references left.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
