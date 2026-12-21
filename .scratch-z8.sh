R=$PWD
trap 'cd "$R" && git checkout -q -- compiler/eval compiler/ergo.cases && rm -f std/html/zz_scratch.ergo std/fstest/zz_scratch.ergo' EXIT
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { echo BUILDFAIL; grep -a '"message"' /tmp/b.log | head -5 | cut -c1-400; exit 9; }
(cd compiler && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2) > /tmp/b3.log 2>&1 || { echo BUILDFAIL-NB2; grep -a '"message"' /tmp/b3.log | head -3 | cut -c1-300; }
cd compiler
echo "SELF-HEAD"; ../bin/ergo-self test --fresh -j 1 --law BindersInALoopKeepEachTurnsValue ./eval 2>&1 | grep -a -E "^(ok|FAIL|REFUSED)" | head -3 | cut -c1-600
echo "GO-HEAD"; ../bin/ergo test --fresh -j 1 --law BindersInALoopKeepEachTurnsValue ./eval 2>&1 | grep -a -E "^(ok|FAIL|REFUSED)" | head -3 | cut -c1-600
grep -v "^		compileStmtBindPattern(prog, fb, patIdx, " eval/compile_stmt.ergo > /tmp/cs; cp /tmp/cs eval/compile_stmt.ergo
grep -v "^		compileStmtBindPattern(prog, fb, patIdx, " eval/compile_expr.ergo > /tmp/ce; cp /tmp/ce eval/compile_expr.ergo
../bin/ergo build -o ../bin/ergo-base ./cmd/ergo > /tmp/b2.log 2>&1 || { echo BUILDFAIL2; grep -a '"message"' /tmp/b2.log | head -3 | cut -c1-300; }
echo "SELF-BASE"; ../bin/ergo-base test --fresh -j 1 --law BindersInALoopKeepEachTurnsValue ./eval 2>&1 | grep -a -E "^(ok|FAIL|REFUSED)" | head -3 | cut -c1-600
cd "$R"; git checkout -q -- compiler/eval
git apply --binary .scratch-merge.patch && (cd compiler && ../bin/ergo build -o ../bin/ergo-merged ./cmd/ergo) > /tmp/b4.log 2>&1 || echo BUILDFAIL-MERGED
git checkout -q -- compiler/eval
cp .scratch-zt.ergo std/html/zz_scratch.ergo; cp .scratch-zz.ergo std/fstest/zz_scratch.ergo
cd std; export ERGO_STD=$PWD CI=1
for b in ergo ergo-base ergo-self; do echo "TABLE $b"; ../bin/$b test --fresh -j 1 -k ZZT ./html 2>&1 | grep -a -E "^(ok|FAIL|REFUSED).*ZZT" | cut -c1-200; done
echo "TABLE ergo-nb2"; ../bin/ergo-nb2 test -k ZZT ./html 2>&1 | grep -a "ZZT" | cut -c1-200 | head -20
echo "LIT go"; ../bin/ergo test --fresh -j 1 -k ZZ ./fstest 2>&1 | grep -a -E "^(ok|FAIL|REFUSED).*ZZ" | cut -c1-250
echo "LIT merged-self"; ../bin/ergo-merged test --fresh -j 1 -k ZZ ./fstest 2>&1 | grep -a -E "^(ok|FAIL|REFUSED).*ZZ" | cut -c1-250
