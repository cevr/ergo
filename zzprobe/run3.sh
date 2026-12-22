R=$(pwd)
sh scripts/build-ergo.sh > /tmp/b.log 2>&1 || { tail -n 20 /tmp/b.log; exit 1; }
for k in exitof closeall notask noread dialonly acceptonly notasknogreet; do echo "== $k"
(cd zzprobe/n_$k && ERGO_STD=$R/std CI=1 timeout 1500 "$R/bin/ergo-self" test --emitted --fresh -k AnswersHolds . 2>&1 | grep -v 'for AnswersV' | head -n 5)
(cd zzprobe/n_$k && CI=1 timeout 900 "$R/bin/ergo" test --fresh . 2>&1 | grep 'under\|rror' | head -n 3)
done
echo "== fleet/route"
(cd modules/fleet/route && ERGO_STD=$R/std CI=1 timeout 1500 "$R/bin/ergo-self" test --emitted --fresh -k DeliversOnceOverHTTP . 2>&1 | head -n 8)
