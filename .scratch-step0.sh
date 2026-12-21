R=$PWD
sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/EVAL-RUNS-A-CLOSE-WHERE-THE-GO-ROUTE-RUNS-IT-FOR-FETCHPOOL-AND-OWNEDRETURN/done.cmd; echo "DONE_EXIT $?"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)
echo "=== go route fetchpool"
(cd examples/fetchpool && ERGO_STD="$R/std" CI=1 "$R/bin/ergo" test --fresh -j 1 ./cmd/fetchpool 2>&1 | tail -n 8)
echo "=== go route ownedreturn"
(cd examples/model-paths/probe && ERGO_STD="$R/std" CI=1 "$R/bin/ergo" test --fresh -j 1 ./ownedreturn 2>&1 | tail -n 12)
echo "=== self fetchpool"
(cd examples/fetchpool && ERGO_STD="$R/std" CI=1 "$R/bin/ergo-self" test --fresh -j 1 ./cmd/fetchpool 2>&1 | tail -n 8)
echo "=== self ownedreturn"
(cd examples/model-paths/probe && ERGO_STD="$R/std" CI=1 "$R/bin/ergo-self" test --fresh -j 1 ./ownedreturn 2>&1 | tail -n 12)
