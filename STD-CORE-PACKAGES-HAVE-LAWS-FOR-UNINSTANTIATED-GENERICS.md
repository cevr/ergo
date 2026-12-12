Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-CORE-PACKAGES-HAVE-LAWS-FOR-UNINSTANTIATED-GENERICS (branch ember/std-core-packages-have-laws-for-uninstantiated-generics, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
Instantiate and verify 11 of the 91 Wide uninstantiated generics (`option.Map`, `option.Fold`, `strings.FieldsFunc`, `strings.TrimFunc`, `dense.Slots`, `slices.IndexFunc`, `maps.Using`, `rand.Choice`, `flag.ParseRoot`, `flag.RootUsage`, `config.LoadSecret`) by replacing `import go strings` in `strings.FieldsFunc` and `strings.TrimFunc` (`std/strings/strings.ergo:51,55`) with pure-Ergo rune loops (so instantiating them adds zero lowering refusals!) and adding drawn-input in-package `law` declarations in `std/{option,strings,dense,slices,maps,rand,flag,config}`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E '^(law|test) OptionMapAndFoldAgree[ ([{]' -- std/option || { echo 'missing OptionMapAndFoldAgree in std/option'; exit 1; }; } && ! git grep -n 'strings[.]FieldsFunc(\|strings[.]TrimFunc(' std/strings/strings.ergo && d=$(mktemp -d /tmp/r1-u25.XXXXXX) && t="$d/test.log" && if command -v sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./option ./strings ./dense ./slices ./maps ./rand ./flag ./config'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./option ./strings ./dense ./slices ./maps ./rand ./flag ./config'; fi > "$t" 2>&1 && grep -E '^ok (law |test )?([A-Za-z0-9_]+[.])*OptionMapAndFoldAgree([[:space:]]|$)' "$t" && grep -E '^ok (law |test )?([A-Za-z0-9_]+[.])*FieldsFuncAndTrimFuncAgree([[:space:]]|$)' "$t" && if command -v sh -c 'cd compiler && ../bin/ergo build -o "$1/nb2" ./nb2/cmd/nb2' sh "$d"; else GOMAXPROCS=6 nice -n 19 sh -c 'cd compiler && ../bin/ergo build -o "$1/nb2" ./nb2/cmd/nb2' sh "$d"; fi && mkdir -p "$d/m/p" && ln -s "$PWD/std" "$d/m/std" && printf 'module m\n' > "$d/m/ergo.mod" && printf 'import config\nimport dense\nimport flag\nimport maps\nimport option\nimport rand\nimport slices\nimport strings\nfunc Use() int { option.None[int].Or(0) }\n' > "$d/m/p/p.ergo" && if command -v "$d/nb2" gap -v -std "$PWD/std" "$d/m" ./p; else GOMAXPROCS=6 nice -n 19 "$d/nb2" gap -v -std "$PWD/std" "$d/m" ./p; fi > "$d/gap.log" 2>&1 && ! grep -E 'uninstantiated.*(option[.](Map|Fold)|strings[.](FieldsFunc|TrimFunc)|dense[.]Slots|slices[.]IndexFunc|maps[.]Using|rand[.]Choice|flag[.](ParseRoot|RootUsage)|config[.]LoadSecret)' "$d/gap.log" && ! grep -q 'import go: call to go package' "$d/gap.log" && rm -rf "$d"
```
Red at the base: On bd51a4b560, `"${TMPDIR:-/tmp}"/gap506/self.log` lines 591-616 list `config.LoadSecret`, `dense.Slots`, `flag.ParseRoot`, `flag.RootUsage`, `maps.Using`, `option.Fold`, `option.Map`, `rand.Choice`, `slices.IndexFunc`, `strings.FieldsFunc`, and `strings.TrimFunc` under `Wide uninstantiated generics`, and `std/strings/strings.ergo:51,55` still delegate `FieldsFunc` and `TrimFunc` to `import go strings` (which `fromcheck` refuses with `import go: call to go package` as soon as instantiated!).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Adds no new exported function, type, package, or script — only pure-Ergo bodies for existing `strings.FieldsFunc` and `strings.TrimFunc` (`std/strings/strings.ergo:51,55`) and drawn-input `law` declarations in existing `std` packages.
2. In `std/strings/strings.ergo:51-56`, replace the `import go strings` calls in `FieldsFunc[R](s string, sep func(r rune) bool needs R) []string needs R` and `TrimFunc[R](s string, cut func(r rune) bool needs R) string needs R` with pure-Ergo rune iteration (`for i, r in s { ... }`, computing each rune's byte width via `utf8` / next iteration index so invalid UTF-8 bytes yield `U+FFFD` of width 1, matching Go's `strings.FieldsFunc` and `strings.TrimFunc` and the doc comment on lines 47-50!). Keep `import go strings` in `std/strings/strings.ergo` only if other non-generic functions in that file still reference it; if still used there, leave those untouched.
3. Add drawn-input `law` declarations (every drawn parameter used meaningfully in assertions!) in each of the 8 packages so `score.ergo` Phase 1A lowers the law and queues concrete instantiations of all 11 generic functions:
   - `std/option`: `law OptionMapAndFoldAgree(x int, y int)` exercising `option.Map` and `option.Fold` on `Some{x}` and `None`.
   - `std/strings`: `law FieldsFuncAndTrimFuncAgree(a string, b string)` exercising `strings.FieldsFunc` and `strings.TrimFunc` (including multi-byte UTF-8 and all-separator inputs), plus mutant rows `strings-fieldsfunc-trailing-run` and `strings-trimfunc-all-cut` in `std/strings/testdata/mutants.json` killed by `strings:FieldsFuncAndTrimFuncAgree`.
   - `std/dense`: `law SlotsRoundTripsPackedIDs(n int)` exercising `dense.Slots`.
   - `std/slices`: `law IndexFuncFindsFirstMatch(xs []int, target int)` exercising `slices.IndexFunc`.
   - `std/maps`: `law UsingCustomEqAndHashFindsKey(a string, v int)` exercising `maps.Using`.
   - `std/rand`: `law ChoiceDrawsElementOfSlice(seed uint64, a int, b int, c int)` exercising `rand.Choice`.
   - `std/flag`: `law ParseRootAndUsageAgree(arg string)` exercising `flag.ParseRoot` and `flag.RootUsage`.
   - `std/config`: `law LoadSecretRedactsValue(raw string)` exercising `config.LoadSecret`.
4. Verify `nb2 gap -v` on a scratch module importing all 8 packages shows zero lowering refusals and none of the 11 functions uninstantiated. Run `ergo fmt` on all touched `.ergo` files and `go run ./scripts/residue` after commit.

## Read first
std/strings/strings.ergo; std/option/option.ergo; std/dense/dense.ergo; std/slices/slices.ergo; std/maps/maps.ergo; std/rand/source.ergo; std/flag/flag.ergo; std/config/config.ergo

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so. The planner wrote its commands for the Linux box: where a line named a memory scope or a scratch folder of that box, use this host's own.

## Writable
std/option, std/strings, std/dense, std/slices, std/maps, std/rand, std/flag, std/config. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `if command -v sh -c 'cd std && ../bin/ergo lint ./option ./strings ./dense ./slices ./maps ./rand ./flag ./config && ../bin/ergo fmt --check ./option ./strings ./dense ./slices ./maps ./rand ./flag ./config'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd std && ../bin/ergo lint ./option ./strings ./dense ./slices ./maps ./rand ./flag ./config && ../bin/ergo fmt --check ./option ./strings ./dense ./slices ./maps ./rand ./flag ./config'; fi`
2. `if command -v sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./option ./strings ./dense ./slices ./maps ./rand ./flag ./config'; else GOMAXPROCS=6 nice -n 19 sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./option ./strings ./dense ./slices ./maps ./rand ./flag ./config'; fi`
3. `if command -v go run ./scripts/mutants -check-apply std/strings; else GOMAXPROCS=6 nice -n 19 go run ./scripts/mutants -check-apply std/strings; fi`
4. `m=$(mktemp /tmp/r1-mut.XXXXXX) && if command -v go run ./scripts/mutants -fresh -workers 2 -run '^strings-(fieldsfunc|trimfunc)-' std/strings; else GOMAXPROCS=6 nice -n 19 go run ./scripts/mutants -fresh -workers 2 -run '^strings-(fieldsfunc|trimfunc)-' std/strings; fi 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `if command -v go run ./scripts/residue; else GOMAXPROCS=6 nice -n 19 go run ./scripts/residue; fi`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Verify `strings.FieldsFunc` and `strings.TrimFunc` no longer call `import go strings` (preventing a new lowering refusal!) and every new `law` draws and uses its inputs and passes `ergo lint` and `ergo test`.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
