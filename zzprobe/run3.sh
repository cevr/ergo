R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
mkdir -p c1 c2; cp a/recall.ergo c1/main.ergo; cp a/recdeep.ergo c2/main.ergo
$R/bin/ergo check ./c1 ./c2 2>&1 | grep -a "error\|ok" | head -20
cd $R; NB2AGREE_LIST=$R/zzprobe/a/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh /tmp/agree2 2>&1 | grep -a "error\|nb2agree" | head -20 | cut -c1-900
ls /tmp/agree2/corpus /tmp/agree2; for x in /tmp/agree2/corpus/*.why /tmp/agree2/corpus/*.nb2; do echo $x; cut -c1-600 $x; done; rm -rf zzprobe/c1 zzprobe/c2
