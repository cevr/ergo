set -u
R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 ./http --law serveNativeCheck.ServeAndExchangeAgreeWithGoOverLoopback) > /tmp/m1 2>&1
(cd "$R/modules/objstore" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 ./file --law objstore.Objects.CreateHasOneWinner) > /tmp/m2 2>&1
echo ===M1; grep -a -E "MEASURE|DISAGREE|^ok|FAIL|REFUSED|mismatch" /tmp/m1 | cut -c1-3500 | head -n 20; tail -n 3 /tmp/m1 | cut -c1-300
echo ===M2; grep -a -E "MEASURE|DISAGREE|^ok|FAIL|REFUSED|mismatch" /tmp/m2 | cut -c1-3500 | head -n 20; tail -n 3 /tmp/m2 | cut -c1-300
