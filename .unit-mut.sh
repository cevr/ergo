set -u
cd compiler
cp eval/value.ergo /tmp/value.bak; cp eval/vm.ergo /tmp/vm.bak
printf '\t' > /tmp/tab; T=$(cat /tmp/tab)
sed -i "s/^${T}if h.Off+h.Len == b.Len \&\& b.Len < b.Cap {/${T}if b.Refs <= uint32(1) \&\& h.Off+h.Len == b.Len \&\& b.Len < b.Cap {/" eval/value.ergo
grep -c "b.Refs <= uint32(1) && h.Off" eval/value.ergo
echo "MUT1 IN"; ../bin/ergo test --fresh -k AnExternAppendOfAnUnsharedSliceAppendsInPlace ./eval 2>&1 | grep -E "law |PASS|FAIL" | cut -c1-400
cp /tmp/value.bak eval/value.ergo
sed -i "s/^${T}${T}if now > vm.ArenaMark {/${T}${T}if false {/" eval/vm.ergo
grep -c "if false {" eval/vm.ergo
echo "MUT2 IN"; ../bin/ergo test --fresh -k ARunPastItsByteBudgetEndsIncomplete ./eval 2>&1 | grep -E "law |PASS|FAIL" | cut -c1-400
cp /tmp/vm.bak eval/vm.ergo
../bin/ergo fmt --check ./eval; echo FMT $?
echo "OUT"; ../bin/ergo test --fresh -k AnExternAppendOfAnUnsharedSliceAppendsInPlace ./eval 2>&1 | grep -E "law |PASS|FAIL"; ../bin/ergo test --fresh -k ARunPastItsByteBudgetEndsIncomplete ./eval 2>&1 | grep -E "law |PASS|FAIL"
cd ..
for r in eval-append-copies-a-shared-slice eval-arena-growth-is-not-charged; do go run ./scripts/mutants -fresh -workers 2 -run "^$r\$" compiler/eval 2>&1 | tail -3; done
