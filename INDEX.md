# Ember briefs, batch 1 (2026-12-09T16:33:42Z), from the Ergo root

One file per unit: <ID>.md, sent unchanged. Branch to push: ember/<id in lower case>. Law = my run on Linux unless a line says macOS.

| unit | base | kind | file overlaps inside this batch | note |
|---|---|---|---|---|
| ATLAS-KERNEL-CELL-SHOWS-EVERY-RETURNED-VALUE | 21e8f02b18d6 (origin wf10/atlas-kernel-one-live-vm-fixture) | small | none | needs the prebuilt LUAU_SRC |
| W-FLEET-SUPERVISE-MONITOR-MODEL | 838e044cd658 (origin/main) | planned for OPUS | none |  |
| STD-CLOSE-IS-A-RELEASE-OR-ANOTHER-NAME | 838e044cd658 (origin/main) | planned for OPUS, a bump (std or compiler input: it regenerates derived files) | none |  |
| CHECK-SUMMARY-INTERFACE-HASH-AND-CODEC | 838e044cd658 (origin/main) | planned for OPUS, a bump (std or compiler input: it regenerates derived files) | none |  |
| WORK-ERGO-STRUCTURAL-MERGE | 838e044cd658 (origin/main) | planned for OPUS, a bump (std or compiler input: it regenerates derived files) | CODE-SEMANTIC-DIFF: internal/linked; STD-JSON-SIMD-SKIP: internal/linked; STD-ED25519-PURE: internal/linked |  |
| CODE-SEMANTIC-DIFF | 838e044cd658 (origin/main) | planned for DEEPSEEK, a bump (std or compiler input: it regenerates derived files) | WORK-ERGO-STRUCTURAL-MERGE: internal/linked; STD-JSON-SIMD-SKIP: internal/stage0front/stdsnap/std.snap internal/stage0front/stdsnap_gen.go internal/linked; STD-ED25519-PURE: internal/stage0front/stdsnap/std.snap internal/stage0front/stdsnap_gen.go internal/linked |  |
| STD-JSON-SIMD-SKIP | 838e044cd658 (origin/main) | planned for DEEPSEEK, a bump (std or compiler input: it regenerates derived files) | WORK-ERGO-STRUCTURAL-MERGE: internal/linked; CODE-SEMANTIC-DIFF: internal/stage0front/stdsnap/std.snap internal/stage0front/stdsnap_gen.go internal/linked; STD-ED25519-PURE: internal/stage0front/stdsnap/std.snap internal/stage0front/stdsnap_gen.go internal/linked |  |
| STD-ED25519-PURE | 838e044cd658 (origin/main) | planned for DEEPSEEK, a bump (std or compiler input: it regenerates derived files) | WORK-ERGO-STRUCTURAL-MERGE: internal/linked; CODE-SEMANTIC-DIFF: internal/stage0front/stdsnap/std.snap internal/stage0front/stdsnap_gen.go internal/linked; STD-JSON-SIMD-SKIP: internal/stage0front/stdsnap/std.snap internal/stage0front/stdsnap_gen.go internal/linked |  |

Overlaps on internal/linked and internal/stage0front/stdsnap* are DERIVED files (each bump unit regenerates them): those units may run at the same time; I make the derived files again when I merge. Every other overlap would be a real one: there is none in this batch.
