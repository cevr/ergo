Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-PREFER-OPTION-COMBINATOR (branch ember/lint-prefer-option-combinator, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`compiler/lint/option_combinator.ergo` implements `prefer-option-combinator` (`L188`, `Strict`, `SafeFix: true`), detecting 2-arm `match` expressions over `option.Option[T]` (`Some` and `None` in either order) and offering a safe fix to `<subj>.IsSome()` / `!<subj>.IsSome()` for boolean literal arms and `<subj>.GetOr(<fallback>)` ONLY when `Some` returns its bound payload `v` unchanged and `None` is a single pure, non-call, non-jumping expression (never rewriting when `None` contains a call, `try`, `return`, `break`, `continue`, or `die`, because `GetOr` evaluates its argument eagerly!). Held by `law PreferOptionCombinatorFixPreservesValueAndSkipsEffects` and mutant row `lint-option-combinator-rewrites-eager-call`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f compiler/lint/option_combinator.ergo || { echo 'missing compiler/lint/option_combinator.ergo'; exit 1; }; } && { git grep -F 'lint-option-combinator-rewrites-eager-call' -- compiler/lint/testdata/mutants.json >/dev/null || { echo 'missing lint-option-combinator-rewrites-eager-call in compiler/lint/testdata/mutants.json'; exit 1; }; } && sh -c 'cd compiler && ../bin/ergo test --fresh --filter "^(PreferOptionCombinatorFixPreservesValueAndSkipsEffects|RegistryBuiltinsAndPresetsAreConsistent)$" ./lint'
```
Red at the base: RAN & READ at base a7d3a2b95b: `compiler/lint/option_combinator.ergo` does not exist and `prefer-option-combinator` (`L188`) is absent from `compiler/lint/registry.ergo`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/lint/registry.ergo:140-275`, `compiler/lint/run.ergo:30-186, 585-608` (`ApplyFixes`), and an existing autofix rule in `compiler/lint/` (e.g. `compact-catch` or `case-commas` or `one-field-key`) to match exact `Finding`/`Fix` construction and parenthesization of `<subject>`. 2. Create `compiler/lint/option_combinator.ergo` checking 2-arm `match` nodes whose arms cover `Some`/`option.Some` and `None`/`option.None` (in either order, with no guard and no third arm): (a) if one arm is `true` and the other is `false`, emit `prefer-option-combinator` (`L188`) with safe `Fix` `<subj>.IsSome()` (when `Some -> true, None -> false`) or `!<subj>.IsSome()` (when `Some -> false, None -> true`), parenthesizing `<subj>` if it is a binary/unary/try/catch/match expression; (b) if `Some{Value: v}` / `Some{v}` / `Some as s` evaluates solely to `v` / `s.Value` and `None` is a single pure non-call value expression (literal, identifier, field projection on an identifier, or empty slice/record literal — strictly NO `KCallExpr`, `KTryExpr`, `KCatchExpr`, `KReturnStmt`, `KBranchStmt`, or `KDieStmt`), emit `prefer-option-combinator` (`L188`) with safe `Fix` `<subj>.GetOr(<noneExpr>)`. 3. Register `prefer-option-combinator` (`Code: "L188"`, `Strict`, `Instead: "use opt.IsSome() or opt.GetOr(default) instead of a two-arm match over Some and None"`) in `compiler/lint/registry.ergo` and wire it in `compiler/lint/run.ergo` (`runFileRules` + `ruleHasRunner`). 4. Prove `law PreferOptionCombinatorFixPreservesValueAndSkipsEffects` in `compiler/lint/option_combinator.ergo` verifying that `ApplyFixes` produces valid, parseable Ergo text with identical boolean/fallback semantics across drawn literals/identifiers and emits **zero** findings when `None` contains `f()`, `try f()`, or `return`, plus mutant row `lint-option-combinator-rewrites-eager-call` in `compiler/lint/testdata/mutants.json`.

## Read first
compiler/lint/registry.ergo:140-275; compiler/lint/run.ergo:30-186, 585-608.

## From the root
Shares files with: LINT-LEDGER-ROWS-REANCHOR-OFF-GO-KILLERS (Ember Batch 21: compiler/lint/testdata/mutants.json via merge=ergo-mutants); LINT-NPATH-NESTING-AND-TRAVERSAL-DEPTH (L185..L187), LINT-POLLING-SLEEP-IN-LOOP (L189), LINT-STRINGLY-ERROR-BRANCH (L190) (compiler/lint/registry.ergo:175-240, compiler/lint/run.ergo:30-186, compiler/lint/testdata/mutants.json). Keep to your ranges; move and reformat nothing.

## Writable
compiler/lint/option_combinator.ergo, compiler/lint/registry.ergo, compiler/lint/run.ergo, compiler/lint/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./lint && ../bin/ergo fmt --check ./lint'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./lint'`
3. `go run ./scripts/mutants -check-apply compiler/lint`
4. `m=$(mktemp /tmp/lint-optcomb-acc.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^lint-option-combinator-' compiler/lint 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:107 (Semantic correctness / zero eager-evaluation bug on rewrite) and LINT-QUALITY-1209/notes.md ('LINT-PREFER-OPTION-COMBINATOR').

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
