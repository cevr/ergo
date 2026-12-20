# accept lines and the Done, each with its exit code
echo "=== accept 1"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/fromcheck && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck' > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 1 exit $e"
echo "=== accept 2"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck' > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 2 exit $e"
echo "=== accept 3"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./nb2/laws && ../bin/ergo fmt --check ./nb2/laws && ../bin/ergo test --fresh -j 2 ./nb2/laws' > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 3 exit $e"
echo "=== accept 4"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/laws' > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 4 exit $e"
echo "=== accept 5"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3600s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root .' > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 5 exit $e"
echo "=== accept 6"
systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go run ./scripts/residue > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 6 exit $e"
echo "=== accept 7"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3000s go test -count=1 -timeout 0 -run '^(TestSealingIsTheVisibilityRule|TestStdOperationTypesHaveLaws|TestExternArgumentClauses|TestStdExternCallersHoldAuthority|TestStdHostProvidersHaveAuthority)$' ./internal/stage0/check ./internal/stage0/stdlib > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 7 exit $e"
echo "=== accept 8"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go test -count=1 -timeout 0 -run '^TestNativeExternRowsResolve$' ./std > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 8 exit $e"
echo "=== accept 9"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s sh -c 'go test -count=1 -timeout 0 -run "^TestStdSnapshotIsCurrent\$" ./internal/stage0front -update-std-snapshot; e=$?; git checkout -q -- internal/stage0front/stdsnap internal/stage0front/stdsnap_gen.go; exit $e' > /tmp/acc.out 2>&1
e=$?
tail -n 4 /tmp/acc.out | cut -c1-300
echo "ACCEPT 9 exit $e"
echo "=== done"
sh nb2site-scratch/done.cmd > /tmp/acc.out 2>&1
e=$?
tail -n 8 /tmp/acc.out | cut -c1-300
echo "DONE exit $e"
