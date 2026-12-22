export CI=1
R=$(pwd); O=/tmp/sweep
if [ "$1" = one ]; then
  b=$R/bin/ergo-self; [ $2 = base ] && b=/tmp/basebin/ergo-self
  k=$(echo $3 | tr / _); top=$(echo $3 | cut -d/ -f1)
  case $3 in std/*|compiler/*) d=$top; p=./${3#*/};; *) d=$3; p=.;; esac
  s=$(date +%s); (cd $d && timeout ${LIM:-1200} $b test --fresh -j 2 $p > $O/$k.$2 2>&1); echo "$3 $2 exit $? $(( $(date +%s) - s ))s" >> $O/exits; exit 0
fi
rm -rf /tmp/sweep; mkdir -p $O
ls -la /tmp/basebin bin/ergo-self
S="std/task std/tasks std/actor std/machines std/exec std/http std/rpc std/queue std/sync std/timeout std/cache std/process std/pubsub std/ratelimit std/stream std/supervise std/testing std/workflow/memory std/mcp std/mcp/httpmcp std/session/memory std/llm/memory std/signal std/lsp std/fstest std/explore std/ui std/term std/scope"
[ -d std/net ] && S="$S std/net"
E=$(grep -rl 'task\.Go' --include=*.ergo examples modules | xargs -n1 dirname | sort -u | grep -v testdata)
for d in $S $E; do echo "head $d"; echo "base $d"; done | xargs -P 4 -L 1 sh $0 one
sort $O/exits
echo "== DIFF"
for f in $O/*.head; do n=${f%.head}; for s in head base; do grep -a -E '^(ok|FAIL|REFUSED|SKIP|refused|error)|deadlock' $n.$s | sed -E 's/ \([0-9.]+m?s\)//' | sort > $n.$s.v; done; diff $n.base.v $n.head.v > /tmp/d1 || { echo "-- $(basename $n)"; cut -c1-420 /tmp/d1 | head -30; }; done
echo "== TOTAL"; for s in base head; do echo "$s ok $(cat $O/*.$s.v | grep -c '^ok') FAIL $(cat $O/*.$s.v | grep -c '^FAIL') REFUSED $(cat $O/*.$s.v | grep -c '^REFUSED')"; done
