R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /dev/null 2>&1
cd $R/compiler; ../bin/ergo-self verify mutants --check-apply ./eval 2>&1 | tail -n 2; echo "CA-EXIT $?"
cd $R; bin/ergo-self verify hygiene --root . > /tmp/h 2>&1; e=$?; tail -n 3 /tmp/h; echo "HYG-EXIT $e"
