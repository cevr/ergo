sh -c './scripts/gate.sh' > .s0c-gate.log 2>&1; echo "GATE exit $?"; grep -E '^gate: (FAILED|ok|passed)|^gate: .*: (signal|exit status)' .s0c-gate.log | cut -c1-200 | head -40; tail -2 .s0c-gate.log | cut -c1-1500; rm -f .s0c-gate.log
go run ./scripts/residue > .s0c-r.log 2>&1; echo "RESIDUE exit $?"; tail -1 .s0c-r.log; rm -f .s0c-r.log
