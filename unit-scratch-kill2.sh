bun unit-scratch-kill.ts
cd compiler/nativert && for i in 1 2 3; do make test-task-alarms-join-tsan > /tmp/j.log 2>&1; echo "join $i exit $?"; done
