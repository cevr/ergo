cd compiler || exit 3
../bin/ergo fmt check/diag/escaping.ergo; echo "FMT $?"
../bin/ergo test --fresh -j 2 ./check/diag 2>&1 | grep -v ': runs: --fresh' | tail -n 30; echo "TEST $?"
../bin/ergo build -o ../bin/ergo-self ./cmd/ergo; echo "BUILD $?"
cd ..
for d in law_func fn_func nested_lit alias plain_ok own_outer_ok; do echo "== $d"; bin/ergo-self check .probe/$d 2>&1 | head -3 | cut -c1-120; done
bin/ergo-self check --want conformance/check/accept/check/fixtures/laws-top 2>&1 | tail -n 5
