R=$(git rev-parse --show-toplevel); cd $R
P=compiler/nb2/fromcheck/testdata/mutants.json
[ -x bin/ergo-self ] || (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
cp $P /tmp/ledger.json
python3 facttmp/two.py $P
(cd compiler && timeout 5400 ../bin/ergo-self verify mutants --fresh ./nb2/fromcheck 2>&1 | tail -n 15)
cp /tmp/ledger.json $P
