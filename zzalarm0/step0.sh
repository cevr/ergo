cd zzalarm0
(cd ../compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
echo "== go route test"; ../bin/ergo test --fresh . 2>&1 | tail -15
echo "== go route run"; ERGO_FALLBACK=on timeout 120 ../bin/ergo run . 2>&1 | tail -5
echo "== self test"; ../bin/ergo-self test --fresh . 2>&1 | tail -15
echo "== self run"; timeout 120 ../bin/ergo-self run . 2>&1 | tail -5
echo end
