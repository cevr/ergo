cd modules/atlas || exit 3
../../bin/ergo fmt ./serve | grep -v "already formatted"
cp serve/daemon_tree.ergo ../../.mutwork/orig.ergo
echo "== unmutated"
../../bin/ergo test --fresh ./serve --law AServingDaemonHoldsItsTreeFromBootToItsEnd 2>&1 | grep -a -E "^(ok|FAIL) law|fatal|error" | head -3 | cut -c1-400
for i in 0 1 2 3; do
  cp ../../.mutwork/m$i.ergo serve/daemon_tree.ergo
  echo "== mutant $i"
  timeout 600 ../../bin/ergo test --fresh ./serve --law AServingDaemonHoldsItsTreeFromBootToItsEnd > ../../.mutwork/out$i 2>&1; echo "exit $?"
  grep -a -E "^(ok|FAIL) law|fatal|error" ../../.mutwork/out$i | head -3 | cut -c1-400
done
cp ../../.mutwork/orig.ergo serve/daemon_tree.ergo
rm -f ergo.cases
