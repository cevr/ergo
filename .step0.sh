sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/NB2-GIVES-THE-GO-ROUTES-VERDICT-FOR-MODEL-PATHS-SESSIONS-FRESHCROSSPACKAGE-UNDER-ONDISK/done.cmd; echo DONE-EXIT $?
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)
R=$PWD; cd examples/model-paths/probe && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo" test --fresh -j 1 . 2>&1 | tail -n 15; echo GO-EXIT $?
ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 . 2>&1 | tail -n 15; echo SELF-EXIT $?
