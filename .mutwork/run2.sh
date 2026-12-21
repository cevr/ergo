cd modules/atlas || exit 3
../../bin/ergo test --help 2>&1 | grep -i -E "seed|cases|count|law" | head
for i in 1 2 3; do ../../bin/ergo test --fresh ./serve --law AServingDaemonHoldsItsTreeFromBootToItsEnd 2>&1 | grep -a -E "^(ok|FAIL) law|fatal" | head -2; done
