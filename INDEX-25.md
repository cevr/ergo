# Ember batch 25, 2026-12-10T15:32:02Z: FOR THE MAC (47 units; planner C: ledger rows re-anchored off Go and examples killers, the large ledgers cut by declaration)

Every unit: base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 (origin wf10/g503-merge), branch ember/<id in lower case>. None depends on another; units of one ledger change disjoint rows and run side by side (each brief names its siblings). This is the standing backlog: start them as lanes free, after batches 23 and 24, in this order (largest first).

1. CHECK-ROWS-STALE-AND-AUX-LEDGER-ROWS-REANCHOR.md: the 17 rows of compiler/check/rows in blocks, infallible, machine_entries, rowparams (including the 5 stale check-apply rows) re-anchor on Ergo laws About 80 min.
2. CHECK-ROWS-PASS-BODY-AND-WALK-LEDGER-ROWS-REANCHOR.md: the 19 Go-only rows of compiler/check/rows in rows.ergo:266-900 (rowsPass, checkBody, errorValue, walk) are killed by Ergo laws About 75 min.
3. CHECK-TYPES-RECORDS-PORT-LOAD-AND-DUMP-LEDGER-ROWS-REANCHOR.md: the 17 Go-only rows of compiler/check/types in records, port, roles, resolve:28-390, load, and typedump/exprdump are killed by Ergo laws About 75 min.
4. CHECK-TYPES-RESOLVE-SIGNATURES-AND-TEXT-LEDGER-ROWS-REANCHOR.md: the 20 Go-only rows of compiler/check/types in resolve.ergo:1373-1885 (Resolve, paramType, signature, Text, rowText) are killed by Ergo laws About 75 min.
5. CHECK-DIAG-FLOW-TRACKING-AND-MOVES-LEDGER-ROWS-REANCHOR.md: the 21 Go-only rows of compiler/check/diag in flow.ergo:385-1050 (ownership join, release, close, move, stmt, patternClauses) are killed by Ergo laws About 75 min.
6. CHECK-DIAG-FLOW-LOOPS-TAKES-AND-CATCH-LEDGER-ROWS-REANCHOR.md: the 18 Go-only rows of compiler/check/diag in flow.ergo:1120-2500 (loops, field takes, catch, conversions, providers, heldCheck) are killed by Ergo laws About 75 min.
7. CHECK-EXPR-ASSIGN-TYPES-CONVS-AND-OPS-LEDGER-ROWS-REANCHOR.md: the 18 Go-only rows of compiler/check/expr in assign.ergo:190-3500 (type identity, union variants, conversions, overflow, binary ops) are killed by Ergo laws About 75 min.
8. CHECK-EXPR-ASSIGN-CONSTRAINTS-AND-TYPE-MODES-LEDGER-ROWS-REANCHOR.md: the 19 Go-only rows of compiler/check/expr in assign.ergo:3580-5050 (call constraints, iterables, multi-let, walkTypeAstMode) are killed by Ergo laws About 75 min.
9. CHECK-EXPR-CALL-DISPATCH-AND-BLOCKS-LEDGER-ROWS-REANCHOR.md: the 20 Go-only rows of compiler/check/expr in call.ergo:50-700 (call typing, trailingCall, blockResult) are killed by Ergo laws About 75 min.
10. CHECK-EXPR-TYPER-INDEX-IDENT-AND-VALUES-LEDGER-ROWS-REANCHOR.md: the 18 Go-only rows of compiler/check/expr in typer.ergo:2400-2755 (index, operandPair, ident) and values.ergo (branch/option joins) are killed by Ergo laws About 75 min.
11. CHECK-EXPR-MATCH-AND-CONTROL-LEDGER-ROWS-REANCHOR.md: the 20 Go-only rows of compiler/check/expr in match_checks.ergo (totality, control flow, patterns, catch) are killed by Ergo laws About 75 min.
12. MODULES-WEB-LEDGER-ROWS-REANCHOR-OFF-EXAMPLES-KILLERS.md: the 26 examples-only rows of modules/web's ledger (in app, asset, route, table, static, and webtest) are killed by modules/web's own Ergo laws About 75 min.
13. MODULES-TN1-CORE-AND-TS-RECORD-LEDGER-ROWS-REANCHOR.md: the 25 examples-only rows of modules/tn1 in net.ergo, run.ergo, words.ergo, and ts/record.ergo are killed by modules/tn1's Ergo laws About 75 min.
14. MODULES-TN1-TS-SCAN-GRAPH-NOCOMMENTS-LEDGER-ROWS-REANCHOR.md: the 24 examples-only rows of modules/tn1/ts in chunks, graph, nocomments, nodes, and scan are killed by modules/tn1/ts's Ergo laws About 75 min.
15. CHECK-ROWS-CLAUSE-CONTEXT-WITHFACTS-LEDGER-ROWS-REANCHOR.md: the 16 Go-only rows of compiler/check/rows in clause, context_builds, context_charge, and withfacts are killed by Ergo laws About 70 min.
16. SYNTAX-PARSE-DECL-LEDGER-ROWS-REANCHOR.md: the 18 Go-only rows of compiler/syntax in parse_decl.ergo are killed by Ergo laws About 70 min.
17. CHECK-TYPES-KINDS-GRAPH-ELIDE-JOIN-LEDGER-ROWS-REANCHOR.md: the 21 Go-only rows of compiler/check/types in kinds.ergo:49-440, elide.ergo, and join.ergo are killed by Ergo laws About 70 min.
18. CHECK-TYPES-SOLVE-KINDS-AND-CLAIMS-LEDGER-ROWS-REANCHOR.md: the 15 Go-only rows of compiler/check/types in kinds.ergo:443-860 and function_claims.ergo are killed by Ergo laws About 70 min.
19. CHECK-TYPES-RESOLVE-HEADS-AND-UNIONS-LEDGER-ROWS-REANCHOR.md: the 16 Go-only rows of compiler/check/types in resolve.ergo:445-1370 (headOf, instance, rowElems, members, UnionsOf) are killed by Ergo laws About 70 min.
20. CHECK-DIAG-OWN-MARKS-AND-RESOURCES-LEDGER-ROWS-REANCHOR.md: the 17 Go-only rows of compiler/check/diag in own.ergo (OwnMarks, holds, resourcesWith, typeMarks, mapKey, synHolds) are killed by Ergo laws About 70 min.
21. CHECK-DIAG-OVERLAP-AND-PATTERNS-LEDGER-ROWS-REANCHOR.md: the 17 Go-only rows of compiler/check/diag in overlap, alternatives, unions, and overloaded are killed by Ergo laws About 70 min.
22. CHECK-DIAG-REFINEMENTS-LITERALS-AND-KINDS-LEDGER-ROWS-REANCHOR.md: the 18 Go-only rows of compiler/check/diag in refine_uses, literals, param_kinds, and error_methods are killed by Ergo laws About 70 min.
23. CHECK-DIAG-SCOPES-NAMES-AND-DISCARD-LEDGER-ROWS-REANCHOR.md: the 18 Go-only rows of compiler/check/diag in discard, reassigned, same_names, shadow, unused, package_lets, and recursive are killed by Ergo laws About 70 min.
24. CHECK-EXPR-CALL-GENERICS-AND-ARGS-LEDGER-ROWS-REANCHOR.md: the 14 Go-only rows of compiler/check/expr in call.ergo:960-1750 (lenCall, callMethodFn, generic inference, argMismatch) are killed by Ergo laws About 70 min.
25. CHECK-EXPR-CALL-COMPOSITES-AND-SELECTORS-LEDGER-ROWS-REANCHOR.md: the 17 Go-only rows of compiler/check/expr in call.ergo:2020-2580 (composite literals, field types, selectors, unset fields) are killed by Ergo laws About 70 min.
26. CHECK-EXPR-TYPER-INIT-PATTERNS-AND-FUNCLIT-LEDGER-ROWS-REANCHOR.md: the 16 Go-only rows of compiler/check/expr in typer.ergo:315-1150 (checkAll, recordPattern, funcLit) are killed by Ergo laws About 70 min.
27. CHECK-EXPR-TYPER-CONSTS-AND-EXPRTYPE-LEDGER-ROWS-REANCHOR.md: the 16 Go-only rows of compiler/check/expr in typer.ergo:1960-2300 (constType, misfits, exprType) are killed by Ergo laws About 70 min.
28. CHECK-EXPR-METHODS-CONVS-AND-LITERALS-LEDGER-ROWS-REANCHOR.md: the 18 Go-only rows of compiler/check/expr in methods.ergo, convs.ergo, and literals.ergo are killed by Ergo laws About 70 min.
29. CHECK-EXPR-WIRE-AND-REACHED-HELPERS-LEDGER-ROWS-REANCHOR.md: the 14 Go-only rows of compiler/check/expr in wire.ergo, wire_reason.ergo, and reached infer/load/store/types helpers are killed by Ergo laws About 70 min.
30. MODULES-AWS-LEDGER-ROWS-REANCHOR-OFF-EXAMPLES-KILLERS.md: the 21 examples-only rows of modules/aws's ledger are killed by modules/aws's own Ergo laws About 70 min.
31. MODULES-FLUID-A11Y-PAGE-PART-TOKEN-LEDGER-ROWS-REANCHOR.md: the 19 examples-only rows of modules/fluid in a11y, page.ergo, part, and token are killed by modules/fluid's Ergo laws About 70 min.
32. MODULES-FLUID-GUI-LOOK-MOTION-LEDGER-ROWS-REANCHOR.md: the 20 examples-only rows of modules/fluid in gui, look, and motion are killed by modules/fluid's Ergo laws About 70 min.
33. CHECK-ROWS-CALL-CATCH-AND-CHARGE-LEDGER-ROWS-REANCHOR.md: the 14 Go-only rows of compiler/check/rows in rows.ergo:975-1400 (tryCatch, call, withBlock, charge, escape) are killed by Ergo laws About 65 min.
34. SYNTAX-SCAN-AND-TOKEN-LEDGER-ROWS-REANCHOR.md: the 17 Go-only rows of compiler/syntax in scan.ergo and token.ergo are killed by Ergo laws About 65 min.
35. SYNTAX-PARSE-EXPR-ROOT-AND-FORMAT-LEDGER-ROWS-REANCHOR.md: the 14 Go-only rows of compiler/syntax in parse_expr.ergo, parse.ergo, and compiler/format/nodes.ergo are killed by Ergo laws About 65 min.
36. CHECK-DIAG-CONTEXTS-AND-CYCLES-LEDGER-ROWS-REANCHOR.md: the 15 Go-only rows of compiler/check/diag in contexts.ergo, context_cycles.ergo, and context_uses.ergo are killed by Ergo laws About 65 min.
37. CHECK-DIAG-CAPTURES-LENDS-AND-ESCAPING-LEDGER-ROWS-REANCHOR.md: the 14 Go-only rows of compiler/check/diag in captures.ergo, lends.ergo, and escaping.ergo are killed by Ergo laws About 65 min.
38. CHECK-DIAG-ENTRY-MEMBERS-EXTERN-AND-TESTS-LEDGER-ROWS-REANCHOR.md: the 16 Go-only rows of compiler/check/diag in entry, members, imported, extern_values, harness, test_only, and tests are killed by Ergo laws About 65 min.
39. CHECK-EXPR-PKG-LOAD-AND-DEPS-LEDGER-ROWS-REANCHOR.md: the 16 Go-only rows of compiler/check/expr in pkg.ergo and deps.ergo are killed by Ergo laws About 65 min.
40. CHECK-EXPR-RULES-CLAIMS-AND-TEXTFORM-LEDGER-ROWS-REANCHOR.md: the 15 Go-only rows of compiler/check/expr in rules.ergo, claim_lookup.ergo, and text_form.ergo are killed by Ergo laws About 65 min.
41. MODULES-FLUID-WEB-LEDGER-ROWS-REANCHOR.md: the 14 examples-only rows of modules/fluid/web (atom, module, node, page, ts) are killed by modules/fluid/web's Ergo laws About 60 min.
42. NB2-EMIT-ECTX-NO-COPY-LEDGER-ROWS-REANCHOR.md: the 2 Go-only rows of compiler/nb2/emit (ectx-emitbin-by-value and ectx-reghome-type-bound) are killed by an Ergo law in compiler/nb2/emit About 55 min.
43. SYNTAX-PARSE-TYPE-AND-COLUMNS-LEDGER-ROWS-REANCHOR.md: the 12 Go-only rows of compiler/syntax in parse_type.ergo and columns.ergo are killed by Ergo laws About 55 min.
44. MODULES-CLIENTGEN-LEDGER-ROWS-REANCHOR-OFF-EXAMPLES-KILLERS.md: the 14 examples-only rows of modules/clientgen's ledger are killed by modules/clientgen's own Ergo laws and tests About 55 min.
45. NB2-FROMCHECK-TYPEDOF-NO-COPY-LEDGER-ROW-REANCHOR.md: compiler/nb2/fromcheck's 1 Go-only row (fromcheck-fb-reads-copy-its-typing) is killed by an Ergo law in compiler/nb2/fromcheck About 50 min.
46. MODULES-INFRA-LOCAL-LEDGER-ROWS-REANCHOR-OFF-EXAMPLES-KILLERS.md: the 8 examples-only rows of modules/infra-local's ledger are killed by modules/infra-local's own Ergo laws About 45 min.
47. MODULES-OBJSTORE-LEDGER-ROWS-REANCHOR-OFF-EXAMPLES-KILLERS.md: the 6 examples-only rows of modules/objstore's ledger are killed by modules/objstore's own Ergo laws About 45 min.

The Done's first clause uses python3 (a JSON check); if the host has none, say so in the report and run the second clause alone.
