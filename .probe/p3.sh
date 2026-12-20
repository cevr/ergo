cd compiler || exit 3
../bin/ergo fmt check/diag/escaping.ergo check/modcheck/diags.ergo mutants/derive.ergo; echo "FMT $?"
../bin/ergo test --fresh -j 2 ./check/diag 2>&1 | tail -n 25; echo "TEST $?"
../bin/ergo build -o ../bin/ergo-self ./cmd/ergo; echo "BUILD $?"
cd ..
sh .probe/run.sh
bin/ergo-self check --want conformance/check/accept/check/fixtures/laws-top 2>&1 | tail -n 5; echo "WANT $?"
