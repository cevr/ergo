Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-ORPHAN-ROOTS-LIST-RENDER-ATLAS-CACHE-AND-GROUPPLAN (branch ember/lint-orphan-roots-list-render-atlas-cache-and-groupplan, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Root `ergo.lint.json` lists the public library entry roots added in Landing 502 without binary wrappers — `github.com/cevr/ergo/modules/render/dsp`, `github.com/cevr/ergo/modules/render/mesh3d`, `github.com/cevr/ergo/modules/render/mp4`, `github.com/cevr/ergo/modules/render/path2d`, `github.com/cevr/ergo/modules/render/rig` (alongside existing `modules/render/api/surfaces`), `github.com/cevr/ergo/modules/atlas/cache`, and `compiler/check/groupplan` — under `rules.orphan-package.options.roots` (matching L184's prescription 'delete the package, or name it as a root'), clearing those 7 unratcheted `orphan-package` ceiling breaches.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'github.com/cevr/ergo/modules/render/path2d' -- ergo.lint.json >/dev/null || { echo 'missing modules/render/path2d root in ergo.lint.json'; exit 1; }; } && { git grep -F 'github.com/cevr/ergo/modules/atlas/cache' -- ergo.lint.json >/dev/null || { echo 'missing modules/atlas/cache root in ergo.lint.json'; exit 1; }; } && { git grep -F 'github.com/cevr/ergo/compiler/groupplan' -- ergo.lint.json >/dev/null || { echo 'missing compiler/groupplan root in ergo.lint.json'; exit 1; }; }
```
Red at the base: RAN & READ at base a7d3a2b95b: `ergo.lint.json` lists only `github.com/cevr/ergo/std/...` and `github.com/cevr/ergo/modules/render/api/surfaces`, leaving the 5 `modules/render` wave-1 library packages, `modules/atlas/cache`, and `compiler/check/groupplan` unratcheted under `orphan-package` (`known-reds.md` 2026-12-10T13:24:52Z).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `ergo.lint.json`, `compiler/lint/orphan.ergo:117-148, 330-380` (`matchesAnyRoot`, `unitPkgPath` — verify the exact package path string `unitPkgPath` produces for `compiler/check/groupplan`, i.e., `"compiler/check/groupplan"`, and for `modules/render/*` and `modules/atlas/cache`, i.e., `"github.com/cevr/ergo/modules/render/dsp"`, etc.). 2. Add the 7 package paths (`"compiler/check/groupplan"`, `"github.com/cevr/ergo/modules/atlas/cache"`, `"github.com/cevr/ergo/modules/render/dsp"`, `"github.com/cevr/ergo/modules/render/mesh3d"`, `"github.com/cevr/ergo/modules/render/mp4"`, `"github.com/cevr/ergo/modules/render/path2d"`, `"github.com/cevr/ergo/modules/render/rig"`) to `rules["orphan-package"].options.roots` in `ergo.lint.json` (do NOT touch `orphan-package.ratchet`, which is shrink-only, and do NOT add `compiler/hygiene` or `compiler/nb2/judge`, which get real CLI entries!). 3. Verify `bin/ergo lint --config ergo.lint.json --rules orphan-package` reports 0 findings on `./modules/render/...`, `./modules/atlas/cache`, and `compiler/check/groupplan`. 4. Run Done and every accept line.

## Read first
ergo.lint.json; compiler/lint/orphan.ergo:117-148, 330-380; modules/render/ergo.mod; modules/atlas/ergo.mod; compiler/ergo.mod.

## Writable
ergo.lint.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'out=$(mktemp /tmp/orphan-roots.XXXXXX.out) && (cd compiler && ../bin/ergo run ./cmd/ergo -- lint --lint-config ../ergo.lint.json --strict ../modules/render/... >"$out" 2>&1) && ! grep -E "orphan-package|L184" "$out"; rc=$?; rm -f "$out"; exit $rc'`
2. `sh -c 'out=$(mktemp /tmp/orphan-roots2.XXXXXX.out) && (cd compiler && ../bin/ergo run ./cmd/ergo -- lint --lint-config ../ergo.lint.json --strict ../modules/atlas/cache >"$out" 2>&1) && ! grep -E "orphan-package|L184" "$out"; rc=$?; rm -f "$out"; exit $rc'`
3. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:93 (Contract guardrails) and known-reds.md:104 (orphan-package 93 > 85 unratcheted sites on Landing 503).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
