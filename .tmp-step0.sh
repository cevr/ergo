sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/EVAL-GIVES-THE-GO-ROUTES-VERDICT-FOR-THE-TASK-LAWS-OF-STD-TASK-TASKS-RPC-AND-WORKFLOW-IT-REFUTES/done.cmd; echo "DONE-EXIT $?"
R=$PWD
for p in task tasks rpc workflow/memory supervise; do (cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo" test --fresh -j 1 ./$p) > /tmp/go-$$.out 2>&1; echo "GOEXIT $p $?"; grep -a -E "^(FAIL|REFUSED)" /tmp/go-$$.out | cut -c1-300; done
