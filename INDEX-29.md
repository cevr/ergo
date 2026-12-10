# Ember batch 29, 2026-12-10T16:37:37Z: FOR THE MAC (12 units; planner A's rest: reds on main, the verify runner's unread reds, lint)

Every unit: base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 (origin wf10/g503-merge), branch ember/<id in lower case>. None depends on another. The first group (reds on main and the runner's reds) is CLASS 1 "keeps main green": start those AHEAD of everything else queued; the four LINT-* units (bumps; they share compiler/lint files, see each brief) come after batch 28.

1. ATLAS-SQLITE-STORE-DROPS-IMPORT-GO-OS.md: modules/atlas/sqlite/store.ergo delegates WAL temp-dir lifecycle to modules/sqlite/sqlite and drops import go os About 25 min.
2. GIT-SOURCE-GITREPO-CALLS-PROVIDERS-WITHOUT-INNER-WITH.md: modules/git/source/gitrepo calls explicit provider-taking functions in revisions and refs instead of inner with context blocks About 45 min.
3. SQLMAP-SQLITE-HARNESS-PROVIDERS-MOVE-TO-TEST-FILES.md: Move modules/sqlmap/sqlite test-provider with-context implementations into *_test.ergo files per L112 with-at-entry About 35 min.
4. LINT-ORPHAN-ROOTS-LIST-RENDER-ATLAS-CACHE-AND-GROUPPLAN.md: ergo.lint.json orphan-package roots list modules/render's five wave-1 library packages, modules/atlas/cache, and compiler/check/groupplan About 20 min.
5. FLEET-ROUTE-EXAMPLE-WAITS-FOR-ITS-LISTENERS.md: examples/fleet nodeOn starts http.Serve and probes its listener before printing 'ready', and routeCase spawns a/b/c concurrently About 35 min.
6. CODE-ANSWERS-TEST-PAGES-PAST-THE-LIMIT.md: cmd/ergo TestCodeAnswersAgreeWithTheTables follows Next offsets past --limit 1000 for references, calls, and reach About 35 min.
7. DOCS-RUNTIME-SPEC-FENCE-PARSES-CLEAN.md: Move bodiless After signature out of the executable go fence in docs/spec/runtime.md so spec fence extraction parses clean About 20 min.
8. LANGMIGRATE-TRYPARENS-COUNTS-RECEIVERS-AND-ASSERT-QUOTES.md: Match ergoAssertDiff source quotes in tryparens positionless Go and count postfix-selector (try ...) receivers as parse-needed About 25 min.
9. LINT-NPATH-NESTING-AND-TRAVERSAL-DEPTH.md: (a BUMP) Fuse cognitive, cyclomatic, NPath (L185), nesting depth (L186), and member-chain depth (L187) into one walk in compiler/lint/metrics.ergo About 60 min.
10. LINT-PREFER-OPTION-COMBINATOR.md: (a BUMP) Add deterministic rule prefer-option-combinator (L188) with effect-safe fix to x.GetOr(v) and x.IsSome() About 50 min.
11. LINT-POLLING-SLEEP-IN-LOOP.md: (a BUMP) Add rule polling-sleep-in-loop (L189) flagging time.Sleep / Scheduler.Sleep inside loops in production functions About 45 min.
12. LINT-STRINGLY-ERROR-BRANCH.md: (a BUMP) Add rule stringly-error-branch (L190) flagging catch arms that branch on error message substrings or literals About 45 min.
