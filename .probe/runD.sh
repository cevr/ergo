root=$(pwd)
echo "== DONE"
sh .probe/done.sh; echo "DONEEXIT $?"
cd "$root"; echo "== ACCEPT 1"; sh .probe/acc1.sh > /tmp/acc1.log 2>&1; e=$?; tail -n 8 /tmp/acc1.log | cut -c1-300; echo "ACCEXIT 1 $e"
cd "$root"; echo "== ACCEPT 2"; sh .probe/acc2.sh > /tmp/acc2.log 2>&1; e=$?; tail -n 8 /tmp/acc2.log | cut -c1-300; echo "ACCEXIT 2 $e"
cd "$root"; echo "== ACCEPT 3"; sh .probe/acc3.sh > /tmp/acc3.log 2>&1; e=$?; tail -n 8 /tmp/acc3.log | cut -c1-300; echo "ACCEXIT 3 $e"
cd "$root"; echo "== ACCEPT 4"; sh .probe/acc4.sh > /tmp/acc4.log 2>&1; e=$?; tail -n 8 /tmp/acc4.log | cut -c1-300; echo "ACCEXIT 4 $e"
cd "$root"; echo "== ACCEPT 5"; sh .probe/acc5.sh > /tmp/acc5.log 2>&1; e=$?; tail -n 8 /tmp/acc5.log | cut -c1-300; echo "ACCEXIT 5 $e"
cd "$root"; echo "== ACCEPT 6"; sh .probe/acc6.sh > /tmp/acc6.log 2>&1; e=$?; tail -n 8 /tmp/acc6.log | cut -c1-300; echo "ACCEXIT 6 $e"
cd "$root"; echo "== ACCEPT 7"; sh .probe/acc7.sh > /tmp/acc7.log 2>&1; e=$?; tail -n 8 /tmp/acc7.log | cut -c1-300; echo "ACCEXIT 7 $e"
cd "$root"; echo "== ACCEPT 8"; sh .probe/acc8.sh > /tmp/acc8.log 2>&1; e=$?; tail -n 8 /tmp/acc8.log | cut -c1-300; echo "ACCEXIT 8 $e"
cd "$root"; echo "== ACCEPT 9"; sh .probe/acc9.sh > /tmp/acc9.log 2>&1; e=$?; tail -n 8 /tmp/acc9.log | cut -c1-300; echo "ACCEXIT 9 $e"
cd "$root/compiler" && ../bin/ergo check ./... > /tmp/cc.log 2>&1; echo "CCHECK $?"; tail -n 2 /tmp/cc.log
cd "$root"; grep -rn "EscapingParams(" compiler std modules examples internal --include=*.ergo --include=*.go | grep -v '^internal/linked' | cut -c1-160
grep -n 'silent miss\|no longer' /tmp/acc6.log | head -20 | cut -c1-300
