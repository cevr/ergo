echo "== ACCEPT 1"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nativert && ../bin/ergo fmt --check ./nativert && ../bin/ergo test --fresh -j 2 ./nativert ./nativeabi'
echo "ACCEPT 1 EXIT $?"
echo "== ACCEPT 2"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./nativert'
echo "ACCEPT 2 EXIT $?"
echo "== ACCEPT 3"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3600s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root .'
echo "ACCEPT 3 EXIT $?"
echo "== ACCEPT 4"
systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go run ./scripts/residue
echo "ACCEPT 4 EXIT $?"
echo "== ACCEPT 5"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s sh compiler/nativert/prebuilt.sh --check
echo "ACCEPT 5 EXIT $?"
echo "== ACCEPT 6"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3000s go test -count=1 -timeout 0 -run '^(TestSealingIsTheVisibilityRule|TestStdOperationTypesHaveLaws|TestExternArgumentClauses|TestStdExternCallersHoldAuthority|TestStdHostProvidersHaveAuthority)$' ./internal/stage0/check ./internal/stage0/stdlib
echo "ACCEPT 6 EXIT $?"
echo "== ACCEPT 7"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go test -count=1 -timeout 0 -run '^TestNativeExternRowsResolve$' ./std
echo "ACCEPT 7 EXIT $?"
echo "== ACCEPT 8"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s sh -c 'go test -count=1 -timeout 0 -run "^TestStdSnapshotIsCurrent\$" ./internal/stage0front -update-std-snapshot; e=$?; git checkout -q -- internal/stage0front/stdsnap internal/stage0front/stdsnap_gen.go; exit $e'
echo "ACCEPT 8 EXIT $?"
