set -u
echo "== DONE"
sh tmp-done.cmd; echo "DONE-EXIT $?"
echo "== ACCEPT 1"
( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3000s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/atlas && ../../bin/ergo lint ./envwire && ../../bin/ergo lint ./instabox && ../../bin/ergo lint ./reconcile && ../../bin/ergo fmt --check ./... && ../../bin/ergo test --fresh -j 2 ./envwire ./instabox ./reconcile' ) > /tmp/acc1.log 2>&1; echo "ACCEPT-1-EXIT $?"
grep -a -E "FAIL|error|warning|^ok law (Wire|Service|Environments)" /tmp/acc1.log | cut -c1-220 | head -15; tail -n 3 /tmp/acc1.log | cut -c1-300
echo "== ACCEPT 2"
( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3600s sh -c 'cd modules/atlas && ../../bin/ergo check ./...' ) > /tmp/acc2.log 2>&1; echo "ACCEPT-2-EXIT $?"
grep -a -E "FAIL|error|warning|^ok law (Wire|Service|Environments)" /tmp/acc2.log | cut -c1-220 | head -15; tail -n 3 /tmp/acc2.log | cut -c1-300
echo "== ACCEPT 3"
( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3000s sh -c 'cd examples/atlas && ../../bin/ergo check ./... && ../../bin/ergo fmt --check ./... && ../../bin/ergo test --fresh -j 2 ./...' ) > /tmp/acc3.log 2>&1; echo "ACCEPT-3-EXIT $?"
grep -a -E "FAIL|error|warning|^ok law (Wire|Service|Environments)" /tmp/acc3.log | cut -c1-220 | head -15; tail -n 3 /tmp/acc3.log | cut -c1-300
echo "== ACCEPT 4"
( systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go run ./scripts/residue ) > /tmp/acc4.log 2>&1; echo "ACCEPT-4-EXIT $?"
grep -a -E "FAIL|error|warning|^ok law (Wire|Service|Environments)" /tmp/acc4.log | cut -c1-220 | head -15; tail -n 3 /tmp/acc4.log | cut -c1-300
