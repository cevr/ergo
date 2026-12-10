# Ember batch 23, 2026-12-10T15:24:08Z: FOR THE MAC (5 units; planner B's first: commands and examples off Go)

Each unit names its own base (three bases: origin wf10/g503-merge a7d3a2b95b, origin wf10/ember-land-reach-graph 38e02f9ab8, origin wf10/ember-unitjudge e8a5a443f1); branch ember/<id in lower case>. None depends on another. These go AHEAD of the ledger re-anchor units of batches 21 and 22 as lanes free (they are on the road to the commands off Go).

1. EXAMPLES-STATION-STATS-DROPS-IMPORT-GO-RUNTIME.md: base a7d3a2b95b. examples/station-stats drops `import go runtime` and `go.Foreign`, reading the default worker count from `os.NumCPU()` About 25 min.
2. EXAMPLES-CBORPACK-CBOR-DROPS-IMPORT-GO-MATH.md: base a7d3a2b95b. examples/cborpack/cbor drops `import go math` and calls `std/math`'s `Float64bits` About 20 min.
3. STD-UTF8-EXPORTS-IS-PUNCT-AND-IS-SYMBOL.md: base a7d3a2b95b (a BUMP: std/). std utf8 exports `IsPunct(r rune) bool` and `IsSymbol(r rune) bool` over existing native tables and `native.externs` rows About 30 min.
4. LAND-REACH-COMMAND-ENTRY-IN-ERGO.md: base 38e02f9ab8. `compiler/landreach` gains `Run` (`-diff` and `-recheck` modes + `REACH_*` env) and its CLI entry `compiler/cmd/landreach/main.ergo` About 55 min.
5. UNITJUDGE-COMMAND-ENTRY-IN-ERGO.md: base e8a5a443f1. `compiler/unitjudge` gains JSON unit loading, `plan`/`done`/`accept` `Run`, and its CLI entry `compiler/cmd/unitjudge/main.ergo` About 65 min.
