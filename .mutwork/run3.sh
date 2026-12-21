cd modules/atlas || exit 3
cp serve/daemon_tree.ergo ../../.mutwork/orig.ergo
for v in vG; do
  cp ../../.mutwork/$v.ergo serve/daemon_tree.ergo
  echo "== $v"
  for i in 1 2; do timeout 300 ../../bin/ergo test --fresh ./serve --law AServingDaemonHoldsItsTreeFromBootToItsEnd 2>&1 | grep -a -E "^(ok|FAIL) law|fatal|S1[0-9][0-9]|error" | head -3 | cut -c1-300; done
done
cp ../../.mutwork/orig.ergo serve/daemon_tree.ergo
rm -f ergo.cases
