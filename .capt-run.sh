set -u
o=$(mktemp /tmp/capt-o.XXXXXX)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
cd compiler
for k in ":r4-capture-local-frame " ":r4-capture-call-operand " ":diag-captures-own-operand-not-escaping"; do
  ../bin/ergo-self verify mutants --fresh -k "$k" ./check/diag > "$o" 2>&1; echo "=== judge $k exit $?"; tail -n 3 "$o" | cut -c1-300
done
../bin/ergo-self verify mutants --check-apply ./check/diag > "$o" 2>&1; echo "=== check-apply exit $?"; tail -n 4 "$o" | cut -c1-300
cd ..
bin/ergo-self verify hygiene --root . > "$o" 2>&1; echo "=== hygiene exit $?"; grep -n "check/diag" "$o" | head; tail -n 8 "$o" | cut -c1-300
