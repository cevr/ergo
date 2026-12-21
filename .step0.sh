sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/NB2-GIVES-THE-GO-ROUTES-VERDICT-FOR-ATLAS-STATEIMAGES-VIEWCLOSEUNMAPSITSMAPPING/done.cmd; echo DONE_EXIT $?
R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)
cd modules/atlas && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo" test --fresh -j 1 ./stateimage 2>&1 | tail -n 20; echo GO_EXIT $?
ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 ./stateimage 2>&1 | tail -n 20
