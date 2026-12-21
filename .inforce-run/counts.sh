# counts (ok / FAIL / REFUSED) under bin/ergo-self at base (HEAD's externs.ergo) and head (the tree), std packages that use InForce
R=$PWD
F=compiler/nb2/fromcheck/externs.ergo
cp "$F" /tmp/inforce-head.ergo
git show HEAD:$F > "$F"
(cd compiler && ../bin/ergo build -o ../bin/ergo-base ./cmd/ergo) || echo BASEBUILD-FAILED
cp /tmp/inforce-head.ergo "$F"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || echo HEADBUILD-FAILED
for p in http; do
  for b in base self; do
    o=$(mktemp /tmp/inforce-out.XXXXXX)
    (cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-$b" test --fresh -j 1 ./$p) > "$o" 2>&1 < /dev/null
    echo "COUNT $b ./$p ok $(grep -a -c '^ok ' "$o") FAIL $(grep -a -c '^FAIL ' "$o") REFUSED $(grep -a -c '^REFUSED ' "$o") inforce-lines $(grep -a -c 'runtime/v1.InForce' "$o")"
    grep -a -E '^(FAIL|REFUSED) ' "$o" | cut -c1-400 | sed "s/^/LINE $b .\/$p /"
  done
done
