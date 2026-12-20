set +e
cd compiler && ../bin/ergo fmt ./nb2/fromcheck | grep -v "already formatted"; ../bin/ergo lint ./nb2/fromcheck 2>&1 | tail -3
../bin/ergo test --fresh -k "MutArgumentIsItsPlace|StayingBlock" ./nb2/fromcheck 2>&1 | grep "^ok\|^FAIL\|PASS" | cut -c1-300
../bin/ergo test --fresh -k "SelfUpdate" ./nb2/rc 2>&1 | grep "^ok\|^FAIL\|PASS" | cut -c1-300
cd ..
sh .unit-kbh3.sh 2>&1 | grep "^KBH" | cut -c1-500
git checkout -- compiler/ergo.cases 2>/dev/null
o=$(mktemp -d); NB2AGREE_LIST=.unit-list.txt NB2AGREE_ONLY_LIST=1 GOMAXPROCS=4 sh compiler/nb2/nb2agree.sh -record "$o" > /tmp/rec.log 2>&1; echo "RECORD-EXIT $?"; cat compiler/nb2/testdata/want/mutplace.obs
o=$(mktemp -d); NB2AGREE_LIST=.unit-list.txt NB2AGREE_ONLY_LIST=1 GOMAXPROCS=4 sh compiler/nb2/nb2agree.sh "$o" > /tmp/ag1.log 2>&1; echo "AGREE-MUTPLACE-EXIT $?"; grep "agree\|disagree" /tmp/ag1.log | tail -4 | cut -c1-200
d=$(mktemp -d)
( while :; do p=$(pgrep -f "/s[0-9] build -o $d/s[0-9]" | head -1); [ -n "$p" ] && echo "$(date -u +%T) $(ps -o rss=,args= -p $p | cut -c1-80)" >> /tmp/rss2.log; sleep 10; done ) & smp=$!
echo "FX-START $(date -u +%T)"; GOMAXPROCS=4 timeout 100m sh compiler/nb2/nb2fixpoint.sh "$d" > "$d/fx.out" 2>&1; rc=$?; echo "FX-END $(date -u +%T) rc $rc"
kill $smp
ls -l --time-style=+%T "$d" | grep -v cache | cut -c1-120
tail -n 3 "$d/fx.out" | cut -c1-300
grep "/s2 build" /tmp/rss2.log | awk '{print $2}' | sort -n | tail -1 | sed 's/^/s3 stage peak RSS KB: /'
[ $rc -eq 0 ] && grep -q 'fixpoint: ok' "$d/fx.out"; echo "FIXPOINT-EXIT $?"
for k in a b c; do cd ~/ergo/.unit-mini/$k; rm -rf /tmp/pp; ERGO_STD=$HOME/ergo/std ERGO_CACHE=/tmp/pp XDG_CACHE_HOME=/tmp/pp/x HOME=/tmp/pp/h ERGO_IRC=/tmp/pp/irc ERGO_BUILD=full $d/s2 build -o /tmp/pp-$k . > /dev/null 2>&1; echo "mini $k by s2: $(/tmp/pp-$k)"; done
cd ~/ergo; git status --short
