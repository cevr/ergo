export CI=1
R=$(pwd); T=/tmp/cnt-tree; rm -rf /tmp/cnt-tree; mkdir -p $T; cp -r std compiler ergo.work bin $T/ 2>/dev/null
cd $T/compiler; C=nb2/fromcheck/control.ergo; cp $C /tmp/ctl.orig
mk() { awk -v m="$1" '/^func controlTaskRegister/{f=1} {print} f&&/if try controlTaskMoves/{ if(m=="flag")print "\t\treturn refuse(\"COUNT a Task with a drop flag\")"; f=0; g=1; next } g&&/^\t}$/{ if(m=="none")print "\treturn refuse(\"COUNT a Task with no drop flag\")"; g=0 }' /tmp/ctl.orig > $C; $R/bin/ergo build -o /tmp/cnt-$1 ./cmd/ergo-nb2 2>&1 | tail -4; }
sed 's/^\t\tfb.vars = fb.vars.Put(controlTaskFlag(l), f)$/&/' /tmp/ctl.orig > /dev/null
mk flag; mk none; cp /tmp/ctl.orig $C
for t in ./cmd/ergo; do for m in flag none; do echo "$t $m: $(/tmp/cnt-$m self -by-cause $t 2>&1 | grep -a COUNT | head -4 | tr '\n' '|')"; done; done
/tmp/cnt-flag self -by-cause ./cmd/ergo 2>&1 | head -12 | cut -c1-200
cd $T/std; for t in task tasks actor machines exec http rpc timeout cache process pubsub ratelimit stream supervise testing mcp ui term; do for m in flag none; do echo "std/$t $m: $(/tmp/cnt-$m self -by-cause ./$t 2>&1 | grep -a COUNT | head -4 | tr '\n' '|' | cut -c1-300)"; done; done
