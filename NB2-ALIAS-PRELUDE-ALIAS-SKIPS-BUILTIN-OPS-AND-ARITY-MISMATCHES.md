Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-ALIAS-PRELUDE-ALIAS-SKIPS-BUILTIN-OPS-AND-ARITY-MISMATCHES (branch ember/nb2-alias-prelude-alias-skips-builtin-ops-and-arity-mismatches, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
`preludeAliasFn` (`compiler/nb2/fromcheck/alias.ergo:12-39`) scans `pd.K.Fns` for `syntax.NameText(p, f.Name) == target` and immediately returns `-1` if `found >= 0` (`lines 32-34`), without excluding `builtin.ergo` receiver operations (`strings.HasSuffix(pd.K.Files[f.File].Name, "builtin.ergo")`) or prelude methods with a different parameter count (`store.OperandsOf(pd.S, f.Sig).Len() != store.OperandsOf(d.S, d.K.Fns[fi].Sig).Len()`). When `prelude` holds both a plain function `target` and a `builtin.ergo` receiver operation or different-arity method of the same name, `IsPreludeAlias` returns `false`, causing package scoring and lowering to treat the unchecked alias body as a real function instead of the prelude's. After this unit: `preludeAliasFn` ignores `builtin.ergo` declarations and mismatched signature operand counts (falling back to unique arity-matched non-builtin function), `law AliasOfAPreludeFunctionSkipsBuiltinOpsAndArityMismatches` passes on `interp.Run`, and mutant `fromcheck-alias-rejects-builtin-homonym` is killed.

Class: compiler/nb2/fromcheck alias-detection gap (compiler/nb2/fromcheck/alias.ergo:28-38): preludeAliasFn returns -1 when prelude also has a builtin.ergo op or different-arity method of the same name

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) AliasOfAPreludeFunctionSkipsBuiltinOpsAndArityMismatches([([:space:]\{]|\$)" -- compiler/nb2/fromcheck || { echo "missing law or test AliasOfAPreludeFunctionSkipsBuiltinOpsAndArityMismatches in compiler/nb2/fromcheck"; exit 1; }; } && d=$(mktemp -d /tmp/swarmgap-u34.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(AliasOfAPreludeFunctionSkipsBuiltinOpsAndArityMismatches)\$" ./nb2/fromcheck' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*AliasOfAPreludeFunctionSkipsBuiltinOpsAndArityMismatches([[:space:]]|\$)" "$d/log" || { cat "$d/log" | cut -c1-220; echo "not ok in compiler/nb2/fromcheck: AliasOfAPreludeFunctionSkipsBuiltinOpsAndArityMismatches"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root. The planner read: NOT RUN (planner ran nothing). READ at a9335ea3d1: `compiler/nb2/fromcheck/alias.ergo:29-37` matches every `KFuncDecl` in `pd.K.Fns` with `NameText == target` regardless of `builtin.ergo` file or signature arity, returning `-1` whenever `found >= 0`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/nb2/fromcheck/alias.ergo:1-51` and `compiler/nb2/fromcheck/alias_test.ergo:1-52`. 2. In `preludeAliasFn` (`compiler/nb2/fromcheck/alias.ergo:27-39`), read `wantOps = store.OperandsOf(d.S, d.K.Fns[fi].Sig).Len()`; when scanning `for j, f in pd.K.Fns`, skip `strings.HasSuffix(pd.K.Files[f.File].Name, "builtin.ergo")` (when `f.File >= 0 && f.File < pd.K.Files.Len()`) and skip functions where `store.OperandsOf(pd.S, f.Sig).Len() != wantOps`, returning `found` when uniquely matched (and `-1` if 0 or >1 non-builtin functions of the same arity match). 3. Add `law AliasOfAPreludeFunctionSkipsBuiltinOpsAndArityMismatches(n int)` in `compiler/nb2/fromcheck/alias_test.ergo` mounting `/std/builtin.ergo` (with a 2-parameter receiver operation `func Twice(xs []int, k int) int`) and `/std/prelude.ergo` (with `func Twice(n int) int { n * 2 }` and a 2-arg method `func Twice(b Box, k int) int`), asserting `IsPreludeAlias(&pb, at, fi)` is `true` for `tm.Twice` and `Program(p, "m", "Main", []nativert.Row{})` evaluates `tm.Twice(x)` to `2*x` on `interp.Run`. 4. Add mutant `fromcheck-alias-rejects-builtin-homonym` in `compiler/nb2/fromcheck/testdata/mutants.json` killed by `compiler/nb2/fromcheck:law:AliasOfAPreludeFunctionSkipsBuiltinOpsAndArityMismatches`. 5. Run `ergo fmt` and every accept line.

## Read first
compiler/nb2/fromcheck/alias.ergo:1-51; compiler/nb2/fromcheck/alias_test.ergo:1-52.

## Ask
Decide alone. Ask the root before writing outside writable_paths.

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/fromcheck/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-GAP (Carbon, 2026-12-14) and was NOT screened by the root: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/fromcheck/alias.ergo, compiler/nb2/fromcheck/alias_test.ergo, compiler/nb2/fromcheck/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/fromcheck'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/fromcheck`
4. `m=$(mktemp /tmp/swarmgap-mut-u34.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fromcheck-alias-rejects-' compiler/nb2/fromcheck > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^fromcheck-alias-rejects- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D SWARM-GAP brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
