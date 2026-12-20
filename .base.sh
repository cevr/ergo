sh .done.cmd; echo DONE-EXIT $?
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
R=$PWD
for p in ./slices ./collections ./strconv; do s=$(date +%s); (cd $R/std && ERGO_STD=$R/std timeout 1500 $R/bin/ergo-self test --fresh -j 1 $p > /tmp/pk.log 2>&1); e=$?; echo "PKGEXIT std:$p $e $(( $(date +%s) - s ))s"; grep -a -E "^(ok|FAIL)" /tmp/pk.log | wc -l; done
sh .guard.sh
