d=$(mktemp -d)
(cd compiler/nativert
S=$(sed -n 's/^TASK_SRCS = //p' Makefile)
cc -std=gnu11 -O2 -g -pthread -iquote . $S ../../zprobe/ref_workers.c -o $d/w 2>&1 | grep -i error | head
for w in 1 2 4 8; do for k in 1 2 3 4 5; do timeout 10 $d/w $w; echo "workers $w exit $?"; done; done
$d/w 4 & p=$!; sleep 3
for t in /proc/$p/task/*; do echo "$t: $(cut -d' ' -f3 $t/stat) wchan=$(cat $t/wchan) syscall=$(cut -c1-60 $t/syscall)"; done; kill $p)
sh zprobe/tla.sh
grep -n '"refused"' -r compiler/nb2/cmd/nb2/*.ergo | head
true
