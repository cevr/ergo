set -u
cd compiler
../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 3
../bin/ergo-self verify mutants --list ./cmd/ergo 2>&1 | grep -c . 
../bin/ergo-self verify mutants --list ./cmd/ergo 2>&1 | grep -i "extern-bodies\|rows-not\|total" | head
../bin/ergo-self verify mutants --list --skip '^([^c]|c[^m]|cm[^d]|cmd[^-]|cmd-[^e]|cmd-e[^r]|cmd-er[^g]|cmd-erg[^o]|cmd-ergo[^-]|cmd-ergo-[^t]|cmd-ergo-t[^e]|cmd-ergo-te[^s]|cmd-ergo-tes[^t]|cmd-ergo-test[^-])|^(cmd-ergo-test-receipt-says-passed|cmd-ergo-test-receipt-entry-dropped|cmd-ergo-test-filter-ignores-skip|cmd-ergo-test-where-law-not-discovered|cmd-ergo-test-stored-cases-skipped|cmd-ergo-test-second-tier-never-asked|cmd-ergo-test-second-tier-reruns-decided|cmd-ergo-test-emitted-reads-the-interpreter|cmd-ergo-test-tapes-refused)$' ./cmd/ergo 2>&1 | head -5
