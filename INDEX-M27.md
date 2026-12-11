# Mac batch M27: re-issues of 27 units of M1 to M8 under the Ergo root's go-tree ruling

Count (for the root to reconcile with its 730 of 2,522): this planner counts a row when its "file" is an .ergo file (any ledger, including the Go ledgers under internal/, cmd/, scripts/) and every killer is a Go test, a killer under internal/, cmd/, scripts/ or runtime without ":law:"; killers of the examples command ("examples:...") count neither way, so rows killed only by examples are outside this slice. That gives 1,757 of the 8,037 rows of .ergo files (1,570 in std, 108 in compiler, 77 in examples, 2 elsewhere); 1,523 of them sit in the two shared stage0 Go ledgers. Counting instead only ledgers outside internal/, cmd/, scripts/ and runtime gives 173 Go-test-only rows of 6,353 (1,272 when examples killers also count as not Ergo); no definition tried here gives 730 of 2,522.

Each brief below replaces the text first published in the batch named. It changes in three places: rows whose mutant is Go code that only the deleted tests kill now STAY as go-tree gap rows (killers [], gap "go-tree: <file>; goes with the Go"); a Go test that kills a row whose mutant sits in internal/stage0/lower or internal/stage0/check is no longer deleted (the oracle exception); hand-back goes to origin ember/<id in lower case>. Every Done was run again at the base and is red (exit 1). If a unit already ran on the old text, its head may need only the gap rows and the kept tests; the root decides.

RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

1. OFF-GO-STD-EXEC-STD.md: re-issue of M1; go-tree gap rows 2; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
2. OFF-GO-COMPILER-SYNTAX-DUMP-FIXLINES.md: re-issue of M1; go-tree gap rows 1; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
3. OFF-GO-COMPILER-SYNTAX-HOST-FILESTAT.md: re-issue of M2; go-tree gap rows 0; oracle tests kept 1 (internal/stage0/lower:TestFileStatNeedsOnlyAmbient); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
4. OFF-GO-COMPILER-FORMAT-FUNCSREWRITE.md: re-issue of M2; go-tree gap rows 0; oracle tests kept 2 (internal/stage0/check:TestRewriteOverFunctions, internal/stage0/check:TestRewriteOverFunctionsRows); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
5. OFF-GO-STD-RPC-HELD.md: re-issue of M2; go-tree gap rows 1; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
6. OFF-GO-STD-TOML-STD-TOML.md: re-issue of M2; go-tree gap rows 0; oracle tests kept 1 (internal/stage0/lower:TestTOMLDecode); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
7. OFF-GO-STD-PUBSUB-STD-PUBSUB.md: re-issue of M2; go-tree gap rows 1; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
8. OFF-GO-COMPILER-SYNTAX-LETS.md: re-issue of M2; go-tree gap rows 1; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
9. OFF-GO-STD-HTTP-NATIVEREADS.md: re-issue of M3; go-tree gap rows 1; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
10. OFF-GO-COMPILER-FORMAT-WIREKEYS.md: re-issue of M3; go-tree gap rows 0; oracle tests kept 3 (internal/stage0/check:TestWireKeysDeclared, internal/stage0/check:TestWireKeyDiagnostics, internal/stage0/check:TestWireKeysFollowTheRule); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
11. OFF-GO-STD-UI-TEST-TRACE.md: re-issue of M3; go-tree gap rows 4; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
12. OFF-GO-STD-JSONSCHEMA-STD-JSONSCHEMA.md: re-issue of M4; go-tree gap rows 0; oracle tests kept 1 (internal/stage0/lower:TestStdJSONSchemaLawsRun); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
13. OFF-GO-STD-HTTP-NATIVESHTTP.md: re-issue of M4; go-tree gap rows 7; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
14. OFF-GO-COMPILER-FORMAT-FACTS-SYNTAX.md: re-issue of M4; go-tree gap rows 2; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
15. OFF-GO-STD-JSON-JSON-RAW.md: re-issue of M5; go-tree gap rows 2; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
16. OFF-GO-STD-JSON-STD-JSON.md: re-issue of M5; go-tree gap rows 4; oracle tests kept 1 (internal/stage0/lower:TestStdJSONLawsRun); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
17. OFF-GO-COMPILER-FORMAT-ORPATTERN.md: re-issue of M5; go-tree gap rows 5; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
18. OFF-GO-STD-DENSE-STD-DENSE-LOWER.md: re-issue of M5; go-tree gap rows 1; oracle tests kept 1 (internal/stage0/lower:TestDenseFlatTableRegrowsOnce); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
19. OFF-GO-STD-STRINGS-STD-TEXT2.md: re-issue of M6; go-tree gap rows 3; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
20. OFF-GO-STD-PROMPT-STD-PROMPT.md: re-issue of M6; go-tree gap rows 0; oracle tests kept 1 (internal/stage0/lower:TestPromptLaws); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
21. OFF-GO-STD-JSONSCHEMA-SCHEMA.md: re-issue of M6; go-tree gap rows 8; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
22. OFF-GO-MODULES-ATLAS-KERNEL-WORKER-WORKER-SNAPSHOT-TEXT.md: re-issue of M7; go-tree gap rows 1; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
23. OFF-GO-COMPILER-SYNTAX-MAIN.md: re-issue of M7; go-tree gap rows 2; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
24. OFF-GO-COMPILER-SOURCE-AGREE-UNIX.md: re-issue of M7; go-tree gap rows 3; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
25. OFF-GO-STD-TESTING-ALLOCS.md: re-issue of M7; go-tree gap rows 1; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47
26. OFF-GO-STD-HTML-TEMPLATE.md: re-issue of M8; go-tree gap rows 6; oracle tests kept 2 (internal/experimental/irspike:TestTemplateCounts, internal/experimental/irspike:TestIRReadsQualifiedNames); base bd51a4b56048e4c6c5e384191411713e5f3e8f47
27. OFF-GO-STD-JSON-EVENTS-COUNT-LINUX.md: re-issue of M8; go-tree gap rows 1; oracle tests kept 0; base bd51a4b56048e4c6c5e384191411713e5f3e8f47

Units: OFF-GO-STD-EXEC-STD, OFF-GO-COMPILER-SYNTAX-DUMP-FIXLINES, OFF-GO-COMPILER-SYNTAX-HOST-FILESTAT, OFF-GO-COMPILER-FORMAT-FUNCSREWRITE, OFF-GO-STD-RPC-HELD, OFF-GO-STD-TOML-STD-TOML, OFF-GO-STD-PUBSUB-STD-PUBSUB, OFF-GO-COMPILER-SYNTAX-LETS, OFF-GO-STD-HTTP-NATIVEREADS, OFF-GO-COMPILER-FORMAT-WIREKEYS, OFF-GO-STD-UI-TEST-TRACE, OFF-GO-STD-JSONSCHEMA-STD-JSONSCHEMA, OFF-GO-STD-HTTP-NATIVESHTTP, OFF-GO-COMPILER-FORMAT-FACTS-SYNTAX, OFF-GO-STD-JSON-JSON-RAW, OFF-GO-STD-JSON-STD-JSON, OFF-GO-COMPILER-FORMAT-ORPATTERN, OFF-GO-STD-DENSE-STD-DENSE-LOWER, OFF-GO-STD-STRINGS-STD-TEXT2, OFF-GO-STD-PROMPT-STD-PROMPT, OFF-GO-STD-JSONSCHEMA-SCHEMA, OFF-GO-MODULES-ATLAS-KERNEL-WORKER-WORKER-SNAPSHOT-TEXT, OFF-GO-COMPILER-SYNTAX-MAIN, OFF-GO-COMPILER-SOURCE-AGREE-UNIX, OFF-GO-STD-TESTING-ALLOCS, OFF-GO-STD-HTML-TEMPLATE, OFF-GO-STD-JSON-EVENTS-COUNT-LINUX
