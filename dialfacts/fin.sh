R=$PWD
bin/ergo fmt compiler/nb2/fromcheck/control.ergo std/http/sendnative.ergo std/http/fetchremotenative.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
echo "== http, Go route"; (cd std && timeout 1500 ../bin/ergo test ./http > /tmp/g 2>&1 < /dev/null; echo "exit $?"; grep -a -E '^(FAIL|error|PASS|REFUSED)|Refusal|Refused|panic' /tmp/g | cut -c1-400 | tail -20)
echo "== http, ergo-self test"; (cd std && ERGO_STD=$R/std CI=1 timeout 1500 ../bin/ergo-self test --fresh -k 'SendAgreesWithGoOverLoopback|ARefusedDialIsRefusedAsGo|AFetchNothingListensForIsRefusedAsGo|OnlyARefusedConnectIsARefusal' ./http 2>&1 < /dev/null | grep -a -v 'replay:' | cut -c1-400 | tail -12)
echo "== http, emitted"; (cd std && ERGO_STD=$R/std CI=1 timeout 1500 ../bin/ergo-self test --emitted --fresh -k 'SendAgreesWithGoOverLoopback|ARefusedDialIsRefusedAsGo|AFetchNothingListensForIsRefusedAsGo|OnlyARefusedConnectIsARefusal' ./http 2>&1 < /dev/null | grep -a -v 'replay:' | cut -c1-400 | tail -12)
echo "== images"; cd dialfacts; export ERGO_STD=$R/std CI=1
for c in facts forms; do $R/bin/ergo-self build -o /tmp/i-$c ./cmd/$c 2>&1 | tail -5; timeout 60 /tmp/i-$c; echo "$c image exit $?"; done
cd $R; unset CI ERGO_STD
true
