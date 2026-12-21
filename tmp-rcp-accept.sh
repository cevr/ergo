sed -n 570,600p /tmp/rcp-g.log | cut -c1-120 | cat -A | cut -c1-130
gofmt -w internal/stage0/check internal/stage0/eval
go test -count=1 -timeout 0 -run '^(TestTiersAgree|TestPinsAndRowsRunAsCases|TestShrinkReachesLeast)$' ./internal/stage0/eval > /tmp/rcp-g.log 2>&1; tail -5 /tmp/rcp-g.log | cut -c1-500; grep -a -n 'tiers_test.go:' /tmp/rcp-g.log
go run ./scripts/mutants --help 2>&1 | head -5
