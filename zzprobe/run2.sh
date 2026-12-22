R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
cd $R/compiler && ../bin/ergo fmt nb2/fromcheck/codec.ergo; git -C $R diff --stat | tail -n 3
(../bin/ergo test -run RecursiveTypes ./nb2/fromcheck || ../bin/ergo test -k RecursiveTypes ./nb2/fromcheck) 2>&1 | tail -n 20 | cut -c1-900
../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 3
cd $R/zzprobe
for s in slice opt mapv union mutual generic pair two; do
  echo "== $s go:"; $R/bin/ergo test ./$s 2>&1 | grep -a "^ok\|FAIL\|error" | cut -c1-300
  echo "== $s emitted:"; timeout 600 $R/bin/ergo-self test --emitted --fresh ./$s 2>&1 | tail -n 8 | cut -c1-400
done
cd $R; NB2AGREE_LIST=$R/zzprobe/a/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh /tmp/agree 2>&1 | tail -n 20 | cut -c1-900
cut -c1-2500 /tmp/agree/res/recall; cut -c1-900 /tmp/agree/res/recdeep; cat /tmp/agree/corpus/*.why
