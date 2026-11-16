# credits

A ledger of credits with idempotent commands and accounts handed over by compare-and-swap. The program reads a script of commands on standard input (`apply KEY grant|spend|transfer …`, `read`, `hand`, `rehand`), runs it against one ledger, and prints each answer. A client sends each command with a key it chooses: the ledger applies a key at most once, and a command sent again with its key (a retry after a lost answer) gets the first receipt back, whatever happened since. An account has a holder, the client that may act on it; `hand` moves it only from the version the caller read.

Tag: `default`. It is an original program, not a port. Its goldens were made by running the program and compared by hand with the rules of `credits.Accounts`.

## Layout

The program is a module of packages (`ergo.mod`: `module credits`), in the Go layout:

| folder | what it holds |
| --- | --- |
| `credits/` | The domain. `credits.ergo`: the `Command` union (`Grant \| Spend \| Transfer`), `Receipt`, `Account`, the failures `Conflict`, `Insufficient`, `BadAmount`, `Missing`, `Stale`, `TimedOut`, `Unavailable`, the contract `Accounts` (`Apply`, `Read`, `Hand`) with its laws, and `Rehand`, a hand that decides again on a fresh read after each `Stale`. Pure. |
| `memory/` | `Accounts`, the ledger in one `sync.Ref`: accounts, applied keys with their command and receipt, the sequence number. `Apply` and `Hand` are each one `sync.Modify`. `tests.ergo` holds the two races the explore leg searches. |
| `cmd/credits/` | The binary: the script reader and the answers' text, and the context that binds `memory.Accounts`. It is the only place that chooses a provider. |

## What it shows

- **Idempotency by key.** `Apply(key, c)` keeps the key with its command and receipt in the same step that applies the command. A replay returns the first receipt; another command under the key fails `Conflict`; a refused command keeps nothing, so its key stays free.
- **Compare-and-swap on a version.** `Hand(account, from, to)` succeeds only when `from` is the account's version, and bumps it; otherwise it fails `Stale{Current}`. `Rehand` reads, lets the caller decide, hands, and on `Stale` reads again before it decides again: a retry rebuilds its request from the current state, not from a stale copy.
- **Laws on the contract.** `SameKeyOneEffect`, `SameKeyOtherCommandConflicts`, `TransferConserves` (transfers, refused ones and transfers to the same account included, keep the sum), `HandIsCompareAndSwap`, `RetryDecidesOnCurrent` (racers hand the account between each read and hand of `Rehand`; each decision sees a newer version and the racer's hand). `ergo test memory` runs each against `memory.Accounts`.
- **Typed failures and exhaustive matches.** Every refusal is a record in the row, and the binary's `answer` names each one.
- **Explored races.** Two clients hand one account from one version (`OneRacerWins`), and a command races its retry under one key (`SameKeyOneEffectUnderRace`). The `explored` file has the examples runner search every schedule of one preemption.

## Run it

```sh
go build -o bin/ergo ./cmd/ergo
./bin/ergo build examples/credits/cmd/credits -o /tmp/credits
/tmp/credits < examples/credits/cases/basic/stdin
./bin/ergo test examples/credits/memory
go run ./scripts/examples credits
```

## Cases

`basic` (grants, a retry, a conflict, a refused spend, a transfer and its retry, a bad amount, two hands from one version, a rehand, a missing account), `badline` and `usage` (exit 2), and `bench` (`credits bench 100`).

## Receipt

`credits bench N` applies N commands under N keys (`workload`). `benchmarks/stores/credits` is its hand Go control, one mutex over two maps, held to these cases by `TestControlAgrees`. Measured (`benchmarks/stores/README.md`): 2,881 user instructions per apply to the control's 3,926 (2,646 to 2,248 with the collector off), and 2.01 allocations on each side.

## Limits found

- A provider's operation and the contract's agree on whether it can fail at all, so `memory.Read` names `Missing` only, while the contract's `Read` also names `TimedOut` and `Unavailable`: a narrower row is allowed, a missing row is not.
- The binary reads a script rather than one command per run: the memory provider lives as long as the process. The Mongo and SQL providers of a later unit keep the ledger between runs.
- `apply` and `hand` take the ledger over by its fields first (`let mut accounts = l.Accounts`, `let mut keys = l.Applied`, `let seq = l.Seq`) and never read `l` again. Written the natural way, with `l` read after the bind and returned on a refusal, the lowering cloned both maps on every `Apply`. 40,000 applies then took 33 s, and they take 0.04 s in this form.
- Cache-aside reads (`cache/`) wait for std `cache`: the example does not write a cache of its own.
