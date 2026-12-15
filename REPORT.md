implementor examples-forge-memory-value-law r1: already killed by examples/forge/memory:law:forge.Assayer.TakesOnlyGrades (for Ores) /Users/cvr/.local/state/opencode-ember/scratch-examples-forge-memory-value-law/REPORT.md
Digest: The mutant forge-ores-keep-an-ungraded-worth (ores.ergo:18 "if forge.IsGrade(worth) {" -> "if true {") is already killed by the existing interface law forge.Assayer.TakesOnlyGrades, run for Ores over NewOres of generated tables. Per method step 2 and AGENTS.md Tests (no law without a mutant only it kills), nothing was added: no law, no ledger row, no commit.
Head: f38eab57ee96c47cbc69001e621e896e04b76dc9 (= base; no commits)
Checks: Done line at base (exit 1, last line "missing law or test OresHoldOnlyGradedWorthsAndRefuseTheRest in examples/forge/memory"); mutant applied + "cd examples/forge && ../../bin/ergo test --fresh -j 4 ./..." (exit 1)
Left: none. The law, the ledger file and the Also-green lines were not done because the method stops at step 2 when the mutant is already killed.

## Mutant run (base f38eab57ee, ores.ergo:18 hand-mutated, reverted after)
FAIL law forge.Assayer.TakesOnlyGrades for Ores (case 29 of 100, seed 1, size 7: provider = NewOres(Map[string, int]{"": 0}), ore = ""; shrunk from: ...): law refuted at ore.ergo:27:3: the law is false (evaluated)
FAIL (1 of 3 tests)   [examples/forge/memory]
mutant exit 1
Every other package was green under the mutant. The red run wrote an untracked examples/forge/ergo.cases; I removed it. The tree is clean at the base.

## Files vs brief
ores.ergo:18 is as the brief says. examples/forge/testdata/ does not exist at the base, and this unit does not create it.

## Assumed
"Already killed" ends the unit, as the brief and the orchestrator say. The killer's name follows the ledger form: examples/forge/memory:law:forge.Assayer.TakesOnlyGrades.

## Prior art
- Gleam: has no built-in property laws. gleeunit/qcheck property tests run against each implementation by hand. Mutation testing is not part of the toolchain.
- ReScript: no laws in the language. Properties come from fast-check bindings, and mutation testing comes from Stryker run on the JS output.
- Elixir: behaviours have no laws. StreamData properties are written per implementation, and mutation testing comes from third-party tools (e.g. muzak/exavier), not from mix.
