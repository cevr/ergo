R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
echo "== fromcheck tests"; (cd compiler && timeout 5400 ../bin/ergo test ./nb2/fromcheck > /tmp/f 2>&1 < /dev/null; echo "exit $?"; grep -a -E '^(FAIL|error|PASS|REFUSED)|panic' /tmp/f | cut -c1-400 | tail -20)
for m in http-send-a-refused-dial-is-reported-as-a-transport-failure http-fetch-a-refused-dial-is-reported-as-a-transport-failure http-every-dial-failure-is-a-refusal; do echo "== $m"; (cd std && ../bin/ergo-self verify mutants --fresh -k "^$m$" ./http 2>&1 < /dev/null | cut -c1-300 | tail -4); done
for m in fromcheck-extern-body-closer-never-closed fromcheck-extern-body-moved-closed-by-its-giver fromcheck-extern-body-without-closer-closed fromcheck-extern-body-operation-moves-it fromcheck-extern-body-close-not-stored; do echo "== $m"; (cd compiler && ../bin/ergo-self verify mutants --fresh -k "^$m$" ./nb2/fromcheck 2>&1 < /dev/null | cut -c1-300 | tail -4); done
(cd std && ../bin/ergo-self verify mutants --check-apply ./http; echo "exit $?") 2>&1 | tail -2
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck; echo "exit $?"; ../bin/ergo-self verify mutants --check-apply ./nb2/interp; echo "exit $?") 2>&1 | tail -4
true
