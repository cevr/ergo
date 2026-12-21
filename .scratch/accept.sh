R=$PWD
cd "$R"; sh .scratch/acc1.sh > /tmp/acc1.out 2>&1; e=$?; echo "ACCEPT 1 exit $e"; grep -v '^{' /tmp/acc1.out | tail -n 4 | cut -c1-300
cd "$R"; sh .scratch/acc2.sh > /tmp/acc2.out 2>&1; e=$?; echo "ACCEPT 2 exit $e"; grep -v '^{' /tmp/acc2.out | tail -n 4 | cut -c1-300
cd "$R"; sh .scratch/acc3.sh > /tmp/acc3.out 2>&1; e=$?; echo "ACCEPT 3 exit $e"; grep -v '^{' /tmp/acc3.out | tail -n 4 | cut -c1-300
cd "$R"; sh .scratch/acc4.sh > /tmp/acc4.out 2>&1; e=$?; echo "ACCEPT 4 exit $e"; grep -v '^{' /tmp/acc4.out | tail -n 4 | cut -c1-300
cd "$R"; sh .scratch/acc5.sh > /tmp/acc5.out 2>&1; e=$?; echo "ACCEPT 5 exit $e"; grep -v '^{' /tmp/acc5.out | tail -n 4 | cut -c1-300
cd "$R"; for v in v1 v2; do rm -rf /tmp/c$v && cp -r compiler /tmp/c$v && cp .scratch/$v.ergo /tmp/c$v/eval/release.ergo && (cd /tmp/c$v && ERGO_STD=$R/std $R/bin/ergo check ./eval >/tmp/chk$v 2>&1; echo "CHECK $v exit $?"; grep -v '^{' /tmp/chk$v | tail -n 3 | cut -c1-300); done
