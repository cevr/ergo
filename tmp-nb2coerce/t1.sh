cd compiler || exit 3
../bin/ergo fmt ./nb2/fromcheck || exit 4
../bin/ergo lint ./nb2/fromcheck; echo LINT $?
../bin/ergo test --fresh -j 2 ./nb2/fromcheck --law ACatchArmReturnsAFailureNoRowLists 2>&1 | tail -n 15; echo HEADRUN
F=nb2/fromcheck/expr.ergo
sed -i 's/if fb.open \&\& ht.Kind == mir.KRecord/if false \&\& fb.open \&\& ht.Kind == mir.KRecord/' $F
grep -c "if false && fb.open" $F
../bin/ergo test --fresh -j 2 ./nb2/fromcheck --law ACatchArmReturnsAFailureNoRowLists 2>&1 | tail -n 8; echo BASERUN
sed -i 's/if false \&\& fb.open/if fb.open/' $F
git status --short
