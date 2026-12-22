R=$PWD
bin/ergo fmt std/http/sendnative.ergo
(cd std && ../bin/ergo test -k 'ARefusedDialIsRefusedAsGo|SendAgreesWithGoOverLoopback' ./http) 2>&1 | grep -a -v 'runs: ' | cut -c1-300 | tail -15; 
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
(cd std && ERGO_STD=$R/std CI=1 ../bin/ergo-self test --emitted --fresh -k 'ARefusedDialIsRefusedAsGo' ./http) 2>&1 | cut -c1-300 | tail -8
go run ./scripts/mutants -fresh -workers 2 -run '^http-send-a-refused-dial-is-reported-as-a-transport-failure$' std/http 2>&1 | tail -8
(cd std && ../bin/ergo-self verify mutants --check-apply ./http) 2>&1 | tail -3
(cd dialfacts && ERGO_STD=$R/std CI=1 $R/bin/ergo-self build --emitted --output /tmp/f-img ./cmd/facts 2>&1 | tail -4; ERGO_STD=$R/std $R/bin/ergo-self build --help | head -30; find . /tmp -maxdepth 2 -newer run.sh -type f | head; for x in /tmp/f-img ./facts; do [ -f $x ] && timeout 60 $x; done)
true
