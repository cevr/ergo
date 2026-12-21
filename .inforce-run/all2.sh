R0=$PWD
{
cd "$R0"; ( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/fromcheck && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck' ) > /tmp/acc1.log 2>&1; echo "ACCEPT 1 exit $?"; tail -n 4 /tmp/acc1.log | cut -c1-300 | sed 's/^/  acc1: /'
cd "$R0"; ( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck' ) > /tmp/acc2.log 2>&1; echo "ACCEPT 2 exit $?"; tail -n 4 /tmp/acc2.log | cut -c1-300 | sed 's/^/  acc2: /'
cd "$R0"; ( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3600s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root .' ) > /tmp/acc3.log 2>&1; echo "ACCEPT 3 exit $?"; tail -n 4 /tmp/acc3.log | cut -c1-300 | sed 's/^/  acc3: /'
cd "$R0"; KBH_PKG=nb2/fromcheck; KBH_ROWS="fromcheck-inforce-refused fromcheck-inforce-bundle-zero"; export KBH_PKG KBH_ROWS; sh "$R0/.inforce-run/kbh.sh" 2>&1 | grep -a KBH | cut -c1-300
cd "$R0"; sh "$R0/.inforce-run/done.sh"; echo "DONE exit $?"
cd "$R0"; sh "$R0/.inforce-run/counts.sh"

} > "$R0/.inforce-run/full.txt" 2>&1
grep -a -E 'ACCEPT|acc[0-9]:|KBH|DONE|COUNT|LINE (base|self) ./http|still there|no ok line|a panic|PKGEXIT|FAILED' "$R0/.inforce-run/full.txt" | cut -c1-400 > "$R0/.inforce-run/out.txt"
cat "$R0/.inforce-run/out.txt" | head -80
