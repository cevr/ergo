export CI=1
R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || { echo BUILD FAILED; exit 9; }
cd $R/compiler
for r in fromcheck-types-row-value-first-member fromcheck-types-row-value-two-as-one fromcheck-match-own-type-never-matches; do
  ../bin/ergo-self verify mutants --fresh -k "$r" ./nb2/fromcheck > /tmp/m.log 2>&1; echo "MUT $r exit $?"; tail -n 3 /tmp/m.log | cut -c1-300
done
cd $R/std && ../bin/ergo-self test --fresh -k 'FailedIsExit$' ./actor > /tmp/fa.log 2>&1; echo "ACTOR exit $?"; grep -a "FailedIsExit" /tmp/fa.log | cut -c1-700 | head -3
cd $R/std && ../bin/ergo-self test --fresh -k 'AgreesWithFindsTheFirstDifferentReturn$' ./testing > /tmp/ft.log 2>&1; echo "TESTING exit $?"; grep -a "AgreesWithFindsTheFirstDifferentReturn" /tmp/ft.log | cut -c1-500 | head -3
cd $R/compiler && ../bin/ergo check ./... > /tmp/c.log 2>&1; echo "CHECK exit $?"; tail -n 2 /tmp/c.log | cut -c1-300
cd $R && git status --short
