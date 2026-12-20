(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 6
cd compiler
../bin/ergo-self verify mutants --check-apply ./check/diag 2>&1 | tail -n 2
../bin/ergo-self verify mutants --fresh -j 2 -k '^escaping-(local-alias-admitted|law-params-not-read)$' ./check/diag 2>&1 | tail -n 8; echo "FRESH $?"
