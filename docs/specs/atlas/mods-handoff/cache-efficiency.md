# Cache efficiency

Prompt caching is the largest lever on cost. The fleet sends 4.4 to 7.3 billion prompt tokens on a working day (1.0B on a Sabbath), and 98% of them already come from the cache. What is left is a few avoidable causes, and each one has a known fix.

Sources: the daily riffs of 2026-12-10 to 2026-12-15 and the weekly riff of 2026-12-13 (labelled "riff <date>"), the proposals file the riffs feed, `mods: README.md` (§Cache, §Idle compaction, §Pool), the mods git log, and the Dec 15 verifier findings of unit `pair-1215b`.

Efficiency is `cache read / (cache read + cache write + uncached input)`. The target is 99.99% where we control the cause.

## 1. What we built (what a user or agent sees)

- **A cache-miss row.** A turn that lost a large cached prefix (20k tokens or $0.10) ends on one row, for example `◌ cache miss · 48k tokens · $0.17 · expired during a 4s shell call`. The sidebar shows `Cache 91% · missed $0.42 · expired`. (`mods: mods/cache/line.ts`)
- **A ledger of every request.** One JSON line per request: a fingerprint of the prompt (each tool, each system paragraph, each message part, hashed), the login it went out on, the lifetime it asked for, and a verdict against the session's previous request. The verdicts are `first`, `hit`, `uncached`, `model`, `expired`, `login`, `compaction`, `prefix` (with the first changed segment) and `unchanged`. The newest judged request of each session is kept on disk, so after a restart the first request is judged `restored`, not `first`. (`mods: mods/cache/request-log.ts`, `mods/cache/fingerprint.ts`, `cmd/cache/server.ts`)
- **An audit.** It classifies each break (first match wins): `model-switch`, `compaction`, `ttl-expiry`, `login-move`, `ttl-switch`, `restart`, `tool-set`, `system-prompt`, `message-edit`, else `dropped`. It also prices each lifetime choice. A static mode checks the setup against seven caching rules: no dynamic data in the system prompt; inject through messages and never edit the system prompt mid-session; a stable tool set; no model switch in a thread; small dynamic content; compaction and subagents share the parent's prefix; the lifetime fits the gaps. (`mods: mods/cache/audit.ts`, `mods/cache/rules.ts`)
- **Keep-warm.** While a session waits on work that will resume it, one guarded ping goes out just before its cache lapses. A ping is the cached prefix plus about 40 prompt tokens and 16 output tokens. Nothing is added to the transcript. (`mods: mods/cache/keep-warm.ts`, `mods/cache/host/keep-warm.ts`, `cmd/cache/keep-warm.ts`; built Dec 10, `e4f9984b`)
- **A cache-lifetime lever on the subagent tool** (`cacheLifetime`, "5m" or "1h"). The orchestrator sets it when it knows better than the default (built `e4f9984b`). The default per role is still 5 minutes, and the pool raises it to the hour once a session outlives 5 minutes.
- **Login affinity.** A session stays on the login that holds its cache while the cache lives. It moves only when that login is held. (`mods: mods/pool/placement.ts`, `accounts.ts`)
- **Compact before a move.** When the pool is about to move a session to another login, the session compacts first, if that is cheaper than writing the whole prompt again. A *derived checkpoint* (a view of the session's own log, written with no model request) makes this pay above about 64k tokens. (`mods: mods/idle-compact/idle.ts` `beforeMove`, `mods/orchestrate/checkpoint-way.ts`)
- **Idle compaction.** A large idle main session compacts shortly before its cache expires, while the summary request can still read the prefix from cache. It compacts only when that is cheaper than letting the cache lapse. It never compacts a session that waits on its own background work, a running child or a held start (fixed Dec 15, `4fdffb83`).
- **Frozen prefixes.** Each of these is frozen per session, byte for byte, at the session's first request: the kernel's tool catalog, the direct tools, the reply-style section and the memory digest. Later changes reach new sessions only. A change to the tool set is announced once, as a message at the tail. (`mods: mods/kernel/frozen.ts`, `mods/prime/reply-style.ts`, `mods/memory` digest)
- **History decoded once per Step** (fork). A runner Step decodes a session's history once and then decodes only the rows that changed. It also reads its Session and credentials once while it prepares. (fork commits `e30f14a87f`, `21bda5d646`, `fbeddf8fcf`)

## 2. Rules and the proofs a builder can read

- Keep-warm promise: at most one ping per lifetime window; never while a real turn runs; never on a login the session has left; a schedule a stop interrupts is armed again at the start. TLA+: `mods: mods/cache/KeepWarm.tla`, with invariants `NoDoublePing`, `NoPingInTurn`, `NoPingOnMovedLogin`, `NoLostSchedule`, `NoLostCallWait` and eight mutant configs (`noCancel`, `noLoginCheck`, `sendFirst`, `noWindow`, `volatile`, `oneTimer`, `noCallArm`).
- Which waits count: a held wait is never lost; a finished subagent is never pinged; nothing is pinged over the Sabbath rest. TLA+: `mods: mods/cache/KeepWarmWaits.tla` (`NoLostHeldWait`, `NoPingDone`, `NoPingInRest`; mutants `detachedHolds`, `idleFinishes`, `restPings`, `volatileWaits`).
- Ping timing: the margin before lapse is `min(lifetime/12 + 35 s, lifetime/2)`. That gives about 4 minutes on a 5-minute cache and 55 minutes on an hour. Stop rule (ski rental): the pings of one wait together never cost more than one rewrite, which is never worse than twice the best choice in hindsight. (`mods: mods/cache/keep-warm.ts` `marginOf`, `dueAt`, `pingCostUsd`)
- A ping asks for the lifetime its cached prefix was written with, never the pool's current one. Anthropic keeps one cache per lifetime: a request that raised 5 minutes to an hour inside the 5 minutes read none of it (13 of 13 in the Nov ledger, measured, `mods: README.md` §Pool). Law: `mods/pool` ping-lifetime tests; verified by run in `pair-1215b` r2 (pings at +4, +6, +7 and +61 minutes after a 5-minute prefix all ask for 5 minutes and are admitted).
- A refused or rate-limited ping is one request, never a retry loop (`29e72a8d`; verified r2: one request reached the provider).
- Idle compaction prices both ways from catalog prices. On Opus 5.5 it pays above about 148k prompt tokens with an hour's cache and above 200k with 5 minutes (`mods: README.md` §Idle compaction).

## 3. What we measured

| Date | Fleet efficiency | Ledger (controlled providers) | Note |
| --- | --- | --- | --- |
| Dec 10 | 98.24% | 97.82% | first riff |
| Dec 11 | 98.38% | 98.21% | keep-warm shipped 22:02Z |
| Dec 12 | 97.58% | 97.14% | Sabbath cold resumes; 98.81% controlled |
| Dec 13 | 98.08% | 97.95% | |
| Dec 14 | 98.16% | 98.08% | |
| Dec 15 | 98.29% | 98.31% | 98.35% after 17:17Z |
| Dec 16 | 98.35% | 98.35% | 98.39% after 16:43Z; 41.1k turns, 6.33B prompt tokens |
| Dec 17 | 98.34% | n/a | Mac 98.61%, Ergo box 98.05%, workbox 98.54%; 34.6k turns, 5.77B prompt tokens |
| Dec 18 | 98.61% | n/a | Mac 98.55%, Ergo box 98.60%, workbox 98.65%; 31.4k turns, 5.87B prompt tokens |
| Dec 19 | 97.06% | 97.86% | Sabbath window (1,686 turns, 295.3M prompt tokens): Mac 91.70% (98.12% post-Sabbath), Ergo box 96.50%, workbox 98.45% |
| Dec 20 | 98.55% | n/a | Mac 98.44%, Ergo box 98.32%, workbox 98.80%; 17.1k turns, 3.09B prompt tokens |
| Dec 21 | 98.68% | n/a | Mac 98.65%, Ergo box 98.52%, workbox 98.96% (best of the week on two hosts); 41.7k turns, 7.29B prompt tokens |

Measured, from the riffs (OpenCode's session database and the ledger). The 7-day fleet figure to Dec 13 is 97.99%, over 35.7B read and 570M written (riff weekly 2026-12-13).

Causes, before and after their fixes (all measured, riffs):
- **5-minute expiries inside an hour** were the largest avoidable cause on Dec 10: 86 breaks wasted 13.28M write tokens. Two kinds: 41 missed by 0.1 to 5 minutes during long shell steps, and 45 expired in the 10 to 60 minutes an implementor and a verifier waited on each other. After keep-warm learned the right waits (Dec 12 to 14), expiries fell to 0 on Dec 13, rebounded when idle subagents were marked finished or pings raised their own lifetime, and fell again after `cf46e4ea`, `29e72a8d`, and `1be0c748` (Dec 15–16): 89 breaks / 12.16M write tokens on Dec 15 down to 38 breaks / 5.15M write tokens on Dec 16 (-57.6%; 32 after install = 4.25M across 1,498 keep-warm pings and 0 retry storms). The remaining 32 post-install breaks exposed why `1be0c748` alone is not enough: an implementor starting below 80k on 5 minutes and growing on hits to 250k–338k stays on 5 minutes until an expiry, and `keep-warm` stops pinging it during the 13 to 48 minutes it sits idle awaiting a sibling verifier.
- **Keep-warm through verification waits** (`3d9cdc34`, `f4ea1d6b`, live on all three hosts from the 02:20Z install on Dec 17) cut Anthropic ≤1 h expiry writes per hour: Mac 133k→63k, Ergo box 132k→55k, workbox 186k→14k. The full day still came to 8.06M, because 15 of its 24 hours ran on the old build. What remains is mostly **resuming on another login**: of 33 sub-hour expiries whose request asked for 1 h (5.32M writes), 31 had a prefix written at 5 minutes and 22 moved login on resume. The ledger files these as "expired", not "login", so the login cause undercounts (riff Dec 17, measured).
- **Mid-lifetime login moves**: 11.68M write tokens on Dec 10, then 4.29M on Dec 11 (derived compaction before a move, plus sticky logins). On Dec 15 Anthropic had 93,167 write tokens from 1 move (-97.7%), and on Dec 16 376,279 write tokens across 6 moves when two logins reached 100% weekly Fable. On OpenCode Go, fixing the 5-minute pin to match Go's 30-minute cache (`97ba2c5a`) cut 5–30 minute login moves from 17 on Dec 15 to 0 across all three hosts on Dec 16 (total Go moves fell 36 → 20 on the Linux Ergo box, all 20 under 5 minutes on RPM holds, lifting Go Flash efficiency from 97.03% to 98.12%).
- **Prefix drift**: 27 breaks / 1.51M write tokens on Dec 15, and 29 breaks / 1.51M write tokens on Dec 16 across all three hosts (1.26M from 25 early root user-part mutations and 317k from 5 live skill-list updates).
- **A Mac outage** (Dec 15, swap-full reboot, 7 h 26 min) expired 7 warm sessions: 1.32M write tokens.
- **Lifetime pricing** (the standing question, priced over each session's real gaps by the riff, labelled priced): plain 5 minutes is the worst policy in every band. On Dec 16, over 161 Anthropic sessions (20,409 requests), the live grown-lifetime hybrid (427.41M turn input-equivalent, 441.12M including 1,498 keep-warm pings at $68.53) beat every uniform policy: 1 hour 455.04M, 5 minutes plus keep-warm 467.18M, plain 5 minutes 554.41M. By band on Dec 16: 1 hour wins all `>200k` bands for implementors (200.13M vs 212.97M), verifiers (77.18M vs 80.21M), and orchestrators (104.70M vs 106.49M), while 5 minutes plus keep-warm wins `<200k` implementors and verifiers. An earlier pool measurement, over 43 hours of role steps: "outlived 5 minutes → hour" saved about $19 of $538 on the Mac and $189 of $898 on the workbox; an hour throughout saved $177 on the workbox and cost $43 on the Mac (`mods: README.md` §Pool, measured Nov).
- **Standing context**: a fresh Mac orchestrator pays about 65.4k characters (about 16.3k tokens) before any history. A leaf subagent pays about 49.9k characters. 52 of 66 global automatic skills were never loaded in a week of 227,022 turns (riff weekly 2026-12-13, measured).
- **History decoded once**: a 5,000-message history read went from 20.74 ms to 0.79 ms (cached). Correct after failures injected at every statement (verifier `pair-1215b` r2, measured).
- **Dec 18, all three hosts** (riff, measured from each host's message store and cache ledger): fleet efficiency 98.61% (98.34% Dec 17). Expiry writes 17.3M, of which 6.47M came from gaps under 1 hour (our part: a prefix written at 5 minutes, or a resume on another login) and 7.5M from gaps of 2 hours and more (idle, mostly outside our control). Example: a 325k implementor prefix written at 5 minutes on one login, resumed 30.5 minutes later on another at 1 hour, rewritten whole. The earlier `system[2]` paragraph drift is gone; `system[4] ¶1` now changes on all three hosts (75k–312k). Model switches still cost 2.0M on the Linux Ergo host only.
- **Dec 20, all three hosts** (riff, measured from each host's message store and cache ledger): host efficiency 98.44% / 98.32% / 98.80% (Mac / Ergo box / workbox). Avoidable writes: expiry 11.0M, prefix 2.1M (an orchestrator-prompt install change cost 659k, one per root), login 0.72M, compaction 0.43M. 1.47M of the expiries came from 1-hour requests after only 13–45 min gaps, each reading only the system block (4,586 or 21,431 tokens).

## 4. What failed or was reverted, and why

- **Keep-warm sent 0 pings at first.** On Dec 11 there were 0 pings across 35 schedules, because only a waiting *turn* armed the timer. A session waiting on a long tool call, a held handle or an open lane was not seen. Fixed by `c22e45e5`, after which pings rose from 20 to 331 a day.
- **Pings to finished subagents.** All 21 pings on Dec 13 went to subagents that had finished, kept "waiting" by 7 orphaned shells (3.58M read tokens wasted). Fix `6e194b2d`. Then the opposite error: marking a subagent finished at idle while its own shells still ran brought 20 expiries back (2.22M write tokens). Fix `17339090`.
- **The ping raised its own lifetime.** A ping that arrived a few ms after `last + 5m` was treated as "outlived" and asked for 1 hour against a 5-minute footprint. The guard refused it, and the host's model retry tried it 11 times (33 refusals on the Linux box). Fixes `cf46e4ea` and `29e72a8d`.
- **Idle compaction during a wait.** The original rule said background work "does not hold an idle session back", so sessions compacted mid-wait and the cache went with the compaction. Reversed by `4fdffb83`.
- **Soft headroom revert.** Reverting warm-login headroom while separating refusals from claims (`a7611307c9`) brought back 14 mid-lifetime moves (1.86M missed) until `3e46291b` and its follow-up.
- **The ledger was blind to two providers** (OpenCode Go's gzip bodies, Antigravity's steps): about 14.7k turns a day went unlogged until `e3336a8e` (Dec 13).
- **Date-line drift**: the "Today's date" line still changes inside live sessions (366k write tokens on Dec 11, 185k on Dec 12). Proposed on Dec 10, 11 and 12; no commit found.

## 5. Still open or known wrong

- **1-hour requests that lose their message cache inside the hour (Dec 20):** the system block reads, the conversation rewrites, after 13–45 min. Inferred: message breakpoints carry 5 min while the system block carries 1 h. Not built; record the previous request's TTL first.
- **Implementors under 80k stay on 5 min while waiting (Dec 20):** 1.08M rewrites in a day on the workbox after 5–60 min gaps. Built ("a waiting implementor holds the hour", `0dcf377a`, installed with `pair-1220e`) but it does not fire in the field (Dec 21): after the install, 46 implementor and verifier requests on all three hosts still wrote at 5 min after 5–60 min gaps (4.5M writes; Ergo box alone 38 steps, 3.19M). The plainest case: an implementor ended its turn with a 26.6-minute box-run shell (started from a kernel cell) pending, was woken by its result, and its next request wrote 305k at 5 minutes. Next: record "work pending at turn end" in the ledger and replay this case as a law.
- **Corrected Dec 22: the Ergo box root's "sixth message" rewrites are its own fold**, from about 340k to 50–125k prompt tokens (48 of 48 that day), not a prefix fault. The ledger files a fold as `prefix`, so read the prompt size before the rewrite before blaming a segment. Still open: a `fold` cause in the ledger.
- **Mixed TTL ruled out for post-install rows (Dec 21):** the ledger now records each breakpoint's lifetime and the previous request's (`443c3cfe`); every post-install expiry had uniform lifetimes, so the Dec 20 inference (message breakpoints at 5 min under a 1 h system block) does not explain the requests that read only the tools/system block.

- **Built for grown implementors (`1be0c748`), open for verification waits and `>200k` verifiers:** `1be0c748` writes 1 hour once an implementor ≥ 80k pays a fresh write, but implementors that grow smoothly on 5-minute hits to 250k–338k remain on 5 minutes and expire during 13–48 minute waits while a sibling verifier runs (38 <=1h breaks = 5.15M write tokens on Dec 16), and `>200k` verifiers are not yet in `cache.grown` (~3.0M input-equivalent/day).
- **Login affinity on resume (Dec 17):** a session that resumes after a wait is sent to another login 2 times in 3 (22 of 33), which throws away the cache keep-warm held for it. Not built. The ledger's classifier should also file a login move as `login` even when the gap passed the lifetime.
- **Dec 18: still not built.** Login affinity and 1 hour from the first write for ≥80k: sub-hour expiries grew to 6.47M writes. The ledger still files a login move past the 5-minute lifetime as `expired`, not `login`.
- Freeze early root user parts and `<available_skills>` per warm window, and append edits at the tail. Not built (1.51M write tokens across 29 breaks on Dec 16).
- Leaf subagents still carry global skills, AGENTS.md and the memory block (about 9.6k tokens a turn, proposed weekly Dec 13). Not built.
- Uncontrolled: 159 "unchanged" provider-side drops on Dec 16, mostly OpenCode Go on the Linux Ergo box (85 drops = 6.47M missed).

## 6. For Atlas

Atlas document: `modules/atlas/cache/RULES.md` (with `docs/specs/atlas/spec.md` §4.2 and §5).

- **Confirms:** RULES.md's derived text, the same bytes from the same rows (`CacheIsDerivedNeverCopied`, `DeriveIsDeterministic`), is the right base for a stable prefix. Our frozen catalog, frozen reply style and frozen memory digest are the same idea built by hand.
- **Adds, the smallest design that keeps the result:**
  1. *Prefix order is a law.* Stable first (tools, system prompt, skills list, memory block), dynamic last. Nothing before the newest turn changes while the cache is warm; a change becomes a tail message. Law: the bytes of request N+1 up to request N's last breakpoint equal request N's, unless the cause is a compaction, a model switch or a lifetime switch.
  2. *Lifetime is data on the provider* (5 minutes, 30 minutes, 1 hour; write prices 1.25× and 2×; read 0.1×), plus a per-start field the orchestrator may set. A request always asks for the lifetime its prefix was written with.
  3. *A keep-warm timer in the runtime*: one timer per session while work is pending, due at `lifetime − min(lifetime/12 + slack, lifetime/2)`; the ping writes nothing to the thread; ski-rental stop; never during a turn, never on a moved login, never over the Sabbath, never for a finished child; durable across a restart. Port the invariants of `KeepWarm.tla` and `KeepWarmWaits.tla` as laws with their mutants.
  4. *Login affinity inside the lifetime* in the pool: a session moves only when its login is held, and compacts by a derived checkpoint first when that pays. This adds a law next to M5 `NeverMidTurn`: `NeverMidLifetime` unless held.
  5. *A per-request ledger* with a fingerprint and a cause, and the riff's efficiency formula as a first-class metric per thread, host and model. This is what `ATLAS-CONTEXT-ECONOMY` (units.md §17) asks to measure first; the ledger already gives the three measures.
  6. *Lazy tool catalog*: everyday tools in the prefix, the rest behind a docs search (see kernel.md).
- **Do not copy:** the HTTP-hook fingerprinting and header stripping (`x-opencode-cache-ttl`): these exist only because a plugin cannot see the request it builds. Atlas builds the request, so it can record the prefix hash at build time. Do not copy the per-location plugin copies, their pruning races, or the "catalog quiet for 2 s" wait in idle compaction.
- **Contradicts nothing** in RULES.md. Its derived text covers facts, though, not the provider cache: Atlas has no rule yet on TTL, pings, login affinity or measurement.
- **Sabbath synthetic wakes and 60-minute staleness-timer resonance** (riff Dec 19, measured): across 23 Sabbath hours, 112 unpaused synthetic wakes (hourly queue staleness checks, orchestrate briefs, PR monitors) and 27 Mac auto-compactions drove 171 idle turns, 2.89M cache writes (33.3% of fleet writes), and 24.08M reads. Because the staleness timer ticks every 60.0 minutes, request-to-request gaps land at 60.1 to 60.5 minutes, missing Anthropic's 60.0-minute cache TTL by 6 to 30 seconds every hour (21 consecutive cold rewrites = 1.46M writes on the Mac roots).
- **Login affinity across restarts and post-hold burst admission** (riff Dec 19, measured): login affinity on resume (`a4782223`, `705b975b`) and 1-hour grown prompt sizing across restarts (`a8374de3`, `284933d3`, `920f9638`) landed on `mods` main on Dec 18 (verifying in `pair-1219a`). When the Sabbath hold lifted at 21:39Z before that install, 4 held workers on the Ergo box all burst onto one login within 8 seconds (494k cold writes) and rebalanced 4 seconds later (412k `login` rewrites, plus 242k on the workbox 7.3 minutes later = 654k rewrites in 7 minutes). In the 61-minute post-Sabbath active window (1,481 gaps, p50 0.13 m, p90 0.65 m, p99 9.5 m), 5 minutes plus keep-warm beat 1 hour in 8 of 9 role-and-size bands because 2x cold writes had under an hour to amortize, while 1 hour won `80–200k` orchestrators (0.76M vs 0.80M on a 52.7 m gap) and still wins `>=80k` sessions across full 24-hour workdays.

## Field check of the waiting hour (pair-1221b, Dec 21, three hosts, 15:57Z to 19:00Z)

- Counts from each host's request ledger: 0 lifetime switches on a live cache and 0 five-minute expiries with work pending, for implementors and verifiers, on the Mac, hel and the workbox. Behind the zeros: 2,987 requests at one hour in 41 sessions.
- Every session that still sent five-minute requests (11 sessions, 982 requests) was first seen before the install. No session started after it sent one.
- Not as expected: 10 of those 11 carried sessions stayed on five minutes even after gaps of 8 to 58 minutes, where the cache had expired and an hour would have cost no extra rewrite. One switched to the hour after a gap. The cost ends when those sessions end.
- Lessons for Atlas:
  - A lifetime switch on a live cache rewrites the whole prompt, so the lifetime is chosen at a session's first request and changed only after an expiry.
  - One component decides the lifetime and records it: the one that places the request (here the pool). Two writers that each read the other's record raced, and the later five-minute record won every later request.
  - A stand-in pool in tests hid that race. Verify the built pair, with the real placer, before an install.
  - A count of zero needs its denominator: read how many requests it covers before calling it a pass.

## Added Dec 22 (daily riff, three hosts, 24 h to 11:00Z)

- **What we measured:** efficiency 97.00% (Mac), 97.57% (Ergo box), 98.21% (workbox), all lower than the day before, with no broken cache behind most of it. On ordinary hits the tokens written equal the prompt's growth. Requests on Opus 5.6 grow the prompt by 2.8–8.5k tokens against 1.2–2.3k on Opus 5.5 (the model as the cause is inferred: two installs changed cell output the same evening). Counting only writes that were not new text, the hosts stand at 99.49–99.57%.
- **For Atlas:** measure rewrites, not read share. "Read / (read + write + uncached)" falls when an agent does more per step, so a 99.99% target needs new text left out of the misses.
- **What failed:** an install that changed the kernel tool's text rewrote every live session: 38 requests, 4.30M, and 20 compactions that each paid the full prompt again, 4.98M. The frozen text is dropped when the kernel's wording changes. Tool text must be versioned per session and move only at a compaction, after the summary request.
- **What worked:** workers that hold the 1-hour lifetime from their first request had 0 expiries on gaps under an hour.
- **1 hour against 5 minutes, priced on real gaps:** the hour is cheapest for implementors over 100k and verifiers over 200k where workers wait often (158M against 190M with keep-warm and 240M with plain 5 minutes, input-price tokens, implementors of 200–300k on the Ergo box). Where they rarely wait, keep-warm wins by about 10%.
- **Still open:** workers resumed after more than an hour rewrite their whole prompt (35 requests over 100k, 6.13M in 14.4 h). Compacting every idle worker would waste summaries, as 194 large ones never came back; a derived checkpoint at resume needs no model call.

## Added Dec 23 (daily riff, three hosts, 24 h to 11:00Z)

- **What we measured:** efficiency 96.59% on the Mac, 97.58% on the Ergo box, 97.20% on the workbox (97.00, 97.57 and 98.21 the day before). With new text left out: 99.30, 99.27 and 99.35.
- **Largest avoidable cause, five installs, 4.90M written:** 22 wakes for a shell the restart had cancelled met an expired cache (2.64M), and three edits to one paragraph of the orchestrator's prompt rewrote every live root (10 requests, 2.26M). Two installs that left the prompt text alone broke no prefix.
- **Second, cold resumes, 4.28M:** 32 resumes after more than an hour's gap, 13 of them the first request after a restart but caused by a new message.
- **What failed:** the draft analysis charged all 35 expired first requests after a restart to the restart. Reading what woke each session moved 13 of them to ordinary resumes. A "restored" mark in a cache ledger says when, not why; record the wake's cause beside it.
- **Still open:** the system prompt has no freeze across installs; the tool text's freeze ends when its stamp changes.

## Added Dec 24 (daily riff, three stores, 24 h to 11:00Z)

- **What we measured:** efficiency 96.81% on the Mac, 97.20% on the Ergo box, 95.86% for the work user now on that same box. With new text and deliberate folds left out: 99.81, 99.76 and 99.65.
- **A cause we had filed as the provider's is ours.** 22 requests rewrote their whole conversation (4.27M written) with an unchanged prefix, seconds to minutes after the one before, inside the lifetime. All 22 had 20 to 321 letters (worker reports, shell results) between the two requests; no hit had more than 19. The day before shows the same split: 6 misses at 23 to 37, hits up to 19. The provider looks back about 20 blocks from a cache marker, and we place one marker at the end of the messages. The lookback as the cause is inferred from that split; no request with a second marker has been tried.
- **For Atlas:** place a marker where the last request ended as well as at the new end, whenever more than a few blocks were added. A runtime that delivers many letters at once needs this from the start. The marker on the tools can go, because the system marker after it covers them.
- **What worked, the fold at a cold resume** (gap over an hour, prompt over 100k): 45 resumes before the install wrote 80k tokens each; 56 after it wrote 29k each. Open: the derived checkpoint can drop the file path, the decision and the failing test's name that a worker needs.
- **What worked, frozen prompt and tool text:** one install, no running session's prefix broken, about 0.53M written, against 4.90M for five installs the day before.
- **Folds pay.** Priced over the turns that followed each one, the day's folds and compactions saved about 195M input-price tokens net. About one worker fold in six on the Ergo box lost a little, because few turns followed.
- **Still open:** new text is 75 to 86% of all writes (3.1k to 5.0k tokens per request). One worker received 321 shell results in a single turn, 98k tokens. Batch or shorten letters before they reach the prompt.

## Added Dec 25 (daily riff, three stores, 24 h to 11:00Z)

- **What we measured:** efficiency 96.51% on the Mac, 96.28% on the Ergo box, 96.62% for the work user on that same box. With new text, deliberate folds and uncached input left out: 99.82, 99.61 and 99.88.
- **The second cache marker is installed, and its first case held.** Before the install, all 11 requests with 20 or more letters between them and the last request missed (2.08M written). After it there was one, with 119 letters: it read the whole earlier conversation and wrote only the new text. One case is thin proof.
- **What failed, the fold's lower bound.** A cold worker starts from its fold only above 100k tokens. 25 cold prompts of 60k to 100k were sent whole: 1.96M written, 79k each. The 31 that shrank at the resume wrote 39k each. Expired caches cost 4.49M in all, the largest cost left that we control.
- **What failed, a change of provider in mid-task.** 26 workers moved to another provider's model with their whole conversation: 2.09M written, 80k each. No cache survives such a move, so the fold costs nothing extra there.
- **For Atlas:** start from the fold whenever the old prefix cannot be read again (expired, or another provider), and set the lower bound from the fold's own size, not a round number.
- **Still open:** two workers' prefixes broke on tool text at an install although that text should be frozen (133k written). New text is 72 to 83% of all writes, about 4.0k tokens per request.

## Added Dec 26 (daily riff after the Sabbath, three stores, 24 h to 22:30Z, almost no work)

- **What we measured:** efficiency 93.17% on the Mac, 94.01% on the Ergo box, 94.48% for the work user there. The working half-day before the rest: 97.17, 97.37 and 97.51; counting only expired rewrites against it: 99.92, 99.72 and 99.98.
- **What worked, the lower fold.** A cold worker now starts from its fold above 64k tokens, the break-even of a derived checkpoint. 43 workers with prompts of 64k to 100k did so: 3.33M of prompts became 0.95M written, 22k each.
- **What failed, roots.** The same rule leaves out every root session. 38 root prompts above 64k were sent whole on an expired cache in 8 days, 3.67M written; 30 of them came on one day from hourly wakes that have since stopped. A root that waits on its workers cannot compact before its cache ends, so the resume is the only moment left.
- **Correction to Dec 25:** the prefixes counted as broken by tool text were probably folds, which take up new tool text as designed.
- **For Atlas:** the rule at a resume should ask only whether the old prefix can still be read, not whose session it is.
- **Still open:** in the first minute after a restart five cold workers above 64k were sent whole (403k). Cause not found.

## Measured Dec 27

- **What we measured:** three hosts, 29.1M tokens written: 74% new text, 14% expired caches, 12% folds and compactions. No broken prefix and no account move. Counting only expired writes the three hosts stand at 99.89%, 99.05% and 99.90%.
- Written tokens per request are about double those of a week earlier on every host, so the total efficiency fell (95.5% to 96.9%) while the avoidable part did not grow.
- **What failed:** a worker on the 5-minute lifetime paused 8 and 10 minutes and wrote its prompt again twice, 225k tokens. It moved to the 1-hour lifetime only after the second loss.
- **Lifetime by role:** 1 hour is now the cheapest for the root on all three hosts. Implementors above 200k and verifiers: 5 minutes with keep-warm. Workers below 200k that wait for hours: plain 5 minutes on one host; another host's 100k to 200k band prefers 1 hour, so that band is not settled.
- **Still open:** a root's cold resume from its checkpoint is built and held. Its verifier found that a fold can use an older background checkpoint and lose the person's messages.
- **For Atlas:** report efficiency twice, over everything and over avoidable writes only. The first cannot reach 99.99% while requests carry new text.

## Measured Dec 28

- **What we measured:** three hosts, 67.9M tokens written: 78% new text, 9% expired caches, 12% folds and compactions, 1% account and model moves. No broken prefix. Total efficiency 95.22%, 97.41% and 96.54%; counting only expired writes, 99.74%, 99.77% and 99.72%.
- **Largest avoidable cause:** an install's restart notices, 2.18M written in 84 sessions that had been idle for over an hour.

## Measured Dec 29

- **What we measured:** three hosts, 71.6M tokens written: 81% new text, 6% expired caches, 13% folds, compactions and other prefix changes, no account or model move. Total efficiency 96.62%, 98.05% and 95.82%; counting only expired writes, 99.90%, 99.68% and 99.92%.
- **Largest avoidable cause:** two installs on the busiest host, 1.95M written by workers whose waits the restart had cut.

## Measured Dec 30

- **What we measured:** three hosts, 91.8M tokens written: 83% new text, 3% expired caches, 14% folds, compactions and other prefix changes. Total efficiency 95.31%, 97.65% and 95.87%; counting only expired writes, 99.92%, 99.82% and 99.86%.
- **Largest avoidable cause:** two installs, 1.74M written. On the busiest host 71 workers whose turn had ended over an hour before were woken, although only 3 of their shells had been cut.
- **Still open:** a restart notice should go only to a session that lost something.

## Measured Dec 31: tool_updates broke every keep-warm ping

- **What we measured:** three hosts, 66.5M tokens written: 79% new text (52.4M, made of 18.3M chars of cell code, 8.0M chars of user and synthetic letters, 2.0M chars of assistant text and 0.24M chars of stored cell output), 8.6% expired caches (5.72M, up from 3.07M), and 12.5% deliberate folds, compactions and two login moves. Unintended prefix breaks: 0 on every host. Total efficiency 96.38%, 96.52% and 95.52%; counting only expired writes, 99.79%, 99.34% and 99.80%.
- **What failed (3.64M written):** an upstream merge turned `tool_updates` on by default. Primary requests now run `ToolState.apply`, which canonicalizes tool JSON key order and replays the stored tool baseline, while `SessionGenerate` (used by runtime keep-warm pings) skips `ToolState.apply`. Starting 55 minutes after the install, the ping guard refused 102 of 102 keep-warm pings across all three hosts for a changed prefix on the first tool and disarmed every schedule.
- **For Atlas:** keep-warm pings and compactions must pass through the exact read-only request-shaping pipeline as primary turns, proven by a byte-identical prefix law across `primary`, `generate` and `compaction`.

## Measured Jan 1, 2027: keep-warm restored and mid-session prefix mutations

- **What we measured:** three hosts, 79.6M tokens written in the ledger (80.8% new text, 64.4M: 38.6M chars of cell code, 14.5M chars of user and synthetic letters, 2.2M chars of assistant text and 167.9M chars of cell output view; 4.9% expired caches, 3.87M, down from 5.72M; 14.3% folds, compactions, prefix changes and login moves), plus 37.0M uncached input on 18,602 OpenCode Go DeepSeek turns. Total efficiency rose on all three hosts to 97.13%, 97.26% and 96.16%; on Anthropic alone, counting only expired writes, 99.88%, 99.61% and 99.90%.
- **Keep-warm restored:** before `pair-1231a` installed at 18:04–18:09Z, `ping-guard` refused 27 of 27 pings for `tool_updates` drift (0.79M write across 22 expired-pending turns). After `pair-1231a` (upstream `c4c5d9bcbe` + fork law `d4bc6ae82c`), `tool_updates` refusals fell to 0 on all three hosts, expired-while-pending writes fell to 0 on two hosts (4 long/capped waits on the busiest host, 0.37M), and 40 keep-warm hits past TTL read 12.50M cached tokens.
- **What still broke prefixes (1.28M written):** live skill edits and MCP reloads mutated `system[4]` (462k) and `tool mcp_Ta2VybmVs` (402k) mid-session across all three hosts (0.86M), and `IMAGE_BYTES_TRIGGER` (25→15 MiB in `fork: packages/core/src/session/model-request.ts`) evicted early `tool_result` JPEGs three times in 8 minutes in one painting session (0.42M written).
- **For Atlas:** freeze skill and tool descriptions per session (delivering updates as tail user-turn deltas), and evict inline media with wide hysteresis (e.g. 25→5 MiB) so multi-image workflows pay one prefix break instead of one every few turns.
