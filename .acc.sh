set -u
go test -count=1 -timeout 30m ./scripts/examples > /tmp/e.txt 2>&1; e=$?; tail -2 /tmp/e.txt; echo "EXAMPLES-TEST $e"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null 2>&1
bin/ergo-self task gate --help 2>&1 | grep -i -E 'tier|usage' | head -3
t0=$(date +%s); bin/ergo-self task gate > /tmp/tg.txt 2>&1; e=$?; grep -E 'gate-example|passed|failed|FAIL' /tmp/tg.txt | cut -c1-250 | tail -20; echo "TASK-GATE $e $(( $(date +%s)-t0 ))s"
