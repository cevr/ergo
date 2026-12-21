# qualify

An Ergo module of this repository (`modules/`). It says whether a backend is supported. It runs a contract's laws against a provider given at run time and answers law by law, with the facts the laws rely on ([supported backends](../../docs/specs/supported-backends.md); wf10 PROVIDER-QUALIFY).

| Package | What |
| --- | --- |
| `qualify/qualify` | `Qualifier`, an Api: `Qualify(contract, address)` gives a `Report`, which holds a `Verdict` per law (`Held`, `Failed` with the smallest failing case, its reason and seed, or `NotRunnable` with its reason) and the `Fact`s. A provider that does not hold every law fails `Unqualified` with the whole report; a contract or address with no provider fails `Unknown`. `Law`, `Suite`, `Run` (std `gen`'s `Check` per law), `Broke`, `Skip`, `Word`, `Text`, and `Tool` (the Qualifier over an `open` function a binary gives). `qualifyapi`, `qualifycli` and `qualifymcp` are generated from it (`ergo gen api|cli|mcp`). |
| `qualify/stores` | `objstore.Store`'s eight laws as a suite over a store value, each the check its member law calls. Each case runs in `objstore-qualify/N/` through `Under` (a folder of a store is a store; objstore's laws run over it), and the facts are measured in `objstore-qualify/facts/`. |
| `qualify/drivers` | `infra.Driver`'s four laws as a suite over a driver value, through `infra.Calls`. A case whose call fails is rejected. |

The command is `examples/qualify`: `qualify CONTRACT ADDRESS`, `qualify mcp`, the fake S3 as a process (`qualify serve-s3 FAULT`), and `qualify against FAULT`.

## Laws

- `Qualifier.AnswerIsTheAsk`: an answer names the contract and the address it was asked for, and it is a success exactly when every law held. It runs over the toy contract (`Toy`) and through the generated Api's Client.
- `FailedIsTheSmallestCase`: a law that is false from 10 up fails at x = 10, with its reason and seed.
- `HeldCountsItsCases`: a law that holds is held over the cases asked, and a law no case of which can run is `NotRunnable` with the provider's reason.
- In `stores`, objstore's laws for `Under` over the memory store.

The mutant ledger is `testdata/mutants.json`.
