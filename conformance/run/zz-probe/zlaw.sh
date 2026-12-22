export CI=1
R=$(pwd); B=$R/bin
cd conformance/run/zz-rel; $B/ergo build -fallback=on -o /tmp/rel . 2>&1 | head -20; echo "GO"; /tmp/rel; echo "exit $?"
for b in /tmp/basebin $B; do $b/ergo-nb2 build -o /tmp/reln . 2>&1 | head -5; echo "NATIVE $b"; /tmp/reln; echo "exit $?"; done
cd ../zz-lawm; $B/ergo build -fallback=on -o /tmp/lm . 2>&1 | grep -v '^{' | head; for i in 1 2 3; do timeout 60 /tmp/lm > /tmp/lm.$i 2>&1; echo "go $? cells $(grep -c got /tmp/lm.$i)"; awk '$5!=$7' /tmp/lm.$i | head -12; done
$B/ergo-nb2 build -o /tmp/lmn . 2>&1 | head -4; timeout 60 /tmp/lmn > /tmp/lmn.o 2>&1; echo "native $? cells $(grep -c got /tmp/lmn.o)"; awk '$5!=$7' /tmp/lmn.o | head -70
cd $R/compiler; $B/ergo fmt ./nb2/fromcheck/control.ergo ./nb2/interp/tasks.ergo | tail -1
$B/ergo test --fresh --run StopKeepsTheDefectAnUnwindRaises ./nb2/interp 2>&1 | tail -5
$B/ergo test --fresh --run TaskIsReleasedByTheScopeThatOwnsIt ./nb2/fromcheck 2>&1 | tail -5
$B/ergo-self verify mutants --check-apply ./nb2/fromcheck 2>&1 | tail -4;  $B/ergo-self verify mutants --check-apply ./nb2/interp 2>&1 | tail -4
$B/ergo-self verify mutants --help 2>&1 | head -20
