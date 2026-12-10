# Ember batch 22, 2026-12-10T15:16:45Z: FOR THE MAC (6 units; Ember or DeepSeek sized; planner C's first six)

Every unit: base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 (origin wf10/g503-merge), branch ember/<id in lower case>. None depends on another. The three CHECK-BIND units share one ledger and one file on disjoint rows and line ranges (each brief names its range): they run side by side. Start after batch 21's units, largest first.

1. CHECK-BIND-PATTERNS-AND-WALK-LEDGER-ROWS-REANCHOR.md: the 18 Go-only rows of compiler/check/bind in bodies.ergo (lines 847-1300: params, patterns, and declaration/expression walk) are killed by Ergo laws About 75 min.
2. CHECK-BIND-SCOPE-AND-OVERLAY-LEDGER-ROWS-REANCHOR.md: the 17 Go-only rows of compiler/check/bind in bodies.ergo (lines 180-760: scopes, overlay names, imports, and Join) are killed by Ergo laws About 70 min.
3. MODULES-INFRA-LEDGER-ROWS-REANCHOR-OFF-EXAMPLES-KILLERS.md: the 18 rows of modules/infra's ledger whose only killer is examples:modules/infra are killed by modules/infra's own Ergo laws About 65 min.
4. CHECK-BIND-PARENTS-PRINTS-COLLECT-LEDGER-ROWS-REANCHOR.md: the 15 Go-only rows of compiler/check/bind in parents.ergo, prints.ergo, and collect.ergo are killed by Ergo laws About 55 min.
5. MODULES-DOMAIN-LEDGER-ROWS-REANCHOR-OFF-EXAMPLES-KILLERS.md: the 16 rows of modules/domain's ledger whose only killer is examples:modules/domain are killed by modules/domain's own Ergo laws About 55 min.
6. COMPILER-OBS-LEDGER-ROWS-REANCHOR-OFF-GO-KILLERS.md: the 2 Go-only rows of compiler/obs's ledger (Hotspots leaf self-attribution and PprofProto sample value types) are killed by Ergo laws About 30 min.

The Done's first clause uses python3 (a JSON check); if the host has none, say so in the report and run the second clause alone.
