t() { n=$1; shift; "$@" > /tmp/acc.$n 2>&1; echo "== accept $n exit $?"; tail -8 /tmp/acc.$n | cut -c1-400; }
sh scripts/build-ergo.sh >/dev/null 2>&1; echo "build $?"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo); echo "self $?"
t ref make -C compiler/nativert test-ref test-ref-asan test-ref-freestanding test-task-tsan
t apply sh -c 'cd compiler && ../bin/ergo-self verify mutants --check-apply ./nativert'
t hygiene bin/ergo-self verify hygiene --root .
t parks sh -c 'cd compiler && ../bin/ergo test --fresh --run "EveryParkingCallIsNamed|FreestandingCTests" ./nativert'
t mutants go run ./scripts/mutants -fresh -workers 2 -run '^nativert-ref-(waiter-blocks-its-workers-thread|release-wakes-no-waiter|stop-cuts-a-waiter|defect-keeps-the-hold|self-use-waits-for-itself|waiter-goes-ahead-of-the-line|self-get-says-deadlock|timeline-keeps-lock-on-unwind)$' ./compiler/nativert
grep -i "kill\|judged\|surviv\|deadline" /tmp/acc.mutants | cut -c1-300 | head -40
t residue go run ./scripts/residue
t agree sh compiler/nb2/nb2agree.sh $(mktemp -d)/r
grep "ref\(cont\|wait\|self\|cross\)\|agree \|known found" /tmp/acc.agree | cut -c1-300
sh zprobe/done.sh
rm -f compiler/nativert/*_bin
true
