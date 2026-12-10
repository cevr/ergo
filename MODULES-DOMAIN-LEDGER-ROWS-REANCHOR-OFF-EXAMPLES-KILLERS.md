Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MODULES-DOMAIN-LEDGER-ROWS-REANCHOR-OFF-EXAMPLES-KILLERS (branch ember/modules-domain-ledger-rows-reanchor-off-examples-killers, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Each of the 16 rows of modules/domain/testdata/mutants.json names at least one Ergo law or test killer of modules/domain (modules/domain:law:<Law>, modules/domain/memory:law:<Law>, modules/domain/file:law:<Law>, or an existing Ergo test spelled DIR:TestName) and is killed fresh through it: dk2-memory-appends-resend, dk2-memory-leaves-gap, dk2-memory-reuse-taken, dk2-memory-stale-kept, dk2-recover-skips-last, dk2-save-skips-commit, dk2-resend-decided-again, dk2-file-keeps-torn, dk2-file-unwritten, dk3-save-before-handle, dk3-id-without-position, dk3-cursor-only-forward, dk3-cursor-per-stream, dk5-keep-opens-entry, mq-keep-loses-receipt, dk5-stepid-constant. Today all 16 rows list only examples:modules/domain. The mutant of each row does not change (same file, from, to): only what kills it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('modules/domain/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; want=set('dk2-memory-appends-resend dk2-memory-leaves-gap dk2-memory-reuse-taken dk2-memory-stale-kept dk2-recover-skips-last dk2-save-skips-commit dk2-resend-decided-again dk2-file-keeps-torn dk2-file-unwritten dk3-save-before-handle dk3-id-without-position dk3-cursor-only-forward dk3-cursor-per-stream dk5-keep-opens-entry mq-keep-loses-receipt dk5-stepid-constant'.split()); bad=[r['name'] for r in rows if r['name'] in want and not any((':law:' in k or (k.split(':')[0]!='examples' and not k.split(':')[0].startswith(('internal/','cmd/','scripts/','runtime')))) for k in r['killers'])]; print('rows with no Ergo killer: '+' '.join(bad)) if bad else None; sys.exit(1 if bad else 0)" && m=$(mktemp /tmp/gf-mod-domain-re.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(dk2-memory-appends-resend|dk2-memory-leaves-gap|dk2-memory-reuse-taken|dk2-memory-stale-kept|dk2-recover-skips-last|dk2-save-skips-commit|dk2-resend-decided-again|dk2-file-keeps-torn|dk2-file-unwritten|dk3-save-before-handle|dk3-id-without-position|dk3-cursor-only-forward|dk3-cursor-per-stream|dk5-keep-opens-entry|mq-keep-loses-receipt|dk5-stepid-constant)$' modules/domain 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"
```
Red at the base: RAN in the lane (a7d3a2b95b): all 16 rows in modules/domain/testdata/mutants.json list only examples:modules/domain.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/domain/testdata/mutants.json (16 rows) and inspect existing laws and tests across modules/domain/sourced_laws.ergo, modules/domain/memory/laws.ergo, modules/domain/memory/paths_faulty_concurrent_tests.ergo, modules/domain/file/laws.ergo, and modules/domain/file/paths_faulty_tests.ergo (run 'cd modules/domain && ../../bin/ergo test --list . ./memory ./file' to see exact canonical law/test names, e.g. modules/domain/memory:law:domain.Log.Admit... or modules/domain:law:...; compare modules/infra/testdata/mutants.json for provider law killer spelling modules/<mod>/<subpkg>:law:<pkg>.<Trait>.<Law>). 2. Test existing laws/tests of modules/domain, modules/domain/memory, and modules/domain/file against the 16 rows first—most of Admit, Open/Append, Sourced/Taken/Keep/StepID, and Follow/SentID/Save are already exercised by those laws! 3. For any row not yet killed by an existing law, write a law beside the mutated declaration (modules/domain/memory/log.ergo, modules/domain/file/log.ergo, modules/domain/sourced.ergo, modules/domain/follow.ergo, or modules/domain/memory/follow.ergo) stating the broken invariant directly (do not change production behaviour or example output). 4. Keep examples:modules/domain beside the new Ergo :law: or DIR:TestName killer in killers; run bin/ergo fmt on touched .ergo files and run Done and accept lines.

## Read first
modules/domain/testdata/mutants.json; modules/domain/sourced.ergo; modules/domain/sourced_laws.ergo; modules/domain/follow.ergo; modules/domain/memory/log.ergo; modules/domain/memory/follow.ergo; modules/domain/memory/laws.ergo; modules/domain/file/log.ergo; modules/domain/file/laws.ergo

## From the root
Other lanes may add rows at the END of this ledger and laws elsewhere in this package at the same time: change only the killers and anchors of your rows, add a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
modules/domain/testdata/mutants.json, modules/domain/. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/domain && ../../bin/ergo lint . && ../../bin/ergo lint ./memory && ../../bin/ergo lint ./file && ../../bin/ergo fmt --check . ./memory ./file'`
2. `sh -c 'cd modules/domain && ../../bin/ergo test --fresh -j 2 . ./memory ./file'`
3. `go run ./scripts/mutants -check-apply modules/domain`
4. `go run ./scripts/residue`
5. `go run ./scripts/examples -modules domain`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): the owner's goal of 2026-12-09T23:18Z (off Go completely) and the daily riff of 2026-12-10 (ledger rows of Ergo packages whose only killers are Go tests or Go-run examples harnesses die when the Go tree goes): re-anchoring on Ergo laws keeps every mutant guarded natively.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
