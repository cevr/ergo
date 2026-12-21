export CI=1
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || { echo BUILD FAILED; exit 3; }
(cd compiler && ../bin/ergo test --fresh -j 2 -k '^ActorInboxIsFirstComeFirstServed$' ./nb2/interp) > /tmp/r2-law.log 2>&1; echo "LAW exit $? :: $(tail -n 4 /tmp/r2-law.log | tr '\n' ' ' | cut -c1-500)"
(cd compiler && timeout 3000 ../bin/ergo-self verify mutants --fresh -k '^interp-actor-inbox-serves-the-newest-first$' ./nb2/interp) > /tmp/r2-mut.log 2>&1; echo "MUT exit $? :: $(tail -n 6 /tmp/r2-mut.log | tr '\n' ' ' | cut -c1-700)"
sh tmp-r2-accept.sh
echo "=== DONE"
sh tmp-r2-done.sh; echo "DONE exit $?"
