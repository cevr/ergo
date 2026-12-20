set -u
for m in "$@"; do
  echo "=== mutant $m"
  cp zbinop/ops.$m compiler/eval/ops.ergo
  (cd compiler && ../bin/ergo test --fresh -j 4 ./eval > ../zbinop/out.$m 2>&1; echo "exit $?")
  grep -a -E '^(FAIL|panic|REFUSED)|error' zbinop/out.$m | cut -c1-260 | head -n 12
  tail -n 2 zbinop/out.$m | cut -c1-200
  cp zbinop/ops.orig compiler/eval/ops.ergo
done
