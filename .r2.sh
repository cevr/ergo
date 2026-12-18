set +e
bin/ergo fmt compiler/cmd/ergo/mutants_cmd.ergo
git grep -q '"mutants-refute-verdict-inverted"' -- compiler/cmd/ergo/testdata/mutants.json && git grep -q '"hygiene-ledger-refute-killer-missing-accepted"' -- compiler/hygiene/testdata/mutants.json && systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --fresh -k ":mutants-refute-verdict-inverted " ./cmd/ergo && ../bin/ergo-self verify mutants --fresh -k "hygiene-ledger-refute-killer-missing-accepted" ./hygiene' > /tmp/opencode/d2.out 2>&1; echo DONE-EXIT=$?; grep -E '^summary' /tmp/opencode/d2.out
cd compiler
../bin/ergo-self verify mutants --fresh -k ":cmd-ergo-mutants-fixture-survivor-counts-killed " ./cmd/ergo 2>&1 | grep -E '^summary'
../bin/ergo-self verify mutants --check-apply ./cmd/ergo 2>&1 | tail -n 2
cd ..
bin/ergo-self verify hygiene --root . > /tmp/opencode/hy2.out 2>&1; echo HYG-EXIT=$?; grep -E 'compiler/(cmd/ergo|hygiene)' /tmp/opencode/hy2.out | head; tail -n 4 /tmp/opencode/hy2.out | cut -c1-300
go run ./scripts/mutants -check-apply internal/stage0/stdlib > /tmp/opencode/a2.out 2>&1; echo ACC1=$?; tail -n 1 /tmp/opencode/a2.out
go run ./scripts/residue > /tmp/opencode/a3.out 2>&1; echo ACC2=$?; tail -n 2 /tmp/opencode/a3.out | cut -c1-200
rm -f .r2.sh
