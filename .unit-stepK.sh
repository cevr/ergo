set +e
d=$(mktemp -d)
( while :; do p=$(pgrep -f "/s[0-9] build -o $d/s[0-9]" | head -1); [ -n "$p" ] && echo "$(date -u +%T) $(ps -o rss=,args= -p $p | cut -c1-80)" >> /tmp/rss.log; sleep 10; done ) & smp=$!
echo "FX-START $(date -u +%T)"; GOMAXPROCS=4 timeout 100m sh compiler/nb2/nb2fixpoint.sh "$d" > "$d/fx.out" 2>&1; rc=$?; echo "FX-END $(date -u +%T) rc $rc"
kill $smp
ls -l --time-style=+%T "$d" | grep -v cache | cut -c1-120
tail -n 6 "$d/fx.out" | cut -c1-300
for k in 1 2 3; do echo "s$k peak RSS KB: $(grep "/s$k build\|s$((k-1)) build" /tmp/rss.log | awk '{print $2}' | sort -n | tail -1)"; done
awk '{print $3}' /tmp/rss.log | sort | uniq -c
[ $rc -eq 0 ] && grep -q 'fixpoint: ok' "$d/fx.out"; echo "FIXPOINT-EXIT $?"
sh .unit-kbh.sh 2>&1 | grep "^KBH" | cut -c1-400
git checkout -- compiler/ergo.cases 2>/dev/null
systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 14400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && o=$(mktemp -d /tmp/opencode/fxagree.XXXXXX) && { GOMAXPROCS=4 sh compiler/nb2/nb2agree.sh "$o"; rc=$?; rm -rf "$o"; exit $rc; }' > /tmp/acc3.log 2>&1; e=$?; grep "agree\|disagree\|leak\|oracle\|FAIL\|rror" /tmp/acc3.log | tail -15 | cut -c1-300; echo "ACCEPT3-EXIT $e"
git status --short
