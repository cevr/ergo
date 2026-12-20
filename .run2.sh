cd compiler && ../bin/ergo fmt cmd/ergo/mutants_cmd.ergo mutants/report.ergo; echo fmt=$?
cd .. && git diff --stat
sh .done.cmd; echo DONE_EXIT=$?
