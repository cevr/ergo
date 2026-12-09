Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# W-MUTANTS-SHARED-COMMANDS-ONE-TABLE (branch ember/w-mutants-shared-commands-one-table, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
`scripts/mutants` loads shared command definitions from `scripts/mutants/commands.json` (merged with any package-local `commands` map, forbidding duplicate definitions of a shared command name), `internal/residue/ledger.go` enforces that no `*/testdata/mutants.json` redefines a shared command name, and all per-ledger copies of `nb2agree`, `nb2asserts`, `residue`, and `nb2agree-prebuilt` are removed from individual ledgers.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -s scripts/mutants/commands.json || { echo 'missing scripts/mutants/commands.json'; exit 1; }; } && t=$(mktemp /tmp/eb-mutcmd.XXXXXX) && { jq -es '[.[] | (.commands // {}) | keys[] | select(. == "nb2agree" or . == "nb2asserts" or . == "residue" or . == "nb2agree-prebuilt")] | length == 0' $(git ls-files '*testdata/mutants.json') >/dev/null && go test -count=1 -v -timeout 30m -run '^TestSharedCommandsResolve$' ./scripts/mutants 2>&1 | tee "$t" && grep -E '^--- PASS: TestSharedCommandsResolve ' "$t"; rc=$?; rm -f "$t"; exit $rc; }
```
Red at the base: RAN `test -s scripts/mutants/commands.json` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`scripts/mutants/commands.json` does not exist; `nb2agree`, `nb2asserts`, `residue`, and `nb2agree-prebuilt` are duplicated across multiple `testdata/mutants.json` files).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/mutants/ledger.go` (or wherever `commands` map in `mutants.json` is parsed and `cmd:<name>` killers are resolved) and `internal/residue/ledger.go` (which validates `cmd:<name>` references across ledgers). 2. Inspect every `"commands"` block across `git grep -n '"commands"' -- '*testdata/mutants.json'`, reconcile the newest canonical command line for `nb2agree`, `nb2asserts`, `residue`, and `nb2agree-prebuilt` into `scripts/mutants/commands.json`, and delete those four keys (and empty `"commands": {}` objects) from the individual ledgers in `writable_paths`. 3. Update `scripts/mutants` and `internal/residue/ledger.go` to load `scripts/mutants/commands.json` from the repository root and fail if a package ledger redeclares any key present in `scripts/mutants/commands.json`. 4. Add `TestSharedCommandsResolve` in `scripts/mutants` and `mutants-shared-cmd-*` row(s) in `scripts/mutants/testdata/mutants.json`. 5. Run gofmt, `-check-apply` on touched ledgers, done_cmd, and accept_cmds.

## Read first
scripts/mutants/main.go:1-140; internal/residue/ledger.go:1-180; compiler/nb2/emit/testdata/mutants.json:1-20.

## From the root
Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Another accepted head (not on main yet) changes how the mutants tool locates a row's anchor (scripts/mutants locate code): keep your edit to the command table and its readers; touch no locate or apply code.

## Writable
scripts/mutants, internal/residue/ledger.go, internal/residue/ledger_killers_test.go, internal/residue/testdata/mutants.json, compiler/nativert/testdata/mutants.json, compiler/nb2/fromcheck/testdata/mutants.json, compiler/nb2/emit/testdata/mutants.json, compiler/nb2/interp/testdata/mutants.json, compiler/nb2/rc/testdata/mutants.json, compiler/nb2/mir/testdata/mutants.json, compiler/objfmt/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./scripts/mutants/... ./internal/residue/...`
2. `go test -count=1 -timeout 30m ./scripts/mutants ./internal/residue`
3. `go run ./scripts/mutants -check-apply scripts/mutants`
4. `m=$(mktemp /tmp/eb-mutcmdm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^mutants-shared-cmd-' scripts/mutants 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves NORTH_STAR.md line 73 (Consistency: one authoritative table, zero stale copies) and AGENTS.md line 22.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
