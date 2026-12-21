set -u
cd compiler || exit 3
f=eval/compile_expr.ergo
v=eval/vm.ergo
cp $f /tmp/gv-ce.orig
cp $v /tmp/gv-vm.orig
judge() {
  ../bin/ergo test --fresh -k 'AGenericFunctionCalledThroughAValueBuildsWhatItsDirectCallBuilds$' ./eval > /tmp/gv-log 2>&1
  echo "MUTANT $1 exit $?: $(grep -a -E '^(ok|FAIL|REFUSED)' /tmp/gv-log | head -n 1 | cut -c1-260)"
  cp /tmp/gv-ce.orig $f
  cp /tmp/gv-vm.orig $v
}
sed -i 's/let targs = if recorded.Len() == 0 && isTypeSyntaxArgList(\*prog, \*ctx, \*fb, ie.Indices) {/let targs = if false {/' $f
grep -c 'let targs = if false {' $f
judge eval-indexed-fn-value-drops-written-type-args
sed -i 's/let targs = compileExprValueTypeArgs(prog, \*ctx, \*fb, id, fnIdx, wantType)/let targs = LookupInstTypeArgs(*ctx, fb.File, id)/' $f
grep -c 'let targs = LookupInstTypeArgs(\*ctx, fb.File, id)' $f
judge eval-local-fn-value-drops-wanted-type-args
sed -i '/let fromChecked = compileExprWantedTypeArgs(\*prog, fnIdx, checkedT)/d' $f
sed -i 's/let targs = if fromChecked.Len() > 0 { fromChecked } else { compileExprWantedTypeArgs(\*prog, fnIdx, wantType) }/let targs = []uint32{}/' $f
grep -c 'let targs = \[\]uint32{}' $f
judge eval-imported-fn-value-drops-wanted-type-args
sed -i 's/^\tif cl.TypeArgCount > uint32(0) {/\tif false {/' $v
grep -c '^.if false {' $v
judge eval-closure-call-takes-callers-type-args
../bin/ergo test --fresh -k 'AGenericFunctionCalledThroughAValueBuildsWhatItsDirectCallBuilds$' ./eval 2>&1 | grep -a -E '^(ok|FAIL)' | head -n 1
