systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s sh -c 'go run ./scripts/mutants -check-apply compiler/check/diag'
