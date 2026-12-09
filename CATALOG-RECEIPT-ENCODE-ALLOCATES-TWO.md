Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CATALOG-RECEIPT-ENCODE-ALLOCATES-TWO (branch ember/catalog-receipt-encode-allocates-two, base ff8fcbfd842d1c2c7d458f4f3d047897da963a36 = origin wf10/lower-value-prop-forked-live-slice (main 499 + the property that refutes an in-place returned appender))

## Why
Fix the red `examples/catalog` `receipt` case (`7 allocations per encode`, want `2`, broken since `44d93d01dc` / `3deeada9aa` wrapped `appendInt64`/`appendUint64` behind `type Base`) without touching frozen `internal/stage0/**`: spell `AppendInt` and `AppendUint` in `std/strconv/strconv.ergo:103,109` with `let mut out = out0; out = appendInt64(out, n, int(base)); out` (identical to `appendText` in `std/strconv/ftoa.ergo:161-165`), so Stage 0's existing `V5` `ownedParams` (`values.go:1752`) emits `AppendIntOwned`/`AppendUintOwned` while copying on shared callers and adding 0 RC ops on `nb2`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
(t=$(mktemp /tmp/u3-done.XXXXXX) && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /tmp/ergo-u3-bin ./cmd/ergo && ERGO_CACHE=/tmp/u3-cache ERGO_TEST_CLI=/tmp/ergo-u3-bin go run ./scripts/examples catalog >"$t" 2>&1; r=$?; tail -n 12 "$t"; grep -E '^ok catalog/receipt' "$t" && ! grep -E '^FAIL ' "$t"; rc=$?; rm -f "$t" /tmp/ergo-u3-bin; [ "$r" -eq 0 ] && [ "$rc" -eq 0 ])
```
Red at the base: `examples/catalog` case `receipt` fails on main 499 with `+xml  420 bytes, 7 allocations per encode, 8 per decode (2 products)` against `2 allocations per encode` because `out` in `AppendInt` is not taken into a `let mut`, so `valueSource` clips `out` (`slices.Clip(out)`) on every integer field.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In `std/strconv/strconv.ergo:103,109`, keep the exact signatures `func AppendInt(out0 []byte, n int64, base Base) []byte` and `func AppendUint(out0 []byte, n uint64, base Base) []byte` (`type Base` refinement preserved) and rewrite their bodies to `let mut out = out0; out = appendInt64(out, n, int(base)); out` and `let mut out = out0; out = appendUint64(out, n, int(base)); out`, matching `appendText` (`ftoa.ergo:161-165`). 2. Add a law `AppendDoesNotClobberSharedPrefix(n int64, m int64)` in `std/strconv/strconv.ergo` binding a spare-capacity `base` (`MakeSlice[byte](16).Append(byte('x'))`), calling `let a = AppendInt(base, n, 10)` and `let b = AppendInt(base, m, 10)`, and asserting `strings.FromBytes(a) == "x"+FormatInt(n, 10) && strings.FromBytes(b) == "x"+FormatInt(m, 10) && strings.FromBytes(base) == "x"`. 3. Run `./bin/ergo fmt std/strconv/strconv.ergo`, rebuild a scratch `ergo` binary to verify `examples/catalog` passes `ok catalog/receipt`, and add mutant rows in `std/strconv/testdata/mutants.json` / `examples/catalog/testdata/mutants.json`.

## Read first
std/strconv/strconv.ergo:95-135; std/strconv/ftoa.ergo:158-168; std/xml/text.ergo:131-148; internal/stage0/lower/values.go:1690-1765,3655-3670; examples/catalog/cases/receipt/expected.out.

## From the root
A red on main. The planner measured the smallest road: about six lines in std/strconv/strconv.ergo (its option (a), like appendText in std/strconv/ftoa.ergo:161-165), nothing under internal/stage0. Do NOT make a returned appender write in place in the lowering: the property TestValueRuleForkedLiveSliceRefutesInPlaceReturn at your base refutes that, and it must stay green (run it: go test -count=1 -run "^TestValueRule" ./internal/stage0/lower).

## Writable
std/strconv/strconv.ergo, std/strconv/testdata/mutants.json, examples/catalog/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `./bin/ergo test --fresh ./std/strconv`
2. `go test -count=1 -short -timeout 30m -run 'TestStdGoShareOnlyFalls|TestStdSnapshotIsCurrent|TestStdLawLedger' ./internal/stage0/stdlib`
3. `go run ./scripts/mutants -check-apply std/strconv examples/catalog`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Zero additions to frozen Stage 0; keeps `strconv.Base` refinement guarantee; measured +0 `rc_ops` / `dups` on `nb2rccost std/strconv`.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
