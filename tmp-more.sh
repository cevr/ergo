top=$(pwd)
rm -r /tmp/opencode/base 2>/dev/null; mkdir -p /tmp/opencode/base
git archive ac018758dd649ff078e491a811c59488fd37f661 | tar -x -C /tmp/opencode/base
(cd /tmp/opencode/base && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k 'ConformFindsTheFirstRejectedStep' ./cmd/ergo 2>&1 | grep -a -E '^(ok|FAIL|PASS)' | cut -c1-250); echo "BASE-CONFORM done"
cd "$top/compiler"
(../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
../bin/ergo-self verify mutants --check-apply ./cmd/ergo | tail -n 2
../bin/ergo-self verify mutants --check-apply ./nb2/laws | tail -n 2
../bin/ergo verify mutants --fresh -k '^(cmd-ergo-test-second-tier-never-asked|cmd-ergo-test-second-tier-reruns-decided)$' ./cmd/ergo | tail -n 4
../bin/ergo verify mutants --fresh -k '^nb2-laws-asserts-run-unfiltered$' ./nb2/laws | tail -n 3
