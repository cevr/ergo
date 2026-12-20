set -u
gofmt -w scripts/gate/taskgate_test.go; echo "gofmt-l: $(gofmt -l scripts/gate)"
go vet ./scripts/gate >/tmp/vet.txt 2>&1; echo "VET $?"; tail -3 /tmp/vet.txt
go test -count=1 -timeout 20m -run 'TestTaskGate' ./scripts/gate; echo "TASKGATE-TEST $?"
go run ./scripts/mutants -fresh -workers 2 -run '^taskgate-example-(step-unlisted|listed-without-step)$' ./scripts/gate 2>&1 | tail -5; echo "MUTANTS $?"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo); echo "SELFBUILD $?"
bin/ergo-self verify hygiene --root . 2>&1 | tail -3; echo "HYGIENE $?"
bin/ergo-self verify mutants --check-apply ./scripts/gate 2>&1 | tail -3; echo "CHECKAPPLY $?"
( { grep -q -E 'verify cases' ergo.work || { echo 'task gate runs no example through ergo verify cases: the examples tier exists only in Go (scripts/examples)'; exit 1; }; } && { ! git grep -q -E -e 'go run \./scripts/examples( |$)' -- ergo.work || { echo 'task gate still runs the Go examples runner for the Ergo legs'; exit 1; }; } ); echo "DONE-EXIT $?"
t0=$(date +%s); bin/ergo-self task gate-examples 2>&1 | tail -6; echo "GATE-EXAMPLES-COLD $? $(( $(date +%s)-t0 ))s"
t0=$(date +%s); bin/ergo-self task gate-examples 2>&1 | tail -6; echo "GATE-EXAMPLES-WARM $? $(( $(date +%s)-t0 ))s"
