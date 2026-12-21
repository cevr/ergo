R=$(pwd)
B=$(mktemp -d /tmp/fltbase.XXXXXX)
git archive 731b4cb84ac72eefc810875ee8e1cffbc9fced58 | tar -x -C "$B"
(cd "$B" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 4
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
for side in base head; do
  if [ $side = base ]; then T=$B; else T=$R; fi
  s=$(date +%s)
  (cd $T/modules/orchestrate && ERGO_STD=$T/std timeout 600 $T/bin/ergo-self test --fresh -j 1 -k '^ServiceHandlesFaultyStoreCleanly$' ./memory 2>&1 | tail -n 3 | cut -c1-300); echo "SIDE $side rc $? secs $(( $(date +%s) - s ))"
  s=$(date +%s)
  (cd $T/modules/orchestrate && ERGO_STD=$T/std timeout 900 $T/bin/ergo-self check ./memory 2>&1 | tail -n 2 | cut -c1-200); echo "CHECK $side secs $(( $(date +%s) - s ))"
done
