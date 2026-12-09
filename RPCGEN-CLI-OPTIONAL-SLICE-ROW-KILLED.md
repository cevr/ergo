Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RPCGEN-CLI-OPTIONAL-SLICE-ROW-KILLED (branch ember/rpcgen-cli-optional-slice-row-killed, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Row `cli-optional-slice-as-repeated` in `internal/rpcgen/testdata/mutants.json:259` (mutating `g.optionalJSONFlag(c, om, name+"-json", path, acc)` to `g.leaf(c, om.elem, name, path, acc)` in `internal/cligen/cligen.go:614`) is killed on a fresh mutant run of `internal/rpcgen`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
m=$(mktemp /tmp/eb-rpcmut.XXXXXX) && { { grep -F 'TestCliOptionalEmptySliceDistinguishedFromAbsent' internal/rpcgen/cli_test.go >/dev/null || { echo 'missing TestCliOptionalEmptySliceDistinguishedFromAbsent in internal/rpcgen/cli_test.go'; exit 1; }; } && go run ./scripts/mutants -fresh -workers 2 -run '^cli-optional-slice-as-repeated$' internal/rpcgen 2>&1 | tee "$m" && grep -E '^mutants: 1 judged: 1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: READ internal/rpcgen/cli_test.go:50-64,354-388,510-515 and internal/rpcgen/testdata/mutants.json:259 at 838e044cd658a111277519302921092f33144d8d (confirming known-reds.md:353): `TestCliArgsRoundTrip` runs only seeds 1..3 where `json.Optional[[]T]` has a 1/36 draw chance per random field and `Present([]T{})` has a 1/216 chance, while the deterministic `Flat` and `Mixed` records only pin `json.Optional[string]` and `json.Optional[bool]`, never exercising `json.Present[[]string]{Value: []string{}}` vs `json.Absent`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/cligen/cligen.go:605-635, internal/rpcgen/cli_test.go:373-420 and :735-810 (see how `TestCliMixedFieldFlags` checks generated CLI source in-process via `stage0front.CheckDir` + `eval` without a slow Go binary build!), and internal/rpcgen/testdata/mutants.json:259. 2. Add a `json.Optional[[]string]` field (e.g. `Tags`) to `c.records[1]`/`c.records[3]` in `cli_test.go` AND write an in-process check-time evaluated property/test `TestCliOptionalEmptySliceDistinguishedFromAbsent` (following `TestCliMixedFieldFlags` at `cli_test.go:735-805`) proving that `Print` -> `Parse` round-trips both `json.Absent` and `json.Present[[]string]{Value: []string{}}` to distinct values (a repeated flag given 0 times collapses `Present([])` into `Absent` or `[]`, failing the round-trip). 3. Update `cli-optional-slice-as-repeated` in `internal/rpcgen/testdata/mutants.json:259` so `anchor.tests` and `killers` include `internal/rpcgen:TestCliOptionalEmptySliceDistinguishedFromAbsent`. 4. Run gofmt, done_cmd, and accept_cmds.

## Read first
internal/cligen/cligen.go:605-635; internal/rpcgen/cli_test.go:50-110,350-420,735-810; internal/rpcgen/testdata/mutants.json:255-263.

## Writable
internal/rpcgen/cli_test.go, internal/rpcgen/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/rpcgen/... ./internal/cligen/...`
2. `t=$(mktemp /tmp/eb-rpct.XXXXXX) && go test -count=1 -short -v -timeout 30m ./internal/rpcgen 2>&1 | tee "$t" && grep -E '^--- PASS: TestCliOptionalEmptySliceDistinguishedFromAbsent ' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply internal/rpcgen`
4. `m=$(mktemp /tmp/eb-rpcm2.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cli-optional-slice-as-repeated$' internal/rpcgen 2>&1 | tee "$m" && grep -E '^mutants: 1 judged: 1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md lines 22-25 (in-process killer for every mutant row; law/property over generated CLI codec) and NORTH_STAR.md line 79 (Guarantees first: lossless round-trip of optional vs empty slice).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
