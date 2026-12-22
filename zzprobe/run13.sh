R=$(cd .. && pwd)
export ERGO_STD=$R/std
cd $R/compiler
date; timeout 5000 ../bin/ergo test --fresh -j 4 ./nb2/fromcheck > /tmp/p.out 2>&1; echo "exit $?"; date; grep "FAIL\|^PASS\|^error" /tmp/p.out | head -8 | cut -c1-900
