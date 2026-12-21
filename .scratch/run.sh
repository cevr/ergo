(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
R=$PWD; cd .scratch/mp
echo == go; ERGO_STD="$R/std" CI=1 timeout 600 "$R/bin/ergo" test --fresh -j 1 . 2>&1 | tail -n 12
echo == self; ERGO_STD="$R/std" CI=1 timeout 600 "$R/bin/ergo-self" test --fresh -j 1 . 2>&1 | tail -n 12
