Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-CBORPACK-CBOR-DROPS-IMPORT-GO-MATH (branch ember/examples-cborpack-cbor-drops-import-go-math, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
examples/cborpack/cbor/cbor.ergo has no `import go` line: `Float` and `FloatHeadIsFloat64` call `math.Float64bits` from `std/math` (`import math`), ledger row `cborpack-float-std-math-shift` in `examples/cborpack/testdata/mutants.json` is killed fresh by `FloatHeadIsFloat64`, and `go run ./scripts/examples cborpack` passes.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'cborpack-float-std-math-shift' -- examples/cborpack/testdata/mutants.json >/dev/null || { echo 'missing cborpack-float-std-math-shift in examples/cborpack/testdata/mutants.json'; exit 1; }; } && { ! git grep -nE '^import go ' -- examples/cborpack/cbor/ || { echo 'import go remains in examples/cborpack/cbor/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-cbor.XXXXXX) && { sh -c 'cd examples/cborpack && ../../bin/ergo test --fresh -k "(^|[.])FloatHeadIsFloat64\$" ./cbor' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?FloatHeadIsFloat64([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (a7d3a2b95b): `git grep -n '^import go ' -- examples/cborpack/cbor/` -> `examples/cborpack/cbor/cbor.ergo:20:import go math` (calling `math.Float64bits(f)` at lines 122 and 133).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read examples/cborpack/cbor/cbor.ergo:18-26 and :120-140 (`Float` and `law FloatHeadIsFloat64`). 2. Replace `import go math` at line 20 with `import math` (`std/math` already exports `Float64bits(f float64) uint64` on this base) and run `../../bin/ergo fmt ./cbor` so imports sort cleanly (`codec`, `math`, `strings`, `testing`, `utf8`). Both `math.Float64bits(f)` call sites keep their spelling. 3. Append ledger row `cborpack-float-std-math-shift` to `examples/cborpack/testdata/mutants.json` (`origin`: `"wf10 EXAMPLES-CBORPACK-CBOR-DROPS-IMPORT-GO-MATH"`, `file`: `"examples/cborpack/cbor/cbor.ergo"`, `decl`: `"Float"`, `from`: `"\tt.bigEndian(math.Float64bits(f), 8)\n"`, `to`: `"\tt.bigEndian(math.Float64bits(f)>>1, 8)\n"`, `rule`: `"FloatHeadIsFloat64: Float writes all 64 IEEE 754 bits from std math.Float64bits unshifted."`, `anchor`: `{"tests": ["examples/cborpack/cbor:law:FloatHeadIsFloat64"]}`, `killers`: `["examples/cborpack/cbor:law:FloatHeadIsFloat64"]`). 4. Run the Done line and every accept line.

## Read first
examples/cborpack/cbor/cbor.ergo:18-30, 120-145; examples/cborpack/testdata/mutants.json.

## Writable
examples/cborpack/cbor/cbor.ergo, examples/cborpack/testdata/mutants.json, examples/cborpack/ergo.laws, examples/cborpack/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd examples/cborpack && ../../bin/ergo lint ./cbor && ../../bin/ergo fmt --check ./cbor'`
2. `sh -c 'cd examples/cborpack && ../../bin/ergo test --fresh -j 2 ./...'`
3. `go run ./scripts/examples cborpack`
4. `go run ./scripts/mutants -check-apply examples/cborpack`
5. `m=$(mktemp /tmp/gf-cbor-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cborpack-float-std-math-shift$' examples/cborpack 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go interop) and GOFREE-SWARM-1210 STD-MATH-EXPORTS-THE-FLOAT-BIT-CASTS (exported specifically so callers drop `import go math`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
