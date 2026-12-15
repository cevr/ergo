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

- **The Google plan weighting ask**: no source found in the riffs, the mods log or the README. The builder should get it from the Atlas root.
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
