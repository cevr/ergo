# coord

Leases with fencing tokens, and a ledger that a lease guards. Workers take turns on a virtual clock: a worker with no grant acquires the lease; a worker with a grant credits the ledger, then renews its grant, or releases it after `-writes` credits. The first worker pauses after its first acquire, as a process paused by its host does. Its lease expires, another worker acquires it with a larger token, and when the first worker wakes, the ledger refuses its late credit: the fencing token is tested where the write lands, so a paused owner cannot write after its lease moved on.

Tag: `default`. It is an original program, not a port. Its goldens were made by running the program; the `basic` timeline was compared by hand with the lease rule (ttl 500ms, one turn each 100ms, three workers, the first one paused for two of its turns).

## Layout

The program is a module of packages (`ergo.mod`: `module coord`), in the Go layout:

| folder | what it holds |
| --- | --- |
| `lease/` | The domain. `lease.ergo`: `Grant`, the failures `Held`, `Lost`, `TimedOut` and `Unavailable`, the contract `Leases` with its laws, the functions that read `time.Clock` and call the contract, and the reference run the law `FollowsTheMachine` plays. `machine.ergo`: the `Lease` machine of one name (`Slot = Free{Last} \| Taken{Grant}`, events `Take`, `Extend`, `Give`) and its `Step`. Pure. |
| `ledger/` | The fenced resource: `Fence`, the failure `Stale`, the contract `Ledger` with the law `StaleTokenIsRefused`, and `Older`, the fence rule. Pure. |
| `memory/` | The in-memory providers: `Leases`, a `lease.Lease` machine per name in one `sync.Ref`, and `Ledger`, the balances and the newest fence in one `sync.Ref`. Each operation is one `sync.Modify`. `tests.ergo` holds the two races the explore leg searches. |
| `cmd/coord/` | The binary: the flags, the turns, and the context that binds `memory`'s providers and a `time.Manual` clock. It is the only place that chooses a provider. |

## What it shows

- **Time is a parameter.** Every operation of `Leases` takes `now`; the provider never reads a clock. The domain functions (`lease.Acquire`, `Renew`, `Release`) read `time.Clock` and pass it on. So the laws run on any time they choose, and a remote provider (a Redis script, in a later unit) gets the caller's time as an argument, never the server's.
- **A machine is the reference model.** `lease.Lease` is the rule of one name. The memory provider steps it inside `sync.Modify`; the law `FollowsTheMachine` plays generated runs of acquires, renews, releases and waits over two names against any provider and against the machine, and requires the same answer and the same holder at each step.
- **Laws on the contracts.** `Leases`: `OneHolder` (an acquire of a held lease fails `Held`, also for its holder), `TokensRise` (each grant has a larger token than every earlier grant of its name, across releases and expiries), `RenewExtends`, `RenewOfLostFails` and `ReleaseOfLostFreesNothing` (a renew or release of an expired grant fails `Lost`, and the next holder keeps the lease), `FollowsTheMachine`. `Ledger`: `StaleTokenIsRefused` (a write under a lower token, or the same token and another owner, fails `Stale` and changes no balance). `ergo test memory` runs each against `memory`'s providers.
- **Typed failures and exhaustive matches.** Each refusal is a record in the row: `Held{Name, By, Until}`, `Lost{Name, Token}`, `Stale{Seen}`. `Step` matches every pair of slot and event.
- **Explored races.** `memory/tests.ergo` starts two tasks that acquire one lease, and two that credit the ledger, at once. The `explored` file has the examples runner search every schedule of one preemption, so a provider that reads its `Ref` and then writes it in a second operation fails in a schedule the search finds (`testdata/mutants.json`).

## Run it

```sh
go build -o bin/ergo ./cmd/ergo
./bin/ergo build examples/coord/cmd/coord -o /tmp/coord
/tmp/coord run
/tmp/coord run -workers 2 -turns 16 -ttl-ms 250 -pause 3
./bin/ergo test examples/coord/memory
go run ./scripts/examples coord
```

## Cases

`basic` (the defaults: one refused stale credit), `two` (two workers, a short ttl, a longer pause), `nopause` (no pause: no credit is refused), `help`, `badflag` and `usage` (exit 2), and `bench` (`coord bench 100`).

## Receipt

`coord bench N` runs N turns against memory's providers: acquire, a fenced credit, release (`workload`). `benchmarks/stores/coord` is its hand Go control, a mutex and a map per provider, held to these cases by `TestControlAgrees`. Measured (`benchmarks/stores/README.md`): 4,908 user instructions and 6 allocations per turn, to the control's 1,513 and 0. That misses the target of no more instructions and no more allocations. The 6 allocations are union boxes: the machine's `Slot`, the prelude's `Decision` and the provider's `stepped`, two per lease operation.

## Limits found

- A provider's operation and the contract's agree on whether it can fail at all: `Leases.Holder` and `Ledger.Balance` may fail for a remote provider, so the memory provider's functions name `lease.Unavailable` in their rows, though they never fail.
- The token bucket of the plan (`bucket/`) waits for std `ratelimit`: the example does not write a limiter of its own (`examples/limiter` keeps the single-process bucket).
- `time.Manual.Advance` allocates about 1.5 KB per call and keeps about 450 B, so `bench` runs its turns at one instant (`benchmarks/stores/README.md`).
- The memory providers take their state over by its fields before they read it (`let mut next = slots` first). A read of the parameter after the bind makes the lowering clone the map on every call.
- The Redis provider waits for the units that let an Ergo program call go-redis with no hand binding.
