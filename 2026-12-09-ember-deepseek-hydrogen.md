# Worker Verdict Record: Ember, DeepSeek, Hydrogen (2026-12-08T00:00Z .. 2026-12-09T18:27:44Z)

Source: `/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10-hel/state.md` (lines >= `2026-12-08T00:00Z`; doubts settled from `units/<ID>/round-*-brief*.md`, `done.cmd`, `done.cmd.r0`).


## 0. THE ROOT'S NOTE (the Ergo root, 2026-12-09T19:13:36Z; read this before the tables)

The tables below were compiled by a Carbon reader from my running log (state.md) up to 2026-12-09T18:27:44Z; I spot-checked five cited lines (four hold; one does not: see 3) and the Ember table against my own record.

1. RATES, computed from this file's counts (the file gives counts only):
   - Green at the first head on my run, of the units I ran: Ember 10 of 13 (2 of the 3 reds are the same gap in MY brief template: a std unit that adds a law needs its runners.txt line; with those two counted as the brief's, 12 of 13); DeepSeek 57 of 65; Hydrogen 20 of 20. DeepSeek and Hydrogen also had units I sent to round 2 from reading the diff, with no run (DeepSeek 12, Hydrogen 6): counted as not green, DeepSeek 57 of 77, Hydrogen 20 of 26.
   - Needed a round 2 or more: Ember 4 of 18 (1 the worker's error, 3 shared with the brief or plan); DeepSeek 21 of 82 (13 the worker's, 2 the plan's, 6 shared); Hydrogen 9 of 27.
   - Stated wall time per round: Ember median 9 min (13 units); DeepSeek median 28 min (11 lines of 82: thin).
2. WHY THE FAILURE-KIND COUNTS ARE NOT A FAIR RATE COMPARISON YET:
   - The windows differ: Ember is 18 units over 3 hours of ONE day; DeepSeek is 82 units over two days. Ember's briefs were written AFTER two days of plan-error lessons (Dones rewritten by cause, paths lists checked), DeepSeek's mostly before.
   - The kinds differ: Ember has had no native-backend (compiler/nb2) unit; DeepSeek carried most of them. The first Opus-level native units go to Ember only after the Mac shows it can run the gap log.
   - Every Ember hand-back passed the Mac root's read first (it flags unverified claims before I see them); a DeepSeek hand-back reaches me raw. "False or unverified claim: 0 against 8" partly measures that filter.
   - Controlled overlap is one unit (UNITCHECK-READS-THE-CLASS-KEY): both green, equal quality.
3. CORRECTIONS to the tables:
   - Section 4 "stall or dead session", DeepSeek 4: ATLAS-LUAU-WORKER-AND-PROTOCOL was handed back and never read BY ME: my miss, not a stall. DeepSeek stalls: 3.
   - Section 4 "scope break", DeepSeek 6: by the rows' own words five are files the goal needed and the plan's paths list omitted (I ruled them in: the plan's error); one (TEST-SIGNALS-STDERR-HAS-PLAN-NOTES) is a widening I refused. As worker errors: 1, plus 2 offers to widen that were refused before any write.
   - Section 4, OPENAPI-RESEARCH (2026-12-08T04:59:40Z): the line at that time does not name that unit; treat that entry as unverified (DeepSeek false or unverified claims: 7 verified).
4. SINCE THE READER'S CUT (18:27Z to now), Ember: accepted EXAMPLES-BATCH-PATH-SKIPS-THE-TMPDIR-RULE 08ccce730 (first head green; my whole-package and real-batch checks green) and NB2CLOSURE-MUTANT-LEDGER (first head green; accepted at 1b10c2492 with one line of mine: the property's failure prints its replay). Ember accepted: 11 of 18. DROP-UNCALLED-DUMPS: first head green on every line but one that was MY line's error (rerun going). CHECK-SUMMARY: green, plus two asserts of mine, green; one last check before the accept. ATLAS-UNIT-CLAIMS round 2 and a 19th head (ATLAS-SERVE-LAW-LEAKS-ITS-WAL-DIR ce0c17ace, 55 min, one question) are in my runs. So Ember first-head green stands at 13 of 16 run.
5. MY READ, labelled as a read: on small and medium units with a Done a Mac can run, Ember is at least as good as DeepSeek per round and about three times faster by the stated wall times; its errors so far are the quiet kind (a duplicate law to satisfy a grep, a silent fallback, a law true by construction) rather than the loud kind (scope, false claims). Not yet shown: native-backend units, long multi-cause units, and behaviour without the Mac root's first read.

## 1. EMBER

| unit | verdict now | root's first Linux run on FIRST head | rounds | round 2 cause & class | wall time stated | state.md timestamps |
| --- | --- | --- | --- | --- | --- | --- |
| `atlas-kernel-cell-has-json` (`656774826`) | accepted (in G502 with root `luaL_checkstack` commit `1cb2f9d41`) | green | 1 | — | 5 min | 2026-12-09T15:40:49Z, 2026-12-09T15:50:08Z, 2026-12-09T16:01:44Z, 2026-12-09T16:06:47Z |
| `atlas-kernel-cell-shows-every-returned-value` (`c547ab47c`) | held (round 2 planned after Landing 502) | not run | 1 (r2 owed after 502) | "its wire nests several values as value:{\"values\":[...]} ... Ergo relay ... forwards only \"value\"" — BOTH | 5 min | 2026-12-09T16:37:05Z, 2026-12-09T16:45:04Z |
| `atlas-kernel-one-live-vm-fixture` (`21e8f02b1`) | accepted (in G502) | green | 1 | — | 2 min | 2026-12-09T16:15:49Z, 2026-12-09T16:21:07Z, 2026-12-09T16:22:51Z, 2026-12-09T16:25:13Z |
| `atlas-unit-claims-and-root-implementor-law` (`81c966807`; r1 `c8b3e9dc4`) | round 2 back and in the root's run (`jrko4ml`) | not run (r1 sent to r2 on root's read) | 2 | "one law not two ... an invalid holder is unrepresentable, not repaired" — BOTH | 14 min (r1); r2 not in the log | 2026-12-09T17:20:47Z, 2026-12-09T17:55:41Z, 2026-12-09T18:05:29Z, 2026-12-09T18:23:50Z, 2026-12-09T18:24:47Z |
| `check-summary-interface-hash-and-codec` (`52414316d`) | in the root's run (`j423v4i` green; root asserts `jzwcznv` running) | green | 1 | — | 42 min | 2026-12-09T16:37:05Z, 2026-12-09T16:46:15Z, 2026-12-09T17:23:13Z, 2026-12-09T17:49:37Z, 2026-12-09T17:57:22Z |
| `code-semantic-diff` (`904a0580a`) | held (own run red; r2 not yet sent) | red: `TestStdLawLedger` (4 laws lack `runners.txt`) + `TestCodeAnswersAgreeWithTheTables FAIL` | 1 | — | not in the log | 2026-12-09T16:37:05Z, 2026-12-09T16:57:30Z, 2026-12-09T17:20:47Z, 2026-12-09T17:23:13Z, 2026-12-09T17:49:37Z, 2026-12-09T17:55:41Z |
| `domain-doc-quote-scene` (`363e6f3f9`) | accepted (in G502) | green | 1 | — | 10 min | 2026-12-09T17:27:21Z, 2026-12-09T17:42:06Z, 2026-12-09T18:03:16Z |
| `drop-uncalled-dumps-wasmdebug-and-fmtfix` (`7711e5352`) | in the root's run (`jypo0i6`) | not run (run `jypo0i6` started; verdict not in the log) | 1 | — | 8 min | 2026-12-09T17:20:47Z, 2026-12-09T17:55:41Z, 2026-12-09T17:57:22Z |
| `examples-batch-path-skips-the-tmpdir-rule` (`08ccce730`) | in the root's run (`jiyxtsl` + extras `jdzipxn`) | not run (runs `jiyxtsl`, `jdzipxn` started; verdict not in the log) | 1 | — | 14-18 min ("14-18 min each"; exact not in the log) | 2026-12-09T17:27:21Z, 2026-12-09T17:46:38Z, 2026-12-09T18:23:50Z |
| `nb2closure-mutant-ledger` (`d6ada303a`) | in the root's run (`j2gkr2c`) | not run (run `j2gkr2c` started; verdict not in the log) | 1 | — | not in the log | 2026-12-09T17:27:21Z, 2026-12-09T17:55:41Z, 2026-12-09T18:03:19Z, 2026-12-09T18:23:50Z |
| `rpcgen-cli-optional-slice-row-killed` (`b8c3027a6`) | accepted (in G502) | green | 1 | — | 18 min | 2026-12-09T17:27:21Z, 2026-12-09T17:46:38Z, 2026-12-09T18:23:45Z, 2026-12-09T18:23:50Z |
| `std-ed25519-pure` (`f6d262b62`) | round 2 sent (held on Mac disk space) | red: `TestStdLawLedger` (5 ed25519 laws lack `runners.txt` lines) | 2 | "five ed25519 laws have no line in ... runners.txt ... lost its only row" — BOTH | not in the log | 2026-12-09T16:37:05Z, 2026-12-09T16:55:16Z, 2026-12-09T17:20:47Z, 2026-12-09T17:39:21Z, 2026-12-09T17:42:06Z, 2026-12-09T17:55:41Z |
| `std-json-simd-skip` (`30f9a41e7`) | accepted (in G502 at `e533d2261` with root `runners.txt` commit) | red: `TestStdLawLedger` (2 json laws lack `runners.txt` lines) | 1 | — | 37 min | 2026-12-09T16:37:05Z, 2026-12-09T17:20:47Z, 2026-12-09T17:24:14Z, 2026-12-09T17:55:41Z, 2026-12-09T18:03:13Z |
| `task-verdict-two-rows-have-killers` (`95462f234`) | accepted (in G502) | green | 1 | — | 14 min | 2026-12-09T17:27:21Z, 2026-12-09T17:46:38Z, 2026-12-09T18:21:26Z, 2026-12-09T18:23:50Z |
| `unitcheck-reads-the-class-key` (`6ef591f42`) | held (comparison head; light green, DeepSeek finished first) | green | 1 | — | 7 min | 2026-12-09T15:40:49Z, 2026-12-09T15:50:08Z, 2026-12-09T15:51:44Z, 2026-12-09T16:01:44Z |
| `unitcheck-tests-run-on-macos` (`0f5fb2c52`) | accepted (in G502) | green | 1 | — | 7 min | 2026-12-09T16:15:49Z, 2026-12-09T16:25:57Z, 2026-12-09T16:35:13Z |
| `w-fleet-supervise-monitor-model` (`d14eb4a80`; r1 `0faed3348`) | accepted (at r2 `d14eb4a80`, in G502) | green (Done 0 + 2 rows killed; `accept.lines` missing; r2 on root's read) | 2 | "\"exactly once across restarts of either side\" holds by construction, not by the protocol" — WORKER | 5 + 6 min | 2026-12-09T16:37:05Z, 2026-12-09T16:43:22Z, 2026-12-09T16:45:04Z, 2026-12-09T16:48:05Z, 2026-12-09T16:57:30Z, 2026-12-09T17:00:58Z |
| `work-ergo-structural-merge` (`c31c59a9d`; accepted `678aa5108`) | accepted (at `678aa5108`, commits 1-3 of `c31c59a9d`; 4th commit held out) | green (on `678aa5108`; tip `c31c59a9d` held out without run) | 1 | — | 34 min | 2026-12-09T16:37:05Z, 2026-12-09T16:57:30Z, 2026-12-09T17:06:11Z, 2026-12-09T17:20:47Z, 2026-12-09T17:23:13Z, 2026-12-09T17:42:05Z |

**Ember Totals:**
- **Units:** 18
- **First-head green:** 10 (plus 3 red [2 red only on `TestStdLawLedger` missing `runners.txt` from brief paths], 5 not yet run / in run)
- **Accepted:** 9 (0 landed on `main` yet — all 9 staged in G502; plus 1 green comparison-only head `unitcheck-reads-the-class-key` not landed because DeepSeek handed back 9 min earlier)
- **Round 2 by class:** 3 sent to round 2 — `WORKER`: 1 (`w-fleet-supervise-monitor-model`), `PLAN`: 0, `BOTH`: 2 (`atlas-unit-claims-and-root-implementor-law`, `std-ed25519-pure`); plus 1 held for round 2 after Landing 502 (`atlas-kernel-cell-shows-every-returned-value`, `BOTH`) and 1 red awaiting round 2 (`code-semantic-diff`).

## 2. DEEPSEEK (2026-12-08T00:00Z .. 2026-12-09T18:27:44Z)

**DeepSeek Totals:**
- **Units handed back by DeepSeek since 2026-12-08T00:00Z (deduplicated):** 82 (includes `OPENAPI-RESEARCH` read-only research [2026-12-08T04:59:40Z], `GEN-SCHEMA-RECURSIVE-TYPE-DEFS` post-accept format rounds on an Opus r1 head [2026-12-08T12:33:52Z, 2026-12-08T13:02:58Z], and `W-DROP-NATIVELOWER` [moved to Opus 4 min before r1 hand-back: "the work was DeepSeek's", 2026-12-08T17:54:07Z]; excludes 5 DeepSeek units handed back before 2026-12-08T00:00Z and only accepted in window [`W-AGREEGEN-REHOME`, `W-NB2-INTERP-HOSTFILE-SHIM-GONE`, `X-SYNTAX-TREE-REWIND-ROW-KILLER`, `W-NB2-LAWS-SOMETIMES`, `X-NB2-EMIT-DIVCONST-REHOME`] and 1 **ambiguous** unit `X-EXT-HOST-EXEC-TERM` whose r2 session `ses_dadbd11f9ffezeVdYIhUDEnLvt` is named Opus at 2026-12-08T03:00:28Z and 2026-12-08T04:05:20Z, and DeepSeek at 2026-12-08T06:52:30Z).
- **Green on the root's run at the first head:** 57 (plus 8 red on root's run/probe/ledger check, 12 sent to r2 from diff/request read without a root run, 2 blocked with no commit, 1 read-only research, 1 handed back and never read, 1 currently in light run).
- **Needing round 2 or 3:** 21 units (`WORKER`: 13, `PLAN`: 2, `BOTH`: 6; 1 of the 21 went to round 3 on Opus).
- **Typical wall time where lines state it:** 11 hand-back lines state a worker wall time (median **28 min**, range **2 min to 65 min**; values: 2 [r2], 7, 8, 10, ~10, 28, 33, 38, 50, 57, 65 min; `UNITCHECK-READS-THE-CLASS-KEY`'s "about 10 min" is also repeated on its ACCEPTED line 2026-12-09T15:51:44Z, and `TESTCOMMAND-DEFECT-LINE-WHOLE-PACKAGE` q1 states "cause found in 55 min" at 2026-12-08T00:26:42Z; excluding the 2-min r2 follow-up, the 10 r1 hand-backs have median **30.5 min**, range **7–65 min**).

**Needing Round 2 or 3 (21 units):**
1. `MUTANT-RUN-COST` (r2) — "carries NO measured cost" / "MY FIRST COMPARISON WAS BLIND" — BOTH (2026-12-08T00:10:48Z, 2026-12-08T05:02:27Z, 2026-12-08T05:38:50Z)
2. `IRC-KEY-BY-RELEASE-CONTENT-NOT-PATH` (r2) — "ircInputs runs in PatchConfig.locate() on EVERY Patch/PatchedState, so every build hashes the whole release" — WORKER (2026-12-08T02:05:26Z, 2026-12-08T02:30:56Z)
3. `LAWFIX-PLACES-TESTS-BESIDE-DERIVES` (r2) — "row lawfix-anchor-without-file and TestLawFixAnchorWithoutAFile deleted while the guard they judge still stands" — WORKER (2026-12-08T02:08:30Z, 2026-12-08T02:31:42Z)
4. `W-PROSE-WAYFINDER-README-IS-THE-HELP` (r2) — "docs/wayfinder/ARCHIVE.md:3 links the deleted README (the unit made it dangle; paths.txt extended)" — BOTH (2026-12-08T02:47:59Z, 2026-12-08T02:48:24Z, 2026-12-08T02:49:53Z)
5. `CHECK-ENVELOPE-STEP-POOL` (r2) — "step-pool 0b8e9e8b1 alone: tbf-budget-one-case SURVIVED" — WORKER (2026-12-08T08:37:23Z, 2026-12-08T09:16:56Z)
6. `TOOLCHAIN-IRC-EVICTS-ENTRY-IN-USE` (r2) — "on a no-lock host the error text says ... false there" — WORKER (2026-12-08T07:28:06Z, 2026-12-08T07:35:38Z)
7. `W-FROZEN-LEDGERS-STALE-ROWS` (r2) — "The worker judged 7 of 81 rows ... six undeclared survivors" — WORKER (2026-12-08T11:03:44Z, 2026-12-08T12:43:37Z)
8. `STAGE0FRONT-SHORT-SEVEN-REDS` (r2) — "has no killer that runs alone and takes any unnamed Importer silently" — WORKER (2026-12-08T09:27:49Z, 2026-12-08T10:59:35Z)
9. `W-LINT-PRODUCT-LAW-NAMES-TEST-DECL` (r2) — "counts 0 on a real site; 2: the law's cases are source the checker refuses" — WORKER (2026-12-08T13:41:07Z, 2026-12-08T23:33:23Z)
10. `LAND-REACH-THREE-DEFECTS` (r2) — "the base leg replayed a warm plan ... depends on the base's cache" — WORKER (2026-12-08T09:42:54Z, 2026-12-08T12:06:36Z)
11. `GATE-FAST-REACH-TRIM-489` (r2) — "the cut takes checker tests from a checker edit's fast tier" — WORKER (2026-12-08T10:00:47Z, 2026-12-08T10:18:30Z)
12. `W-SELFHOST-FIX-MEMBER-MODULE-LINT` (r2) — "two member modules with one relative path share one absOf key ... wrong-file write" — BOTH (2026-12-08T10:08:59Z, 2026-12-08T11:54:44Z)
13. `GEN-HUB-SCHEMA-BYTE-WIRE-CODEC` (r2 format round) — "one whitespace line compiler/gen/contract.ergo:718" — WORKER (2026-12-08T12:49:29Z, 2026-12-08T12:57:53Z)
14. `X-NB2-BLOCK-END-RUNS-ITS-EXITS` (r2; r3 on Opus) — r2 "replaces the shape test ... failure leaving a block leaks"; r3 "semantic conflict" — WORKER (2026-12-08T10:55:05Z, 2026-12-08T15:39:59Z, 2026-12-08T16:08:50Z)
15. `GEN-SCHEMA-RECURSIVE-TYPE-DEFS` (format round -> 2nd commit) — "the mutated source is not written as the formatter prints it (FK7a)" — BOTH (2026-12-08T12:33:52Z, 2026-12-08T12:51:33Z, 2026-12-08T13:02:58Z)
16. `STD-LAW-RUNNER-COPIES-STALE` (r2) — "RED ON THE DONE: 'declared 49; PASS 48 FAIL 1'" ("the race is std's") — PLAN (2026-12-08T14:32:12Z, 2026-12-08T16:08:50Z, 2026-12-08T16:14:26Z)
17. `TEST-SIGNALS-STDERR-HAS-PLAN-NOTES` (r2) — "removed the plan notes from every plain \"ergo test\" and rewrote docs/testing.md" — WORKER (2026-12-08T15:24:55Z, 2026-12-08T15:53:24Z)
18. `W-DROP-NATIVELOWER` (r2 on Opus) — "NINE rows of staying ledgers keep a deleted killer ... residue red on exactly them" — BOTH (2026-12-08T17:54:07Z, 2026-12-08T18:45:08Z)
19. `X-NB2-MEMBER-LAW-OWNER-CAPABILITY` (r2) — "RED BY ONE NAME, the head's own: importer compiler/nb2/backend law MemberLawScoreLowersAtLoadedProvider refuted" — BOTH (2026-12-09T09:16:25Z, 2026-12-09T09:58:36Z)
20. `EXAMPLES-CATALOG-AND-CBORPACK-ALLOCATION-COUNTS` (r2) — "REFUSED: A WRONG VALUE ... lets two results share the caller's live array" — WORKER (2026-12-09T12:52:08Z, 2026-12-09T13:06:45Z)
21. `X-LAND-REACH-BATCHED-AND-SCOPED` (r2) — "dry.sh cases 21/26 pin the old lines = round 2 with dry.sh writable" — PLAN (2026-12-09T17:20:47Z, 2026-12-09T17:24:14Z)

**Dropped or Moved to Another Model (9 units):**
- `X-NB2-BLOCK-END-RUNS-ITS-EXITS` — moved to Opus for round 3 merge round while DeepSeek pool was held until 22:04Z (2026-12-08T16:08:50Z, 2026-12-08T16:10:17Z).
- `GO-MODULE-IMPORT-KEEP-NAMES-ITS-CALL` — latched DeepSeek start moved to Opus per owner directive to move held DeepSeek work (2026-12-08T17:37:20Z, 2026-12-08T17:39:23Z).
- `IRSPIKE-THREE-REDS` — held mid-turn on DeepSeek pool; stopped and continued on Opus (2026-12-08T17:39:23Z).
- `GEN-IMPORT-NAME-CLASH` (r2 merge round; r1 was Hydrogen) — started on DeepSeek (2026-12-08T14:09:31Z), held mid-turn and moved to Opus (2026-12-08T17:39:23Z).
- `LEDGER-STALE-ROWS-BIND` — latched DeepSeek start withdrawn and started on Hydrogen during DeepSeek pool hold (2026-12-08T16:15:15Z, 2026-12-08T17:40:06Z).
- `TESTEXEC-REFUSAL-STOPS-ROW-KILLER` — latched DeepSeek start withdrawn and started on Hydrogen during DeepSeek pool hold (2026-12-08T16:15:15Z, 2026-12-08T17:40:06Z).
- `W-DROP-NATIVELOWER` — held mid-turn and moved to Opus 4 min before r1 hand-back ("the work was DeepSeek's"); r2 and split children continued on Opus (2026-12-08T17:45:01Z, 2026-12-08T17:54:07Z, 2026-12-08T18:47:10Z).
- `OBS-NATIVE-HOTSPOT-NAMES-THE-ERGO-FUNCTION` — blocked/dropped at 0 commits (nb2 emitter wrote no `.ergo` lines); replaced by `NB2-EMIT-WRITES-THE-OBS-TABLE` (2026-12-08T15:11:03Z).
- `ATLAS-LUAU-WORKER-AND-PROTOCOL` — handed back (`aedd35ddb`), never read, superseded by Opus/Hydrogen `kernel/worker` (2026-12-08T23:54:41Z, 2026-12-09T18:05:29Z).
*(Note: `RENDER-W1B MESH3D` was reassigned in planning from DeepSeek to Hydrogen while the pool was held [2026-12-08T03:10:34Z], `W-LINT-PRODUCT-LAW-NAMES-TEST-DECL` r2 was bundled into Opus `LINT-LAYOUT-SITES-BACK-UNDER-THEIR-CEILINGS` [2026-12-09T00:31:10Z, 2026-12-09T03:54:36Z], and `X-NB2-LOCAL-CONTEXT-AND-CAP-ROWS` failed a move attempt and stayed on DeepSeek [2026-12-09T03:27:19Z, 2026-12-09T03:28:10Z].)*

**Questions Answered by the Root ("ANSWERED" lines naming a DeepSeek unit):**
- **Count:** **17** `"ANSWERED"` lines naming **13** DeepSeek units:
  1. `TESTCOMMAND-DEFECT-LINE-WHOLE-PACKAGE` (q1: 2026-12-08T00:26:42Z)
  2. `X-DROP-FIVE-ONESHOT-SCRIPTS` (q1: 2026-12-08T00:44:53Z; q2: 2026-12-08T02:12:49Z)
  3. `V-RESIDUE-SPEC-ITEMS-CITED` (q1: 2026-12-08T02:14:37Z)
  4. `CHECK-ENVELOPE-STEP-POOL` (q1: 2026-12-08T02:21:37Z; q2: 2026-12-08T02:32:59Z; q3: 2026-12-08T05:09:25Z; q4: 2026-12-08T05:41:47Z)
  5. `IRC-KEY-BY-RELEASE-CONTENT-NOT-PATH` (q2: 2026-12-08T02:26:26Z)
  6. `LAND-REACH-THREE-DEFECTS` (r2 q2: 2026-12-08T11:36:52Z)
  7. `W-LINT-PRODUCT-LAW-NAMES-TEST-DECL` (r2 q2: 2026-12-08T15:11:03Z)
  8. `IRSPIKE-THREE-REDS` (q1-q3: 2026-12-08T15:43:37Z; q4: 2026-12-08T15:55:47Z — before 17:39:23Z move to Opus)
  9. `W-DROP-NATIVELOWER` (q2: 2026-12-08T17:54:07Z — 4 min after move to Opus on DeepSeek's r1 hand-back)
  10. `X-NB2-MEMBER-LAW-OWNER-CAPABILITY` (r2 q1: 2026-12-09T09:26:40Z)
  11. `EXAMPLES-EXTRACT-FINDS-ITS-RECORDED-EXCHANGE` (q1: 2026-12-09T11:26:22Z)
  12. `W-GIT-SOURCE-LOCAL` & 13. `W-ATLAS-CACHE-CONTRACT` (both q1 on one line: 2026-12-09T17:49:37Z)
  *(Note: 10 more lines use lowercase `answered` or `ANSWERS:` for `OPENAPI-RESEARCH` [2026-12-08T04:59:40Z, 2026-12-08T05:02:49Z], `STD-SLICES-STRICTLY-SORTED-ROW-STALE` [2026-12-08T05:39:32Z], `LAND-REACH-THREE-DEFECTS` q1 [2026-12-08T09:42:54Z], `GATE-FAST-REACH-TRIM-489` [2026-12-08T09:52:29Z], `IRC-ENTRY-OUTLIVES-ITS-SOURCE` [2026-12-08T10:06:37Z], `W-DROP-NATIVELOWER` q1 [2026-12-08T10:27:29Z], `X-NB2-BLOCK-END-RUNS-ITS-EXITS` [2026-12-08T11:06:09Z], `X-EXT-NET-HTTP-RPC-AND-RUNTIME-REST` / `ATLAS-LUAU-WORKER-AND-PROTOCOL` / `ATLAS-DIRECT-FROZEN-PREFIX-AND-REAL-CLOCK` [2026-12-08T22:28:46Z], `X-NB2-LOCAL-CONTEXT-AND-CAP-ROWS` [2026-12-08T22:50:22Z, 2026-12-09T00:41:59Z]; `X-EXT-HOST-EXEC-TERM` q5 `ANSWERED` at 2026-12-08T05:02:27Z is model-ambiguous.)*

**Compact List of All 82 Handed-Back DeepSeek Units (verdict, first-head run, timestamps):**
1. `TASK-STATED-ENV-TEST-RED` — accepted r1, first-head green (2026-12-08T00:09:03Z, 2026-12-08T00:35:56Z)
2. `EXAMPLES-WORK-SOMETIMES-LAW-CASE-COUNT` — accepted r1, first-head green (2026-12-08T00:09:03Z, 2026-12-08T01:33:07Z)
3. `MUTANT-RUN-COST` — accepted at r1 after r2 check (33 min), first-head green (2026-12-08T00:10:48Z, 2026-12-08T05:00:56Z, 2026-12-08T05:38:50Z, 2026-12-08T13:48:52Z)
4. `FROMCHECK-EMBED-LAW-HOLDS-PACKAGE-LETS` — accepted r1 (38 min), first-head green (2026-12-08T00:13:12Z, 2026-12-08T04:32:15Z)
5. `EVAL-LEDGER-THREE-ROWS` — accepted r1 (50 min), first-head green (2026-12-08T00:17:51Z, 2026-12-08T01:25:23Z)
6. `CHECKTREE-TOKENS-SEED2` — accepted r1 (57 min), first-head green (2026-12-08T00:27:30Z, 2026-12-08T05:18:21Z)
7. `TEST-MUTANTS-CHILD-OUTLIVES-ITS-RUNNER` — accepted r1, first-head green (2026-12-08T00:37:32Z, 2026-12-08T03:45:19Z)
8. `EXAMPLES-TN1LINT-MUTANT-MEMORY` — accepted r1 (10 min), first-head green (2026-12-08T00:46:39Z, 2026-12-08T02:35:49Z)
9. `TESTCOMMAND-DEFECT-LINE-WHOLE-PACKAGE` — accepted r1, first-head green (2026-12-08T01:56:23Z, 2026-12-08T03:37:25Z)
10. `W-FIX-CHECK-SAYS-WOULD-WRITE` — accepted r1, first-head green (2026-12-08T02:01:09Z, 2026-12-08T04:54:26Z)
11. `IRC-KEY-BY-RELEASE-CONTENT-NOT-PATH` — accepted r2, first-head not run (2026-12-08T02:05:26Z, 2026-12-08T02:30:56Z, 2026-12-08T04:54:44Z)
12. `LAWFIX-PLACES-TESTS-BESIDE-DERIVES` — accepted r2, first-head not run (2026-12-08T02:08:30Z, 2026-12-08T02:31:42Z, 2026-12-08T09:17:23Z)
13. `RETIRED-PATH-WASMLOWER-TWO-LEDGER-STRINGS` — accepted r1 (7 min), first-head green (2026-12-08T02:24:10Z, 2026-12-08T02:25:27Z)
14. `W-RESIDUE-FIX-SAYS-WHAT-IT-DROPS` — accepted r1, first-head green (2026-12-08T02:27:57Z, 2026-12-08T03:27:30Z)
15. `X-DROP-FIVE-ONESHOT-SCRIPTS` — accepted r1, first-head green by name (2026-12-08T02:32:59Z, 2026-12-08T09:19:27Z)
16. `W-PROSE-WAYFINDER-README-IS-THE-HELP` — accepted r2 (r2 2 min), first-head not run (2026-12-08T02:47:59Z, 2026-12-08T02:49:53Z, 2026-12-08T03:10:55Z)
17. `W-CLIENTGEN-PROVIDER-HELPERS-ONE-HOME` — accepted r1, first-head green by name (2026-12-08T02:56:53Z, 2026-12-08T04:01:54Z, 2026-12-08T04:25:45Z)
18. `AWS-LEDGER-PUT-INT-ROW-INVALID` — accepted r1 (8 min), first-head green (2026-12-08T04:22:28Z, 2026-12-08T04:36:40Z)
19. `OPENAPI-RESEARCH` — research taken & frozen after q2, not run (2026-12-08T04:59:40Z, 2026-12-08T05:02:49Z)
20. `EXEC-STZ-WAITFOR-ROW-HANGS` — accepted r1, first-head green (2026-12-08T05:34:48Z, 2026-12-08T05:37:29Z)
21. `STD-SLICES-STRICTLY-SORTED-ROW-STALE` — accepted r1, first-head green (2026-12-08T05:39:32Z, 2026-12-08T05:40:07Z)
22. `CHECK-ENVELOPE-STEP-POOL` — accepted r2, first-head red on whole-ledger run (2026-12-08T06:05:21Z, 2026-12-08T06:46:48Z, 2026-12-08T08:37:23Z, 2026-12-08T11:24:34Z)
23. `TOOLCHAIN-IRC-EVICTS-ENTRY-IN-USE` — accepted r2 (r1 28 min), first-head not run (2026-12-08T07:28:06Z, 2026-12-08T07:35:38Z, 2026-12-08T08:48:58Z)
24. `V-RESIDUE-SPEC-ITEMS-CITED` — accepted r1, first-head green (2026-12-08T08:46:47Z, 2026-12-08T09:01:45Z, 2026-12-08T09:02:30Z)
25. `W-FROZEN-LEDGERS-STALE-ROWS` — accepted r2, first-head red (2026-12-08T08:55:16Z, 2026-12-08T11:03:44Z, 2026-12-08T12:43:37Z, 2026-12-08T14:13:30Z)
26. `STAGE0FRONT-SHORT-SEVEN-REDS` — accepted r2, first-head not run (2026-12-08T09:27:49Z, 2026-12-08T10:59:35Z, 2026-12-08T14:28:58Z)
27. `W-LINT-PRODUCT-LAW-NAMES-TEST-DECL` — r2 bundled in Opus lint head & accepted, first-head red on planted-site probe (2026-12-08T09:42:54Z, 2026-12-08T13:41:07Z, 2026-12-08T23:33:23Z, 2026-12-09T04:56:08Z)
28. `LAND-REACH-THREE-DEFECTS` — accepted r2, first-head not run (2026-12-08T09:42:54Z, 2026-12-08T12:06:36Z, 2026-12-08T13:58:13Z)
29. `GATE-FAST-REACH-TRIM-489` — accepted r2, first-head not run (2026-12-08T10:00:47Z, 2026-12-08T10:18:30Z, 2026-12-08T12:24:53Z)
30. `W-SELFHOST-FIX-MEMBER-MODULE-LINT` — accepted r2, first-head not run (2026-12-08T10:08:59Z, 2026-12-08T11:54:44Z, 2026-12-08T13:44:00Z)
31. `CHECK-S108-TUPLE-SOME-IN-CONTEXT-TAIL` — accepted r1, first-head green by name (2026-12-08T10:11:54Z, 2026-12-08T14:27:19Z, 2026-12-08T14:39:26Z)
32. `GEN-HUB-SCHEMA-BYTE-WIRE-CODEC` — accepted at r2 format commit, first-head green by name (2026-12-08T10:32:46Z, 2026-12-08T12:47:54Z, 2026-12-08T12:57:53Z)
33. `IRC-ENTRY-OUTLIVES-ITS-SOURCE` — accepted r1, first-head green (2026-12-08T10:36:31Z, 2026-12-08T14:38:25Z)
34. `CHECK-ERROR-TYPE-DECLARING-PACKAGE-CODE` — accepted r1, first-head green by name (2026-12-08T10:48:24Z, 2026-12-08T13:12:07Z, 2026-12-08T13:59:28Z)
35. `X-NB2-BLOCK-END-RUNS-ITS-EXITS` — accepted r3 (r1-r2 DeepSeek, r3 Opus), first-head not run (2026-12-08T10:55:05Z, 2026-12-08T15:39:59Z, 2026-12-08T16:08:50Z, 2026-12-08T18:06:52Z)
36. `GEN-SCHEMA-RECURSIVE-TYPE-DEFS` (format rounds) — landed after 2nd commit, first format head red on FK7a (2026-12-08T12:33:52Z, 2026-12-08T12:51:33Z, 2026-12-08T13:02:58Z)
37. `CHECK-SELF-IN-A-MEMBER-LAW-SATISFIES-ITS-INTERFACE` — accepted r1 (65 min), first-head green (2026-12-08T13:38:24Z, 2026-12-08T17:11:42Z)
38. `STD-LAW-RUNNER-COPIES-STALE` — accepted r1 after r2 proved std race, first-head red on MCP race (2026-12-08T14:14:32Z, 2026-12-08T14:32:12Z, 2026-12-08T16:08:50Z, 2026-12-08T16:14:26Z)
39. `OBS-NATIVE-HOTSPOT-NAMES-THE-ERGO-FUNCTION` — blocked/replaced (0 commits), not run (2026-12-08T15:11:03Z)
40. `PIN-LOCK-NAMES-A-STALE-PATCH` — accepted r1, first-head green (2026-12-08T15:21:30Z, 2026-12-08T15:26:01Z)
41. `TEST-SIGNALS-STDERR-HAS-PLAN-NOTES` — accepted r2, first-head not run (2026-12-08T15:24:55Z, 2026-12-08T15:53:24Z, 2026-12-08T16:04:41Z)
42. `IRC-KEY-NAMES-GOCOVERDIR` — accepted r1, first-head green (2026-12-08T15:54:57Z, 2026-12-08T15:58:51Z)
43. `GO-EXTERN-CALLS-ON-THE-IR-ROUTE` — accepted r1 (1 of 2; child split), first-head green by name (2026-12-08T16:03:00Z, 2026-12-08T16:20:23Z)
44. `MUTANTS-KILL-NEEDS-A-TEST-THAT-RAN` — accepted r1, first-head green (2026-12-08T15:45:07Z, 2026-12-08T16:08:02Z)
45. `W-DROP-NATIVELOWER` — moved to Opus 4 min before r1 back, accepted in deletion group, first-head not run (2026-12-08T17:45:01Z, 2026-12-08T17:54:07Z, 2026-12-09T04:06:02Z)
46. `GATE-NEW-REDS-NAMES-COULD-NOT-RUN` — accepted r1, first-head green (2026-12-08T22:28:46Z, 2026-12-08T23:12:30Z)
47. `MUTANTS-CHECK-APPLY-FK7A-FORMAT` — accepted r1 (held out for repo rows fix), first-head green (2026-12-08T22:28:46Z, 2026-12-08T23:14:58Z)
48. `RIFF-DROP-ORPHANED-FIXTURES-MACHINEGRAPH-GRAPHROWS-CONVSITES` — accepted r1, first-head green (2026-12-08T22:28:46Z, 2026-12-08T23:12:33Z)
49. `ATLAS-LUAU-PINNED-SOURCE-BUILDS` — accepted r1, first-head green (2026-12-08T22:28:46Z, 2026-12-08T23:12:38Z)
50. `DENSE-PUT-LOWERS-FLAT-AGAIN` — accepted r1, first-head green (2026-12-08T22:35:40Z, 2026-12-08T23:20:30Z)
51. `RESIDUE-READS-THE-WORKING-TREE` — accepted r1, first-head green (2026-12-08T22:38:27Z, 2026-12-08T23:12:41Z)
52. `OBJFMT-EMITTER-LAW-HAS-NO-CONTEXT-AT-TWO-PROVIDERS` — accepted r1, first-head green (2026-12-08T22:50:22Z, 2026-12-08T23:49:13Z)
53. `TABLE-PROGRAM-SYNCLAWS-CHECKS` — accepted r1, first-head green (2026-12-08T22:50:22Z, 2026-12-08T23:55:13Z)
54. `BUILDCOST-OOM-COUNTER-TABLE` — accepted r1, first-head green (2026-12-08T22:50:22Z, 2026-12-08T23:54:37Z)
55. `X-CLIENTGEN-E3-UNTYPED-CLOSURES-AND-FAILURE-ALIAS` — accepted r1, first-head green (2026-12-08T22:50:22Z, 2026-12-08T23:54:40Z)
56. `X-EXT-NET-HTTP-RPC-AND-RUNTIME-REST` — accepted r1, first-head green (2026-12-08T23:33:23Z, 2026-12-09T00:45:38Z)
57. `ATLAS-LUAU-WORKER-AND-PROTOCOL` — handed back, never read / superseded, not run (2026-12-08T23:54:41Z, 2026-12-09T18:05:29Z)
58. `W-NB2-LAWS-CAPABILITY-INPUT` — accepted r1, first-head green (2026-12-09T00:20:06Z, 2026-12-09T01:25:01Z)
59. `GEN-API-REPLY-FAILURE-SCHEMAS` — accepted r1 with root fmt commit, first-head red on format fixpoint (2026-12-09T00:25:14Z, 2026-12-09T06:04:54Z, 2026-12-09T06:14:59Z)
60. `W-NB2-EMIT-REG-HOMES-ACROSS-CALLS` — accepted r1, first-head green (2026-12-09T00:45:47Z, 2026-12-09T02:09:31Z, 2026-12-09T02:31:41Z)
61. `NB2-EMIT-WRITES-THE-OBS-TABLE` — accepted r1, first-head green (2026-12-09T00:45:47Z, 2026-12-09T03:02:56Z)
62. `X-NB2-LOCAL-CONTEXT-AND-CAP-ROWS` — accepted r1, first-head green (2026-12-09T05:13:04Z, 2026-12-09T06:33:24Z)
63. `CHECK-LITERAL-WHERE-NONBASIC-IS-WANTED` — accepted r1, first-head green (2026-12-09T05:30:31Z, 2026-12-09T06:09:09Z)
64. `ATLAS-DIRECT-FROZEN-PREFIX-AND-REAL-CLOCK` — accepted r1, first-head green (2026-12-09T05:55:42Z, 2026-12-09T06:32:36Z)
65. `X-NB2-MEMBER-LAW-OWNER-CAPABILITY` — accepted r2, first-head red on importer law (2026-12-09T08:04:43Z, 2026-12-09T09:16:25Z, 2026-12-09T09:58:36Z, 2026-12-09T11:12:04Z)
66. `CMD-ERGO-EMITTED-DIGEST-IS-THE-LINKED-MODULE` — accepted r1, first-head green (2026-12-09T09:33:44Z, 2026-12-09T10:46:06Z)
67. `CMD-ERGO-START-INIT-BYTES-UNDER-THE-BOUND` — accepted r1, first-head green (2026-12-09T09:40:08Z, 2026-12-09T10:09:45Z, 2026-12-09T10:10:27Z)
68. `EXAMPLES-EXTRACT-FINDS-ITS-RECORDED-EXCHANGE` — accepted r1, first-head green (2026-12-09T11:38:11Z, 2026-12-09T11:41:50Z)
69. `MODULES-SIMD-LICENCE-LAWS-HAVE-THEIR-NATIVE-OBLIGATION` — accepted r1, first-head green (2026-12-09T12:16:45Z, 2026-12-09T12:24:41Z)
70. `EXAMPLES-CATALOG-AND-CBORPACK-ALLOCATION-COUNTS` — accepted r2, first-head red on alias probe (2026-12-09T12:49:37Z, 2026-12-09T12:52:08Z, 2026-12-09T13:06:45Z, 2026-12-09T13:22:32Z)
71. `CMD-ERGO-STALE-TESTS-AND-EXAMPLES-FIVE` — accepted r1, first-head green by name (2026-12-09T13:45:09Z, 2026-12-09T13:58:52Z, 2026-12-09T14:18:19Z)
72. `STAGE0-FOLD-READS-THE-PLANS-GO-RELEASE` — accepted r1, first-head green (2026-12-09T15:32:28Z, 2026-12-09T16:49:12Z)
73. `LOWER-VALUE-PROP-FORKED-LIVE-SLICE` — accepted r1, first-head green (2026-12-09T15:36:17Z, 2026-12-09T15:57:35Z)
74. `MUTANTS-ANCHOR-LOCATE-RESPACED-UNIQUE-IN-DECL` — accepted r1, first-head green (2026-12-09T15:22:12Z, 2026-12-09T15:42:16Z)
75. `UNITCHECK-READS-THE-CLASS-KEY` — accepted r1 (~10 min), first-head green (2026-12-09T15:41:20Z, 2026-12-09T15:51:44Z)
76. `LAND-DERIVED-COMMAND-AND-REACH-REGEN` — accepted r1, first-head green (2026-12-09T16:08:40Z, 2026-12-09T16:35:17Z)
77. `W-NB2-HOST-HANDLES-EXEC` — blocked r1 (0 of 4, missing parent rows), not run (2026-12-09T16:21:07Z)
78. `CMD-TEST-SIGNAL-FORWARD` — accepted r1, first-head green (2026-12-09T16:37:05Z, 2026-12-09T16:51:17Z)
79. `X-NB2-TRY-IN-TEST-DECL` — accepted r1, first-head green by name (2026-12-09T16:43:22Z, 2026-12-09T18:21:26Z)
80. `W-PROSE-TESTING-MD-ROWS-BECOME-DATA` — accepted r1, first-head green (2026-12-09T16:43:22Z, 2026-12-09T16:55:15Z)
81. `X-LAND-REACH-BATCHED-AND-SCOPED` — in round 2, first-head not run (2026-12-09T17:20:47Z, 2026-12-09T17:24:14Z)
82. `SELFHOSTCHECK-BATCH-GO-PROGRAM-CHECKS` — r1 in root's light run `j2ptfmz`, run verdict not in the log (2026-12-09T17:27:21Z, 2026-12-09T18:23:50Z)

## 3. UNITS BOTH DID

Only one unit was worked to a hand-back by both Ember and DeepSeek: `UNITCHECK-READS-THE-CLASS-KEY` (after Ember on Linux `hel` was refused by provider `403 (RegionError)` at 2026-12-09T15:24:40Z / 2026-12-09T15:28:01Z / 2026-12-09T15:29:05Z and the same brief ran in parallel on Linux DeepSeek and Mac Ember at 2026-12-09T15:40:49Z):

| dimension | Ember (Mac) | DeepSeek (Linux) |
| --- | --- | --- |
| Head & diff | `6ef591f42`; 4 files, 2 ledger rows (also flagged macOS base red on missing `timeout` + `HEAD` refname warning, spawning `UNITCHECK-TESTS-RUN-ON-MACOS`) | `4e67c838b`; Go tool only, 3 ledger rows, Left none |
| Wall time stated | 7 min (2026-12-09T15:50:08Z) | about 10 min (2026-12-09T15:41:20Z, 2026-12-09T15:51:44Z) |
| Root's Linux run | LIGHT GREEN (`j8nmr8s`: Done 0, accept 1-5 exit 0, 2 rows killed; "same quality as DeepSeek's on this unit", 2026-12-09T16:01:44Z) | LIGHT GREEN (`j425ylz`: Done 0, accept 1-5 exit 0, 3 rows killed, 2026-12-09T15:51:44Z) |
| Final disposition | Not landed (comparison only: DeepSeek handed back 9 min earlier, 2026-12-09T15:51:44Z, 2026-12-09T16:01:44Z) | Accepted into G502 (2026-12-09T15:51:44Z) |

*(Note: `BUILDCOST-OOM-UNIT-GUARD-AND-EXEC-PEAK-RSS` was started on Linux Ember at 2026-12-09T15:08:32Z, went Held at once with "Ember did no work" at 2026-12-09T15:11:33Z, and restarted on DeepSeek at 2026-12-09T15:12:02Z, where it had not handed back by 2026-12-09T18:27:44Z.)*

## 4. FAILURE KINDS

| kind | Ember count (units) | DeepSeek count (units) |
| --- | --- | --- |
| scope break (wrote outside its paths or widened the unit) | **0** | **6** — `W-FIX-CHECK-SAYS-WOULD-WRITE` (2026-12-08T02:01:09Z, outside paths ruled in), `STAGE0FRONT-SHORT-SEVEN-REDS` (2026-12-08T09:27:49Z, `exportgen` outside paths ruled in), `GEN-HUB-SCHEMA-BYTE-WIRE-CODEC` (2026-12-08T10:32:46Z, two residue files outside paths ruled in), `TEST-SIGNALS-STDERR-HAS-PLAN-NOTES` (2026-12-08T15:24:55Z, widened test fix to CLI & `docs/testing.md`, refused), `CMD-ERGO-STALE-TESTS-AND-EXAMPLES-FIVE` (2026-12-09T13:45:09Z, ledger outside paths, plan omission), `W-PROSE-TESTING-MD-ROWS-BECOME-DATA` (2026-12-09T16:55:15Z, test file outside paths, plan omission). *(2 more asked to widen and were refused: `TASK-STATED-ENV-TEST-RED`, `EXAMPLES-WORK-SOMETIMES-LAW-CASE-COUNT`, 2026-12-08T00:09:03Z.)* |
| a law or test true by construction / a duplicate law added to satisfy a grep | **2** — `W-FLEET-SUPERVISE-MONITOR-MODEL` (2026-12-09T16:48:05Z, holds by construction), `ATLAS-UNIT-CLAIMS-AND-ROOT-IMPLEMENTOR-LAW` (2026-12-09T18:05:29Z, duplicate top-level law for grep) | **2** — `X-NB2-BLOCK-END-RUNS-ITS-EXITS` (2026-12-08T10:55:05Z, MIR shape test instead of seeded interpreter property), `W-LINT-PRODUCT-LAW-NAMES-TEST-DECL` (2026-12-08T13:41:07Z, counts 0 on real site; law cases refused by checker) |
| a missed registration (law-runner line in `runners.txt`, ledger row, docs row) | **3** — `STD-ED25519-PURE` (2026-12-09T17:39:21Z, 5 `runners.txt` lines [brief gap] + lost toolchain ledger row), `CODE-SEMANTIC-DIFF` (2026-12-09T17:49:37Z, 4 `runners.txt` lines [brief gap]), `STD-JSON-SIMD-SKIP` (2026-12-09T17:55:41Z, 2 `runners.txt` lines [brief gap]) | **5** — `LAWFIX-PLACES-TESTS-BESIDE-DERIVES` (2026-12-08T02:08:30Z, deleted row for live guard), `W-PROSE-WAYFINDER-README-IS-THE-HELP` (2026-12-08T02:47:59Z, dangling `ARCHIVE.md:3` link), `STAGE0FRONT-SHORT-SEVEN-REDS` (2026-12-08T09:27:49Z, no lone killer row), `GATE-FAST-REACH-TRIM-489` (2026-12-08T10:18:30Z, size cutoff lacked mutant row), `W-DROP-NATIVELOWER` (2026-12-08T17:54:07Z, 9 staying ledger rows kept deleted killer) |
| a false or unverified claim in a hand-back (said green or "0 callers" and the root's run or read showed otherwise) | **0** *(on `drop-uncalled-dumps` at 2026-12-09T17:57:22Z, the planner's "0 callers" was wrong and Ember caught it)* | **8** — `MUTANT-RUN-COST` (2026-12-08T00:10:48Z, no measured cost/proof), `IRC-KEY-BY-RELEASE-CONTENT-NOT-PATH` (2026-12-08T02:05:26Z, untimed 0.25 s estimate on 276 MB hash), `OPENAPI-RESEARCH` (2026-12-08T04:59:40Z, Effect lines not verified), `TOOLCHAIN-IRC-EVICTS-ENTRY-IN-USE` (2026-12-08T07:28:06Z, unmeasured real-process red + false `!unix` error text), `W-FROZEN-LEDGERS-STALE-ROWS` (2026-12-08T08:55:16Z, 2026-12-08T11:03:44Z, judged 7 of 81 rows; 6 undeclared survivors), `STD-LAW-RUNNER-COPIES-STALE` (2026-12-08T14:14:32Z, 2026-12-08T14:32:12Z, claimed 49/49 PASS, root run 48/49), `X-NB2-MEMBER-LAW-OWNER-CAPABILITY` (2026-12-09T08:04:43Z, 2026-12-09T09:16:25Z, importer law refuted), `EXAMPLES-CATALOG-AND-CBORPACK-ALLOCATION-COUNTS` (2026-12-09T12:49:37Z, 2026-12-09T12:52:08Z, wrong value on alias probe) |
| a stall or a dead session | **0** | **4** — `W-PROSE-WAYFINDER-README-IS-THE-HELP` (2026-12-08T02:48:24Z, session ended crossing answer), `W-SELFHOST-FIX-MEMBER-MODULE-LINT` (2026-12-08T10:09:22Z, r1 session ended on own assumption before answer), `CMD-ERGO-STALE-TESTS-AND-EXAMPLES-FIVE` (2026-12-09T13:45:09Z, row stayed "running" 4 h with no letter), `ATLAS-LUAU-WORKER-AND-PROTOCOL` (2026-12-08T23:54:41Z, 2026-12-09T18:05:29Z, handed back and never read) |
| a silent fallback or guess in code | **1** — `ATLAS-UNIT-CLAIMS-AND-ROOT-IMPLEMENTOR-LAW` (2026-12-09T18:05:29Z, invalid holder silently repaired to `RoleImplementor`) | **1** — `STAGE0FRONT-SHORT-SEVEN-REDS` (2026-12-08T09:27:49Z, snapshot codec "takes any unnamed Importer silently") |

## 5. HYDROGEN (2026-12-08T00:00Z .. 2026-12-09T18:27:44Z)

- **Units handed back:** **27** (excludes 3 handed back before 2026-12-08T00:00Z and accepted in window [`W-STD-JSON-CURSOR-ERGO` 2026-12-08T00:04:11Z, `X-NB2-CMP-MIN-MAX-AND-DURATION` 2026-12-08T01:36:35Z, `X-NB2-SCORE-SPECIALIZES-MEMBER-LAWS` 2026-12-08T02:02:05Z], 1 latched start moved to Opus with no work [`GO-ROUTE-FORMS-AGREE-AGAIN` 2026-12-09T02:33:53Z, 2026-12-09T02:38:53Z], and 2 still running [`CHECK-DIAG-AND-TYPES-IN-PACKAGE-LAWS-OFF-AGREE` 2026-12-09T15:08:14Z, `MERGE-HOTSPOTS-LINT-CODES-AND-NAMED-RATCHETS` 2026-12-09T17:25:35Z]).
- **Green at the first head on the root's run:** **20** (0 red on the first head; 6 sent directly to round 2 without a root run on r1; 1 currently in own run `j7sdqi9`).
- **Round 2 or more:** **9** (8 with r2 commits + 1 attribution-only r2 with no new commit on `STD-PACKAGES-LOWER-AS-TEST-ROOTS-AGAIN`).

**Hydrogen Unit List (27 units):**
1. `GEN-IMPORT-NAME-CLASH` — first-head green; r2 merge round finished on Opus, accepted (2026-12-08T10:40:47Z, 2026-12-08T12:04:36Z, 2026-12-08T14:09:31Z, 2026-12-08T18:48:26Z)
2. `X-LAND-AGREE-TRIGGER-AND-BASE-FF` — first-head green, accepted r1 (2026-12-08T16:35:34Z, 2026-12-08T16:52:53Z)
3. `WORK-GIT-GUARD-ORIGIN-LAW` — first-head green, accepted r1 (2026-12-08T16:46:38Z, 2026-12-08T16:54:40Z)
4. `DUMPS-PASS-MAPPED-UNITS` — first-head not run (paths gap -> r2; r2 rows invalid FK12a -> split child), accepted with child (2026-12-08T17:12:09Z, 2026-12-08T18:18:03Z, 2026-12-08T19:04:26Z, 2026-12-08T20:32:53Z)
5. `NB2-FUZZ-TEST-COST` — first-head green, accepted r1 (2026-12-08T18:08:53Z, 2026-12-08T19:01:23Z)
6. `TESTEXEC-REFUSAL-STOPS-ROW-KILLER` — first-head green, accepted r1 (2026-12-08T18:24:18Z, 2026-12-08T18:41:04Z)
7. `LEDGER-STALE-ROWS-BIND` — first-head green, accepted r1 (2026-12-08T19:15:46Z, 2026-12-08T20:11:23Z)
8. `DUMPS-ROWS-COMPILE-ON-MAIN` — first-head green, accepted r1 (2026-12-08T19:22:03Z, 2026-12-08T20:32:53Z)
9. `GEN-CLI-RECORD-FIELDS-FLAG-EACH` — first-head green, accepted r1 (2026-12-08T20:07:57Z, 2026-12-08T21:05:52Z)
10. `GEN-API-FIELD-DESCRIPTIONS` — first-head not run (paths gap -> r2), accepted r2 (2026-12-08T20:37:21Z, 2026-12-08T20:42:21Z, 2026-12-08T21:34:43Z)
11. `FIX-OFFERS-NO-EDIT-OUTSIDE-THE-FIXED-PATHS` — first-head not run (paths gap -> r2), accepted r2 (2026-12-08T20:39:31Z, 2026-12-08T21:11:16Z, 2026-12-08T21:46:44Z)
12. `IRSPIKE-TWO-ROWS-KILLED-AGAIN` — first-head green, accepted r1 (2026-12-08T21:18:00Z, 2026-12-08T22:50:18Z)
13. `TREE-HAS-NO-OLD-SPELLING-IN-CORPUSCELLS` — first-head green, accepted r1 (2026-12-08T21:32:48Z, 2026-12-08T21:33:42Z)
14. `NODE-INVENTORY-HAS-A-ROW-FOR-RETURN-FAIL` — first-head not run (paths gap -> r2), accepted r2 (2026-12-08T21:40:40Z, 2026-12-08T21:42:43Z, 2026-12-08T21:45:26Z)
15. `CHECKWORK-GUARD-AGREES-WITH-THE-CLOSURE` — first-head green, accepted r1 (2026-12-08T21:48:22Z, 2026-12-08T22:35:20Z)
16. `MAC-RUNNER-TRIMS-ITSELF` — first-head green, accepted r1 (2026-12-08T21:49:03Z, 2026-12-08T21:49:38Z)
17. `STD-REGEX-EXPLORE-LAWS-RUN-WITHIN-THEIR-STEP-POOL` — first-head not run (attribution r1 -> r2), accepted r2 (2026-12-08T22:28:46Z, 2026-12-08T23:14:51Z)
18. `CELL-EVIDENCE-FOLLOWS-THE-DECLARING-MODULE` — first-head green, accepted r1 (2026-12-08T22:35:40Z, 2026-12-08T23:20:31Z)
19. `RUNTIME-FS-LOCK-BINDING-DOES-NOT-WAIT` — first-head green, accepted r1 (2026-12-08T22:50:22Z, 2026-12-09T00:11:43Z)
20. `STD-PACKAGES-LOWER-AS-TEST-ROOTS-AGAIN` — first-head green; attribution-only r2 (no new commit), accepted r1 (2026-12-08T22:54:20Z, 2026-12-09T00:29:25Z, 2026-12-09T00:39:53Z)
21. `GO-ROUTE-TAIL-RENAME` — first-head green, accepted r1 (2026-12-09T01:38:44Z, 2026-12-09T02:44:27Z)
22. `ATLAS-KERNEL-WORKER-READY-FRAME` — first-head green, accepted r1 (2026-12-09T03:30:11Z, 2026-12-09T03:44:31Z)
23. `LINT-ORPHAN-PACKAGE` — first-head own run `j66dvip` green, sent to r2 on root's home/Done read, accepted r2 (2026-12-09T07:41:34Z, 2026-12-09T08:14:13Z, 2026-12-09T09:14:13Z, 2026-12-09T10:04:13Z)
24. `CMD-ERGO-HOME-WITNESS-RUN-ENDS` — first-head not run (r2 on root's read), accepted r2 (2026-12-09T12:04:16Z, 2026-12-09T12:12:14Z, 2026-12-09T12:44:52Z)
25. `ATLAS-KERNEL-VM-REPLAY-LOG-IS-THE-STATE` — first-head green, accepted r1 (2026-12-09T15:22:12Z, 2026-12-09T15:29:04Z)
26. `ATLAS-KERNEL-A-RESTARTED-WORKER-REPLAYS-ITS-LOG` — first-head green, accepted r1 (2026-12-09T16:22:51Z, 2026-12-09T16:29:44Z)
27. `SELFHOSTCHECK-EXPR-TYPES-AGREE-WITH-THE-GO-CHECKER` — r1 in root's own run `j7sdqi9`, verdict not in the log (2026-12-09T16:59:53Z)

## 6. LIMITS

- **Unit kinds differ across models:** Ember (18 units, all 2026-12-09T15:40:49Z..18:27:44Z) received C++ Luau worker/fixture units (3), pure-Ergo `std` packages/SIMD (3), Opus-designated model/compiler units (`w-fleet-supervise-monitor-model` [2026-12-09T17:00:58Z], `work-ergo-structural-merge` [2026-12-09T02:08:42Z], `check-summary`), and doc/dead-dump/ledger/test fixes (9), with **0** `nb2` native-backend codegen/lowering implementation units. DeepSeek (82 units) carried `nb2` native lowering/emission/externs (`X-NB2-*`, `W-NB2-*`, `X-EXT-*`, `NB2-EMIT-*`), Stage 0/self-hosted checker and Go-route lowerer fixes, toolchain/IRC/lander/mutants/residue tools, and red-on-main repairs. Hydrogen (27 units) carried code generators (`GEN-*`), self-hosted lint/dumps/expr-type agreement, Go-route lowerer/cmd fixes, and Atlas worker replay.
- **Controlled overlap is N = 1:** Only `UNITCHECK-READS-THE-CLASS-KEY` ran the same brief to completion on both Ember and DeepSeek (2026-12-09T15:40:49Z, 2026-12-09T16:01:44Z).
- **Host, pool, and wall-time comparability:** Ember ran only on the Mac (region 403 on Linux `hel`, 2026-12-09T15:29:05Z; Mac disk hold at 10 GiB free, 2026-12-09T17:42:06Z) with Mac-measured wall times on 14/18 units. DeepSeek and Hydrogen ran on Linux `hel` under 32-core loads up to 166 (2026-12-09T18:23:50Z) and multi-hour pool/width holds (2026-12-08T00:46:00Z, 2026-12-08T02:25:29Z, 2026-12-08T16:08:50Z, 2026-12-09T00:54:03Z), with wall times logged on only 11/82 DeepSeek hand-backs and 4/27 Hydrogen hand-backs.
- **Question channel asymmetry:** DeepSeek asked directly on Linux; Ember questions were relayed via the Mac root only after 2026-12-09T16:37:05Z (7 `ANSWERED` lines); Hydrogen (`agy`) briefs disabled questions ("no question channel", 2026-12-08T09:09:46Z, 2026-12-08T19:05:00Z).
- **Unfinished tail and unlogged costs:** 0 Ember heads have completed a landing chain onto `main` yet (G502 unlanded; 5 Ember units still in root runs at 2026-12-09T18:23:50Z), and token/quota/retry counts per session are not in the log (2026-12-09T15:11:33Z).

## Summary of Totals
- **Ember (18 units):** 10 first-head green, 3 first-head red (2 only `runners.txt` brief gap), 5 not yet run / in run; 9 accepted (in G502, 0 landed yet + 1 green comparison head); 3 round-2 sent (1 WORKER, 0 PLAN, 2 BOTH) + 1 held for r2 (BOTH); wall time median 9 min (range 2–42 min across 13 exact r1 times, + 1 at 14–18 min and r2 6 min).
- **DeepSeek (82 handed-back units, +1 model-ambiguous):** 57 first-head green, 8 first-head red, 17 not run / blocked / in run; 21 needed round 2/3 (13 WORKER, 2 PLAN, 6 BOTH); 9 dropped or moved; 17 `ANSWERED` lines (13 units); stated wall-time median 28 min (range 2–65 min, 11 lines).
- **Hydrogen (27 handed-back units):** 20 first-head green (0 first-head red, 6 sent directly to r2, 1 in run); 9 needed round 2+ (including 1 attribution-only r2 with no new commit).
- **Both did (1 completed unit):** `UNITCHECK-READS-THE-CLASS-KEY` — both light green at equal quality; Ember 7 min (comparison), DeepSeek ~10 min (accepted first).
- **Failure kinds (Ember vs DeepSeek units):** scope break 0 vs 6; true-by-construction/dup-law 2 vs 2; missed registration 3 vs 5; false/unverified claim 0 vs 8; stall/dead session 0 vs 4; silent fallback/guess 1 vs 1.
