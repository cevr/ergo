systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s go test -count=1 -timeout 0 -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck
