set +e
{ ! git grep -n '"fs-entry-law-ignores-dir-mismatch"' -- internal/stage0/stdlib/testdata/mutants.json; } && git grep -q '"fs-entry-law-ignores-dir-mismatch"' -- std/fs/testdata/mutants.json && systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd std && ../bin/ergo-self verify mutants --fresh -k ":fs-entry-law-ignores-dir-mismatch " ./fs' > /tmp/opencode/lawmut.out 2>&1; rc=$?; tail -n 3 /tmp/opencode/lawmut.out | cut -c1-200; [ $rc -eq 0 ] && grep -E -q '^mutants: 1 killed \([0-9]+ cached\), 0 survived, 0 invalid, 0 unjudged' /tmp/opencode/lawmut.out
echo DONE-EXIT=$?
grep -E '^summary' /tmp/opencode/lawmut.out
(cd std && ../bin/ergo-self verify mutants --check-apply ./fs 2>&1 | tail -n 1)
go run ./scripts/mutants -check-apply internal/stage0/stdlib > /tmp/opencode/ca.out 2>&1; echo ACC2=$?; tail -n 1 /tmp/opencode/ca.out
bin/ergo-self verify hygiene --root . > /tmp/opencode/hy4.out 2>&1; echo HYG-EXIT=$?; tail -n 4 /tmp/opencode/hy4.out | cut -c1-300
go run ./scripts/residue > /tmp/opencode/res.out 2>&1; echo ACC3=$?; tail -n 2 /tmp/opencode/res.out | cut -c1-200
(cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./cmd/ergo > /dev/null && ../bin/ergo test --fresh -j 2 ./cmd/ergo) > /tmp/opencode/a1.out 2>&1; echo ACC1=$?; grep -E '^FAIL' /tmp/opencode/a1.out | cut -c1-250 | head
rm -f .r4.sh
