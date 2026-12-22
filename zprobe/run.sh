#!/bin/sh
# scratch: the base's threads
grep -n "^test-task-tsan" -A6 compiler/nativert/Makefile
d=$(mktemp -d)
grep -E "^(refcontend|refwaitstop|refselfuse|refcross)=" compiler/nb2/testdata/agree-programs.txt > $d/l
NB2AGREE_LIST=$d/l NB2AGREE_ONLY_LIST=1 timeout 420 sh compiler/nb2/nb2agree.sh -record $d/r > $d/log 2>&1
echo "nb2agree exit $?"; tail -5 $d/log
ls $d/r/corpus | head -40
for n in refcontend refwaitstop refselfuse refcross; do
  cat $d/r/corpus/$n.nb2 | head -3
  for k in 1 2 3; do echo "$n go:"; timeout 20 $d/r/goroute.bin $n 2>&1 | head -2; done
  for t in native native.rc; do for k in 1 2; do timeout 10 $d/r/corpus/$n.$t > $d/o 2>&1; echo "$n $t exit $?: $(head -2 $d/o)"; done; done
done
for n in refcontend refwaitstop refselfuse refcross; do
  $d/r/corpus/$n.native & p=$!
  sleep 3
  for t in /proc/$p/task/*; do echo "$n $t: $(cut -d' ' -f3 $t/stat) wchan=$(cat $t/wchan) syscall=$(cat $t/syscall)"; done
  command -v gdb >/dev/null && timeout 60 gdb -p $p -batch -ex bt 2>&1 | tail -12
  kill $p
done
cd compiler/nativert
S=$(sed -n 's/^TASK_SRCS = //p' Makefile)
cc -std=c11 -D_GNU_SOURCE -O2 -g -pthread -I. $S ../../zprobe/ref_workers.c -o $d/w 2>&1 | tail -20
for w in 1 2 4 8; do for k in 1 2 3; do timeout 10 $d/w $w; echo "workers $w exit $?"; done; done
true
