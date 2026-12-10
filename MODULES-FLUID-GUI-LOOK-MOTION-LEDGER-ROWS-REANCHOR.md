Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MODULES-FLUID-GUI-LOOK-MOTION-LEDGER-ROWS-REANCHOR (branch ember/modules-fluid-gui-look-motion-ledger-rows-reanchor, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Each of these 20 rows of modules/fluid/testdata/mutants.json names at least one Ergo law or test killer of modules/fluid (modules/fluid/...:law:<Law> or an existing Ergo test spelled DIR:TestName) and is killed fresh through it: fl4-key-binding-dropped, fl4-press-takes-mirror-signal, fl4-expanded-always-open, fl4-dark-painted-light, fl4-paint-rest-only, fl1-focus-ring-plain, fl1-disabled-full, fl1-hover-is-rest, fl1-merge-first-wins, fl1-wide-overlays-not-merged, fl3-exit-slower, fl3-reduced-moves-repeating, fl3-clip-ends-short, fl3-ended-ignores-reduced, fl3-spring-wrong-damping, fl3-too-few-stops, fl3-curve-off-by-one-stop, mg-retarget-drops-speed, mg-retarget-from-target, mg-track-twice-frequency. Today their only killers are examples:* harnesses. The mutant of each row does not change: only what kills it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('modules/fluid/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; want=set('fl4-key-binding-dropped fl4-press-takes-mirror-signal fl4-expanded-always-open fl4-dark-painted-light fl4-paint-rest-only fl1-focus-ring-plain fl1-disabled-full fl1-hover-is-rest fl1-merge-first-wins fl1-wide-overlays-not-merged fl3-exit-slower fl3-reduced-moves-repeating fl3-clip-ends-short fl3-ended-ignores-reduced fl3-spring-wrong-damping fl3-too-few-stops fl3-curve-off-by-one-stop mg-retarget-drops-speed mg-retarget-from-target mg-track-twice-frequency'.split()); bad=[r['name'] for r in rows if r['name'] in want and not any((':law:' in k or (k.split(':')[0]!='examples' and not k.split(':')[0].startswith(('internal/','cmd/','scripts/','runtime')))) for k in r['killers'])]; print('rows with no Ergo killer: '+' '.join(bad)) if bad else None; sys.exit(1 if bad else 0)" && m=$(mktemp /tmp/gf-modules-fluid--re.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(fl4-key-binding-dropped|fl4-press-takes-mirror-signal|fl4-expanded-always-open|fl4-dark-painted-light|fl4-paint-rest-only|fl1-focus-ring-plain|fl1-disabled-full|fl1-hover-is-rest|fl1-merge-first-wins|fl1-wide-overlays-not-merged|fl3-exit-slower|fl3-reduced-moves-repeating|fl3-clip-ends-short|fl3-ended-ignores-reduced|fl3-spring-wrong-damping|fl3-too-few-stops|fl3-curve-off-by-one-stop|mg-retarget-drops-speed|mg-retarget-from-target|mg-track-twice-frequency)$' modules/fluid 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"
```
Red at the base: RAN in the lane (a7d3a2b95b): all 20 named rows in modules/fluid/testdata/mutants.json list only examples:* killers.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/fluid/testdata/mutants.json for the 20 named rows and list existing laws/tests with 'cd modules/fluid && ../../bin/ergo test --list . ./a11y ./gui ./look ./motion ./part ./token ./web'. 2. Try existing laws and tests of modules/fluid first (many rows are already covered by the module's existing laws and tests!). 3. Test existing laws in modules/fluid/{gui,look,motion} (including motion/model_tests.ergo) first, then add laws beside any uncovered declarations in gui/{draw,paint}.ergo, look/{control,look}.ergo, and motion/{motion,track}.ergo. Do NOT change production code or what any example prints. 4. Keep existing examples:* killers beside the new modules/fluid...:law:<Law> / DIR:TestName killers in testdata/mutants.json; run bin/ergo fmt on touched .ergo files, then run Done and accept lines.

## Read first
modules/fluid/testdata/mutants.json; modules/fluid/gui/; modules/fluid/look/; modules/fluid/motion/

## From the root
Other lanes may add rows at the END of this ledger and laws elsewhere in this package at the same time (MODULES-FLUID-A11Y-PAGE-PART-TOKEN-LEDGER-ROWS-REANCHOR and MODULES-FLUID-WEB-LEDGER-ROWS-REANCHOR (share modules/fluid/testdata/mutants.json on disjoint rows; disjoint subpackage directories)): change only the killers and anchors of your rows, add a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
modules/fluid/testdata/mutants.json, modules/fluid/gui/, modules/fluid/look/, modules/fluid/motion/. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/fluid && ../../bin/ergo lint . && ../../bin/ergo lint ./a11y && ../../bin/ergo lint ./gui && ../../bin/ergo lint ./look && ../../bin/ergo lint ./motion && ../../bin/ergo lint ./part && ../../bin/ergo lint ./token && ../../bin/ergo lint ./web && ../../bin/ergo fmt --check . ./a11y ./gui ./look ./motion ./part ./token ./web'`
2. `sh -c 'cd modules/fluid && ../../bin/ergo test --fresh -j 2 . ./a11y ./gui ./look ./motion ./part ./token ./web'`
3. `go run ./scripts/mutants -check-apply modules/fluid`
4. `go run ./scripts/residue`
5. `go run ./scripts/examples -modules fluid`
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
