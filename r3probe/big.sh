set +e
R=$(pwd)
echo "=== KBH"; sh r3probe/vmkbh.sh 2>&1 | grep -a "KBH" | tail -12
echo "=== DONE"; sh r3probe/vmdone.sh; echo "DONE-EXIT $?"
echo "=== OWNEDRETURN"; (cd examples/model-paths/probe && ERGO_STD="$R/std" CI=1 "$R/bin/ergo-self" test --fresh -j 1 ./ownedreturn) 2>&1 | grep -a -E "StaysOpen|Returned|ok |FAIL|REFUSED" | cut -c1-300
echo "=== ACCEPT 1"; ( timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo lint ./nb2/interp && ../bin/ergo lint ./nb2/laws && ../bin/ergo fmt --check ./nb2/fromcheck ./nb2/interp ./nb2/laws && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck ./nb2/interp ./nb2/laws' ) > /tmp/acc1.log 2>&1; echo "ACCEPT 1 EXIT $?"; tail -n 4 /tmp/acc1.log | cut -c1-300
echo "=== ACCEPT 2"; ( timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck' ) > /tmp/acc2.log 2>&1; echo "ACCEPT 2 EXIT $?"; tail -n 4 /tmp/acc2.log | cut -c1-300
echo "=== ACCEPT 3"; ( timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/interp' ) > /tmp/acc3.log 2>&1; echo "ACCEPT 3 EXIT $?"; tail -n 4 /tmp/acc3.log | cut -c1-300
echo "=== ACCEPT 4"; ( timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/laws' ) > /tmp/acc4.log 2>&1; echo "ACCEPT 4 EXIT $?"; tail -n 4 /tmp/acc4.log | cut -c1-300
echo "=== ACCEPT 5"; ( timeout 3600s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root .' ) > /tmp/acc5.log 2>&1; echo "ACCEPT 5 EXIT $?"; tail -n 4 /tmp/acc5.log | cut -c1-300
echo "=== ACCEPT 6"; ( timeout 1800s go run ./scripts/residue ) > /tmp/acc6.log 2>&1; echo "ACCEPT 6 EXIT $?"; tail -n 4 /tmp/acc6.log | cut -c1-300
exit 0
