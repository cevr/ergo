(cd compiler && ../bin/ergo fmt ./eval | grep -v already; ../bin/ergo fmt --check ./eval ./testexec; echo FMTCHECK $?; ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./eval 2>&1 | tail -n 2)
sh .scratch-done.sh; echo DONE_EXIT=$?
