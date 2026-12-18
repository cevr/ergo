set +e
cd compiler
sed -i 's/\t\tif ck == k \&\& (try within(pb, fb, l, ccalls\[j\])) {/\t\tif ck == k \&\& ck < 0 \&\& (try within(pb, fb, l, ccalls[j])) {/' nb2/fromcheck/closures.ergo
grep -n "if ck == k" nb2/fromcheck/closures.ergo
start=$(date +%s); timeout 1200 ../bin/ergo test --fresh -k "(^|[.])(StayingBlockSharesTheMutParameterItsCallWrites)$" ./nb2/fromcheck > /tmp/t.log 2>&1; echo "mutant2 rc=$? secs=$(( $(date +%s) - start ))"; grep -a -E "^(FAIL|ok|panic)" /tmp/t.log | head -3 | cut -c1-300
cp /tmp/t.log /dev/null
git checkout nb2/fromcheck/closures.ergo 2>/dev/null || true
(../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) 2>&1 | tail -2
start=$(date +%s); timeout 2400 ../bin/ergo-self verify mutants --fresh -k ":fromcheck-slice-of-row-closures-not-adapted" ./nb2/fromcheck > /tmp/m.log 2>&1; echo "existing row rc=$? secs=$(( $(date +%s) - start ))"; tail -4 /tmp/m.log | cut -c1-300
exit 0
