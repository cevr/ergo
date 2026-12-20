echo "--- go"; (cd zprobe/p9 && ../../bin/ergo check . 2>&1 | grep -o '"message":"[^"]*"\|"line":[0-9]*,"column":[0-9]*' | head)
echo "--- fixture go"; (cd conformance/check/reject/negative && ../../../../bin/ergo check law-clauses-unchecked.ergo 2>&1 | grep -o '"message":"[^"]*"\|"line":[0-9]*,"column":[0-9]*' | head -12)
