sh scripts/build-ergo.sh >/dev/null 2>&1
go run ./scripts/mutants -fresh -workers 2 -run '^nativert-ref-self-get-says-deadlock$' ./compiler/nativert 2>&1 | grep "killed\|judged\|invalid" | head
rm -f compiler/nativert/*_bin; true
