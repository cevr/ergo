set -u
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 5
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 6
cd compiler
../bin/ergo lint ./check/diag; echo "LINT diag $?"
../bin/ergo lint ./check/modcheck; echo "LINT modcheck $?"
../bin/ergo fmt --check ./check/diag ./check/modcheck ./mutants; echo "FMTCHECK $?"
../bin/ergo test --fresh -j 2 ./check/diag ./check/modcheck 2>&1 | grep -v ': runs: --fresh' | grep -E 'FAIL|fail|^ok law NonEscaping|error' | tail -n 20; echo "TEST(accept1) done"
../bin/ergo-self verify mutants --check-apply ./check/diag ./check/modcheck ./mutants 2>&1 | tail -n 6; echo "CHECKAPPLY $?"
../bin/ergo-self verify mutants --fresh -j 2 -k '^escaping-(own-argument-not-looked-at|local-alias-admitted|alias-through-parens-admitted|law-params-not-read)$' ./check/diag 2>&1 | tail -n 12; echo "FRESH $?"
