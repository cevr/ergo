# Ember batch exe-4 (for the exe box): 6 linux-light units, on main 540

Base for all: 85ac003ed5747b4a4660c208db6563ebdb6ea482 (origin main 540, landed 2026-12-14T19:05Z). Heads come back as origin ember/<id lowercased>. The exe box takes two lanes at load1 <= 20; the rest are its backlog, in this order.

Cut by planners W1214F, W1214G and W1214E; each Done screened by the hel root at main 540 (red for its named cause). None depends on a head that is not on main. Two share compiler/cmd/ergo/testdata/mutants.json or compiler/check/expr/testdata/mutants.json with units running elsewhere: own rows only, new rows at the end; the root merges the ledgers at intake.

- SELFHOST-DEV-WATCHES-AND-RERUNS-P1: compiler/cmd/ergo/dev_cmd.ergo implements RunDev (`ergo dev [DIR] [--idle DURATION]` socket/lock daemon and request lifecycle) (80 min)
- GOFREE-ROWS-SCRIPT-RUNS-EVERY-COMMAND-UNDER-ENV-I-P1: scripts/gofree gets install.sh, rows.sh (`env -i` coreutils-only runner + --self-test + --coverage), and not-commands.txt (65 min)
- SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT-P1: scripts/build-ergo.sh builds staged bin/ergo and bin/ergo-self (preserving mtime when bytes match) with --self-test and mutant row (50 min)
- AGREE-AUTHORED-PROGRAMS-RECORD-THEIR-OBSERVATION-P2: scripts/agreejudge admits tier `record` (`agree` | `disagree`), prints `record agree A disagree D of N`, and fails on disagree (45 min)
- STD-PRELUDE-SLEEP-HAS-A-C-ROW-P2: compiler/nb2/testdata/hostsleep.ergo and agree-programs.txt exercise LiveScheduler.Sleep (0, negative, 1ms, and stopped 1h) (35 min)
- OFF-GO-COMPILER-CHECK-EXPR-CALL-TYPES-ROWS-P3: record-positional-values-unsure and expr-derived-provider-operation-field-own-func-arg in call.ergo move off TestCompilerExprAgreesWithChecker (60 min)
