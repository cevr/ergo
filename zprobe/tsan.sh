for i in 1 2 3; do timeout 900 make -C compiler/nativert test-task-tsan > /tmp/ts 2>&1; echo "tsan exit $?"; grep -v "^cc" /tmp/ts | grep -m6 "SUMMARY\|task_test\|LAW\|error"; done
(cd compiler && timeout 900 ../bin/ergo test --fresh --run FreestandingCTests ./nativert 2>&1 | tail -3)
rm -f compiler/nativert/*_bin; true
