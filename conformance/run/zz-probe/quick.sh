export CI=1
R=$(pwd); B=$R/bin
(cd conformance/run/zz-law; $B/ergo-self test --fresh . 2>&1 | cut -c1-3000)
cd conformance/run/a-released-task-raises-its-defect; $B/ergo fmt . | tail -1; $B/ergo lint . 2>&1 | tail -5; for r in $B/ergo $B/ergo-self /tmp/basebin/ergo-self; do echo "CONF $r"; $r test --fresh . 2>&1 | cut -c1-900; done
cd $R/compiler; $B/ergo fmt ./nb2/fromcheck/control.ergo | tail -1
