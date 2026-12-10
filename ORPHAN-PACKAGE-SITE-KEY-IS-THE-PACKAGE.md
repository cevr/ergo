Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ORPHAN-PACKAGE-SITE-KEY-IS-THE-PACKAGE (branch ember/orphan-package-site-key-is-the-package, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
In compiler/cmd/ergo/lint_cmd.ergo, canonicalSiteKey keys `orphan-package` findings on `.ergo` files by their workspace-relative package directory (`lint.CleanSlashPath(filepath.Dir(relFile))`, or `"."` at root) while keeping `ergo.mod` / `<module>/ergo.mod` keys for module-without-binary findings, and `orphan-package.ratchet` lists sorted unique package keys (`site compiler/nb2/cmd/nb2run`, `site compiler/nb2/laws`, `site modules/board`, etc.) with zero `.ergo` suffixes, so adding a new file (`exit.ergo`, `ambient.ergo`) to an already-ratcheted package never creates a false unratcheted site. Held by `law OrphanPackageRatchetKeyIsThePackage` and mutant row `cmd-ergo-orphan-site-key-uses-file`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'cmd-ergo-orphan-site-key-uses-file' -- compiler/cmd/ergo/testdata/mutants.json >/dev/null || { echo 'missing cmd-ergo-orphan-site-key-uses-file in compiler/cmd/ergo/testdata/mutants.json'; exit 1; }; } && { ! git grep -E '^site .*\.ergo$' -- orphan-package.ratchet >/dev/null || { echo 'file-keyed .ergo site still in orphan-package.ratchet'; exit 1; }; } && sh -c 'cd compiler && ../bin/ergo test --fresh --run "^OrphanPackageRatchetKeyIsThePackage$" ./cmd/ergo'
```
Red at the base: RAN & READ at base a7d3a2b95b: `compiler/cmd/ergo/lint_cmd.ergo:1242-1249` returns `relFile` for `orphan-package`, and `orphan-package.ratchet` holds 76 `site .../*.ergo` lines (`site compiler/nb2/cmd/nb2run/main.ergo`, `site compiler/nb2/laws/asserts.ergo`); known-reds.md 2026-12-10T13:24:52Z records both failing as 'new' sites when `exit.ergo` and `ambient.ergo` sorted ahead of them.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/cmd/ergo/lint_cmd.ergo:1165-1255, 1380-1450, orphan-package.ratchet:1-90, and internal/residue/ratchet_rules.go:99-133. 2. In `canonicalSiteKey` (`compiler/cmd/ergo/lint_cmd.ergo:1242-1249`), add: when `f.Rule == "orphan-package"` and `strings.HasSuffix(relFile, ".ergo")`, compute `let pkgDir = lint.CleanSlashPath(filepath.Dir(relFile))` and return `if pkgDir == "" { "." } else { pkgDir }` (leaving `ergo.mod` / `<mod>/ergo.mod` untouched so a module-without-binary finding stays distinct from a module-root orphan package such as `modules/board`). 3. Convert `orphan-package.ratchet` by stripping `"/" + filepath.Base(p)` from every `site .../*.ergo` line (do NOT add any new unratcheted package that wasn't already in `orphan-package.ratchet`!), deduplicating and sorting in ASCII order so `go run ./scripts/residue` (`NoNewBareNumberRatchetOrCountNamedTest`) passes. 4. In `compiler/cmd/ergo/lint_cmd.ergo`, add `law OrphanPackageRatchetKeyIsThePackage()` (over `fstest.NewMemory()`, drawing package dir names and an added file name sorting before the existing file, e.g. `aaa.ergo` beside `zzz.ergo`): verify `RunLint` with `orphan-package.ratchet` containing `site <pkgDir>` exits 0 both before and after `aaa.ergo` is added to `<pkgDir>`, and exits 1 naming `<otherDir>` (not `<otherDir>/file.ergo`) when an unratcheted orphan package `<otherDir>` is added. 5. Append mutant row `cmd-ergo-orphan-site-key-uses-file` to `compiler/cmd/ergo/testdata/mutants.json` on `canonicalSiteKey` (`from`: `\tif f.Rule == "orphan-package" && strings.HasSuffix(relFile, ".ergo") {\n`, `to`: `\tif false && f.Rule == "orphan-package" && strings.HasSuffix(relFile, ".ergo") {\n`, killer `compiler/cmd/ergo:law:OrphanPackageRatchetKeyIsThePackage`). 6. Format with `bin/ergo fmt`, run Done and every accept line. Do NOT commit `internal/linked` (the lander regenerates derived files).

## Read first
compiler/cmd/ergo/lint_cmd.ergo:1165-1255, 1380-1455; orphan-package.ratchet:1-90; internal/residue/ratchet_rules.go:99-133.

## Writable
compiler/cmd/ergo/lint_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json, compiler/ergo.cases, orphan-package.ratchet. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./cmd/ergo'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./cmd/ergo'`
3. `go run ./scripts/mutants -check-apply compiler/cmd/ergo`
4. `m=$(mktemp /tmp/orphan-key-acc.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^cmd-ergo-orphan-site-key-' compiler/cmd/ergo 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:93 (Contract guardrails) and known-reds.md:104 / DAILY-RIFF/2026-12-10-verdict.md ('ORPHAN-PACKAGE-SITE-KEY-IS-THE-PACKAGE').

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
