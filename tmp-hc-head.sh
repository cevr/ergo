echo "== DONE"; sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/NATIVERT-HOST-CLOCK-FIRST-READ-HOLDS-UNDER-WORKERS/done.cmd; echo "DONE-EXIT $?"
echo "== MUTANT"; go run ./scripts/mutants -fresh -workers 2 -run '^nativert-host-clock-origin-set-unordered$' ./compiler/nativert 2>&1 | tail -5; echo "MUT-EXIT $?"
