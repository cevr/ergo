export CI=1
R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || { echo BUILD FAILED; exit 9; }
cd .k18
$R/bin/ergo-self run . 2>&1 | cut -c1-300; echo "exit $?"
$R/bin/ergo-self run --fallback=off . 2>&1 | cut -c1-300 | tail -n 5
exit 0
