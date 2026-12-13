# Ember batch 46 (for the Mac): 13 Mac-sized units from roadmap planners I, J and K, on main 518

Base for all: e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 (origin main 518, landed 2026-12-13T03:39Z). Heads come back as origin ember/<id lowercased>; the hel root's intake merges each into the rolling tree. A head that is not ready goes to ember-wip/*.

Owner, 2026-12-13 (verbatim): "let's keep swarming. as many hydrogen, as many deep seek, as many ember agents as we can put so that we can move as fast as possible". Every Ember lane holds a unit; take them in this order.

- NATIVERT-SYS-LAYER-HAS-A-DARWIN-ARM: The runtime's system layer compiles for macOS: its calls go through libSystem and the thread block through a thread-local the loader provides (115 min; R3 Mach-O chain (MAC), from LC (LC-NB2-EMIT-ARM64-AND-DARWIN)
- HYGIENE-EVERY-TRACKED-GO-FILE-HAS-A-REASON-ROW: ergo verify hygiene holds every tracked .go file to a row of go-left.txt (glob, role, the unit that retires it); a new .go file in a frozen folder fails (110 min; R5 census instrument: 4,280 tracked .go files at the base an)
- MUTANTS-ERGO-CHECK-APPLY-NAMES-ROWS-THAT-DO-NOT-APPLY: ergo verify mutants --check-apply prints each ledger row whose edit does not apply once and exits 1, judging nothing (90 min; R4 tool twin (mutants 1 of 6): every unit's accept line is `)
- OFF-GO-COMPILER-FORMAT-ROUNDTRIP-ROWS: 10 row(s) of compiler/format are killed by Ergo laws or tests of the package; the Go tests lose those rows (100 min; R4 Go killers outside std (compiler): 10 ledger row(s) of co)
- OFF-GO-COMPILER-SYNTAX-CHECKER-AND-WANT-ROWS: 8 row(s) of compiler/syntax are killed by Ergo laws or tests of the package; the Go tests lose those rows (110 min; R4 Go killers outside std (compiler): 8 ledger row(s) of com)
- OFF-GO-EXAMPLES-TOMLPARSE-CONTROL-ROWS: 5 row(s) of examples/tomlparse/toml are killed by Ergo laws or tests of the package; cmd/ergo/tomlparse_test.go is deleted (100 min; R4 Go killers outside std (examples): 5 ledger row(s) of exa)
- OFF-GO-EXAMPLES-STATION-STATS-CONTROL-ROWS: 4 row(s) of examples/station-stats/weather are killed by Ergo laws or tests of the package; cmd/ergo/stationstats_test.go is deleted (100 min; R4 Go killers outside std (examples): 4 ledger row(s) of exa)
- OFF-GO-EXAMPLES-LZPACK-CONTROL-ROWS: 3 row(s) of examples/lzpack/lz are killed by Ergo laws or tests of the package; cmd/ergo/lzpack_test.go is deleted (100 min; R4 Go killers outside std (examples): 3 ledger row(s) of exa)
- OFF-GO-EXAMPLES-TWIG-CONTROL-ROWS: 4 row(s) of examples/twig/eval, examples/twig/syntax are killed by Ergo laws or tests of the package; cmd/ergo/twig_test.go is deleted (100 min; R4 Go killers outside std (examples): 4 ledger row(s) of exa)
- STD-STRCONV-POW10-TABLE-IS-HELD-BY-A-LAW-NOT-A-GO-TOOL: std/strconv's power-of-ten table is held by a law that recomputes drawn entries with exact integers; scripts/floattables is deleted (80 min; R4 generated data (std/strconv): pow10.ergo (the 128-bit man)
- STD-UNICODE-TABLES-ARE-WRITTEN-FROM-UCD-WITHOUT-GO: std's Unicode tables are written from the Unicode Character Database files by an Ergo program run as a gen line; std/unicode_tables_test.go is deleted (110 min; R4 generated data (std/utf8, strings, strconv): the Unicode )
- MODULES-IMAGE-ORACLE-HOLDS-RECORDED-IMAGES-NOT-GO: modules/image's reference is a set of authored images with recorded pixels; the Go-backed provider GoImage and modules/image/goimage are deleted (100 min; R4 Go interop outside std (modules/image): the module's seco)
- EXAMPLES-ADMIT-HAS-AN-ERGO-SEMAPHORE: examples/admit's Gate is an Ergo machine with laws; the example imports no Go package and carries no ergo.bind or Go testdata (90 min; R4 Go interop outside std (examples/admit): the admission ga)
