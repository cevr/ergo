set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || echo BUILD-FAIL
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./driver > /tmp/r2-a1.txt 2>&1; echo "apply driver rc $?"; tail -5 /tmp/r2-a1.txt; ../bin/ergo-self verify mutants --check-apply ./check/expr > /tmp/r2-a2.txt 2>&1; echo "apply expr rc $?"; tail -5 /tmp/r2-a2.txt)
bin/ergo-self verify hygiene --root . > /tmp/r2-h.txt 2>&1; echo "hygiene rc $?"; grep -E "compiler/driver|compiler/check/expr|internal/stage0front|std/maps|std/embed|std/codec|builtin-directive-on-a-user" /tmp/r2-h.txt | head -20; tail -8 /tmp/r2-h.txt | cut -c1-300
go run ./scripts/mutants -check-apply ./internal/stage0front > /tmp/r2-g1.txt 2>&1; echo "go apply stage0front rc $?"; tail -5 /tmp/r2-g1.txt
go run ./scripts/mutants -check-apply ./cmd/ergo > /tmp/r2-g2.txt 2>&1; echo "go apply cmd/ergo rc $?"; tail -5 /tmp/r2-g2.txt
