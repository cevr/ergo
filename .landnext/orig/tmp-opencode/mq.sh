#!/bin/sh
# mq.sh: THE BATCH MERGE QUEUE (owner, 2026-12-11 17:38Z, relayed by the Mac root: "verification to be batched and then the work to be fanned out, done in parallel ... kind of like a batch merge queue ... our own little ci process").
# One loop, three duties, each from a script that already exists: (1) accepted heads wait in mq/pending.txt ("kind hash=UNIT" a line, written by qAccept) and run as ONE batch (myrunB.sh) when 8 wait or the oldest has waited 30 min, two batches at most at once;
# (2) when no lander runs and the rolling trial is 8 heads ahead of main (or 1 head and an hour since the last landing) it runs the fast-lane landing chain (land509f.sh renumbered); a REFUSED landing sets mq/land.hold until the root removes it;
# (3) when main has moved and no table runs, it runs the after-landing table (async4.sh) and the agreement run on the new main. Every result is ONE line in mq/results.txt; a monitor wakes the root on a new line. Stop: touch mq/stop.
Q=/tmp/opencode/mq; HUB=/home/exedev/Developer/personal/ergo; TR=/workspaces/.work/ergo/pf-trial505; LD=$HUB/tmp/orchestrate/wf10-hel/land; LW=$HUB/scripts/lanework/lanework.sh
export PATH="$HOME/.local/bin:$PATH"; mkdir -p $Q; touch $Q/pending.txt $Q/results.txt
[ -f $Q/land-n.txt ] || echo 510 > $Q/land-n.txt; [ -f $Q/batch-n.txt ] || echo 1 > $Q/batch-n.txt; [ -f $Q/after-main.txt ] || echo eee353a3c02c45d9fdd03cc5a8a54a469aec840d > $Q/after-main.txt
say() { echo "$(date -u +%H:%MZ) $*" | cut -c1-600 >> $Q/results.txt; }
clean() { d=/workspaces/.work/ergo/$1; [ -d $d ] || return 0; k=$(git -C $d status --short | grep -vc "^?? bin"); [ "$k" = 0 ] && (cd /workspaces/ergo && sh $LW remove $d --force > /dev/null 2>&1); }
batch() { n=$1; kind=plain; grep -q "^linked " $Q/take-$n.txt && kind=linked; heads=$(cut -d" " -f2 $Q/take-$n.txt | tr "\n" " "); base=$(git -C $HUB rev-parse refs/heads/main)
  say "BATCH $n STARTED ($kind, on main $(echo $base | cut -c1-10)): $(cut -d= -f2 $Q/take-$n.txt | tr "\n" " ")"
  SLOTS="9 10 11 12 13 14" sh /tmp/opencode/waitload5.sh sh /tmp/opencode/myrunB.sh $n $base $kind $heads > $Q/batch-$n.out 2>&1
  grep -a -E "^(UNIT |BATCH |LEFT OUT )" $Q/batch-$n.out | while IFS= read -r l; do say "$n: $l"; done
  grep -a -E " exit [1-9][0-9]* " $Q/batch-$n.out | grep -a -v -E "^accept " | cut -c1-240 | head -n 6 | while IFS= read -r l; do say "$n shared red: $l"; done
  clean acc-$n; rm -f $Q/$n.brun; }
land() { N=$1; P=$((N-1)); sed -e "s/main508=/main$P=/" -e "s/509/$N/g" /tmp/opencode/land509f.sh > $Q/land$N.sh; sh -n $Q/land$N.sh || { say "LANDING $N REFUSED: its chain does not parse"; touch $Q/land.hold; return; }
  s=$(date +%s); say "LANDING $N STARTED: the trial is $2 heads ahead"; sh $Q/land$N.sh > $Q/land$N.out 2>&1
  if grep -a -q "^LANDED $N" $Q/land$N.out; then echo $((N+1)) > $Q/land-n.txt; say "LANDED $N: main $(git -C $HUB rev-parse --short=10 refs/heads/main) in $(( ($(date +%s) - s) / 60 )) min; $(grep -a "^head g" $Q/land$N.out | cut -c1-200)"
  elif grep -a -q "NOT started" $Q/land$N.out; then say "LANDING $N not started, tried again in 10 min: $(grep -a "NOT started" $Q/land$N.out | head -n 1 | cut -c1-200)"; sleep 600
  else echo $((N+1)) > $Q/land-n.txt; touch $Q/land.hold; say "LANDING $N REFUSED (mq/land.hold set; main did not move unless a line says LANDED): $(grep -a -E "VERIFY FAILED|LINE FAILED|land exit|\"code\"" $Q/land$N.out $LD/logs/g$N.log 2>/dev/null | head -n 5 | cut -c1-220 | tr "\n" ";")"; fi
  date +%s > $Q/last-land.ts; rm -f $Q/land.run; }
after() { N=$1; M=$2; B=$3; git -C $HUB push -q origin $M:refs/heads/wf10-keep/main$N $M:refs/heads/wf10-keep/base > /dev/null 2>&1
  ( SLOTS="9 10 11 12 13 14" sh /tmp/opencode/waitload5.sh sh $LD/async4.sh $N $M $B 4 > $Q/table$N.out 2>&1; t=$LD/async/$N.tsv; say "TABLE $N (main $(echo $M | cut -c1-10), since $(echo $B | cut -c1-10)): $(awk -F"\t" "\$1 != 0" $t 2>/dev/null | wc -l) red of $(grep -c . $t 2>/dev/null) lines: $(awk -F"\t" "\$1 != 0 { print substr(\$3, 1, 70) }" $t 2>/dev/null | head -n 6 | tr "\n" ";")" ) &
  ( (cd / && sh $LW create agree-$N $M > /dev/null 2>&1); cd /workspaces/.work/ergo/agree-$N || { say "AGREE $N: no lane"; exit 0; }; . .git/lane.env; unset GOMEMLIMIT GOFLAGS
    SLOTS="9 10 11 12 13 14" sh /tmp/opencode/waitload5.sh systemd-run --user --scope -q -p MemoryMax=24G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 sh -c "CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && GOMAXPROCS=4 sh compiler/nb2/nb2agree.sh /tmp/opencode/agree$N" > $Q/agree$N.log 2>&1; rc=$?
    say "AGREE $N exit $rc: $(grep -a -E "agree [0-9]+ .*of [0-9]+|oracle wrong" $Q/agree$N.log | cut -c1-90 | tr "\n" ";")"; [ $rc = 0 ] || say "CRITICAL: the agreement run on main $N ($(echo $M | cut -c1-10)) is not green: $(grep -a -E "^(NATIVE |RC |)(DISAGREE|LEAK|CRASH)|^FOUND" $Q/agree$N.log | head -n 4 | cut -c1-160 | tr "\n" ";")"; cd /; clean agree-$N ) & }
say "QUEUE STARTED (pid $$)"
while [ ! -f $Q/stop ]; do now=$(date +%s)
  if [ -s $Q/pending.txt ]; then [ -f $Q/first.ts ] || date +%s > $Q/first.ts; p=$(grep -c . $Q/pending.txt); age=$((now - $(cat $Q/first.ts))); run=$(ls $Q/*.brun 2>/dev/null | wc -l)
    if [ $run -lt 2 ] && { [ $p -ge 8 ] || [ $age -ge 1800 ]; }; then n=q$(cat $Q/batch-n.txt); echo $(( $(cat $Q/batch-n.txt) + 1 )) > $Q/batch-n.txt; mv $Q/pending.txt $Q/pend-$n.all; touch $Q/pending.txt; head -n 12 $Q/pend-$n.all > $Q/take-$n.txt; tail -n +13 $Q/pend-$n.all >> $Q/pending.txt; rm -f $Q/pend-$n.all; [ -s $Q/pending.txt ] || rm -f $Q/first.ts; touch $Q/$n.brun; batch $n & fi; fi
  if pgrep -f "land-tool-[0-9]*/scripts/land/land.sh run --group" > /dev/null; then date +%s > $Q/last-land.ts
  elif [ ! -f $Q/land.hold ] && [ ! -f $Q/land.run ]; then M=$(git -C $HUB rev-parse refs/heads/main); git -C $TR cat-file -e "$M^{commit}" 2>/dev/null || git -C $TR fetch -q $HUB $M > /dev/null 2>&1; a=$(git -C $TR rev-list --count --first-parent $M..HEAD 2>/dev/null || echo 0); since=$((now - $(cat $Q/last-land.ts 2>/dev/null || echo 0)))
    if [ "$a" -ge 8 ] || { [ "$a" -ge 1 ] && [ $since -ge 3600 ]; }; then touch $Q/land.run; land $(cat $Q/land-n.txt) $a & fi; fi
  M=$(git -C $HUB rev-parse refs/heads/main); B=$(cat $Q/after-main.txt)
  if [ "$M" != "$B" ] && [ ! -f $Q/land.run ] && ! pgrep -f "land-tool-[0-9]*/scripts/land/land.sh run --group" > /dev/null && ! pgrep -f "land/async4.sh" > /dev/null && ! pgrep -f "nb2agree.sh /tmp/opencode/agree" > /dev/null; then echo $M > $Q/after-main.txt; after $(( $(cat $Q/land-n.txt) - 1 )) $M $B; fi
  sleep 60
done; say "QUEUE STOPPED"
