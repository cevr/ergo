cd compiler/nativert/testdata/tla || exit 3
for c in TaskAlarms TaskAlarmsBugNoLock TaskAlarmsBugJoinClearsUnlocked; do
  echo "== $c"; bunx everystate@0.4.6 -json -config $c.cfg TaskAlarms.tla 2>&1 | tail -c 700; echo " exit $?"
done
cd ../.. || exit 3
for i in 1 2 3; do make test-task-alarms-join-tsan > /tmp/j$i.log 2>&1; echo "join run $i exit $?"; grep -a -E "WARNING|^ergo_task_alarms_test" /tmp/j$i.log | head -3; done
make test-task-alarms-tsan > /tmp/a.log 2>&1; echo "alarms-tsan exit $?"; tail -3 /tmp/a.log
