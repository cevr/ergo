Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-BATCH-PATH-SKIPS-THE-TMPDIR-RULE (branch ember/examples-batch-path-skips-the-tmpdir-rule, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
In `scripts/examples/main.go`, `testModule` gives its batch `ergo test <module>/...` run a fresh private `TMPDIR` under `r.scratch` (matching `testTarget` at `main.go:1444-1463`) and treats a non-empty `TMPDIR` after a passing batch run as not passed so `testProgram` falls back to `testTarget` and reports the leaking package.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
t=$(mktemp /tmp/eb-extmp.XXXXXX) && { { grep -F 'TestBatchModuleFallsBackOnNonEmptyTmpdir' scripts/examples/main_test.go >/dev/null || { echo 'missing TestBatchModuleFallsBackOnNonEmptyTmpdir in scripts/examples/main_test.go'; exit 1; }; } && go test -count=1 -v -timeout 30m -run '^TestBatchModuleFallsBackOnNonEmptyTmpdir$' ./scripts/examples 2>&1 | tee "$t" && grep -E '^--- PASS: TestBatchModuleFallsBackOnNonEmptyTmpdir ' "$t" && rm -f "$t"; }
```
Red at the base: READ scripts/examples/main.go:1283-1465 at 838e044cd658a111277519302921092f33144d8d: `testTarget` (`main.go:1446-1463`) creates a private `TMPDIR` and fails when `os.ReadDir(tmp)` is non-empty (`ergo test left %s in its TMPDIR`), whereas `testModule` (`main.go:1300-1400`) passes no `TMPDIR` of its own and checks nothing when the batch succeeds.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/examples/main.go:1280-1470` (`testProgram`, `testModule`, and `testTarget`'s TMPDIR setup/check at `:1446-1463`) and `scripts/examples/main_test.go`. 2. Extract or share the private-TMPDIR helper between `testModule` and `testTarget`: in `testModule`, allocate a fresh temp directory under `r.scratch`, pass ``TMPDIR=<dir>`` to the batch `ergo test` command, and after a zero-exit batch run inspect `os.ReadDir(tmp)` (removing `tmp` afterwards when clean): if `len(entries) > 0`, return `false` from `testModule` (do NOT record `ok ... (in one run)` legs) so `testProgram` immediately falls back to per-package `testTarget`, which re-runs and pinpoints the exact package that left files in `TMPDIR`. 3. Add `TestBatchModuleFallsBackOnNonEmptyTmpdir` in `scripts/examples/main_test.go` using a fake `ergo` binary/script (following neighbouring `main_test.go` runner tests) whose batch `test ./...` writes a stray file into `$TMPDIR` and whose per-package `test` writes a stray file only for package `b`, asserting `a` passes and `b` fails with the `left ... in its TMPDIR` message. 4. Add mutant row `examples-batch-tmpdir-unchecked` in `scripts/examples/testdata/mutants.json` killed by `scripts/examples:TestBatchModuleFallsBackOnNonEmptyTmpdir`. 5. Run gofmt, done_cmd, and accept_cmds (note: `TestDomainDocQuotesResolve` in `scripts/examples` is an unrelated red on main fixed by `DOMAIN-DOC-QUOTE-SCENE`).

## Read first
scripts/examples/main.go:1280-1470; scripts/examples/main_test.go:1-180; scripts/examples/testdata/mutants.json:450-475.

## Writable
scripts/examples/main.go, scripts/examples/main_test.go, scripts/examples/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./scripts/examples/...`
2. `t=$(mktemp /tmp/eb-extmpa.XXXXXX) && go test -count=1 -v -timeout 30m -run '^TestBatchModuleFallsBackOnNonEmptyTmpdir$' ./scripts/examples 2>&1 | tee "$t" && grep -E '^--- PASS: TestBatchModuleFallsBackOnNonEmptyTmpdir ' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply scripts/examples`
4. `m=$(mktemp /tmp/eb-extmpm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^examples-batch-tmpdir-' scripts/examples 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md line 22 (mutant-backed tool invariant) and NORTH_STAR.md line 79 (Guarantees: `docs/spec/rows.md` Test's ambient holds uniformly across batch and single-package test runners).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
