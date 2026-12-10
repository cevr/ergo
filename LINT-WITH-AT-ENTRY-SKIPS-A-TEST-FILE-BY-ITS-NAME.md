Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-WITH-AT-ENTRY-SKIPS-A-TEST-FILE-BY-ITS-NAME (branch ember/lint-with-at-entry-skips-a-test-file-by-its-name, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge, the Landing 503 integration head)

## Why
compiler/lint's with-at-entry (L112) says "bind it in the binary's package (cmd/NAME), or in a test file for the tests", but CheckWithAtEntry (compiler/lint/rules_semantic.ergo:1789) skips a file only when FileIndex.TestFile is set, and that flag is a CONTENT test (checkLawTestFile, index.ergo:648: a top-level test or law declaration, or a file of unexported contexts and helpers). A file named *_test.ergo that holds an exported operation type with member laws and the provider that enters `with context { ... }` for them is therefore still reported, although the build without tests never reads it (lawtestdecl.ergo:8-14 states that definition, and CheckLawNamesTestDecl and orphan.ergo:48 already read the name). After this unit CheckWithAtEntry also skips a file whose Rel ends in "_test.ergo"; a file that is neither (by name or by content) is reported exactly as before.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'lint-sem-with-at-entry-test-file-by-name' -- compiler/lint/testdata/mutants.json >/dev/null || { echo 'missing lint-sem-with-at-entry-test-file-by-name in compiler/lint/testdata/mutants.json'; exit 1; }; } && d=$(mktemp -d /tmp/lint-wae.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh --filter "^(WithAtEntrySkipsATestFileByItsName)$" ./lint' > "$d/log" 2>&1; rc=$?; grep -E '^(ok|FAIL|PASS) ' "$d/log" | cut -c1-200; grep -q -E '^PASS \([1-9][0-9]* tests?\)' "$d/log"; ok=$?; rm -rf "$d"; [ $rc -eq 0 ] && [ $ok -eq 0 ]; }
```
Red at the base: at the base a7d3a2b95b the ledger row lint-sem-with-at-entry-test-file-by-name does not exist (the Done exits 1 on its first clause), and the unit's test, written first, fails at the base with one L112 finding for the _test.ergo fixture. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/lint/rules_semantic.ergo:1743-1810 (CheckWithAtEntry; the skip is at 1789), compiler/lint/index.ergo:173-188 (IsBinaryFile) and 660-700 (checkLawTestFile), compiler/lint/lawtestdecl.ergo:8-45 (the name-based reading), and the existing with-at-entry tests in compiler/lint/semantic_rules_test.ergo (the rows lint-sem-with-at-entry-binary-skip and lint-sem-with-at-entry-with-call in the ledger name them). 2. FIRST the test WithAtEntrySkipsATestFileByItsName in semantic_rules_test.ergo, in the manner of its neighbours: one package with the same source text twice, once as p/a_test.ergo and once as p/b.ergo: an exported operation type with a member law and an exported provider whose function enters a with of a context that picks an implementation; expect exactly one L112 finding, at b.ergo. Run it at the base: it fails (two findings). 3. The fix at 1789: also skip when the file's Rel ends in "_test.ergo". 4. The ledger row lint-sem-with-at-entry-test-file-by-name: the mutant removes that clause; its killer is the test; run it fresh. 5. bin/ergo fmt; go run ./scripts/linked after the last source commit, committed on its own; the Done; every accept line.

## Read first
compiler/lint/rules_semantic.ergo:1743-1810; compiler/lint/index.ergo:173-188, 660-700; compiler/lint/lawtestdecl.ergo:8-45; compiler/lint/semantic_rules_test.ergo (the with-at-entry tests)

## From the root
CLASS 1, AHEAD of everything queued on the Mac: SQLMAP-SQLITE-HARNESS-PROVIDERS-MOVE-TO-TEST-FILES (in flight there) found this and its Done cannot go green without it. Small: one clause, one test, one row. The Done reads "PASS (N tests)" with N at least 1: a filter that matches nothing prints "PASS (0 tests)" and is red.

## Writable
compiler/lint/rules_semantic.ergo, compiler/lint/semantic_rules_test.ergo, compiler/lint/testdata/mutants.json, compiler/ergo.cases, internal/linked/. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./lint && ../bin/ergo fmt --check ./lint'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./lint'`
3. `go run ./scripts/mutants -check-apply compiler/lint`
4. `m=$(mktemp /tmp/lint-wae-mut.XXXXXX); go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^lint-sem-with-at-entry-test-file-by-name$' compiler/lint 2>&1 | tee "$m"; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; r=$?; rm -f "$m"; [ $r = 0 ]`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): AGENTS.md "Tests": a concrete row is allowed as the smallest repro of a fixed bug: the bug is "L112 reports a with inside a *_test.ergo file whose laws are members of an operation type" (found by SQLMAP-SQLITE-HARNESS-PROVIDERS-MOVE-TO-TEST-FILES, 2026-12-10).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
