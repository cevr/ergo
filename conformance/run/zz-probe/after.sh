R=$(pwd); B=$R/bin; export CI=1
LIM=600 sh conformance/run/zz-probe/sweep.sh
(cd compiler; timeout 3000 $B/ergo-nb2 build -o /tmp/ergo-nat ./cmd/ergo 2>&1 | tail -3)
echo "== FLAGS"; for f in /tmp/fx/s2 /tmp/ergo-nat; do ls -la $f; echo "syms $(nm $f 2>&1 | grep -c taskRelease)"; nm $f | grep taskRelease | cut -c1-160 | head -8; objdump -d $f | grep taskRelease > /tmp/od; for k in 1 2; do echo "$f release$k lines $(grep -c "taskRelease$k" /tmp/od)"; done; head -4 /tmp/od | cut -c1-200; done
