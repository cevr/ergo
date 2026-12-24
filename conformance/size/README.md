# Size conformance

Raw measurement records for the [small executable contract](../../docs/specs/binary-reachability.md), and the native binary size budget of the full gate (`native-budgets.json`). Every number in a record is a raw measurement, not a performance claim; `native-budgets.json` holds the ceilings the gate checks.

The .ef migration removed the earlier `.ef` language, and with it the old size fixtures, the size matrix and `ergo build --receipt` ([retirement record](../../docs/receipts/retire-ef.md)). The native size step runs now: it builds the fixtures hello, pure, unused, kvstore and deploys through the native route as bin/ergo-self makes them on linux/amd64, and fails when a fixture is over its ceiling in `native-budgets.json`. A ceiling is the measured executable bytes plus 2 %, rounded up. relay and pairing join when the native route builds them.

| Path | Contents |
| --- | --- |
| `native-budgets.json` | Ceilings in bytes for the fixtures the gate's native size step builds, with the rule that set them. |
| `benchmarks/rivals/go/size/minimal`, `benchmarks/rivals/go/size/managed` | Matched idiomatic Go controls that keep a fixture's contract with the standard library only. The minimal control cancels on a termination signal through `signal.NotifyContext` and runs its work in an owning scope. Nothing measures them. |
| `benchmarks/rivals/go/size/minimal-floor` | Unmatched floor: the minimal result printed with no cancellation or scope. It bounded the minimal row from below and was never compared as an equivalent program. |
| `receipts/*.json` | Recorded matrix runs. Each one is bound to its commit, dirty state, toolchain and fixture, control and runtime hashes. Runs recorded before 2026-10-26 (schema `ergo.size-conformance/2`) also measured the removed JavaScript target and TypeScript controls. |

The removed fixtures, matrix and receipt code are at commit `dbf135bf`: [`conformance/size/fixtures`](https://github.com/cevr/ergo/blob/dbf135bff09901e85385945593113f35b300199c/conformance/size/fixtures), [`conformance/size/matrix`](https://github.com/cevr/ergo/blob/dbf135bff09901e85385945593113f35b300199c/conformance/size/matrix) and [`internal/receipt`](https://github.com/cevr/ergo/blob/dbf135bff09901e85385945593113f35b300199c/internal/receipt/receipt.go).
