Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CODE-SEMANTIC-DIFF (branch ember/code-semantic-diff, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
[START TODAY 3/3] Close the semantic-diff gap between `ergo inspect api --diff` (std/code/api.ergo:80, exported function signatures only) and `ergo inspect graph affected` (std/codegraph/codegraph.ergo, raw node reach without declaration/contract meaning): agents and the lander have no command or pure function that reports in one place what declarations changed (Added, Removed, Renamed, Moved, BodyChanged, MachineChanged), what contracts changed (fails/needs/takes/own deltas + BreaksResourceCallers + reaching call chain), and which laws are affected with their reaching dependency chain. Implement pure-Ergo `code.Diff` and `code.DiffText` in `std/code/diff.ergo`, add `Diff` to `ergo code diff BASE [HEAD] [--json]`, and prove against a seeded edit-script reference model.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
GOMAXPROCS=6 sh -c 'cd std && ../bin/ergo test --fresh -k "^(DiffOfSameIsEmpty|RenameIsOneRow|RowChangeHasAChain|AffectedLawsMatchGraphReach)$" ./code' 2>&1 | awk '/^ok law .*DiffOfSameIsEmpty/{a=1} /^ok law .*RenameIsOneRow/{b=1} /^ok law .*RowChangeHasAChain/{c=1} /^ok law .*AffectedLawsMatchGraphReach/{d=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && d && !f)}'
```
Red at the base: READ at main daea13194: std/code/code.ergo:152-172 (Reader has Describe, Symbols, Symbol, References, Calls, Api, Reach, MachineOf; no Diff) and cmd/ergo/code.go (ergo code --help has no diff subcommand). RAN done_cmd at daea13194: exit 1 ('no test or law matches --filter "^(DiffOfSameIsEmpty|RenameIsOneRow|RowChangeHasAChain|AffectedLawsMatchGraphReach)$" in ./code').. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Extend code.Decl with Digest and Shape (blanking own identifier name for rename/move pairing, populated from the declaration token digest that graph rows already compute, defaulting cleanly when empty) and create std/code/diff.ergo defining SemanticDiff{Declarations []DeclChange, Contracts []ContractDiff, LawsAffected []AffectedLaw, WorkCompared int} (closed union DeclChange = Added | Removed | Renamed | Moved | BodyChanged | MachineChanged). 2. Compute Declarations by handle join + Shape match on unmatched Added/Removed pairs (so a pure rename produces one Renamed and zero Added+Removed), Contracts by diffing fails/needs/takes/own with one witness call chain per added capability/failure from Needs/Fails/Calls, and LawsAffected by traversing Call/Uses/LawOf edges from changed declarations to every law declaration in new. 3. Expose `ergo code diff BASE [HEAD] [--json]` in cmd/ergo/code.go (reading BASE from a git revision via GitTreeFS as `ergo inspect graph affected BASE` does, or a folder path, and HEAD defaulting to DIR). 4. Prove laws DiffOfSameIsEmpty (including comment/whitespace perturbations), RenameIsOneRow, RowChangeHasAChain, and AffectedLawsMatchGraphReach over seeded edits on code.Generated(seed), with counted work guard WorkCompared <= declarations in packages whose revision digest moved. 5. Kill mutants code-diff-rename-as-add-remove, code-diff-empty-row-chain, code-diff-misses-transitive-law, and code-diff-drops-resource-break in std/code/testdata/mutants.json.

## Read first
std/code/code.ergo:1-195; std/code/api.ergo:1-140; std/code/reach.ergo:1-120; std/code/generate.ergo:1-130; std/codegraph/codegraph.ergo:1-160; cmd/ergo/code.go:1-220; cmd/ergo/graph.go:1-150.

## Writable
std/code/diff.ergo, std/code/code.ergo, std/code/generate.ergo, std/code/testdata/mutants.json, cmd/ergo/code.go, cmd/ergo/code_test.go, docs/spec/code.md, internal/stage0front/stdsnap/std.snap, internal/stage0front/stdsnap_gen.go, internal/linked. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `GOMAXPROCS=6 sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./code && ../bin/ergo lint ./code && ../bin/ergo fmt --check ./code'`
2. `GOMAXPROCS=6 go test -count=1 -timeout 20m -run '^TestCode' ./cmd/ergo`
3. `GOMAXPROCS=6 go run ./scripts/residue`
4. `m=$(mktemp /tmp/code-diff-mut.XXXXXX) && GOMAXPROCS=6 go run ./scripts/mutants -fresh -workers 2 -run '^code-diff-' std/code 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): serves native: pure-Ergo semantic diff in std/code shared by CLI, lander, and MCP (NORTH_STAR.md Agent Interpretability & Pillar 4 Laws); laws are authority.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
