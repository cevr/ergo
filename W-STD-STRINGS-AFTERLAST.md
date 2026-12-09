Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# W-STD-STRINGS-AFTERLAST (branch ember/w-std-strings-afterlast, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
`std/strings` exports `AfterLast(s string, sep string) string` (returning the substring after the last occurrence of `sep`, or `s` when `sep` is absent) with co-located law `AfterLastAgreesWithLastIndex`, and the duplicate last-segment helpers `defaultAlias` (`compiler/graphrows/workspace.ergo`), `baseName` (`compiler/check/diag/test_only.ergo` and `compiler/testexec/discover.ergo`), and `baseIdent` (`compiler/testexec/discover.ergo`) are replaced by calls to `strings.AfterLast`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -nE '^func AfterLast(\[|\()' -- std/strings >/dev/null || { echo 'missing AfterLast in std/strings'; exit 1; }; } && ! git grep -nE '^func (defaultAlias|baseIdent)\(' -- compiler std modules ':!compiler/nb2/testdata' && ./bin/ergo test std:strings
```
Red at the base: RAN `git grep -nE '^func AfterLast(\[|\()' -- std/strings` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`std/strings` has no `AfterLast`, while `compiler/graphrows/workspace.ergo`, `compiler/check/diag/test_only.ergo`, and `compiler/testexec/discover.ergo` each define private last-segment copies).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `std/strings/strings.ergo` (`Cut`, `LastIndex`, `TrimPrefix` neighbours) and add `func AfterLast(s string, sep string) string` (when `sep == ""` or `LastIndex(s, sep) < 0`, return `s`; else `s[idx+sep.Len():s.Len()]`) with co-located law `AfterLastAgreesWithLastIndex(s string, sep string)` (checking `sep` absent -> `AfterLast(s, sep) == s`, `sep != ""` present -> `Contains(AfterLast(s, sep), sep) == false` and `s` ends with `sep + AfterLast(s, sep)`). 2. Replace `defaultAlias` (`compiler/graphrows/workspace.ergo`), `baseName` (`compiler/check/diag/test_only.ergo` and `compiler/testexec/discover.ergo`), and `baseIdent` (`compiler/testexec/discover.ergo`) with `strings.AfterLast` (check `compiler/check/inc/inc.ergo` `lastSegment`: replace only if behavior is identical on all inputs including trailing `/`). 3. Regenerate `internal/stage0front/stdsnap` if `go test -run TestStdSnapshot ./internal/stage0front` requires it (`go generate ./internal/stage0front/...`), update any shifted mutant anchors in `compiler/check/diag/testdata/mutants.json` and `compiler/testexec/testdata/mutants.json`, and add `strings-afterlast-*` mutant rows in `std/strings/testdata/mutants.json`. 4. Format with `bin/ergo fmt`, run done_cmd and accept_cmds.

## Read first
std/strings/strings.ergo:1-180; compiler/graphrows/workspace.ergo:435-455; compiler/check/diag/test_only.ergo:60-80; compiler/testexec/discover.ergo:345-375.

## From the root
Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. std is a bump: regenerate the std snapshot as the method says and commit it with the change. Replace a duplicate helper only where its behaviour is the same on the empty separator and on a string without the separator (say, per call site, which case you checked); a helper that differs stays and is named in the hand-back.

## Writable
std/strings, std/ergo.laws, std/ergo.cases, internal/stage0front/stdsnap/std.snap, internal/stage0front/stdsnap_gen.go, compiler/graphrows, compiler/check/diag/test_only.ergo, compiler/check/diag/testdata/mutants.json, compiler/testexec/discover.ergo, compiler/testexec/testdata/mutants.json, compiler/check/inc, duplicate-func.ratchet, docs/spec/stdlib.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./strings && ../bin/ergo fmt --check ./strings'`
2. `sh -c 'cd compiler && ../bin/ergo lint ./graphrows && ../bin/ergo lint ./check/diag && ../bin/ergo lint ./testexec && ../bin/ergo test --fresh -j 2 ./graphrows ./check/diag ./testexec'`
3. `go run ./scripts/mutants -check-apply std/strings`
4. `m=$(mktemp /tmp/eb-strmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^strings-afterlast-' std/strings 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves NORTH_STAR.md line 82 (Simplicity: a small regular language with deep libraries rather than repeated private helpers) and AGENTS.md line 22.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
