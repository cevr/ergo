implementor landqueue-store-keeps-head-records r1: ready /Users/cvr/.local/state/opencode-ember/scratch-landqueue-store-keeps-head-records/REPORT.md
Digest: queue.Snapshot now keeps Records Map[string, HeadRecord{Unit, Branch, Paths}], recorded by a HeadRecorded fact that Decide(IntakeHead) emits whenever intake's verdict moves the head, and persisted by the journal's json codec. batchOf in daemon.Pass now batches the given InTrial heads in order, then every InTrial head with a stored record (sorted by commit), so a restart's pass with heads = [] batches and lands heads an earlier pass left InTrial. A new law, RestartPassBatchesStoredInTrialHeads, holds this, and the ledger has a new mutant row.
Head: 6961e580e30e9a906b8b5fb694c22a88c047e9bb
Checks: Done line (exit 1: same known red (2) of the base, see below); ergo test --fresh ./... of examples/landqueue (all PASS); Also-green 1-6 (exit 0 each)
Left: none of mine. The Done line exits 1 at the head only on the base's known red (2): `go run ./scripts/examples` fails on examples/lookup (hosts.ergo:35 S108), and passing it the argument landqueue still runs that check.

## Done (the law)
- Base 9b8f5d9084: exit 1, last line: `missing law RestartPassBatchesStoredInTrialHeads in examples/landqueue/daemon/pass.ergo`
- Head 6961e580e3: exit 1, last lines: `examples: 1 layout errors; see examples/README.md` / `examples/landqueue RestartPassBatchesStoredInTrialHeads failed`.
  The cause is known red (2) of the base: `go run ./scripts/examples landqueue` exits 2 on `examples/lookup: hosts: ... S108 at hosts/hosts.ergo:35:104: law Resolver.Answered ... cannot run at hostsLawResolver`. It gives the same output and `exit status 2` with examples/landqueue checked out at the base (measured). Its parts that belong to this unit are green: the build (exit 0), and `ergo test --fresh ./...` in examples/landqueue, where every package prints PASS and `ok law RestartPassBatchesStoredInTrialHeads (proved: all 2 cases)`.

## Also green (at the head)
1. build + ergo fmt --check ./... + ergo lint ./...: exit 0 (no diagnostics)
2. go test -count=1 --run '^TestLayoutPresetOnExamples$' ./internal/stage0/lint: exit 0 (ok 22.7s)
3. go run ./scripts/mutants -check-apply examples/landqueue/testdata/mutants.json: exit 0 (`check-apply: 0 rows do not apply`)
4. mutants -fresh -workers 2 -run '^lq-store-records-': exit 0 (`mutants: 1 judged: 1 killed`)
5. go run ./scripts/residue: exit 0, no output
6. ergo test -j 4 ./... in examples/landqueue: exit 0

## Ledger row (added at the end of examples/landqueue/testdata/mutants.json)
- name: lq-store-records-not-read-on-empty-intake; file: examples/landqueue/daemon/pass.ergo; decl: batchOf
- from: `\tfor h in slices.Sorted(maps.Keys(s.Records)) {`
- to:   `\tfor h in slices.Sorted(maps.Keys(queue.Fresh().Records)) {` (this keeps the maps import used, so the mutant compiles)
- killer: examples/landqueue/daemon:law:RestartPassBatchesStoredInTrialHeads. No other law, property or test kills it: the fresh run reports it is "killed only by" this law.
- Fresh run: `killed lq-store-records-not-read-on-empty-intake examples/landqueue/daemon/pass.ergo:101 by ...RestartPassBatchesStoredInTrialHeads (fail)`, `mutants: 1 judged: 1 killed`

## Files differing from the brief
- The brief names `queue.HeadMeta` in Why and `HeadRecord` in Method. I used HeadRecord, and put it in contracts.ergo beside Snapshot. types.ergo and store/journal.ergo are unchanged: the journal serialises the whole Snapshot through json.Codec, and its existing law LoadIsTheLastWholeLineOrFails now draws Snapshots that carry Records.
- Landing inputs: land.Land already reads every Verified head from the stored snapshot (land/land.ergo VerifiedHeads), so step 3's "landing inputs" needed no change. Only the batch side was stranded.
- The brief says pass 1 is held InTrial by "land.hold or batch limit". Neither stops a batch at this base (land.hold stops only the landing, and no batch limit exists). The law instead holds the heads InTrial by giving pass 1 a hub it cannot reach (`/nonexistent/lq-hub`): the batch is "not started" and leaves no fact. Pass 2 runs on the same store with `heads = []` and the real hub. The law is over `red bool`: h0 lands, and h1 lands, or is Refused when red.
- Existing ledger row lq-replay-clears-hold matches the text `Snapshot{Heads: heads, Hold: s.Hold,` in Replay. To keep that row applying, Replay keeps its explicit literal, with `Records: s.Records` added at the end. ReplayRollsBackBatchesAndKeepsTheRest now also checks that Records are kept.

## Assumed
- A head's record is written (fact HeadRecorded, ordered before its HeadMoved) only when the intake verdict moves the head. A Retry (unknown membership) or a refused step records nothing.
- A stored InTrial head with no record (a journal written before this change) is not batched by the stored path; it is batched only when a pass lists it again. A journal line written before this change has no Records field, and whether it decodes depends on json.Codec's handling of a missing field; I did not check this, because the example has no deployed store.
- The order of stored heads is sorted by commit, after the heads given in the pass, so the one-pass case output is unchanged.

## Follow-ups
- Known red (2) `go run ./scripts/examples` (examples/lookup S108) makes this Done line red on any head until it is fixed.

## Prior art
- Gleam: OTP actors in gleam_erlang hold state in memory, and anything that must outlive a restart is persisted by the application itself (e.g. to a DB or ETS/DETS), keyed by id, with the full record stored at enqueue time.
- ReScript: no runtime of its own. Queues are JS libraries (e.g. BullMQ via bindings) that persist the job's full payload in Redis at add() time, so a restarted worker resumes jobs from the store, not from its caller.
- Elixir: Oban inserts each job's args into Postgres when it is enqueued, and Broadway/GenStage producers re-read pending rows on restart. The queue's restart drains stored jobs and never depends on a caller re-listing them.
