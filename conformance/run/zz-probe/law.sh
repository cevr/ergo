export CI=1
R=$(pwd); B=$R/bin
cd compiler
$B/ergo fmt ./nb2/fromcheck/control.ergo | tail -1
time $B/ergo test --fresh --run TaskIsReleasedByTheScopeThatOwnsIt ./nb2/fromcheck 2>&1 | cut -c1-1500 | tail -30
cd ../conformance/run/zz-law; grep -n Exit $R/std/task/task.ergo | head; $B/ergo test --fresh . 2>&1 | cut -c1-6000;  $B/ergo-self test --fresh . 2>&1 | cut -c1-6000
cd ../zz-left; for b in $B /tmp/basebin; do $b/ergo-self test --fresh . 2>&1 | cut -c1-900;done; $B/ergo test --fresh . 2>&1 | cut -c1-900
cd ../zz-probe; echo "== interp"; /tmp/basebin/ergo-self test --fresh . 2>&1
/tmp/basebin/ergo-nb2 build -o /tmp/pb-nb . 2>&1 | head -5; echo "== native"; /tmp/pb-nb; echo nbexit $?
cd ../a-released-task-raises-its-defect; $B/ergo fmt . | tail -1
for r in $B/ergo $B/ergo-self /tmp/basebin/ergo-self; do echo "CONF $r"; $r test --fresh . 2>&1 | cut -c1-900; done
