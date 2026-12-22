# infra

An Ergo module of this repository (`modules/`, MK0): infrastructure as code in direct style (IA1; the design model is [`models/infra`](../../models/infra/infra.ergo)).

| Package | What |
| --- | --- |
| `infra` | `Driver[P, A]` with its four laws and their checks over `Calls`, `Kind[P, A]`, `State[P]` and `Lock` with their laws, `Pass` (one plan, refreshing plan or apply), `Engine` (a kind in a pass), `Step`, `Begin`, `Finish` (the sweep), `Destroy`; `Deploy`, `WriteOutputs`, `OutputsSpec` (IA4); `Run`, `Exec`, `Deployment`, `Bound` (the command line, IA3) |
| `infra/api` | the module's Api, `api.Api`: `Plan`, `Refresh`, `Apply`, `Destroy`, `State`, `Unlock` of a stage, and `Stack`, its provider over any `Deployment`; beside it the generated hub, command line, MCP tools and RPC (`apiapi`, `apicli`, `apimcp`, `apirpc`) |
| `infra/memory` | a cloud of directories and files with a driver per kind, a state store, a lock, and a `Fuse` that fails a chosen call as a crash would; `Runners`, a `Runner` that runs nothing, with `Exit` for a runner that ends by itself; `Sites`, a small stack as a `Deployment`, for laws over a whole one |
| `infra/local` | `Runners`, the `Runner` of child processes of this machine (std exec's `Spawner`): copies of one image, each in a process group of its own, stopped by pid and start time, so only a process it started is signalled |

## Runner: elastic capacity (FLEET-POOL)

`Runner` is FLAME's backend as one contract: `Start(pool, launch)` starts a copy of the provider's one image with its arguments and environment and gives the runner's name, `Stop(pool, name)` ends it and returns once it has ended, `List(pool)` is the runners of a pool that have not ended, and `Ended(pool)` reports each end once, stopped or exited. A cloud is a provider of it, never a requirement; `cmd/<name>/main.ergo` chooses one. Laws, run for `memory.Runners` and `local.Runners`: `ListedUntilStopped`, `StopIsIdempotent` (a second Stop is no failure; the end is reported once), `NamesAreUniquePerPool`, `StopStaysInItsPool` (a Stop in one pool, of another pool's name or a name never started, touches nothing else); and beside each provider `ExitIsReportedOnce`, and for `local` `StopSignalsOnlyItsOwn`. The pool that drives it is `modules/fleet/pool`.

## The row's protocol

An apply of an object writes its row `Creating`, calls the driver's `Apply`, and writes the row `Live`. The sweep (at `Finish`) and a destroy write `Deleting`, call `Delete`, and remove the row, the newest object first. A run takes a row that is not live as work to do again (`Resume`; the driver's `RetrySafe` makes that safe). A plan records the same steps and calls no host. A failure between `Begin` and `Finish` leaves the lock held, as a crash does; an operator breaks it by naming the holder.

## Laws

- `Driver`: `AttrsIsApply`, `RetrySafe`, `ReadAfterApply`, `DeleteIsIdempotent`, run for `memory.Dirs` and `memory.Files`. Each calls its exported check (`AttrsIsApplyHolds` and the rest, over `Calls`, the driver's operations as values; `CallsOf` makes them from a driver), which `modules/qualify`'s `drivers` suite runs against a driver given at run time (`qualify infra ADDRESS`).
- `State`: `PutThenGet`, `RemoveThenGet`; `Lock`: `LockExcludes`, `BreakNamesTheHolder`.
- `memory.ApplyConverges`: the model-based test after `models/infra`, in a wider scope: six objects of two kinds, any props, two runners taking turns, a crash at any call to the cloud or a store (before or after its effect), then a destroy. After every run the rows and the cloud agree (NoOrphan, LiveIsTrue); a finished run leaves what its stack wants (Converged), and a second plan has no step; a plan calls no host; the destroy leaves the cloud empty. `memory.DestroyIsNewestFirst`: a destroy deletes in the reverse of the order of creation, across kinds. `memory.PlanCountsEachObjectOnce`: a stack that ensures an object twice with the same props plans one step for it, as a stack that ensures it once (PX7).

## Outputs

A stack returns a record `O` of its own, one that has a codec. `Deploy` runs it: `Begin`, the stack, `Finish`, and only then, in an apply, `WriteOutputs` writes `O` as JSON at a path (the file is replaced whole). A program reads it with std `config`: `config.Load[O](infra.OutputsSpec(path))`. Laws: `memory.OutputsRoundTrip` (what infra writes, config reads back as the same record) and `memory.OutputsAfterTheApply` (after a crash at any call of a second apply, the file holds the first apply's outputs; after it ends, the second's).

## The Api

`api.New(deployment, text)` is the Api over a `Deployment`; `text` is the JSON of its outputs. A program imports it, and [`examples/infra`](../../examples/infra/README.md) hosts the generated command line and MCP tools over a small stack. Each operation is one function of package `infra` (`PlanStage`, `RefreshStage`, `ApplyStage`, `DestroyStage`, `StageState`, `UnlockStage`), which `Exec` calls too. Laws: `PlanIsTheApply`, `DestroyTakesEveryRow`, `UnlockOfAFreeLock`, and beside the memory provider `CrashedApplyIsResumed`.

The generated MCP tools do not mark `apply` and `destroy` as destructive and ask nothing; a command line asks through its `Policy`.

## The command line

`cmd/<name>-infra/main.ergo` gives `infra.Run` a `Deployment`: the program's name, the default holder of the lock, the lock of a stage, `Bind` (the stack of a stage over the engines of a pass; only main chooses the drivers), and where the outputs go. `Exec` is the same, as an `Output` a test reads with no host.

| Command | Does |
| --- | --- |
| `plan [-stage S] [-json] [-refresh]` | the changes an apply would make, a line each, then `plan: N changes`. It calls no host; `-refresh` also reads each live object and lists it `drifted` or `gone` (it writes nothing; an apply does not repair drift) |
| `apply -yes [-stage S] [-json] [-holder H]` | the changes, then the outputs. Without `-yes` it changes nothing and exits 2 |
| `destroy -yes [-stage S] [-json] [-holder H]` | deletes every object, newest first, then the stage's outputs file, which would name objects that are gone |
| `state [-stage S] [-json]` | the rows and who holds the lock |
| `unlock [-stage S] HOLDER` | breaks the lock HOLDER holds (a run that crashed) |

Exit status: 0 done, 1 a run failed (an apply's lock stays held), 2 a command line it cannot read or a missing `-yes`, 3 the lock is held by another. Tests: `memory.CommandLineSession` (a scripted session) and the law `memory.RefreshFindsDrift`.

The mutant ledger (`testdata/mutants.json`) plants the design model's six mutants in the code, and d02's driver whose `Read` gives `None`.

## Decided

- The state store is per kind (`State[P]`), so a row keeps its props typed and needs no codec; the lock is per stack (`Lock`). The plan's `State { …, Lock, Unlock }` is split in two.
- A plan's change for a row left creating or deleting with the same props is `Resume`.
