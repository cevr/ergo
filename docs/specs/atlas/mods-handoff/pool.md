# The pool

The pool chooses the login each request goes out on, across a provider's logins and across hosts. It holds a login its provider refuses, paces spend evenly toward each weekly reset, and latches a start it cannot admit yet instead of refusing it.

Sources: `mods: README.md` (§Pool, §Opus latched when held, §Pace and effort, §Rate-limit resets, §Antigravity quota), the mods git log, the daily riffs, and unit `pool-worth-read-is-bounded` with the `pair-1215b` findings.

## 1. What we built

- **Logins.** Each provider's OAuth logins live in a login store (one slot file per login, under a SQLite lock). Tokens refresh 5 to 7 minutes before expiry, refreshes from one store are spaced 3 s apart, and the usage sweep uses a read that never refreshes. A login whose refresh token was refused shows as *lost* in the alerts, naming the slot to sign in again. Providers: Anthropic, ChatGPT (paced only, never switched), OpenCode Go (keys placed and refreshed without restart, `33c43c73`), and Antigravity on the Google plan through its official CLI.
- **The pace line.** Each account follows its own weekly line: 99% of the week spent evenly, plus 5 points of leeway. Admission pools only the positive room of accounts that can serve the model now, so an exhausted account cannot cancel another's room. A 5-hour window at 90% used, or a week at 99%, holds that account. Starts the fleet has made but the readings do not show yet count once against the room.
- **Worth and forecast.** A start is priced by what completed agents of its kind were *worth* in spend (learned from each step's tokens in a spend store), with the old tally only as a fallback (`c7440403`, `d608a28e`). An account with no fresh reading admits what its provider's data says until a rate gives a start a worth (`3f908a85`). A login whose last usage read failed sends on its last reported limits and is never held by Worth (`16735e64`).
- **Holds and latches.** A refused request is held for that login with the narrowest readable end: a usage limit holds only its model, and an unknown kind is held 60 s. The request is retried at once on another login. A new subagent start that the pace or the Sabbath holds is *latched*: its child session is made at once, the call answers with why and when it opens, and the start opens on the same model when the pace allows (no fallback model). A follow-up to a latched child is refused until it opens.
- **Cache affinity.** While a session's cache lives, its next run stays on that login, and only a hold moves it (see cache-efficiency.md). Each provider has its own lifetime: Anthropic 5 minutes or 1 hour, OpenAI 30 minutes on newer models, OpenCode Go 30 minutes (`97ba2c5a`).
- **Usage words.** Every figure shown to a person or an agent is the share USED out of 100%, such as `70% used of 100%`. A threshold names the line it holds at. Never "left", "room" or a bare percent (`mods: mods/pool/usage-text.ts`; every message pinned in `cmd/pool/usage-wording.test.ts`).
- **Silent peers.** A Go start that needs the launch agreement of a peer host that does not answer waits once, then passes (`e5eacccb`, `779484cc`).

## 2. Rules and proofs

- One pool law for every provider: `mods: mods/pool/PoolLaw.tla` and its failing-first tests (`89e6a71e`), eight admission laws.
- Pace and resets: `mods: mods/pool/DynamicPace.tla` and `ResetPolicy.tla`, checked with `everystate` by `scripts/verify-pool-pace.ts`, which replays reachable states against the TypeScript admission function. Launch rounds: `LaunchRound.tla`.
- Aggregate `AccountPool` (`mods: mods/pool/account-pool.ts`): every command decided only from state, input and clock; laws in `mods/pool/laws.ts`.
- Worth reads stay bounded: `mods: mods/pool/opencode/usage-revision.test.ts` (at most 501 keys touched per read at any store size; red at base with 1,018 keys at 1k).

## 3. What we measured

- **Worth read cost** (verifier, compiled binary, measured Dec 15). Before: a read at 200k keys blocked the server loop 395 to 423 ms, and 80 to 114 ms at 50k. After: 1 to 18 ms at 200k. In a 5-minute soak at 50k keys, with a usage write every 3 s, the longest block was 31 ms. Learning worth was made linear in the kept samples (`9f078562`).
- **Launch timeouts**: 17 parallel subagent starts failed on Dec 14, when a silent peer's wait queued past a 25 s client timeout. They fell from 17 to 1 after the fix went live (riff Dec 15).
- **Login moves**: see cache-efficiency.md (Anthropic mid-lifetime moves: 1 on Dec 15).
- **A move's cost** (`mods: README.md` §Pool, measured Nov 8): a session left a login at 94% of its 5-hour window 80 s after its last request, and wrote 198k tokens again. That is why the share of a window alone never moves a warm session.

## 4. What failed or was reverted, and why

- **Holds that froze everything** (Nov): a hold written through one path came back through a bare 429 on another. About 30 waiters fired in the same 5 s when a hold ended, and the pool re-held itself every 5 minutes. Atlas already has these as R16.1 to R16.6 (units.md §16).
- **A start silently rerouted** to another model was refused by its provider, and the orchestrator never knew. Atlas has this as R16.5.
- **One global lifetime** (Claude's hour) applied to OpenCode Go. Its sessions moved logins at a 7-minute gap, because the pool thought the cache was dead (`pair-1215b` r2 probe: a move to the other key at a 7-minute gap before the fix; after it, the session stays on its key through 29 minutes, and moves after 31 minutes idle or at once on a 429).
- **Unasked reset claims** were turned off and then back on (`3ac76261`, Nov 11). Reset claims are now one per account, window and period.
- **The worth read scanned every key** on each read (see §3), invisible until a verifier ran 200k keys on the compiled binary.

## 5. Still open

- **Hold causes recorded on rows** (`f592ddf3`, `1dd77e09`, Dec 15): every hold records its cause and failed usage-read holds display without a fake rate-limit kind. On Dec 16, held worker time across 24 h measured 1,029.4 worker-minutes across the three hosts: 792.8 m on Google/Antigravity quota holds, 230.2 m on OpenCode Go RPM and transient holds, and 5.9 m on Anthropic pace/usage-read holds.
- **Rate-limited Anthropic usage reads with `retry-after 0 s`** (measured Dec 16): two hosts polling the same 7 shared Anthropic logins logged 4,572 `rate limited, retry-after 0 s` usage-read warnings in 24 h (4,240 on the workbox, 332 on the Mac) because a `0 s` retry-after applies no minimum backoff (proposed Dec 16).
- **The Google plan weighting ask**: answered and built on Dec 16; see §7.4 (corrected Dec 16: the first delivery said no source was found).
- Codex/ChatGPT is paced by its own usage endpoint and headers, but the pool does not switch its login.

## 6. For Atlas

Atlas documents: `docs/specs/atlas/spec.md` §5 and `docs/specs/atlas/machines.md` M10 (pool), M3 (limit) and M5 (rotation); `docs/specs/atlas/units.md` §4 and §16.

- **Atlas already has** the fleet pace line (99% + 5%), unsettled fleet starts, soonest-resetting preference, a single wake at the exact opening, resets once per period, owner pushes, the refusal desk, no herd, no silent reroute, and masking at the source (R0.8).
- **Adds:**
  1. *Cache affinity in placement* (`NeverMidLifetime` unless held), with a per-provider lifetime table. M5's `NeverMidTurn` is weaker than what the ledger shows we need.
  2. *Worth*: price a start by the measured spend of completed agents of its kind. Admit by provider data until a rate is known. Never hold by Worth a login whose reading failed.
  3. *Latch, do not refuse*: a held start becomes a child record at once, with its opening time; the parent is told; the start opens on its own model.
  4. *Bounded reads* of usage stores: a revision token plus a rolling page, never a full scan per read.
  5. *Usage wording as a law*: "N% used of 100%" everywhere, pinned by one test listing every message kind.
- **Do not copy:** the per-location plugin copies sharing one storage, the legacy-id rewrite, the HTTP header carrying the lifetime, and the slot-file store format. These exist for OpenCode's plugin model and Claude's old login files.

## 7. Added Dec 16

### 7.1 Held starts open on time under stalls
- **What happened.** With dozens of starts latched on one hold and the server loop stalling, held starts opened late. The opener queued one entry per ask, ran every decision under one lock, and waited 25 s for each unanswered pool reservation, for every latch in turn.
- **Evidence** (measured; unit `held-starts-open-under-stalls`, law `cmd/pool/pool-held-starts-stalls.sim.test.ts`, 40 latched starts with a 5 s stall after each step, seeds 1, 7, 13 and 19): at the base 25 of 40 starts opened late, up to 126 s after their hold ended, on all four seeds. At the head all 40 opened on time. Verifier `pair-1216c` saw at most 7 s late on the new build. An earlier fix the same day (`go-held-starts-open-on-time`, verifier `pair-1216a`, a real scratch server) found the same opener on the old build repeating "opener could not be asked" every 65 s and never opening.
- **The fix** (mods `8c8fe989`, `2afe1bb3`): one opener queue entry per latch, with its answer kept for a wake that asks again; a held latch decided at its own time by its own timer; children started outside the lock; one try per silent peer (the tries on a silent peer stay at 2), not 25 s per latch; a cause and a real next try on every hold, logged once per cause; the opener's retry doubling from 5 s to at most 60 s. A Claude lease no longer holds a Go start.
- **Rule for Atlas:** a hold always carries its cause and a real next try. A slow or silent peer costs one wait, never one wait per waiter. A decision runs at its own due time, outside any shared lock. (measured)

### 7.2 Force: one boolean on a start, on the owner's word only
- **What it is** (mods `afbd248a` and after; TLA+ `mods/pool/ForcedStart.tla`): a subagent start may say `force: true`. It counts only from a root session or the orchestrator; a worker's force is ignored, and its answer says so first. A forced start, and its child's requests until that run hands back or is stopped, pass only the month's and the week's spend-evenly lines of the pool it lands on. The 5-hour line, a missing reading, provider refusals and retry-afters, a spent window, a sign-in, the launch agreement and the Sabbath all hold as before. The force is kept across a hold that ends a turn and resumes the run, and across a server restart. It ends when the run hands back, is interrupted, the session is removed, or the orchestrator starts the child again without force. Status counts each day's forced starts and tokens per pool, and names each account past its month line with its projected run-out.
- **What it replaced** (measured, mods git log, Dec 16): a `month` field on the push, which lifted a pool's month line for every start under that push (`7bb04f50`, 09:34). The force replaced it the same morning (`afbd248a`, 10:27), and the push's `month` field was removed; an old stored push that has it still decodes.
- **The owner's word** (mods `f0701442`, the orchestrator's prompt): an orchestrator forces a start only when the owner says so, for the work he names, never by its own judgment. A held start waits.
- **Verifier findings** (measured): `pair-1216c` round 1 found that a worker's ignored force on a latched start said nothing about the force. Fixed in `1745b82f`: a latched start that asked force now says first what came of it ("forced by its orchestrator, and held now by a hold force never passes"). The same fix found that an opened forced latch told the pool of its force only after its child was prompted, so the child's first request was held at the month line.
- **Rule for Atlas:** passing a spending limit is one explicit flag on one start, scoped to one run, granted by the orchestrator and only on the owner's word. It names exactly which lines it passes, and every other hold stays. A scope wider than one run (a push that lifts a line for everything) was replaced within an hour. (proposed)

### 7.3 A spent window's hold read back as "unreadable"
- **What happened** (measured; unit `spent-window-hold-names-its-window`, mods `fd331680`): a login whose month window read 100% got a hold until that window's reset, about 25 days away. The stored-hold reader refused any hold longer than 7 days, so after a restart the hold came back as "a login's hold record is unreadable".
- **Evidence:** the law `cmd/pool/pool-go-spent-window.sim.test.ts` with `mods/pool/opencode/ledger.test.ts`: 7 fail at the base, 20 pass at the head.
- **The fix:** a hold that waits out a spent window stores that window (its name and reset time). It reads back only if its end is at or before the reset, and the reset is within the window's own length (5 hours, 7 days, 31 days). A refusal hold, with no window, keeps the 7-day limit. Older stored holds get their window from the login's stored reading, or stay unreadable with a cause that says why.
- **Rule for Atlas:** a stored record's validity bound comes from what the record describes, never from one constant for all records. Store the thing that sets the bound beside the record. (measured)

### 7.4 The Google plan: per-model weights and three models
- **Weights** (measured; unit `google-plan-is-its-own-pool`, mods `7c03f20e`, law `cmd/pool/pool-law-antigravity-weights.test.ts`): Antigravity's Gemini models are one quota meter, but they cost different amounts. The pool now counts their tokens in Neon units: Hydrogen 0.5, Neon 1, Carbon 4/3. Neon's records are unchanged. The ratios come from Google's reported API prices (Hydrogen 1 : Neon 2 : Carbon 8/3); Google publishes no quota numbers, so re-check them when prices change. The owner approved these weights on Dec 16.
- **Three models only** (measured, mods `ca066e43`): Antigravity workers run only Gemini 4 Hydrogen, Neon and Carbon. Any other model is refused before a prompt is sent, in words that name the three.
- **The riffs' planner order** (the owner's answer, Dec 16; mods `8ae8de41`): the Ultra route (the fork's `google-ai-plan` route, a separate monthly allowance) first, then Antigravity's Carbon, then the root's own model. The riff's first line says which ran and why.
- **Settled (Dec 17 owner decision):** the flat-rate Ultra route gets no pool in either the mods or the harness; riffs try it first and fall back on refusal (verified Dec 19: Ultra refused on expired sign-in and fell back cleanly to Antigravity Carbon).
- **Rule for Atlas:** a pool weighs a model's tokens by its price on the shared meter. A route the harness spends on needs its own pool, even when it has no usage read. (proposed)

## Dec 17: sign-ins a restart or a profile can lose
- **What we measured:** one host's Antigravity pool read "sign-in expired" for three days while the plain command-line tool on the same host could be signed in. The pool reads a managed profile with its own token file; the plain tool keeps its token in the kernel keyring of the session that signed in, which the server's session does not share. Two sign-ins went to the wrong place before the third reached the pool's profile.
- **Owner's decision (Dec 17):** the flat-rate planner route gets no pool, in the mods or in the harness. Drop the "proposed" line above.
- **Rule for Atlas** (proposed): a pool that reports "sign in" prints the exact command for the profile it reads, and tests the sign-in with its own read before saying it holds. One sign-in store per account per host, a file the service owns, never a session keyring.

## Dec 19: post-hold burst admission piles onto one login
- **What we measured:** when the Sabbath hold lifted at 21:39Z, four held implementors on the Ergo box were admitted simultaneously onto the same login within 8 seconds (494k cold writes) and rebalanced onto another login 4 seconds later on their second step (412k `login` rewrites; plus 242k on the workbox 7.3 minutes later = 654k rewrites in 7 minutes). Login affinity on resume (`a4782223`) and 1-hour grown size across restarts (`284933d3`) are on `mods` main awaiting `pair-1219a` install.
- **Still open / Rule for Atlas** (proposed): when a hold or window reset releases multiple waiting requests at once, count each just-admitted cold resume against that login's in-flight load before admitting the next waiting request, so simultaneous releases spread across eligible logins on step 1 instead of rebalancing on step 2.

## Dec 25: a hold whose way out never came

- **What we measured:** a start was held two days running because the login's usage reading was stale (102 and 101 minutes old; the limit is 43). The hold named a retry time. Two retry times passed and no reading was taken: it only aged, to 105 minutes. The login had used 1% of its week.
- **What failed:** the hold says "the pool reads it again at its next usage read", but nothing about the held start causes that read. Why the readings stopped is not found.
- **For Atlas:** a hold must cause the event that ends it. A start refused for old evidence asks for new evidence, within the provider's own limit on reads.

## Dec 29: a stale reading that holds every start

- **What we measured:** the Antigravity group was held for a third day because its usage reading was old (138 minutes, against a bound of 43), with 3% of the week used. The hold says the pool reads again at its next usage read; the tool's text says the provider is read only on request, so nothing may ever renew it (inferred).
- **For Atlas:** a hold for a stale reading must itself ask for the new reading.

## Dec 30: the renewal covered one of two holds

- **What we measured:** the fix that renews an old reading was installed, and the group was still held: four fresh quotes in three minutes each moved the hold one minute on and began no read.
- **What failed:** the renewal is tied to one cause of a hold (width). A reading too old to count is refused earlier, by the pace rule, under another cause (usage unread). The law tested only the first.
- **For Atlas:** renewal belongs to the state "this reading is too old", not to one of the refusals it can produce. Test every refusal that names a stale reading.
