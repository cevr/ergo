export CI=1
R=$(pwd); B=$R/bin
cd compiler; $B/ergo test --fresh --run TaskIsReleasedByTheScopeThatOwnsIt ./nb2/fromcheck > /tmp/lw 2>&1 || { tail -5 /tmp/lw; exit 1; }; tail -2 /tmp/lw
$B/ergo lint ./nb2/fromcheck ./nb2/interp 2>&1 | tail -12; $B/ergo fmt --check ./nb2/fromcheck ./nb2/interp 2>&1 | grep -v '^already' | tail -3
(cd ../conformance/run/a-released-task-raises-its-defect; $B/ergo lint . 2>&1 | tail -5)
for p in fromcheck interp; do $B/ergo-self verify mutants --check-apply ./nb2/$p 2>&1 | tail -2; done
for r in fromcheck-task-let-never-released fromcheck-task-own-parameter-never-released fromcheck-task-moved-capture-never-released fromcheck-task-released-after-a-hand-off fromcheck-task-released-after-a-capture-took-it fromcheck-task-with-a-hand-off-never-released fromcheck-task-lent-argument-is-a-hand-off fromcheck-task-release-ends-the-functions-exit-actions fromcheck-task-of-a-block-with-an-exit-action-waits-for-the-functions-end; do s=$(date +%s); echo "ROW $r $($B/ergo-self verify mutants --fresh -k ":$r " ./nb2/fromcheck 2>&1 | tail -3 | tr '\n' '|' | cut -c1-400) $(( $(date +%s) - s ))s"; done
