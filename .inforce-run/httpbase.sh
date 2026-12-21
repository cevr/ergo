R=$PWD
cp .inforce-run/base-externs.ergo compiler/nb2/fromcheck/externs.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-base ./cmd/ergo) || echo BASEBUILD-FAILED
cp .inforce-run/head-externs.ergo compiler/nb2/fromcheck/externs.ergo
(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-base" test --fresh -j 1 ./http) > "$R/.inforce-run/http-base.txt" 2>&1 < /dev/null
echo "exit $?"
grep -a -c '^ok ' .inforce-run/http-base.txt; grep -a -c '^DISAGREE' .inforce-run/http-base.txt; grep -a -c '^REFUSED' .inforce-run/http-base.txt
grep -a 'InForce' .inforce-run/http-base.txt | cut -c1-120
