cd "$(git rev-parse --show-toplevel)" || exit 3
sh .vmstep0.sh > /tmp/vmstep0.log 2>&1; e=$?; tail -6 /tmp/vmstep0.log; echo "DONE-EXIT $e"
sh .vmstep1.sh > /tmp/vmstep1.log 2>&1; e=$?; tail -6 /tmp/vmstep1.log; echo "ACCEPT1-EXIT $e"
sh .vmstep2.sh > /tmp/vmstep2.log 2>&1; e=$?; tail -6 /tmp/vmstep2.log; echo "ACCEPT2-EXIT $e"
sh .vmstep3.sh > /tmp/vmstep3.log 2>&1; e=$?; tail -6 /tmp/vmstep3.log; echo "ACCEPT3-EXIT $e"
sh .vmstep4.sh > /tmp/vmstep4.log 2>&1; e=$?; tail -6 /tmp/vmstep4.log; echo "ACCEPT4-EXIT $e"
sh .vmstep5.sh > /tmp/vmstep5.log 2>&1; e=$?; tail -6 /tmp/vmstep5.log; echo "ACCEPT5-EXIT $e"
