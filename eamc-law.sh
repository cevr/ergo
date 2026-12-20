cd compiler || exit 3
cp eval/vm.ergo /tmp/eamc-vm.bak
run() { ../bin/ergo test --fresh -k MethodCallRunsTheErgoFunctionOfItsReceiver ./eval > /tmp/eamc-out 2>&1; e=$?; grep -a -E "^(ok|FAIL) law" /tmp/eamc-out | head -n 1 | cut -c1-300; echo "EXIT $e"; }
echo "== unmutated"; run
sed -i 's/^\tlet lt = borrowedRecord(prog.Types, t)$/\tlet lt = t/' eval/vm.ergo
echo "== eval-receiver-method-by-pointer-name"; grep -c "let lt = t$" eval/vm.ergo; run
cp /tmp/eamc-vm.bak eval/vm.ergo
sed -i 's/^\tif !vmRowNamesType(prog, pkg, base) {$/\tif true {/' eval/vm.ergo
echo "== eval-extern-type-method-not-by-its-row"; grep -c "^.if true {$" eval/vm.ergo; run
cp /tmp/eamc-vm.bak eval/vm.ergo
git -C .. diff --stat
