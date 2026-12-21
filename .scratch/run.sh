R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
cd .scratch/m
echo "=== go"; ERGO_STD="$R/std" CI=1 ../../bin/ergo test --fresh -j 1 ./p4 2>&1 | grep -v "runs: --fresh" | tail -n 30
echo "=== self"; ERGO_STD="$R/std" CI=1 ../../bin/ergo-self test --fresh -j 1 ./p4 2>&1 | grep -v "runs: --fresh" | tail -n 30
