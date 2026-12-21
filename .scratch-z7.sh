R=$PWD
trap 'cd "$R" && rm -f std/html/zz_scratch.ergo' EXIT
(cd compiler && ../bin/ergo fmt ./eval; git diff --stat)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { echo BUILDFAIL; grep -a '"message"' /tmp/b.log | head -5 | cut -c1-400; exit 9; }
cd compiler
echo "SELF-HEAD"; ../bin/ergo-self test --fresh -j 1 --law BindersInALoopKeepEachTurnsValue ./eval 2>&1 | grep -a -E "^(ok|FAIL|REFUSED)|Binders" | head -5 | cut -c1-600
echo "GO-HEAD"; ../bin/ergo test --fresh -j 1 --law BindersInALoopKeepEachTurnsValue ./eval 2>&1 | grep -a -E "^(ok|FAIL|REFUSED)|Binders" | head -5 | cut -c1-600
cp eval/compile_stmt.ergo /tmp/cs; cp eval/compile_expr.ergo /tmp/ce
grep -v "^		compileStmtBindPattern(prog, fb, patIdx, " /tmp/cs > eval/compile_stmt.ergo; grep -v "^		compileStmtBindPattern(prog, fb, patIdx, " /tmp/ce > eval/compile_expr.ergo
../bin/ergo build -o ../bin/ergo-base ./cmd/ergo > /tmp/b2.log 2>&1 || { echo BUILDFAIL2; grep -a '"message"' /tmp/b2.log | head -3 | cut -c1-300; }
cp /tmp/cs eval/compile_stmt.ergo; cp /tmp/ce eval/compile_expr.ergo
echo "SELF-BASE"; ../bin/ergo-base test --fresh -j 1 --law BindersInALoopKeepEachTurnsValue ./eval 2>&1 | grep -a -E "^(ok|FAIL|REFUSED)|Binders" | head -5 | cut -c1-900
cd "$R"; cp .scratch-zh.ergo std/html/zz_scratch.ergo; cd std; export ERGO_STD=$PWD CI=1
echo "ZZ-SELF-HEAD"; ../bin/ergo-self test --fresh -j 1 -k ZZ ./html 2>&1 | grep -a "ZZ" | cut -c1-300
echo "ZZ-SELF-BASE"; ../bin/ergo-base test --fresh -j 1 -k ZZ ./html 2>&1 | grep -a "ZZ" | cut -c1-300
