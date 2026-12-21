(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
R=$PWD
cd zzscratch
for b in ergo ergo-self; do echo "== $b"; ERGO_STD="$R/std" CI=1 timeout 900 "$R/bin/$b" test --fresh -j 1 ./zz 2>&1 | cut -c1-700 | tail -n 40; done
