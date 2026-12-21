#!/bin/sh
# after-hold.sh: until the after-landing run runs in boxes (unit AFTER-LANDING-RUN-RUNS-IN-BOXES), keep mq.sh from
# starting it on hel (the owner, 2026-12-18: no load here). mq.sh's loop starts after() when main differs from
# mq/after-main.txt and no landing runs; this loop writes the new main there within 5 s of main moving, pushes the
# keep refs after() would push, and appends the main to mq/after-owed.txt (the boxed after-run's list).
# Stop: touch mq/after-hold.stop (when SWITCH.md's starter is in).
Q=/tmp/opencode/mq; HUB=/home/exedev/Developer/personal/ergo
while [ ! -f $Q/after-hold.stop ] && [ ! -f $Q/stop ]; do
  M=$(git -C $HUB rev-parse refs/heads/main 2>/dev/null); B=$(cat $Q/after-main.txt 2>/dev/null)
  if [ -n "$M" ] && [ "$M" != "$B" ]; then echo $M > $Q/after-main.txt; n=$(cat $Q/land-n.txt 2>/dev/null)
    echo "$(date -u +%FT%TZ) $M since $B (landing number file says the next is $n)" >> $Q/after-owed.txt
    echo "$(date -u +%H:%MZ) AFTER-HOLD: main moved to $(echo $M | cut -c1-10); its after-run is NOT started on hel; owed in boxes (mq/after-owed.txt)" >> $Q/results.txt
    ( git -C $HUB push -q origin $M:refs/heads/wf10-keep/base > /dev/null 2>&1 & )
  fi
  sleep 5
done
