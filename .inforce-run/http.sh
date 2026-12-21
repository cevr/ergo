R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || echo HEADBUILD-FAILED
(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 ./http) > "$R/.inforce-run/http-head.txt" 2>&1 < /dev/null
echo "exit $?"
cut -c1-200 "$R/.inforce-run/http-head.txt" | grep -a -v '^ok ' | head -60
