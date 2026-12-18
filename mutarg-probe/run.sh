#!/bin/sh
# runs each probe on the Go route, nb2run and nb2 build (native)
R=$(pwd)
(cd compiler && ../bin/ergo build -o ../bin/nb2run ./nb2/cmd/nb2run && ../bin/ergo build -o ../bin/nb2 ./nb2/cmd/nb2) >/dev/null 2>&1 || { echo build-failed; exit 9; }
for k in ${PROBES:-a b c c0 cx}; do
  d=$R/mutarg-probe/$k
  echo "== $k"
  echo "-- go:"; (cd $d && $R/bin/ergo run . 2>&1 | tail -5)
  echo "-- interp:"; (cd $d && $R/bin/nb2run $d 2>&1 | tail -5)
  echo "-- native:"; o=/tmp/mp-$k; $R/bin/nb2 build -o $o -std $R/std $d/prog.ergo 2>&1 | tail -5; [ -f $o.why ] && cat $o.why; for x in $o $o.rc; do [ -x $x ] && { echo "run $x:"; $x; echo " rc=$?"; }; done
done
