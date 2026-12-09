Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# DROP-UNCALLED-DUMPS-WASMDEBUG-AND-FMTFIX (branch ember/drop-uncalled-dumps-wasmdebug-and-fmtfix, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Delete the 6 uncalled compiler and script leaves confirmed by Point 13 (`compiler/cmd/hashdump` 154 LOC, `compiler/cmd/parsedump` 69 LOC, `compiler/cmd/scandump` 70 LOC, `compiler/objfmt/wasmdebug` 144 LOC, `scripts/fmtfix` 163 LOC, `scripts/npmwork.sh` 8 LOC = 608 lines with 0 test, gate, script, or product callers), and prune their entries from `compiler/README.md`, `compiler/syntax/dump/parse.ergo`'s doc comment, and `duplicate-func.ratchet`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
(for p in compiler/cmd/hashdump compiler/cmd/parsedump compiler/cmd/scandump compiler/objfmt/wasmdebug scripts/fmtfix scripts/npmwork.sh; do [ ! -e "$p" ] || { echo "still present: $p"; exit 1; }; done)
```
Red at the base: All 6 zero-caller leaves still sit in the tree, adding 4 orphan compiler packages and 6 entries to `duplicate-func.ratchet`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. `git rm -r` `compiler/cmd/hashdump`, `compiler/cmd/parsedump`, `compiler/cmd/scandump`, `compiler/objfmt/wasmdebug`, `scripts/fmtfix`, and `scripts/npmwork.sh`. 2. Update `compiler/README.md:26` and `compiler/syntax/dump/parse.ergo:4` so comments do not name deleted `cmd/parsedump` or `cmd/scandump`, and remove `hashdump`, `parsedump`, and `scandump` entries from `duplicate-func.ratchet`. 3. Run `go run ./scripts/residue` to verify `SpecItemsCited` and `LedgerEditsApplyOnce` pass.

## Read first
compiler/README.md:20-35; compiler/syntax/dump/parse.ergo:1-15; duplicate-func.ratchet:115-130.

## From the root
The plan placed this after the deletion of compiler/lower, compiler/ir and compiler/fold, which is NOT on your base. Before you delete each path, grep the whole repository for an importer or a caller of it (Ergo imports, Go tests that build it, scripts, docs that name the command): if one is left that is outside your writable paths, do not delete that path; hand back the rest with the exact Left list and the grep line that held you.

## Writable
compiler/cmd/hashdump, compiler/cmd/parsedump, compiler/cmd/scandump, compiler/objfmt/wasmdebug, compiler/README.md, compiler/syntax/dump/parse.ergo, scripts/fmtfix, scripts/npmwork.sh, duplicate-func.ratchet. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ERGO_CACHE=/tmp/u21-acc ../bin/ergo check ./syntax/dump ./objfmt'`
2. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Pure dead-code deletion agreed in Point 13 (Maintenance 4 & 5); shrinks orphan-package and duplicate-func ratchets.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
