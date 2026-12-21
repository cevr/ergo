# admit

A job admission tool whose gate is an Ergo machine of its own: the permits
free now and the waiters for them, in the order they began to wait, with laws
a weighted semaphore owes. Jobs share a capacity while they run. admit checks
every job's payload first, then admits the jobs through the gate and prints
each step. The gate has the shape of Go's `golang.org/x/sync/semaphore`
(`TryAcquire`, `Acquire`, `Release`), and the checker is Go's errgroup shape
written on std `tasks.Transform`: the example imports no Go package (FLIP F7).

```sh
admit 4 < jobs           # the gate machine, the checker on std tasks
admit -memory 4 < jobs   # the same run with admit/memory's providers
```

Each input line is `NAME WEIGHT PAYLOAD`, where the payload is numbers
separated by commas. A job that weighs more than the whole capacity is
refused. A job whose weight is free starts, and any other job is queued. The
started jobs finish and give their weight back, and then each queued job waits
for its weight. Then admit prints the refused jobs, one to a line, and exits
with status 1 when any job was refused.

## Layout

- `jobs/` is the domain: `Job`, `Parse`, the `Event` union a run prints, and
  `Run`, which matches every event exhaustively. It also holds two contracts
  with laws:
  - `Gate` (`Capacity`, `Take`, `Wait`, `Give`), with the laws
    `GiveRestores`, `NeverOverTakes`, `WaitTakes` and `RunGivesBack`;
  - `Checker` (`Check`), with the law `NamesFirstBad`, which holds every
    checker to `FirstBad`, the reference.
- `memory/` holds the providers in Ergo alone: a gate counted in a
  `sync.Ref`, and a checker that checks the payloads in turn. `ergo test
  memory` runs every law against them.
- `semaphore/` is `jobs.Gate` as a machine (`Permits`, started from its
  capacity). Its state is the permits free now and the waiters in line:
  - `Take` is `TryAcquire`: it takes permits that are free with no one
    queued ahead, and never waits;
  - `Wait` is `Acquire`: it queues and sleeps until a `Give` hands it its
    permits, and a stop of the task ends the wait with `jobs.Stopped`, the
    waiter leaving the queue having taken nothing;
  - `Give` is `Release`: it hands the permits to the waiters from the front
    of the line, and stops before the first that does not fit, so a later
    small waiter never jumps the head.
  Its laws hold the machine itself (`TakesKeepTheWhole`,
  `WaitRefusesMoreThanTheWhole`, `TakeNeverPassesTheLine`,
  `ReleaseWakesTheLongestThatFits`, `CancelTakesNothing`,
  `CancelGivesBackWhatAReleaseHanded`) and the gate's use of it under tasks
  (`StoppedWaitTakesNothing`, `GiveWakesTheWaiter`).
- `errgroup/` is `jobs.Checker` in Go's errgroup shape, on std
  `tasks.Transform`:
  - each payload is checked on a task of its own, at most the limit at once;
  - the first check to fail stops the rest;
  - which check fails first depends on the tasks, so a failed run names its
    job through `jobs.FirstBad`.
  `contexts.ergo` binds a checker in the named context the `NamesFirstBad`
  law runs under, since `New` takes a limit a law case cannot draw.
- `cmd/admit/main.ergo` is the only place that chooses the providers.
