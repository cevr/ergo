set -x
sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/UI-GROUP-ARGS-NB2-GROUPS/done.cmd 2>&1 | tail -5; echo "DONE rc=$?"
(cd compiler && ../bin/ergo build -o ../bin/nb2run ./nb2/cmd/nb2run) || exit 5
d=$(mktemp -d /tmp/fcgprobe.XXXXXX)
mkdir -p $d/prog
printf 'module prog\n' > $d/prog/ergo.mod
cp compiler/nb2/fromcheck/testdata/uigroup_skip.ergo $d/prog/prog.ergo
./bin/nb2run $d/prog; echo "nb2run rc=$?"
