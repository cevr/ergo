# outbox

A transactional outbox: a change to a document and the notifications it causes are committed in one step, and a delivery pass sends the due notifications to a sink outside that step. A failed send is retried on a std `schedule` (exponential backoff with a retry budget) and the entry ends dead when the budget is spent; nothing committed is ever dropped. The program reads a script on standard input (`commit`, `refuse`, `deliver`, `wait`, `list`), runs it against one outbox, a sink and a manual clock, and prints what happened.

Tag: `default`. It is an original program, not a port. Its goldens were made by running the program and compared by hand with the rules of `outbox.Outbox` and `outbox.Lifecycle`.

## Layout

The program is a module of packages (`ergo.mod`: `module outbox`), in the Go layout:

| folder | what it holds |
| --- | --- |
| `outbox/` | The domain. `outbox.ergo`: `Doc`, `Change`, `Draft`, `Entry`, the failures `Rejected`, `Lost`, `TimedOut`, `Unavailable`, the contract `Outbox` (`Commit`, `Due`, `Settle`, `Entries`, `Read`) with its laws, and `Deliver`, one delivery pass. `delivery.ergo`: the `Delivery` states (`Pending \| Retrying \| Delivered \| Dead`), the `Attempt` events, the `Backoff` schedule and the `Lifecycle` machine with its laws. Pure apart from `Deliver`, which reads `time.Clock`. |
| `notify/` | The contract of the sink: `Message`, `Refused`, `TimedOut`, and `Sink` with its law. |
| `memory/` | `Outbox`, documents and entries in one `sync.Ref` (`Commit` and `Settle` are each one `sync.Modify`), and `Sink`, which refuses the sends a plan names. `tests.ergo` holds the race the explore leg searches. |
| `cmd/outbox/` | The binary: the script reader and the context that binds `memory.Outbox`, `memory.Sink` and a `time.Manual` clock. It is the only place that chooses them. |

## What it shows

- **One commit, two effects.** `Commit` compares the document's version, writes it and keeps one pending entry per draft in one step; a change from another version fails `Rejected` and keeps nothing.
- **A machine for delivery.** `Lifecycle` is `machine[Delivery, Attempt]`; `Step` is an exhaustive `match` on (state, attempt), and a delivered or dead entry rejects every attempt, so a late settle fails `Lost`.
- **Retries by std `schedule`.** `Backoff = schedule.And(schedule.Exponential(100ms, 2.0, 1s), schedule.Recurs(Budget))`; the machine asks `schedule.Decide` when the next send is due or whether the entry is dead. No loop of its own counts retries.
- **Time as a parameter.** Every operation takes `now`; `Deliver` reads it once from `time.Clock`, and the binary drives a manual clock with `wait`.
- **Laws.** `Lifecycle`: `FinalIsFinal`, `DeadOnlyAfterBudget`, `RetryWaitsTheBackoff`. `Outbox`: `CommitIsAtomic`, `NothingIsDropped` (after any run of commits, sends and waits, every committed entry is listed once, and `Due` never gives a final entry), `DueFollowsTheBackoff`. `notify.Sink`: `FailureNamesTheMessage`.
- **An explored race.** A reader races a commit (`CommitIsAtomicUnderRace`): in every schedule of one preemption a reader that sees the change sees its entries.

## Run it

```sh
go build -o bin/ergo ./cmd/ergo
./bin/ergo build examples/outbox/cmd/outbox -o /tmp/outbox
/tmp/outbox < examples/outbox/cases/basic/stdin
./bin/ergo test examples/outbox/outbox examples/outbox/memory
go run ./scripts/examples outbox
```

## Cases

`basic` (a commit with two notifications, a sink down for two sends, backoff 100ms then 200ms, a rejected change, an entry that ends dead after its budget, the list), `badline` and `usage` (exit 2), and `bench` (`outbox bench 5`).

## Receipt

`outbox bench N` runs N changes, each against a new outbox and sink: one commit with three entries, then one delivery pass (`workload`). `benchmarks/stores/outbox` is its hand Go control, held to these cases by `TestControlAgrees`. Measured (`benchmarks/stores/README.md`): 22,361 user instructions and 34 allocations per change, to the control's 21,172 and 28 (19,978 to 13,869 with the collector off).

## Limits found

- Delivery runs as passes the script asks for. A worker that runs passes on a schedule, with a lease so one worker sends an entry at a time, waits for std's queue and worker modules (a later unit): the example does not write a worker loop of its own.
- A send that went through but whose settle was lost is sent again by the next pass: delivery is at least once, and a sink deduplicates by the message's ID.
