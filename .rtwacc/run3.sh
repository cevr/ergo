R=$PWD
cd "$R"; sh "$R/.rtwacc/acc1.sh" > /tmp/acc1 2>&1; e=$?; echo "ACCEPT 1 exit $e: $(tail -n 3 /tmp/acc1 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc2.sh" > /tmp/acc2 2>&1; e=$?; echo "ACCEPT 2 exit $e: $(tail -n 3 /tmp/acc2 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc3.sh" > /tmp/acc3 2>&1; e=$?; echo "ACCEPT 3 exit $e: $(tail -n 3 /tmp/acc3 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc4.sh" > /tmp/acc4 2>&1; e=$?; echo "ACCEPT 4 exit $e: $(tail -n 3 /tmp/acc4 | tr '\n' ' ' | cut -c1-400)"
cd "$R/compiler" && grep -a -c "^ok law" /tmp/acc1; grep -a "hostroot\|^FAIL" /tmp/acc1 | head -5
