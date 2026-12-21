git stash list >/dev/null
cp compiler/eval/compile_stmt.ergo /tmp/cs.keep; cp compiler/eval/compile_expr.ergo /tmp/ce.keep
git show HEAD:compiler/eval/compile_stmt.ergo > compiler/eval/compile_stmt.ergo; git show HEAD:compiler/eval/compile_expr.ergo > compiler/eval/compile_expr.ergo
git apply --binary .scratch-merge.patch || { echo NOAPPLY; exit 9; }
cp .scratch-release.ergo /tmp/rel.dbg
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || echo BUILDFAIL
git apply -R --binary .scratch-merge.patch
cp /tmp/cs.keep compiler/eval/compile_stmt.ergo; cp /tmp/ce.keep compiler/eval/compile_expr.ergo
cp .scratch-zz.ergo std/fstest/zz_scratch.ergo
cd std; export ERGO_STD=$PWD CI=1
../bin/ergo-self test --fresh -j 1 -k ZZ ./fstest 2>&1 | grep -a "ZZ" | cut -c1-300
rm fstest/zz_scratch.ergo
