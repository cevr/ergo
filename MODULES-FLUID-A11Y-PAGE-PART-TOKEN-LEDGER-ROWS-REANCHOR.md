Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MODULES-FLUID-A11Y-PAGE-PART-TOKEN-LEDGER-ROWS-REANCHOR (branch ember/modules-fluid-a11y-page-part-token-ledger-rows-reanchor, base 56bcc5e40dbffc1f8ad3d0ae599160d5487d7e5a = the accepted head of BOARD-UI-FLUID-GUI-SKIN-AND-ROLES)

## Why
Each of these 19 rows of modules/fluid/testdata/mutants.json names at least one Ergo law or test killer of modules/fluid (modules/fluid/...:law:<Law> or :test:) and is killed fresh through it: fl2-tab-needs-no-selection, fl2-button-selected, fl2-native-needs-keys, fl2-unreachable-ok, fl2-named-generic-ok, fl2-relation-dangles, fl2-composite-no-stop-ok, fl0-component-listed-twice, fl0-component-duplicated, fl0-slug-collides, fl0-foundation-slug-collides, fl2-modal-hides-nothing, fl2-key-dot-unescaped, fl2-nameless-missed, fl1-dark-copied-from-light, fl1-override-leaks, fl1-token-prefix, fl1-compact-not-smaller, fl1-floating-as-raised. Today their only killers are examples:* harnesses. The mutant of each row does not change: only what kills it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('modules/fluid/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; want=set('fl2-tab-needs-no-selection fl2-button-selected fl2-native-needs-keys fl2-unreachable-ok fl2-named-generic-ok fl2-relation-dangles fl2-composite-no-stop-ok fl0-component-listed-twice fl0-component-duplicated fl0-slug-collides fl0-foundation-slug-collides fl2-modal-hides-nothing fl2-key-dot-unescaped fl2-nameless-missed fl1-dark-copied-from-light fl1-override-leaks fl1-token-prefix fl1-compact-not-smaller fl1-floating-as-raised fl-gui-skin-drops-columnheader-role fl-scale-weights-collide'.split()); bad=[r['name'] for r in rows if r['name'] in want and not any((':law:' in k or (k.split(':')[0]!='examples' and not k.split(':')[0].startswith(('internal/','cmd/','scripts/','runtime')))) for k in r['killers'])]; print('rows with no Ergo killer: '+' '.join(bad)) if bad else None; sys.exit(1 if bad else 0)" && m=$(mktemp /tmp/gf-modules-fluid--re.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(fl2-tab-needs-no-selection|fl2-button-selected|fl2-native-needs-keys|fl2-unreachable-ok|fl2-named-generic-ok|fl2-relation-dangles|fl2-composite-no-stop-ok|fl0-component-listed-twice|fl0-component-duplicated|fl0-slug-collides|fl0-foundation-slug-collides|fl2-modal-hides-nothing|fl2-key-dot-unescaped|fl2-nameless-missed|fl1-dark-copied-from-light|fl1-override-leaks|fl1-token-prefix|fl1-compact-not-smaller|fl1-floating-as-raised|fl-gui-skin-drops-columnheader-role|fl-scale-weights-collide)$' modules/fluid 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"
```
Red at the base: PROBED by the root on the ledger of 56bcc5e40d (the accepted gui skin head): clause 1 exits 1, "rows with no Ergo killer: ..." naming all 21 rows of this unit.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/fluid/testdata/mutants.json for the 19 named rows and list existing laws/tests with 'cd modules/fluid && ../../bin/ergo test --list . ./a11y ./gui ./look ./motion ./part ./token ./web'. 2. Try existing laws and tests of modules/fluid first (many rows are already covered by the module's existing laws and tests!). 3. modules/fluid already has 48 laws! Test existing laws in modules/fluid/{.,a11y,part,token} first, then add laws beside any uncovered declarations in a11y/rules.ergo, page.ergo, part/part.ergo, and token/token.ergo. Do NOT change production code or what any example prints. 4. Keep existing examples:* killers beside the new modules/fluid...:law:<Law> / :test: killers in testdata/mutants.json; run bin/ergo fmt on touched .ergo files, then run Done and accept lines.

## Read first
modules/fluid/testdata/mutants.json; modules/fluid/a11y/; modules/fluid/page.ergo; modules/fluid/part/; modules/fluid/token/

## From the root
- Your base is 56bcc5e40d = the ACCEPTED head of BOARD-UI-FLUID-GUI-SKIN-AND-ROLES (wf10/board-ui-fluid-gui-skin-and-roles on origin); it rewrote modules/fluid/gui and modules/fluid/a11y/ui.ergo, which is why this unit waited.
- TWO ROWS JOINED your list since the first brief: fl-gui-skin-drops-columnheader-role, fl-scale-weights-collide (the skin unit's column-header role row, and the scale unit's fl-scale-weights-collide, killed today only by examples:fluid-gallery in 507 s).
- RULING 19: one program a rule is a TEST (test Name { assert ... }, killer spelled modules/fluid/<pkg>:Name); a law is a property over drawn inputs that reach the code. RULING 20: a row whose mutant is proved equivalent, or no longer compiles, is DELETED with the proof in the commit message, not reshaped.
- Run ergo fmt on every .ergo file you touch; a ledger row's from AND to stay as ergo fmt prints them; run residue AFTER the commit.
- Verification here goes by batch: a head that conflicts with a sibling comes back as a merge round.

## Writable
modules/fluid/testdata/mutants.json, modules/fluid/a11y/, modules/fluid/page.ergo, modules/fluid/part/, modules/fluid/token/. Nothing else.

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
