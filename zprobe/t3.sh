(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 9
echo "--- p10 self"; (cd zprobe/p10 && ../../bin/ergo-self test . 2>&1 | grep -v 'ratchet\|not run')
echo "--- p7 self (member pin now)"; (cd zprobe/p7 && ../../bin/ergo-self test . 2>&1 | grep -v 'ratchet\|not run' | tail -4)
echo "--- stage0 row"; go run ./scripts/mutants -fresh -workers 2 -run '^stage0-law-clause-admitted-unchecked$' ./internal/stage0/check 2>&1 | tail -4
