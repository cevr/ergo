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

## Example (`stm.ergo`)

```ergo
// Package stm holds the explored schedule proof for software
// transactional memory implemented in github.com/cevr/ergo/modules/stm/stmcore.

import github.com/cevr/ergo/modules/stm/stmcore
import task

test ExploredMoverClaimerObserverConserves {
	let a = stmcore.NewTxRef(4)
	let b = stmcore.NewTxRef(0)
	let c = stmcore.NewTxRef(0)
	let mover = task.Go() {
		stmcore.Atomically(func() fails stmcore.Retrying needs stmcore.Tx {
			a.Store(a.Load() - 2)
			b.Store(b.Load() + 2)
		})
	}
	let claimer = task.Go() {
		stmcore.Atomically(func() fails stmcore.Retrying needs stmcore.Tx {
			try stmcore.Check(b.Load() >= 2)
			b.Store(b.Load() - 2)
			c.Store(c.Load() + 2)
		})
	}
	let observer = task.Go() {
		stmcore.Atomically(func() int fails stmcore.Retrying needs stmcore.Tx { a.Load() + b.Load() + c.Load() })
	}
	mover.Wait()
	claimer.Wait()
	assert observer.Wait() == 4
	assert stmcore.Atomically(func() int fails stmcore.Retrying needs stmcore.Tx { a.Load() + b.Load() + c.Load() }) == 4
}
```
