implementor examples-triage-entry-parse-law r1: ready /Users/cvr/.local/state/opencode-ember/scratch-examples-triage-entry-parse-law/REPORT.md
Digest: Added law ParseReadsASeverityAndAHostAndRefusesAnyOtherShape beside Parse in examples/triage/entry/entry.ergo, plus the unexported helper refuses beside it. It kills mutant triage-entry-parse-accepts-three-fields (entry.ergo:27 "!= 2" becomes "< 2"). Before this change no law or test killed it: the existing gen_laws case "a b c" fails anyway because its first word is not a severity. Ledger row added at the end of examples/triage/testdata/mutants.json.
Head: e6b5724ae13d343c8633279d32cfc7bf03d82049
Checks: Done line at base (exit 1), Done at head (exit 0), Also-green 1-5 (exit 0 each)
Left: none

## Done
- Base f38eab57: exit 1. Last line: "missing law or test ParseReadsASeverityAndAHostAndRefusesAnyOtherShape in examples/triage/entry"
- Head e6b5724ae13d343c8633279d32cfc7bf03d82049: exit 0, no output (the grep found "ok ... ParseReadsASeverityAndAHostAndRefusesAnyOtherShape" and no FAIL or panic line)
- Head with the mutant applied by hand: exit 1. Lines: "FAIL law ParseReadsASeverityAndAHostAndRefusesAnyOtherShape (case 1 of 100, seed 1, size 0: sev = 0, n = 0; shrunk from: sev = 2, n = 1): law refuted at entry.ergo:48:2: the law is false"

## Step 2 (mutant applied first, at the base)
`ergo test --fresh -j 4 ./...` exited 0 with the mutant applied: it survived every existing law and test. I reverted it afterwards.

## Also green
1. fmt --check + lint ./entry: exit 0 ("./entry: no diagnostics")
2. ergo test -j 4 ./...: exit 0
3. mutants -check-apply: exit 0 ("check-apply: 0 rows do not apply")
4. fresh mutant run: exit 0 ("mutants: 1 judged: 1 killed")
5. scripts/residue: exit 0, no output

## Ledger row
- name: triage-entry-parse-accepts-three-fields
- origin: wf10 W1215S
- from: "\tif fields.Len() != 2 {"
- to: "\tif fields.Len() < 2 {"
- killer: examples/triage/entry:law:ParseReadsASeverityAndAHostAndRefusesAnyOtherShape
- fresh run: "mutants: 1 judged: 1 killed"

## Assumed
- The killer string follows the admit rows ("<pkg dir>:law:<Name>"). The neighbouring triage rows name "examples:triage" instead.
- The red mutant run left an untracked examples/triage/ergo.cases (one refuted tape line). It is not tracked at the base and is not a writable path, so I deleted it (red-run lines are restored). The green runs at the head left nothing.
- The file matched the brief: entry.ergo:27 is "if fields.Len() != 2 {".

## Prior art
- Gleam: gleeunit has only example tests, no property laws or mutation testing. A parser's refusal shapes are pinned by hand-written cases.
- ReScript: no built-in property or mutation tooling. Users bring fast-check or Stryker (JS level) from outside the compiler.
- Elixir: StreamData's ExUnitProperties (`property ... check all`) states this kind of law beside tests. Mutation testing (e.g. Muzak) is a separate tool with no ledger.
