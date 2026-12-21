# stm

Software transactional memory for Ergo (`github.com/cevr/ergo/modules/stm/stmcore`),
built over `sync.Ref`, `sync.Semaphore`, `sync.Latch`, and `scope.OnExit`.

## What it gives

- **Cells and capability (`stmcore/tx.ergo`)**: `TxRef[T]`, `NewTxRef`,
  `Load`, `Store`, the `Tx` operation type (sealed by its unexported
  operations, with contract law `Tx.CheckpointRollbackHolds`), and `Retrying`.
- **Transactions and combinators (`stmcore/tx.ergo`)**: `Atomically`,
  `Retry`, `Check`, and `OrElse`.
- **Protocol model (`stmcore/model.ergo`)**: the `TxProtocol` finite-state
  machine (`NoDirtyReadBeforeCommit`, `WaiterRegisteredBeforeUnlock`) and
  `ModelAgrees` against a sequential reference model.
- **Machine and mailbox combinators (`stmcore/machines.ergo`,
  `stmcore/serve.ergo`)**: `Refused`, `Deliver`, `Await`, `Accept`,
  `Outputs`, and `Server`, `Serve`, `Send`, `Stop`.

## Requiring the module

In a program's `go.mod`:

```
require github.com/cevr/ergo/modules/stm v0.0.0

replace github.com/cevr/ergo/modules/stm => ../../modules/stm
```

Then import `github.com/cevr/ergo/modules/stm/stmcore`.

## Proof of atomicity

The law `TransfersConserve` (`stmcore/tx.ergo`) runs two transfers and an
observer at once and holds that every snapshot and the end state keep the
total; `ModelAgrees` holds the engine to a sequential reference model.
