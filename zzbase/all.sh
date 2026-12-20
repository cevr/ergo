R=$(pwd)
sh zzbase/done.cmd > /tmp/done.out 2>&1; echo "DONE_EXIT=$?"; tail -n 4 /tmp/done.out
for i in 1 2 3 4; do cd "$R"; sh zzbase/a$i.sh > /tmp/a$i.out 2>&1; echo "ACCEPT $i EXIT=$?"; tail -n 3 /tmp/a$i.out | cut -c1-300; done
cd "$R/std" && ERGO_STD=$PWD ../bin/ergo-self test --fresh -j 1 ./sync > /tmp/fh.out 2>&1; echo "FACT_HEAD_EXIT=$? count=$(grep -a -c 'attempt to call non-function value' /tmp/fh.out)"; grep -a -E "^FAIL|defect" /tmp/fh.out | cut -c1-260
cd "$R" && cp compiler/eval/compile_expr.ergo zzbase/h1 && cp compiler/eval/compile.ergo zzbase/h2 && cp zzbase/compile_expr.ergo compiler/eval/compile_expr.ergo && cp zzbase/compile.ergo compiler/eval/compile.ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd std && ERGO_STD=$PWD ../bin/ergo-self test --fresh -j 1 ./sync > /tmp/fb.out 2>&1; echo "FACT_BASE_EXIT=$? count=$(grep -a -c 'attempt to call non-function value' /tmp/fb.out)"; grep -a -E "^FAIL|defect" /tmp/fb.out | cut -c1-260
cd "$R" && cp zzbase/h1 compiler/eval/compile_expr.ergo && cp zzbase/h2 compiler/eval/compile.ergo
