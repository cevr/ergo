cd compiler
k=TestAdvanceReturnsOnlyWhenEveryTaskBelowWaitsAgain
cp ../scratch-adv/base_timeline.c nativert/ergo_timeline.c
echo "== base C"; CI=1 ../bin/ergo test --fresh -j 2 -k "$k" ./nativert 2>&1 | tail -14 | cut -c1-700
cp ../scratch-adv/head_timeline.c nativert/ergo_timeline.c
echo "== head C"; CI=1 ../bin/ergo test --fresh -j 2 -k "$k" ./nativert 2>&1 | tail -12 | cut -c1-1500
cd ..
go run ./scripts/mutants -fresh -workers 2 -run '^(nativert-advance-moves-before-a-ready-task-sleeps|nativert-advance-settles-with-one-yield|nativert-virtual-settle-does-not-rearm-under-advance|nativert-stopped-advance-leaves-its-timer-armed|nativert-stopped-advance-runs-on|nativert-idle-timer-fires-over-a-host-wait)$' ./compiler/nativert 2>&1 | tail -30 | cut -c1-600
cd compiler/nativert
for t in test-deadline-pop test-task-alarms-tsan; do make $t > /tmp/mk.log 2>&1; echo "$t exit $?"; tail -5 /tmp/mk.log | cut -c1-600; done
S=$(sed -n 's/^TASK_SRCS = //p' Makefile)
cc -std=gnu11 -O1 -g -fsanitize=address,undefined -fno-omit-frame-pointer -pthread $S ergo_timeline_test.c -o /tmp/tl_asan 2>&1 | tail -5 | cut -c1-500
/tmp/tl_asan 2>&1 | tail -20 | cut -c1-300; echo "asan end"
cd ../..
n=forever
echo "== twin $n go"; timeout 20 bin/ergo run scratch-adv/$n/main.ergo 2>&1 | tail -8
(cd compiler && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2)
bin/ergo-nb2 build -o /tmp/tw-$n scratch-adv/$n/main.ergo 2>&1 | tail -5
echo "== twin $n native base"; timeout 20 /tmp/tw-$n 2>&1 | tail -8
