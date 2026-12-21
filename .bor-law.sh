(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 4
cd compiler || exit 3
for r in eval-borrow-chain-stops-at-a-deref eval-one-place-borrowed-twice-passes-two-copies; do ../bin/ergo-self verify mutants --fresh -k $r ./eval 2>&1 | tail -n 6; echo "MUT $r $?"; done
../bin/ergo-self verify mutants --check-apply ./eval 2>&1 | tail -n 3
