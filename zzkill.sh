set -u
R=$PWD
cd $R/compiler
B=$(mktemp -d)
cp eval/builtins.ergo eval/compile_expr.ergo $B/
perl -0pi -e 's/\t\tfor j in 0\.\.m \{\n\t\t\telems = elems\.Append\(ReadSliceElem\(prog\.Arena, ys, uint32\(j\)\)\)\n\t\t\}\n/\t\telems = elems.Append(ys)\n/' eval/builtins.ergo
grep -c "elems = elems.Append(ys)" eval/builtins.ergo
echo "== A mutant in"; ../bin/ergo test --fresh --run SlicesNativesAgreeWithGo ./eval 2>&1 | grep -a "law SlicesNatives" | cut -c1-400; echo "exit-ish done"
cp $B/builtins.ergo eval/builtins.ergo
perl -0pi -e 's/(\t\tcompileExprNodeBody\(prog, ctx, fb, id, wantType, false\)\n)\t\tEmitOp\(prog, OpIntoCell, uint8\(0\), uint32\(0\), uint32\(0\), uint32\(0\), fb\.File, id\)\n/$1/' eval/compile_expr.ergo
grep -c "OpIntoCell" eval/compile_expr.ergo
echo "== B mutant in"; ../bin/ergo test --fresh --run ConvertedValueSharesItsCell ./eval 2>&1 | grep -a "law ConvertedValue" | cut -c1-600
cp $B/compile_expr.ergo eval/compile_expr.ergo
echo "== out"; ../bin/ergo test --fresh -k "SlicesNativesAgreeWithGo|ConvertedValueSharesItsCell" ./eval 2>&1 | grep -a "^ok\|FAIL" | cut -c1-300
git status --short
