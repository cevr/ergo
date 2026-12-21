sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/NB2-GIVES-THE-GO-ROUTES-VERDICT-FOR-A-LOOPBACK-LAW-WHOSE-SERVER-ANSWERS-A-DEFECT-AS-A-DIE/done.cmd; echo "DONE-EXIT $?"
R=$PWD
for p in jobs-web limiter; do (cd "$R/examples/$p" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo" test --fresh -j 1 ./loopback 2>&1 | grep -a -E "^(FAIL|ok|REFUSED)" | cut -c1-250; echo "GO-EXIT $p $?"); done
for p in jobs-web limiter; do (cd "$R/examples/$p" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 ./loopback 2>&1 | grep -a -E "^(FAIL|ok|REFUSED)" | cut -c1-300; echo "SELF-EXIT $p"); done
