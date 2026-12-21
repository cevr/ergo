R=$PWD
trap 'cd "$R" && git checkout -q -- . && rm -f std/fstest/zz_scratch.ergo' EXIT
for f in compiler/eval/compile_stmt.ergo compiler/eval/compile_expr.ergo; do git show f6d11756dc006ba13ba94d75ae89afa35ac217f3:$f > $f; done
git apply --binary .scratch-merge.patch || { echo NOAPPLY; exit 9; }
cp .scratch-release2.ergo compiler/eval/release.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { echo BUILDFAIL; grep -a '"message"' /tmp/b.log | head -3 | cut -c1-300; }
git checkout -q -- .
cp .scratch-zz.ergo std/fstest/zz_scratch.ergo
cd std; export ERGO_STD=$PWD CI=1
../bin/ergo-self test --fresh -j 1 -k ZZ ./fstest 2>&1 | grep -a "ZZ" | cut -c1-3000
