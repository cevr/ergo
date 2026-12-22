cd compiler
k=TestAdvanceReturnsOnlyWhenEveryTaskBelowWaitsAgain
cp ../scratch-adv/base_timeline.c nativert/ergo_timeline.c
echo "== base C"; CI=1 ../bin/ergo test --fresh -j 2 -k "$k" ./nativert 2>&1 | grep -a -v '^cached' | tail -12 | cut -c1-900
cp ../scratch-adv/head_timeline.c nativert/ergo_timeline.c
echo "== head C"; CI=1 ../bin/ergo test --fresh -j 2 -k "$k" ./nativert 2>&1 | tail -12 | cut -c1-1500
CI=1 ../bin/ergo test --fresh -j 2 -k EveryParkingCallIsNamed ./nativert 2>&1 | tail -5 | cut -c1-900
../bin/ergo fmt nativert/timeline_test.ergo; ../bin/ergo lint ./nativert | tail -5
cd ..
ls bin/ergo-nb2 || (cd compiler && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2)
for n in asleep accept forever; do
 echo "== twin $n go"; timeout 20 bin/ergo run scratch-adv/$n/main.ergo 2>&1 | tail -8; echo "exit $?"
 bin/ergo-nb2 build -o /tmp/tw-$n scratch-adv/$n/main.ergo 2>&1 | tail -5
 echo "== twin $n native base"; timeout 20 /tmp/tw-$n 2>&1 | tail -8
done
