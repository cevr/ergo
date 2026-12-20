bun unit-scratch-kill.ts
cd compiler/nativert/testdata/tla || exit 3
for c in TaskAlarms TaskAlarmsBugNoLock TaskAlarmsBugJoinClearsUnlocked; do
  bunx everystate@0.4.6 -json -config $c.cfg TaskAlarms.tla > /tmp/es.json 2>&1
  echo "== $c"; grep -o '"status":"[a-z]*"[^[]*' /tmp/es.json | head -c 300; echo; grep -o '"invariant":"[A-Za-z]*"' /tmp/es.json | head -1
done
cd ../../../.. || exit 3
for r in nativert-task-fiber-word-cleared-without-the-lock nativert-task-alarm-reads-the-fiber-word-outside-the-lock; do
  go run ./scripts/mutants -fresh -workers 2 -run "^$r\$" ./compiler/nativert 2>&1 | tail -4
done
