python3 --version || exit 7
for r in eval-pins-not-run-before-the-drawn-cases eval-pins-dropped-when-the-plan-is-listed; do python3 zprobe/mut.py compiler/eval/testdata/mutants.json $r compiler "../bin/ergo test --fresh -j 2 -k PinsRunFirst ./eval"; done
python3 zprobe/mut.py compiler/eval/testdata/mutants.json eval-paste-line-prints-display-text compiler "../bin/ergo test --fresh -j 2 -k PastedLinePinsTheCase ./eval"
for r in bind-law-pins-not-walked bind-law-pins-walked-inside-the-parameter-scope; do python3 zprobe/mut.py compiler/check/bind/testdata/mutants.json $r compiler "../bin/ergo test --fresh -j 2 -k PinIsTypedByItsLaw ./check/expr"; done
echo "--- mutant out"; cd compiler && ../bin/ergo test --fresh -j 2 -k 'PinsRunFirst|PastedLinePinsTheCase' ./eval 2>&1 | grep -E '^(ok|FAIL) law'; ../bin/ergo test --fresh -j 2 -k PinIsTypedByItsLaw ./check/expr 2>&1 | grep -E '^(ok|FAIL) law'
cd .. && git checkout -- compiler/ergo.cases 2>/dev/null; git status --short compiler | head
