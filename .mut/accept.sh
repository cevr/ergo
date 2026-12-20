set -u
R=$PWD
cd "$R"
echo "=== ACCEPT 1"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval && ../bin/ergo test --fresh -j 2 ./eval' > /tmp/acc1.log 2>&1
echo "ACCEPT 1 exit $?"
tail -n 6 /tmp/acc1.log | cut -c1-250
cd "$R"
echo "=== ACCEPT 2"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./eval' > /tmp/acc2.log 2>&1
echo "ACCEPT 2 exit $?"
tail -n 6 /tmp/acc2.log | cut -c1-250
cd "$R"
echo "=== ACCEPT 3"
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3600s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root .' > /tmp/acc3.log 2>&1
echo "ACCEPT 3 exit $?"
tail -n 6 /tmp/acc3.log | cut -c1-250
cd "$R"
echo "=== ACCEPT 4"
systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go run ./scripts/residue > /tmp/acc4.log 2>&1
echo "ACCEPT 4 exit $?"
tail -n 6 /tmp/acc4.log | cut -c1-250
cd "$R"
echo "=== ACCEPT 5"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3000s go test -count=1 -timeout 0 -run '^(TestSealingIsTheVisibilityRule|TestStdOperationTypesHaveLaws|TestExternArgumentClauses|TestStdExternCallersHoldAuthority|TestStdHostProvidersHaveAuthority)$' ./internal/stage0/check ./internal/stage0/stdlib > /tmp/acc5.log 2>&1
echo "ACCEPT 5 exit $?"
tail -n 6 /tmp/acc5.log | cut -c1-250
cd "$R"
echo "=== ACCEPT 6"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go test -count=1 -timeout 0 -run '^TestNativeExternRowsResolve$' ./std > /tmp/acc6.log 2>&1
echo "ACCEPT 6 exit $?"
tail -n 6 /tmp/acc6.log | cut -c1-250
cd "$R"
echo "=== ACCEPT 7"
systemd-run --user --scope -q -p MemoryMax=14G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s sh -c 'go test -count=1 -timeout 0 -run "^TestStdSnapshotIsCurrent\$" ./internal/stage0front -update-std-snapshot; e=$?; git checkout -q -- internal/stage0front/stdsnap internal/stage0front/stdsnap_gen.go; exit $e' > /tmp/acc7.log 2>&1
echo "ACCEPT 7 exit $?"
tail -n 6 /tmp/acc7.log | cut -c1-250
cd "$R/compiler"
echo "=== check-apply cmd/ergo"
../bin/ergo-self verify mutants --check-apply ./cmd/ergo 2>&1 | tail -n 3
cd "$R"
for r in cmd-ergo-test-extern-bodies-keep-every-row cmd-ergo-test-rows-not-passed; do echo "=== fresh $r"; go run ./scripts/mutants -fresh -workers 2 -run "^$r\$" compiler/cmd/ergo 2>&1 | tail -n 4; done
