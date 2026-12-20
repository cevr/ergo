R=$PWD
kill() { # ledger row pkg law
  cd $R; python3 nb2gcrepro/mut.py $1 $2 apply || return
  (cd compiler && ../bin/ergo test --fresh -k "^$4\$" $3 > /tmp/k.out 2>&1; echo "MUTANT IN  $2 by $4: exit $?"; tail -n 3 /tmp/k.out | cut -c1-300)
  cd $R; python3 nb2gcrepro/mut.py $1 $2 restore
}
kill compiler/nb2/fromcheck/testdata/mutants.json fromcheck-drain-drops-mark ./nb2/fromcheck QueuedSlotsKeepTheirMarks
echo "== at the base: the old drain row by its old killer"
git diff HEAD~1 HEAD -- compiler/nb2 > /tmp/fix.patch; git apply -R /tmp/fix.patch || exit 4
sed -i 's/ByLayout: pb.funcs\[w.at\].ByLayout} \/\/ touched for NB2-SPIKE/ByLayout: false} \/\/ touched for NB2-SPIKE/' compiler/nb2/fromcheck/fromcheck.ergo
grep -c "ByLayout: false} // touched" compiler/nb2/fromcheck/fromcheck.ergo
(cd compiler && ../bin/ergo test --fresh -k "^SecondInstanceOfOneLayoutVerifies\$" ./nb2/fromcheck 2>&1 | tail -n 2; echo "base mutant in: exit")
git checkout -q -- compiler/nb2 && git apply /tmp/fix.patch || exit 5
git status --short | head
