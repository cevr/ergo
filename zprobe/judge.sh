(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 9
cd compiler
for p in ./eval ./check/expr ./check/diag ./check/bind ./check/rows; do echo "== check-apply $p"; ../bin/ergo-self verify mutants --check-apply $p 2>&1 | tail -2; done
for r in expr-pin-arity-not-checked expr-pin-value-type-not-checked; do echo "== $r"; ../bin/ergo-self verify mutants --fresh -k $r ./check/expr 2>&1 | tail -3; done
echo "== rows"; ../bin/ergo-self verify mutants --fresh -k rows-law-pin-case-not-walked ./check/rows 2>&1 | tail -3
cd .. && git checkout -- compiler/ergo.cases 2>/dev/null; true
