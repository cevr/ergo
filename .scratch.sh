R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd modules/atlas
echo GO; ERGO_STD="$R/std" CI=1 "$R/bin/ergo" test --fresh -j 1 ./zzscratch 2>&1 | grep -v "runs: --fresh" | tail -n 30
echo SELF; ERGO_STD="$R/std" CI=1 "$R/bin/ergo-self" test --fresh -j 1 ./zzscratch 2>&1 | tail -n 30
