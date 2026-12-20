R=$PWD
cd examples/datafiles
echo "== judge"; $R/bin/ergo verify mutants --fresh . 2>&1 | tail -3
