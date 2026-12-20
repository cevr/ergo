(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 9
python3 zprobe/mut.py compiler/check/expr/testdata/mutants.json expr-pin-value-type-not-checked compiler "../bin/ergo test --fresh -j 2 -k PinIsTypedByItsLaw ./check/expr"
echo "--- p7 self"; (cd zprobe/p7 && ../../bin/ergo-self test . 2>&1 | grep -v 'ratchet\|not run')
git checkout -- compiler/ergo.cases 2>/dev/null; true
