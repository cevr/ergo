R=$(cd .. && pwd)
export ERGO_STD=$R/std
cd $R/compiler
cp nb2/fromcheck/codec.ergo /tmp/k; cp ../zzprobe/base_law.txt nb2/fromcheck/codec.ergo
echo "== base red"; CI=1 timeout 1200 ../bin/ergo test -k RecursiveTypes ./nb2/fromcheck > /tmp/b.out 2>&1; echo "exit $?"; grep "message\|FAIL\|^ok" /tmp/b.out | head -5 | cut -c1-600
cp /tmp/k nb2/fromcheck/codec.ergo
echo "== package"; date; timeout 5000 ../bin/ergo test --fresh -j 4 ./nb2/fromcheck > /tmp/p.out 2>&1; echo "exit $?"; date; grep -v "^ok" /tmp/p.out | tail -n 6 | cut -c1-400
../bin/ergo fmt --check ./nb2/fromcheck 2>&1 | tail -n 1; CI=1 ../bin/ergo lint ./nb2/fromcheck 2>&1 | tail -n 2
