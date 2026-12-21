set +e
sh .sqc-whole.sh > /tmp/whole.log 2>&1; echo "WHOLE exit $?"; tail -20 /tmp/whole.log | cut -c1-300
cd modules/sqlite && ../../bin/ergo-self test --fresh -j 1 ./native/sqlite > /tmp/nat.log 2>&1; echo "NAT exit $?"; grep -a -E '^(ok|REFUSED|FAIL|panic|DISAGREE)' /tmp/nat.log | cut -c1-300
