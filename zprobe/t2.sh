cd compiler && ../bin/ergo fmt ./eval ./check/expr ./check/rows ./check/bind ./check/diag 2>&1 | grep -v 'formatted'
for p in ./eval ./check/expr ./check/rows ./check/bind ./check/diag; do ../bin/ergo check $p > /tmp/c.out 2>&1 || { echo "check $p failed"; grep -o '"message":"[^"]*"\|"file":"[^"]*","message":"[^"]*"[^}]*}[^}]*"line":[0-9]*' /tmp/c.out | head -5; }; done
../bin/ergo test --fresh -j 2 -k 'LawClausesAreRefusedUntilChecked' ./check/diag 2>&1 | grep -E '^(ok|FAIL) law' | cut -c1-300
../bin/ergo test --fresh -j 2 -k 'PinIsTypedByItsLaw' ./check/expr 2>&1 | grep -E '^(ok|FAIL) law' | cut -c1-300
../bin/ergo test --fresh -j 2 -k 'PinCaseRowIsEmpty' ./check/rows 2>&1 | grep -E '^(ok|FAIL) law' | cut -c1-300
cd .. && for r in diag-member-law-pin-admitted diag-top-level-law-pin-refused-as-a-member-laws; do python3 zprobe/mut.py compiler/check/diag/testdata/mutants.json $r compiler "../bin/ergo test --fresh -j 2 -k LawClausesAreRefusedUntilChecked ./check/diag"; done
python3 zprobe/mut.py compiler/check/expr/testdata/mutants.json expr-pin-value-type-not-checked compiler "../bin/ergo test --fresh -j 2 -k PinIsTypedByItsLaw ./check/expr"
git checkout -- compiler/ergo.cases 2>/dev/null; true
