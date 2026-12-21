R=$PWD
sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/NB2-NATIVE-RUN-GIVES-THE-GO-ROUTES-VERDICT-FOR-FLEET-SIMS-LINEARIZABILITY-LAW/done.cmd > /tmp/done.out 2>&1; echo "DONE exit $?"; tail -n 3 /tmp/done.out
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
bin/ergo-self verify hygiene --root . > /tmp/h.out 2>&1; echo "HYGIENE exit $?"; tail -n 2 /tmp/h.out
(cd modules/fleet && ERGO_STD="$R/std" ../../bin/ergo-self verify mutants --check-apply . ) > /tmp/m.out 2>&1; echo "CHECKAPPLY exit $?"; tail -n 3 /tmp/m.out
(cd modules/fleet && ERGO_STD="$R/std" ../../bin/ergo-self check ./... ) > /tmp/c.out 2>&1; echo "SELFCHECK exit $?"; tail -n 2 /tmp/c.out
(cd modules/fleet && ../../bin/ergo fmt --check ./sim ) > /tmp/f.out 2>&1; echo "FMT exit $?"; tail -n 2 /tmp/f.out
(cd modules/fleet && ../../bin/ergo lint ./sim ) > /tmp/l.out 2>&1; echo "LINT exit $?"; tail -n 2 /tmp/l.out
go run ./scripts/residue > /tmp/r.out 2>&1; echo "RESIDUE exit $?"; tail -n 2 /tmp/r.out
git status --short
