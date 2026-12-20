set -u
for m in "$@"; do
  echo "=== mutant $m"
  cp zbinop/ops.$m compiler/eval/ops.ergo
  (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo >/dev/null 2>&1) || echo "build failed"
  (cd zbinop && ../bin/ergo-self test ./d 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-200)
  cp zbinop/ops.orig compiler/eval/ops.ergo
done
(cd compiler && ../bin/ergo test --fresh -j 4 ./eval 2>/dev/null | grep -a -c '^ok')
