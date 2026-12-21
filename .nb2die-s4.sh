(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
R=$PWD
cd zzscratch
for b in ergo ergo-self; do echo "== zz2 $b"; ERGO_STD="$R/std" CI=1 timeout 900 "$R/bin/$b" test --fresh -j 1 ./zz2 2>&1 | cut -c1-400 | grep -v "runs: --fresh" | tail -n 12; done
cd "$R"
sh .nb2die-counts.sh
