(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
for m in interp-hosttape-accept-before-a-close-is-a-mismatch interp-hosttape-any-next-entry-waits; do echo "== $m"; (cd compiler && ../bin/ergo-self verify mutants --fresh -k "^$m$" ./nb2/interp 2>&1 < /dev/null | cut -c1-300 | tail -4); done
(cd compiler && timeout 5400 ../bin/ergo test ./nb2/interp > /tmp/f 2>&1 < /dev/null; echo "interp tests exit $?"; grep -a -E '^(FAIL|error|PASS|REFUSED)|panic' /tmp/f | cut -c1-400 | tail -12)
(cd compiler && CI=1 ../bin/ergo lint ./nb2/fromcheck ./nb2/interp; echo "lint exit $?") 2>&1 | tail -6
(cd std && CI=1 ../bin/ergo lint ./http; echo "lint exit $?") 2>&1 | tail -6
sh dialfacts/cmp.sh
