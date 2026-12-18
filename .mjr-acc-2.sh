systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./mutants ./cmd/ergo'
