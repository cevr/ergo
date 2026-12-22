# ergo.dev/tn1

TN1, input version 2: a small ternary network over a host-neutral feature record, as an installable module (not std). Every value is an integer, so a finding has the same bits on every host and in every engine.

- `ParseRecord(text) Features` reads a record (`record.ergo` states the form): per line its kind (`Blank`, `Code`, `CommentOnly`, `DocComment`, `Directive`), its syntactic depth, the node kinds that start on it, two 64-bit word sketches and the comment's text; per declaration-sized node its span, name words, counts, handler shapes and a SimHash of its shape. Ergo's parser fills it (`compiler/lint/features`; from `compiler/`, `ergo run ./cmd/tn1record -- FILE`); a TypeScript host fills the same fields from ESTree.
- `ParseNet(text) Net` reads a weights file (`net.ergo` states the form); `Packed` and `ID` are its canonical bytes and their SHA-256, the model's name.
- `Run(net, record) []Finding` is the forward pass (`run.ergo` states it): line, score and probability in thousandths.
- `NarrationControl()`, `NarrationControlStop()` and `Seeded(seed, D, F, K, H)` write weights files from their arguments alone. A weights file may read `words stop` after its header: the comment's word planes then leave out `StopWords` (function words such as "the", "now", "each"), read from the line's comment text, so prose narration is measured by its content words. `NarrationControlStop` is the control with it (`testdata/vectors/nets/control-stop.tn1`).
- `Expected(records, nets)` writes the conformance vectors' findings. `testdata/vectors` holds the vectors: sources (`src/`), their records (`records/`, made by `compiler/cmd/tn1record`: `--out DIR FILE...` writes them, `--check DIR` exits 1 at the first that differs), networks (`nets/`, made by `tn1 seeded` and `tn1 control`) and `expected.tsv`. This engine is the reference; another engine (the hand-written JavaScript one of oxlint-plugin-effect) must reproduce every line of `expected.tsv`. No engine is generated from this source: Go is Ergo's only target.

- `ParseRows`, `Fit`, `Probe` and `Lexical` are the narration probe: labelled rows of real comments (`testdata/narration-*.jsonl`), a network fitted to one split with its threshold calibrated on another, and the counts on a hold-out. `testdata/narration-refutation-probe.md` records the run and its verdict (REFUTED).

- Package `api` is the module's Api: `Control`, `ControlStop`, `Seeded`, `Id`, `Run`, `Vectors`, `Score` and `Probe` over the files at the paths they are given, with typed failures; `api.New()` is its provider over the `fs.Files` in force. `ergo gen` writes its surfaces from it: the hub (`api/apiapi`), the command line (`api/apicli`, which `examples/tn1` hosts as `tn1`), the MCP tools (`api/apimcp`) and Effect RPC (`api/apirpc`). A program that holds texts, not files, calls this package itself.
- Package `suite` scores a network against a labelled suite and holds it to a bar.

Tests (`ergo test .`): `VectorsAreReproduced` holds the engine to the vectors; the law `PermilleRises` holds the probability table. The record's own guarantees are held beside its filler: the laws of `compiler/lint/features` (indentation leaves the record), and `tn1record --check testdata/vectors` (the vectors' records are what the parser makes of their sources).

Install: `require ergo.dev/tn1 v…` in the program's `go.mod` with `replace ergo.dev/tn1 => ../../modules/tn1`, as `examples/tn1` does. It uses no Go.
