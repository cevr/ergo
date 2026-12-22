sh scripts/build-ergo.sh >/dev/null 2>&1
cp compiler/nativert/ergo_ref.c /tmp/good.c
cd compiler/nativert
for n in self-use-waits-for-itself self-get-says-deadlock; do cp ../../zprobe/m/nativert-ref-$n.c ergo_ref.c; echo "== $n"; timeout -k 5 90 make test-ref 2>&1 | grep -v "^cc" | tail -5; done
pkill -f ergo_ref_test_ ; cp /tmp/good.c ergo_ref.c; rm -f *_bin; cd ../..
go run ./scripts/mutants -fresh -workers 2 -run '^nativert-ref-(self-use-waits-for-itself|self-get-says-deadlock)$' ./compiler/nativert 2>&1 | grep "killed\|judged\|invalid" | head
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo-self verify mutants --check-apply ./nativert); echo "apply $?"
bin/ergo-self verify hygiene --root .; echo "hygiene $?"
rm -f compiler/nativert/*_bin; true
