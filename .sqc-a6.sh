set +e
sh .sqc-done.sh > /tmp/done.log 2>&1; echo "DONE exit $?"; tail -20 /tmp/done.log | cut -c1-300
echo "== accept 6"
go run ./scripts/mutants -check-touched bd51a4b56048e4c6c5e384191411713e5f3e8f47 modules/sqlite > /tmp/a6.log 2>&1; echo "A6 exit $?"
f=$(grep -o '/data/home/.cache/ergo-mutants/red/[^ )]*' /tmp/a6.log | head -1); echo "file $f"; head -c 2500 "$f"
