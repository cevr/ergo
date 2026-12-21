(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
R=$PWD
cd zzscratch
for b in ergo ergo-self; do echo "== zz $b"; ERGO_STD="$R/std" CI=1 timeout 900 "$R/bin/$b" test --fresh -j 1 ./zz ./zz2 2>&1 | cut -c1-400 | grep -v "runs: --fresh" | tail -n 20; done
cd "$R/compiler"
echo "== law"; timeout 1800 ../bin/ergo test --fresh -j 2 --law WireArgumentsKeepTheirOwnKeys ./nb2/fromcheck 2>&1 | cut -c1-1500 | tail -n 20
