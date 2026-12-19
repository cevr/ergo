cd modules/cells
cp host/run.ergo /tmp/run.keep
sed -i 's/term.Poller.PollKey(liveDeadline(h)) catch {/term.Poller.PollKey(0s) catch {/' host/run.ergo
grep -c 'PollKey(0s)' host/run.ergo
../../bin/ergo test --fresh -j 2 -k "(^|[.])RunLiveAgreesWithSteppedHost\$" ./host 2>&1 | tail -6 | cut -c1-300
cp /tmp/run.keep host/run.ergo
git diff --stat -- host/run.ergo | tail -1
