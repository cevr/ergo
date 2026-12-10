Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# TYPES-READROLE-READS-FOREIGN-TABLE-OPERATION-TYPES (branch ember/types-readrole-reads-foreign-table-operation-types, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`compiler/check/types/roles.ergo` (`RoleAt` and `ReadRole`) handles `store.KForeign` and `store.KInstance` with `o.Import == uint32(store.ForeignBit)` when `foreign` holds an operation type entry (such as prelude operation types in foreign-table tests and `selfhostcheck`), substituting instance type arguments when generic, proved by `law ReadRoleResolvesForeignOperationTypes` and 2 fresh-killed `^types-readrole-foreign-` mutant rows.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'ReadRoleResolvesForeignOperationTypes' -- compiler/check/types/ >/dev/null || { echo 'missing ReadRoleResolvesForeignOperationTypes in compiler/check/types/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-rrole.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])ReadRoleResolvesForeignOperationTypes\$" ./check/types' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?ReadRoleResolvesForeignOperationTypes([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (a7d3a2b95b): `compiler/check/types/roles.ergo:316-328` (`ReadRole` calls `RoleAt(*s, roles, deps, t)`, which ignores `foreign` and `o.Import == uint32(store.ForeignBit)`; owed follow-up in wf10 state.md 2026-12-10T15:21:20Z from `CHECK-GENERIC-CALL-ON-A-HANDLE-RESULT-FIELD-RECORDS-ITS-INSTANCE`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/check/types/roles.ergo:280-360` (`RoleAt`, `ReadRole`), `compiler/check/types/resolve.ergo:90-150` (`Foreign` fields), and `compiler/check/types/roles_test.ergo`. 2. Extend `ReadRole(s, deps, foreign, roles, t)` (keeping its exact 5-parameter signature so all 35 importers keep compiling unchanged!): guard `o.Import == uint32(store.ForeignBit)` before `deps[int(o.Import)-1]` at line 327 so a foreign `KInstance` never indexes `deps` out of bounds, and handle `store.KForeign` (`f = store.ArgOf(*s, t)`) and `store.KInstance` with `o.Import == uint32(store.ForeignBit)` (`f = int(o.Decl)`): when `f < foreign.Len()`, resolve the foreign entry's role members (either from `foreign[f]`'s role members or matching `deps`'s `prelude` interface by declaration name, porting and substituting `store.OperandsOf(*s, t)` on each member signature via `store.TSubst` when generic). 3. Add `law ReadRoleResolvesForeignOperationTypes(seed int)` in `roles.ergo` (or `roles_test.ergo`) testing both a non-generic and a generic foreign operation type (`KForeign` and `KInstance` with `ForeignBit`), and append 2 `^types-readrole-foreign-` rows to `compiler/check/types/testdata/mutants.json`.

## Read first
compiler/check/types/roles.ergo:275-365; compiler/check/types/resolve.ergo:90-165; compiler/check/types/roles_test.ergo:1-120.

## From the root
Shares files with: CHECK-ELIDED-VARIANT-OF-DIFFERENT-ARITY-IS-TYPED (shares compiler/check/types/testdata/mutants.json). Keep to your ranges; move and reformat nothing.

## Writable
compiler/check/types/roles.ergo, compiler/check/types/roles_test.ergo, compiler/check/types/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/types && ../bin/ergo fmt --check ./check/types'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/types'`
3. `go run ./scripts/mutants -check-apply compiler/check/types`
4. `m=$(mktemp /tmp/gf-rrole-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^types-readrole-foreign-' compiler/check/types 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7a/NB-7b self-hosted checker completeness) and wf10 state.md 2026-12-10T15:21:20Z (`FOLLOW-UP OWED: TYPES-READROLE-READS-FOREIGN-TABLE-OPERATION-TYPES`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
