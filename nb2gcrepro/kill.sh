R=$PWD
bin/ergo fmt compiler/nb2/fromcheck/fromcheck.ergo compiler/nb2/laws/selflaws.ergo compiler/nb2/fromcheck/globals.ergo | grep -v "already formatted"
(cd compiler && ../bin/ergo check ./nb2/fromcheck ./nb2/laws 2>&1 | grep -v "no proof" | tail -n 10)
kill() { # ledger row pkg law
  cd $R; python3 nb2gcrepro/mut.py $1 $2 apply || return
  (cd compiler && ../bin/ergo test --fresh -k "^$4\$" $3 > /tmp/k.out 2>&1; echo "MUTANT IN  $2 by $4: exit $?"; tail -n 4 /tmp/k.out | cut -c1-300)
  cd $R; python3 nb2gcrepro/mut.py $1 $2 restore
  (cd compiler && ../bin/ergo test --fresh -k "^$4\$" $3 > /tmp/k.out 2>&1; echo "MUTANT OUT $2 by $4: exit $?"; tail -n 2 /tmp/k.out | cut -c1-300)
}
kill compiler/nb2/fromcheck/testdata/mutants.json fromcheck-lowered-pending-slot-loses-by-layout ./nb2/fromcheck QueuedSlotsKeepTheirMarks
kill compiler/nb2/fromcheck/testdata/mutants.json fromcheck-drain-drops-mark ./nb2/fromcheck SecondInstanceOfOneLayoutVerifies
kill compiler/nb2/fromcheck/testdata/mutants.json fromcheck-drain-drops-mark ./nb2/fromcheck QueuedSlotsKeepTheirMarks
kill compiler/nb2/laws/testdata/mutants.json nb2-laws-member-program-lowers-pending-by-func ./nb2/laws MemberAndContextLawsVerifyALayoutSharedBody
cd $R; git status --short
