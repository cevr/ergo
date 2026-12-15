implementor examples-tidewalk-replay-walk-word-law r1: ready /Users/cvr/.local/state/opencode-ember/scratch-examples-tidewalk-replay-walk-word-law/REPORT.md
Digest: added law WordNamesEachDecisionApart(pick uint8) beside Word in examples/tidewalk-replay/walk/machine.ergo (plus unexported helper drawnGame), with ledger row tidewalk-word-calls-a-stay-an-enter at the end of examples/tidewalk-replay/testdata/mutants.json. Before this, no law or test caught Word naming a stay "enter".
Head: c5acde4f8d41f687708a1766e81fbbf4685d904e
Checks: Done line (exit 0); also-green 1-5 (exit 0 each)

## Mutant first (method step 2)
machine.ergo:37 `return "stay"` changed to `return "enter"`. Then `ergo test --fresh -j 4 ./...` in examples/tidewalk-replay exited 0: it SURVIVED, so no existing law killed it. Reverted; the tree was clean afterwards.

## Done line
- Base f38eab57: exit 1, last line "missing law or test WordNamesEachDecisionApart in examples/tidewalk-replay/walk"
- Head c5acde4f8d41f687708a1766e81fbbf4685d904e: exit 0, no output

## Also green (at head)
1. fmt --check + lint ./walk: exit 0, last line "./walk: no diagnostics"
2. ergo test -j 4 ./...: exit 0, no FAIL/panic, last line "PASS (1 tests)"
3. mutants -check-apply: exit 0, "check-apply: 0 rows do not apply"
4. fresh mutant run: exit 0, "mutants: 1 judged: 1 killed" (killed by examples/tidewalk-replay/walk:law:WordNamesEachDecisionApart, at machine.ergo:37)
5. scripts/residue: exit 0, no output

## Ledger row
tidewalk-word-calls-a-stay-an-enter, origin "wf10 W1215S", decl Word, from `return "stay"`, to `return "enter"`, killers ["examples/tidewalk-replay/walk:law:WordNamesEachDecisionApart"]. Fresh run: 1 judged, 1 killed.

## Assumed
- The file and line were as the brief says (line 37 is `return "stay"`).
- drawnGame(pick) draws a game value by pick % 3: 0 gives Start() (Playing), 1 gives Won{W: WalkOf(Start())}, any other gives Drowned{W: ...}.
- Word is called as Word(d). Its first parameter, machines.Decision, is not a type of this package, so the method form does not apply.
- The integer match is written with `case _:` because ergo fmt rejects `default:` (S001).

## Left
None.

## Prior art
- Gleam: pattern matching must be exhaustive, but nothing checks that string labels are distinct; people use unit tests with gleeunit, one assertion per variant.
- ReScript: switch is exhaustive, and a variant-to-string function is usually tested with example-based Jest/rescript-test assertions; @as-annotated variants get their string from the compiler.
- Elixir: an atom-to-string mapping is tested with ExUnit example cases or StreamData property checks over generated values; mutation testing comes from tools such as Exavier/Muzak.
