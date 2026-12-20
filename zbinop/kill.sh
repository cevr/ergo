set -u
for m in orig B C; do
  echo "=== $m"
  cp zbinop/ops.$m compiler/eval/ops.ergo
  (cd compiler && ../bin/ergo test --fresh -k 'ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo$' ./eval 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-330)
done
cp zbinop/ops.orig compiler/eval/ops.ergo
