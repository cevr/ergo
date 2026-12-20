R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 1
cd examples/datafiles
echo "== judge go"; $R/bin/ergo verify mutants --fresh . 2>&1 | tail -10
echo "== check-apply"; $R/bin/ergo-self verify mutants --check-apply . 2>&1 | tail -2
echo "== self check"; ERGO_STD=$R/std $R/bin/ergo-self check ./... 2>&1 | tail -3
echo "== self test"; ERGO_STD=$R/std $R/bin/ergo-self test ./... 2>&1 | grep -v "^ok\|^package\|^PASS" | head -20
echo "== self cases"; ERGO_STD=$R/std $R/bin/ergo-self verify cases ./cmd/datafiles --cases cases 2>&1 | tail -2
echo "== steps"; for p in ./cmd/datafiles ./deploy ./fleet ./notes; do ERGO_LAWCACHE=off $R/bin/ergo inspect mappers $p 2>&1 | grep "^mapper"; done | sort -u
