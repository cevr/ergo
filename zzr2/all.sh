set -u
echo "== unmutated laws"
cd compiler
for n in MutMethodCallBorrowsItsReceiver ReceiverCallPicksTheFunctionOfItsType BuilderOfAnotherPackageRunsItsOwn StdStringsBuilderIsNativeOnlyOutsideIt PatternOverAGenericCompositeMatchesItsInstance GenericUnionVariantSharesTheVariantInstance; do ../bin/ergo test --fresh -k "(^|[.])$n\$" ./eval 2>&1 | grep "^ok \|^FAIL" | cut -c1-200; done
git checkout -- ergo.cases
cd ..
echo "== kills"
python3 zzr2/kills.py eval-receiver-call-mut-receiver-passes-a-copy eval-mut-parameter-not-marked eval-receiver-call-mut-receiver-binds-by-name-alone eval-method-val-ufcs-name eval-method-val-defined-pkg-name eval-method-form-of-a-native-emits-a-plain-call eval-pattern-generic-composite-fresh-copy eval-funclit-targs-run-is-zero eval-union-variant-takes-the-unions-arguments
echo "== extra: MutMethodCallBorrowsItsReceiver under eval-receiver-call-mut-receiver-passes-a-copy"
cp compiler/eval/compile_expr.ergo /tmp/opencode-ce.bak
sed -i 's/if borrows \&\& nativesRandReceiverNamed(\*prog, recvT) == recvT {/if false {/' compiler/eval/compile_expr.ergo; grep -c "			if false {" compiler/eval/compile_expr.ergo
(cd compiler && ../bin/ergo test --fresh -k "(^|[.])MutMethodCallBorrowsItsReceiver\$" ./eval 2>&1 | grep "^ok \|^FAIL" | cut -c1-200)
cp /tmp/opencode-ce.bak compiler/eval/compile_expr.ergo; git checkout -- compiler/ergo.cases
echo "== done"; sh zzr2/done.cmd; echo "done exit $?"; git checkout -- compiler/ergo.cases
echo "== accept1"; sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval && ../bin/ergo test --fresh -j 2 ./eval' > /tmp/opencode-a1.log 2>&1; e=$?; grep "^FAIL\|^PASS\|tests failed" /tmp/opencode-a1.log | head; tail -2 /tmp/opencode-a1.log; echo "accept1 exit $e"
echo "== accept2"; (cd compiler && ../bin/ergo-self verify mutants --check-apply ./eval 2>&1 | tail -2); echo "== hygiene"; bin/ergo-self verify hygiene --root . > /tmp/opencode-h.log 2>&1; echo "hygiene exit $?"; tail -2 /tmp/opencode-h.log
echo "== accept3"; go run ./scripts/residue > /tmp/opencode-r.log 2>&1; echo "residue exit $?"; tail -3 /tmp/opencode-r.log
echo "== panics done"; sh zzr2/done-panics.cmd > /tmp/opencode-pd.log 2>&1; echo "panics done exit $?"; tail -6 /tmp/opencode-pd.log | cut -c1-200
echo "== conform"; sh zzr2/conform-agrees.sh | tail -1
git checkout -- compiler/ergo.cases
git status --short | grep -v zzr2
