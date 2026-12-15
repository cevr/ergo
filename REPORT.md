implementor examples-ritmo-disk-put-law r1: ready /Users/cvr/.local/state/opencode-ember/scratch-examples-ritmo-disk-put-law/REPORT.md
Digest: law PutRefusesASlotThatIsNotAPlainName(pick uint8) added beside Put in examples/ritmo/disk/folder.ergo (with unexported helpers notPlain, refusal; refusal called in method form). It kills ritmo-folder-put-accepts-a-dotted-slot, which no existing law or test killed. New ledger examples/ritmo/testdata/mutants.json holds that one row.
Head: 853c2cd8cfdb1be9013c5d0e5a416a260d4abdd7
Checks: Done line at base f38eab57 (exit 1), at head (exit 0); also-green 1-5 (exit 0 each)

## Done
- Base f38eab57ee96c47cbc69001e621e896e04b76dc9: exit 1, last line "missing law or test PutRefusesASlotThatIsNotAPlainName in examples/ritmo/disk".
- Head 853c2cd8cfdb1be9013c5d0e5a416a260d4abdd7: exit 0, no output.

## Mutant first
I applied the mutant (folder.ergo:31: removed " || strings.HasPrefix(slot, \".\")") and ran cd examples/ritmo && ../../bin/ergo test --fresh ./...: exit 0, all green (19 ok lines, including disk's GetSeesPut and SlotsAreApart). So no existing law or test killed it. Then I reverted it.
With the law added and the mutant applied, the Done line exits 1: "FAIL law PutRefusesASlotThatIsNotAPlainName (case 1 of 100, seed 1, size 0: pick = 254): law refuted at folder.ergo:56:2". I removed the ergo.cases that the red run wrote.

## Also green
1. fmt --check ./disk && lint ./disk: exit 0 ("./disk: no diagnostics")
2. ergo test -j 4 ./... (examples/ritmo): exit 0
3. go run ./scripts/mutants -check-apply examples/ritmo/testdata/mutants.json: exit 0 ("check-apply: 0 rows do not apply")
4. fresh mutant run for ritmo-folder-put-accepts-a-dotted-slot: exit 0 ("mutants: 1 judged: 1 killed")
5. go run ./scripts/residue: exit 0, no output

## Ledger row (new file examples/ritmo/testdata/mutants.json)
name ritmo-folder-put-accepts-a-dotted-slot; origin "wf10 W1215S"; file examples/ritmo/disk/folder.ergo
from "\tif slot == \"\" || strings.Contains(slot, \"/\") || strings.HasPrefix(slot, \".\") {\n"
to   "\tif slot == \"\" || strings.Contains(slot, \"/\") {\n"
killers ["examples/ritmo/disk:law:PutRefusesASlotThatIsNotAPlainName"]; fresh run: 1 judged, 1 killed.

## Assumed
- The smallest world is topdown.Empty().
- No "anchor" key on the row, as in the lru form the brief names.
- The ledger's "about" text is "ritmo's application mutants." Other units append rows after this one; the root merges the ledgers.
- fstest is imported in folder.ergo, a non-test file, as examples/kvstore/file/log.ergo already does.
- The file and its lines were as the brief says.

## Left
Nothing.

## Prior art
- Gleam: gleeunit tests sit in test/ apart from the source. It has no laws beside the declaration and no mutation ledger; property tests come from qcheck, a third-party package.
- ReScript: tests are separate files run by a JS runner (rescript-test, Jest bindings). Mutation testing goes through Stryker on the compiled JS, with no per-repository ledger of killers.
- Elixir: StreamData's ExUnitProperties writes properties in test files. Muzak and Exavier do mutation testing and report survivors per run; neither records which test kills which mutant.
