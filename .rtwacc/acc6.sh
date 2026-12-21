systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go test -count=1 -timeout 0 -run '^TestNativeExternRowsResolve$' ./std
