Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# GIT-SOURCE-GITREPO-CALLS-PROVIDERS-WITHOUT-INNER-WITH (branch ember/git-source-gitrepo-calls-providers-without-inner-with, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
modules/git/revisions exports `MergeBasesOn` and `IsAncestorOn` taking an explicit `[D CommitDAG] d D` value (or `MergeBases`/`IsAncestor` over `s.dag` without `with context`), and `modules/git/refs` (or `wref`) exports `UpdateRefOn` taking explicit object-store, fs, and lock providers, so `modules/git/source/gitrepo/history.ergo` (:11, :36) and `refs.ergo` (:50) hold zero `with context` blocks and `bin/ergo lint --rules with-at-entry ./source/gitrepo` reports 0 findings.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -E '\bwith[[:space:]]+context\b' -- modules/git/source/gitrepo/history.ergo modules/git/source/gitrepo/refs.ergo >/dev/null || { echo 'with context still in modules/git/source/gitrepo/{history,refs}.ergo'; exit 1; }; } && sh -c 'cfg=$(mktemp /tmp/git-wae.XXXXXX.json) && out=$(mktemp /tmp/git-wae.XXXXXX.out) && printf "{\"version\":1,\"rules\":{\"with-at-entry\":{\"severity\":\"error\"}}}\n" >"$cfg" && (cd modules/git && ../../bin/ergo lint --lint-config "$cfg" ./source/gitrepo >"$out" 2>&1 || true) && ! grep -E "^source/gitrepo/.*L112:" "$out"; rc=$?; rm -f "$cfg" "$out"; [ "$rc" -eq 0 ] && cd modules/git && ../../bin/ergo test --fresh ./source/gitrepo'
```
Red at the base: RAN & READ at base a7d3a2b95b: `modules/git/source/gitrepo/history.ergo:11,36` and `refs.ergo:50` contain three non-test `with context` expressions absent from `with-at-entry.ratchet`, accounting for 3 of the 6 excess `with-at-entry` sites (`119 > 113`) in `known-reds.md` 2026-12-10T13:24:52Z.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/git/source/gitrepo/history.ergo:1-47, modules/git/source/gitrepo/refs.ergo:1-75 (check which package `wref` imports at the top of `refs.ergo`), modules/git/revisions/dag.ergo:320-470, and `modules/git/testdata/mutants.json` (so any refactored lines keep existing mutant rows applying cleanly!). 2. In `modules/git/revisions/dag.ergo`, extract generic value-parameterized helpers `IsAncestorOn[D CommitDAG](dag D, ancestor oid.OID, descendant oid.OID) bool fails NotFound | NotACommit | StoreError` and `MergeBasesOn[D CommitDAG](dag D, a oid.OID, b oid.OID) []oid.OID fails NotFound | NotACommit | StoreError` calling `dag.Commit(id)` directly (having `IsAncestor` and `MergeBases` delegate to them via `CommitDAG` so existing callers and mutant rows stay intact). 3. In `modules/git/refs` (where `wref.UpdateRef` lives — read `refs.ergo:1-15` to locate `wref`'s file under `modules/git/refs`), add `UpdateRefOn` taking explicit `[O pack.ObjectStore, F fs.Files, W fs.Writes, L locks.LockOps]` provider arguments (with `UpdateRef` delegating or sharing the body so existing mutant rows in `modules/git/testdata/mutants.json` still apply once). 4. Update `modules/git/source/gitrepo/history.ergo:11,36` and `refs.ergo:50` to call `revisions.MergeBasesOn(s.dag, ...)`, `revisions.IsAncestorOn(s.dag, ...)`, and `wref.UpdateRefOn(s.objects, s.host, s.host, s.lockOps, ...)` with zero `with context`. 5. Format with `bin/ergo fmt`, check `scripts/mutants -check-apply modules/git` (if any moved line touched a mutant row in `modules/git/testdata/mutants.json`, update its `decl`/`from`/`to` and run that row fresh!), and run Done and all accept lines.

## Read first
modules/git/source/gitrepo/history.ergo:1-48; modules/git/source/gitrepo/refs.ergo:1-75; modules/git/revisions/dag.ergo:320-470; modules/git/testdata/mutants.json.

## Writable
modules/git/revisions/dag.ergo, modules/git/refs, modules/git/source/gitrepo/history.ergo, modules/git/source/gitrepo/refs.ergo, modules/git/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cfg=$(mktemp /tmp/git-wae.XXXXXX.json) && out=$(mktemp /tmp/git-wae.XXXXXX.out) && printf "{\"version\":1,\"rules\":{\"with-at-entry\":{\"severity\":\"error\"}}}\n" >"$cfg" && cd modules/git && ../../bin/ergo fmt --check ./revisions && ../../bin/ergo fmt --check ./source/gitrepo && (../../bin/ergo lint --lint-config "$cfg" ./source/gitrepo >"$out" 2>&1 || true) && ! grep -E "^source/gitrepo/.*L112:" "$out"; rc=$?; rm -f "$cfg" "$out"; exit $rc'`
2. `sh -c 'cd modules/git && ../../bin/ergo test --fresh ./revisions ./refs ./source/gitrepo'`
3. `go run ./scripts/mutants -check-apply modules/git`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:26 (Lexically bound with context providers at entry) and known-reds.md:104 (with-at-entry 119 > 113: modules/git/source/gitrepo x3).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
