bun unit-scratch-kill.ts
sh unit-scratch-a3.sh > /tmp/a3.log 2>&1; echo "ACCEPT 3 exit $?"; tail -n 3 /tmp/a3.log
sh unit-scratch-a2.sh > /tmp/a2.log 2>&1; echo "ACCEPT 2 exit $?"; tail -n 2 /tmp/a2.log
sh unit-scratch-a1.sh > /tmp/a1.log 2>&1; echo "ACCEPT 1 exit $?"; tail -n 2 /tmp/a1.log
for r in nativert-task-fiber-word-cleared-without-the-lock nativert-task-alarm-reads-the-fiber-word-outside-the-lock nativert-task-joins-push-without-the-lock; do
  go run ./scripts/mutants -fresh -workers 2 -run "^$r\$" ./compiler/nativert > /tmp/m.log 2>&1; echo "MUT $r exit $?"; grep -E "judged|killed|SURVIVOR" /tmp/m.log | head -3
done
