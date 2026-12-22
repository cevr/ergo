cp compiler/nativert/ergo_ref.c /tmp/good.c
sh scripts/build-ergo.sh >/dev/null 2>&1
for f in zprobe/m/*.c; do n=$(basename $f .c); [ $n = nativert-ref-waiter-blocks-its-workers-thread ] && continue; cp $f compiler/nativert/ergo_ref.c
echo "== $n"; (cd compiler && timeout 400 ../bin/ergo test --fresh --run FreestandingCTests ./nativert > /tmp/o 2>&1; echo "exit $?"; grep -a "FAIL\|law\|error:\|deadlock\|asleep" /tmp/o | cut -c1-200 | sort | uniq -c | head -8); done
cp /tmp/good.c compiler/nativert/ergo_ref.c
(cd compiler && ../bin/ergo test --fresh --run EveryParkingCallIsNamed ./nativert 2>&1 | tail -3; ../bin/ergo test --fresh --run FreestandingCTests ./nativert 2>&1 | tail -3)
go run ./scripts/mutants -fresh -workers 2 -run '^nativert-ref-stop-cuts-a-waiter$' ./compiler/nativert 2>&1 | grep "killed\|judged\|invalid" | head
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo-self verify mutants --check-apply ./nativert); echo "apply $?"
bin/ergo-self verify hygiene --root .; echo "hygiene $?"
rm -f compiler/nativert/*_bin; true
