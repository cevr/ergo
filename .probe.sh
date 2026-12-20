R=$PWD
run() { (cd $R/.probe && echo "== $1 GO" && $R/bin/ergo test --fresh ./p 2>&1 | tail -n 6; echo "== $1 SELF" && ERGO_STD=$R/std $R/bin/ergo-self test --fresh ./p 2>&1 | tail -n 6); }
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
run HEAD
mkdir -p /tmp/hk && cp compiler/eval/compile_expr.ergo compiler/eval/vm.ergo compiler/eval/machine.ergo /tmp/hk/
cp .probe-base/*.ergo compiler/eval/
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 6
run BASE
cp /tmp/hk/*.ergo compiler/eval/
