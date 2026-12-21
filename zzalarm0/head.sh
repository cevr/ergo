R=$(pwd)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd "$R/compiler" && ../bin/ergo test --fresh -j 2 --law AnAlarmWithNoTimeLeftIsDueAtOnce ./nb2/interp 2>&1 | tail -2; echo "DONE-EXIT $?"
cd "$R/compiler" && sh -c '../bin/ergo lint ./nb2/interp && ../bin/ergo fmt --check ./nb2/interp && ../bin/ergo test --fresh -j 2 ./nb2/interp' > /tmp/a1.log 2>&1; echo "ACCEPT1 $?"; grep -aE '^(FAIL|REFUSED)' /tmp/a1.log | head; tail -3 /tmp/a1.log
cd "$R/compiler" && ../bin/ergo-self verify mutants --check-apply ./nb2/interp 2>&1 | tail -2; echo "ACCEPT2 $?"
cd "$R/compiler" && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck 2>&1 | tail -2; echo "CHECKAPPLY-FROMCHECK $?"
cd "$R" && bin/ergo-self verify hygiene --root . 2>&1 | tail -3; echo "ACCEPT3 $?"
cd "$R/compiler" && sh -c '../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/fromcheck && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck' > /tmp/f1.log 2>&1; echo "FROMCHECK-TEST $?"; grep -aE '^(FAIL|REFUSED)' /tmp/f1.log | head; tail -3 /tmp/f1.log
cd "$R" && go run ./scripts/mutants -fresh -workers 2 -run '^(interp-an-alarm-with-no-time-left-is-unarmed|interp-a-wake-settles-no-due-alarm)$' compiler/nb2/interp 2>&1 | tail -6; echo "MUT-INTERP $?"
cd "$R" && go run ./scripts/mutants -fresh -workers 2 -run '^(fromcheck-stopafter-with-no-time-left-arms|fromcheck-after-with-no-time-left-is-unarmed)$' compiler/nb2/fromcheck 2>&1 | tail -6; echo "MUT-FROMCHECK $?"
cd "$R" && sh zzalarm0/counts.sh head | tail -3
cd "$R" && go run ./scripts/residue 2>&1 | tail -3; echo "ACCEPT4 $?"
