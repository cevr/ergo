export CI=1
R=$PWD
A=$R/.k18/accept.lines
for r in fromcheck-types-row-value-first-member fromcheck-types-row-value-two-as-one fromcheck-match-own-type-never-matches; do
  go run ./scripts/mutants -fresh -workers 2 -run "^$r\$" compiler/nb2/fromcheck > /tmp/m.log 2>&1; echo "MUT $r exit $?"; tail -n 3 /tmp/m.log | cut -c1-300
done
for i in 1 2 3 4 5 6 7; do
  cd $R; sh -c "$(sed -n "$i"p $A)" > /tmp/a.log 2>&1; echo "ACCEPT$i exit $?"; tail -n 3 /tmp/a.log | cut -c1-300
done
cd $R; git status --short
cd $R; sh .k18/done.cmd; echo "DONE exit $?"
cd $R/std && ../bin/ergo-self test --fresh -k 'FailedIsExit$' ./actor > /tmp/fa.log 2>&1; echo "ACTOR exit $?"; grep -a -E "FailedIsExit|^ok|^FAIL|^REFUSED" /tmp/fa.log | cut -c1-400 | head
cd $R && git status --short
