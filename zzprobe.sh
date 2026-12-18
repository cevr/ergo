set +e
cd compiler && ../bin/ergo fmt ./nb2/fromcheck/closures.ergo; ../bin/ergo test --fresh -k "(^|[.])(StayingBlockSharesTheMutParameterItsCallWrites)$" ./nb2/fromcheck 2>&1 | tail -30 | cut -c1-600
../bin/ergo build -o /tmp/nb2run ./nb2/cmd/nb2run 2>&1 | tail -3
cd ..
for k in e a0 b1 p5 p6; do /tmp/nb2run zzprobe/$k > /tmp/o 2>&1; echo "== $k rc=$?"; tail -2 /tmp/o; done
exit 0
