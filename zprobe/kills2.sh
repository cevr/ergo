(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 9
for r in expr-pin-arity-not-checked expr-pin-value-type-not-checked; do python3 zprobe/mut.py compiler/check/expr/testdata/mutants.json $r compiler "../bin/ergo test --fresh -j 2 -k PinIsTypedByItsLaw ./check/expr"; done
python3 zprobe/mut.py compiler/check/rows/testdata/mutants.json rows-law-pin-case-not-walked compiler "../bin/ergo test --fresh -j 2 -k PinCaseRowIsEmpty ./check/rows"
echo "--- out"; (cd compiler && ../bin/ergo test --fresh -j 2 -k PinCaseRowIsEmpty ./check/rows 2>&1 | grep -E '^(ok|FAIL) law')
echo "--- check-apply eval"; (cd compiler && ../bin/ergo-self verify mutants --check-apply ./eval 2>&1 | tail -2)
echo "--- p6 go"; (cd zprobe/p6 && ../../bin/ergo test . 2>&1 | grep -E '^(ok|FAIL|PASS)')
echo "--- p6 self"; (cd zprobe/p6 && ../../bin/ergo-self test . 2>&1 | grep -E '^(ok|FAIL|PASS)')
echo "--- p7 self"; (cd zprobe/p7 && ../../bin/ergo-self test . 2>&1 | grep -v 'ratchet\|not run')
echo "--- p8 go check"; (cd zprobe/p8 && ../../bin/ergo check . 2>&1 | grep -v 'ratchet\|not run' | grep -o '"message":"[^"]*"\|"line":[0-9]*\|check failed' | head; ../../bin/ergo check . >/dev/null 2>&1; echo rc=$?)
git checkout -- compiler/ergo.cases 2>/dev/null; true
