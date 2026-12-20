R=$(pwd)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
cd .fpprobe
echo "== GO"; $R/bin/ergo test --fresh ./member 2>&1 | tail -n 3
echo "== SELF"; ERGO_STD=$R/std $R/bin/ergo-self test --fresh -j 1 ./member 2>&1 | tail -n 3 | cut -c1-300
