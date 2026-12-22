R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
cd $R/compiler
timeout 900 ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 3
for r in recursive-decode-stops-a-level-early recursive-encode-stops-a-level-early recursive-decoder-keyed-by-name recursive-encoder-keyed-by-name recursive-cycle-found-only-in-place recursive-pair-edge-dropped pair-encode-drops-call; do
  date; timeout 2400 ../bin/ergo-self verify mutants --fresh -k "^fromcheck-codec-$r\$" ./nb2/fromcheck 2>&1 | tail -n 4 | cut -c1-500
done; date
