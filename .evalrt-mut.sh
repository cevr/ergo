cd compiler || exit 3
perl -0pi -e 's/\t\t\t\t\tif syntax\.KindOf\(p\.Tree, s\.Value\) == syntax\.KInterfaceType && vmDeclaresMethods/\t\t\t\t\tif false && syntax.KindOf(p.Tree, s.Value) == syntax.KInterfaceType && vmDeclaresMethods/' eval/vm.ergo
grep -c "if false && syntax.KindOf" eval/vm.ergo
../bin/ergo test --fresh ./eval --law ARuntimeOnlyValueWithNoModelIsAnOwnGap 2>&1 | tail -4; echo "MUTANT-IN exit $?"
git checkout -q -- eval/vm.ergo
../bin/ergo test --fresh ./eval --law ARuntimeOnlyValueWithNoModelIsAnOwnGap 2>&1 | tail -2; echo "MUTANT-OUT done"
cd .. && systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -- nice -n 19 go run ./scripts/mutants -fresh -workers 2 -run '^eval-runtime-only-method-is-unknown$' compiler/eval 2>&1 | tail -6
