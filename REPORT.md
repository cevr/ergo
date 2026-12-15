implementor examples-router-model-route-in-flight-law r1: ready /Users/cvr/.local/state/opencode-ember/scratch-examples-router-model-route-in-flight-law/REPORT.md
Digest: examples/router-model/route/server.ergo gains law InFlightIsTheOpenCountOfEveryLiveStateAndZeroWhenStopped (beside InFlight, helper holdsOpen called in method form) and a new ledger examples/router-model/testdata/mutants.json with the one row router-model-inflight-of-draining-is-zero, which only this law kills.
Head: 494e1505be49f24fd36a48b2828558cf3b416703
Checks: Done line (exit 0), also-green 1-5 (exit 0 each)
Left: none

## Done line
- Base f38eab57ee: exit 1, last line "missing law or test InFlightIsTheOpenCountOfEveryLiveStateAndZeroWhenStopped in examples/router-model/route"
- Head 494e1505be49f24fd36a48b2828558cf3b416703: exit 0, no output (log held "ok law ...InFlightIsTheOpenCountOfEveryLiveStateAndZeroWhenStopped")

## Mutant first
- The brief's one-line mutant (server.ergo:126 "d.InFlight" -> "0") does not compile at this base: "route/server.ergo:125:19: error S110: the binding d is read nowhere in its arm; drop `as d`" (a check failure, not a law kill). Going by the file, the valid mutant is two lines: "\tcase Draining as d:\n\t\td.InFlight\n" -> "\tcase Draining:\n\t\t0\n".
- Under that mutant, `ergo test --fresh ./...` in examples/router-model: exit 0, PASS (5 tests): it survived every existing law (InFlightBounded, DrainingRefusesNew included). Not already killed.

## Also green
1. fmt --check + lint ./route: exit 0 ("./route: no diagnostics")
2. ergo test -j 4 ./...: exit 0 ("PASS (6 tests)", cmd "PASS (0 tests)")
3. go run ./scripts/mutants -check-apply examples/router-model/testdata/mutants.json: exit 0 ("check-apply: 0 rows do not apply")
4. mutants -fresh -run '^router-model-inflight-of-draining-is-zero$': exit 0 ("mutants: 1 judged: 1 killed")
5. go run ./scripts/residue: exit 0, no output

## Ledger row (new file examples/router-model/testdata/mutants.json)
name router-model-inflight-of-draining-is-zero; origin "wf10 W1215S"; file examples/router-model/route/server.ergo; from "\tcase Draining as d:\n\t\td.InFlight\n"; to "\tcase Draining:\n\t\t0\n"; killers ["examples/router-model/route:law:InFlightIsTheOpenCountOfEveryLiveStateAndZeroWhenStopped"]. Fresh run: "killed router-model-inflight-of-draining-is-zero examples/router-model/route/server.ergo:126 by examples/router-model/route:law:InFlightIsTheOpenCountOfEveryLiveStateAndZeroWhenStopped (fail)".

## Assumed
- Two-line mutant (above) instead of the brief's one line, which cannot compile.
- Variants have no methods (S104 "Stopped has no field or method InFlight"), so the Stopped value is read as []Server{Stopped}[0] to get a Server receiver.
- Added "import strings" for strings.HasSuffix. The ledger file was created with an "about" key like the lru ledger has.

## Prior art
- Gleam: no laws; gleeunit example tests plus qcheck property tests sit in test/, apart from the code they cover.
- ReScript: no built-in laws or mutation tests; rescript-test/Jest example tests, with Stryker-style mutation testing only through the JS output.
- Elixir: ExUnit doctests and StreamData `check all` properties next to the module; mutation testing (exavier/muzak) is a third-party tool with no committed ledger.
