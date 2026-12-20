(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
R=$PWD
echo "== PROBE GO"; (cd std && ERGO_STD=$R/std $R/bin/ergo test --fresh -k ZzZoned ./http 2>&1 | grep -a "Zz" | grep -v ": runs:" | tail -3)
echo "== PROBE SELF"; (cd std && ERGO_STD=$R/std $R/bin/ergo-self test --fresh -j 1 -k ZzZoned ./http 2>&1 | grep -a "Zz" | tail -3)
rm std/http/zznb2probe_test.ergo
echo "== MUTANTS"; go run ./scripts/mutants -fresh -workers 2 -run '^(http-remote-origin-text-escapes-the-host|http-remote-into-origin-text-escapes-the-host)$' std/http 2>&1 | tail -8
echo "== CHECKAPPLY"; (cd std && $R/bin/ergo-self verify mutants --check-apply ./http 2>&1 | tail -3)
